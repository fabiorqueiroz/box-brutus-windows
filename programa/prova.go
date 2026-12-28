package main

import (
	"regexp"
	"strings"
)

// Liga o treino à prova certa comparando pista, carro e tempo de volta.

type Prova struct {
	ID, Nome, Evento, Carro string
	Largada, Volta, Dur     float64
	Campos                  map[string]any // o documento inteiro, para o Ao vivo
}
type Evento struct {
	ID, Nome, Pista string
	Carros          []string // os que podem correr o evento, de public/carros.js
}

var campoEvento = regexp.MustCompile(`\b(id|nome|pista): '([^']+)'`)

// leEventos lê o calendário do app (public/eventos.js), que tem um evento por linha
func leEventos(js string) (out []Evento) {
	for _, l := range strings.Split(js, "\n") {
		c := map[string]string{}
		for _, m := range campoEvento.FindAllStringSubmatch(l, -1) {
			c[m[1]] = m[2]
		}
		if c["id"] != "" && c["pista"] != "" {
			out = append(out, Evento{ID: c["id"], Nome: c["nome"], Pista: c["pista"]})
		}
	}
	return
}

var (
	classeCarros = regexp.MustCompile(`\[\s*'[^']*',\s*\[([^\]]*)\]`)
	textoJS      = regexp.MustCompile(`'([^']+)'|"([^"]+)"`)
)

// juntaCarros lê os carros de cada evento (public/carros.js), que também tem um evento por linha
func juntaCarros(evs []Evento, js string) {
	for _, l := range strings.Split(js, "\n") {
		id := campoEvento.FindStringSubmatch(l)
		if id == nil || id[1] != "id" {
			continue
		}
		for i := range evs {
			if evs[i].ID != id[2] {
				continue
			}
			for _, c := range classeCarros.FindAllStringSubmatch(l, -1) {
				for _, n := range textoJS.FindAllStringSubmatch(c[1], -1) {
					evs[i].Carros = append(evs[i].Carros, n[1]+n[2])
				}
			}
		}
	}
}

func eventoDe(p Prova, evs []Evento) Evento {
	for _, e := range evs {
		if p.Evento == e.ID || p.Evento == "" && strings.HasPrefix(p.Nome, e.Nome) {
			return e
		}
	}
	return Evento{}
}

// serve diz se o carro é o da prova ou um dos que podem ser escolhidos para o evento
func serve(p Prova, e Evento, carro string) bool {
	for _, c := range append([]string{p.Carro}, e.Carros...) {
		if mesmoCarro(c, carro) {
			return true
		}
	}
	return false
}

var acentos = strings.NewReplacer("á", "a", "à", "a", "ã", "a", "â", "a", "ä", "a", "é", "e", "ê", "e", "è", "e", "í", "i", "ó", "o", "õ", "o", "ô", "o", "ö", "o", "ú", "u", "ü", "u", "ç", "c")
var separa = regexp.MustCompile(`[^a-z0-9]+`)

func palavras(s string) map[string]bool {
	m := map[string]bool{}
	for _, p := range separa.Split(acentos.Replace(strings.ToLower(s)), -1) {
		if p != "" {
			m[p] = true
		}
	}
	return m
}

// contem diz se todas as palavras de a (com pelo menos `min` letras) estão em b
func contem(a, b string, min int) bool {
	pb, n := palavras(b), 0
	for p := range palavras(a) {
		if len(p) < min {
			continue
		}
		if !pb[p] {
			return false
		}
		n++
	}
	return n > 0
}

func mesmoCarro(a, b string) bool {
	return a != "" && b != "" && (contem(a, b, 1) || contem(b, a, 1))
}

func achaProva(s *Sessao, volta float64, provas []Prova, evs []Evento, agora float64) string {
	achada, evento := "", ""
	for _, p := range provas {
		e := eventoDe(p, evs)
		pista, _, _ := strings.Cut(e.Pista, ",")
		if pista == "" || p.Largada+p.Dur*36e5 < agora || !contem(pista, s.Pista, 4) {
			continue
		}
		if !serve(p, e, s.Carro) {
			continue
		}
		// A mesma pista tem vários traçados: o tempo de volta separa um do outro, com folga para as outras classes
		if p.Volta > 0 && (volta < p.Volta*.8 || volta > p.Volta*1.25) {
			continue
		}
		// Dois carros da equipe no mesmo evento são duas provas: o app soma o treino para as duas, então basta uma
		if achada != "" && (p.Evento == "" || p.Evento != evento) {
			return ""
		}
		if achada == "" || p.ID < achada {
			achada = p.ID
		}
		evento = p.Evento
	}
	return achada
}
