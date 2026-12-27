#!/bin/sh
# Gera BoxBrutus.exe (funciona no Linux, no Mac e no Git Bash do Windows). Uso: ./montar.sh 1.0.0
set -e
cd "$(dirname "$0")"
v=${1:-0.0.0}
go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64 --file-version "$v.0" --product-version "$v.0"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-H windowsgui -s -w -X main.versao=$v" -o BoxBrutus.exe .
