#!/bin/sh
# Põe uma versão à espera do clique em Publicar, no app. Uso: ./anunciar.sh 1.2.1 https://endereço/BoxBrutus.exe
# Depois do clique, ./anunciar.sh --time faz dela a versão do time, também para quem tem um programa anterior ao 1.6.0.
set -e
cd "$(dirname "$0")"
time=../public/programa.json nova=../public/programa-nova.json
if [ "$1" = --time ]; then cp "$nova" "$time"; cat "$time"; exit; fi
[ $# = 2 ] || [ $# = 3 ] || { echo "Uso: ./anunciar.sh versao endereco ['o que mudou'], ou ./anunciar.sh --time"; exit 1; }
# Trocar a nova antes disso deixaria sem ela quem ainda não recebeu
[ ! -f "$nova" ] || cmp -s "$nova" "$time" || [ "$DESCARTA" = 1 ] || { echo "Há uma versão nova que ainda não é a do time. Se já foi publicada no app, rode ./anunciar.sh --time. Se vai ser descartada, use DESCARTA=1"; exit 1; }
case "$3" in *[\"\\]*) echo "Sem aspas nem barra no texto"; exit 1;; esac
t=$(mktemp); curl -fsSL "$2" -o "$t"
cmp "$t" BoxBrutus.exe || { echo "O arquivo no ar não é o que foi montado aqui"; exit 1; }
printf '{"versao":"%s","url":"%s","sha256":"%s","tamanho":%s,"novo":"%s"}\n' "$1" "$2" "$(sha256sum "$t" | cut -d' ' -f1)" "$(wc -c < "$t" | tr -d ' ')" "$3" > "$nova"
cat "$nova"
