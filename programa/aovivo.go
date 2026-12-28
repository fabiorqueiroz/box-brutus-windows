package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Ao vivo: em corrida de equipe, o programa de quem está no carro conta ao app como vai o stint e quando ele deve acabar.
// Só fala com o piloto dentro do carro, em sessão com troca de pilotos, e só se a corrida está cadastrada no app.

const (
	entreSinais = 60 * time.Second // sem novidade, um sinal por minuto. O app dá por perdido depois de 3
	assenta     = 1500             // milissegundos até confiar nas leituras de quem acabou de sentar no carro
	carroParado = 30_000           // milissegundos no mesmo ponto da pista até contar como parado
	folgaTanque = 1.0              // litros a mais no tanque que já contam como abastecimento
	maxVoltasMd = 5                // voltas usadas na média de ritmo e consumo
)

// Fato é algo que muda a escala. Espera na fila até o app aceitar
type Fato struct {
	Tipo             string // largou, assumiu, parou, saiu ou fim
	Em, Ini, Fim     int64
	Voltas, Total    int
	Litros, Reparo   float64
	Batida, Cedo, Ok bool // Ok: o começo do stint foi visto por este programa
	Box              bool
}

// Vivo acompanha o stint de quem está no carro
type Vivo struct {
	chave           string
	ant             Amostra
	tem, dentro     bool
	entrou          int64  // quando sentou no carro. As primeiras leituras dizem que ele está na pista mesmo no box
	estado          string // pista, box, parado, reboque, fora ou fim
	desde           int64
	ini             int64 // começo do stint
	visto           bool  // o começo foi visto
	aberto          bool  // há um stint meu que ainda não foi registrado como encerrado
	feitas          int
	litrosV, tV     float64 // litros e hora da sessão ao cruzar a linha
	limpa           bool
	cons, ritmo     []float64
	posT            int64 // última vez em que o carro andou
	posP            float64
	entrada         Fato // foto do carro ao entrar no box
	minL            float64
	fechado, parou  bool // nesta passagem pelo box: stint já registrado; houve parada de verdade
	batida          bool
	faltavam        int
	fatos           []Fato
	base            Base
	verde           bool
	consPv, voltaPv float64 // da prova, até haver voltas medidas
	reserva         float64
	limite          int // voltas combinadas na escala para este stint, 0 se for até secar
	mudou           bool
}

// Base identifica a sessão em que o sinal nasceu
type Base struct {
	Info Info
	Num  int
}

func media(l []float64, padrao float64) float64 {
	if len(l) == 0 {
		return padrao
	}
	s := 0.0
	for _, x := range l {
		s += x
	}
	return s / float64(len(l))
}

func guardaMedia(l []float64, v float64) []float64 {
	if l = append(l, v); len(l) > maxVoltasMd {
		l = l[1:]
	}
	return l
}

func (v *Vivo) vai(estado string, agora int64) {
	if v.estado != estado {
		v.estado, v.desde, v.mudou = estado, agora, true
	}
}

func (v *Vivo) conta(f Fato) { v.fatos, v.mudou = append(v.fatos, f), true }

// resta diz quantas linhas de chegada ainda dá para cruzar neste stint, contando a volta em andamento, e quando ele acaba
func (v *Vivo) resta(a Amostra, agora int64) (n int, fim int64, ultimo bool) {
	volta, cons := media(v.ritmo, v.voltaPv), media(v.cons, v.consPv)
	if volta <= 0 || cons <= 0 {
		return 0, 0, false
	}
	pos := math.Max(0, math.Min(1, a.Pos))
	n = max(0, int(math.Floor((a.Litros-v.reserva)/cons+pos+1e-9)))
	if v.limite > 0 {
		n = min(n, max(0, v.limite-v.feitas))
	}
	fim = agora + int64(math.Max(0, float64(n)-pos)*volta*1000)
	// O relógio da sessão marca quanto falta para a bandeirada. Em sessão por voltas, vem um número enorme
	if a.Resta > 0 && a.Resta < 100*3600 {
		if bandeira := agora + int64(a.Resta*1000); fim >= bandeira {
			n, ultimo = int(math.Ceil(a.Resta/volta+pos)), true
			fim = agora + int64(math.Max(0, float64(n)-pos)*volta*1000)
		}
	}
	return
}

