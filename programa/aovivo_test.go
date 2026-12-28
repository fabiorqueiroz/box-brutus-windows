package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// bancoFalso guarda documentos no formato do Firestore, com máscara de campos e trava por hora de mudança
type bancoFalso struct {
	docs  map[string]map[string]any
	vez   int
	cai   bool
	antes func(doc string) // roda antes de aceitar uma gravação, para fingir outra pessoa mexendo
	foi   []map[string]any
	agora func() int64
}

func (b *bancoFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if b.cai {
		w.WriteHeader(503)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/v1/token") {
		uid := r.FormValue("refresh_token")
		fmt.Fprintf(w, `{"id_token":"t-%s","refresh_token":"%s","user_id":"%s","expires_in":"360000"}`, uid, uid, uid)
		return
	}
	if r.URL.Path == "/eventos.js" {
		return
	}
	if r.URL.Path == "/sinal" {
		b.foi = append(b.foi, map[string]any{"t": b.agora(), "vivo": simples(b.docs["vivo/r"]), "prova": simples(b.docs["provas/r"])})
		w.Write([]byte("{}"))
		return
	}
	_, doc, _ := strings.Cut(r.URL.Path, "/documents/")
	if r.Method == "GET" {
		if !strings.Contains(doc, "/") {
			var l []any
			for k, d := range b.docs {
				if strings.HasPrefix(k, doc+"/") {
					l = append(l, d)
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"documents": l})
		} else if b.docs[doc] == nil {
			w.WriteHeader(404)
		} else {
			json.NewEncoder(w).Encode(b.docs[doc])
		}
		return
	}
	if b.antes != nil {
		b.antes(doc)
	}
	var d map[string]any
	json.NewDecoder(r.Body).Decode(&d)
	velho := b.docs[doc]
	if t := r.URL.Query().Get("currentDocument.updateTime"); t != "" && (velho == nil || velho["updateTime"] != t) {
		w.WriteHeader(400)
		w.Write([]byte(`{"error":{"status":"FAILED_PRECONDITION"}}`))
		return
	}
	novo, _ := d["fields"].(map[string]any)
	if m := r.URL.Query()["updateMask.fieldPaths"]; len(m) > 0 && velho != nil {
		junto := map[string]any{}
		for k, v := range velho["fields"].(map[string]any) {
			junto[k] = v
		}
		for _, k := range m {
			junto[k] = novo[k]
		}
		novo = junto
	}
	b.poe(doc, novo)
	json.NewEncoder(w).Encode(b.docs[doc])
}

func (b *bancoFalso) poe(doc string, f map[string]any) {
	b.vez++
	x, _ := json.Marshal(map[string]any{"name": "x/documents/" + doc, "updateTime": fmt.Sprint(b.vez), "fields": f})
	var c map[string]any
	json.Unmarshal(x, &c)
	b.docs[doc] = c
}

func (b *bancoFalso) prova() map[string]any { return simples(b.docs["provas/r"]) }

// corrida simula um carro numa prova de equipe, uma leitura por segundo, com um programa por piloto
type corrida struct {
	t      *testing.T
	b      *bancoFalso
	agora  int64
	a      Amostra
	quem   string
	pcs    map[string]*Nucleo
	tx     map[string]*Transmissor
	ult    map[string]int64
	mudos  map[string]bool
	semApp map[string]bool
}

const cons, voltaS = 3.1, 105.0

