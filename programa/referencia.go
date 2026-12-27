package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Volta de referência: um .blap (volta fantasma) que chegou com um pacote de setup ou foi posto entre as voltas do iRacing.
// Só roda na conta do chefe, e só essas duas pastas são olhadas. As voltas dele mesmo, que o iRacing também guarda, não são enviadas por aqui.

const (
	maxBlap  = 5 << 20          // bytes
	assentar = 10 * time.Second // um arquivo mexido há menos tempo ainda pode estar sendo gravado
)

var pastasBlap = []string{"setups", "lapfiles"} // dentro da pasta do iRacing

type Blap struct {
	Cliente, CarroID int
	Comp, T          float64
	Pontos           []Ponto
}

var errBlap = errors.New("formato de .blap não reconhecido")

// leBlap segue public/telemetria.js. O iRacing não documenta o formato: vale para a versão 3, e o que não bater é recusado.
func leBlap(b []byte) (*Blap, error) {
	u := func(p int) int { return int(binary.LittleEndian.Uint32(b[p:])) }
	f := func(p int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(b[p:]))) }
	if len(b) < 2000 || string(b[:4]) != "BLAP" || u(4) != 3 {
		return nil, errBlap
	}
	r, setores := &Blap{Cliente: u(12), CarroID: u(140), T: f(1460)}, u(1468)
	if setores < 1 || setores > 30 || !(r.T > 10 && r.T < 1200) || 1472+setores*32 > len(b) {
		return nil, errBlap
	}
	o, t0 := 1472+setores*32, 0.0
	for k := 0; k < setores; k++ {
		q := 1472 + k*32
		de, ate, n, dur := f(q), f(q+4), u(q+8), f(q+24)
		if !(math.Abs(de-r.Comp) <= 1) || !(ate > de && ate <= 30000) || n < 10 || n > 20000 || o+n*28 > len(b) || !(dur > 0) {
			return nil, errBlap
		}
		for i := 0; i < n; i, o = i+1, o+28 {
			t := f(o)
			if !(t >= 0 && t <= dur+.01) {
				return nil, errBlap
			}
			if i == 0 && k > 0 { // o primeiro ponto do setor repete o último do anterior
				continue
			}
			if l := len(r.Pontos); l > 0 && t0+t <= r.Pontos[l-1].T {
				return nil, errBlap
			}
			x := Ponto{P: de + (ate-de)*float64(i)/float64(n-1), T: t0 + t, R: f(o + 8), A: float64(b[o+24]) / 255, F: float64(b[o+25]) / 255, M: int(b[o+27]) - 1} // 0 é ré e 1 é neutro
			if math.IsNaN(x.R) || math.IsInf(x.R, 0) {
				return nil, errBlap
			}
			if x.M > 9 {
				return nil, errBlap
			}
			r.Pontos = append(r.Pontos, x)
		}
		t0, r.Comp = t0+dur, ate
	}
	if math.Abs(t0-r.T) > .05 || o != len(b) {
		return nil, errBlap
	}
	// O arquivo não traz a velocidade: ela sai da distância e do tempo entre pontos vizinhos
	ps := r.Pontos
	for i := range ps {
		a, z := ps[max(0, i-2)], ps[min(len(ps)-1, i+2)]
		ps[i].V = (z.P - a.P) / (z.T - a.T) * 3.6
	}
	for i := range ps {
		ps[i].P /= r.Comp
	}
	return r, nil
}

// velocidades lê de volta a velocidade de um traçado já escrito
func velocidades(d string) []float64 {
	v := make([]float64, len(d)/10)
	for i := range v {
		v[i] = float64(strings.IndexByte(alfabeto, d[i*10+3])*64+strings.IndexByte(alfabeto, d[i*10+4])) / 10
	}
	return v
}

// parecida compara o desenho da velocidade ao longo da volta. 1 é igual; é assim que se reconhece a pista de um .blap
func parecida(a, b []float64) float64 {
	const n = 200
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	var ma, mb float64
	for i := 0; i < n; i++ {
		ma, mb = ma+a[i*len(a)/n]/n, mb+b[i*len(b)/n]/n
	}
	var s, sa, sb float64
	for i := 0; i < n; i++ {
		x, y := a[i*len(a)/n]-ma, b[i*len(b)/n]-mb
		s, sa, sb = s+x*y, sa+x*x, sb+y*y
	}
	if sa == 0 || sb == 0 {
		return 0
	}
	return s / math.Sqrt(sa*sb)
}