// comeca abre um stint
func (v *Vivo) comeca(agora int64, visto bool) {
	v.ini, v.visto, v.aberto, v.feitas = agora, visto, true, 0
	v.cons, v.ritmo, v.limpa, v.limite, v.batida = nil, nil, false, 0, false
}

func (v *Vivo) encerra() {
	if v.fechado || !v.aberto {
		return
	}
	f := v.entrada
	f.Tipo, f.Ini, f.Voltas, f.Ok, f.Batida = "parou", v.ini, v.feitas, v.visto, v.batida
	f.Cedo = v.faltavam >= 2 || float64(v.faltavam)*media(v.ritmo, v.voltaPv) >= 300 // a mesma conta de public/sinal.js
	v.conta(f)
	v.fechado, v.aberto = true, false
}

func (v *Vivo) entraBox(a, p Amostra, agora int64) {
	if a.Litros > p.Litros+folgaTanque && p.Pilotando { // volta direta ao box, com o tanque já cheio: vale a leitura anterior
		a.Litros, a.Pos = p.Litros, p.Pos
	}
	n, _, _ := v.resta(a, agora)
	v.faltavam = max(0, n-1) // a volta de entrada no box é a última do stint
	v.entrada = Fato{Em: agora, Fim: agora, Litros: a.Litros, Total: a.Voltas}
	v.minL, v.fechado, v.parou = a.Litros, !v.aberto, false
	v.vai("box", agora)
}

// Le trata uma leitura, com a hora do PC em milissegundos
func (v *Vivo) Le(a Amostra, in Info, agora int64) {
	chave := fmt.Sprint(in.SubSessao, "/", a.Num)
	if !in.Equipe || in.SubSessao == 0 || in.Modo != "full" {
		if v.chave != "" {
			*v = Vivo{}
		}
		return
	}
	if v.chave != chave {
		*v = Vivo{chave: chave, base: Base{in, a.Num}, voltaPv: v.voltaPv, consPv: v.consPv, reserva: v.reserva}
	}
	p, tinha := v.ant, v.tem
	v.ant, v.tem, v.base.Info = a, true, in
	if a.Estado >= 5 { // bandeirada
		if v.dentro && v.estado != "fim" {
			if v.aberto {
				v.entrada = Fato{Em: agora, Fim: agora, Litros: a.Litros, Total: a.Voltas}
				v.fechado, v.faltavam = false, 0
				v.encerra()
			}
			v.vai("fim", agora)
		}
		return
	}
	if a.Estado != 4 { // grade e volta de apresentação ainda não contam
		v.dentro = false
		return
	}
	if !v.verde {
		v.verde = true
		if a.Pilotando && tinha && p.Pilotando && p.Estado != 4 { // vi a bandeira verde do carro
			v.conta(Fato{Tipo: "largou", Em: agora, Ok: true})
			v.dentro, v.posT, v.posP = true, agora, a.Pos
			v.comeca(agora, true)
			if a.Box { // largada do box
				v.fechado = true
			}
			v.vai("pista", agora)
		}
	}
	if !a.Pilotando {
		v.entrou = 0
		if v.dentro {
			v.dentro = false
			if v.estado == "box" { // troca de piloto
				v.encerra()
			}
			v.vai("fora", agora)
		}
		return
	}
	if !v.dentro {
		if v.entrou == 0 {
			v.entrou = agora
		}
		if agora-v.entrou < assenta {
			return
		}
		v.dentro, v.posT, v.posP, v.limpa = true, agora, a.Pos, false
		if !v.aberto {
			v.comeca(agora, a.Box)
			v.fechado, v.minL, v.parou = true, a.Litros, a.Box
			v.conta(Fato{Tipo: "assumiu", Em: agora, Box: a.Box, Total: a.Voltas, Litros: a.Litros})
			v.entrada = Fato{Em: agora, Fim: agora}
		} else if a.Box && v.estado != "box" { // voltou ao carro, já no box
			v.entraBox(a, p, agora)
		}
		if a.Box {
			v.vai("box", agora)
		} else {
			v.vai("pista", agora)
		}
		return
	}

	// Linha de chegada. Num reboque o contador vai a zero e volta: só vale o passo de uma volta
	if a.Voltas == p.Voltas+1 && p.Voltas >= 0 {
		if v.limpa && !a.Box && !p.Box {
			if c, t := v.litrosV-a.Litros, a.T-v.tV; c > 0 && t > 20 {
				v.cons, v.ritmo = guardaMedia(v.cons, c), guardaMedia(v.ritmo, t)
			}
		}
		if !(a.Box && v.fechado) {
			v.feitas++
		}
		v.litrosV, v.tV, v.limpa = a.Litros, a.T, !a.Box
	}
	if a.Reboque || a.Reparo > 0 && a.Box {
		if !v.batida {
			v.batida, v.mudou = true, true
		}
	}
	if d := math.Abs(a.Pos - v.posP); d > .0003 {
		v.posT, v.posP = agora, a.Pos
	}
	if a.Box || a.Reboque || a.Litros > p.Litros+.05 {
		v.limpa = false
	}

	switch {
	case a.Reboque && !a.Box:
		v.vai("reboque", agora)
	case a.Box:
		if v.estado != "box" {
			v.entraBox(a, p, agora)
		}
		v.minL = math.Min(v.minL, a.Litros)
		v.entrada.Reparo = math.Max(v.entrada.Reparo, a.Reparo)
		if a.Litros > v.minL+folgaTanque {
			v.parou = true
			v.encerra()
		}
	case v.estado == "box": // saiu do box
		if v.fechado {
			v.conta(Fato{Tipo: "saiu", Em: agora, Reparo: v.entrada.Reparo, Litros: a.Litros})
			v.comeca(agora, true)
		}
		v.vai("pista", agora)
		v.posT = agora
	case agora-v.posT > carroParado:
		v.vai("parado", v.posT)
	default:
		v.vai("pista", agora)
	}
}

