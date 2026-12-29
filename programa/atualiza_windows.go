package main

import (
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
)

const nomeAbriu = `Local\BoxBrutusAbriu`

// Trocados na compilação de teste
var (
	primeiraProcura = "1m"
	entreProcuras   = "30m"
	depoisDeFechar  = "30s" // dá tempo de enviar o treino antes
)

var (
	simAberto atomic.Bool // o iRacing está em sessão
	trocando  atomic.Bool // a versão nova está assumindo: esta para de capturar
	fechou    = make(chan struct{}, 1)
)

func duracao(s string) time.Duration { d, _ := time.ParseDuration(s); return d }

// esperaProcura volta de tempos em tempos ou logo depois que o iRacing fecha, a melhor hora para trocar de versão
func esperaProcura() {
	select {
	case <-time.After(duracao(entreProcuras)):
	case <-fechou:
		time.Sleep(duracao(depoisDeFechar))
	}
}

// mantemAtual procura versão nova, espera o iRacing fechar e troca. Chama sai quando a nova assumiu.
func mantemAtual(pasta string, publicada func() string, diz func(string), sai func()) {
	if _, ok := partes(versao); !ok {
		return
	}
	recusada := filepath.Join(pasta, "versao-recusada.txt")
	time.Sleep(duracao(primeiraProcura))
	for ; ; esperaProcura() {
		v, err := procuraVersao(clienteDownload(), publicada())
		if err != nil {
			log.Print("procura de versão: ", err)
			continue
		}
		if v == nil {
			continue
		}
		// Uma versão que não abriu neste PC não é tentada de novo. A seguinte é
		if b, _ := os.ReadFile(recusada); strings.TrimSpace(string(b)) == v.SHA256 {
			continue
		}
		novo := filepath.Join(pasta, "BoxBrutus.baixado.exe")
		if err := baixaVersao(clienteDownload(), v, novo); err != nil {
			log.Print("versão ", v.Versao, ": ", err)
			continue
		}
		if simAberto.Load() {
			log.Print("versão ", v.Versao, " pronta, esperando o iRacing fechar")
			diz("Versão " + v.Versao + " pronta. Instalo quando o iRacing fechar")
		}
		for simAberto.Load() {
			time.Sleep(5 * time.Second)
		}
		err = troca(pasta, novo)
		if err == nil {
			log.Print("versão ", v.Versao, " assumiu")
			sai()
			return
		}
		log.Print("versão ", v.Versao, " recusada, continuo na ", versao, ": ", err)
		os.WriteFile(recusada, []byte(v.SHA256), 0o600)
		diz("Versão " + versao)
	}
}

// troca põe a versão nova no lugar, abre e observa. Se ela não abrir direito, desfaz tudo e esta continua.
func troca(pasta, novo string) (err error) {
	atual, anterior := caminhoInstalado(pasta), filepath.Join(pasta, "BoxBrutus.anterior.exe")
	trocando.Store(true)
	defer func() {
		if err != nil {
			trocando.Store(false)
		}
	}()
	abriu, _ := windows.CreateEvent(nil, 1, 0, u16(nomeAbriu))
	if abriu == 0 {
		return errors.New("não criei o aviso de abertura")
	}
	defer windows.CloseHandle(abriu)
	windows.ResetEvent(abriu)

	// O Windows não deixa apagar um programa aberto, mas deixa mudar o nome dele
	if err := os.Rename(atual, anterior); err != nil {
		return err
	}
	desfaz := func() {
		for i := 0; i < 20; i++ {
			if e := os.Rename(anterior, atual); e == nil {
				return
			} else if i == 19 {
				log.Print("não restaurei a versão anterior: ", e)
			}
			time.Sleep(250 * time.Millisecond)
		}
	}
	if err := os.Rename(novo, atual); err != nil {
		desfaz()
		return err
	}
	windows.CloseHandle(unico) // libera a vaga de cópia única para a nova
	c := exec.Command(atual, "--atualizado")
	c.Dir = pasta
	if err := c.Start(); err != nil {
		desfaz()
		esperaVaga()
		return err
	}
	caiu := make(chan struct{})
	go func() { c.Wait(); close(caiu) }()

	err = errors.New("não abriu em 1 minuto")
	for i := 0; i < 240; i++ {
		if r, _ := windows.WaitForSingleObject(abriu, 250); r == windows.WAIT_OBJECT_0 {
			err = nil
			break
		}
		select {
		case <-caiu:
			i = 240
			err = errors.New("fechou ao abrir")
		default:
		}
	}
	if err == nil {
		select { // abriu, mas precisa continuar de pé
		case <-caiu:
			err = errors.New("fechou logo depois de abrir")
		case <-time.After(10 * time.Second):
			return nil
		}
	}
	c.Process.Kill()
	<-caiu
	desfaz()
	esperaVaga()
	return err
}

// avisaQueAbriu diz à versão anterior, se ela estiver esperando, que esta funcionou
func avisaQueAbriu() {
	if h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, u16(nomeAbriu)); err == nil {
		windows.SetEvent(h)
		windows.CloseHandle(h)
	}
}