// Referencias é a memória do que já foi visto, para não reler nem reenviar
type Referencias struct {
	Vistos   map[string]string   `json:"vistos"`   // arquivo, tamanho e data -> o que se decidiu
	Enviadas map[string]bool     `json:"enviadas"` // impressão digital do conteúdo. Apagada no app, não volta
	Esperas  map[string]naEspera `json:"esperas"`  // dos que esperam uma volta do piloto: evita abrir o arquivo de novo
	Novas    map[string]int      `json:"novas"`    // a semana mais nova enviada, por pista e carro
}

type naEspera struct {
	CarroID int     `json:"carroId"`
	Comp    float64 `json:"comp"`
	Pistas  string  `json:"pistas"` // as que já foram comparadas com ele
}

const (
	esperandoVolta = "falta uma volta do piloto nesta pista"
	doProprio      = "do próprio piloto"
)

func (n *Nucleo) arqReferencias() string { return filepath.Join(n.Pasta, "referencias.json") }
func (n *Nucleo) pastaPistas() string    { return filepath.Join(n.Pasta, "pistas") }

func (n *Nucleo) leReferencias() *Referencias {
	r := &Referencias{}
	if b, err := os.ReadFile(n.arqReferencias()); err == nil {
		json.Unmarshal(b, r)
	}
	if r.Vistos == nil {
		r.Vistos = map[string]string{}
	}
	if r.Enviadas == nil {
		r.Enviadas = map[string]bool{}
	}
	if r.Esperas == nil {
		r.Esperas = map[string]naEspera{}
	}
	if r.Novas == nil {
		r.Novas = map[string]int{}
	}
	return r
}

func (n *Nucleo) salvaReferencias(r *Referencias) {
	b, _ := json.Marshal(r)
	err := os.WriteFile(n.arqReferencias()+".novo", b, 0o600)
	if err == nil {
		err = os.Rename(n.arqReferencias()+".novo", n.arqReferencias())
	}
	if err != nil {
		log.Print("não salvei as referências: ", err)
	}
}

// blaps lista os .blap das pastas do iRacing pelo nome, sem abrir nenhum arquivo. A chave muda se o arquivo mudar
func (n *Nucleo) blaps() map[string]string {
	l := map[string]string{}
	if n.IRacing == "" {
		return l
	}
	for _, p := range pastasBlap {
		filepath.WalkDir(filepath.Join(n.IRacing, p), func(arq string, d fs.DirEntry, err error) error {
			// Um arquivo que só está na nuvem do OneDrive não é "regular" para o Go; ao ler, o Windows o baixa
			if err != nil || d.IsDir() || d.Type()&fs.ModeSymlink != 0 || !strings.EqualFold(filepath.Ext(arq), ".blap") {
				return nil
			}
			if i, err := d.Info(); err == nil && i.Size() <= maxBlap && time.Since(i.ModTime()) > assentar {
				rel, _ := filepath.Rel(n.IRacing, arq)
				l[fmt.Sprintf("%s|%d|%d", rel, i.Size(), i.ModTime().UnixMilli())] = arq
			}
			return nil
		})
	}
	return l
}

// buscaReferencia: a busca só existe na conta do chefe que disse sim. Nas outras, a pasta nem é aberta
func (n *Nucleo) buscaReferencia() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.tracar && n.chefe
}

// naPista: com o piloto no carro, a busca de referências espera, para não disputar o disco com o iRacing
func (n *Nucleo) naPista() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return time.Since(n.guiou) < 10*time.Second
}

// TemReferenciaNova diz se apareceu algum .blap ainda não examinado
func (n *Nucleo) TemReferenciaNova() bool {
	if !n.buscaReferencia() || n.naPista() {
		return false
	}
	if n.adiada {
		return true
	}
	r := n.leReferencias()
	for k := range n.blaps() {
		if r.Vistos[k] == "" {
			return true
		}
	}
	return false
}

// guardaPista deixa no PC uma volta do piloto por pista e carro, para reconhecer de que pista é um .blap
func (n *Nucleo) guardaPista(t *Tracados) {
	x := *t
	x.Voltas = t.Voltas[:1]
	if err := salvaTracados(filepath.Join(n.pastaPistas(), fmt.Sprintf("%d_%d_%d.json", t.Cliente, t.PistaID, t.CarroID)), &x); err != nil {
		log.Print("não salvei a pista: ", err)
	}
}

