package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

const texto1 = "---\nWeekendInfo:\n TrackID: 192\n TrackDisplayName: Daytona International Speedway\n TrackConfigName: Road Course\n SubSessionID: 777\nSessionInfo:\n Sessions:\n - SessionNum: 0\n   SessionType: Practice\n - SessionNum: 1\n   SessionType: Lone Qualify\n   ResultsPositions:\n   - Position: 1\n     CarIdx: 1\nDriverInfo:\n DriverCarIdx: 1\n DriverUserID: 12345\n DriverCarFuelMaxLtr: 104.000\n DriverCarMaxFuelPct: 0.950\n Drivers:\n - CarIdx: 0\n   UserName: \"CarID: 99\"\n   CarID: 5\n   CarScreenName: Outro\n - CarIdx: 1\n   CarID: 169\n   CarScreenName: \"Porsche 911 GT3 R (992)\"\n...\n"

func TestIRating(t *testing.T) {
	// Prova de equipe: um colega está no meu carro e eu apareço em outra linha
	y := "WeekendInfo:\n SubSessionID: 7\n Category: SportsCar\n SimMode: full\nDriverInfo:\n DriverCarIdx: 1\n DriverUserID: 12345\n Drivers:\n - CarIdx: 1\n   UserID: 999\n   CarScreenName: Porsche 911 GT3 R (992)\n   IRating: 5000\n   LicString: A 3.10\n"
	if i := leInfo(y); i.IRating != 0 || i.Carteira != "" {
		t.Fatal("pegou os números do colega")
	}
	i := leInfo(y + " - CarIdx: 1\n   UserID: 12345\n   IRating: 2875\n   LicString: B 4.73\n - CarIdx: 3\n   UserID: 5\n   IRating: 8000\n   LicString: A 4.99\n")
	if i.IRating != 2875 || i.Carteira != "B 4.73" || i.Categoria != "SportsCar" || i.Modo != "full" {
		t.Fatalf("%+v", i)
	}
	novo := func(muda func(*Info)) *Nucleo {
		n := &Nucleo{acorda: make(chan struct{}, 1), info: i}
		if muda != nil {
			muda(&n.info)
		}
		return n
	}
	pista := Amostra{Pilotando: true}
	n := novo(nil)
	if n.anota(Amostra{}); n.rating != nil {
		t.Fatal("anotou antes de entrar na pista")
	}
	n.anota(pista)
	r := n.rating
	n.anota(pista)
	if r == nil || r.IR != 2875 || r.Carteira != "B 4.73" || n.rating != r {
		t.Fatal(r)
	}
	for nome, muda := range map[string]func(*Info){
		"oval": func(i *Info) { i.Categoria = "Oval" }, "fórmula": func(i *Info) { i.Categoria = "FormulaCar" },
		"offline":       func(i *Info) { i.SubSessao, i.IRating, i.Carteira, i.Categoria = 0, 1, "R 0.01", "Road" },
		"sem subsessão": func(i *Info) { i.SubSessao = 0 }, "gravação": func(i *Info) { i.Modo = "replay" }, "sem iRating": func(i *Info) { i.IRating = 0 },
	} {
		n := novo(muda)
		if n.anota(pista); n.rating != nil {
			t.Errorf("não devia anotar: %s", nome)
		}
	}
	n = novo(func(i *Info) { i.Carteira = "estranha" })
	if n.anota(pista); n.rating == nil || n.rating.Carteira != "" {
		t.Error("carteira em formato desconhecido deveria ficar de fora, sem perder o iRating")
	}
}

