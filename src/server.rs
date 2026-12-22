//! O servidor da janela: só responde neste computador, só para a própria janela.

use crate::app::{mine, App, State};
use crate::draft::{build, suggest, ByRole, DraftReq};
use crate::evolve::{summary, weeks};
use crate::live;
use crate::local;
use crate::os;
use crate::report::{analyze, FLAGS};
use crate::riot::region;
use crate::statics::{dd_base, fetch, test_base, Static};
use crate::stats::bench_tips;
use crate::update::{version, CHANGELOG, RELEASES};
use crate::util::*;
use crate::vision::{smaller, Vision, NOT_FOUND};
use serde::{Deserialize, Serialize};
use serde_json::{json, Map, Value};
use std::collections::BTreeMap;
use std::io::{BufRead, BufReader, Read, Write};
use std::net::{TcpListener, TcpStream};
use std::path::{Path, PathBuf};
use std::sync::atomic::Ordering;
use std::sync::Arc;

macro_rules! ui {
    ($($f:literal),*) => { &[$(($f, include_bytes!(concat!("../ui/", $f)))),*] };
}
static UI: &[(&str, &[u8])] = ui!["app.html", "app.css", "app.js", "archivo.woff2", "ocr/por.traineddata.gz", "ocr/tesseract-core-simd-lstm.wasm.js", "ocr/tesseract.min.js", "ocr/worker.min.js"];

const CSP: &str = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; img-src 'self' blob: data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'";
const BODY_LIMIT: usize = 40 << 20;

struct Req {
    method: String,
    path: String,
    query: BTreeMap<String, String>,
    agent: String,
    token: String,
    host: String,
    close: bool,
    body: Vec<u8>,
}
struct Out {
    code: u16,
    mime: &'static str,
    cache: bool,
    body: Vec<u8>,
}

fn ok(v: &impl Serialize) -> Out {
    Out { code: 200, mime: "application/json; charset=utf-8", cache: false, body: serde_json::to_vec(v).unwrap_or_default() }
}
fn bad(code: u16, t: &str) -> Out {
    Out { code, ..ok(&json!({"error": t})) }
}
fn plain(code: u16, t: &str) -> Out {
    Out { code, mime: "text/plain; charset=utf-8", cache: false, body: t.into() }
}
fn done() -> Out {
    ok(&json!({"ok": true}))
}

fn unesc(s: &str) -> String {
    let b = s.as_bytes();
    let (mut o, mut i) = (Vec::new(), 0);
    while i < b.len() {
        match b[i] {
            b'%' if i + 2 < b.len() && b[i + 1].is_ascii_hexdigit() && b[i + 2].is_ascii_hexdigit() => {
                o.push(u8::from_str_radix(&s[i + 1..i + 3], 16).unwrap_or(b'?'));
                i += 2;
            }
            b'+' => o.push(b' '),
            c => o.push(c),
        }
        i += 1;
    }
    String::from_utf8_lossy(&o).into_owned()
}

/// read_req lê um pedido. None quando a conexão acabou ou não dá para entender.
fn read_req(r: &mut BufReader<TcpStream>) -> Option<Req> {
    let mut line = String::new();
    let mut next = |r: &mut BufReader<TcpStream>| {
        line.clear();
        let n = r.by_ref().take(64 << 10).read_line(&mut line).ok()?;
        (n > 0 && line.ends_with('\n')).then(|| line.trim_end().to_string())
    };
    let first = next(r)?;
    let mut p = first.split(' ');
    let (method, target) = (p.next()?.to_string(), p.next()?.to_string());
    let (path, q, _) = cut(&target, '?');
    let mut o = Req {
        method,
        path: unesc(&path.replace('+', "%2B")),
        query: q.split('&').map(|x| cut(x, '=')).map(|(k, v, _)| (unesc(k), unesc(v))).collect(),
        agent: String::new(),
        token: String::new(),
        host: String::new(),
        close: false,
        body: vec![],
    };
    let mut size = 0;
    for _ in 0..200 {
        let h = next(r)?;
        if h.is_empty() {
            break;
        }
        let (k, v, _) = cut(&h, ':');
        let v = v.trim();
        match k.to_ascii_lowercase().as_str() {
            "host" => o.host = v.into(),
            "x-app" => o.token = v.into(),
            "user-agent" => o.agent = v.into(),
            "content-length" => size = v.parse().ok()?,
            "connection" => o.close = v.eq_ignore_ascii_case("close"),
            _ => {}
        }
    }
    if size > BODY_LIMIT {
        return None;
    }
    o.body = vec![0; size];
    r.read_exact(&mut o.body).ok()?;
    Some(o)
}

