package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Nucleo junta a captura, o arquivo no disco e o envio. Cada volta é salva no PC antes de ir para o app.
type Nucleo struct {
	Pasta   string
	IRacing string // pasta do iRacing em Documentos
	Avisa   func(estado, treino string)
	Nuvem   *Nuvem
	mu      sync.Mutex
	col     Coletor
	s       *Sessao
	chaveS  string
	info    Info
	infoN   int
	estado  string
	rating  *Rating // à espera de envio
	tracar  bool    // o piloto disse sim ao traçado
	chefe   bool    // só na conta do chefe o programa procura voltas de referência
	tr      Tracador
	acorda  chan struct{}
	vivo    Vivo // o stint em andamento numa corrida de equipe
	vivoEm  int64
	pulso   chan struct{} // há novidade no Ao vivo

	enviado [2]string // texto do último envio de treinos e do Ao vivo

	tracouEm time.Time // último envio de traçado
	contou   string    // último resumo das referências no registro
	guiou    time.Time // última vez em que o piloto estava no carro, na pista
	adiada   bool      // a busca de referências espera o piloto sair da pista
}

func (n *Nucleo) diz(e string) {
	n.mu.Lock()
	mudou := e != n.estado
	n.estado = e
	t := n.treino()
	n.mu.Unlock()
	if mudou {
		log.Print(e)
	}
	n.Avisa(e, t)
}

func plural(n int, um, varios string) string {
	if n == 1 {
		return "1 " + um
	}
	return fmt.Sprint(n, " ", varios)
}

func (n *Nucleo) treino() string {
	if n.s == nil {
		return "Nenhum treino ainda"
	}
	ok, melhor := 0, 0.0
	for _, v := range n.s.Voltas {
		if v.Ok {
			ok++
		}
		if v.T > 0 && (melhor == 0 || v.T < melhor) {
			melhor = v.T
		}
	}
	if r := n.s.Resume(); len(r) > 0 {
		x := r[len(r)-1]
		return fmt.Sprintf("%s: %s, média %s, %s L/volta", n.s.Pista, plural(x.N, "volta", "voltas"), tempo(x.Volta), strings.Replace(fmt.Sprintf("%.2f", x.Cons), ".", ",", 1))
	}
	return fmt.Sprintf("%s: %s, e o envio pede %d", n.s.Pista, plural(ok, "volta limpa", "voltas limpas"), minVoltas(melhor))
}

// Le trata uma leitura da telemetria
func (n *Nucleo) Le(t *Telemetria) {
	a := t.Amostra()
	n.mu.Lock()
	chave := fmt.Sprint(a.Unica, "/", a.Num)
	if u := t.i32(12); u != n.infoN || chave != n.chaveS {
		n.info, n.infoN = leInfo(t.Texto()), u
	}
	if chave != n.chaveS {
		n.chaveS, n.s = chave, nil
	}
	if a.Pilotando {
		n.guiou = time.Now()
	}
	n.anota(a)
	n.vivo.Le(a, n.info, relogio())
	n.vivoEm = relogio()
	if n.vivo.mudou {
		n.vivo.mudou = false
		select {
		case n.pulso <- struct{}{}:
		default:
		}
	}
	if n.tracar {
		n.tr.Le(a, t.Ponto())
	}
	v := n.col.Le(a)
	if v == nil || strings.Contains(n.info.Tipos[a.Num], "Qualify") || n.info.Pista == "" {
		n.mu.Unlock()
		return
	}
	if n.s == nil {
		n.abre(a)
	}
	n.guardaTracado(*v)
	n.s.Voltas = append(n.s.Voltas, *v)
	n.s.Tanque, n.s.Pendente, n.s.Atualizada = n.info.Tanque, true, time.Now()
	if err := n.salva(n.s); err != nil {
		log.Print("não salvei no disco: ", err)
	}
	e, tr := n.estado, n.treino()
	n.mu.Unlock()
	n.Avisa(e, tr)
	select {
	case n.acorda <- struct{}{}:
	default:
	}
}

// Rating é o iRating e a carteira de Sports Car do próprio piloto numa sessão
type Rating struct {
	IR, Cliente, SubSessao int
	Carteira               string // vazia se o iRacing não informou
	Em                     int64
	visto                  bool // já enviado
}

