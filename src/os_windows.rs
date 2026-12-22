//! Tudo o que depende do Windows: a janela (WebView2), o ícone na bandeja, os avisos, a
//! chave cifrada e o registro.

use crate::app::App;
use crate::update::version;
use crate::util::lock;
use std::cell::RefCell;
use std::io;
use std::path::Path;
use std::sync::atomic::{AtomicBool, AtomicIsize, Ordering};
use std::sync::{Arc, Condvar, Mutex, OnceLock};
use std::time::{Duration, Instant};
use webview2_com::Microsoft::Web::WebView2::Win32::*;
use webview2_com::{CoreWebView2EnvironmentOptions, CreateCoreWebView2ControllerCompletedHandler, CreateCoreWebView2EnvironmentCompletedHandler, TrySuspendCompletedHandler};
use windows::core::{w, Interface, HSTRING, PCWSTR};
use windows::Win32::Foundation::*;
use windows::Win32::Graphics::Dwm::{DwmSetWindowAttribute, DWMWINDOWATTRIBUTE};
use windows::Win32::Security::Cryptography::*;
use windows::Win32::System::Com::{CoInitializeEx, COINIT_APARTMENTTHREADED};
use windows::Win32::System::LibraryLoader::GetModuleHandleW;
use windows::Win32::System::Threading::*;
use windows::Win32::UI::HiDpi::GetDpiForSystem;
use windows::Win32::UI::Input::KeyboardAndMouse::SetFocus;
use windows::Win32::UI::Shell::*;
use windows::Win32::UI::WindowsAndMessaging::*;

const NAME: PCWSTR = w!("Last Pick");
const WINDOW: PCWSTR = w!("webview"); // o instalador procura a janela por este nome
const TRAY: PCWSTR = w!("LastPickBandeja");
const WM_TRAY: u32 = WM_APP + 11; // cliques no ícone
const WM_SHOW: u32 = WM_APP + 12; // outra cópia do app pediu para abrir a janela

/* ---------- segredos ---------- */

fn dpapi(b: &[u8], open: bool) -> Option<Vec<u8>> {
    if b.is_empty() {
        return None;
    }
    let i = CRYPT_INTEGER_BLOB { cbData: b.len() as u32, pbData: b.as_ptr() as *mut u8 };
    let mut o = CRYPT_INTEGER_BLOB::default();
    unsafe {
        if open {
            CryptUnprotectData(&i, None, None, None, None, CRYPTPROTECT_UI_FORBIDDEN, &mut o).ok()?;
        } else {
            CryptProtectData(&i, None, None, None, None, CRYPTPROTECT_UI_FORBIDDEN, &mut o).ok()?;
        }
        let v = std::slice::from_raw_parts(o.pbData, o.cbData as usize).to_vec();
        let _ = LocalFree(Some(HLOCAL(o.pbData as _)));
        Some(v)
    }
}

/// A chave fica cifrada pelo próprio Windows e só abre neste usuário.
pub fn protect(s: &str) -> Option<String> {
    use base64::Engine;
    dpapi(s.as_bytes(), false).map(|b| base64::engine::general_purpose::STANDARD.encode(b))
}
pub fn unprotect(s: &str) -> Option<String> {
    use base64::Engine;
    String::from_utf8(dpapi(&base64::engine::general_purpose::STANDARD.decode(s).ok()?, true)?).ok()
}

/// secret sorteia o código que só a própria janela conhece.
pub fn secret() -> io::Result<String> {
    let mut b = [0u8; 24];
    unsafe { BCryptGenRandom(None, &mut b, BCRYPT_USE_SYSTEM_PREFERRED_RNG).ok()? };
    Ok(b.iter().map(|x| format!("{x:02x}")).collect())
}

/* ---------- processo ---------- */

pub fn alert(s: &str) {
    unsafe { MessageBoxW(None, &HSTRING::from(s), NAME, MB_ICONINFORMATION) };
}

fn start_hidden() -> bool {
    std::env::args().skip(1).any(|a| a == "--bandeja")
}