// perdeu trata o iRacing fechado ou travado com o piloto no carro
func (v *Vivo) perdeu(agora int64) {
	if v.dentro && v.estado != "fim" {
		v.dentro, v.tem = false, false
		v.vai("fora", agora)
	}
}

// sinal é o que o app recebe a cada minuto
func (v *Vivo) sinal(agora int64, uid, piloto string, n int) map[string]any {
	a := v.ant
	d := map[string]any{"uid": uid, "piloto": piloto, "em": agora, "estado": v.estado, "desde": v.desde, "n": n, "ini": v.ini,
		"voltas": v.feitas, "litros": arred(a.Litros, 1), "inc": a.IncTime, "box": a.Box, "batida": v.batida, "versao": versao}
	if volta, cons := media(v.ritmo, v.voltaPv), media(v.cons, v.consPv); volta > 0 && cons > 0 {
		d["volta"], d["cons"] = arred(volta, 2), arred(cons, 2)
	}
	switch v.estado {
	case "pista", "parado", "reboque":
		if r, fim, ultimo := v.resta(a, agora); fim > 0 {
			d["resta"], d["fim"], d["ultimo"] = r, fim, ultimo
		}
	case "box":
		d["faltavam"], d["rep"] = v.faltavam, arred(a.Reparo, 0)
	}
	return d
}

// provaAoVivo escolhe a corrida cadastrada em que o piloto está agora. O time do iRacing separa dois carros no mesmo evento
func provaAoVivo(provas []Prova, evs []Evento, in Info, tipo, piloto string, agora float64) (Prova, bool) {
	var l, meus []Prova
	for _, p := range provas {
		if !strings.Contains(tipo, "Race") && p.Campos["testeVivo"] != true {
			continue
		}
		if agora < p.Largada-36e5 || agora > p.Largada+(p.Dur+1)*36e5 {
			continue
		}
		if pista, _, _ := strings.Cut(eventoDe(p, evs).Pista, ","); pista != "" && !contem(pista, in.Pista, 4) {
			continue
		}
		if t, _ := p.Campos["time"].(string); t != "" && in.TimeID != 0 && t != strconv.Itoa(in.TimeID) {
			continue
		}
		l = append(l, p)
		if c, _ := p.Campos["corre"].(map[string]any); c[piloto] == true {
			meus = append(meus, p)
		}
	}
	if len(meus) > 0 {
		l = meus
	}
	if len(l) != 1 {
		return Prova{}, false
	}
	return l[0], true
}