var formatoCarteira = regexp.MustCompile(`^[A-Z]{1,3} \d\.\d\d$`)

// anota guarda o iRating e a carteira quando o piloto entra na pista, uma vez por sessão online de Sports Car.
// Offline não há número de subsessão, e o iRacing informa iRating 1 e carteira "R 0.01". Ao rever uma corrida, os números são antigos.
// As outras categorias têm iRating e carteira próprios.
func (n *Nucleo) anota(a Amostra) {
	in := n.info
	if !a.Pilotando || in.SubSessao == 0 || in.Modo != "full" || in.IRating <= 1 || in.IRating > 15000 || !esportivo(in.Categoria) {
		return
	}
	if !formatoCarteira.MatchString(in.Carteira) {
		in.Carteira = ""
	}
	if r := n.rating; r != nil && r.SubSessao == in.SubSessao && r.Cliente == in.Cliente && r.IR == in.IRating && r.Carteira == in.Carteira {
		return
	}
	n.rating = &Rating{IR: in.IRating, Carteira: in.Carteira, Cliente: in.Cliente, SubSessao: in.SubSessao, Em: time.Now().UnixMilli()}
	log.Printf("iRating %d, carteira %q", in.IRating, in.Carteira)
	select {
	case n.acorda <- struct{}{}:
	default:
	}
}

func esportivo(cat string) bool {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(cat), " ", ""), "_", "") == "sportscar"
}

func (n *Nucleo) enviaRating(m Membro) (falhou bool) {
	n.mu.Lock()
	r := n.rating
	n.mu.Unlock()
	if r == nil || r.visto || strconv.Itoa(r.Cliente) != m.IRacing {
		return false
	}
	if err := n.Nuvem.GravaRating(m.Piloto, r); err != nil {
		log.Print("iRating: ", err)
		return true
	}
	n.mu.Lock()
	r.visto = true
	n.mu.Unlock()
	return false
}

func (n *Nucleo) abre(a Amostra) {
	agora, in := time.Now(), n.info
	base := strconv.Itoa(in.SubSessao)
	if in.SubSessao == 0 { // treino sozinho: o iRacing não dá número
		base = "t" + strconv.FormatInt(agora.UnixMilli(), 36)
	}
	id := fmt.Sprintf("%s_%d_%d", base, a.Num, in.CarroID)
	n.s = &Sessao{ID: id, Quando: agora.UnixMilli(), Pista: in.Pista, Config: in.Config, PistaID: in.PistaID,
		Carro: in.Carro, CarroID: in.CarroID, Cliente: in.Cliente, Tipo: in.Tipos[a.Num], Tanque: in.Tanque, Enviados: map[string]string{}}
	// O programa ou o iRacing foi reaberto no meio da mesma sessão: continua de onde parou
	if velha, err := leSessao(n.arquivo(id)); err == nil && velha.Cliente == in.Cliente {
		n.s = velha
		for _, v := range velha.Voltas {
			n.col.seq = max(n.col.seq, v.Seq+1)
		}
	}
}

func (n *Nucleo) arquivo(id string) string { return filepath.Join(n.Pasta, "treinos", id+".json") }

func leSessao(arq string) (*Sessao, error) {
	b, err := os.ReadFile(arq)
	if err != nil {
		return nil, err
	}
	s := &Sessao{}
	return s, json.Unmarshal(b, s)
}

func (n *Nucleo) salva(s *Sessao) error {
	arq := n.arquivo(s.ID)
	os.MkdirAll(filepath.Dir(arq), 0o700)
	b, _ := json.Marshal(s)
	if err := os.WriteFile(arq+".novo", b, 0o600); err != nil {
		return err
	}
	return os.Rename(arq+".novo", arq)
}

// mostraEnvio escreve o último envio de treinos (0) e o do Ao vivo (1) no mesmo arquivo
func (n *Nucleo) mostraEnvio(qual int, l []Envio) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.enviado[qual] = textoEnvios(l, time.Now())
	t := n.enviado[0]
	if n.enviado[1] != "" {
		t = strings.TrimPrefix(t+"\r\n\r\nAo vivo, corrida de equipe\r\n", "\r\n\r\n") + n.enviado[1]
	}
	os.WriteFile(filepath.Join(n.Pasta, "ultimo-envio.txt"), []byte(t), 0o600)
}

