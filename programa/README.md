# Box Brutus para Windows

Fica no ícone da Brutus, perto do relógio. Quando o piloto anda no iRacing, mede as voltas e o consumo e grava na coleção `treinos` do app.

- **Instalar:** abrir `BoxBrutus.exe` e aceitar. Ele se copia para `%LOCALAPPDATA%\BoxBrutus`, passa a abrir com o Windows e leva o piloto a `conectar.html` para ligar a conta. Não pede administrador.
- **Atualizar:** sozinho. Ao abrir, quando o iRacing fecha e a cada 30 minutos, procura versão nova em `public/programa.json`, a do time, e em `public/programa-nova.json`, que só vale depois que o dono clica em Publicar no app (`config/programa` guarda o número). Só aceita o arquivo com a impressão digital (SHA-256) anunciada ali e espera o iRacing fechar. Se a versão nova não abrir, volta à anterior. Abrir à mão o arquivo de uma versão nova também funciona.
- **Remover:** Configurações do Windows, Aplicativos, Box Brutus.

## Como mede

- Lê a memória que o iRacing compartilha no próprio PC (SDK de telemetria). Não usa a senha do iRacing nem escreve no simulador.
- Volta limpa: completa, sem passar no box, sem incidente e com tempo oficial. Voltas mais de 7% acima da mediana ficam fora da média.
- Dia, noite (sol abaixo do horizonte) e chuva viram registros separados, cada um a partir de 3 voltas limpas (2 se a volta passa de 2 minutos, 1 se passa de 4). Classificação não conta.
- A prova é escolhida pela pista, pelo tempo de volta e pelo carro, que pode ser o da prova ou qualquer um dos que o evento aceita (`public/carros.js`). Com dois carros da equipe no mesmo evento, usa uma das provas, e o app soma para as duas. Na dúvida, vai sem prova e o piloto liga no app.
- iRating e carteira: quando o piloto entra na pista em sessão online de Sports Car, atualiza `ir`, `irEm`, `lic` e `licEm` dele. Os dos outros são ignorados, assim como sessões offline, gravações revistas e outras categorias. Vale o que o iRacing informou naquela sessão: o resultado de uma corrida só aparece na seguinte.
- Volta de referência: só na conta do chefe e com o mesmo sim do traçado, olha `setups` e `lapfiles`, em `Documentos\iRacing`, a cada 2 minutos, nunca com o piloto na pista. Um `.blap` de outra conta do iRacing, com carro, comprimento e desenho de velocidade iguais aos de uma volta dele, entra em `referencias` visível só para ele, que decide no app se mostra ao time. De cada pista e carro vai só a semana mais nova, pelas pastas do pacote (`2026/Season 4/Week 1`) ou pela data do arquivo. As voltas do próprio chefe ficam de fora. Nas outras contas as pastas nem são abertas.
- Traçado (tela Curva a curva do app): só com o sim do piloto, em pergunta à parte, e com liga e desliga no menu. Usa o mesmo formato de `public/telemetria.js`; um teste compara os dois.
- Ao vivo (`aovivo.go`): em corrida de equipe cadastrada no app, com o piloto no carro, manda a cada minuto e em cada mudança o estado do carro, as voltas, o combustível e a previsão de parada. Registra a largada, as paradas e as trocas. Fora do carro, não manda nada.
- Sem internet, os treinos ficam no PC e seguem depois.

## Permissões

O programa grava com a conta do próprio piloto e obedece ao `firestore.rules`. A chave da conta fica cifrada pelo Windows. O ID do iRacing em uso precisa ser o do cadastro no app.

## Transparência

Antes de instalar, o programa explica o que lê, o que envia e o que guarda, e só continua com o sim do piloto. `transparencia.html` é a versão completa, aberta pelo menu, e um teste confere se ela cita cada campo lido ou enviado e cada endereço. Se o programa passar a ler ou enviar algo a mais, aumente `numeroTermo` em `termo.go` para perguntar de novo. **Ver o último envio** mostra exatamente o que saiu do PC.

## Desenvolver

`go test ./...` confere os cálculos. `./montar.sh 1.0.0` gera o programa. `GRAVACOES=pasta go test -run Gravacoes -v .` passa telemetrias de verdade (`pasta/telemetry/*.ibt`) pelo programa inteiro; esses arquivos trazem nomes de outros pilotos e não vão para o repositório. `go run ./simulador` finge ser o iRacing, no Windows, para testar sem o simulador.

### Publicar uma versão

1. Mudar a versão em `.github/workflows/programa.yml` e rodar `./montar.sh X.Y.Z`.
2. Copiar `programa/`, o fluxo e os três arquivos de `public/` que os testes usam (`eventos.js`, `carros.js`, `telemetria.js`) para o repositório público `box-brutus-windows`, e pôr o `BoxBrutus.exe` em `versoes/X.Y.Z/` de lá, atualizando o link do README. O plano gratuito do Firebase não aceita programas. Quem montar a mesma versão com o mesmo Go chega à mesma impressão digital.
3. Rodar `./anunciar.sh X.Y.Z https://raw.githubusercontent.com/fabiorqueiroz/box-brutus-windows/main/versoes/X.Y.Z/BoxBrutus.exe`, que confere o arquivo no ar e escreve `public/programa-nova.json`. Quando isso entra no `main`, o app mostra ao dono o botão Publicar, e com o clique os PCs se atualizam. Um terceiro texto, opcional, diz o que mudou.
4. Depois do clique, `./anunciar.sh --time` põe a mesma versão em `public/programa.json`. É por ali que se atualizam os programas anteriores ao 1.6.0, que não conhecem o clique.

`teste-atualizacao.sh` faz a troca de versão de verdade, no Windows, incluindo uma versão quebrada.