func TestGravaRating(t *testing.T) {
	recusa, atual, foi := false, `{}`, []string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/token") {
			w.Write([]byte(`{"id_token":"i","refresh_token":"r","user_id":"u1","expires_in":"3600"}`))
			return
		}
		if r.Method == "GET" {
			w.Write([]byte(atual))
			return
		}
		ks := r.URL.Query()["updateMask.fieldPaths"]
		sort.Strings(ks)
		if recusa && len(ks) != 2 {
			w.WriteHeader(403)
			return
		}
		foi = append(foi, strings.Join(ks, "+"))
		w.Write([]byte(`{}`))
	}))
	defer s.Close()
	velho := [3]string{enderecoToken, enderecoBanco, chaveFixa}
	defer func() { enderecoToken, enderecoBanco, chaveFixa = velho[0], velho[1], velho[2] }()
	enderecoToken, enderecoBanco, chaveFixa = s.URL, s.URL, "k"
	n, r := novaNuvem("r"), &Rating{IR: 2268, Carteira: "B 4.73", Em: 100}
	grava := func() {
		if err := n.GravaRating("p1", r); err != nil {
			t.Fatal(err)
		}
	}
	grava()
	atual = `{"fields":{"irEm":{"integerValue":"200"},"licEm":{"integerValue":"50"}}}` // iRating digitado depois da leitura
	grava()
	atual = `{"fields":{"irEm":{"integerValue":"200"},"licEm":{"integerValue":"100"}}}`
	grava()
	atual, recusa = `{}`, true // regras antigas
	grava()
	if g := strings.Join(foi, " "); g != "ir+irEm+lic+licEm lic+licEm ir+irEm" {
		t.Fatal(g)
	}
}

func TestInfo(t *testing.T) {
	i := leInfo(texto1)
	if i.Pista != "Daytona International Speedway" || i.Config != "Road Course" || i.CarroID != 169 || i.Carro != "Porsche 911 GT3 R (992)" || i.Cliente != 12345 || i.SubSessao != 777 || math.Abs(i.Tanque-98.8) > .001 || i.Tipos[1] != "Lone Qualify" {
		t.Fatalf("%+v", i)
	}
	if paraUTF8("N\xfcrburgring") != "Nürburgring" {
		t.Fatal("acentos")
	}
}

// pista simula leituras a 20 por segundo, com o tempo oficial saindo 1 s depois da linha
type pista struct {
	c      Coletor
	a      Amostra
	out    []Volta
	oficia float64
	quando float64
}

func (p *pista) le() {
	if p.oficia != 0 && p.a.T >= p.quando {
		p.a.Ultima, p.oficia = p.oficia, 0
	}
	if v := p.c.Le(p.a); v != nil {
		p.out = append(p.out, *v)
	}
}

func (p *pista) volta(dur, litros float64, meio func(frac float64, a *Amostra)) {
	n := int(dur * 20)
	l0 := p.a.Litros
	for i := 1; i <= n; i++ {
		p.a.T += dur / float64(n)
		f := float64(i) / float64(n)
		p.a.Pos, p.a.Litros = f, l0-litros*f
		if i == n {
			p.a.Pos = 0
			p.a.Voltas++
			p.oficia, p.quando = dur, p.a.T+1
		}
		if meio != nil {
			meio(f, &p.a)
		}
		p.le()
	}
}

func nova() *pista {
	p := &pista{a: Amostra{Unica: 1, T: 10, Litros: 100, Pilotando: true, Box: true, Voltas: -1, Ultima: -1}}
	p.le()
	p.volta(130, 4, func(f float64, a *Amostra) { a.Box = f < .1 }) // saída do box: não conta
	return p
}

func limpas(p *pista) (n int) {
	for _, v := range p.out {
		if v.Ok {
			n++
		}
	}
	return
}

func TestVoltas(t *testing.T) {
	p := nova()
	for i := 0; i < 4; i++ {
		p.volta(104+float64(i)*.1, 3.5, nil)
	}
	p.volta(110, 3.5, func(f float64, a *Amostra) { // com incidente
		if f == .5 {
			a.Inc++
		}
	})
	p.volta(125, 3.5, func(f float64, a *Amostra) { a.Box = f > .95 }) // entrada no box
	p.volta(150, -60, func(f float64, a *Amostra) { a.Box = f < .2 })  // abastece e sai
	p.volta(104, 3.5, nil)
	p.volta(104, 3.5, nil) // o oficial desta ainda não saiu
	if len(p.out) != 8 || limpas(p) != 5 {
		t.Fatalf("%d voltas, %d limpas: %+v", len(p.out), limpas(p), p.out)
	}
	if v := p.out[1]; v.T != 104.1 || math.Abs(v.C-3.5) > .01 {
		t.Fatalf("%+v", v)
	}
	s := Sessao{Voltas: p.out}
	r := s.Resume()
	if len(r) != 1 || r[0].N != 5 || r[0].Stint != 6 || r[0].Inc != 1 || r[0].Melhor != 104 {
		t.Fatalf("%+v", r)
	}
}