// Envia manda tudo o que está pendente. Devolve verdadeiro se convém tentar de novo.
func (n *Nucleo) Envia() bool {
	n.Nuvem.Envios = nil
	defer func() {
		if len(n.Nuvem.Envios) > 0 {
			n.mostraEnvio(0, n.Nuvem.Envios)
		}
	}()
	arqs, _ := filepath.Glob(filepath.Join(n.Pasta, "treinos", "*.json"))
	var pend []*Sessao
	n.mu.Lock()
	for _, a := range arqs {
		s, err := leSessao(a)
		if err != nil {
			continue
		}
		if s.Pendente && len(s.Resume()) > 0 {
			pend = append(pend, s)
		} else if time.Since(s.Atualizada) > 30*24*time.Hour {
			os.Remove(a)
		}
	}
	n.mu.Unlock()

	m, err := n.Nuvem.Membro()
	switch {
	case err == errDesligado:
		n.diz("Falta ligar o programa à sua conta")
		return false
	case err == errNaoExiste:
		n.diz("Peça a entrada na equipe em " + strings.TrimPrefix(enderecoApp, "https://"))
		return true
	case err != nil:
		n.diz("Sem conexão com o app. Os treinos ficam guardados no PC")
		return true
	case m.Status != "ativo":
		n.diz("Esperando o chefe aprovar a sua entrada")
		return true
	case m.Piloto == "":
		n.diz("O chefe precisa ligar você a um piloto da escala")
		return true
	}
	provas, err := n.Nuvem.Provas()
	if err != nil {
		n.diz("Sem conexão com o app. Os treinos ficam guardados no PC")
		return true
	}
	js, err := n.Nuvem.baixa("/eventos.js")
	if err != nil {
		n.diz("Sem conexão com o app. Os treinos ficam guardados no PC")
		return true
	}
	evs := leEventos(string(js))
	js, err = n.Nuvem.baixa("/carros.js")
	if err != nil && err != errNaoExiste {
		n.diz("Sem conexão com o app. Os treinos ficam guardados no PC")
		return true
	}
	juntaCarros(evs, string(js))
	n.mu.Lock()
	n.chefe = m.Papel == "chefe"
	n.mu.Unlock()
	resta := n.enviaRating(m)
	resta = n.enviaTracados(m) || resta
	if len(pend) == 0 {
		n.diz("Tudo certo, " + m.Nome + ". Pronto para o próximo treino")
		return n.enviaReferencias(m) || resta
	}
	falhou, outra := false, false
	for _, s := range pend {
		if s.UID != "" && s.UID != n.Nuvem.UID || strconv.Itoa(s.Cliente) != m.IRacing {
			outra = true // treino de outra pessoa neste PC
			continue
		}
		if err := n.Nuvem.Envia(s, m.Piloto, provas, evs); err != nil {
			log.Print("envio de ", s.ID, ": ", err)
			falhou = true
			continue
		}
		n.mu.Lock()
		// Voltas novas podem ter chegado durante o envio: só marca o que de fato foi
		atual := s
		if n.s != nil && n.s.ID == s.ID {
			atual = n.s
		} else if d, err := leSessao(n.arquivo(s.ID)); err == nil {
			atual = d
		}
		atual.Enviados, atual.UID, atual.Pendente = s.Enviados, n.Nuvem.UID, len(atual.Voltas) != len(s.Voltas)
		if err := n.salva(atual); err != nil {
			log.Print("não salvei no disco: ", err)
		}
		n.mu.Unlock()
	}
	switch {
	case falhou:
		n.diz("O app não aceitou o último treino. Vou tentar de novo")
	case outra:
		n.diz("O ID do iRacing neste PC é diferente do seu cadastro no app")
	default:
		n.diz("Treinos enviados, " + m.Nome)
	}
	return n.enviaReferencias(m) || falhou || outra || resta
}