func lista(v any) []any { l, _ := v.([]any); return append([]any{}, l...) }
func mapa(v any) map[string]any {
	m, _ := v.(map[string]any)
	o := map[string]any{}
	for k, x := range m {
		o[k] = x
	}
	return o
}

// aplica põe um fato na prova. Devolve só o que muda, ou nada se alguém já registrou à mão
func aplica(pv map[string]any, f Fato, piloto string, incTime int) map[string]any {
	reais, escala, larg := lista(pv["reais"]), lista(pv["escala"]), num(pv["largadaReal"])
	i := len(reais)
	naEscala := func(i int) string {
		if i >= len(escala) {
			return ""
		}
		p, _ := mapa(escala[i])["p"].(string)
		return p
	}
	põe := func() bool { // quem está no carro passa a ser o piloto deste stint
		if naEscala(i) == piloto || i >= len(escala) {
			return false
		}
		e := mapa(escala[i])
		e["p"] = piloto
		escala[i] = e
		return true
	}
	inicioDe := func() int64 {
		if i == 0 {
			return int64(larg)
		}
		u := mapa(reais[i-1])
		if s := num(u["saida"]); s > 0 {
			return int64(s)
		}
		return int64(num(u["fim"])) + 60_000
	}
	muda := map[string]any{}
	if f.Tipo == "largou" {
		if larg > 0 {
			return nil
		}
		muda["largadaReal"], muda["reais"] = f.Em, []any{}
		if f.Ok && põe() {
			muda["escala"] = escala
		}
		return muda
	}
	if larg == 0 {
		return nil
	}
	if incTime > 0 && num(pv["inc"]) != float64(incTime) {
		muda["inc"] = incTime
	}
	switch f.Tipo {
	case "assumiu":
		// O colega que saiu não tinha o programa: fecho o stint dele com o que dá para saber
		if ini, quem := inicioDe(), naEscala(i); f.Box && quem != "" && quem != piloto && f.Em-ini > 10*60_000 {
			soma := 0
			for _, r := range reais {
				soma += int(num(mapa(r)["voltas"]))
			}
			reais = append(reais, map[string]any{"p": quem, "ini": ini, "fim": max(ini+1000, f.Em-60_000), "voltas": max(1, f.Total-soma), "auto": true, "estimado": true})
			muda["reais"] = reais
			i++
		}
		if põe() {
			muda["escala"] = escala
		}
	case "parou":
		if i > 0 { // alguém já tocou em "Entrou no box": completo o registro dessa pessoa
			u := mapa(reais[i-1])
			if d := num(u["fim"]) - float64(f.Fim); u["auto"] != true && math.Abs(d) < 10*60_000 {
				u["fim"], u["auto"], u["litros"] = f.Fim, true, arred(f.Litros, 1)
				if f.Ok {
					u["voltas"] = max(1, f.Voltas)
				}
				reais[i-1] = u
				muda["reais"] = reais
				return muda
			}
		}
		ini := f.Ini
		if !f.Ok || i == 0 {
			ini = inicioDe()
		}
		r := map[string]any{"p": piloto, "ini": ini, "fim": max(ini+1000, f.Fim), "voltas": max(1, f.Voltas), "auto": true, "litros": arred(f.Litros, 1), "motivo": "plano"}
		if f.Cedo {
			r["motivo"] = "cedo"
		}
		if f.Batida {
			r["motivo"], r["batida"], r["prev"] = "batida", true, arred(f.Reparo/60, 1)
		}
		muda["reais"] = append(reais, r)
	case "saiu":
		if i == 0 {
			break
		}
		u := mapa(reais[i-1])
		if num(u["saida"]) > 0 || float64(f.Em) < num(u["fim"]) || float64(f.Em)-num(u["fim"]) > 3*36e5 {
			break
		}
		u["saida"], u["parado"] = f.Em, arred((float64(f.Em)-num(u["fim"]))/1000, 0)
		if u["batida"] == true {
			u["voltou"] = true
		}
		reais[i-1] = u
		muda["reais"] = reais
	}
	if len(muda) == 0 {
		return nil
	}
	return muda
}

