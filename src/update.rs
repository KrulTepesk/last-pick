//! Atualização pelo GitHub: o versao.json da raiz do repositório diz qual é a versão
//! nova, de onde baixar e o SHA-256 dela. O app baixa, confere, troca o próprio .exe e
//! reabre.

use crate::app::App;
use crate::os;
use crate::statics::agent;
use crate::util::*;
use serde::{Deserialize, Serialize};
use serde_json::{json, Value};
use sha2::{Digest, Sha256};
use std::io::Read;
use std::path::{Path, PathBuf};
use std::sync::{Arc, Mutex, OnceLock};
use std::time::Duration;

const REPO: &str = "KrulTepesk/last-pick";
pub const RELEASES: &str = "https://github.com/KrulTepesk/last-pick/releases/latest";
const EXE_LIMIT: u64 = 200 << 20;
pub const CHANGELOG: &str = include_str!("../changelog.json");

/// version vem da publicação ou, sem ela, do topo do changelog.json.
pub fn version() -> &'static str {
    static V: OnceLock<String> = OnceLock::new();
    V.get_or_init(|| match option_env!("LASTPICK_VERSAO") {
        Some(v) if !v.is_empty() => v.into(),
        _ => serde_json::from_str::<Value>(CHANGELOG).ok().and_then(|v| Some(v[0]["versao"].as_str()?.to_string())).unwrap_or_default(),
    })
}

/// Endereço de atualização dos testes automáticos, preenchido só na compilação deles.
pub fn test_update() -> Option<&'static str> {
    option_env!("LASTPICK_ATUALIZA").filter(|s| !s.is_empty())
}

#[derive(Deserialize, Default, Clone)]
#[serde(default)]
pub struct Manifest {
    versao: String,
    titulo: String,
    #[serde(deserialize_with = "nz")]
    itens: Vec<Note>,
    windows: File,
}
#[derive(Deserialize, Serialize, Default, Clone)]
#[serde(default)]
struct Note {
    tipo: String,
    texto: String,
}
#[derive(Deserialize, Default, Clone)]
#[serde(default)]
struct File {
    url: String,
    sha256: String,
}

#[derive(Default)]
struct State {
    told: bool,
    new: Option<Manifest>, // versão mais nova que a atual, quando existe
    checked: i64,
    ok: bool, // a última consulta deu certo
    err: String,
    busy: bool,
    pct: u64,
}
pub struct Updater {
    s: Mutex<State>,
    base: Option<String>,
}

fn ver_num(v: &str) -> [u64; 3] {
    let mut n = [0; 3];
    for (i, p) in v.trim().trim_start_matches('v').splitn(3, '.').enumerate() {
        let d: String = p.chars().take_while(|c| c.is_ascii_digit()).collect();
        n[i] = d.parse().unwrap_or(0);
    }
    n
}
fn newer(a: &str, b: &str) -> bool {
    ver_num(a) > ver_num(b)
}

fn manifest(url: &str, accept: &str) -> Result<Manifest, String> {
    let mut q = agent(30).get(url);
    if !accept.is_empty() {
        q = q.header("Accept", accept);
    }
    let mut res = q.call().map_err(|_| "sem conexão com o GitHub".to_string())?;
    if res.status().as_u16() != 200 {
        return Err(format!("o GitHub respondeu {}", res.status().as_u16()));
    }
    let mut b = Vec::new();
    let _ = res.body_mut().as_reader().take(1 << 20).read_to_end(&mut b);
    serde_json::from_slice::<Manifest>(&b).ok().filter(|m| !m.versao.is_empty()).ok_or_else(|| "o aviso de versão do GitHub veio incompleto".into())
}

/// O endereço de quando o projeto se chamava ultimo-pick. O versao.json ainda usa esse
/// endereço, que o GitHub encaminha, porque a 0.4.0 só aceita ele.
const OLD_PREFIX: &str = "https://github.com/KrulTepesk/ultimo-pick/releases/download/";

impl Updater {
    pub fn new(base: Option<String>) -> Self {
        Updater { s: Mutex::default(), base }
    }

    fn fetch(&self) -> Result<Manifest, String> {
        if let Some(b) = &self.base {
            return manifest(&format!("{b}/versao.json"), "");
        }
        // a API atualiza em até 1 minuto; o endereço direto guarda cópia por uns 5 e fica de reserva
        manifest(&format!("https://api.github.com/repos/{REPO}/contents/versao.json?ref=main"), "application/vnd.github.raw").or_else(|_| manifest(&format!("https://raw.githubusercontent.com/{REPO}/main/versao.json"), ""))
    }

