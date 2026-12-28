package main

import (
	"encoding/binary"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Leitura da memória que o iRacing compartilha no próprio PC (SDK de telemetria).
// Só lê: nada é escrito no simulador e nenhuma senha do iRacing é usada.

const (
	memNome = `Local\IRSDKMemMapFileName`
	memTam  = 1164 * 1024
)

type variavel struct{ tipo, pos int }

type Telemetria struct {
	mem    []byte
	vars   map[string]variavel
	nVars  int
	numero int32 // versão do texto da sessão
	linha  []byte
}

func (t *Telemetria) i32(p int) int {
	if p < 0 || p+4 > len(t.mem) {
		return 0
	}
	return int(int32(binary.LittleEndian.Uint32(t.mem[p:])))
}

func (t *Telemetria) Conectado() bool { return len(t.mem) >= 112 && t.i32(4)&1 == 1 }

// Atualiza copia a leitura mais recente. Devolve falso se o iRacing estava escrevendo nela.
func (t *Telemetria) Atualiza() bool {
	n, tam := t.i32(32), t.i32(36)
	if n < 1 || n > 4 || tam <= 0 || tam > len(t.mem) {
		return false
	}
	if t.vars == nil || t.nVars != t.i32(24) {
		t.leVariaveis()
	}
	for tentativa := 0; tentativa < 3; tentativa++ {
		melhor, tick := -1, math.MinInt
		for i := 0; i < n; i++ {
			if v := t.i32(48 + i*16); v > tick {
				melhor, tick = i, v
			}
		}
		pos := t.i32(48 + melhor*16 + 4)
		if pos <= 0 || pos+tam > len(t.mem) {
			return false
		}
		if len(t.linha) != tam {
			t.linha = make([]byte, tam)
		}
		copy(t.linha, t.mem[pos:pos+tam])
		if t.i32(48+melhor*16) == tick {
			return true
		}
	}
	return false
}

func (t *Telemetria) leVariaveis() {
	n, ini := t.i32(24), t.i32(28)
	t.nVars, t.vars = n, map[string]variavel{}
	for i := 0; i < n && i < 4096; i++ {
		p := ini + i*144
		if p < 0 || p+144 > len(t.mem) {
			return
		}
		nome, _, _ := strings.Cut(string(t.mem[p+16:p+48]), "\x00")
		t.vars[nome] = variavel{t.i32(p), t.i32(p + 4)}
	}
}

// Num devolve o valor de uma variável; ok é falso se o iRacing não a informa.
func (t *Telemetria) Num(nome string) (v float64, ok bool) {
	x, ok := t.vars[nome]
	tam := map[int]int{0: 1, 1: 1, 2: 4, 3: 4, 4: 4, 5: 8}[x.tipo]
	if !ok || tam == 0 || x.pos < 0 || x.pos+tam > len(t.linha) {
		return 0, false
	}
	b := t.linha[x.pos:]
	switch x.tipo {
	case 0, 1:
		return float64(b[0]), true
	case 2:
		return float64(int32(binary.LittleEndian.Uint32(b))), true
	case 3:
		return float64(binary.LittleEndian.Uint32(b)), true
	case 4:
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(b))), true
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(b)), true
}

func (t *Telemetria) n(nome string) float64 { v, _ := t.Num(nome); return v }

// Amostra junta o que interessa de uma leitura.
func (t *Telemetria) Amostra() Amostra {
	inc, _ := t.Num("PlayerCarMyIncidentCount")
	pista, ok := t.Num("TrackTempCrew")
	if !ok {
		pista = t.n("TrackTemp")
	}
	return Amostra{
		Unica: int(t.n("SessionUniqueID")), Num: int(t.n("SessionNum")), T: t.n("SessionTime"),
		Pilotando: t.n("IsOnTrack") != 0, Box: t.n("OnPitRoad") != 0,
		Voltas: int(t.n("LapCompleted")), Ultima: t.n("LapLastLapTime"), Pos: t.n("LapDistPct"),
		Litros: t.n("FuelLevel"), Inc: int(inc), TPista: pista, TAr: t.n("AirTemp"),
		Noite: t.n("SolarAltitude") < 0, Chuva: t.n("WeatherDeclaredWet") != 0 || t.n("TrackWetness") >= 3,
		Estado: int(t.n("SessionState")), Resta: t.n("SessionTimeRemain"), IncTime: int(t.n("PlayerCarTeamIncidentCount")),
		Reboque: t.n("PlayerCarTowTime") > 0, Reparo: t.n("PitRepairLeft"),
	}
}