// pistasPara lista as pistas daquele comprimento em que o piloto já andou com aquele carro
func (n *Nucleo) pistasPara(e naEspera, cliente string) (l string) {
	arqs, _ := filepath.Glob(filepath.Join(n.pastaPistas(), fmt.Sprintf("%s_*_%d.json", cliente, e.CarroID)))
	for _, arq := range arqs {
		if t, err := leTracados(arq); err == nil && math.Abs(t.Comp/e.Comp-1) < .02 {
			l += fmt.Sprint(t.PistaID, " ")
		}
	}
	return
}

// pistaDe acha, entre as pistas em que o piloto já andou com o mesmo carro, a que combina com a volta
func (n *Nucleo) pistaDe(b *Blap, cliente string) (melhor *Tracados) {
	arqs, _ := filepath.Glob(filepath.Join(n.pastaPistas(), "*.json"))
	nota := .8
	for _, arq := range arqs {
		t, err := leTracados(arq)
		if err != nil || len(t.Voltas) == 0 || strconv.Itoa(t.Cliente) != cliente || t.CarroID != b.CarroID || math.Abs(t.Comp/b.Comp-1) >= .02 {
			continue
		}
		d, _, ok := traca(b.Pontos, quantosPontos(t.Comp), b.T)
		if !ok {
			continue
		}
		if x := parecida(velocidades(d), velocidades(t.Voltas[0].D)); x > nota {
			melhor, nota = t, x
		}
	}
	return
}

func referencia(b *Blap, t *Tracados, uid, nome string) map[string]any {
	n := quantosPontos(t.Comp)
	d, rumo, _ := traca(b.Pontos, n, b.T)
	return map[string]any{"uid": uid, "para": "eu", "chave": fmt.Sprintf("%d_%d_dia", t.PistaID, t.CarroID), "pista": t.Pista, "carro": t.Carro,
		"n": n, "comp": t.Comp, "nome": nome, "origem": "blap", "quando": time.Now().UnixMilli(), "rumo": rumo,
		"volta": map[string]any{"q": 0, "t": arred(b.T, 3), "l": 0, "tp": 0, "ta": 0, "d": d}}
}

var temporada = regexp.MustCompile(`(?i)(20\d\d)[\\/]season (\d)[\\/]week (\d{1,2})(?:[\\/]|$)`)

// epoca diz de que temporada e semana do iRacing é o arquivo: pelas pastas do pacote ou, sem elas, pela data
func epoca(chave string, mexido time.Time) (ano, temp, semana int) {
	if m := temporada.FindStringSubmatch(chave); m != nil {
		ano, _ = strconv.Atoi(m[1])
		temp, _ = strconv.Atoi(m[2])
		semana, _ = strconv.Atoi(m[3])
		return
	}
	d := mexido.AddDate(0, 0, 17) // a primeira temporada do ano começa em meados de dezembro
	ano, temp = d.Year(), (int(d.Month())+2)/3
	return ano, temp, int(d.Sub(time.Date(ano, time.Month(temp*3-2), 1, 0, 0, 0, 0, d.Location())).Hours())/(24*7) + 1
}

type achada struct {
	k, soma, nome string
	ordem         int
	b             *Blap
	t             *Tracados
}

