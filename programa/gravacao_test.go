package main

import (
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestGravacoes passa telemetrias gravadas pelo iRacing (.ibt) pelo programa inteiro, como se a sessão estivesse acontecendo.
// Só roda com GRAVACOES=pasta. Se a pasta tiver setups ou lapfiles, procura a referência ali. Os .ibt trazem dados de outros
// pilotos: não vão para o repositório.
func TestGravacoes(t *testing.T) {
	pasta := os.Getenv("GRAVACOES")
	if pasta == "" {
		t.Skip("sem GRAVACOES")
	}
	banco := map[string]map[string]any{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/token") {
			w.Write([]byte(`{"id_token":"i","refresh_token":"r","user_id":"u1","expires_in":"3600"}`))
			return
		}
		_, doc, _ := strings.Cut(r.URL.Path, "/documents/")
		if r.Method == "GET" {
			if banco[doc] == nil {
				w.WriteHeader(404)
			} else {
				json.NewEncoder(w).Encode(banco[doc])
			}
			return
		}
		var d map[string]any
		json.NewDecoder(r.Body).Decode(&d)
		banco[doc] = d
		w.Write([]byte(`{}`))
	}))
	defer s.Close()
	velho, relogioVelho := [3]string{enderecoToken, enderecoBanco, chaveFixa}, relogio
	defer func() {
		enderecoToken, enderecoBanco, chaveFixa, relogio = velho[0], velho[1], velho[2], relogioVelho
	}()
	enderecoToken, enderecoBanco, chaveFixa = s.URL, s.URL, "k"
	arqs, _ := filepath.Glob(filepath.Join(pasta, "telemetry", "*.ibt"))
	n := &Nucleo{Pasta: t.TempDir(), IRacing: pasta, Avisa: func(string, string) {}, acorda: make(chan struct{}, 1), chefe: true, Nuvem: novaNuvem("r")}
	n.LigaTracado(true)
	for _, arq := range arqs {
		b, err := os.ReadFile(arq)
		if err != nil {
			t.Fatal(err)
		}
		i32 := func(p int) int { return int(int32(binary.LittleEndian.Uint32(b[p:]))) }
		larg, ini := i32(36), i32(52)
		tl := &Telemetria{mem: append([]byte{}, b[:ini+larg]...)}
		base := time.Unix(int64(binary.LittleEndian.Uint64(b[112:])), 0).UnixMilli()
		*n = Nucleo{Pasta: n.Pasta, IRacing: n.IRacing, Avisa: n.Avisa, acorda: n.acorda, chefe: true, Nuvem: n.Nuvem, tracar: true}
		var ant Amostra
		seg, box, noite, chuva, leituras := 0, 0, 0, 0, 0
		relogio = func() int64 { return base + int64(ant.T*1000) }
		for p := ini; p+larg <= len(b); p += larg {
			copy(tl.mem[ini:], b[p:p+larg])
			binary.LittleEndian.PutUint32(tl.mem[48:], uint32(p/larg))
			if !tl.Atualiza() {
				t.Fatal("leitura recusada")
			}
			a := tl.Amostra()
			leituras++
			if a.Noite {
				noite++
			}
			if a.Chuva {
				chuva++
			}
			if a.Box {
				box++
			}
			if a.T-ant.T > 1 || a.T < ant.T {
				seg++
			}
			ant = a
			n.Le(tl)
		}
		in := n.info
		t.Logf("== %s\n%d leituras, %d saltos, box %d, noite %d, chuva %d; pista %q %q id %d, %.0f m; carro %q id %d; categoria %q, iRating lido %v, carteira %q, anotado %v, tanque %.1f, tipos %v",
			filepath.Base(arq), leituras, seg, box, noite, chuva, in.Pista, in.Config, in.PistaID, in.Comp, in.Carro, in.CarroID, in.Categoria, in.IRating > 0, in.Carteira, n.rating, in.Tanque, in.Tipos)
		if n.s == nil {
			t.Log("nenhuma volta")
			continue
		}
		for i, v := range n.s.Voltas {
			t.Logf("  volta %d: %s %.3f L %s ok=%v inc=%d trecho %d", i+1, tempo(v.T), v.C, v.Cond, v.Ok, v.Inc, v.Seq)
		}
		for _, r := range n.s.Resume() {
			t.Logf("  RESUMO %s: n=%d média %s melhor %s consumo %.2f stint %d desvio %.2f pista %.1f ar %.1f", r.Cond, r.N, tempo(r.Volta), tempo(r.Melhor), r.Cons, r.Stint, r.Desvio, r.TPista, r.TAr)
		}
		m := Membro{Piloto: "p1", IRacing: strconv.Itoa(in.Cliente)}
		if n.enviaTracados(m) || n.enviaReferencias(m) {
			t.Error("sobrou algo por enviar")
		}
	}
	for doc, d := range banco {
		t.Logf("%s nome=%q qtd=%v melhor=%v", doc, texto(d, "nome"), numero(d, "qtd"), numero(d, "melhor"))
	}
	for k, v := range n.leReferencias().Vistos {
		t.Log(v, " | ", k)
	}
	if arq := os.Getenv("SAIDA"); arq != "" {
		b, _ := json.Marshal(banco)
		os.WriteFile(arq, b, 0o600)
	}
}
