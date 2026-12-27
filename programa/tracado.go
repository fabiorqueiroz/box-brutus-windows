package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Traçado da volta, para a tela Curva a curva do app: velocidade, freio, acelerador, marcha e volante a cada 10 m.
// Só funciona se o piloto disser sim, que vale também para a volta de referência (referencia.go). O formato é o mesmo de public/telemetria.js.

const (
	maxTracados   = 12              // voltas guardadas por pista, carro e condição
	entreTracados = 5 * time.Minute // intervalo mínimo entre envios
	alfabeto      = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
)

const perguntaTracado = `O app da equipe tem uma tela, Curva a curva, no menu Treinar, que mostra em que curvas você perde tempo e o que tentar.

Com o seu sim, o programa lê do iRacing e envia sozinho o traçado das suas voltas limpas: velocidade, freio, acelerador, marcha, volante e direção do carro, a cada 10 metros. Não precisa de Alt+L nem de enviar arquivo.

QUEM VÊ: só você. Nem o chefe abre o seu traçado. Se quiser, você libera a comparação para os colegas no app.

SÓ NA CONTA DO CHEFE, o programa também envia voltas de referência (arquivos .blap) que estejam nas pastas setups e lapfiles do iRacing. Nos outros PCs, ele não abre pasta nenhuma do iRacing.

Você liga, desliga e confere o último envio no menu do programa. Se disser não, só os resumos dos treinos são enviados.

Enviar o traçado das minhas voltas?`

// O piloto já respondeu? E disse sim?
func respostaTracado(pasta string) (respondeu, sim bool) {
	b, err := os.ReadFile(filepath.Join(pasta, "tracado.txt"))
	return err == nil, strings.HasPrefix(string(b), "sim ")
}

func guardaRespostaTracado(pasta string, sim bool) error {
	r := "nao"
	if sim {
		r = "sim"
	}
	return os.WriteFile(filepath.Join(pasta, "tracado.txt"), []byte(r+" em "+time.Now().Format("02/01/2006 15:04")+"\r\n"), 0o600)
}

// Ponto é uma leitura do carro na pista
type Ponto struct {
	P, T    float64 // posição na volta (0 a 1) e tempo da sessão
	V, F, A float64 // km/h, freio e acelerador de 0 a 1
	D, R    float64 // volante em graus e rumo do carro em radianos
	M       int
}

func (t *Telemetria) Ponto() Ponto {
	// YawNorth e Yaw giram em sentidos opostos. O rumo é para onde o carro anda, não para onde ele aponta
	r := t.n("Yaw")
	if y, ok := t.Num("YawNorth"); ok {
		r = math.Pi/2 - y
	}
	return Ponto{V: t.n("Speed") * 3.6, F: t.n("Brake"), A: t.n("Throttle"), D: t.n("SteeringWheelAngle") * 180 / math.Pi,
		M: int(t.n("Gear")), R: r + math.Atan2(t.n("VelocityY"), t.n("VelocityX"))}
}

var relogio = func() int64 { return time.Now().UnixMilli() } // trocado nos testes

// Tracador guarda os pontos da volta em andamento
type Tracador struct {
	ant    Amostra
	antP   Ponto
	tem    bool
	volta  []Ponto // nil quando o começo da volta não foi visto
	ok     bool
	inc    int
	litros float64
	pronta *Bruta // volta fechada, à espera de o Coletor dizer se foi limpa
}

type Bruta struct {
	Pontos []Ponto
	Litros float64
	Fim    int64 // em milissegundos
}

func (c *Tracador) Le(a Amostra, x Ponto) {
	x.P, x.T = a.Pos, a.T
	p, q, tem := c.ant, c.antP, c.tem
	c.ant, c.antP, c.tem = a, x, true
	dt, dp := a.T-p.T, a.Pos-p.Pos
	if !tem || a.Unica != p.Unica || a.Num != p.Num || !(a.Pos >= 0) || dt < 0 || dt > 1 {
		c.volta = nil
		return
	}
	fora := !a.Pilotando || a.Box
	if dp < -.5 && p.Pos > .9 && a.Pos < .1 { // cruzou a linha
		c.pronta = nil
		if c.volta != nil && c.ok && !fora && a.Inc == c.inc {
			fim := x
			fim.P++
			c.pronta = &Bruta{append(c.volta, fim), c.litros, relogio()}
		}
		q.P--
		c.volta, c.ok, c.inc, c.litros = []Ponto{q, x}, !fora && p.Pilotando && !p.Box, a.Inc, a.Litros
		return
	}
	if c.volta == nil {
		return
	}
	if math.Abs(dp) > .1 || fora || a.Litros > p.Litros+.05 || len(c.volta) > 100000 {
		c.ok = false
	}
	if c.ok && x.P > c.volta[len(c.volta)-1].P {
		c.volta = append(c.volta, x)
	}
}