/// already_open traz para a frente a janela que já existe.
pub fn already_open() -> bool {
    unsafe {
        // a versão antiga, com o outro nome, usaria os mesmos dados ao mesmo tempo
        if let Ok(h) = OpenMutexW(SYNCHRONIZATION_SYNCHRONIZE, false, w!("Local\\UltimoPick")) {
            let _ = CloseHandle(h);
            alert("O Último Pick, nome antigo deste app, está aberto. Feche ele e abra o Last Pick de novo. Seus dados continuam.");
            return true;
        }
        let m = CreateMutexW(None, false, w!("Local\\LastPick")); // vale enquanto o app estiver aberto
        if m.is_err() || GetLastError() != ERROR_ALREADY_EXISTS {
            return false;
        }
        if start_hidden() {
            return true;
        }
        if let Ok(h) = FindWindowW(TRAY, None) {
            let _ = AllowSetForegroundWindow(ASFW_ANY);
            let _ = PostMessageW(Some(h), WM_SHOW, WPARAM(0), LPARAM(0));
        } else if let Some(h) = my_window() {
            let _ = ShowWindow(h, SW_RESTORE);
            let _ = SetForegroundWindow(h);
        } else {
            alert("O Last Pick já está aberto.");
        }
        true
    }
}

/// wait_pid espera outro processo terminar, por até 30 segundos.
pub fn wait_pid(pid: u32) {
    unsafe {
        if let Ok(h) = OpenProcess(PROCESS_SYNCHRONIZE, false, pid) {
            WaitForSingleObject(h, 30_000);
            let _ = CloseHandle(h);
        }
    }
}

pub fn open_url(u: &str) -> io::Result<()> {
    std::process::Command::new("rundll32").args(["url.dll,FileProtocolHandler", u]).spawn().map(|_| ())
}

/// quiet_thread faz a tarefa ceder a vez: o jogo sempre passa na frente.
pub fn quiet_thread() {
    let _ = unsafe { SetThreadPriority(GetCurrentThread(), THREAD_PRIORITY_LOWEST) };
}

/* ---------- janela ---------- */

fn my_window() -> Option<HWND> {
    unsafe { FindWindowW(WINDOW, NAME).ok() }
}

/// watching diz se a janela do app está aberta e na frente.
pub fn watching() -> bool {
    my_window().is_some_and(|h| h == unsafe { GetForegroundWindow() })
}

/// flash_window pisca o ícone na barra de tarefas até a pessoa olhar.
pub fn flash_window() {
    if let Some(hwnd) = my_window() {
        let f = FLASHWINFO { cbSize: size_of::<FLASHWINFO>() as u32, hwnd, dwFlags: FLASHW_TRAY | FLASHW_TIMERNOFG, uCount: 5, dwTimeout: 0 };
        let _ = unsafe { FlashWindowEx(&f) };
    }
}

/// title_bar pinta a barra de título com a cor do tema: escura no Windows 10 e na cor
/// exata no Windows 11.
pub fn title_bar(hex: &str) {
    let (Some(h), Ok(n)) = (my_window(), u32::from_str_radix(hex.trim_start_matches('#'), 16)) else { return };
    let (dark, color) = (1u32, n >> 16 & 0xff | n & 0xff00 | (n & 0xff) << 16);
    unsafe {
        let _ = DwmSetWindowAttribute(h, DWMWINDOWATTRIBUTE(20), &dark as *const u32 as _, 4);
        let _ = DwmSetWindowAttribute(h, DWMWINDOWATTRIBUTE(35), &color as *const u32 as _, 4);
    }
}

thread_local! {
    // a janela e o navegador embutido vivem sempre na mesma thread
    static VIEW: RefCell<Option<ICoreWebView2Controller>> = const { RefCell::new(None) };
    static MIN: RefCell<POINT> = const { RefCell::new(POINT { x: 0, y: 0 }) };
}
fn view() -> Option<ICoreWebView2Controller> {
    VIEW.with(|v| v.borrow().clone())
}
fn fit_view(h: HWND) {
    if let Some(c) = view() {
        let mut r = RECT::default();
        unsafe {
            let _ = GetClientRect(h, &mut r);
            let _ = c.SetBounds(r);
        }
    }
}