fn serve_one(a: &Arc<App>, s: TcpStream, host: &str, token: &str) {
    let _ = s.set_nodelay(true);
    let _ = s.set_read_timeout(Some(secs(120)));
    let Ok(mut w) = s.try_clone() else { return };
    let mut r = BufReader::new(s);
    while let Some(q) = read_req(&mut r) {
        // só a própria janela conhece o código; outros sites não conseguem usar
        let same = q.token.len() == token.len() && q.token.bytes().zip(token.bytes()).fold(0, |x, (a, b)| x | (a ^ b)) == 0;
        let o = if q.host != host || q.path.starts_with("/api/") && !same {
            plain(403, "negado")
        } else {
            // uma falha em um pedido não pode derrubar a janela
            std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| route(a, &q))).unwrap_or_else(|_| bad(500, "Algo falhou aqui dentro. Tente de novo."))
        };
        let head = format!(
            "HTTP/1.1 {} X\r\nContent-Type: {}\r\nContent-Length: {}\r\nContent-Security-Policy: {CSP}\r\nX-Content-Type-Options: nosniff\r\n{}\r\n",
            o.code,
            o.mime,
            o.body.len(),
            if o.cache { "Cache-Control: max-age=604800, immutable\r\n" } else { "" }
        );
        let mut b = head.into_bytes();
        b.extend_from_slice(&o.body);
        if w.write_all(&b).is_err() || q.close {
            break;
        }
    }
}

/// serve abre o servidor e devolve o endereço que a janela usa.
pub fn serve(a: &Arc<App>) -> std::io::Result<String> {
    let l = TcpListener::bind("127.0.0.1:0")?;
    let host = l.local_addr()?.to_string();
    let token = os::secret()?;
    let url = format!("http://{host}/#{token}");
    let a = a.clone();
    std::thread::spawn(move || {
        for s in l.incoming().flatten() {
            let (a, h, t) = (a.clone(), host.clone(), token.clone());
            std::thread::spawn(move || serve_one(&a, s, &h, &t));
        }
    });
    Ok(url)
}

fn read<'a, T: Deserialize<'a>>(q: &'a Req) -> Option<T> {
    (q.body.len() <= 1 << 20).then(|| serde_json::from_slice(&q.body).ok()).flatten()
}

