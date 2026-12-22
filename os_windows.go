package main

import (
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows/registry"
)

// a janela do Windows precisa viver sempre na mesma thread
func init() { runtime.LockOSThread() }

var (
	crypt32   = syscall.NewLazyDLL("crypt32.dll")
	kernel32  = syscall.NewLazyDLL("kernel32.dll")
	user32    = syscall.NewLazyDLL("user32.dll")
	pProtect  = crypt32.NewProc("CryptProtectData")
	pUnprot   = crypt32.NewProc("CryptUnprotectData")
	pFree     = kernel32.NewProc("LocalFree")
	pMsg      = user32.NewProc("MessageBoxW")
	pMutex    = kernel32.NewProc("CreateMutexW")
	pDpi      = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetDpi   = user32.NewProc("GetDpiForSystem")
	errProt   = errors.New("DPAPI falhou")
	promptOff = uintptr(1) // CRYPTPROTECT_UI_FORBIDDEN
)

type blob struct {
	n uint32
	p *byte
}

func dpapi(proc *syscall.LazyProc, in []byte) ([]byte, error) {
	if len(in) == 0 {
		return nil, errProt
	}
	i, o := blob{uint32(len(in)), &in[0]}, blob{}
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&i)), 0, 0, 0, 0, promptOff, uintptr(unsafe.Pointer(&o)))
	if r == 0 {
		return nil, errProt
	}
	defer pFree.Call(uintptr(unsafe.Pointer(o.p)))
	return append([]byte{}, unsafe.Slice(o.p, o.n)...), nil
}

// A chave fica cifrada pelo próprio Windows e só abre neste usuário.
func protect(s string) (string, error) {
	b, err := dpapi(pProtect, []byte(s))
	return base64.StdEncoding.EncodeToString(b), err
}
func unprotect(s string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return "", err
	}
	b, err = dpapi(pUnprot, b)
	return string(b), err
}

func alert(s string) {
	t, _ := syscall.UTF16PtrFromString(s)
	c, _ := syscall.UTF16PtrFromString("Last Pick")
	pMsg.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x40)
}

// alreadyOpen traz para a frente a janela que já existe.
func alreadyOpen() bool {
	// a versão antiga, com o outro nome, usaria os mesmos dados ao mesmo tempo
	o, _ := syscall.UTF16PtrFromString("Local\\UltimoPick")
	if h, _, _ := kernel32.NewProc("OpenMutexW").Call(0x100000, 0, uintptr(unsafe.Pointer(o))); h != 0 {
		syscall.CloseHandle(syscall.Handle(h))
		alert("O Último Pick, nome antigo deste app, está aberto. Feche ele e abra o Last Pick de novo. Seus dados continuam.")
		return true
	}
	n, _ := syscall.UTF16PtrFromString("Local\\LastPick")
	if _, _, e := pMutex.Call(0, 0, uintptr(unsafe.Pointer(n))); e != syscall.ERROR_ALREADY_EXISTS {
		return false
	}
	if startHidden() {
		return true
	}
	if h, _, _ := user32.NewProc("FindWindowW").Call(u16(trayClass), 0); h != 0 {
		user32.NewProc("AllowSetForegroundWindow").Call(^uintptr(0))
		user32.NewProc("PostMessageW").Call(h, wmShow, 0, 0)
	} else if h := myWindow(); h != 0 {
		user32.NewProc("ShowWindow").Call(h, 9)
		user32.NewProc("SetForegroundWindow").Call(h)
	} else {
		alert("O Last Pick já está aberto.")
	}
	return true
}

// window mostra a janela e, quando ela fecha, deixa o app na bandeja até a pessoa sair.
func window(url, dir string, a *App) {
	fixAutoStart()
	hidden, icon := startHidden(), startTray(a)
	defer removeTray()
	for first := true; ; first = false {
		if !first || !hidden || !icon {
			openWindow(url, dir, icon)
		}
		a.mu.Lock()
		stay := icon && !a.cfg.NoTray && !quitting.Load()
		told := a.cfg.UI["bandeja"] != ""
		if stay && !told && !(first && hidden) {
			a.cfg.UI["bandeja"] = "1"
			a.saveConfig()
		}
		a.mu.Unlock()
		if !stay {
			return
		}
		if !told && !(first && hidden) {
			balloon("O Last Pick continua aqui", "Ele segue juntando partidas do seu elo. Para fechar de vez, clique com o botão direito no ícone e escolha Sair.", "")
		}
		go a.save()
		debug.FreeOSMemory()
		select {
		case <-openCh:
		case <-quitCh:
			return
		}
	}
}