/// suspend congela a página minimizada: sem desenho, sem consultas, com menos memória.
fn suspend(c: &ICoreWebView2Controller) {
    let done = TrySuspendCompletedHandler::create(Box::new(|_, _| Ok(())));
    if let Ok(v) = unsafe { c.CoreWebView2() }.and_then(|v| v.cast::<ICoreWebView2_3>()) {
        let _ = unsafe { v.TrySuspend(&done) };
    }
}

extern "system" fn window_proc(h: HWND, m: u32, wp: WPARAM, lp: LPARAM) -> LRESULT {
    unsafe {
        match m {
            WM_SIZE => {
                if let Some(c) = view() {
                    let away = wp.0 == SIZE_MINIMIZED as usize;
                    let _ = c.SetIsVisible(!away); // mostrar também acorda a página
                    if away {
                        suspend(&c);
                    }
                }
                fit_view(h);
            }
            WM_MOVE | WM_MOVING => {
                if let Some(c) = view() {
                    let _ = c.NotifyParentWindowPositionChanged();
                }
            }
            WM_SETFOCUS => {
                if let Some(c) = view() {
                    let _ = c.MoveFocus(COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC);
                }
            }
            WM_DPICHANGED => {
                let r = &*(lp.0 as *const RECT);
                let _ = SetWindowPos(h, None, r.left, r.top, r.right - r.left, r.bottom - r.top, SWP_NOZORDER | SWP_NOACTIVATE);
            }
            WM_GETMINMAXINFO => (*(lp.0 as *mut MINMAXINFO)).ptMinTrackSize = MIN.with(|m| *m.borrow()),
            WM_CLOSE => {
                let _ = DestroyWindow(h);
            }
            WM_DESTROY => PostQuitMessage(0),
            _ => return DefWindowProcW(h, m, wp, lp),
        }
        LRESULT(0)
    }
}

/// pump atende as mensagens que já chegaram, sem esperar por outras.
fn pump(d: Duration) {
    let end = Instant::now() + d;
    let mut m = MSG::default();
    while Instant::now() < end {
        while unsafe { PeekMessageW(&mut m, None, 0, 0, PM_REMOVE) }.as_bool() {
            unsafe { DispatchMessageW(&m) };
        }
        std::thread::sleep(Duration::from_millis(5));
    }
}

fn icon(size: Option<(i32, i32)>) -> HICON {
    unsafe {
        let inst = GetModuleHandleW(None).unwrap_or_default();
        let ((w, h), f) = size.map_or(((0, 0), LR_DEFAULTSIZE | LR_SHARED), |s| (s, LR_DEFAULTCOLOR));
        LoadImageW(Some(inst.into()), PCWSTR(1 as _), IMAGE_ICON, w, h, f).map(|h| HICON(h.0)).unwrap_or_default()
    }
}

/// embed põe o WebView2 dentro da janela.
fn embed(h: HWND, data: &Path, url: &str) -> webview2_com::Result<()> {
    let (tx, rx) = std::sync::mpsc::channel();
    let dir = HSTRING::from(data.as_os_str());
    // a página é só deste computador: dispensa os serviços de um navegador comum
    let o = CoreWebView2EnvironmentOptions::default();
    unsafe {
        o.set_additional_browser_arguments("--disable-background-networking --disable-component-update --disable-domain-reliability --disable-sync --disable-extensions --no-pings --disable-features=msWebOOUI,msPdfOOUI,msSmartScreenProtection,Translate,OptimizationHints,MediaRouter".into());
    }
    let opts: ICoreWebView2EnvironmentOptions = o.into();
    CreateCoreWebView2EnvironmentCompletedHandler::wait_for_async_operation(
        Box::new(move |done| unsafe { CreateCoreWebView2EnvironmentWithOptions(PCWSTR::null(), &dir, &opts, &done).map_err(webview2_com::Error::WindowsError) }),
        Box::new(move |code, env| {
            code?;
            let _ = tx.send(env);
            Ok(())
        }),
    )?;
    let env = rx.recv().ok().flatten().ok_or(webview2_com::Error::SendError)?;
    let (tx, rx) = std::sync::mpsc::channel();
    CreateCoreWebView2ControllerCompletedHandler::wait_for_async_operation(
        Box::new(move |done| unsafe { env.CreateCoreWebView2Controller(h, &done).map_err(webview2_com::Error::WindowsError) }),
        Box::new(move |code, c| {
            code?;
            let _ = tx.send(c);
            Ok(())
        }),
    )?;
    let c = rx.recv().ok().flatten().ok_or(webview2_com::Error::SendError)?;
    let go = || -> windows::core::Result<()> {
        unsafe {
            let v = c.CoreWebView2()?;
            let s = v.Settings()?;
            s.SetAreDefaultContextMenusEnabled(false)?;
            s.SetAreDevToolsEnabled(false)?;
            s.SetIsStatusBarEnabled(false)?;
            VIEW.with(|x| *x.borrow_mut() = Some(c.clone()));
            fit_view(h);
            c.SetIsVisible(true)?;
            v.Navigate(&HSTRING::from(url))?;
            c.MoveFocus(COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC)
        }
    };
    go().map_err(webview2_com::Error::WindowsError)
}