func quantosPontos(comp float64) int {
	return int(math.Max(50, math.Min(2600, math.Floor(comp/10+.5))))
}

func escreve(b *strings.Builder, v float64, letras int) {
	x := int(math.Max(0, math.Min(math.Pow(64, float64(letras))-1, math.Floor(v+.5))))
	for i := letras - 1; i >= 0; i-- {
		b.WriteByte(alfabeto[x>>(6*i)&63])
	}
}

// traca põe a volta em n pontos por distância e a escreve em texto: 10 letras por ponto, mais 2 do rumo, à parte
func traca(s []Ponto, n int, oficial float64) (d, rumo string, ok bool) {
	k := 0
	em := func(p float64) float64 {
		for k < len(s)-2 && s[k+1].P <= p {
			k++
		}
		if w := s[k+1].P - s[k].P; w > 0 {
			return math.Max(0, math.Min(1, (p-s[k].P)/w))
		}
		return 0
	}
	mistura := func(a, b, w float64) float64 { return a + (b-a)*w }
	w := em(0)
	t0 := mistura(s[k].T, s[k+1].T, w)
	w = em(1)
	total := mistura(s[k].T, s[k+1].T, w) - t0
	if math.Abs(total-oficial) > .25 { // o traçado é de outra volta, ou faltaram leituras na linha
		return "", "", false
	}
	k = 0
	var bd, br strings.Builder
	for i := 0; i < n; i++ {
		w := em(float64(i) / float64(n))
		a, b := s[k], s[k+1]
		perto := b
		if w < .5 {
			perto = a
		}
		escreve(&bd, (mistura(a.T, b.T, w)-t0)*oficial/total*200, 3)
		escreve(&bd, mistura(a.V, b.V, w)*10, 2)
		escreve(&bd, mistura(a.F, b.F, w)*63, 1)
		escreve(&bd, mistura(a.A, b.A, w)*63, 1)
		escreve(&bd, float64(perto.M+1), 1)
		escreve(&bd, mistura(a.D, b.D, w)+2048, 2)
		giro := math.Mod(math.Mod(perto.R, 2*math.Pi)+2*math.Pi, 2*math.Pi) / (2 * math.Pi) * 4096
		escreve(&br, math.Mod(giro, 4096), 2)
	}
	return bd.String(), br.String(), true
}

type Tracado struct {
	Q  int64   `json:"q"` // quando a volta terminou
	T  float64 `json:"t"`
	L  float64 `json:"l"` // litros no começo da volta
	TP float64 `json:"tp"`
	TA float64 `json:"ta"`
	D  string  `json:"d"`
}

// Tracados é o que espera no PC para ser enviado, de uma pista, um carro e uma condição
type Tracados struct {
	Cliente int       `json:"cliente"`
	PistaID int       `json:"pistaId"`
	CarroID int       `json:"carroId"`
	Pista   string    `json:"pista"`
	Carro   string    `json:"carro"`
	Cond    string    `json:"cond"`
	Comp    float64   `json:"comp"`
	Rumo    string    `json:"rumo"`
	Voltas  []Tracado `json:"voltas"`
}

func (t *Tracados) chave() string { return fmt.Sprintf("%d_%d_%s", t.PistaID, t.CarroID, t.Cond) }

// junta deixa a melhor volta e as mais recentes. A mesma volta pode já ter sido enviada pelo arquivo .ibt, com relógio quase igual
func junta(velhas, novas []Tracado) (l []Tracado) {
	for _, v := range append(append([]Tracado{}, novas...), velhas...) {
		repetida := false
		for _, x := range l {
			if d := x.Q - v.Q; d > -5000 && d < 5000 {
				repetida = true
			}
		}
		if !repetida {
			l = append(l, v)
		}
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].Q > l[j].Q })
	if len(l) <= maxTracados {
		return l
	}
	m := 0
	for i := range l {
		if l[i].T < l[m].T {
			m = i
		}
	}
	if m >= maxTracados {
		l[maxTracados-1] = l[m]
	}
	return l[:maxTracados]
}