fn route(a: &Arc<App>, q: &Req) -> Out {
    let arg = |k: &str| q.query.get(k).map(|s| s.as_str()).unwrap_or("");
    let wrong = || bad(400, "pedido inválido");
    match (q.method.as_str(), q.path.as_str()) {
        ("GET", "/api/state") => state(a, q),
        ("GET", "/api/static") => match &a.lock().st {
            Some(st) => {
                let flags: Map<String, Value> = FLAGS.iter().map(|(k, t, d)| (k.to_string(), json!({"Title": t, "Tip": d}))).collect();
                ok(&json!({"champs": st.list(), "items": st.items, "runes": st.runes, "flags": flags}))
            }
            None => bad(503, "carregando"),
        },
        ("POST", "/api/config") => config(a, q),
        ("POST", "/api/note") => {
            let Some(n) = read::<Note>(q).filter(|n| !n.key.is_empty() && n.key.len() <= 120) else { return wrong() };
            let mut s = a.lock();
            if n.text.trim().is_empty() {
                s.cfg.notes.remove(&n.key);
            } else {
                s.cfg.notes.insert(n.key, n.text);
            }
            a.save_config(&s).map_or_else(|_| bad(500, "Não consegui salvar a anotação."), |_| done())
        }
        ("POST", "/api/draft") => {
            let Some(d) = read::<DraftReq>(q).filter(|d| ["T", "J", "M", "B", "S"].contains(&d.role.as_str())) else { return wrong() };
            let s = a.lock();
            let Some(st) = &s.st else { return bad(503, "carregando") };
            ok(&suggest(st, &s.ag, &mine(&s.reports, "", false), &s.cfg.styles, &s.model, &d))
        }
        ("POST", "/api/build") => {
            let Some(b) = read::<Build>(q) else { return wrong() };
            let mut s = a.lock();
            let Some(st) = s.st.clone().filter(|st| st.champs.contains_key(&b.champ)) else { return bad(400, "campeão desconhecido") };
            if s.viewed.last() != Some(&b.champ) {
                s.viewed.push(b.champ.clone());
                if s.viewed.len() > 2 {
                    s.viewed.remove(0);
                }
            }
            ok(&build(&st, &s.ag, &mine(&s.reports, "", false), &b.champ, &b.role, &b.foes))
        }
        ("GET", "/api/matches") => {
            let s = a.lock();
            let rs = mine(&s.reports, arg("role"), arg("ranked") == "1");
            #[derive(Serialize)]
            struct Res<'a, A, B, C> {
                matches: &'a [&'a crate::report::Report],
                analysis: A,
                bench: B,
                weeks: C,
                pdl: &'a [crate::evolve::Lp],
            }
            ok(&Res { matches: &rs, analysis: analyze(&rs), bench: bench_tips(&s.ag, &rs), weeks: weeks(&rs, chrono::Local::now()), pdl: &s.lps })
        }
        ("GET", "/api/summary") => {
            let s = a.lock();
            let Some(r) = s.reports.get(arg("id")) else { return bad(404, "partida não encontrada") };
            let opp = s.st.as_ref().map(|st| st.name(&r.opp)).unwrap_or_else(|| r.opp.clone());
            ok(&json!({"match": r, "summary": summary(r, &mine(&s.reports, "", false), &s.cfg.goal, &s.lps, &opp)}))
        }
        ("POST", "/api/goal") => {
            let next = read::<Value>(q).is_some_and(|v| v["next"] == true);
            let mut s = a.lock();
            if next && !s.cfg.goal.id.is_empty() {
                s.swap_goal();
                let _ = a.save_config(&s);
            }
            ok(&json!({"goal": s.cfg.goal.view(&mine(&s.reports, "", false), "")}))
        }
        ("POST", "/api/seen") => {
            // a janela já abriu o que o aviso pedia
            let mut s = a.lock();
            s.fresh.clear();
            s.nav.clear();
            done()
        }
        ("GET", "/api/live") => ok(&live::view(&a.lock())),
        ("POST", "/api/live/now") => {
            // adianta a próxima consulta, no máximo uma a cada 5 segundos
            let s = a.lock();
            if let Some(c) = s.ctx.as_ref().filter(|_| now_ms() - s.live_at > 5000) {
                c.poke(Wake::Live);
            }
            done()
        }
        ("POST", "/api/detect") => match local::detect(a) {
            Ok(id) => ok(&json!({"riotId": id})),
            Err(e) => bad(404, e),
        },
        ("POST", "/api/print") => {
            let Some(v) = a.vision() else { return bad(503, "Ainda estou baixando a arte dos campeões. Tente de novo em um minuto.") };
            a.hold.store(now_s() + 360, Ordering::Relaxed); // guarda consultas para quando a partida abrir
            v.analyze(&q.body).map_or_else(|e| bad(422, &e), |r| ok(&r))
        }
        ("POST", "/api/rows") => {
            let Some(r) = read::<live::Rows>(q).filter(|r| r.allies.len() == 5 && r.foes.len() == 5) else { return wrong() };
            let s = a.lock();
            let Some(st) = &s.st else { return bad(503, "carregando") };
            live::rows(st, &s.ag, &s.cfg.riot_id, r).map_or_else(|| bad(422, NOT_FOUND), |v| ok(&v))
        }
        ("GET", "/api/changelog") => Out { body: CHANGELOG.into(), ..done() },
        ("POST", "/api/update/check") => {
            a.upd.check();
            ok(&a.upd.state())
        }
        ("POST", "/api/update/install") => a.upd.install(a).map_or_else(|e| bad(500, &(upper_first(&e) + ".")), |_| done()),
        ("POST", "/api/update/page") => os::open_url(RELEASES).map_or_else(|_| bad(500, "Não consegui abrir o navegador."), |_| done()),
        ("POST", "/api/portal") => os::open_url("https://developer.riotgames.com/").map_or_else(|_| bad(500, "Não consegui abrir. Acesse developer.riotgames.com no navegador."), |_| done()),
        ("POST", "/api/titlebar") => {
            if let Some(c) = read::<Value>(q).and_then(|v| v["color"].as_str().map(String::from)) {
                os::title_bar(&c);
            }
            done()
        }
        ("GET", p) if p.starts_with("/img/") => image(a, &p[5..]),
        ("GET", p) => {
            let f = if p == "/" { "app.html" } else { &p[1..] };
            match UI.iter().find(|x| x.0 == f) {
                Some((n, b)) => Out { code: 200, mime: mime(n), cache: false, body: b.to_vec() },
                None => plain(404, "não encontrado"),
            }
        }
        _ => plain(404, "não encontrado"),
    }
}

