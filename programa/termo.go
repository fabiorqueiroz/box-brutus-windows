package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Muda quando o programa passa a ler ou enviar algo a mais. Aí ele pergunta de novo.
const numeroTermo = "4"

//go:embed transparencia.html
var transparencia string

const termo = `Este programa lê só os dados que o iRacing libera neste PC e manda ao app da equipe o resumo dos seus treinos.

LÊ: tempo de volta, combustível, passagem pelo box, incidentes, pista, carro, clima, seu ID do iRacing, seu iRating, sua carteira e, em corrida de equipe, o andamento da corrida e o número do time.

ENVIA ao Box Brutus (brutus-racing.web.app, no Google Firebase): tempos e consumo das voltas limpas, tanque, incidentes, temperaturas, pista, carro, data, seu iRating e sua carteira. Os pilotos aprovados da equipe veem esses dados.

EM CORRIDA DE EQUIPE cadastrada no app, com você no carro, ENVIA também a cada minuto e a cada parada: se o carro está na pista, no box, parado ou no reboque, voltas, combustível, reparo, incidentes do time e a previsão da parada. É o que atualiza a tela Ao vivo e avisa o celular do time. Fora de corrida de equipe, nada disso é enviado.

SÓ COM OUTRO SIM, numa pergunta à parte: o traçado das suas voltas e, só na conta do chefe, voltas de referência das pastas do iRacing.

NÃO LÊ teclado, tela, microfone, arquivos pessoais nem outros programas. Não usa a sua senha do iRacing, não mexe no simulador e não pede administrador.

FICA NO PC: o programa, os treinos e o seu acesso ao app, cifrado pelo Windows, na pasta %LOCALAPPDATA%\BoxBrutus. Ele abre junto com o Windows, o que você pode desligar no menu, e se atualiza sozinho.

Para sair, use o ícone perto do relógio. Para remover: Configurações, Aplicativos. O menu do ícone mostra a lista completa e o último envio.

`

func aceitou(pasta string) bool {
	b, _ := os.ReadFile(filepath.Join(pasta, "aceite.txt"))
	n, _, _ := strings.Cut(string(b), " ")
	return n == numeroTermo
}

func guardaAceite(pasta string) error {
	return os.WriteFile(filepath.Join(pasta, "aceite.txt"), []byte(numeroTermo+" aceito em "+time.Now().Format("02/01/2006 15:04")+"\r\n"), 0o600)
}

// escreveTransparencia deixa a página na pasta do programa, para abrir no navegador mesmo sem internet
func escreveTransparencia(pasta string) (string, error) {
	arq := filepath.Join(pasta, "o-que-le-e-envia.html")
	return arq, os.WriteFile(arq, []byte(strings.ReplaceAll(transparencia, "{{versao}}", versao)), 0o600)
}

// Envio é uma gravação que o app aceitou, com exatamente os campos que saíram do PC
type Envio struct {
	Destino string
	Campos  map[string]any
}

func textoEnvios(l []Envio, quando time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Último envio do Box Brutus: %s\r\n", quando.Format("02/01/2006 15:04:05"))
	for _, e := range l {
		fmt.Fprintf(&b, "\r\nGravado em %s\r\n", e.Destino)
		ks := make([]string, 0, len(e.Campos))
		for k := range e.Campos {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		for _, k := range ks {
			v, _ := json.Marshal(encurta(e.Campos[k]))
			fmt.Fprintf(&b, "  %s: %s\r\n", k, v)
		}
	}
	return b.String()
}
