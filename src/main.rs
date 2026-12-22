//! Last Pick: ajuda no draft, nas runas e na análise das suas partidas de LoL.

#![cfg_attr(windows, windows_subsystem = "windows")]

mod agg;
mod app;
mod buys;
mod draft;
mod evolve;
mod gob;
mod live;
mod local;
mod model;
#[cfg_attr(windows, path = "os_windows.rs")]
#[cfg_attr(not(windows), path = "os_other.rs")]
mod os;
mod report;
mod riot;
mod server;
mod statics;
mod stats;
mod update;
mod util;
mod vision;

use std::path::{Path, PathBuf};
use std::time::Duration;

fn data_dir() -> PathBuf {
    if let Some(d) = std::env::var_os("LASTPICK_DIR") {
        return d.into();
    }
    let d: PathBuf = std::env::var_os(if cfg!(windows) { "APPDATA" } else { "XDG_CONFIG_HOME" }).map(PathBuf::from).unwrap_or_else(|| ".".into());
    move_old(&d.join("UltimoPick"), &d.join("LastPick"))
}

/// move_old traz os dados de quando o app se chamava Último Pick. Se o Windows não deixar
/// mover agora, continua usando a pasta antiga e tenta na próxima vez.
fn move_old(old: &Path, dir: &Path) -> PathBuf {
    if dir.exists() || !old.exists() {
        return dir.into();
    }
    for _ in 0..10 {
        if std::fs::rename(old, dir).is_ok() {
            return dir.into();
        }
        std::thread::sleep(Duration::from_millis(300));
    }
    old.into()
}

/// keep_failures guarda em falhas.txt o que deu errado dentro do app. Fica só no computador.
fn keep_failures(dir: &Path) {
    let f = dir.join("falhas.txt");
    std::panic::set_hook(Box::new(move |p| {
        use std::io::Write;
        let old = std::fs::metadata(&f).map(|m| m.len()).unwrap_or(0) > 100_000;
        if let Ok(mut o) = std::fs::OpenOptions::new().create(true).write(true).append(!old).truncate(old).open(&f) {
            let _ = writeln!(o, "{} v{} {p}", chrono::Local::now().format("%Y-%m-%d %H:%M:%S"), update::version());
        }
    }));
}

fn main() {
    update::wait_arg();
    if os::already_open() {
        return; // antes de tudo: dois ao mesmo tempo gravariam por cima um do outro
    }
    let dir = data_dir();
    let _ = std::fs::create_dir_all(&dir);
    keep_failures(&dir);
    let a = app::App::new(&dir, update::test_update().map(String::from));
    let url = match server::serve(&a) {
        Ok(u) => u,
        Err(e) => {
            os::alert(&format!("Não consegui abrir o Last Pick: {e}"));
            std::process::exit(1);
        }
    };
    if statics::test_base().is_some() || update::test_update().is_some() {
        let _ = std::fs::write(dir.join("url"), &url);
    }
    a.start();
    os::note_version();
    let b = a.clone();
    std::thread::spawn(move || b.upd.run());
    os::window(&url, &a);
    a.save();
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn dados_do_nome_antigo() {
        let d = app::tests::temp("nome");
        let (old, dir) = (d.join("UltimoPick"), d.join("LastPick"));
        assert_eq!(move_old(&old, &dir), dir, "sem dados antigos deve usar a pasta nova");
        std::fs::create_dir_all(&old).unwrap();
        std::fs::write(old.join("config.json"), "{}").unwrap();
        assert_eq!(move_old(&old, &dir), dir);
        assert!(dir.join("config.json").exists() && !old.exists());
        let _ = std::fs::remove_dir_all(d);
    }
}