func TestVoltasRuins(t *testing.T) {
	casos := map[string]func(float64, *Amostra){
		"reset": func(f float64, a *Amostra) {
			if f > .5 && f < .9 {
				a.Pos = f - .4
			}
		},
		"abastecida": func(f float64, a *Amostra) {
			if f == .5 {
				a.Litros += 20
			}
		},
	}
	for nome, m := range casos {
		p := nova()
		p.volta(100, 3, m)
		p.a.Pilotando = true
		p.volta(20, 1, nil)
		if len(p.out) != 1 || limpas(p) != 0 {
			t.Errorf("%s: %+v", nome, p.out)
		}
	}
	// Prova de equipe: o colega assume no meio de uma volta, anda duas e devolve o carro no meio de outra
	q := nova()
	q.volta(100, 3, nil)
	q.volta(100, 3, func(f float64, a *Amostra) { a.Pilotando = f < .5 })
	q.volta(100, 3, nil)
	q.volta(100, 3, nil)
	q.volta(100, 3, func(f float64, a *Amostra) { a.Pilotando = f > .5 })
	q.volta(101, 3, nil)
	q.volta(20, 1, nil)
	if len(q.out) != 2 || limpas(q) != 2 {
		t.Errorf("voltas de colega: %+v", q.out)
	}
	// Tempo oficial inválido (-1) ou repetido da volta anterior
	p := nova()
	p.volta(100, 3, nil)
	p.a.T += 1
	p.le()
	p.volta(103, 3, nil)
	p.oficia = 0
	p.volta(103, 3, nil)
	if len(p.out) != 2 || !p.out[0].Ok || p.out[1].Ok {
		t.Errorf("tempo repetido: %+v", p.out)
	}
}

func TestResumeSeparaCondicoesETiraLentas(t *testing.T) {
	s := Sessao{}
	for i := 0; i < 4; i++ {
		s.Voltas = append(s.Voltas, Volta{T: 100, C: 3, Cond: "dia", Ok: true}, Volta{T: 103, C: 3.1, Cond: "noite", Ok: true, Seq: 1})
	}
	s.Voltas = append(s.Voltas, Volta{T: 140, C: 2, Cond: "dia", Ok: true}, Volta{T: 120, C: 2, Cond: "chuva", Ok: true})
	r := s.Resume()
	if len(r) != 2 || r[0].Volta != 100 || r[0].N != 4 || r[1].Cond != "noite" || r[1].Volta != 103 {
		t.Fatalf("%+v", r)
	}
}

func TestMinimoDeVoltas(t *testing.T) {
	for _, c := range []struct {
		ts   []float64
		quer int
	}{
		{[]float64{104, 104}, 0}, {[]float64{104, 104, 105}, 3}, {[]float64{120, 120}, 0}, // curta: 3
		{[]float64{138}, 0}, {[]float64{138, 139}, 2}, {[]float64{160, 138}, 0}, {[]float64{160, 138, 139}, 2}, // média: 2
		{[]float64{495}, 1}, {[]float64{600, 495}, 1}, // longa: 1
	} {
		s := Sessao{}
		for _, x := range c.ts {
			s.Voltas = append(s.Voltas, Volta{T: x, C: 3, Cond: "dia", Ok: true})
		}
		n := 0
		if r := s.Resume(); len(r) == 1 {
			n = r[0].N
		}
		if n != c.quer {
			t.Error(c, n)
		}
	}
}