fn mime(f: &str) -> &'static str {
    match f.rsplit('.').next().unwrap_or("") {
        "html" => "text/html; charset=utf-8",
        "css" => "text/css; charset=utf-8",
        "js" => "text/javascript; charset=utf-8",
        "woff2" => "font/woff2",
        "png" => "image/png",
        "jpg" => "image/jpeg",
        "svg" => "image/svg+xml",
        "gz" => "application/gzip",
        _ => "application/octet-stream",
    }
}

#[derive(Deserialize, Default)]
#[serde(default)]
struct Note {
    key: String,
    text: String,
}
#[derive(Deserialize, Default)]
#[serde(default)]
struct Build {
    #[serde(deserialize_with = "txt")]
    champ: String,
    #[serde(deserialize_with = "txt")]
    role: String,
    #[serde(deserialize_with = "nz")]
    foes: ByRole,
}

fn state(a: &Arc<App>, q: &Req) -> Out {
    let boot = os::auto_start();
    let upd = a.upd.state();
    let s = a.lock();
    // usado só na publicação, para provar que a janela abriu e carregou
    if let Some(f) = std::env::var_os("LASTPICK_AUTOTESTE") {
        let v = json!({"janela": q.agent, "app": version(), "pronto": s.st.is_some() && s.can_read, "erro": s.st_err});
        let _ = std::fs::write(f, v.to_string());
    }
    let lg: Vec<Value> = s.leagues.iter().map(|l| json!({"queue": l.queue, "tier": l.tier, "rank": l.rank, "lp": l.lp, "wins": l.wins, "losses": l.losses})).collect();
    let c = &s.cfg;
    let id = if s.me.game_name.is_empty() { c.riot_id.clone() } else { format!("{}#{}", s.me.game_name, s.me.tag_line) };
    ok(&json!({
        "liveId": s.live.as_ref().map_or(0, |l| l.id), "canRead": s.can_read, "ready": s.st.is_some(), "staticError": s.st_err,
        "version": s.st.as_ref().map_or("", |x| &x.version), "hasKey": !s.key.is_empty(), "keyEnd": tail(&s.key), "keyBad": s.key_bad, "error": s.err,
        "riotId": id, "platform": c.platform, "tiers": c.tiers, "collect": c.collect, "styles": c.styles, "notes": c.notes, "ui": c.ui, "update": upd, "model": s.model,
        "leagues": lg, "games": s.reports.len(), "syncDone": s.sync.0, "syncTotal": s.sync.1, "eloGames": s.ag.games(), "app": version(),
        "sel": s.sel, "client": c.client, "clientSt": s.client_st, "noLive": c.no_live,
        "noTray": c.no_tray, "noNotify": c.no_notify, "boot": boot, "fresh": s.fresh, "nav": s.nav, "goal": c.goal.view(&mine(&s.reports, "", false), "")
    }))
}

#[derive(Deserialize, Default)]
#[serde(default, rename_all = "camelCase")]
struct ConfigReq {
    riot_id: Option<String>,
    platform: Option<String>,
    key: Option<String>,
    tiers: Option<Vec<String>>,
    collect: Option<bool>,
    styles: Option<ByRole>,
    no_live: Option<bool>,
    client: Option<bool>,
    no_tray: Option<bool>,
    no_notify: Option<bool>,
    boot: Option<bool>,
    forget_key: bool,
    ui: Option<BTreeMap<String, String>>,
}

