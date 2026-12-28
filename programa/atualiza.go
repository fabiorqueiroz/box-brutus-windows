package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Versao é o aviso de versão nova, publicado junto com o app: public/programa.json traz a do time, e
// public/programa-nova.json, a que espera o clique em Publicar.
// O arquivo pode morar em qualquer endereço: só é aceito se a impressão digital (SHA-256) for a deste aviso,
// que só muda por quem publica o app.
type Versao struct {
	Versao  string `json:"versao"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	Tamanho int64  `json:"tamanho"`
}

// versao é preenchida por montar.sh
var versao = "dev"

const maiorPrograma = 64 << 20

func partes(v string) (p [3]int, ok bool) {
	l := strings.Split(v, ".")
	if len(l) != 3 {
		return p, false
	}
	for i, x := range l {
		n, err := strconv.Atoi(x)
		if err != nil || n < 0 {
			return p, false
		}
		p[i] = n
	}
	return p, true
}

// maisNova nunca aceita voltar a uma versão antiga
func maisNova(nova, atual string) bool {
	a, ok1 := partes(nova)
	b, ok2 := partes(atual)
	if !ok1 || !ok2 {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// procuraVersao olha a versão do time e a nova, que só vale depois de publicada no app. O clique diz apenas o número:
// o endereço e a impressão digital vêm sempre do aviso.
func procuraVersao(c *http.Client, publicada string) (*Versao, error) {
	v, err := leAviso(c, "/programa.json")
	if publicada == "" {
		return v, err
	}
	if t, e := leAviso(c, "/programa-nova.json"); e != nil {
		log.Print("versão nova: ", e)
	} else if t != nil && t.Versao == publicada && (v == nil || maisNova(t.Versao, v.Versao)) {
		return t, nil
	}
	return v, err
}

func leAviso(c *http.Client, arq string) (*Versao, error) {
	r, err := c.Get(enderecoApp + arq)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode == 404 {
		return nil, nil
	}
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("%s respondeu %d", arq, r.StatusCode)
	}
	v := &Versao{}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(v); err != nil {
		return nil, err
	}
	if !maisNova(v.Versao, versao) {
		return nil, nil
	}
	seguro := strings.HasPrefix(v.URL, "https://") || strings.HasPrefix(enderecoApp, "http://127.0.0.1")
	if !seguro || len(v.SHA256) != 64 || v.Tamanho <= 0 || v.Tamanho > maiorPrograma {
		return nil, errors.New("aviso de versão incompleto")
	}
	return v, nil
}

// baixaVersao só deixa o arquivo no disco se ele for exatamente o anunciado
func baixaVersao(c *http.Client, v *Versao, arq string) (err error) {
	r, err := c.Get(v.URL)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("o arquivo respondeu %d", r.StatusCode)
	}
	f, err := os.Create(arq)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(r.Body, v.Tamanho+1))
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil && (n != v.Tamanho || !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), v.SHA256)) {
		err = errors.New("o arquivo baixado não é o anunciado")
	}
	if err != nil {
		os.Remove(arq)
	}
	return err
}

func clienteDownload() *http.Client { return &http.Client{Timeout: 10 * time.Minute} }
