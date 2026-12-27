package main

import (
	"encoding/binary"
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

// fazBlap monta um .blap de mentira, de dois setores e um ponto a cada 2 m, com a estrutura vista num arquivo real da versão 3
func fazBlap(cliente, carro int, comp float64, vel func(p float64) float64) []byte {
	n := int(comp / 2)
	t := make([]float64, n+1)
	for i := 1; i <= n; i++ {
		t[i] = t[i-1] + 2/(vel((float64(i)-.5)/float64(n))/3.6)
	}
	b := make([]byte, 1472+64+(n+2)*28)
	u := func(p, v int) { binary.LittleEndian.PutUint32(b[p:], uint32(v)) }
	f := func(p int, v float64) { binary.LittleEndian.PutUint32(b[p:], math.Float32bits(float32(v))) }
	copy(b, "BLAP")
	u(4, 3)
	u(12, cliente)
	u(140, carro)
	f(1460, t[n])
	u(1468, 2)
	o := 1536
	for k, s := range [][2]int{{0, n / 2}, {n / 2, n}} {
		q := 1472 + k*32
		f(q, float64(s[0]*2))
		f(q+4, float64(s[1]*2))
		u(q+8, s[1]-s[0]+1)
		f(q+24, t[s[1]]-t[s[0]])
		for i := s[0]; i <= s[1]; i, o = i+1, o+28 {
			f(o, t[i]-t[s[0]])
			f(o+8, float64(i)/float64(n)*6)
			b[o+24], b[o+25], b[o+27] = 200, 30, 5 // quarta marcha
		}
	}
	return b
}

func ritmo(p float64) float64 { return 170 + 70*math.Sin(p*25) }
func outro(p float64) float64 { return 170 + 70*math.Cos(p*41) }

func TestLeBlap(t *testing.T) {
	b := fazBlap(777, 169, 4000, ritmo)
	r, err := leBlap(b)
	if err != nil || r.Cliente != 777 || r.CarroID != 169 || r.Comp != 4000 || len(r.Pontos) != 2001 {
		t.Fatal(err, r)
	}
	for i := 5; i < 1990; i += 7 {
		if x := r.Pontos[i]; math.Abs(x.V-ritmo(x.P)) > 1.5 || x.M != 4 {
			t.Fatalf("%d: %v, devia ser %v", i, x.V, ritmo(x.P))
		}
	}
	for nome, muda := range map[string]func([]byte) []byte{
		"versão":   func(b []byte) []byte { b[4] = 4; return b },
		"cortado":  func(b []byte) []byte { return b[:len(b)-28] },
		"sobrando": func(b []byte) []byte { return append(b, 0) },
		"setores":  func(b []byte) []byte { b[1468] = 0xff; return b },
		"pontos":   func(b []byte) []byte { b[1483] = 0xff; return b },
		"vazio":    func(b []byte) []byte { return nil },
	} {
		if _, err := leBlap(muda(append([]byte{}, b...))); err == nil {
			t.Error("aceitou: ", nome)
		}
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("sem node")
	}
	if _, err := os.Stat("../public/telemetria.js"); err != nil {
		t.Skip("sem o leitor do app")
	}
	// O leitor do app e o do programa precisam concordar
	arq := filepath.Join(t.TempDir(), "x.blap")
	os.WriteFile(arq, b, 0o600)
	d, rumo, _ := traca(r.Pontos, 400, r.T)
	e, _ := json.Marshal(map[string]any{"arq": arq, "d": d, "rumo": rumo, "t": r.T})
	c := exec.Command(node, "-e", `
const fs = require('fs'), T = require('../public/telemetria.js'), e = JSON.parse(fs.readFileSync(0)), b = fs.readFileSync(e.arq), r = T.leBlap(b.buffer.slice(b.byteOffset, b.byteOffset + b.length));
if (r.cliente !== '777' || r.carroId !== 169 || Math.abs(r.t - e.t) > .001) throw Error('cabeçalho');
const x = T.decodifica(T.codifica(r.c)), y = T.decodifica(e.d), folga = { t: .0051, v: .11, f: .017, a: .017, d: 0 };
for (const k in folga) for (let i = 0; i < 400; i++) if (!(Math.abs(x[k][i] - y[k][i]) <= folga[k])) throw Error(k + ' ' + i + ': ' + x[k][i] + ' e ' + y[k][i]);
if (T.codRumo(r.c.r) !== e.rumo) T.leRumo(e.rumo).forEach((q, i) => { if (Math.abs(Math.sin((q - r.c.r[i]) / 2)) > .001) throw Error('rumo ' + i); });`)
	c.Stdin = strings.NewReader(string(e))
	if o, err := c.CombinedOutput(); err != nil {
		t.Fatal(string(o))
	}
}

func TestReferencias(t *testing.T) {
	banco, tentativas := map[string]map[string]any{}, 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/token") {
			w.Write([]byte(`{"id_token":"i","refresh_token":"r","user_id":"u1","expires_in":"3600"}`))
			return
		}
		_, doc, _ := strings.Cut(r.URL.Path, "/documents/")
		if r.Method == "GET" {
			if banco[doc] == nil {
				w.WriteHeader(403)
				return
			}
			json.NewEncoder(w).Encode(banco[doc])
			return
		}
		tentativas++
		if banco[doc] != nil { // as regras não deixam regravar
			w.WriteHeader(403)
			return
		}
		var d map[string]any
		json.NewDecoder(r.Body).Decode(&d)
		banco[doc] = d
		w.Write([]byte(`{}`))
	}))
	defer s.Close()
	velho := [3]string{enderecoToken, enderecoBanco, chaveFixa}
	defer func() { enderecoToken, enderecoBanco, chaveFixa = velho[0], velho[1], velho[2] }()
	enderecoToken, enderecoBanco, chaveFixa = s.URL, s.URL, "k"
	n := nucleoDeTeste(t)
	n.Nuvem, n.IRacing = novaNuvem("r"), t.TempDir()
	m := Membro{Piloto: "p1", IRacing: "12345"}
	poe := func(nome string, b []byte) {
		arq := filepath.Join(n.IRacing, filepath.FromSlash(nome))
		os.MkdirAll(filepath.Dir(arq), 0o700)
		if err := os.WriteFile(arq, b, 0o600); err != nil {
			t.Fatal(err)
		}
		antes := time.Now().Add(-time.Minute)
		os.Chtimes(arq, antes, antes)
	}
	pista := func(id int, comp float64, vel func(float64) float64) {
		b, _ := leBlap(fazBlap(1, 169, comp, vel))
		d, _, _ := traca(b.Pontos, quantosPontos(comp), b.T)
		n.guardaPista(&Tracados{Cliente: 12345, PistaID: id, CarroID: 169, Pista: "Pista", Carro: "Porsche", Cond: "noite", Comp: comp, Voltas: []Tracado{{Q: 1, T: b.T, D: d}}})
	}
	poe("setups/porsche/2026/Season 3/Week 4/pista/777_porsche (2).blap", fazBlap(777, 169, 4000, ritmo))
	poe("setups/porsche/2025/Season 4/Week 12/pista/777_porsche.blap", fazBlap(777, 169, 4004, ritmo))
	poe("lapfiles/daytona/minha.blap", fazBlap(12345, 169, 4000, ritmo))
	poe("lapfiles/daytona/12345_porsche.blap", []byte("nem é aberto"))
	poe("lapfiles/daytona/anonima.blap", fazBlap(0, 169, 4000, ritmo))
	poe("setups/outro carro.blap", fazBlap(777, 5, 4000, ritmo))
	poe("setups/quebrada.BLAP", []byte("BLAP"))
	poe("setups/acerto.sto", []byte("não é para abrir"))
	poe("telemetry/fora.blap", fazBlap(778, 169, 4000, ritmo)) // fora das duas pastas
	poe("setups/chegando.blap", fazBlap(779, 169, 4000, ritmo))
	os.Chtimes(filepath.Join(n.IRacing, "setups", "chegando.blap"), time.Now(), time.Now()) // ainda pode estar sendo gravado

	n.LigaTracado(true)
	if n.TemReferenciaNova() || n.enviaReferencias(m) || tentativas != 0 {
		t.Fatal("procurou referência fora da conta do chefe")
	}
	if _, err := os.Stat(n.arqReferencias()); err == nil {
		t.Fatal("examinou a pasta fora da conta do chefe")
	}
	n.chefe = true
	n.LigaTracado(false)
	if n.TemReferenciaNova() || n.enviaReferencias(m) || tentativas != 0 {
		t.Fatal("procurou referência sem o sim")
	}
	n.LigaTracado(true)
	if !n.TemReferenciaNova() || n.enviaReferencias(m) || tentativas != 0 || n.TemReferenciaNova() {
		t.Fatal("sem uma volta do chefe na pista, devia só esperar")
	}
	if r := n.leReferencias(); len(r.Esperas) != 3 || r.Vistos[esperaDe(r, "12345_porsche")] != doProprio {
		t.Fatal(r)
	}
	pista(10, 4000, outro) // mesmo comprimento, outro desenho
	pista(12, 5000, ritmo) // mesmo desenho, outro comprimento
	if n.enviaReferencias(m); tentativas != 0 {
		t.Fatal("enviou para a pista errada")
	}
	pista(11, 4010, ritmo)
	n.guiou = time.Now()
	if n.TemReferenciaNova() || n.enviaReferencias(m) || tentativas != 0 {
		t.Fatal("procurou referência com o piloto na pista")
	}
	if n.guiou = (time.Time{}); !n.TemReferenciaNova() {
		t.Fatal("esqueceu a busca adiada")
	}
	if n.enviaReferencias(m) || tentativas != 1 || len(banco) != 1 {
		t.Fatal(tentativas, banco)
	}
	for doc, d := range banco {
		f := d["fields"].(map[string]any)
		v := f["volta"].(map[string]any)["mapValue"].(map[string]any)
		if !strings.HasPrefix(doc, "referencias/u1_11_169_") || texto(d, "para") != "eu" || texto(d, "origem") != "blap" || texto(d, "nome") != "Referência 2026 T3, semana 4" || texto(d, "chave") != "11_169_dia" || numero(d, "n") != 401 || len(texto(v, "d")) != 4010 {
			t.Fatal(doc, d)
		}
		if b, _ := json.Marshal(d); strings.Contains(string(b), "777") {
			t.Fatal("enviou a conta de quem fez a volta")
		}
	}
	// Copiada com outro nome, ou apagada no app: não vai de novo
	banco = map[string]map[string]any{}
	poe("lapfiles/daytona/copia.blap", fazBlap(777, 169, 4000, ritmo))
	if n.enviaReferencias(m) || tentativas != 1 {
		t.Fatal("reenviou")
	}
	// Uma mais nova entra; uma antiga que chega depois, não
	poe("setups/porsche/2026/Season 2/Week 1/x.blap", fazBlap(777, 169, 4008, ritmo))
	if n.enviaReferencias(m); tentativas != 1 {
		t.Fatal("enviou uma referência antiga")
	}
	for k := range n.leReferencias().Vistos {
		if strings.Contains(k, "fora") || strings.Contains(k, "chegando") || strings.Contains(k, "acerto") {
			t.Fatal("examinou o que não devia: ", k)
		}
	}
	// Programa reinstalado, e a referência já está no app
	n.enviaReferencias(m)
	os.Remove(n.arqReferencias())
	n.enviaReferencias(m)
	if n.enviaReferencias(m) || len(banco) != 1 {
		t.Fatal(banco)
	}
	os.Remove(n.arqReferencias())
	if n.enviaReferencias(m) {
		t.Fatal("não reconheceu que já estava no app")
	}
	if x := textoEnvios(n.Nuvem.Envios, time.Now()); !strings.Contains(x, "de 4010 letras") {
		t.Fatal(x)
	}
}

func TestEpoca(t *testing.T) {
	for _, c := range []struct {
		k    string
		d    time.Time
		quer [3]int
	}{
		{`setups\porsche992rgt3\pacote\2026\Season 4\Week 1\Silverstone\1_x.blap|5|6`, time.Time{}, [3]int{2026, 4, 1}},
		{"setups/x/pacote/2025/Season 4/Week 05/Barcelona/1_x.blap|5|6", time.Time{}, [3]int{2025, 4, 5}},
		{"setups/x.blap", time.Date(2026, 9, 16, 0, 0, 0, 0, time.UTC), [3]int{2026, 4, 1}},
		{"setups/x.blap", time.Date(2025, 12, 20, 0, 0, 0, 0, time.UTC), [3]int{2026, 1, 1}},
	} {
		if a, b, s := epoca(c.k, c.d); [3]int{a, b, s} != c.quer {
			t.Error(c, a, b, s)
		}
	}
}

func esperaDe(r *Referencias, nome string) string {
	for k := range r.Vistos {
		if strings.Contains(k, nome) {
			return k
		}
	}
	return ""
}
