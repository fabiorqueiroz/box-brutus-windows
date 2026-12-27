package main

import (
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	chaveInicio  = `Software\Microsoft\Windows\CurrentVersion\Run`
	chaveRemover = `Software\Microsoft\Windows\CurrentVersion\Uninstall\BoxBrutus`
	nomeSaida    = `Local\BoxBrutusSair`
	nomeUnico    = `Local\BoxBrutusAberto`
)

var (
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	pOpenFileMapping = kernel32.NewProc("OpenFileMappingW")
)

func u16(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

// abreMemoria abre a telemetria do iRacing somente para leitura.
func abreMemoria() ([]byte, func(), error) {
	h, _, err := pOpenFileMapping.Call(windows.FILE_MAP_READ, 0, uintptr(unsafe.Pointer(u16(memNome))))
	if h == 0 {
		return nil, nil, err
	}
	p, err := windows.MapViewOfFile(windows.Handle(h), windows.FILE_MAP_READ, 0, 0, 0)
	if err != nil {
		windows.CloseHandle(windows.Handle(h))
		return nil, nil, err
	}
	fecha := func() { windows.UnmapViewOfFile(p); windows.CloseHandle(windows.Handle(h)) }
	// O tamanho real vem do Windows, para nunca ler além do que existe
	var m windows.MemoryBasicInformation
	if err := windows.VirtualQuery(p, &m, unsafe.Sizeof(m)); err != nil || m.RegionSize < 112 {
		fecha()
		return nil, nil, errors.New("memória do iRacing incompleta")
	}
	return unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), int(m.RegionSize)), fecha, nil
}

// A chave da conta fica cifrada pelo Windows: só este usuário, neste PC, consegue abrir.
func guardaChave(arq, chave string) error {
	b := []byte(chave)
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return os.WriteFile(arq, unsafe.Slice(out.Data, out.Size), 0o600)
}

func leChave(arq string) string {
	b, err := os.ReadFile(arq)
	if err != nil || len(b) == 0 {
		return ""
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return ""
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return string(unsafe.Slice(out.Data, out.Size))
}

func abreNavegador(url string) error {
	return windows.ShellExecute(0, u16("open"), u16(url), nil, nil, windows.SW_SHOWNORMAL)
}

func mensagem(t string) {
	windows.MessageBox(0, u16(t), u16("Box Brutus"), windows.MB_OK|windows.MB_ICONINFORMATION|windows.MB_SETFOREGROUND)
}

func pergunta(t string) bool {
	r, _ := windows.MessageBox(0, u16(t), u16("Box Brutus"), windows.MB_YESNO|windows.MB_ICONINFORMATION|windows.MB_SETFOREGROUND)
	return r == 6 // IDYES
}

// perguntaOpcional vem com o Não marcado, para um Enter distraído não aceitar nada
func perguntaOpcional(t string) bool {
	r, _ := windows.MessageBox(0, u16(t), u16("Box Brutus"), windows.MB_YESNO|windows.MB_DEFBUTTON2|windows.MB_ICONQUESTION|windows.MB_SETFOREGROUND)
	return r == 6 // IDYES
}

// pastaIRacing pergunta ao Windows onde está Documentos, que pode ficar no OneDrive ou em outro disco
func pastaIRacing() string {
	d, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	if err != nil {
		log.Print("pasta Documentos: ", err)
		return ""
	}
	return filepath.Join(d, "iRacing")
}

func caminhoInstalado(pasta string) string { return filepath.Join(pasta, "BoxBrutus.exe") }

var unico windows.Handle

// pega reserva a vaga de única cópia aberta
func pega() bool {
	h, err := windows.CreateMutex(nil, false, u16(nomeUnico))
	if err == windows.ERROR_ALREADY_EXISTS {
		windows.CloseHandle(h)
		return false
	}
	unico = h
	return true
}

func pedeSaida() {
	if h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, u16(nomeSaida)); err == nil {
		windows.SetEvent(h)
		windows.CloseHandle(h)
	}
}

func pedidoDeSaida() <-chan struct{} {
	c := make(chan struct{})
	h, err := windows.CreateEvent(nil, 0, 0, u16(nomeSaida))
	if h == 0 {
		log.Print("aviso de saída: ", err)
		return c
	}
	go func() { windows.WaitForSingleObject(h, windows.INFINITE); close(c) }()
	return c
}