func novaCorrida(t *testing.T, escala ...string) *corrida {
	c := &corrida{t: t, agora: 1_800_000_000_000, pcs: map[string]*Nucleo{}, tx: map[string]*Transmissor{}, ult: map[string]int64{}, mudos: map[string]bool{}, semApp: map[string]bool{}}
	c.b = &bancoFalso{docs: map[string]map[string]any{}, agora: func() int64 { return c.agora }}
	s := httptest.NewServer(c.b)
	velho, relogioVelho := []string{enderecoApp, enderecoToken, enderecoBanco, chaveFixa}, relogio
	enderecoApp, enderecoToken, enderecoBanco, chaveFixa = s.URL, s.URL, s.URL, "k"
	relogio = func() int64 { return c.agora }
	t.Cleanup(func() {
		s.Close()
		enderecoApp, enderecoToken, enderecoBanco, chaveFixa, relogio = velho[0], velho[1], velho[2], velho[3], relogioVelho
	})
	corre, esc := map[string]any{}, []any{}
	for _, p := range escala {
		esc = append(esc, map[string]any{"p": p})
		corre[p] = true
	}
	c.b.poe("provas/r", campos(map[string]any{"nome": "R", "largada": c.agora + 60_000, "dur": 3.0, "volta": voltaS, "cons": cons, "reserva": 1.0, "time": "266629", "corre": corre, "escala": esc, "fora": nil}))
	i := 0
	for p := range corre {
		i++
		c.b.poe("membros/"+p, campos(map[string]any{"nome": p, "status": "ativo", "piloto": p, "iracing": fmt.Sprint(1000 + i), "papel": "piloto"}))
		in := Info{SubSessao: 7, Cliente: 1000 + i, Modo: "full", Pista: "Pista", Equipe: true, TimeID: 266629, Tipos: map[int]string{2: "Race"}}
		c.pcs[p] = &Nucleo{info: in, pulso: make(chan struct{}, 1)}
		c.tx[p] = &Transmissor{Nuvem: novaNuvem(p), Alertas: s.URL}
	}
	c.a = Amostra{Unica: 1, Num: 2, Litros: 97, Estado: 3, Resta: 3 * 3600, Voltas: 0, Pos: .98}
	return c
}

// passa um segundo com cada programa lendo o iRacing do seu PC
func (c *corrida) passo() {
	c.agora += 1000
	c.a.T++
	if c.a.Estado == 4 {
		c.a.Resta = max(-1, c.a.Resta-1)
	}
	for p, n := range c.pcs {
		if c.mudos[p] || c.semApp[p] {
			continue
		}
		a := c.a
		a.Pilotando = p == c.quem
		if !a.Pilotando {
			a.Litros = 0 // não se sabe o que o iRacing mostra a quem está fora do carro: o programa não pode depender disso
		}
		n.vivo.Le(a, n.info, c.agora)
		n.vivoEm = c.agora
	}
	for p, n := range c.pcs {
		if c.semApp[p] || c.mudos[p] {
			continue
		}
		if n.vivo.mudou || c.agora-c.ult[p] >= 60_000 {
			n.vivo.mudou = false
			c.ult[p] = c.agora
			if c.tx[p].Manda(n) {
				c.ult[p] -= 50_000
			}
		}
	}
}
func (c *corrida) anda(seg int) {
	for ; seg > 0; seg-- {
		c.a.Pos += 1 / voltaS
		c.a.Litros -= cons / voltaS
		if c.a.Pos >= 1 {
			c.a.Pos--
			c.a.Voltas++
		}
		c.passo()
	}
}
func (c *corrida) voltas(n int) { // até o fim da volta n, já na entrada do box
	for fim := c.a.Voltas + n; !(c.a.Voltas == fim-1 && c.a.Pos > .96); {
		c.anda(1)
	}
}
func (c *corrida) parado(seg int) {
	for ; seg > 0; seg-- {
		c.passo()
	}
}
func (c *corrida) para(novo string, litros, reparo float64) {
	c.a.Box = true
	c.anda(6) // cruza a linha dentro do box
	for c.a.Reparo = reparo; c.a.Reparo > 0; c.a.Reparo-- {
		c.passo()
	}
	for ; litros > 0; litros -= 2.5 {
		c.a.Litros += 2.5
		c.passo()
	}
	if novo != "" {
		c.quem = ""
		c.parado(8)
		c.quem = novo
		c.parado(25)
	}
	c.a.Box = false
	c.anda(3)
}
func (c *corrida) larga(p string) {
	c.quem = p
	c.parado(60)
	c.a.Estado = 4
}
func (c *corrida) reais() (l []map[string]any) {
	for _, r := range lista(c.b.prova()["reais"]) {
		l = append(l, mapa(r))
	}
	return
}

