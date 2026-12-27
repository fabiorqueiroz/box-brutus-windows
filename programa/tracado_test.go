package main

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// anda simula uma volta de `dur` segundos com 60 leituras por segundo
func anda(dur float64) (s []Ponto) {
	for i := -1; float64(i-1)/60 <= dur; i++ {
		p := float64(i) / 60 / dur
		s = append(s, Ponto{P: p, T: 500 + float64(i)/60, V: 150 + 90*math.Sin(p*30), F: math.Max(0, math.Sin(p*30+2)), A: math.Max(0, -math.Sin(p*30+2)),
			D: 80 * math.Cos(p*20), R: p * 2 * math.Pi, M: 1 + int(p*5)})
	}
	return
}

// O app precisa ler o que o programa grava: o leitor de verdade confere ponto a ponto
func TestMesmoFormatoDoApp(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("sem node")
	}
	if _, err := os.Stat("../public/telemetria.js"); err != nil {
		t.Skip("sem o leitor do app")
	}
	s, n := anda(104.321), quantosPontos(5730)
	d, rumo, ok := traca(s, n, 104.321)
	if !ok || n != 573 || len(d) != n*10 || len(rumo) != n*2 {
		t.Fatal(ok, n, len(d), len(rumo))
	}
	b, _ := json.Marshal(map[string]any{"s": s, "n": n, "d": d, "rumo": rumo})
	c := exec.Command(node, "-e", `
const T = require('../public/telemetria.js'), e = JSON.parse(require('fs').readFileSync(0)), k = x => e.s.map(p => p[x]);
if (T.pontos(5730) !== e.n || T.MAX !== 12) throw Error('pontos');
const R = T.reamostra({ p: k('P'), t: k('T'), v: k('V'), f: k('F'), a: k('A'), m: k('M'), d: k('D'), r: k('R') }, e.n), a = T.decodifica(T.codifica(R.c)), b = T.decodifica(e.d);
const folga = { t: .0051, v: .11, f: .017, a: .017, m: 0, d: 1.01 };
for (const x in folga) for (let i = 0; i < e.n; i++) if (!(Math.abs(a[x][i] - b[x][i]) <= folga[x])) throw Error(x + ' ' + i + ': ' + a[x][i] + ' e ' + b[x][i]);
const r = T.leRumo(e.rumo), q = T.leRumo(T.codRumo(R.c.r)); r.forEach((x, i) => { if (Math.abs(Math.sin((x - q[i]) / 2)) > .001) throw Error('rumo ' + i); });`)
	c.Stdin = strings.NewReader(string(b))
	if o, err := c.CombinedOutput(); err != nil {
		t.Fatal(string(o))
	}
	if _, _, ok := traca(s, n, 105); ok {
		t.Error("aceitou o traçado de outra volta")
	}
}

func TestJuntaTracados(t *testing.T) {
	novas := []Tracado{}
	for i := 0; i < 14; i++ {
		novas = append(novas, Tracado{Q: int64(i+2) * 1e5, T: 100})
	}
	l := junta([]Tracado{{Q: 1e5, T: 90}, {Q: 2e5 + 900, T: 95}}, novas)
	if len(l) != 12 || l[0].Q != 15e5 || l[11].T != 90 {
		t.Fatalf("%+v", l)
	}
}

// corre passa voltas pelo núcleo como a telemetria faria
func corre(n *Nucleo, voltas int, mexe func(v int, f float64, a *Amostra)) {
	a := Amostra{Unica: 1, T: 10, Litros: 100, Pilotando: true, Voltas: -1, Ultima: -1}
	const dur = 104.0
	passos := int(dur * 60)
	base := relogio()
	defer func(f func() int64) { relogio = f }(relogio)
	relogio = func() int64 { return base + int64(a.T*1000) }
	for v := 0; v < voltas; v++ {
		for i := 0; i < passos; i++ {
			f := float64(i) / float64(passos)
			a.Pos, a.T, a.Voltas, a.Box = f, 10+float64(v)*dur+f*dur, v-1, v == 0 && f < .5
			a.Litros -= .0005
			if v > 1 && f > .01 {
				a.Ultima = dur + float64(v%2)*.001
			}
			if mexe != nil {
				mexe(v, f, &a)
			}
			if n.tracar {
				n.tr.Le(a, Ponto{V: 200, A: 1, M: 4, R: f * 2 * math.Pi})
			}
			if x := n.col.Le(a); x != nil {
				n.guardaTracado(*x)
			}
		}
	}
}

func nucleoDeTeste(t *testing.T) *Nucleo {
	return &Nucleo{Pasta: t.TempDir(), acorda: make(chan struct{}, 1), Avisa: func(string, string) {},
		info: Info{Pista: "Daytona", Config: "Road", PistaID: 192, Carro: "Porsche", CarroID: 169, Cliente: 12345, Comp: 5730}}
}