func (n *Nucleo) pastaTracados() string { return filepath.Join(n.Pasta, "tracados") }

// LigaTracado guarda a resposta do piloto. Ao desligar, apaga o que ainda não foi enviado
func (n *Nucleo) LigaTracado(sim bool) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := guardaRespostaTracado(n.Pasta, sim); err != nil {
		return err
	}
	n.tracar, n.tr = sim, Tracador{}
	if !sim {
		return errors.Join(os.RemoveAll(n.pastaTracados()), os.RemoveAll(n.pastaPistas()))
	}
	return nil
}

// guardaTracado salva no PC o traçado de uma volta que o Coletor considerou limpa
func (n *Nucleo) guardaTracado(v Volta) {
	b, in := n.tr.pronta, n.info
	n.tr.pronta = nil
	if b == nil || !v.Ok || in.Comp <= 100 || in.PistaID == 0 || in.CarroID == 0 {
		return
	}
	d, rumo, ok := traca(b.Pontos, quantosPontos(in.Comp), v.T)
	if !ok {
		return
	}
	t := &Tracados{Cliente: in.Cliente, PistaID: in.PistaID, CarroID: in.CarroID, Pista: nomePista(in.Pista, in.Config), Carro: corta(in.Carro, 80), Cond: v.Cond, Comp: in.Comp}
	arq := filepath.Join(n.pastaTracados(), fmt.Sprintf("%d_%s.json", t.Cliente, t.chave()))
	if velho, err := leTracados(arq); err == nil && velho.Comp == t.Comp {
		t.Voltas = velho.Voltas
	}
	t.Rumo = rumo
	t.Voltas = junta(t.Voltas, []Tracado{{Q: b.Fim, T: arred(v.T, 3), L: arred(b.Litros, 1), TP: arred(v.TP, 1), TA: arred(v.TA, 1), D: d}})
	if err := salvaTracados(arq, t); err != nil {
		log.Print("não salvei o traçado: ", err)
	}
	if n.chefe {
		n.guardaPista(t)
	}
}

func leTracados(arq string) (*Tracados, error) {
	b, err := os.ReadFile(arq)
	if err != nil {
		return nil, err
	}
	t := &Tracados{}
	return t, json.Unmarshal(b, t)
}

func salvaTracados(arq string, t *Tracados) error {
	os.MkdirAll(filepath.Dir(arq), 0o700)
	b, _ := json.Marshal(t)
	if err := os.WriteFile(arq+".novo", b, 0o600); err != nil {
		return err
	}
	return os.Rename(arq+".novo", arq)
}

// enviaTracados manda o que espera no PC. Devolve verdadeiro se ainda falta algo
func (n *Nucleo) enviaTracados(m Membro) (falta bool) {
	arqs, _ := filepath.Glob(filepath.Join(n.pastaTracados(), "*.json"))
	mandou := false
	for _, arq := range arqs {
		n.mu.Lock()
		liga := n.tracar
		t, err := leTracados(arq)
		if i, e := os.Stat(arq); e == nil && time.Since(i.ModTime()) > 30*24*time.Hour {
			os.Remove(arq)
			err = errNaoExiste
		}
		n.mu.Unlock()
		if !liga {
			return false
		}
		if err != nil || strconv.Itoa(t.Cliente) != m.IRacing { // volta de outra pessoa neste PC
			continue
		}
		if time.Since(n.tracouEm) < entreTracados {
			return true
		}
		if err := n.Nuvem.EnviaTracados(t, m.Piloto); err != nil {
			log.Print("traçado de ", t.chave(), ": ", err)
			falta = true
			continue
		}
		mandou = true
		foi := map[int64]bool{}
		for _, v := range t.Voltas {
			foi[v.Q] = true
		}
		n.mu.Lock()
		// Outra volta pode ter chegado durante o envio
		if atual, err := leTracados(arq); err == nil {
			var resto []Tracado
			for _, v := range atual.Voltas {
				if !foi[v.Q] {
					resto = append(resto, v)
				}
			}
			if atual.Voltas = resto; len(resto) == 0 {
				os.Remove(arq)
			} else {
				salvaTracados(arq, atual)
				falta = true
			}
		}
		n.mu.Unlock()
	}
	if mandou {
		n.tracouEm = time.Now()
	}
	return falta
}