func TestCorridaInteira(t *testing.T) {
	c := novaCorrida(t, "ana", "ana", "bia", "caio", "bia", "caio")
	c.larga("ana")
	c.anda(1)
	if l := num(c.b.prova()["largadaReal"]); l != float64(c.agora) {
		t.Fatal("largada", l, c.agora)
	}
	verde := c.agora
	c.voltas(20)
	v := simples(c.b.docs["vivo/r"])
	if v["estado"] != "pista" || num(v["voltas"]) < 18 || num(v["cons"]) < 3.05 || num(v["cons"]) > 3.15 || num(v["resta"]) < 11 || num(v["resta"]) > 12 {
		t.Fatal(v)
	}
	// Com 97 L, reserva de 1 L e 3,1 L por volta dá para 30 voltas a partir da linha
	if fim := num(v["fim"]) - float64(verde); fim < 30*voltaS*1000 || fim > 32*voltaS*1000 {
		t.Fatal("previsão", fim/1000/voltaS)
	}
	c.voltas(11) // para no plano e segue ana
	c.para("", 90, 0)
	r := c.reais()
	if len(r) != 1 || r[0]["p"] != "ana" || r[0]["motivo"] != "plano" || r[0]["auto"] != true || num(r[0]["voltas"]) < 30 || num(r[0]["voltas"]) > 32 || num(r[0]["saida"]) == 0 || num(r[0]["parado"]) < 40 {
		t.Fatal(r)
	}
	c.voltas(20) // duas a mais que o combinado no tanque, mas cedo: ainda dava para umas 9
	c.para("bia", 90, 0)
	r = c.reais()
	if len(r) != 2 || r[1]["motivo"] != "cedo" || r[1]["p"] != "ana" || num(r[1]["ini"]) != num(r[0]["saida"]) {
		t.Fatal(r)
	}
	if v = simples(c.b.docs["vivo/r"]); v["piloto"] != "bia" || num(v["n"]) != 2 || v["estado"] != "pista" {
		t.Fatal(v)
	}
	c.voltas(8)
	c.a.Reboque = true
	c.parado(40)
	if v = simples(c.b.docs["vivo/r"]); v["estado"] != "reboque" || v["batida"] != true {
		t.Fatal(v)
	}
	c.a.Reboque, c.a.Pos = false, .96
	c.para("", 25, 300)
	r = c.reais()
	if len(r) != 3 || r[2]["batida"] != true || r[2]["motivo"] != "batida" || r[2]["voltou"] != true || num(r[2]["prev"]) != 5 || r[2]["p"] != "bia" {
		t.Fatal(r)
	}
	// A escala previa caio, mas bia seguiu no carro
	if e := mapa(lista(c.b.prova()["escala"])[3]); e["p"] != "caio" {
		t.Log("escala no meio do stint: ", e)
	}
	// Punição: passa pelo box sem abastecer. O stint continua
	c.voltas(5)
	c.para("", 0, 0)
	if len(c.reais()) != 3 {
		t.Fatal("a passagem pelo box não encerra o stint", c.reais())
	}
	for c.a.Resta > 0 {
		if c.a.Litros < 8 {
			c.voltas(1)
			c.para("", 85, 0)
		}
		c.anda(1)
	}
	c.a.Estado = 5
	c.anda(3)
	r = c.reais()
	if v = simples(c.b.docs["vivo/r"]); v["estado"] != "fim" || r[len(r)-1]["motivo"] != "plano" {
		t.Fatal(v, r)
	}
	soma := 0.0
	for _, x := range r {
		soma += num(x["voltas"])
	}
	if d := soma - float64(c.a.Voltas); d < -2 || d > 2 {
		t.Fatal("voltas registradas", soma, "dadas", c.a.Voltas)
	}
	if n := len(c.b.foi); n > 280 {
		t.Fatal("sinais demais", n)
	}
	if arq := os.Getenv("SAIDA_CORRIDA"); arq != "" {
		b, _ := json.Marshal(c.b.foi)
		os.WriteFile(arq, b, 0o600)
	}
}

