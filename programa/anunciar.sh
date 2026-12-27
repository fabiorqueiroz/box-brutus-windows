#!/bin/sh
# Anuncia uma versão aos pilotos. Uso: ./anunciar.sh 1.2.1 https://endereço/BoxBrutus.exe
set -e
cd "$(dirname "$0")"
[ $# = 2 ] || { echo "Uso: ./anunciar.sh versao endereco"; exit 1; }
t=$(mktemp); curl -fsSL "$2" -o "$t"
cmp "$t" BoxBrutus.exe || { echo "O arquivo no ar não é o que foi montado aqui"; exit 1; }
printf '{"versao":"%s","url":"%s","sha256":"%s","tamanho":%s}\n' "$1" "$2" "$(sha256sum "$t" | cut -d' ' -f1)" "$(wc -c < "$t" | tr -d ' ')" > ../public/programa.json
cat ../public/programa.json