fn good_key(k: &str) -> bool {
    k.strip_prefix("RGAPI-").is_some_and(|r| r.len() == 36 && r.bytes().all(|b| b.is_ascii_hexdigit() || b == b'-'))
}

fn config(a: &Arc<App>, q: &Req) -> Out {
    let Some(c) = read::<ConfigReq>(q) else { return bad(400, "pedido inválido") };
    // primeiro confere tudo, depois muda: um campo errado não deixa a metade salva
    let id = c.riot_id.map(|s| s.trim().to_string());
    if let Some(id) = id.as_ref().filter(|s| !s.is_empty()) {
        let (n, t, two) = cut(id, '#');
        if !two || n.trim().is_empty() || t.trim().is_empty() {
            return bad(400, "Escreva o Riot ID com a tag, por exemplo Krul#BR1.");
        }
    }
    let key = c.key.map(|s| s.trim().to_string());
    if key.as_ref().is_some_and(|k| !good_key(k)) {
        return bad(400, "Essa chave não parece completa. Ela começa com RGAPI- e tem 42 caracteres.");
    }
    if c.platform.as_ref().is_some_and(|p| region(p).is_none()) {
        return bad(400, "Servidor desconhecido.");
    }
    if let Some(t) = &c.tiers {
        if t.is_empty() {
            return bad(400, "Escolha pelo menos um elo.");
        }
        if t.iter().any(|t| !["IRON", "BRONZE", "SILVER", "GOLD", "PLATINUM", "EMERALD", "DIAMOND"].contains(&t.as_str())) {
            return bad(400, "Elo desconhecido.");
        }
    }
    let enc = match key.as_ref().map(|k| os::protect(k)) {
        Some(None) => return bad(400, "O Windows não conseguiu proteger a chave, então ela não foi salva."),
        x => x.flatten(),
    };
    if let Some(Err(e)) = c.boot.map(os::set_auto_start) {
        return bad(400, &format!("O Windows não deixou mudar isso: {e}"));
    }
    let mut s = a.lock();
    let mut again = false;
    fn put<T: PartialEq>(to: &mut T, v: Option<T>) -> bool {
        match v {
            Some(v) if v != *to => {
                *to = v;
                true
            }
            _ => false,
        }
    }
    if let (Some(k), Some(e)) = (key, enc) {
        (s.key, s.cfg.key_enc, again) = (k, e, true);
    }
    if c.forget_key {
        (s.key, s.cfg.key_enc, again) = (String::new(), String::new(), true);
    }
    if put(&mut s.cfg.riot_id, id) {
        (s.cfg.auto_id, again) = (false, true);
    }
    again |= put(&mut s.cfg.platform, c.platform);
    again |= put(&mut s.cfg.tiers, c.tiers);
    again |= put(&mut s.cfg.collect, c.collect);
    put(&mut s.cfg.no_live, c.no_live);
    put(&mut s.cfg.client, c.client);
    put(&mut s.cfg.no_tray, c.no_tray);
    put(&mut s.cfg.no_notify, c.no_notify);
    put(&mut s.cfg.styles, c.styles);
    for (k, v) in c.ui.into_iter().flatten() {
        if k.len() < 20 && v.len() < 40 && (s.cfg.ui.len() < 20 || s.cfg.ui.contains_key(&k)) {
            s.cfg.ui.insert(k, v);
        }
    }
    if let Err(e) = a.save_config(&s) {
        return bad(500, &format!("Não consegui salvar os ajustes: {e}"));
    }
    drop(s);
    if again {
        a.restart();
    }
    done()
}

/* ---------- imagens ---------- */

fn base(p: &str) -> &str {
    p.rsplit('/').next().unwrap_or("")
}