/// open_window mostra a janela e só volta quando ela fecha.
fn open_window(url: &str, dir: &Path, tray: bool) {
    unsafe {
        static CLASS: OnceLock<()> = OnceLock::new();
        let inst: HINSTANCE = GetModuleHandleW(None).unwrap_or_default().into();
        CLASS.get_or_init(|| {
            let ic = icon(None);
            let wc = WNDCLASSEXW {
                cbSize: size_of::<WNDCLASSEXW>() as u32,
                hInstance: inst,
                lpszClassName: WINDOW,
                hIcon: ic,
                hIconSm: ic,
                hCursor: LoadCursorW(None, IDC_ARROW).unwrap_or_default(),
                hbrBackground: windows::Win32::Graphics::Gdi::CreateSolidBrush(COLORREF(0x00211a0d)), // a cor do tema, para não piscar em branco
                lpfnWndProc: Some(window_proc),
                ..Default::default()
            };
            RegisterClassExW(&wc);
        });
        let scale = GetDpiForSystem().max(96) as f64 / 96.0;
        let (sw, sh) = (GetSystemMetrics(SM_CXSCREEN), GetSystemMetrics(SM_CYSCREEN));
        // em tela pequena a janela não pode nascer maior que ela
        let fit = |v: f64, lim: i32| if lim > 0 { (v * scale).min(lim as f64 * 0.94) as i32 } else { (v * scale) as i32 };
        let (cw, ch) = (fit(1240.0, sw), fit(820.0, sh));
        MIN.with(|m| *m.borrow_mut() = POINT { x: fit(980.0, sw), y: fit(640.0, sh) });
        let Ok(h) = CreateWindowExW(WINDOW_EX_STYLE(0), WINDOW, NAME, WS_OVERLAPPEDWINDOW, (sw - cw) / 2, (sh - ch) / 2, cw, ch, None, None, Some(inst), None) else {
            return alert("O Windows não deixou abrir a janela. Tente de novo.");
        };
        title_bar("#0d1a21");
        let _ = ShowWindow(h, SW_SHOW);
        let _ = SetForegroundWindow(h);
        let _ = SetFocus(Some(h));
        // logo depois de uma atualização, o navegador da versão anterior ainda pode estar
        // fechando, e o WebView2 recusa abrir a mesma pasta com outras opções
        let mut ok = false;
        for i in 0..12 {
            match embed(h, &dir.join("janela"), url) {
                Ok(()) => ok = true,
                Err(webview2_com::Error::WindowsError(e)) if e.code() == ERROR_FILE_NOT_FOUND.to_hresult() => {} // não está instalado
                Err(_) if i < 11 => {
                    pump(Duration::from_millis(400));
                    continue;
                }
                Err(_) => {}
            }
            break;
        }
        if !ok {
            VIEW.with(|v| v.borrow_mut().take());
            let _ = DestroyWindow(h);
            pump(Duration::from_millis(50));
            let _ = open_url(url);
            if tray {
                balloon("Last Pick aberto no navegador", "O WebView2 não foi encontrado. O app continua aqui na bandeja.", "");
            } else {
                alert("O WebView2 não foi encontrado, então abri o app no navegador. Feche esta mensagem só quando terminar de usar.");
            }
            return;
        }
        let mut m = MSG::default();
        while GetMessageW(&mut m, None, 0, 0).0 > 0 {
            let _ = TranslateMessage(&m);
            DispatchMessageW(&m);
        }
        // sem fechar o navegador embutido, os processos dele continuariam ocupando memória
        if let Some(c) = VIEW.with(|v| v.borrow_mut().take()) {
            let _ = c.Close();
            drop(c);
            pump(Duration::from_millis(400));
        }
    }
}

