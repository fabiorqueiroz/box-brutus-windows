package main

import (
	"context"
	_ "embed"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"fyne.io/systray"
)

//go:embed icone.ico
var icone []byte

func main() {
	pasta := filepath.Join(os.Getenv("LOCALAPPDATA"), "BoxBrutus")
	if len(os.Args) > 1 && os.Args[1] == "--remover" {
		remove(pasta)
		return
	}
	if !instala(pasta) {
		return
	}
	abreRegistro(pasta)
	log.Print("Box Brutus ", versao)
	if !aceitou(pasta) { // o programa mudou o que lê ou envia desde o último aceite
		avisaQueAbriu()
		if !pergunta(termo+"Continuar usando o Box Brutus?") || guardaAceite(pasta) != nil {
			return
		}
	}
	systray.Run(func() { bandeja(pasta) }, nil)
}

const entreRondas = 2 * time.Minute // procura por voltas de referência novas, só na conta do chefe

func bandeja(pasta string) {
	systray.SetIcon(icone)
	systray.SetTooltip("Box Brutus")
	mEstado := systray.AddMenuItem("Abrindo…", "")
	mEstado.Disable()
	mTreino := systray.AddMenuItem("Nenhum treino ainda", "")
	mTreino.Disable()
	mSim := systray.AddMenuItem("iRacing fechado", "")
	mSim.Disable()
	systray.AddSeparator()
	mApp := systray.AddMenuItem("Abrir o Box Brutus", "")
	mVer := systray.AddMenuItem("Ver o último envio", "")
	mTermo := systray.AddMenuItem("O que o programa lê e envia", "")
	mLiga := systray.AddMenuItem("Ligar à minha conta", "")
	mVersao := systray.AddMenuItem("Versão "+versao, "")
	mVersao.Disable()
	respondeu, sim := respostaTracado(pasta)
	mTracado := systray.AddMenuItemCheckbox("Enviar o traçado das voltas", "", sim)
	mInicio := systray.AddMenuItemCheckbox("Abrir junto com o Windows", "", iniciaComWindows())
	systray.AddSeparator()
	mSai := systray.AddMenuItem("Sair", "")

	arqChave := filepath.Join(pasta, "conta.dat")
	guarda := func(c string) {
		if err := guardaChave(arqChave, c); err != nil {
			log.Print("não guardei a conta: ", err)
		}
	}
	novo := func(chave string) *Nuvem { n := novaNuvem(chave); n.Trocou = guarda; return n }
	n := &Nucleo{Pasta: pasta, IRacing: pastaIRacing(), Nuvem: novo(leChave(arqChave)), acorda: make(chan struct{}, 1), pulso: make(chan struct{}, 1), tracar: sim}
	n.Avisa = func(e, t string) {
		mEstado.SetTitle(e)
		mTreino.SetTitle(t)
		systray.SetTooltip(corta("Box Brutus: "+e, 120))
	}
	go captura(n, func(aberto bool) {
		simAberto.Store(aberto)
		if aberto {
			mSim.SetTitle("iRacing aberto, capturando")
		} else {
			mSim.SetTitle("iRacing fechado")
			select {
			case fechou <- struct{}{}:
			default:
			}
		}
	})

	contas, contasVivo := make(chan string), make(chan string, 1)
	go func() { // o Ao vivo não espera o envio dos treinos
		x := &Transmissor{Nuvem: novo(leChave(arqChave)), Alertas: enderecoAlertas, Mostra: func(l []Envio) { n.mostraEnvio(1, l) }}
		espera := time.NewTimer(entreSinais)
		for {
			select {
			case c := <-contasVivo:
				x = &Transmissor{Nuvem: novo(c), Alertas: x.Alertas, Mostra: x.Mostra}
			case <-n.pulso:
			case <-espera.C:
			}
			if x.Manda(n) {
				espera.Reset(10 * time.Second)
			} else {
				espera.Reset(entreSinais)
			}
		}
	}()
	publicadas := make(chan chan string)
	go func() { // único lugar que envia
		espera := time.NewTimer(0)
		ronda := time.NewTicker(entreRondas)
		for {
			select {
			case c := <-contas:
				n.Nuvem = novo(c)
				guarda(c)
				contasVivo <- c
				espera.Reset(0)
			case r := <-publicadas:
				r <- n.Nuvem.Publicada()
			case <-n.acorda:
				espera.Reset(20 * time.Second)
			case <-ronda.C:
				if n.TemReferenciaNova() {
					espera.Reset(0)
				}
			case <-espera.C:
				if n.Envia() {
					espera.Reset(3 * time.Minute)
				}
			}
		}
	}()

	var ligando sync.Mutex
	liga := func() {
		if !ligando.TryLock() {
			return
		}
		defer ligando.Unlock()
		c, f := context.WithTimeout(context.Background(), 10*time.Minute)
		defer f()
		chave, err := Liga(c, abreNavegador)
		if err != nil {
			log.Print("ligação: ", err)
			return
		}
		contas <- chave
	}
	tracado := func(sim bool) {
		if err := n.LigaTracado(sim); err != nil {
			log.Print("traçado: ", err)
			return
		}
		if sim {
			mTracado.Check()
		} else {
			mTracado.Uncheck()
		}
	}
	semConta := n.Nuvem.Renovacao == ""
	go func() {
		if !respondeu {
			if !semConta { // já em uso: não interrompe quem está na pista
				for time.Sleep(10 * time.Second); simAberto.Load(); {
					time.Sleep(5 * time.Second)
				}
			}
			if r, _ := respostaTracado(pasta); !r { // pode ter ligado pelo menu enquanto isso
				tracado(perguntaOpcional(perguntaTracado))
			}
		}
		if semConta {
			liga()
		}
	}()
	pedido := pedidoDeSaida()
	avisaQueAbriu()
	go mantemAtual(pasta, func() string { r := make(chan string); publicadas <- r; return <-r }, mVersao.SetTitle, systray.Quit)
	for {
		select {
		case <-mApp.ClickedCh:
			abreNavegador(enderecoApp)
		case <-mVer.ClickedCh:
			arq := filepath.Join(pasta, "ultimo-envio.txt")
			if _, err := os.Stat(arq); err != nil {
				go mensagem("Nada foi enviado ainda.")
			} else {
				abreNavegador(arq)
			}
		case <-mTermo.ClickedCh:
			if arq, err := escreveTransparencia(pasta); err == nil {
				abreNavegador(arq)
			}
		case <-mLiga.ClickedCh:
			go liga()
		case <-mTracado.ClickedCh:
			tracado(!mTracado.Checked())
		case <-mInicio.ClickedCh:
			if mInicio.Checked() {
				defineInicio("")
				mInicio.Uncheck()
			} else {
				defineInicio(caminhoInstalado(pasta))
				mInicio.Check()
			}
		case <-mSai.ClickedCh:
			systray.Quit()
			return
		case <-pedido:
			systray.Quit()
			return
		}
	}
}

// captura procura o iRacing e lê a telemetria enquanto ele estiver aberto.
func captura(n *Nucleo, avisa func(bool)) {
	for {
		if trocando.Load() {
			time.Sleep(time.Second)
			continue
		}
		mem, fecha, err := abreMemoria()
		if err != nil {
			time.Sleep(3 * time.Second)
			continue
		}
		t := &Telemetria{mem: mem}
		aberto, parado := false, time.Now()
		for time.Since(parado) < 5*time.Second {
			if t.Conectado() && t.Atualiza() {
				if !aberto {
					aberto = true
					avisa(true)
				}
				parado = time.Now()
				n.Le(t)
			}
			time.Sleep(16 * time.Millisecond)
		}
		if aberto {
			avisa(false)
		}
		fecha()
		time.Sleep(2 * time.Second)
	}
}