func TestProva(t *testing.T) {
	js, err := os.ReadFile("../public/eventos.js") // o arquivo de verdade: se o formato mudar, este teste avisa
	if err != nil {
		t.Fatal(err)
	}
	evs := leEventos(string(js))
	if len(evs) < 10 {
		t.Fatal(evs)
	}
	P := "Porsche 911 GT3 R (992)"
	pv := []Prova{{"a", "Daytona 24", "daytona24", P, 1e12, 104, 24, nil}, {"b", "Nürburgring 24h", "", P, 1e12, 495, 24, nil}, {"c", "Spa 24", "spa24", P, 1e10, 138, 24, nil}}
	acha := func(pista, carro string, volta float64, l []Prova) string {
		return achaProva(&Sessao{Pista: pista, Carro: carro}, volta, l, evs, 9e11)
	}
	for _, c := range []struct {
		pista, carro string
		volta        float64
		quer         string
	}{
		{"Daytona International Speedway", P, 105, "a"}, {"Daytona International Speedway", P, 60, ""}, // oval
		{"Daytona International Speedway", "Ferrari 296 GT3", 105, ""}, {"Nürburgring Combined", P, 500, "b"},
		{"Nürburgring Grand-Prix-Strecke", P, 115, ""}, {"Circuit de Spa-Francorchamps", P, 138, ""}, // já passou
	} {
		if g := acha(c.pista, c.carro, c.volta, pv); g != c.quer {
			t.Errorf("%+v: %q", c, g)
		}
	}
	com := func(mais ...Prova) string {
		return acha("Daytona International Speedway", P, 105, append(append([]Prova{}, pv...), mais...))
	}
	js, err = os.ReadFile("../public/carros.js")
	if err != nil {
		t.Fatal(err)
	}
	juntaCarros(evs, string(js))
	for _, e := range evs {
		if len(e.Carros) == 0 {
			t.Log("evento sem lista de carros: ", e.ID)
		}
	}
	for carro, quer := range map[string]string{"Ferrari 499P": "a", "Cadillac V-Series.R GTP": "a", "Ferrari 296 GT3": "a", P: "a", "BMW M4 GT3 EVO": "a", "Mazda MX-5 Cup": ""} {
		if g := acha("Daytona International Speedway", carro, 96, pv); g != quer {
			t.Errorf("%s: %q", carro, g)
		}
	}
	if g := com(Prova{"0b", "Daytona 24", "daytona24", P, 1e12, 104, 24, nil}, Prova{"z", "Daytona 24", "daytona24", P, 1e12, 104, 24, nil}); g != "0b" {
		t.Error("dois carros no mesmo evento deveriam dar o menor id:", g)
	}
	if g := com(Prova{"d", "Daytona 24 treino", "", P, 1e12, 104, 6, nil}); g != "" {
		t.Error("eventos diferentes deveriam ficar sem ligação:", g)
	}
}

func TestMemoria(t *testing.T) {
	m := make([]byte, 4096)
	p := func(o, v int) { binary.LittleEndian.PutUint32(m[o:], uint32(int32(v))) }
	for o, v := range map[int]int{4: 1, 24: 1, 28: 200, 32: 3, 36: 16, 48: 5, 52: 1000, 64: 7, 68: 1100, 80: 6, 84: 1200} {
		p(o, v)
	}
	p(200, 4)
	p(204, 8)
	copy(m[216:], "FuelLevel")
	binary.LittleEndian.PutUint32(m[1108:], math.Float32bits(42.5))
	tl := &Telemetria{mem: m}
	if !tl.Conectado() || !tl.Atualiza() || tl.n("FuelLevel") != 42.5 {
		t.Fatal(tl.n("FuelLevel"))
	}
	p(68, 1<<30) // endereço absurdo não pode derrubar o programa
	if tl.Atualiza() {
		t.Fatal("aceitou endereço fora da memória")
	}
}