// Dados da sessão (pista, carro, piloto), que o iRacing publica como texto.
type Info struct {
	SubSessao, PistaID, CarroID, Cliente int
	Pista, Config, Carro, Categoria      string
	Modo                                 string  // "full" ao pilotar; outro valor ao rever uma gravação
	IRating                              int     // só do próprio piloto
	Carteira                             string  // idem, como "B 4.73"
	Tanque, Comp                         float64 // litros e metros da pista
	Tipos                                map[int]string
	Equipe                               bool // corrida com troca de pilotos
	TimeID                               int  // número do time no iRacing
}

func (t *Telemetria) Texto() string {
	tam, pos := t.i32(16), t.i32(20)
	if tam <= 0 || pos <= 0 || pos+tam > len(t.mem) {
		return ""
	}
	b := make([]byte, tam)
	copy(b, t.mem[pos:pos+tam])
	s, _, _ := strings.Cut(string(b), "\x00")
	return paraUTF8(s)
}

// O texto vem em UTF-8 nas versões novas e em Windows-1252 nas antigas.
func paraUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	r := make([]rune, len(s))
	for i := 0; i < len(s); i++ {
		r[i] = rune(s[i])
	}
	return string(r)
}

var linhaYAML = regexp.MustCompile(`^[ \t]*(?:- )?[ \t]*([A-Za-z]+):[ \t]*(.*?)[ \t\r]*$`)

func leInfo(texto string) Info {
	in := Info{Tipos: map[int]string{}}
	meu, atual, sessao, max, pct, quem := -1, -2, -1, 0.0, 1.0, 0
	for _, l := range strings.Split(texto, "\n") {
		m := linhaYAML.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		v := m[2]
		if len(v) > 1 && v[0] == '"' && v[len(v)-1] == '"' {
			v = v[1 : len(v)-1]
		}
		i, _ := strconv.Atoi(v)
		f, _ := strconv.ParseFloat(strings.Fields(v + " 0")[0], 64)
		switch m[1] {
		case "SubSessionID":
			in.SubSessao = i
		case "TrackID":
			in.PistaID = i
		case "TrackLength":
			in.Comp = f * 1000
		case "TrackDisplayName":
			in.Pista = v
		case "Category":
			in.Categoria = v
		case "TeamRacing":
			in.Equipe = i == 1
		case "TeamID":
			if atual == meu {
				in.TimeID = i
			}
		case "SimMode":
			in.Modo = v
		case "UserID":
			quem = i
		case "IRating":
			// Em prova de equipe, quem está no carro pode ser um colega: vale o ID da pessoa, não o carro
			if quem != 0 && quem == in.Cliente {
				in.IRating = i
			}
		case "LicString":
			if quem != 0 && quem == in.Cliente {
				in.Carteira = v
			}
		case "TrackConfigName":
			in.Config = v
		case "DriverCarIdx":
			meu = i
		case "DriverUserID":
			in.Cliente = i
		case "DriverCarFuelMaxLtr":
			max = f
		case "DriverCarMaxFuelPct":
			pct = f
		case "SessionNum":
			sessao = i
		case "SessionType":
			in.Tipos[sessao] = v
		case "CarIdx":
			atual, quem = i, 0
		case "CarID":
			if atual == meu {
				in.CarroID = i
			}
		case "CarScreenName":
			if atual == meu {
				in.Carro = v
			}
		}
	}
	in.Tanque = max * pct
	return in
}
