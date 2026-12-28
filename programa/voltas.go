package main

import (
	"math"
	"sort"
	"time"
)

type Amostra struct {
	Unica, Num, Voltas, Inc      int
	T, Ultima, Pos, Litros       float64
	TPista, TAr                  float64
	Pilotando, Box, Noite, Chuva bool
	Estado, IncTime              int     // situação da sessão (4 é bandeira verde) e incidentes do time
	Resta, Reparo                float64 // segundos até o fim da sessão e de reparo obrigatório
	Reboque                      bool
}

type Volta struct {
	T    float64 `json:"t"` // segundos
	C    float64 `json:"c"` // litros
	Cond string  `json:"cond"`
	TP   float64 `json:"tp"`
	TA   float64 `json:"ta"`
	Seq  int     `json:"seq"` // trecho de pista entre duas passagens pelo box
	Inc  int     `json:"inc"`
	Ok   bool    `json:"ok"` // completa, sem box, sem incidente e com tempo válido
}

// Coletor transforma as leituras em voltas.
type Coletor struct {
	ant     Amostra
	tem     bool
	aberta  bool // há uma volta em andamento cujo começo foi visto
	suja    bool
	fora    bool // o piloto não estava no carro em parte da volta
	t0, l0  float64
	inc0    int
	seq     int
	seq0    int // trecho em que a volta começou: a volta de entrada no box pertence ao stint que termina
	noBox   bool
	pend    *Volta
	pendFim float64
	ult0    float64 // tempo oficial que aparecia antes de cruzar a linha
}

const espera = 5.0 // segundos que o iRacing tem para publicar o tempo oficial da volta

func (c *Coletor) Le(a Amostra) *Volta {
	var pronta *Volta
	if c.pend != nil {
		// O tempo oficial sai um pouco depois da linha. Até lá, o que aparece é o da volta anterior
		mudou, dif := a.Ultima != c.ult0, math.Abs(a.Ultima-c.pend.T)
		if mudou && dif < 0.5 {
			c.pend.T, pronta, c.pend = a.Ultima, c.pend, nil
		} else if a.T-c.pendFim > espera || a.T < c.pendFim {
			c.pend.Ok = c.pend.Ok && !mudou && dif < 0.05 // duas voltas com o mesmo tempo
			pronta, c.pend = c.pend, nil
		}
	}
	p := c.ant
	if !c.tem || a.Unica != p.Unica || a.Num != p.Num || a.T < p.T || a.Voltas < p.Voltas {
		c.aberta, c.suja = false, false
		c.ant, c.tem = a, true
		if a.Box {
			c.noBox = true
		}
		return pronta
	}
	if a.Box && !c.noBox {
		c.seq++
	}
	c.noBox = a.Box
	if !a.Pilotando {
		c.fora = true
	}
	if !a.Pilotando || a.Box || a.T-p.T > 2 || a.Litros > p.Litros+0.05 {
		c.suja = true
	}
	if a.Voltas > p.Voltas {
		// Em prova de equipe, a volta de um colega ou a da troca de piloto não é minha: não entra nem no tamanho do stint
		if c.aberta && !c.fora && a.Voltas == p.Voltas+1 && c.pend == nil && a.T-c.t0 > 10 {
			cond := "dia"
			if a.Chuva {
				cond = "chuva"
			} else if a.Noite {
				cond = "noite"
			}
			v := &Volta{T: a.T - c.t0, C: c.l0 - a.Litros, Cond: cond, TP: a.TPista, TA: a.TAr, Seq: c.seq0, Inc: max(0, a.Inc-c.inc0)}
			v.Ok = !c.suja && v.Inc == 0 && v.C > 0
			c.pend, c.pendFim, c.ult0 = v, a.T, p.Ultima
		}
		c.aberta, c.suja, c.fora = a.Pilotando, a.Box, false
		c.t0, c.l0, c.inc0, c.seq0 = a.T, a.Litros, a.Inc, c.seq
	} else if d := a.Pos - p.Pos; a.T-p.T < 0.5 && (d > 0.1 || d < -0.1 && d > -0.9) {
		c.suja = true // carro reposicionado (reset ou guincho)
	}
	c.ant = a
	return pronta
}

type Sessao struct {
	ID         string            `json:"id"`
	UID        string            `json:"uid"`
	Quando     int64             `json:"quando"`
	Pista      string            `json:"pista"`
	Config     string            `json:"config"`
	PistaID    int               `json:"pistaId"`
	Carro      string            `json:"carro"`
	CarroID    int               `json:"carroId"`
	Cliente    int               `json:"cliente"`
	Tipo       string            `json:"tipo"`
	Tanque     float64           `json:"tanque"`
	Voltas     []Volta           `json:"voltas"`
	Pendente   bool              `json:"pendente"`
	Enviados   map[string]string `json:"enviados"` // condição -> "ok" ou "apagado"
	Atualizada time.Time         `json:"atualizada"`
}

// minVoltas é quantas voltas limpas um registro pede. Em pista longa cada volta custa muito tempo, então pede menos.
// A tela "Curva a curva" do app segue a mesma regra
func minVoltas(volta float64) int {
	switch {
	case volta > 240:
		return 1
	case volta > 120:
		return 2
	}
	return 3
}

type Resumo struct {
	Cond                                     string
	N, Stint, Inc                            int
	Volta, Melhor, Cons, Desvio, TPista, TAr float64
	Lista                                    []Volta
}

// Resume calcula as médias de cada condição. Voltas mais de 7% acima da mediana ficam fora (trânsito, bandeira amarela, erro).
func (s *Sessao) Resume() []Resumo {
	var out []Resumo
	for _, cond := range []string{"dia", "noite", "chuva"} {
		r, seqs := Resumo{Cond: cond}, map[int]int{}
		var ts []float64
		var boas []Volta
		for _, v := range s.Voltas {
			if v.Cond != cond {
				continue
			}
			r.Inc += v.Inc
			seqs[v.Seq]++
			r.Stint = max(r.Stint, seqs[v.Seq])
			if v.Ok {
				boas, ts = append(boas, v), append(ts, v.T)
			}
		}
		if len(boas) == 0 {
			continue
		}
		sort.Float64s(ts)
		mediana := ts[(len(ts)-1)/2] // com duas voltas, a mais rápida
		teto := mediana * 1.07
		for _, v := range boas {
			if v.T > teto {
				continue
			}
			r.N++
			r.Volta += v.T
			r.Cons += v.C
			r.TPista += v.TP
			r.TAr += v.TA
			if r.Melhor == 0 || v.T < r.Melhor {
				r.Melhor = v.T
			}
			r.Lista = append(r.Lista, v)
		}
		if r.N < minVoltas(mediana) {
			continue
		}
		n := float64(r.N)
		r.Volta, r.Cons, r.TPista, r.TAr = r.Volta/n, r.Cons/n, r.TPista/n, r.TAr/n
		for _, v := range r.Lista {
			r.Desvio += (v.T - r.Volta) * (v.T - r.Volta)
		}
		r.Desvio = math.Sqrt(r.Desvio / n)
		if len(r.Lista) > 400 {
			r.Lista = r.Lista[len(r.Lista)-400:]
		}
		out = append(out, r)
	}
	return out
}

func arred(v float64, casas int) float64 {
	p := math.Pow10(casas)
	return math.Round(v*p) / p
}
