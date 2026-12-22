package main

import (
	"os"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/pkg/edge"
	"golang.org/x/sys/windows/registry"
)

// Ícone perto do relógio. Ele tem uma janela invisível própria, em outra thread: assim a
// janela do app pode fechar de verdade, liberando a memória do WebView2, enquanto o
// programa continua juntando partidas.

const (
	trayClass = "LastPickBandeja"
	wmTray    = 0x8000 + 11 // cliques no ícone
	wmShow    = 0x8000 + 12 // outra cópia do app pediu para abrir a janela
)

type notifyIcon struct {
	size     uint32
	hwnd     uintptr
	id       uint32
	flags    uint32
	callback uint32
	icon     uintptr
	tip      [128]uint16
	state    uint32
	mask     uint32
	info     [256]uint16
	timeout  uint32
	title    [64]uint16
	iflags   uint32
	guid     [16]byte
	balloon  uintptr
}

var tray struct {
	sync.Mutex
	hwnd uintptr
	icon uintptr
	on   bool
	nav  string // o que o último aviso abre
	app  *App
}

var (
	pNotify  = syscall.NewLazyDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	openCh   = make(chan bool, 1)
	quitCh   = make(chan bool, 1)
	quitting atomic.Bool
)

func u16(s string) uintptr {
	p, _ := syscall.UTF16PtrFromString(s)
	return uintptr(unsafe.Pointer(p))
}

func fill(dst []uint16, s string) {
	u := syscall.StringToUTF16(s)
	if len(u) > len(dst) {
		u = append(u[:len(dst)-1], 0)
	}
	copy(dst, u)
}

func (n *notifyIcon) send(op uintptr) bool {
	n.size = uint32(unsafe.Sizeof(*n))
	r, _, _ := pNotify.Call(op, uintptr(unsafe.Pointer(n)))
	return r != 0
}

func addTray() bool {
	tray.Lock()
	defer tray.Unlock()
	n := &notifyIcon{hwnd: tray.hwnd, id: 1, flags: 1 | 2 | 4, callback: wmTray, icon: tray.icon}
	fill(n.tip[:], "Last Pick")
	tray.on = n.send(0)
	return tray.on
}

func removeTray() {
	tray.Lock()
	defer tray.Unlock()
	if tray.on {
		(&notifyIcon{hwnd: tray.hwnd, id: 1}).send(2)
		tray.on = false
	}
}

// balloon mostra um aviso do Windows. Clicar nele abre o app em nav.
func balloon(title, text, nav string) {
	tray.Lock()
	defer tray.Unlock()
	if !tray.on {
		return
	}
	tray.nav = nav
	n := &notifyIcon{hwnd: tray.hwnd, id: 1, flags: 0x10, iflags: 4 | 0x10, balloon: tray.icon} // ícone do app, sem som
	fill(n.title[:], title)
	fill(n.info[:], text)
	n.send(1)
}

// watching diz se a janela do app está aberta e na frente.
func watching() bool {
	h := myWindow()
	f, _, _ := user32.NewProc("GetForegroundWindow").Call()
	return h != 0 && h == f
}

// showApp traz a janela para a frente, ou pede para criar uma nova.
func showApp(nav string) {
	if nav != "" {
		tray.app.mu.Lock()
		tray.app.nav = nav
		tray.app.mu.Unlock()
	}
	if h := myWindow(); h != 0 {
		how := uintptr(5)
		if r, _, _ := user32.NewProc("IsIconic").Call(h); r != 0 {
			how = 9
		}
		user32.NewProc("ShowWindow").Call(h, how)
		user32.NewProc("SetForegroundWindow").Call(h)
		return
	}
	select {
	case openCh <- true:
	default:
	}
}

func quitApp() {
	quitting.Store(true)
	if h := myWindow(); h != 0 {
		user32.NewProc("PostMessageW").Call(h, 0x10, 0, 0)
	}
	select {
	case quitCh <- true:
	default:
	}
}

func trayMenu(h uintptr) {
	m, _, _ := user32.NewProc("CreatePopupMenu").Call()
	add := user32.NewProc("AppendMenuW")
	add.Call(m, 0, 1, u16("Abrir o Last Pick"))
	add.Call(m, 0, 2, u16("Meus jogos"))
	add.Call(m, 0x800, 0, 0)
	add.Call(m, 0, 3, u16("Sair"))
	user32.NewProc("SetMenuDefaultItem").Call(m, 1, 0)
	var p struct{ x, y int32 }
	user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&p)))
	user32.NewProc("SetForegroundWindow").Call(h) // sem isto o menu não fecha ao clicar fora
	r, _, _ := user32.NewProc("TrackPopupMenu").Call(m, 0x100|0x2, uintptr(p.x), uintptr(p.y), 0, h, 0)
	user32.NewProc("DestroyMenu").Call(m)
	switch r {
	case 1:
		showApp("")
	case 2:
		showApp("games")
	case 3:
		quitApp()
	}
}

