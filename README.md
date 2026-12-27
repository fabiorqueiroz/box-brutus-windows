# Box Brutus para Windows

Programa que fica ao lado do relógio do Windows, mede os seus treinos no iRacing e os envia ao [app da equipe](https://brutus-racing.web.app). Este repositório tem o programa pronto e todo o código dele.

## Instalar

1. [Baixe o BoxBrutus.exe](https://github.com/fabiorqueiroz/box-brutus-windows/raw/main/versoes/1.4.2/BoxBrutus.exe), versão 1.4.2.
2. Abra o arquivo. O Windows pode avisar que não conhece o programa, porque ele não tem assinatura digital paga. Escolha **Mais informações** e **Executar assim mesmo**.
3. Leia o que ele lê e envia, aceite e ligue a sua conta na página que abrir.

Não pede administrador. Depois ele se atualiza sozinho. Para remover: Configurações do Windows, Aplicativos, Box Brutus.

## O que ele lê e envia

- Lê a telemetria que o próprio iRacing libera no PC. Não lê teclado, tela, microfone, arquivos pessoais nem outros programas, e não usa a senha do iRacing.
- Envia só ao app da equipe, com a sua conta: tempos, consumo, clima, pista, carro, iRating e carteira.
- O traçado das voltas (velocidade, freio, acelerador, marcha, volante) só vai se você disser sim em uma pergunta à parte, e só você o vê, até liberar aos colegas.
- Só na conta do chefe da equipe, com esse mesmo sim, ele também procura voltas de referência (`.blap`) nas pastas `setups` e `lapfiles` do iRacing.
- **Ver o último envio**, no menu, mostra o que saiu do seu PC.

A lista completa está em [`programa/transparencia.html`](programa/transparencia.html), que também abre pelo menu do programa.

## Conferir

O código está em [`programa/`](programa). A versão 1.4.2 foi montada com Go 1.27.5. Dentro dessa pasta, `./montar.sh 1.4.2` gera um arquivo idêntico ao de [`versoes/`](versoes). A impressão digital dele é
`3c2e90c5c77c645cd71cac5dcc38336e012cbb4f50ef338a8f7eeaffe599f960`. Para ver a do arquivo que você baixou:

```
certutil -hashfile BoxBrutus.exe SHA256
```

Os arquivos em `public/` vêm do app e servem só aos testes.