/// window mostra a janela e, quando ela fecha, deixa o app na bandeja até a pessoa sair.
pub fn window(url: &str, a: &Arc<App>) {
    let _ = unsafe { CoInitializeEx(None, COINIT_APARTMENTTHREADED) };
    std::env::set_var("WEBVIEW2_DEFAULT_BACKGROUND_COLOR", "FF0D1A21"); // sem isto a página pisca em branco
    fix_auto_start();
    let hidden = start_hidden();
    let tray = start_tray(a);
    let mut show = !(hidden && tray);
    loop {
        if show {
            open_window(url, &a.dir, tray);
        }
        let stay = {
            let mut s = a.lock();
            let stay = tray && !s.cfg.no_tray && !QUIT.load(Ordering::SeqCst);
            if stay && show && s.cfg.ui.insert("bandeja".into(), "1".into()).is_none() {
                let _ = a.save_config(&s);
                balloon("O Last Pick continua aqui", "Ele segue juntando partidas do seu elo. Para fechar de vez, clique com o botão direito no ícone e escolha Sair.", "");
            }
            stay
        };
        if !stay {
            break;
        }
        a.save();
        // o que a janela usava volta para o Windows; o que ainda servir ele devolve sozinho
        let _ = unsafe { SetProcessWorkingSetSize(GetCurrentProcess(), usize::MAX, usize::MAX) };
        let (m, cv) = &ASKED;
        let mut asked = lock(m);
        while !*asked && !QUIT.load(Ordering::SeqCst) {
            asked = cv.wait(asked).unwrap_or_else(|e| e.into_inner());
        }
        *asked = false;
        if QUIT.load(Ordering::SeqCst) {
            break;
        }
        show = true;
    }
    remove_tray();
}

/* ---------- bandeja ---------- */

// O ícone tem uma janela invisível própria, em outra thread: assim a janela do app pode
// fechar de verdade, liberando a memória do WebView2, enquanto o programa continua
// juntando partidas.

static ASKED: (Mutex<bool>, Condvar) = (Mutex::new(false), Condvar::new()); // pediram a janela
static QUIT: AtomicBool = AtomicBool::new(false);
static APP: OnceLock<Arc<App>> = OnceLock::new();
static ICON: AtomicIsize = AtomicIsize::new(0);
static ON: Mutex<Tray> = Mutex::new(Tray { hwnd: 0, on: false, nav: String::new() });

struct Tray {
    hwnd: isize,
    on: bool,
    nav: String, // o que o último aviso abre
}

fn wide(to: &mut [u16], s: &str) {
    let n = to.len() - 1;
    for (a, b) in to[..n].iter_mut().zip(s.encode_utf16()) {
        *a = b;
    }
}
fn tray_icon() -> HICON {
    HICON(ICON.load(Ordering::Relaxed) as _)
}
fn tray_data(t: &Tray) -> NOTIFYICONDATAW {
    NOTIFYICONDATAW { cbSize: size_of::<NOTIFYICONDATAW>() as u32, hWnd: HWND(t.hwnd as _), uID: 1, ..Default::default() }
}

fn add_tray() -> bool {
    let mut t = lock(&ON);
    let mut n = tray_data(&t);
    n.uFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP;
    n.uCallbackMessage = WM_TRAY;
    n.hIcon = tray_icon();
    wide(&mut n.szTip, "Last Pick");
    t.on = unsafe { Shell_NotifyIconW(NIM_ADD, &n) }.as_bool();
    t.on
}

