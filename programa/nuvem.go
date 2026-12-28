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

// Trocados na compilação de teste (-ldflags -X) para apontar aos emuladores.
var (
	enderecoApp   = "https://brutus-racing.web.app"
	enderecoToken = "https://securetoken.googleapis.com"
	enderecoBanco = "https://firestore.googleapis.com"
	projeto       = "brutus-racing"
	// Serviço que manda os alertas da corrida ao celular do time. O app tem o mesmo endereço em public/sinal.js
	enderecoAlertas = "https://brutus-aovivo.fabioribeiroqueiroz.workers.dev"
	chaveFixa       = ""
)

var (
	errDesligado = errors.New("o Google pediu para ligar a conta de novo")
	errNaoExiste = errors.New("não existe")
	errJaExiste  = errors.New("já existe")
	errNegado    = errors.New("sem permissão")
	errMudou     = errors.New("o documento mudou no meio")
)

// Nuvem grava os treinos com a conta do próprio piloto, sob as mesmas regras do app.
type Nuvem struct {
	Renovacao string       // chave de renovação, guardada cifrada pelo Windows
	Trocou    func(string) // chamada quando o Google devolve uma chave nova
	UID       string
	Envios    []Envio // gravações aceitas nesta rodada
	http      http.Client
	chave, id string
	vence     time.Time
}

func novaNuvem(renovacao string) *Nuvem {
	return &Nuvem{Renovacao: renovacao, http: http.Client{Timeout: 20 * time.Second}}
}

func (n *Nuvem) baixa(caminho string) ([]byte, error) {
	r, err := n.http.Get(enderecoApp + caminho)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode == 404 {
		return nil, errNaoExiste
	}
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("%s respondeu %d", caminho, r.StatusCode)
	}
	return io.ReadAll(io.LimitReader(r.Body, 1<<20))
}