// Transmissor manda o sinal e os fatos. Tem ligação própria com o app, para não esperar o envio dos treinos
type Transmissor struct {
	Nuvem    *Nuvem
	Alertas  string
	Mostra   func([]Envio) // para "Ver o último envio"
	membro   Membro
	provas   []Prova
	evs      []Evento
	leuEm    time.Time
	pv       string
	retomou  string
	disseFim string
}

const releProvas = 5 * time.Minute

func (x *Transmissor) carrega(agora time.Time) error {
	if x.leuEm.Add(releProvas).After(agora) && !x.leuEm.IsZero() {
		return nil
	}
	m, err := x.Nuvem.Membro()
	if err != nil {
		return err
	}
	ps, err := x.Nuvem.Provas()
	if err != nil {
		return err
	}
	if x.evs == nil {
		js, err := x.Nuvem.baixa("/eventos.js")
		if err != nil {
			return err
		}
		x.evs = leEventos(string(js))
	}
	x.membro, x.provas, x.leuEm = m, ps, agora
	return nil
}

// Manda faz uma rodada. Devolve verdadeiro se convém tentar logo de novo
func (x *Transmissor) Manda(n *Nucleo) (falta bool) {
	n.mu.Lock()
	if relogio()-n.vivoEm > 15_000 {
		n.vivo.perdeu(relogio())
	}
	v := n.vivo // cópia: a captura continua
	fatos := append([]Fato{}, v.fatos...)
	n.mu.Unlock()
	if v.estado == "" || v.estado == "fora" && len(fatos) == 0 && x.disseFim == v.chave+fmt.Sprint(v.desde) || v.estado == "fim" && len(fatos) == 0 && x.disseFim == v.chave+fmt.Sprint(v.desde) {
		return false
	}
	agora := time.UnixMilli(relogio())
	if err := x.carrega(agora); err != nil {
		return err != errDesligado && err != errNaoExiste
	}
	m, in := x.membro, v.base.Info
	if m.Status != "ativo" || m.Piloto == "" || strconv.Itoa(in.Cliente) != m.IRacing {
		return false
	}
	p, ok := provaAoVivo(x.provas, x.evs, in, in.Tipos[v.base.Num], m.Piloto, float64(agora.UnixMilli()))
	if !ok {
		return false
	}
	x.Nuvem.Envios = nil
	defer func() {
		if len(x.Nuvem.Envios) > 0 && x.Mostra != nil {
			x.Mostra(x.Nuvem.Envios)
		}
	}()
	doc := "provas/" + url.PathEscape(p.ID)
	bruta, err := x.Nuvem.banco("GET", doc, nil)
	if err != nil {
		return true
	}
	pv := simples(bruta)

	// Programa reaberto no meio do stint: continua de onde o último sinal parou
	if !v.visto && v.aberto && x.retomou != v.chave && len(fatos) > 0 && fatos[0].Tipo == "assumiu" && !fatos[0].Box {
		if d, err := x.Nuvem.banco("GET", "vivo/"+url.PathEscape(p.ID), nil); err == nil {
			if s := simples(d); s["piloto"] == m.Piloto && num(s["em"]) > float64(agora.UnixMilli()-30*60_000) && num(s["n"]) == float64(len(lista(pv["reais"]))) {
				n.mu.Lock()
				n.vivo.ini, n.vivo.visto = int64(num(s["ini"])), true
				n.vivo.feitas += int(num(s["voltas"]))
				v = n.vivo
				n.mu.Unlock()
			}
		} else if err != errNaoExiste {
			return true
		}
		x.retomou = v.chave
	}

	// Ninguém marcou a largada, e este programa não a viu: vale o relógio da sessão
	if num(pv["largadaReal"]) == 0 && v.dentro {
		em, dur := v.ini, num(pv["dur"])*3600
		if strings.Contains(in.Tipos[v.base.Num], "Race") && v.ant.Resta > 0 && v.ant.Resta < dur {
			em = relogio() - int64((dur-v.ant.Resta)*1000)
		}
		if len(fatos) == 0 || fatos[0].Tipo != "largou" {
			if err := x.registra(doc, &bruta, &pv, Fato{Tipo: "largou", Em: em}, m.Piloto, 0); err != nil {
				log.Print("ao vivo, largada: ", err)
				return err != errNegado
			}
		}
	}
	for _, f := range fatos {
		if err := x.registra(doc, &bruta, &pv, f, m.Piloto, v.ant.IncTime); err != nil {
			log.Print("ao vivo, ", f.Tipo, ": ", err)
			if err == errNegado { // o app não aceita, e insistir travaria o resto
				n.tiraFato()
				continue
			}
			return true
		}
		n.tiraFato()
	}
	x.pv = p.ID
	i := len(lista(pv["reais"]))
	n.mu.Lock()
	n.vivo.voltaPv, n.vivo.consPv, n.vivo.reserva = num(pv["volta"]), num(pv["cons"]), num(pv["reserva"])
	n.vivo.limite = 0
	if e := lista(pv["escala"]); i < len(e) {
		n.vivo.limite = int(num(mapa(e[i])["v"]))
	}
	v = n.vivo
	n.mu.Unlock()
	if v.estado == "fora" { // o colega que entrou pode já estar falando
		if d, err := x.Nuvem.banco("GET", "vivo/"+url.PathEscape(p.ID), nil); err == nil && texto(d, "piloto") != m.Piloto && numero(d, "em") > float64(v.desde) {
			x.disseFim = v.chave + fmt.Sprint(v.desde)
			return false
		}
	}
	s := v.sinal(relogio(), x.Nuvem.UID, m.Piloto, i)
	if _, err := x.Nuvem.banco("PATCH", "vivo/"+url.PathEscape(p.ID), s); err != nil {
		log.Print("sinal ao vivo: ", err)
		return true
	}
	if v.estado == "fora" || v.estado == "fim" {
		x.disseFim = v.chave + fmt.Sprint(v.desde)
	}
	if err := x.alerta(p.ID); err != nil {
		log.Print("serviço de alertas: ", err) // o app já recebeu; o próximo sinal tenta de novo
	}
	return false
}