pub fn remove_tray() {
    let mut t = lock(&ON);
    if t.on {
        let _ = unsafe { Shell_NotifyIconW(NIM_DELETE, &tray_data(&t)) };
        t.on = false;
    }
}

/// balloon mostra um aviso do Windows. Clicar nele abre o app em nav.
pub fn balloon(title: &str, text: &str, nav: &str) {
    let mut t = lock(&ON);
    if !t.on {
        return;
    }
    t.nav = nav.into();
    let mut n = tray_data(&t);
    n.uFlags = NIF_INFO;
    n.dwInfoFlags = NIIF_USER | NIIF_NOSOUND;
    n.hBalloonIcon = tray_icon();
    wide(&mut n.szInfoTitle, title);
    wide(&mut n.szInfo, text);
    let _ = unsafe { Shell_NotifyIconW(NIM_MODIFY, &n) };
}

/// show_app traz a janela para a frente, ou pede para criar uma nova.
fn show_app(nav: &str) {
    if let Some(a) = APP.get() {
        crate::server::nav(&mut a.lock(), nav);
    }
    if let Some(h) = my_window() {
        unsafe {
            let _ = ShowWindow(h, if IsIconic(h).as_bool() { SW_RESTORE } else { SW_SHOW });
            let _ = SetForegroundWindow(h);
        }
        return;
    }
    *lock(&ASKED.0) = true;
    ASKED.1.notify_all();
}

fn quit_app() {
    {
        let _t = lock(&ASKED.0);
        QUIT.store(true, Ordering::SeqCst);
    }
    ASKED.1.notify_all();
    if let Some(h) = my_window() {
        let _ = unsafe { PostMessageW(Some(h), WM_CLOSE, WPARAM(0), LPARAM(0)) };
    }
}

fn tray_menu(h: HWND) {
    let r = unsafe {
        let Ok(m) = CreatePopupMenu() else { return };
        let _ = AppendMenuW(m, MF_STRING, 1, w!("Abrir o Last Pick"));
        let _ = AppendMenuW(m, MF_STRING, 2, w!("Meus jogos"));
        let _ = AppendMenuW(m, MF_SEPARATOR, 0, None);
        let _ = AppendMenuW(m, MF_STRING, 3, w!("Sair"));
        let _ = SetMenuDefaultItem(m, 1, 0);
        let mut p = POINT::default();
        let _ = GetCursorPos(&mut p);
        let _ = SetForegroundWindow(h); // sem isto o menu não fecha ao clicar fora
        let r = TrackPopupMenu(m, TPM_RETURNCMD | TPM_RIGHTBUTTON, p.x, p.y, None, h, None);
        let _ = DestroyMenu(m);
        r
    };
    match r.0 {
        1 => show_app(""),
        2 => show_app("games"),
        3 => quit_app(),
        _ => {}
    }
}

static RESTARTED: OnceLock<u32> = OnceLock::new(); // aviso de que a barra de tarefas reiniciou

extern "system" fn tray_proc(h: HWND, m: u32, wp: WPARAM, lp: LPARAM) -> LRESULT {
    match m {
        WM_TRAY => match lp.0 as u32 & 0xffff {
            WM_LBUTTONUP => show_app(""),
            WM_RBUTTONUP => tray_menu(h),
            NIN_BALLOONUSERCLICK => {
                let nav = lock(&ON).nav.clone();
                show_app(&nav)
            }
            _ => {}
        },
        WM_SHOW => show_app(""),
        WM_CLOSE => quit_app(), // o instalador pede para fechar por aqui
        WM_ENDSESSION => {
            // o Windows está desligando
            if wp.0 != 0 {
                if let Some(a) = APP.get() {
                    a.save();
                }
            }
        }
        m if Some(&m) == RESTARTED.get() => {
            add_tray();
        }
        _ => return unsafe { DefWindowProcW(h, m, wp, lp) },
    }
    LRESULT(0)
}