func (n *Nuvem) Entra() error {
	if n.Renovacao == "" {
		return errDesligado
	}
	if n.id != "" && time.Until(n.vence) > 2*time.Minute {
		return nil
	}
	if n.chave == "" {
		n.chave = chaveFixa
	}
	if n.chave == "" {
		b, err := n.baixa("/__/firebase/init.json")
		if err != nil {
			return err
		}
		var c struct{ APIKey string }
		if err := json.Unmarshal(b, &c); err != nil || c.APIKey == "" {
			return errors.New("o app não informou a chave pública do projeto")
		}
		n.chave = c.APIKey
	}
	r, err := n.http.PostForm(enderecoToken+"/v1/token?key="+url.QueryEscape(n.chave), url.Values{"grant_type": {"refresh_token"}, "refresh_token": {n.Renovacao}})
	if err != nil {
		return errors.New("sem conexão com o Google") // o erro original traz o endereço com a chave
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if r.StatusCode != 200 {
		for _, c := range []string{"TOKEN_EXPIRED", "USER_DISABLED", "USER_NOT_FOUND", "INVALID_REFRESH_TOKEN"} {
			if strings.Contains(string(b), c) {
				return errDesligado
			}
		}
		return fmt.Errorf("o Google respondeu %d", r.StatusCode)
	}
	var t struct {
		ID        string `json:"id_token"`
		Renovacao string `json:"refresh_token"`
		UID       string `json:"user_id"`
		Vale      string `json:"expires_in"`
	}
	if err := json.Unmarshal(b, &t); err != nil || t.ID == "" || t.UID == "" {
		return errors.New("resposta inesperada do Google")
	}
	seg, _ := strconv.Atoi(t.Vale)
	n.id, n.UID, n.vence = t.ID, t.UID, time.Now().Add(time.Duration(seg)*time.Second)
	if t.Renovacao != "" && t.Renovacao != n.Renovacao {
		n.Renovacao = t.Renovacao
		if n.Trocou != nil {
			n.Trocou(t.Renovacao)
		}
	}
	return nil
}

// banco fala com o Firestore. Toda gravação passa por aqui e fica anotada em Envios, para o piloto conferir.
func (n *Nuvem) banco(metodo, caminho string, d map[string]any) (map[string]any, error) {
	if err := n.Entra(); err != nil {
		return nil, err
	}
	var b []byte
	if d != nil {
		b, _ = json.Marshal(map[string]any{"fields": campos(d)})
	}
	q, err := http.NewRequest(metodo, enderecoBanco+"/v1/projects/"+projeto+"/databases/(default)/documents/"+caminho, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	q.Header.Set("Authorization", "Bearer "+n.id)
	q.Header.Set("Content-Type", "application/json")
	r, err := n.http.Do(q)
	if err != nil {
		return nil, errors.New("sem conexão com o app")
	}
	defer r.Body.Close()
	b, _ = io.ReadAll(io.LimitReader(r.Body, 8<<20))
	switch r.StatusCode {
	case 200:
		if d != nil {
			doc, _, _ := strings.Cut(caminho, "?")
			n.Envios = append(n.Envios, Envio{doc, d})
		}
		var m map[string]any
		return m, json.Unmarshal(b, &m)
	case 401:
		n.id = ""
	case 403:
		return nil, errNegado
	case 404:
		return nil, errNaoExiste
	case 409:
		return nil, errJaExiste
	case 400:
		if bytes.Contains(b, []byte("FAILED_PRECONDITION")) { // alguém mudou o documento entre a leitura e a gravação
			return nil, errMudou
		}
	}
	return nil, fmt.Errorf("o banco respondeu %d", r.StatusCode)
}

// Conversão entre valores comuns e o formato do Firestore

func paraBanco(v any) map[string]any {
	switch x := v.(type) {
	case string:
		return map[string]any{"stringValue": x}
	case bool:
		return map[string]any{"booleanValue": x}
	case int:
		return map[string]any{"integerValue": strconv.Itoa(x)}
	case int64:
		return map[string]any{"integerValue": strconv.FormatInt(x, 10)}
	case float64:
		return map[string]any{"doubleValue": x}
	case []any:
		l := make([]any, len(x))
		for i, e := range x {
			l[i] = paraBanco(e)
		}
		return map[string]any{"arrayValue": map[string]any{"values": l}}
	case map[string]any:
		return map[string]any{"mapValue": map[string]any{"fields": campos(x)}}
	}
	return map[string]any{"nullValue": nil}
}

func campos(m map[string]any) map[string]any {
	o := map[string]any{}
	for k, v := range m {
		o[k] = paraBanco(v)
	}
	return o
}

func texto(doc map[string]any, k string) string {
	f, _ := doc["fields"].(map[string]any)
	v, _ := f[k].(map[string]any)
	s, _ := v["stringValue"].(string)
	return s
}

func numero(doc map[string]any, k string) float64 {
	f, _ := doc["fields"].(map[string]any)
	v, _ := f[k].(map[string]any)
	if d, ok := v["doubleValue"].(float64); ok {
		return d
	}
	s, _ := v["integerValue"].(string)
	x, _ := strconv.ParseFloat(s, 64)
	return x
}

// deBanco desfaz o formato do Firestore
func deBanco(v any) any {
	m, _ := v.(map[string]any)
	for k, x := range m {
		switch k {
		case "integerValue":
			s, _ := x.(string)
			i, _ := strconv.ParseInt(s, 10, 64)
			return i
		case "arrayValue":
			a, _ := x.(map[string]any)
			vs, _ := a["values"].([]any)
			l := make([]any, len(vs))
			for i := range vs {
				l[i] = deBanco(vs[i])
			}
			return l
		case "mapValue":
			d, _ := x.(map[string]any)
			return simples(d)
		case "nullValue":
			return nil
		default:
			return x
		}
	}
	return nil
}

// simples devolve os campos de um documento como valores comuns
func simples(doc map[string]any) map[string]any {
	f, _ := doc["fields"].(map[string]any)
	o := map[string]any{}
	for k, v := range f {
		o[k] = deBanco(v)
	}
	return o
}

func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case int:
		return float64(x)
	}
	return 0
}

type Membro struct{ Nome, Status, Piloto, IRacing, Papel string }

func (n *Nuvem) Membro() (Membro, error) {
	if err := n.Entra(); err != nil {
		return Membro{}, err
	}
	d, err := n.banco("GET", "membros/"+url.PathEscape(n.UID), nil)
	if err != nil {
		return Membro{}, err
	}
	return Membro{texto(d, "nome"), texto(d, "status"), texto(d, "piloto"), texto(d, "iracing"), texto(d, "papel")}, nil
}

// Publicada devolve o número da versão que o dono da equipe publicou no app. Sem conta ou sem conexão, vazio
func (n *Nuvem) Publicada() string {
	d, err := n.banco("GET", "config/programa", nil)
	if err != nil && err != errNaoExiste && err != errDesligado {
		log.Print("versão publicada: ", err)
	}
	return texto(d, "publicada")
}

func (n *Nuvem) Provas() ([]Prova, error) {
	var out []Prova
	for pag := ""; ; {
		d, err := n.banco("GET", "provas?pageSize=100&pageToken="+url.QueryEscape(pag), nil)
		if err != nil {
			return nil, err
		}
		l, _ := d["documents"].([]any)
		for _, x := range l {
			p, _ := x.(map[string]any)
			nome, _ := p["name"].(string)
			larg := numero(p, "largadaReal")
			if larg == 0 {
				larg = numero(p, "largada")
			}
			out = append(out, Prova{nome[strings.LastIndex(nome, "/")+1:], texto(p, "nome"), texto(p, "evento"), texto(p, "carro"), larg, numero(p, "volta"), numero(p, "dur"), simples(p)})
		}
		if pag, _ = d["nextPageToken"].(string); pag == "" {
			return out, nil
		}
	}
}