func resumoTracados(t *Tracados, uid, piloto string, l []Tracado, aberto bool) map[string]any {
	melhor := l[0].T
	for _, v := range l {
		melhor = math.Min(melhor, v.T)
	}
	return map[string]any{"uid": uid, "piloto": piloto, "chave": t.chave(), "pistaId": t.PistaID, "carroId": t.CarroID, "pista": t.Pista, "carro": t.Carro,
		"cond": t.Cond, "n": quantosPontos(t.Comp), "comp": t.Comp, "aberto": aberto, "quando": time.Now().UnixMilli(), "qtd": len(l), "melhor": melhor}
}

func voltasTracadas(l []Tracado, rumo string) map[string]any {
	vs := make([]any, len(l))
	for i, v := range l {
		vs[i] = map[string]any{"q": v.Q, "t": v.T, "l": v.L, "tp": v.TP, "ta": v.TA, "d": v.D}
	}
	return map[string]any{"voltas": vs, "rumo": rumo}
}

// EnviaTracados soma as voltas novas às que já estão no app, sem mexer em quem pode ver
func (n *Nuvem) EnviaTracados(t *Tracados, piloto string) error {
	if err := n.Entra(); err != nil {
		return err
	}
	doc := "telemetria/" + url.PathEscape(n.UID+"_"+t.chave())
	var velhas []Tracado
	trava := "currentDocument.exists=false"
	d, err := n.banco("GET", doc+"/dados/voltas", nil)
	if err == nil {
		trava = "currentDocument.exists=true"
		velhas = lidasDoBanco(d, quantosPontos(t.Comp)*10)
	} else if err != errNaoExiste {
		return err
	}
	l := junta(velhas, t.Voltas)
	// As voltas vão antes do resumo, porque o app abre as voltas assim que o resumo muda
	if _, err := n.banco("PATCH", doc+"/dados/voltas?"+trava, voltasTracadas(l, t.Rumo)); err != nil {
		return err
	}
	r := resumoTracados(t, n.UID, piloto, l, false)
	if _, err = n.banco("GET", doc, nil); err == nil {
		delete(r, "aberto")
		q := url.Values{"currentDocument.exists": {"true"}}
		for k := range r {
			q.Add("updateMask.fieldPaths", k)
		}
		_, err = n.banco("PATCH", doc+"?"+q.Encode(), r)
		return err
	} else if err != errNaoExiste {
		return err
	}
	// Primeira vez nesta pista: vale o que o piloto escolheu no app. Sem escolha, só ele vê
	if p, err := n.banco("GET", "preferencias/"+url.PathEscape(n.UID), nil); err == nil {
		r["aberto"] = logico(p, "aberto")
	} else if err != errNaoExiste {
		return err
	}
	_, err = n.banco("PATCH", doc+"?currentDocument.exists=false", r)
	return err
}

func logico(doc map[string]any, k string) bool {
	f, _ := doc["fields"].(map[string]any)
	v, _ := f[k].(map[string]any)
	b, _ := v["booleanValue"].(bool)
	return b
}

// lidasDoBanco devolve as voltas já gravadas. As de outro tamanho são de quando a pista tinha outro comprimento
func lidasDoBanco(doc map[string]any, letras int) (l []Tracado) {
	f, _ := doc["fields"].(map[string]any)
	v, _ := f["voltas"].(map[string]any)
	a, _ := v["arrayValue"].(map[string]any)
	vs, _ := a["values"].([]any)
	for _, x := range vs {
		x, _ := x.(map[string]any)
		m, _ := x["mapValue"].(map[string]any)
		if d := texto(m, "d"); len(d) == letras {
			l = append(l, Tracado{int64(numero(m, "q")), numero(m, "t"), numero(m, "l"), numero(m, "tp"), numero(m, "ta"), d})
		}
	}
	return
}

// encurta troca os textos compridos do traçado por um aviso, só para mostrar em "Ver o último envio"
func encurta(v any) any {
	switch x := v.(type) {
	case string:
		if len(x) > 200 {
			return fmt.Sprintf("%s... (mostrei 40 de %d letras do traçado)", x[:40], len(x))
		}
	case []any:
		l := make([]any, len(x))
		for i := range x {
			l[i] = encurta(x[i])
		}
		return l
	case map[string]any:
		m := map[string]any{}
		for k := range x {
			m[k] = encurta(x[k])
		}
		return m
	}
	return v
}