func TestEnvio(t *testing.T) {
	existe, pedidos := false, []string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/token") {
			w.Write([]byte(`{"id_token":"i","refresh_token":"r2","user_id":"u1","expires_in":"3600"}`))
			return
		}
		q := r.URL.Query()
		pedidos = append(pedidos, q.Get("currentDocument.exists"))
		var d map[string]any
		json.NewDecoder(r.Body).Decode(&d)
		novo := q.Get("currentDocument.exists") == "false"
		if novo == existe {
			w.WriteHeader(map[bool]int{true: 409, false: 404}[existe])
			return
		}
		if !novo && strings.Contains(r.URL.RawQuery, "fieldPaths=prova") {
			t.Error("a atualização mexeu na prova")
		}
		if novo && texto(d, "piloto") != "p1" {
			t.Error("piloto")
		}
		existe = true
		w.Write([]byte(`{}`))
	}))
	defer s.Close()
	enderecoToken, enderecoBanco, chaveFixa = s.URL, s.URL, "k"
	n, guardada := novaNuvem("r1"), ""
	n.Trocou = func(c string) { guardada = c }
	se := &Sessao{ID: "x", Quando: time.Now().UnixMilli()}
	for i := 0; i < 3; i++ {
		se.Voltas = append(se.Voltas, Volta{T: 100, C: 3, Cond: "dia", Ok: true})
	}
	if err := n.Entra(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := n.Envia(se, "p1", nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	existe = false // apagado no app
	n.Envia(se, "p1", nil, nil)
	n.Envia(se, "p1", nil, nil)
	if got := strings.Join(pedidos, ","); got != "false,true,true" || se.Enviados["dia"] != "apagado" || guardada != "r2" {
		t.Fatal(got, se.Enviados, guardada)
	}
}

func TestVersaoNova(t *testing.T) {
	for _, c := range []struct {
		nova, atual string
		quer        bool
	}{{"1.2.1", "1.2.0", true}, {"1.10.0", "1.9.9", true}, {"1.2.0", "1.2.0", false}, {"1.1.9", "1.2.0", false}, {"2", "1.2.0", false}, {"1.3.0", "dev", false}, {"1.-3.0", "1.0.0", false}} {
		if maisNova(c.nova, c.atual) != c.quer {
			t.Errorf("%+v", c)
		}
	}
	corpo, resposta := "programa novo", ""
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/programa.json" {
			w.Write([]byte(resposta))
			return
		}
		w.Write([]byte(corpo))
	}))
	defer s.Close()
	velhoApp, velhaVersao := enderecoApp, versao
	defer func() { enderecoApp, versao = velhoApp, velhaVersao }()
	enderecoApp, versao = s.URL, "1.2.0"
	soma := sha256.Sum256([]byte(corpo))
	aviso := func(url string) string {
		return fmt.Sprintf(`{"versao":"1.2.1","url":"%s","sha256":"%x","tamanho":%d}`, url, soma, len(corpo))
	}
	resposta = aviso(s.URL + "/x.exe")
	v, err := procuraVersao(s.Client(), "")
	if err != nil || v == nil {
		t.Fatal(v, err)
	}
	arq := t.TempDir() + "/x.exe"
	if err := baixaVersao(s.Client(), v, arq); err != nil {
		t.Fatal(err)
	}
	for _, ruim := range []string{"programa n0vo", "programa novo e mais", "prog"} {
		corpo = ruim
		if err := baixaVersao(s.Client(), v, arq); err == nil {
			t.Error("aceitou arquivo trocado: ", ruim)
		}
		if _, err := os.Stat(arq); err == nil {
			t.Error("deixou no disco o arquivo trocado")
		}
	}
	resposta = `{"versao":"1.2.1","url":"` + s.URL + `"}`
	if _, err := procuraVersao(s.Client(), ""); err == nil {
		t.Error("aceitou aviso sem impressão digital")
	}
}