/// start_tray cria a janela invisível e o ícone. Devolve false se o Windows não deixar.
fn start_tray(a: &Arc<App>) -> bool {
    let _ = APP.set(a.clone());
    let (tx, rx) = std::sync::mpsc::channel();
    std::thread::spawn(move || unsafe {
        let inst: HINSTANCE = GetModuleHandleW(None).unwrap_or_default().into();
        let _ = RESTARTED.set(RegisterWindowMessageW(w!("TaskbarCreated")));
        let wc = WNDCLASSEXW { cbSize: size_of::<WNDCLASSEXW>() as u32, hInstance: inst, lpszClassName: TRAY, lpfnWndProc: Some(tray_proc), ..Default::default() };
        RegisterClassExW(&wc);
        let Ok(h) = CreateWindowExW(WINDOW_EX_STYLE(0), TRAY, NAME, WINDOW_STYLE(0), 0, 0, 0, 0, None, None, Some(inst), None) else {
            let _ = tx.send(false);
            return;
        };
        ICON.store(icon(Some((GetSystemMetrics(SM_CXSMICON), GetSystemMetrics(SM_CYSMICON)))).0 as isize, Ordering::Relaxed);
        lock(&ON).hwnd = h.0 as isize;
        // ao ligar o PC, a barra de tarefas pode ainda não estar pronta
        let ok = (0..20).any(|i| {
            if i > 0 {
                std::thread::sleep(Duration::from_millis(500));
            }
            add_tray()
        });
        let _ = tx.send(ok);
        let mut m = MSG::default();
        while GetMessageW(&mut m, None, 0, 0).0 > 0 {
            let _ = TranslateMessage(&m);
            DispatchMessageW(&m);
        }
    });
    rx.recv().unwrap_or(false)
}

/* ---------- registro ---------- */

const RUN: &str = r"Software\Microsoft\Windows\CurrentVersion\Run";

fn key(path: &str, write: bool) -> io::Result<winreg::RegKey> {
    use winreg::enums::*;
    winreg::RegKey::predef(HKEY_CURRENT_USER).open_subkey_with_flags(path, if write { KEY_QUERY_VALUE | KEY_SET_VALUE } else { KEY_QUERY_VALUE })
}
fn exe() -> String {
    std::env::current_exe().map(|p| p.to_string_lossy().into_owned()).unwrap_or_default()
}
fn boot_command() -> String {
    format!("\"{}\" --bandeja", exe())
}

pub fn auto_start() -> bool {
    key(RUN, false).and_then(|k| k.get_value::<String, _>("LastPick")).is_ok_and(|v| !v.is_empty())
}

pub fn set_auto_start(on: bool) -> io::Result<()> {
    let (k, _) = winreg::RegKey::predef(winreg::enums::HKEY_CURRENT_USER).create_subkey(RUN)?;
    if on {
        return k.set_value("LastPick", &boot_command());
    }
    match k.delete_value("LastPick") {
        Err(e) if e.kind() != io::ErrorKind::NotFound => Err(e),
        _ => Ok(()),
    }
}

/// fix_auto_start ajusta o que versões antigas do instalador gravaram: sem o --bandeja a
/// janela abriria a cada vez que o PC liga.
fn fix_auto_start() {
    let Ok(k) = key(RUN, true) else { return };
    if k.get_value::<String, _>("LastPick").is_ok_and(|v| v.trim_matches(['"', ' ']).eq_ignore_ascii_case(&exe())) {
        let _ = k.set_value("LastPick", &boot_command());
    }
}

/// note_version mantém certa a versão que o Windows mostra em Aplicativos: o instalador
/// grava a dele, e depois o app se atualiza sozinho.
pub fn note_version() {
    let Ok(k) = key(r"Software\Microsoft\Windows\CurrentVersion\Uninstall\LastPick", true) else { return }; // usado sem instalar
    let exe = exe();
    let dir = Path::new(&exe).parent().map(|p| p.to_string_lossy().into_owned()).unwrap_or_default();
    let at: String = k.get_value("InstallLocation").unwrap_or_default();
    if at.trim_end_matches('\\').eq_ignore_ascii_case(&dir) && k.get_value::<String, _>("DisplayVersion").ok().as_deref() != Some(version()) {
        let _ = k.set_value("DisplayVersion", &version());
    }
}