/// img_url diz de onde vem cada ícone. Tudo do Data Dragon da Riot, menos rotas e elos,
/// que ele não oferece e vêm do CommunityDragon.
fn img_url(ver: &str, kind: &str, p: &str) -> Option<String> {
    let cd = || match test_base() {
        Some(t) => format!("{t}/cdragon/"),
        None => "https://raw.communitydragon.org/latest/plugins/rcp-fe-lol-static-assets/global/default/".into(),
    };
    let dd = dd_base();
    Some(match kind {
        "champion" | "item" | "spell" => format!("{dd}/cdn/{ver}/img/{kind}/{}", base(p)),
        "art" => format!("{dd}/cdn/img/champion/centered/{}", base(p)),
        "rune" => format!("{dd}/cdn/img/{p}"),
        "pos" => format!("{}svg/position-{}", cd(), base(p)),
        "tier" => format!("{}images/ranked-mini-crests/{}", cd(), base(p)),
        _ => return None,
    })
}

/// image_file é onde o ícone fica guardado e de onde ele vem.
fn image_file(a: &App, ver: &str, kind: &str, p: &str) -> Option<(PathBuf, String)> {
    let clean = p.bytes().all(|b| b.is_ascii_alphanumeric() || b"_./-".contains(&b)) && [".png", ".svg", ".jpg"].iter().any(|e| p.ends_with(e)) && !p.contains("..");
    let u = img_url(ver, kind, p).filter(|_| clean)?;
    // a arte quase nunca muda: não baixa de novo a cada patch
    let d = if kind == "art" { a.dir.join("arte") } else { a.dir.join("img").join(ver).join(kind) };
    Some((d.join(safe_name(p)), u))
}

fn load_image(a: &App, ver: &str, kind: &str, p: &str) -> Option<Vec<u8>> {
    let cached = |f: &Path| std::fs::read(f).ok().filter(|b| !b.is_empty());
    if kind == "thumb" {
        // a arte reduzida: a tela usa muitas ao mesmo tempo
        let f = a.dir.join("arte").join(format!("p-{}", safe_name(p)));
        return cached(&f).or_else(|| {
            let b = load_image(a, ver, "art", p)?;
            let Some(s) = smaller(&b, 480) else { return Some(b) };
            let _ = write_atomic(&f, &s);
            Some(s)
        });
    }
    let (f, u) = image_file(a, ver, kind, p)?;
    cached(&f).or_else(|| {
        let b = fetch(&u).ok()?;
        let _ = write_atomic(&f, &b);
        Some(b)
    })
}

fn image(a: &App, p: &str) -> Out {
    let (kind, p, _) = cut(p, '/');
    let ver = a.lock().st.as_ref().map(|s| s.version.clone());
    match ver.and_then(|v| load_image(a, &v, kind, p)) {
        Some(body) => Out { code: 200, mime: mime(p), cache: true, body },
        None => plain(404, "não encontrado"),
    }
}