func (n *Nucleo) tiraFato() {
	n.mu.Lock()
	if len(n.vivo.fatos) > 0 {
		n.vivo.fatos = n.vivo.fatos[1:]
	}
	n.mu.Unlock()
}

// registra grava um fato sem passar por cima de quem mexeu na prova ao mesmo tempo
func (x *Transmissor) registra(doc string, bruta, pv *map[string]any, f Fato, piloto string, inc int) error {
	for tentativa := 0; ; tentativa++ {
		d := aplica(*pv, f, piloto, inc)
		if d == nil {
			return nil
		}
		q := url.Values{}
		if t, _ := (*bruta)["updateTime"].(string); t != "" {
			q.Set("currentDocument.updateTime", t)
		}
		for k := range d {
			q.Add("updateMask.fieldPaths", k)
		}
		novo, err := x.Nuvem.banco("PATCH", doc+"?"+q.Encode(), d)
		if err == nil {
			if novo["fields"] != nil {
				*bruta, *pv = novo, simples(novo)
			} else {
				for k, v := range d {
					(*pv)[k] = v
				}
				delete(*bruta, "updateTime")
			}
			return nil
		}
		if err != errMudou || tentativa == 3 {
			return err
		}
		if *bruta, err = x.Nuvem.banco("GET", doc, nil); err != nil {
			return err
		}
		*pv = simples(*bruta)
	}
}

// alerta avisa o serviço de que há sinal novo. Vai só o número da prova: o resto ele lê do app com a permissão do piloto
func (x *Transmissor) alerta(prova string) error {
	if x.Alertas == "" {
		return nil
	}
	b, _ := json.Marshal(map[string]string{"prova": prova})
	q, err := http.NewRequest("POST", x.Alertas+"/sinal", bytes.NewReader(b))
	if err != nil {
		return err
	}
	q.Header.Set("Authorization", "Bearer "+x.Nuvem.id)
	q.Header.Set("Content-Type", "application/json")
	r, err := x.Nuvem.http.Do(q)
	if err != nil {
		return errors.New("sem conexão")
	}
	defer r.Body.Close()
	io.Copy(io.Discard, io.LimitReader(r.Body, 1<<16))
	if r.StatusCode >= 300 {
		return fmt.Errorf("respondeu %d", r.StatusCode)
	}
	return nil
}
