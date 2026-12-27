// Finge ser o iRacing para testar o programa sem o simulador: publica a mesma memória compartilhada.
// Uso: simulador.exe [voltas] [aceleração]
package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"strconv"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const tam = 1164 * 1024

const texto = `---
WeekendInfo:
 TrackName: daytona road
 TrackID: 192
 TrackLength: 5.73 km
 TrackDisplayName: Daytona International Speedway
 TrackConfigName: Road Course
 SubSessionID: 70000001
 Category: SportsCar
 SimMode: full
SessionInfo:
 Sessions:
 - SessionNum: 0
   SessionType: Practice
DriverInfo:
 DriverCarIdx: 1
 DriverUserID: 12345
 DriverCarFuelMaxLtr: 104.000
 DriverCarMaxFuelPct: 0.950
 Drivers:
 - CarIdx: 0
   UserName: Outro: Piloto
   UserID: 999
   IRating: 9999
   LicString: A 4.99
   CarID: 5
   CarScreenName: Outro Carro
 - CarIdx: 1
   UserName: Teste
   UserID: 12345
   IRating: 2875
   LicString: B 4.73
   CarID: 169
   CarScreenName: Porsche 911 GT3 R (992)
...
`

func main() {
	voltas, acel := 7, 15.0
	if len(os.Args) > 1 {
		voltas, _ = strconv.Atoi(os.Args[1])
	}
	if len(os.Args) > 2 {
		acel, _ = strconv.ParseFloat(os.Args[2], 64)
	}
	nome, _ := windows.UTF16PtrFromString(`Local\IRSDKMemMapFileName`)
	h, err := windows.CreateFileMapping(windows.InvalidHandle, nil, windows.PAGE_READWRITE, 0, tam, nome)
	if h == 0 {
		panic(err)
	}
	p, err := windows.MapViewOfFile(h, windows.FILE_MAP_WRITE, 0, 0, tam)
	if err != nil {
		panic(err)
	}
	m := unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), tam)
	p32 := func(o, v int) { binary.LittleEndian.PutUint32(m[o:], uint32(int32(v))) }
	vars := []struct {
		n string
		t int
	}{{"SessionTime", 5}, {"SessionUniqueID", 2}, {"SessionNum", 2}, {"IsOnTrack", 1}, {"OnPitRoad", 1}, {"LapCompleted", 2}, {"LapLastLapTime", 4}, {"LapDistPct", 4}, {"FuelLevel", 4}, {"PlayerCarMyIncidentCount", 2}, {"TrackTempCrew", 4}, {"AirTemp", 4}, {"SolarAltitude", 4}, {"WeatherDeclaredWet", 1}, {"TrackWetness", 2},
		{"Speed", 4}, {"Throttle", 4}, {"Brake", 4}, {"Gear", 2}, {"SteeringWheelAngle", 4}, {"YawNorth", 4}, {"VelocityX", 4}, {"VelocityY", 4}}
	const cab, info, dados, linha = 1024, 65536, 8192, 256
	pos := map[string]int{}
	for i, v := range vars {
		o := cab + i*144
		p32(o, v.t)
		p32(o+4, i*8)
		p32(o+8, 1)
		copy(m[o+16:], v.n)
		pos[v.n] = i
	}
	copy(m[info:], texto)
	for o, v := range map[int]int{0: 2, 8: 60, 12: 1, 16: 4096, 20: info, 24: len(vars), 28: cab, 32: 3, 36: linha} {
		p32(o, v)
	}
	tick := 0
	publica := func(vs map[string]float64) {
		tick++
		i := tick % 3
		b := m[dados+i*linha:]
		for n, v := range vs {
			o := pos[n] * 8
			switch vars[pos[n]].t {
			case 1:
				b[o] = byte(v)
			case 2:
				binary.LittleEndian.PutUint32(b[o:], uint32(int32(v)))
			case 4:
				binary.LittleEndian.PutUint32(b[o:], math.Float32bits(float32(v)))
			case 5:
				binary.LittleEndian.PutUint64(b[o:], math.Float64bits(v))
			}
		}
		p32(48+i*16+4, dados+i*linha)
		p32(48+i*16, tick)
	}
	const saida = 125.0 // volta de saída do box
	dur := func(v int) float64 { return 104 + float64(v%3)*0.4 }
	t, comeco, v, ultima, litros := 0.0, 0.0, -1, -1.0, 98.0
	ini := time.Now()
	p32(4, 1)
	for v < voltas {
		t = time.Since(ini).Seconds() * acel
		d := saida
		if v >= 0 {
			d = dur(v)
		}
		for t-comeco >= d {
			comeco += d
			if v >= 0 {
				ultima = d
			}
			v++
			litros -= 3.6
			d = dur(v)
			fmt.Printf("volta %d fechada, %.1f\n", v, ultima)
		}
		publicada := ultima
		if t-comeco < 1 && v > 1 { // o iRacing demora um pouco para publicar o tempo oficial
			publicada = dur(v - 2)
		}
		publica(map[string]float64{"SessionTime": 100 + t, "SessionUniqueID": 9, "SessionNum": 0, "IsOnTrack": 1,
			"OnPitRoad": map[bool]float64{true: 1}[v < 0 && t < 20], "LapCompleted": float64(max(v, -1)), "LapLastLapTime": publicada,
			"LapDistPct": (t - comeco) / d, "FuelLevel": litros - 3.6*(t-comeco)/d, "TrackTempCrew": 31, "AirTemp": 22, "SolarAltitude": 0.5, "TrackWetness": 1,
			"Speed": 55 + 15*math.Sin(40*(t-comeco)/d), "Throttle": 0.8, "Brake": 0.1, "Gear": 4, "SteeringWheelAngle": 0.2, "YawNorth": 6.28 * (t - comeco) / d, "VelocityX": 55})
		time.Sleep(16 * time.Millisecond)
	}
	p32(4, 0)
	time.Sleep(time.Second)
}