/// preload baixa os ícones do patch uma vez, para aparecerem na hora e sem internet, e
/// prepara o reconhecimento de print.
pub fn preload(a: &Arc<App>, st: &Static) {
    os::quiet_thread();
    let mark = a.dir.join("img").join(&st.version).join("completo");
    let ready = Vision::is_from(&a.vision_file(), &st.version);
    a.lock().can_read = ready;
    if ready && mark.exists() {
        return;
    }
    let mut jobs: Vec<(&str, String)> = Vec::new();
    jobs.extend(["top", "jungle", "middle", "bottom", "utility"].map(|r| ("pos", format!("{r}-light.svg"))));
    jobs.extend(["iron", "bronze", "silver", "gold", "platinum", "emerald", "diamond", "master", "grandmaster", "challenger"].map(|t| ("tier", format!("{t}.svg"))));
    jobs.extend(st.list().iter().map(|c| ("champion", format!("{}.png", c.alias))));
    for s in &st.runes {
        jobs.push(("rune", s.icon.clone()));
        jobs.extend(s.slots.iter().flatten().map(|r| ("rune", r.icon.clone())));
    }
    jobs.extend(["AdaptiveForce", "AttackSpeed", "CDRScaling", "MovementSpeed", "HealthPlus", "HealthScaling", "Tenacity"].map(|n| ("rune", format!("perk-images/StatMods/StatMods{n}Icon.png"))));
    jobs.extend(["Boost", "Exhaust", "Flash", "Haste", "Heal", "Smite", "Teleport", "Dot", "Barrier"].map(|n| ("spell", format!("Summoner{n}.png"))));
    jobs.extend(st.items.keys().filter(|id| **id < 10000 && st.keep_item(**id)).map(|id| ("item", format!("{id}.png"))));
    jobs.extend(st.list().iter().map(|c| ("art", format!("{}_0.jpg", c.alias))));
    // o que cada um deu: já tinha, baixou agora, não existe no servidor ou falhou
    #[derive(PartialEq, Clone, Copy)]
    enum Got {
        Had,
        New,
        Gone,
        Fail,
    }
    let got = par(jobs.len(), 6, |i| {
        os::quiet_thread();
        let Some((f, u)) = image_file(a, &st.version, jobs[i].0, &jobs[i].1) else { return Got::Gone };
        if std::fs::metadata(&f).is_ok_and(|m| m.len() > 0) {
            return Got::Had;
        }
        for t in 1..=3 {
            match fetch(&u) {
                Ok(b) if write_atomic(&f, &b).is_ok() => return Got::New,
                Err(e) if e.contains(" 403") || e.contains(" 404") => return Got::Gone,
                _ => std::thread::sleep(secs(t)),
            }
        }
        Got::Fail
    });
    let mark = || {
        if !got.contains(&Got::Fail) {
            let _ = write_atomic(&mark, b""); // da próxima vez não precisa conferir nada
        }
    };
    // com as artes de sempre, a leitura de print que já está pronta continua valendo
    if ready && !got.iter().zip(&jobs).any(|(g, j)| *g == Got::New && j.0 == "art") {
        return mark();
    }
    let (mut art, mut ic) = (BTreeMap::new(), BTreeMap::new());
    for (k, c) in &st.champs {
        let f = format!("{}_0.jpg", c.alias);
        if let Some(b) = load_image(a, &st.version, "art", &f) {
            art.insert(k.clone(), b);
            load_image(a, &st.version, "thumb", &f);
            ic.insert(k.clone(), load_image(a, &st.version, "champion", &format!("{}.png", c.alias)).unwrap_or_default());
        }
    }
    if !art.is_empty() {
        let b = Vision::new(&art, &ic).save(&st.version);
        let ok = write_atomic(&a.vision_file(), &b).is_ok();
        a.lock().can_read = ok;
        if ok {
            mark();
        }
    }
    // ícones de patches passados
    for e in std::fs::read_dir(a.dir.join("img")).into_iter().flatten().flatten() {
        if e.file_name().to_string_lossy() != st.version {
            let _ = std::fs::remove_dir_all(e.path());
        }
    }
}

/// nav pede para a janela abrir em um lugar. Vazio só traz ela para a frente.
#[cfg_attr(not(windows), allow(dead_code))]
pub fn nav(s: &mut State, to: &str) {
    if !to.is_empty() {
        s.nav = to.into();
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn formato_da_chave() {
        assert!(good_key("RGAPI-11111111-1111-1111-1111-111111111111"));
        assert!(!good_key("RGAPI-1111") && !good_key("11111111-1111-1111-1111-111111111111") && !good_key("RGAPI-11111111-1111-1111-1111-11111111111z"));
    }

    #[test]
    fn so_a_propria_janela_entra() {
        let d = crate::app::tests::temp("porta");
        let a = App::new(&d, None);
        let url = serve(&a).unwrap();
        let (base, tok, _) = cut(&url, '#');
        let get = |path: &str, tok: &str, host: Option<&str>| {
            let mut q = ureq::get(format!("{base}{path}")).config().http_status_as_error(false).build().header("X-App", tok);
            if let Some(h) = host {
                q = q.header("Host", h);
            }
            q.call().unwrap().status().as_u16()
        };
        assert_eq!(get("api/state", tok, None), 200);
        assert_eq!(get("api/state", "errado", None), 403);
        assert_eq!(get("api/state", tok, Some("site.com")), 403);
        assert_eq!(get("", "", None), 200);
        assert_eq!(get("ocr/worker.min.js", "", None), 200);
        assert_eq!(get("../Cargo.toml", "", None), 404);
        assert_eq!(get("img/champion/..%2F..%2Fconfig.json", "", None), 404);
        let _ = std::fs::remove_dir_all(d);
    }

    #[test]
    fn endereco_com_acento() {
        assert_eq!(unesc("resumo%3ABR1_1+a%C3%A7%"), "resumo:BR1_1 aç%");
    }
}