// startTray cria a janela invisível e o ícone. Devolve false se o Windows não deixar.
func startTray(a *App) bool {
	tray.app = a
	done := make(chan bool, 1)
	go func() {
		runtime.LockOSThread()
		inst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
		again, _, _ := user32.NewProc("RegisterWindowMessageW").Call(u16("TaskbarCreated"))
		def := user32.NewProc("DefWindowProcW")
		proc := syscall.NewCallback(func(h, m, wp, lp uintptr) uintptr {
			switch m {
			case wmTray:
				switch lp & 0xffff {
				case 0x202: // clique
					showApp("")
				case 0x205: // botão direito
					trayMenu(h)
				case 0x405: // clique no aviso
					tray.Lock()
					nav := tray.nav
					tray.Unlock()
					showApp(nav)
				}
				return 0
			case wmShow:
				showApp("")
				return 0
			case 0x10: // o instalador pede para fechar por aqui
				quitApp()
				return 0
			case 0x16: // o Windows está desligando
				if wp != 0 {
					a.save()
				}
				return 0
			case again: // a barra de tarefas reiniciou e perdeu os ícones
				addTray()
				return 0
			}
			r, _, _ := def.Call(h, m, wp, lp)
			return r
		})
		wc := struct {
			size, style        uint32
			proc               uintptr
			clsExtra, wndExtra int32
			inst, icon, cursor uintptr
			brush, menu, name  uintptr
			small              uintptr
		}{proc: proc, inst: inst, name: u16(trayClass)}
		wc.size = uint32(unsafe.Sizeof(wc))
		user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
		h, _, _ := user32.NewProc("CreateWindowExW").Call(0, u16(trayClass), u16("Last Pick"), 0, 0, 0, 0, 0, 0, 0, inst, 0)
		if h == 0 {
			done <- false
			return
		}
		metric := user32.NewProc("GetSystemMetrics")
		w, _, _ := metric.Call(49)
		ht, _, _ := metric.Call(50)
		ic, _, _ := user32.NewProc("LoadImageW").Call(inst, 1, 1, w, ht, 0)
		tray.Lock()
		tray.hwnd, tray.icon = h, ic
		tray.Unlock()
		// ao ligar o PC, a barra de tarefas pode ainda não estar pronta
		ok := false
		for i := 0; i < 20 && !ok; i++ {
			if ok = addTray(); !ok {
				time.Sleep(500 * time.Millisecond)
			}
		}
		done <- ok
		var msg [64]byte
		for {
			if r, _, _ := user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0); int32(r) <= 0 {
				return
			}
			user32.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&msg)))
			user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()
	return <-done
}

// closeWebView encerra o navegador embutido. A biblioteca não faz isso ao fechar a
// janela, e os processos dele continuariam ocupando memória.
func closeWebView(w webview2.WebView) {
	defer func() { recover() }()
	b := reflect.ValueOf(w).Elem().FieldByName("browser")
	if !b.IsValid() || b.IsNil() || b.Elem().Type() != reflect.TypeOf((*edge.Chromium)(nil)) {
		return
	}
	c := (*edge.Chromium)(b.Elem().UnsafePointer()).GetController()
	if c == nil {
		return
	}
	vtbl := *(**[25]uintptr)(unsafe.Pointer(c))
	syscall.SyscallN(vtbl[24], uintptr(unsafe.Pointer(c))) // ICoreWebView2Controller::Close
	// deixa o fechamento terminar antes de esperar parado
	var msg [64]byte
	for end := time.Now().Add(700 * time.Millisecond); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		for {
			if r, _, _ := user32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1); r == 0 {
				break
			}
			user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
}

/* ---------- abrir junto com o Windows ---------- */

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func bootCommand() string {
	exe, _ := os.Executable()
	return `"` + exe + `" --bandeja`
}

func autoStart() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("LastPick")
	return err == nil && v != ""
}

func setAutoStart(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if on {
		return k.SetStringValue("LastPick", bootCommand())
	}
	if err := k.DeleteValue("LastPick"); err != nil && err != registry.ErrNotExist {
		return err
	}
	return nil
}

// fixAutoStart ajusta o que versões antigas do instalador gravaram: sem o --bandeja a
// janela abriria a cada vez que o PC liga.
func fixAutoStart() {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	exe, _ := os.Executable()
	if v, _, err := k.GetStringValue("LastPick"); err == nil && strings.EqualFold(strings.Trim(v, `" `), exe) {
		k.SetStringValue("LastPick", bootCommand())
	}
}