// camposRating são os números do piloto, com a data da leitura
func camposRating(r *Rating) map[string]any {
	d := map[string]any{"ir": r.IR, "irEm": r.Em}
	if r.Carteira != "" {
		d["lic"], d["licEm"] = r.Carteira, r.Em
	}
	return d
}

// GravaRating atualiza o iRating e a carteira do próprio piloto. Fica de fora o que o app já tem mais recente, como um
// iRating digitado depois da leitura. Não cria piloto nem mexe em outro campo.
func (n *Nuvem) GravaRating(piloto string, r *Rating) error {
	doc := "pilotos/" + url.PathEscape(piloto)
	atual, err := n.banco("GET", doc, nil)
	if err != nil {
		return err
	}
	d := camposRating(r)
	for k, em := range map[string]string{"ir": "irEm", "lic": "licEm"} {
		if numero(atual, em) >= float64(r.Em) {
			delete(d, k)
			delete(d, em)
		}
	}
	if len(d) == 0 {
		return nil
	}
	grava := func() error {
		q := url.Values{"currentDocument.exists": {"true"}}
		for k := range d {
			q.Add("updateMask.fieldPaths", k)
		}
		_, err := n.banco("PATCH", doc+"?"+q.Encode(), d)
		return err
	}
	err = grava()
	if _, tem := d["lic"]; err == errNegado && tem && d["ir"] != nil { // as regras do app podem ainda não aceitar a carteira
		delete(d, "lic")
		delete(d, "licEm")
		err = grava()
	}
	return err
}

func corta(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func nomePista(pista, config string) string {
	if config != "" {
		pista += " (" + config + ")"
	}
	return corta(pista, 80)
}

func registro(s *Sessao, r Resumo, uid, piloto, prova string) map[string]any {
	vs := make([]any, len(r.Lista))
	for i, v := range r.Lista {
		vs[i] = map[string]any{"t": arred(v.T, 3), "c": arred(v.C, 3)}
	}
	d := map[string]any{
		"piloto": piloto, "uid": uid, "prova": prova, "origem": "programa", "quando": s.Quando, "cond": r.Cond,
		"n": r.N, "volta": arred(r.Volta, 3), "cons": arred(r.Cons, 3), "melhor": arred(r.Melhor, 3),
		"stint": r.Stint, "desvio": arred(r.Desvio, 3), "tpista": arred(r.TPista, 1), "tar": arred(r.TAr, 1),
		"inc": r.Inc, "pista": nomePista(s.Pista, s.Config), "carro": corta(s.Carro, 80), "tipo": corta(s.Tipo, 80),
		"pistaId": s.PistaID, "carroId": s.CarroID, "vs": vs,
	}
	if s.Tanque >= 1 {
		d["tanque"] = arred(s.Tanque, 1)
	}
	return d
}

// Envia grava um documento por condição. Depois da primeira vez só atualiza os números,
// sem mexer na prova nem na observação, e não recria o que foi apagado no app.
func (n *Nuvem) Envia(s *Sessao, piloto string, provas []Prova, evs []Evento) error {
	if s.Enviados == nil {
		s.Enviados = map[string]string{}
	}
	for _, r := range s.Resume() {
		if s.Enviados[r.Cond] == "apagado" {
			continue
		}
		d := registro(s, r, n.UID, piloto, achaProva(s, r.Volta, provas, evs, float64(time.Now().UnixMilli())))
		doc := "treinos/" + url.PathEscape(n.UID+"_"+s.ID+"_"+r.Cond)
		if s.Enviados[r.Cond] == "" {
			_, err := n.banco("PATCH", doc+"?currentDocument.exists=false", d)
			if err == nil {
				s.Enviados[r.Cond] = "ok"
				continue
			}
			if err != errJaExiste {
				return err
			}
			s.Enviados[r.Cond] = "ok"
		}
		for _, k := range []string{"prova", "piloto", "uid"} {
			delete(d, k)
		}
		q := url.Values{"currentDocument.exists": {"true"}}
		for k := range d {
			q.Add("updateMask.fieldPaths", k)
		}
		_, err := n.banco("PATCH", doc+"?"+q.Encode(), d)
		if err == errNaoExiste {
			s.Enviados[r.Cond] = "apagado"
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func tempo(s float64) string {
	d := int(math.Round(s * 10))
	return fmt.Sprintf("%d:%02d.%d", d/600, d/10%60, d%10)
}