    pub fn check(&self) {
        let r = self.fetch();
        let mut s = lock(&self.s);
        s.checked = now_ms();
        s.ok = r.is_ok();
        let m = match r {
            Ok(m) => m,
            Err(e) => {
                s.err = e;
                return;
            }
        };
        s.err.clear();
        let told = std::mem::replace(&mut s.told, true); // ao abrir, a própria janela já mostra a novidade
        let fresh = s.new.as_ref().is_none_or(|n| n.versao != m.versao);
        s.new = None;
        if newer(&m.versao, version()) {
            let v = m.versao.clone();
            s.new = Some(m);
            drop(s);
            if fresh {
                os::flash_window();
                if told && !os::watching() {
                    os::balloon(&format!("Last Pick {v} disponível"), "Clique para abrir e atualizar.", "");
                }
            }
        }
    }

    /// run confere ao abrir e depois a cada hora. Sem conexão, tenta de novo logo em
    /// seguida e vai espaçando.
    pub fn run(&self) {
        std::thread::spawn(cleanup_old);
        let mut retry = 15;
        loop {
            self.check();
            if lock(&self.s).ok {
                retry = 15;
                std::thread::sleep(secs(3600));
            } else {
                std::thread::sleep(secs(retry));
                retry = (2 * retry).min(3600);
            }
        }
    }

    pub fn state(&self) -> Value {
        let s = lock(&self.s);
        let new = s.new.as_ref().map(|m| json!({"version": m.versao, "title": m.titulo, "items": m.itens}));
        json!({"error": s.err, "busy": s.busy, "pct": s.pct, "checked": s.checked, "new": new})
    }

    fn download(&self, m: &Manifest) -> Result<Vec<u8>, String> {
        let u = &m.windows.url;
        let ours = match &self.base {
            Some(b) => u.starts_with(&format!("{b}/")),
            None => u.starts_with(&format!("https://github.com/{REPO}/releases/download/")) || u.starts_with(OLD_PREFIX),
        };
        if !ours || u.contains("..") {
            return Err("o endereço da atualização não é do repositório oficial".into());
        }
        let mut res = agent(15 * 60).get(u).call().map_err(|_| "o download falhou. Confira a internet e tente de novo".to_string())?;
        let size = res.body().content_length().unwrap_or(0);
        if res.status().as_u16() != 200 || size > EXE_LIMIT {
            return Err(format!("o download falhou (o GitHub respondeu {})", res.status().as_u16()));
        }
        let mut buf = Vec::with_capacity(size as usize);
        let mut part = vec![0; 128 << 10];
        let mut body = res.body_mut().with_config().limit(EXE_LIMIT + 1).reader();
        loop {
            let n = body.read(&mut part).map_err(|_| "o download foi interrompido. Tente de novo".to_string())?;
            if n == 0 {
                break;
            }
            buf.extend_from_slice(&part[..n]);
            if buf.len() as u64 > EXE_LIMIT {
                return Err("o arquivo da atualização é grande demais".into());
            }
            if let Some(p) = (buf.len() as u64 * 100).checked_div(size) {
                lock(&self.s).pct = p.min(100);
            }
        }
        let h: String = Sha256::digest(&buf).iter().map(|b| format!("{b:02x}")).collect();
        if !h.eq_ignore_ascii_case(m.windows.sha256.trim()) {
            return Err("o arquivo baixado não confere com o publicado, então não foi instalado. Tente mais tarde".into());
        }
        Ok(buf)
    }

    /// install baixa, troca e reabre. Devolve erro com o app atual intacto.
    pub fn install(&self, a: &Arc<App>) -> Result<(), String> {
        let m = {
            let mut s = lock(&self.s);
            let m = s.new.clone().filter(|_| !s.busy).ok_or("nenhuma atualização para instalar")?;
            (s.busy, s.pct) = (true, 0);
            m
        };
        let r = (|| {
            let b = self.download(&m)?;
            let exe = std::env::current_exe().map_err(|_| "não achei o arquivo do app")?;
            swap_exe(&exe, &b, Duration::from_millis(2500))?;
            a.save();
            // o novo espera este fechar antes de abrir
            if std::process::Command::new(&exe).args(["--espera", &std::process::id().to_string()]).spawn().is_err() {
                let _ = std::fs::remove_file(&exe);
                let _ = std::fs::rename(sibling(&exe, "antigo"), &exe);
                return Err("a versão nova não abriu, então mantive a atual".to_string());
            }
            Ok(())
        })();
        let mut s = lock(&self.s);
        s.busy = false;
        match &r {
            Err(e) => s.err = e.clone(),
            Ok(()) => {
                std::thread::spawn(|| {
                    std::thread::sleep(Duration::from_millis(600)); // deixa a janela receber a resposta
                    os::remove_tray();
                    std::process::exit(0);
                });
            }
        }
        r
    }
}

fn sibling(exe: &Path, tag: &str) -> PathBuf {
    let ext = exe.extension().map(|e| format!(".{}", e.to_string_lossy())).unwrap_or_default();
    exe.with_file_name(format!("{}.{tag}{ext}", exe.file_stem().unwrap_or_default().to_string_lossy()))
}