func openWindow(url, dir string, icon bool) {
	scale := 1.0
	if pDpi.Find() == nil && pGetDpi.Find() == nil {
		pDpi.Call(^uintptr(3)) // por monitor, v2
		if d, _, _ := pGetDpi.Call(); d > 0 {
			scale = float64(d) / 96
		}
	}
	// em tela pequena a janela não pode nascer maior que ela
	metric := user32.NewProc("GetSystemMetrics")
	sw, _, _ := metric.Call(0)
	sh, _, _ := metric.Call(1)
	fit := func(v float64, lim uintptr) int {
		if lim > 0 {
			v = min(v, float64(lim)*.94)
		}
		return int(v)
	}
	// sem isto a janela pisca em branco antes de a página aparecer
	os.Setenv("WEBVIEW2_DEFAULT_BACKGROUND_COLOR", "FF0D1A21")
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  filepath.Join(dir, "janela"),
		WindowOptions: webview2.WindowOptions{Title: "Last Pick", Width: uint(fit(1240*scale, sw)), Height: uint(fit(820*scale, sh)),
			IconId: 1, Center: true},
	})
	if w == nil {
		// some com a janela vazia que sobrou da tentativa
		c, _ := syscall.UTF16PtrFromString("webview")
		if h, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(c)), 0); h != 0 {
			user32.NewProc("ShowWindow").Call(h, 0)
		}
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
		if icon {
			balloon("Last Pick aberto no navegador", "O WebView2 não foi encontrado. O app continua aqui na bandeja.", "")
		} else {
			alert("O WebView2 não foi encontrado, então abri o app no navegador. Feche esta mensagem só quando terminar de usar.")
		}
		return
	}
	defer closeWebView(w)
	w.SetSize(fit(980*scale, sw), fit(640*scale, sh), webview2.HintMin)
	titleBar("#0d1a21")
	w.Navigate(url)
	w.Run()
}

func openURL(u string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
}

func myWindow() uintptr {
	c, _ := syscall.UTF16PtrFromString("webview")
	t, _ := syscall.UTF16PtrFromString("Last Pick")
	h, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(t)))
	return h
}

// flashWindow pisca o ícone na barra de tarefas até a pessoa olhar.
func flashWindow() {
	if h := myWindow(); h != 0 {
		f := struct {
			size    uint32
			hwnd    uintptr
			flags   uint32
			count   uint32
			timeout uint32
		}{hwnd: h, flags: 2 | 12, count: 5} // só a barra, para quando a janela abrir
		f.size = uint32(unsafe.Sizeof(f))
		user32.NewProc("FlashWindowEx").Call(uintptr(unsafe.Pointer(&f)))
	}
}

// waitPid espera outro processo terminar, por até 30 segundos.
func waitPid(pid int) {
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return // já fechou
	}
	defer syscall.CloseHandle(h)
	syscall.WaitForSingleObject(h, 30000)
}

// titleBar pinta a barra de título com a cor do tema: escura no Windows 10 e na cor
// exata no Windows 11.
func titleBar(hex string) {
	h := myWindow()
	p := syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	n, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	if h == 0 || p.Find() != nil || err != nil {
		return
	}
	dark, cor := uint32(1), uint32(n>>16&0xff|n&0xff00|n&0xff<<16)
	p.Call(h, 20, uintptr(unsafe.Pointer(&dark)), 4)
	p.Call(h, 35, uintptr(unsafe.Pointer(&cor)), 4)
}

// noteVersion mantém certa a versão que o Windows mostra em Aplicativos: o instalador
// grava a dele, e depois o app se atualiza sozinho.
func noteVersion() {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall\LastPick`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return // usado sem instalar
	}
	defer k.Close()
	exe, err := os.Executable()
	dir, _, e2 := k.GetStringValue("InstallLocation")
	if err != nil || e2 != nil || !strings.EqualFold(filepath.Clean(dir), filepath.Dir(exe)) {
		return
	}
	if v, _, _ := k.GetStringValue("DisplayVersion"); v != appVersion {
		k.SetStringValue("DisplayVersion", appVersion)
	}
}