func TestColegaSemPrograma(t *testing.T) {
	c := novaCorrida(t, "ana", "bia", "ana")
	c.semApp["ana"] = true
	c.larga("ana")
	c.voltas(30)
	c.para("bia", 90, 0)
	pv, r := c.b.prova(), c.reais()
	if l := num(pv["largadaReal"]); l < 1_800_000_050_000 || l > 1_800_000_070_000 {
		t.Fatal("a largada deveria sair do relógio da sessão", l)
	}
	if len(r) != 1 || r[0]["p"] != "ana" || r[0]["estimado"] != true || num(r[0]["voltas"]) < 29 || num(r[0]["voltas"]) > 31 {
		t.Fatal(r)
	}
	if v := simples(c.b.docs["vivo/r"]); v["piloto"] != "bia" || num(v["n"]) != 1 {
		t.Fatal(v)
	}
}

func TestQuedasEDisputas(t *testing.T) {
	c := novaCorrida(t, "ana", "bia", "ana")
	c.larga("ana")
	c.voltas(10)
	// Sem internet durante a parada inteira: nada se perde
	c.b.cai = true
	c.voltas(20)
	c.para("", 90, 0)
	c.anda(120)
	if len(c.reais()) != 0 {
		t.Fatal("não havia rede")
	}
	c.b.cai = false
	c.anda(30)
	if r := c.reais(); len(r) != 1 || num(r[0]["saida"]) == 0 {
		t.Fatal(r)
	}
	// Alguém muda a prova no meio da gravação: a mudança dele fica
	uma := true
	c.b.antes = func(doc string) {
		if uma && doc == "provas/r" {
			uma = false
			f := c.b.docs[doc]["fields"].(map[string]any)
			f["obs"] = paraBanco("do chefe")
			c.b.poe(doc, f)
		}
	}
	c.voltas(28)
	c.para("", 90, 0)
	if r := c.reais(); len(r) != 2 || c.b.prova()["obs"] != "do chefe" {
		t.Fatal(r, c.b.prova()["obs"])
	}
	// Alguém tocou em "Entrou no box" antes do programa: fica um registro só
	c.voltas(28)
	f := c.b.docs["provas/r"]["fields"].(map[string]any)
	l := append(lista(c.b.prova()["reais"]), map[string]any{"p": "ana", "ini": num(c.reais()[1]["saida"]), "fim": c.agora, "voltas": 27})
	f["reais"] = paraBanco(l)
	c.b.poe("provas/r", f)
	c.para("", 90, 0)
	if r := c.reais(); len(r) != 3 || r[2]["auto"] != true || num(r[2]["saida"]) == 0 {
		t.Fatal(r)
	}
}

func TestProgramaReaberto(t *testing.T) {
	c := novaCorrida(t, "ana", "bia")
	c.larga("ana")
	c.voltas(12)
	antes := simples(c.b.docs["vivo/r"])
	c.pcs["ana"].vivo = Vivo{}
	c.tx["ana"] = &Transmissor{Nuvem: novaNuvem("ana")}
	c.anda(90)
	v := simples(c.b.docs["vivo/r"])
	if num(v["ini"]) != num(antes["ini"]) || num(v["voltas"]) < num(antes["voltas"]) || num(v["voltas"]) > num(antes["voltas"])+2 {
		t.Fatal(antes, v)
	}
}

