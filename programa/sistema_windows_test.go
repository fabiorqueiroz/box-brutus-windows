package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestChaveCifrada(t *testing.T) {
	arq := filepath.Join(t.TempDir(), "conta.dat")
	if err := guardaChave(arq, "segredo-do-piloto"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(arq); strings.Contains(string(b), "segredo") {
		t.Fatal("a chave ficou legível no disco")
	}
	if c := leChave(arq); c != "segredo-do-piloto" {
		t.Fatal(c)
	}
}

func TestMemoriaDoWindows(t *testing.T) {
	if _, _, err := abreMemoria(); err == nil {
		t.Skip("há um iRacing aberto")
	}
	h, err := windows.CreateFileMapping(windows.InvalidHandle, nil, windows.PAGE_READWRITE, 0, memTam, u16(memNome))
	if h == 0 {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	m, fecha, err := abreMemoria()
	if err != nil {
		t.Fatal(err)
	}
	defer fecha()
	if len(m) < memTam || binary.LittleEndian.Uint32(m[4:]) != 0 {
		t.Fatal(len(m))
	}
}
