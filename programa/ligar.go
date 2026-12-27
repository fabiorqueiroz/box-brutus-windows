package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

const paginaPronta = `<!DOCTYPE html><html lang="pt-BR"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Box Brutus</title>
<body style="font:18px/1.5 system-ui;max-width:32em;margin:12vh auto;padding:0 20px;color:#2a2624"><h1 style="border-top:4px solid #f0622a;padding-top:16px">%s</h1><p>%s</p>`

// Liga abre o app no navegador, onde o piloto já entra com o Google, e espera a página devolver a chave.
// O programa só escuta neste computador, por alguns minutos, e só aceita a resposta com o código que ele criou.
func Liga(ctx context.Context, abre func(string) error) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	codigo := hex.EncodeToString(b)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	porta := l.Addr().(*net.TCPAddr).Port
	chave := make(chan string, 1)
	srv := &http.Server{ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		ok := r.Method == "POST" && r.URL.Path == "/" && r.Host == fmt.Sprintf("127.0.0.1:%d", porta) &&
			subtle.ConstantTimeCompare([]byte(r.PostFormValue("codigo")), []byte(codigo)) == 1 && r.PostFormValue("chave") != ""
		if !ok {
			w.WriteHeader(400)
			fmt.Fprintf(w, paginaPronta, "Não deu certo", "Clique no ícone da Brutus, perto do relógio do Windows, e escolha <b>Ligar à minha conta</b> de novo.")
			return
		}
		fmt.Fprintf(w, paginaPronta, "Programa ligado", "Pode fechar esta página. O programa fica no ícone da Brutus, perto do relógio do Windows, e envia os seus treinos sozinho quando você andar no iRacing.")
		select {
		case chave <- r.PostFormValue("chave"):
		default:
		}
	})}
	go srv.Serve(l)
	defer func() {
		c, f := context.WithTimeout(context.Background(), 3*time.Second)
		defer f()
		srv.Shutdown(c)
	}()
	if err := abre(fmt.Sprintf("%s/conectar.html#porta=%d&codigo=%s", enderecoApp, porta, codigo)); err != nil {
		return "", err
	}
	select {
	case c := <-chave:
		return c, nil
	case <-ctx.Done():
		return "", errors.New("a ligação não foi concluída a tempo")
	}
}