func esperaVaga() bool {
	for i := 0; i < 40; i++ {
		if pega() {
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return false
}

// instala copia o programa para a pasta do usuário, sem pedir administrador, e abre a cópia.
// Abrir uma versão nova baixada substitui a antiga. Devolve verdadeiro se é a cópia que deve ficar aberta.
func instala(pasta string) bool {
	eu, err := os.Executable()
	if err != nil {
		return false
	}
	destino := caminhoInstalado(pasta)
	if strings.EqualFold(eu, destino) {
		// Logo depois de uma troca de versão, a cópia baixada ainda pode estar saindo
		if !esperaVaga() {
			return false
		}
		registraNaLista(destino)
		return true
	}
	// Antes do sim, nada é copiado, lido ou enviado
	if !aceitou(pasta) {
		if !pergunta(termo + "Instalar o Box Brutus?") {
			return false
		}
		os.MkdirAll(pasta, 0o700)
		if err := guardaAceite(pasta); err != nil {
			mensagem("Não consegui instalar o Box Brutus: " + err.Error())
			return false
		}
	}
	if !pega() {
		pedeSaida()
		if !esperaVaga() {
			mensagem("O Box Brutus já está aberto e não respondeu. Reinicie o computador e tente de novo.")
			return false
		}
	}
	_, err = os.Stat(destino)
	primeira := err != nil
	if err := copia(eu, destino); err != nil {
		mensagem("Não consegui instalar o Box Brutus: " + err.Error())
		return false
	}
	if primeira {
		defineInicio(destino)
	}
	registraNaLista(destino)
	windows.CloseHandle(unico)
	if err := inicia(destino); err != nil {
		mensagem("Instalei, mas não consegui abrir o Box Brutus: " + err.Error())
	}
	return false
}

// registraNaLista põe o programa em Aplicativos instalados, com a versão certa
func registraNaLista(destino string) {
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, chaveRemover, registry.SET_VALUE); err == nil {
		k.SetStringValue("DisplayName", "Box Brutus")
		k.SetStringValue("DisplayVersion", versao)
		k.SetStringValue("Publisher", "Brutus Racing")
		k.SetStringValue("DisplayIcon", destino)
		k.SetStringValue("UninstallString", `"`+destino+`" --remover`)
		k.SetDWordValue("NoModify", 1)
		k.SetDWordValue("NoRepair", 1)
		k.Close()
	}
}

func inicia(exe string) error {
	c := exec.Command(exe)
	c.Dir = filepath.Dir(exe)
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

func copia(de, para string) error {
	r, err := os.Open(de)
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.Create(para + ".novo")
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	if e := w.Close(); err == nil {
		err = e
	}
	for i := 0; err == nil && i < 20; i++ { // o antigo pode levar um instante para fechar
		if err = os.Rename(para+".novo", para); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
		if i < 19 {
			err = nil
		}
	}
	return err
}

func remove(pasta string) {
	pedeSaida()
	esperaVaga()
	defineInicio("")
	registry.DeleteKey(registry.CURRENT_USER, chaveRemover)
	// O Windows não apaga um programa aberto, mas deixa movê-lo para a pasta temporária
	os.Rename(caminhoInstalado(pasta), filepath.Join(os.TempDir(), "BoxBrutus-removido.exe"))
	os.RemoveAll(pasta)
	mensagem("O Box Brutus foi removido deste PC. Os treinos já enviados continuam no app.")
}

func iniciaComWindows() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, chaveInicio, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue("BoxBrutus")
	return err == nil
}

// defineInicio liga (com o caminho) ou desliga (vazio) a abertura junto com o Windows
func defineInicio(exe string) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, chaveInicio, registry.SET_VALUE)
	if err != nil {
		log.Print("início com o Windows: ", err)
		return
	}
	defer k.Close()
	if exe == "" {
		k.DeleteValue("BoxBrutus")
	} else {
		k.SetStringValue("BoxBrutus", `"`+exe+`"`)
	}
}

func abreRegistro(pasta string) {
	arq := filepath.Join(pasta, "registro.txt")
	if i, err := os.Stat(arq); err == nil && i.Size() > 1<<20 {
		os.Remove(arq)
	}
	if f, err := os.OpenFile(arq, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		log.SetOutput(f)
	}
}