func TestTracadoSoComSim(t *testing.T) {
	n := nucleoDeTeste(t)
	if r, s := respostaTracado(n.Pasta); r || s {
		t.Fatal("começou respondido")
	}
	corre(n, 5, nil)
	if _, err := os.Stat(n.pastaTracados()); err == nil {
		t.Fatal("guardou traçado sem o sim")
	}
	n.LigaTracado(true)
	if r, s := respostaTracado(n.Pasta); !r || !s {
		t.Fatal("não lembrou o sim")
	}
	// Voltas 0 (box), 1, 2 (incidente), 3 (reposicionada), 4, 5; a 6 não fecha
	corre(n, 7, func(v int, f float64, a *Amostra) {
		if v == 2 && f > .5 {
			a.Inc = 1
		}
		if v == 3 && f > .5 && f < .8 {
			a.Pos -= .3
		}
	})
	arqs, _ := filepath.Glob(filepath.Join(n.pastaTracados(), "*"))
	if len(arqs) != 1 {
		t.Fatal(arqs)
	}
	x, err := leTracados(arqs[0])
	if err != nil || x.chave() != "192_169_dia" || x.Pista != "Daytona (Road)" || len(x.Voltas) != 3 || len(x.Voltas[0].D) != 5730 {
		t.Fatal(err, x.chave(), x.Pista, len(x.Voltas))
	}
	n.LigaTracado(false)
	if _, err := os.Stat(n.pastaTracados()); err == nil {
		t.Fatal("desligar não apagou o que esperava")
	}
	if r, s := respostaTracado(n.Pasta); !r || s {
		t.Fatal("não lembrou o não")
	}
}

func TestEnvioDoTracado(t *testing.T) {
	banco, pedidos, pref := map[string]map[string]any{}, []string{}, `{"fields":{"aberto":{"booleanValue":true}}}`
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/token") {
			w.Write([]byte(`{"id_token":"i","refresh_token":"r","user_id":"u1","expires_in":"3600"}`))
			return
		}
		_, doc, _ := strings.Cut(r.URL.Path, "/documents/")
		if r.Method == "GET" {
			if doc == "preferencias/u1" {
				w.Write([]byte(pref))
			} else if banco[doc] == nil {
				w.WriteHeader(404)
			} else {
				json.NewEncoder(w).Encode(banco[doc])
			}
			return
		}
		q := r.URL.Query()
		if e := q.Get("currentDocument.exists"); e == "true" && banco[doc] == nil {
			w.WriteHeader(404)
			return
		} else if e == "false" && banco[doc] != nil {
			w.WriteHeader(409)
			return
		}
		var d map[string]any
		json.NewDecoder(r.Body).Decode(&d)
		d["updateTime"] = "2026-01-01T00:00:00Z"
		if banco[doc] != nil && !strings.HasSuffix(doc, "voltas") && (logico(d, "aberto") || strings.Contains(r.URL.RawQuery, "fieldPaths=aberto")) {
			t.Error("mexeu em quem pode ver")
		}
		banco[doc], pedidos = d, append(pedidos, doc)
		w.Write([]byte(`{}`))
	}))
	defer s.Close()
	velho := [3]string{enderecoToken, enderecoBanco, chaveFixa}
	defer func() { enderecoToken, enderecoBanco, chaveFixa = velho[0], velho[1], velho[2] }()
	enderecoToken, enderecoBanco, chaveFixa = s.URL, s.URL, "k"
	n := nucleoDeTeste(t)
	n.Nuvem = novaNuvem("r")
	n.LigaTracado(true)
	poe := func(q int64, tempo float64) {
		x := &Tracados{Cliente: 12345, PistaID: 192, CarroID: 169, Cond: "dia", Comp: 5730, Voltas: []Tracado{{Q: q, T: tempo, D: strings.Repeat("A", 5730)}}}
		if err := salvaTracados(filepath.Join(n.pastaTracados(), "12345_192_169_dia.json"), x); err != nil {
			t.Fatal(err)
		}
	}
	const resumo, voltas = "telemetria/u1_192_169_dia", "telemetria/u1_192_169_dia/dados/voltas"
	m := Membro{Piloto: "p1", IRacing: "999"}
	poe(1e6, 100)
	n.enviaTracados(m)
	if len(pedidos) != 0 {
		t.Fatal("enviou a volta de outra pessoa")
	}
	m.IRacing = "12345"
	if n.enviaTracados(m) || strings.Join(pedidos, ",") != voltas+","+resumo || !logico(banco[resumo], "aberto") {
		t.Fatal(pedidos)
	}
	if a, _ := filepath.Glob(n.pastaTracados() + "/*"); len(a) != 0 {
		t.Fatal("não tirou da espera o que já foi")
	}
	poe(2e6, 99)
	if !n.enviaTracados(m) || len(pedidos) != 2 {
		t.Fatal("não esperou os 5 minutos")
	}
	n.tracouEm = time.Time{}
	if n.enviaTracados(m) || numero(banco[resumo], "qtd") != 2 || numero(banco[resumo], "melhor") != 99 || len(lidasDoBanco(banco[voltas], 5730)) != 2 {
		t.Fatalf("%v", banco[resumo])
	}
	if x := textoEnvios(n.Nuvem.Envios, time.Now()); len(x) > 5000 || !strings.Contains(x, "de 5730 letras") {
		t.Fatal(x)
	}
	n.LigaTracado(false)
	poe(3e6, 98)
	n.tracouEm = time.Time{}
	if n.enviaTracados(m); len(pedidos) != 4 {
		t.Fatal("enviou depois do não")
	}
}