// enviaReferencias examina os .blap das pastas do iRacing e manda os que são de outra pessoa. Entram visíveis só para o piloto.
// De cada pista e carro vai só a semana mais nova, porque os carros mudam a cada temporada.
func (n *Nucleo) enviaReferencias(m Membro) (falta bool) {
	if !n.buscaReferencia() {
		return false
	}
	if n.adiada = n.naPista(); n.adiada {
		return false
	}
	r := n.leReferencias()
	vistos, esperas, nova, achadas := map[string]string{}, map[string]naEspera{}, map[string]int{}, []achada{}
	todos := n.blaps()
	for k, arq := range todos {
		if !n.buscaReferencia() {
			return false
		}
		if v := r.Vistos[k]; v != "" && v != esperandoVolta {
			vistos[k] = v
			continue
		}
		if e, ok := r.Esperas[k]; ok && n.pistasPara(e, m.IRacing) == e.Pistas {
			vistos[k], esperas[k] = esperandoVolta, e
			continue
		}
		// O iRacing põe o número da conta no nome das voltas que guarda: as do próprio chefe nem são abertas
		if strings.HasPrefix(k, "lapfiles") && strings.HasPrefix(filepath.Base(arq), m.IRacing+"_") {
			vistos[k] = doProprio
			continue
		}
		if n.adiada = n.adiada || n.naPista(); n.adiada { // entrou na pista no meio da busca: o resto fica para depois
			if e, ok := r.Esperas[k]; ok {
				vistos[k], esperas[k] = esperandoVolta, e
			}
			continue
		}
		bruto, err := os.ReadFile(arq)
		if err != nil { // em uso, ou na nuvem do OneDrive e sem internet
			falta = true
			continue
		}
		b, err := leBlap(bruto)
		if err != nil {
			vistos[k] = "não reconhecido"
			log.Printf("referência: um .blap de %d bytes em %s não foi reconhecido", len(bruto), filepath.Dir(k)) // sem o nome, que traz a conta de alguém
			continue
		}
		if b.Cliente == 0 && strings.HasPrefix(k, "lapfiles") { // pode ser uma volta do próprio chefe
			vistos[k] = "sem dono"
			continue
		}
		if strconv.Itoa(b.Cliente) == m.IRacing {
			vistos[k] = doProprio
			continue
		}
		t := n.pistaDe(b, m.IRacing)
		if t == nil {
			e := naEspera{CarroID: b.CarroID, Comp: b.Comp}
			e.Pistas = n.pistasPara(e, m.IRacing)
			vistos[k], esperas[k] = esperandoVolta, e
			continue
		}
		var mexido time.Time
		if i, err := os.Stat(arq); err == nil {
			mexido = i.ModTime()
		}
		// O nome do arquivo costuma trazer o número da conta de quem fez a volta, então não é usado
		ano, temp, semana := epoca(k, mexido)
		a := achada{k: k, soma: fmt.Sprintf("%x", sha256.Sum256(bruto)), nome: fmt.Sprintf("Referência %d T%d, semana %d", ano, temp, semana), ordem: ano*1000 + temp*100 + semana, b: b, t: t}
		achadas = append(achadas, a)
		nova[pistaECarro(t)] = max(nova[pistaECarro(t)], a.ordem, r.Novas[pistaECarro(t)])
	}
	if n.adiada { // sem ver todas, não dá para saber qual é a semana mais nova
		achadas = nil
	}
	for _, a := range achadas {
		p := pistaECarro(a.t)
		if r.Enviadas[a.soma] {
			vistos[a.k] = "enviada"
			continue
		}
		if a.ordem < nova[p] {
			vistos[a.k] = "há uma mais nova"
			continue
		}
		if err := n.Nuvem.EnviaReferencia(a.b, a.t, a.nome, a.soma); err != nil {
			log.Print("referência: ", err)
			falta = true
			continue
		}
		vistos[a.k], r.Enviadas[a.soma], r.Novas[p] = "enviada", true, a.ordem
	}
	r.Vistos, r.Esperas = vistos, esperas
	n.salvaReferencias(r)
	conta := map[string]int{}
	for _, v := range vistos {
		conta[v]++
	}
	if x := fmt.Sprintf("referências: %d arquivos .blap em %s: %v", len(todos), n.IRacing, conta); x != n.contou {
		n.contou = x
		log.Print(x)
	}
	return falta
}

func pistaECarro(t *Tracados) string { return fmt.Sprintf("%d_%d", t.PistaID, t.CarroID) }

func (n *Nuvem) EnviaReferencia(b *Blap, t *Tracados, nome, soma string) error {
	if err := n.Entra(); err != nil {
		return err
	}
	doc := "referencias/" + url.PathEscape(fmt.Sprintf("%s_%d_%d_%s", n.UID, t.PistaID, t.CarroID, soma[:12]))
	_, err := n.banco("PATCH", doc+"?currentDocument.exists=false", referencia(b, t, n.UID, nome))
	if err == errJaExiste || err == errNegado {
		// As regras não deixam regravar. Se já está lá, este PC ou outro do piloto enviou antes
		if _, e := n.banco("GET", doc, nil); e == nil {
			return nil
		}
	}
	return err
}