func TestVersaoPublicada(t *testing.T) {
	avisos := map[string]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a := avisos[r.URL.Path]; a != "" {
			w.Write([]byte(a))
		} else {
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	velhoApp, velhaVersao := enderecoApp, versao
	defer func() { enderecoApp, versao = velhoApp, velhaVersao }()
	enderecoApp, versao = s.URL, "1.5.0"
	for _, c := range [][4]string{ // do time, nova, publicada, esperada
		{"1.5.0", "1.6.0", "", ""},           // ainda não publicada
		{"1.5.0", "1.6.0", "1.6.0", "1.6.0"}, // publicada
		{"1.5.0", "1.7.0", "1.6.0", ""},      // o clique vale para uma versão só
		{"1.6.0", "1.7.0", "1.6.0", "1.6.0"}, // a do time continua chegando
		{"1.7.0", "1.6.0", "1.6.0", "1.7.0"}, // entre as duas, a mais nova
		{"1.5.0", "1.4.0", "1.4.0", ""},      // nunca volta
		{"1.6.0", "", "1.7.0", "1.6.0"},      // sem aviso da nova
		{"1.6.0", "{", "1.7.0", "1.6.0"},     // aviso quebrado não impede a do time
	} {
		avisos = map[string]string{}
		for i, arq := range []string{"/programa.json", "/programa-nova.json"} {
			if c[i] != "" {
				avisos[arq] = fmt.Sprintf(`{"versao":"%s","url":"%s/x","sha256":"%064d","tamanho":9}`, c[i], s.URL, 1)
			}
		}
		if c[1] == "{" {
			avisos["/programa-nova.json"] = "{"
		}
		v, err := procuraVersao(s.Client(), c[2])
		if err != nil || (v == nil) != (c[3] == "") || v != nil && v.Versao != c[3] {
			t.Error(c, v, err)
		}
	}
}

// A página de transparência precisa citar tudo o que o código lê, envia e acessa
func TestTransparencia(t *testing.T) {
	cita := func(x string) {
		if !strings.Contains(transparencia, "<code>"+x+"</code>") {
			t.Errorf("a página não cita %s. Se o programa passou a ler ou enviar algo novo, mude também numeroTermo", x)
		}
	}
	for k := range registro(&Sessao{Tanque: 90}, Resumo{}, "u", "p", "") {
		cita(k)
	}
	l := []Tracado{{Q: 1, T: 100}}
	for k := range resumoTracados(&Tracados{}, "u", "p", l, false) {
		cita(k)
	}
	vs := voltasTracadas(l, "")
	for k := range vs {
		cita(k)
	}
	for k := range vs["voltas"].([]any)[0].(map[string]any) {
		cita(k)
	}
	b := &Blap{T: 100, Pontos: []Ponto{{P: 0, T: 0}, {P: 1, T: 100}}}
	for k := range referencia(b, &Tracados{Comp: 4000}, "u", "x") {
		cita(k)
	}
	for k := range camposRating(&Rating{Carteira: "x"}) {
		cita(k)
	}
	for _, e := range []string{"pista", "box"} {
		for k := range (&Vivo{estado: e, voltaPv: 100, consPv: 3, ant: Amostra{Litros: 50}}).sinal(1, "u", "p", 0) {
			cita(k)
		}
	}
	pv := map[string]any{"largadaReal": int64(1), "escala": []any{map[string]any{"p": "x"}}}
	for _, r := range []map[string]any{aplica(map[string]any{}, Fato{Tipo: "largou"}, "p", 0), aplica(pv, Fato{Tipo: "assumiu", Box: true, Em: 1e7, Total: 9}, "p", 3), aplica(pv, Fato{Tipo: "parou", Fim: 1e6, Batida: true}, "p", 3)} {
		for k := range r {
			cita(k)
		}
		for _, x := range lista(r["reais"]) {
			for k := range mapa(x) {
				cita(k)
			}
		}
	}
	u := aplica(map[string]any{"largadaReal": int64(1), "reais": []any{map[string]any{"p": "p", "fim": int64(5), "batida": true}}}, Fato{Tipo: "saiu", Em: 9}, "p", 0)
	for k := range mapa(lista(u["reais"])[0]) {
		cita(k)
	}
	cita("prova")
	var fonte string
	for _, arq := range []string{"irsdk.go", "nuvem.go", "nucleo.go", "ligar.go", "atualiza.go", "tracado.go", "referencia.go", "aovivo.go"} {
		b, err := os.ReadFile(arq)
		if err != nil {
			t.Fatal(err)
		}
		fonte += string(b)
	}
	vars := regexp.MustCompile(`t\.(?:n|Num)\("(\w+)"\)`).FindAllStringSubmatch(fonte, -1)
	hosts := regexp.MustCompile(`https://([\w.-]+)`).FindAllStringSubmatch(fonte, -1)
	if len(vars) < 15 || len(hosts) < 3 {
		t.Fatal(len(vars), len(hosts))
	}
	for _, m := range append(vars, hosts...) {
		cita(m[1])
	}
}