/// swap_exe põe o arquivo novo no lugar do atual. O Windows deixa renomear um programa
/// aberto, então o atual vira ".antigo"; se algo falhar, ele volta.
fn swap_exe(exe: &Path, b: &[u8], antivirus: Duration) -> Result<(), String> {
    let (fresh, old) = (sibling(exe, "novo"), sibling(exe, "antigo"));
    std::fs::write(&fresh, b).map_err(|_| "não consegui gravar na pasta do app. Mova o LastPick.exe para uma pasta sua, como Documentos, e tente de novo")?;
    #[cfg(unix)]
    let _ = std::fs::set_permissions(&fresh, std::os::unix::fs::PermissionsExt::from_mode(0o755));
    std::thread::sleep(antivirus); // dá tempo de o antivírus olhar o arquivo
    if std::fs::metadata(&fresh).map(|m| m.len()).ok() != Some(b.len() as u64) {
        let _ = std::fs::remove_file(&fresh);
        return Err("o antivírus apagou o arquivo baixado. Baixe a versão nova pela página do GitHub".into());
    }
    let _ = std::fs::remove_file(&old);
    if std::fs::rename(exe, &old).is_err() {
        let _ = std::fs::remove_file(&fresh);
        return Err("o Windows não deixou trocar o arquivo do app. Baixe a versão nova pela página do GitHub".into());
    }
    if std::fs::rename(&fresh, exe).is_err() {
        let _ = std::fs::rename(&old, exe);
        let _ = std::fs::remove_file(&fresh);
        return Err("não consegui trocar o arquivo do app. A versão atual continua funcionando".into());
    }
    Ok(())
}

/// cleanup_old apaga o que sobrou da última troca.
fn cleanup_old() {
    let Ok(exe) = std::env::current_exe() else { return };
    let _ = std::fs::remove_file(sibling(&exe, "novo"));
    for _ in 0..10 {
        match std::fs::remove_file(sibling(&exe, "antigo")) {
            Err(e) if e.kind() != std::io::ErrorKind::NotFound => std::thread::sleep(secs(1)),
            _ => return,
        }
    }
}

pub fn wait_arg() {
    let v: Vec<String> = std::env::args().collect();
    if v.len() == 3 && v[1] == "--espera" {
        if let Ok(pid) = v[2].parse() {
            os::wait_pid(pid);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::riot::tests::serve;

    #[test]
    fn versoes() {
        for (a, b, w) in [("0.10.0", "0.9.9", true), ("v0.4.1", "0.4.0", true), ("0.4.0", "0.4.0", false), ("0.3.9", "0.4.0", false), ("lixo", "0.4.0", false)] {
            assert_eq!(newer(a, b), w, "{a} {b}");
        }
        let v: Value = serde_json::from_str(CHANGELOG).unwrap();
        assert!(v[0]["versao"] == version() && newer(version(), "0.0.0"));
        assert_eq!(version(), env!("CARGO_PKG_VERSION"), "Cargo.toml e changelog.json com versões diferentes");
    }

    #[test]
    fn baixa_e_troca() {
        let body = b"programa novo".to_vec();
        let sha: String = Sha256::digest(&body).iter().map(|b| format!("{b:02x}")).collect();
        let base = Arc::new(Mutex::new(String::new()));
        let b2 = base.clone();
        let u = serve(move |p| {
            if p == "/versao.json" {
                (200, json!({"versao": "9.9.9", "windows": {"url": format!("{}/a.exe", lock(&b2)), "sha256": sha}}).to_string().into())
            } else {
                (200, body.clone())
            }
        });
        *lock(&base) = u.clone();
        let up = Updater::new(Some(u));
        up.check();
        let m = lock(&up.s).new.clone().expect("não viu a versão nova");
        let b = up.download(&m).unwrap();
        let d = std::env::temp_dir().join(format!("lastpick-troca-{}", std::process::id()));
        std::fs::create_dir_all(&d).unwrap();
        let exe = d.join("LastPick.exe");
        std::fs::write(&exe, "programa atual").unwrap();
        swap_exe(&exe, &b, Duration::ZERO).unwrap();
        assert_eq!(std::fs::read(&exe).unwrap(), b"programa novo");
        assert_eq!(std::fs::read(d.join("LastPick.antigo.exe")).unwrap(), b"programa atual");
        let mut bad = m.clone();
        bad.windows.sha256 = "00".into();
        assert!(up.download(&bad).is_err(), "aceitou arquivo adulterado");
        bad = m;
        bad.windows.url = "https://exemplo.com/a.exe".into();
        assert!(up.download(&bad).is_err(), "aceitou endereço de fora do repositório");
        let _ = std::fs::remove_dir_all(d);
    }
}
