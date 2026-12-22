//! Fora do Windows não há janela: serve para os testes, com um navegador de verdade.

use crate::app::App;
use std::io::Read;
use std::sync::Arc;

pub fn protect(s: &str) -> Option<String> {
    Some(s.into())
}
pub fn unprotect(s: &str) -> Option<String> {
    Some(s.into())
}
pub fn alert(s: &str) {
    println!("{s}");
}
pub fn window(url: &str, _: &Arc<App>) {
    println!("{url}");
    loop {
        std::thread::park();
    }
}
pub fn open_url(_: &str) -> std::io::Result<()> {
    Ok(())
}
pub fn already_open() -> bool {
    false
}
pub fn flash_window() {}
pub fn quiet_thread() {}
pub fn wait_pid(_: u32) {}
pub fn title_bar(_: &str) {}
pub fn note_version() {}
pub fn watching() -> bool {
    false
}
pub fn balloon(a: &str, b: &str, c: &str) {
    println!("aviso: {a} | {b} | {c}");
}
pub fn auto_start() -> bool {
    false
}
pub fn set_auto_start(_: bool) -> std::io::Result<()> {
    Ok(())
}
pub fn remove_tray() {}
pub fn secret() -> std::io::Result<String> {
    let mut b = [0u8; 24];
    std::fs::File::open("/dev/urandom")?.read_exact(&mut b)?;
    Ok(b.iter().map(|x| format!("{x:02x}")).collect())
}