func TestIRacingFechaEJogoErrado(t *testing.T) {
	c := novaCorrida(t, "ana", "bia")
	c.larga("ana")
	c.voltas(3)
	c.mudos["ana"] = true // a captura parou
	c.anda(20)
	c.tx["ana"].Manda(c.pcs["ana"])
	if v := simples(c.b.docs["vivo/r"]); v["estado"] != "fora" || v["box"] != false {
		t.Fatal(v)
	}
	// O carro parado no meio da pista
	c = novaCorrida(t, "ana", "bia")
	c.larga("ana")
	c.voltas(3)
	c.parado(40)
	if v := simples(c.b.docs["vivo/r"]); v["estado"] != "parado" {
		t.Fatal(v)
	}
	c.anda(5)
	if v := simples(c.b.docs["vivo/r"]); v["estado"] != "pista" {
		t.Fatal(v)
	}
	// Fora de corrida de equipe, nada sai do PC
	for nome, muda := range map[string]func(*Info){"sozinho": func(i *Info) { i.Equipe = false }, "treino": func(i *Info) { i.Tipos = map[int]string{2: "Practice"} },
		"outro time": func(i *Info) { i.TimeID = 5 }, "replay": func(i *Info) { i.Modo = "replay" }, "conta de outra pessoa": func(i *Info) { i.Cliente = 1 }} {
		c = novaCorrida(t, "ana", "bia")
		muda(&c.pcs["ana"].info)
		c.larga("ana")
		c.voltas(3)
		if c.b.docs["vivo/r"] != nil || c.b.prova()["largadaReal"] != nil {
			t.Error("não devia enviar: ", nome)
		}
	}
}

func TestProvaAoVivo(t *testing.T) {
	agora := float64(time.Now().UnixMilli())
	p := func(id, time string, corre bool) Prova {
		return Prova{ID: id, Largada: agora, Dur: 6, Campos: map[string]any{"time": time, "corre": map[string]any{"ana": corre}}}
	}
	in := Info{Pista: "X", TimeID: 1}
	for _, x := range []struct {
		l    []Prova
		quer string
	}{{[]Prova{p("a", "1", true), p("b", "2", true)}, "a"}, {[]Prova{p("a", "", true), p("b", "", false)}, "a"}, {[]Prova{p("a", "", true), p("b", "", true)}, ""}, {[]Prova{p("b", "2", true)}, ""}, {nil, ""}} {
		if g, _ := provaAoVivo(x.l, nil, in, "Race", "ana", agora); g.ID != x.quer {
			t.Error(x.quer, g.ID)
		}
	}
	if _, ok := provaAoVivo([]Prova{p("a", "1", true)}, nil, in, "Race", "ana", agora+8*36e5); ok {
		t.Error("a prova já acabou")
	}
}

// Visto nas gravações reais: ao sentar no carro, a primeira leitura ainda diz que ele está na pista. E quem volta
// direto ao box aparece já com o tanque cheio
func TestLeiturasDoBox(t *testing.T) {
	in := Info{SubSessao: 7, Equipe: true, Modo: "full"}
	v := Vivo{voltaPv: 105, consPv: 3, reserva: 1}
	var agora int64
	le := func(s int, a Amostra) {
		for range s * 4 {
			agora += 250
			a.Estado, a.T, a.Resta, a.Pos = 4, float64(agora)/1000, 7200, a.Pos+.001
			v.Le(a, in, agora)
		}
	}
	le(5, Amostra{Litros: 100})
	v.Le(Amostra{Estado: 4, Pilotando: true, Litros: 40, Voltas: 20}, in, agora+10)
	le(10, Amostra{Pilotando: true, Box: true, Litros: 40, Voltas: 20})
	le(10, Amostra{Pilotando: true, Box: true, Litros: 97, Voltas: 20})
	le(60, Amostra{Pilotando: true, Litros: 96, Voltas: 20})
	if len(v.fatos) != 2 || v.fatos[0].Tipo != "assumiu" || !v.fatos[0].Box || v.fatos[1].Tipo != "saiu" {
		t.Fatalf("entrada no box: %+v", v.fatos)
	}
	le(60, Amostra{Pilotando: true, Litros: 61, Voltas: 21})
	le(3, Amostra{Pilotando: true, Box: true, Litros: 97, Voltas: 21})
	if f := v.fatos[len(v.fatos)-1]; f.Tipo != "parou" || !f.Cedo || f.Litros != 61 {
		t.Fatalf("volta direta ao box: %+v", f)
	}
}
