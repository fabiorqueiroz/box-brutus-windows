#!/bin/bash
# Troca de versão de verdade, no Windows (Git Bash): uma atualização boa e uma quebrada, que precisa ser desfeita.
set -e
cd "$(dirname "$0")"
d=$(mktemp -d); mkdir -p "$d/srv" "$d/ruim" "$d/dados"
export LOCALAPPDATA; LOCALAPPDATA=$(cygpath -w "$d/dados")
p=$d/dados/BoxBrutus
mkdir -p "$p"; echo "$(sed -n 's/.*numeroTermo *= *"\([0-9]*\)".*/\1/p' termo.go) teste" > "$p/aceite.txt" # pula a pergunta da instalação
monta() { go build -ldflags "-H windowsgui -X main.enderecoApp=http://127.0.0.1:5055 -X main.versao=$1 -X main.primeiraProcura=2s -X main.entreProcuras=4s" -o "$d/srv/$1.exe" .; }
monta 1.0.0; monta 1.0.1
printf 'package main\nfunc main() { panic("quebrada") }\n' > "$d/ruim/main.go"
go build -o "$d/srv/1.0.2.exe" "$d/ruim/main.go"
(cd "$d/srv" && exec python -m http.server 5055 --bind 127.0.0.1) >/dev/null 2>&1 &
servidor=$!
trap 'kill $servidor; taskkill //F //IM BoxBrutus.exe >/dev/null 2>&1 || true' EXIT
anuncia() { printf '{"versao":"%s","url":"http://127.0.0.1:5055/%s.exe","sha256":"%s","tamanho":%s}' "$1" "$1" "$(sha256sum "$d/srv/$1.exe" | tr -d '\\' | cut -d' ' -f1)" "$(stat -c%s "$d/srv/$1.exe")" > "$d/srv/programa.json"; }
espera() { for _ in $(seq 60); do grep -q "$1" "$p/registro.txt" 2>/dev/null && return; sleep 1; done; echo "Não aconteceu: $1"; cat "$p/registro.txt"; exit 1; }
igual() { cmp "$p/BoxBrutus.exe" "$d/srv/$1.exe" && echo "certo: está na $1"; }
anuncia 1.0.1
"$d/srv/1.0.0.exe" &
espera "1.0.1 assumiu"; igual 1.0.1
anuncia 1.0.2
espera "1.0.2 recusada"; sleep 2; igual 1.0.1
tasklist | grep -i BoxBrutus.exe
cat "$p/registro.txt"
