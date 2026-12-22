'use strict';
const TOK = location.hash.slice(1);
const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
const ROLES = [['T', 'Topo'], ['J', 'Selva'], ['M', 'Meio'], ['B', 'Atirador'], ['S', 'Suporte']];
const PF = {T: 'top', J: 'jungle', M: 'middle', B: 'bottom', S: 'utility'};
const STAT = {5008: 'AdaptiveForce', 5005: 'AttackSpeed', 5007: 'CDRScaling', 5010: 'MovementSpeed', 5001: 'HealthPlus', 5011: 'HealthScaling', 5013: 'Tenacity'};
const SHROWS = [[5008, 5005, 5007], [5008, 5010, 5001], [5011, 5013, 5001]];
const RN = Object.fromEntries(ROLES);
const SPELL = {1: ['SummonerBoost', 'Purificar'], 3: ['SummonerExhaust', 'Exaustão'], 4: ['SummonerFlash', 'Flash'], 6: ['SummonerHaste', 'Fantasma'], 7: ['SummonerHeal', 'Curar'], 11: ['SummonerSmite', 'Golpear'], 12: ['SummonerTeleport', 'Teleporte'], 14: ['SummonerDot', 'Incendiar'], 21: ['SummonerBarrier', 'Barreira']};
const SHARD = {5008: 'Força Adaptativa', 5005: 'Velocidade de Ataque', 5007: 'Aceleração de Habilidade', 5010: 'Velocidade de Movimento', 5001: 'Vida por nível', 5011: 'Vida', 5013: 'Tenacidade e Resistência à Lentidão'};
const QUEUE = {420: 'Solo/duo', 440: 'Flex', 400: 'Normal', 430: 'Normal', 480: 'Rápida', 490: 'Rápida'};
const TIER = {IRON: 'Ferro', BRONZE: 'Bronze', SILVER: 'Prata', GOLD: 'Ouro', PLATINUM: 'Platina', EMERALD: 'Esmeralda', DIAMOND: 'Diamante', MASTER: 'Mestre', GRANDMASTER: 'Grão-Mestre', CHALLENGER: 'Desafiante'};
const NICK = {gp: 'gangplank', mf: 'missfortune', tf: 'twistedfate', j4: 'jarvaniv', asol: 'aurelionsol', wu: 'monkeyking', wukong: 'monkeyking', yi: 'masteryi', mundo: 'drmundo', tk: 'tahmkench', cait: 'caitlyn', cass: 'cassiopeia', kata: 'katarina', morde: 'mordekaiser', lb: 'leblanc', ww: 'warwick', vlad: 'vladimir', heca: 'hecarim', noc: 'nocturne', trynda: 'tryndamere', sera: 'seraphine', fiddle: 'fiddlesticks', blitz: 'blitzcrank', naut: 'nautilus', ali: 'alistar', ez: 'ezreal', kog: 'kogmaw', trist: 'tristana', ksante: 'ksante', malz: 'malzahar', renata: 'renata', aurelion: 'aurelionsol', lee: 'leesin', xin: 'xinzhao', reksai: 'reksai', eve: 'evelynn', liss: 'lissandra', ori: 'orianna', zil: 'zilean', voli: 'volibear', panth: 'pantheon', sej: 'sejuani', raka: 'soraka'};
let S = {}, D = null, C = {}, tab = 'draft';
const norm = s => s.normalize('NFD').replace(/[^\w]/g, '').toLowerCase();
const num = (x, d = 1) => Number(x).toLocaleString('pt-BR', {minimumFractionDigits: d, maximumFractionDigits: d});
const int = x => Math.round(x).toLocaleString('pt-BR');
const pc = (w, n) => n ? Math.round(100 * w / n) + '%' : '';
const mmss = s => Math.floor(s / 60) + ':' + String(Math.round(s % 60)).padStart(2, '0');
const pl = (n, a, b) => int(n) + ' ' + (n === 1 ? a : b);

async function api(path, body) {
  const r = await fetch('/api/' + path, {method: body ? 'POST' : 'GET', headers: {'X-App': TOK, 'Content-Type': 'application/json'}, body: body && JSON.stringify(body)});
  const j = await r.json();
  if (!r.ok) throw new Error(j.error || 'Falhou');
  return j;
}
let tt; function toast(m) { const t = $('#toast'); t.textContent = m; t.classList.add('on'); clearTimeout(tt); tt = setTimeout(() => t.classList.remove('on'), 3200); }
async function copy(text, ok) {
  try { await navigator.clipboard.writeText(text); } catch {
    const a = document.createElement('textarea'); a.value = text; document.body.append(a); a.select(); const done = document.execCommand('copy'); a.remove();
    if (!done) { toast('O Windows não deixou copiar. Tente de novo.'); return; }
  }
  toast(ok);
}
const art = k => C[k] ? `/img/art/${C[k].alias}_0.jpg` : '';
const bgArt = k => k && C[k] ? `background-image:url(${art(k)})` : '';
const CONF = ['muito baixa', 'baixa', 'média', 'alta'];
const cf = c => c < 0 ? '' : `<span class="cf" data-c="${c}" role="img" aria-label="confiança ${CONF[c]}" title="Confiança ${CONF[c]}, pela quantidade de partidas"><i></i><i></i><i></i></span>`;
const p1 = x => num(x * 100, 1) + '%';
let bgNow = ''; function backdrop(k) { const u = k ? art(k) : ''; if (u !== bgNow) { bgNow = u; $('#bg').style.backgroundImage = u ? `url(${u})` : ''; } }
const nm = k => C[k]?.name || k;
const img = u => `<img src="${esc(u)}" alt="" loading="lazy">`;
const pic = (k, cls = '') => `<span class="pic ${cls}" title="${esc(nm(k))}">${esc(nm(k).slice(0, 2))}${C[k] ? img(`/img/champion/${C[k].alias}.png`) : ''}</span>`;
const rolePic = r => `<img class="rp" src="/img/pos/${PF[r]}-light.svg" alt="">`;
const tierPic = t => TIER[t] ? `<img class="tp" src="/img/tier/${t.toLowerCase()}.svg" alt="">` : '';
const spells = key => key.split(',').map(i => `<span class="pic s flat" title="${SPELL[i]?.[1] || ''}">${SPELL[i] ? img(`/img/spell/${SPELL[i][0]}.png`) : ''}</span>`).join('');
const itemPic = (id, cls = '') => `<span class="pic flat ${cls}" title="${esc(D.items[id]?.name || '')}">${img(`/img/item/${id}.png`)}</span>`;
document.addEventListener('error', e => { if (e.target.tagName === 'IMG') e.target.remove(); }, true);

/* busca de campeão, compartilhada pelo draft e pela build */
function search(box, onPick) {
  const inp = $('input', box), drop = $('.drop', box); let list = [], at = 0;
  const draw = () => {
    drop.hidden = !list.length;
    drop.innerHTML = list.map((c, i) => `<button type="button" tabindex="-1" aria-selected="${i === at}" data-k="${c.key}">${pic(c.key, 's')}${esc(c.name)}</button>`).join('');
  };
  const pick = k => { inp.value = ''; list = []; draw(); onPick(k); };
  inp.oninput = () => {
    const q = norm(inp.value); at = 0;
    list = !q ? [] : D.champs.map(c => { const n = norm(c.name); return [NICK[q] === c.key || n === q ? 0 : n.startsWith(q) || c.key.startsWith(q) ? 1 : n.includes(q) ? 2 : 9, c]; })
      .filter(x => x[0] < 9).sort((a, b) => a[0] - b[0]).slice(0, 6).map(x => x[1]);
    draw();
  };
  inp.onkeydown = e => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); if (list.length) { at = (at + (e.key === 'ArrowDown' ? 1 : list.length - 1)) % list.length; draw(); } }
    else if (e.key === 'Enter' && list[at]) { e.preventDefault(); pick(list[at].key); }
    else if (e.key === 'Escape') { inp.value = ''; list = []; draw(); }
  };
  inp.onblur = () => setTimeout(() => { drop.hidden = true; }, 150);
  drop.onmousedown = e => { const b = e.target.closest('button'); if (b) { e.preventDefault(); pick(b.dataset.k); } };
}

/* ---------- draft ---------- */
let F = {role: 'T', allies: {}, foes: {}, bans: []}, sel = ['foes', 'T'], dres = null;
const keep = (k, v) => { S.ui = {...S.ui, [k]: v}; api('config', {ui: {[k]: v}}).catch(() => {}); };
let rows = null; // última leitura de print: linhas de cima para baixo
function drawDraft() {
  gridKey = '';
  $('#draft').innerHTML = `<div class="teams">
   <div class="ally"><h2>Seu time</h2><div id="sa"></div><div class="side" id="bansug"></div></div>
   <div><div class="top"><button class="shot" id="shot"><span><b>Ler print da seleção</b><span>Alt+PrtSc no LoL, depois cole aqui</span></span><kbd>Ctrl+V</kbd></button>
      <div class="find"><input id="q" autocomplete="off" spellcheck="false"><button class="btn" id="tb">Banir</button><button class="btn" id="clr">Limpar</button><div class="drop" hidden></div></div></div>
     <div class="roles"><span class="dim">Sua rota</span>${ROLES.map(([r, n]) => `<button data-role="${r}" aria-pressed="${r === F.role}">${rolePic(r)}${n}</button>`).join('')}</div>
     <div id="ask"></div><div class="bans" id="bans"></div><div id="grid"></div><div id="picks"></div></div>
   <div class="foe"><h2 style="text-align:right">Time inimigo</h2><div id="sf"></div><div class="side" id="notes"></div></div></div>`;
  const place = k => {
    for (const t of ['allies', 'foes']) for (const r in F[t]) if (F[t][r] === k) delete F[t][r];
    F.bans = F.bans.filter(b => b !== k);
    if (sel[0] === 'bans') { if (F.bans.length < 10) F.bans.push(k); }
    else {
      F[sel[0]][sel[1]] = k;
      const order = [...ROLES.map(r => ['foes', r[0]]), ...ROLES.map(r => ['allies', r[0]])], i = order.findIndex(o => o[0] === sel[0] && o[1] === sel[1]);
      sel = order.slice(i + 1).concat(order.slice(0, i + 1)).find(o => !F[o[0]][o[1]] && !(o[0] === 'allies' && o[1] === F.role)) || sel;
    }
    refreshDraft(); $('#q').focus();
  };
  search($('.find', $('#draft')), place);
  $('#draft').onclick = e => {
    const b = e.target.closest('button'); if (!b) return;
    if (b.id === 'shot') { fromClipboard(); return; }
    if (b.dataset.go) { go(b.dataset.go); return; }
    if (b.dataset.iam) { iAm(+b.dataset.iam); return; }
    if (b.dataset.role) { F.role = b.dataset.role; keep('role', F.role); $$('.roles button', $('#draft')).forEach(x => x.setAttribute('aria-pressed', x === b)); refreshDraft(); }
    else if (b.dataset.slot) {
      const [t, r] = b.dataset.slot.split(':');
      if (sel[0] === t && sel[1] === r && F[t][r]) { delete F[t][r]; refreshDraft(); }
      sel = [t, r]; slots(); $('#q').focus();
    } else if (b.dataset.put) place(b.dataset.put);
    else if (b.id === 'gt') { gridOn = !gridOn; keep('grid', gridOn ? '1' : '0'); slots(); }
    else if (b.id === 'ga') { gridAll = !gridAll; slots(); }
    else if (b.id === 'tb') { sel = sel[0] === 'bans' ? ['foes', F.role] : ['bans', '']; slots(); $('#q').focus(); }
    else if (b.id === 'clr') { F.allies = {}; F.foes = {}; F.bans = []; rows = null; sel = ['foes', F.role]; refreshDraft(); }
    else if (b.dataset.unban) { F.bans = F.bans.filter(x => x !== b.dataset.unban); refreshDraft(); }
    else if (b.dataset.pick) { F.allies[F.role] = b.dataset.pick; refreshDraft(); toast(nm(b.dataset.pick) + ' anotado no seu time'); }
    else if (b.dataset.runes) { B = {champ: b.dataset.runes, role: F.role}; go('build'); }
  };
  refreshDraft();
}
function slots() {
  for (const [t, el] of [['allies', '#sa'], ['foes', '#sf']]) $(el).innerHTML = ROLES.map(([r, n]) => {
    const k = F[t][r], on = sel[0] === t && sel[1] === r;
    return `<button class="slot ${t === 'allies' && r === F.role ? 'me' : ''} ${k ? '' : 'no'}" style="${bgArt(k)}" data-slot="${t}:${r}" aria-pressed="${on}" title="${k && on ? 'Clique para tirar' : ''}"><span><b>${k ? esc(nm(k)) : n}</b><small>${rolePic(r)}${k ? n : t === 'allies' && r === F.role ? 'você' : 'vazio'}${k && t === 'allies' && r === F.role ? ' (você)' : ''}</small></span></button>`;
  }).join('');
  $('#tb').setAttribute('aria-pressed', sel[0] === 'bans'); $('#tb').classList.toggle('main', sel[0] === 'bans');
  $('#q').placeholder = sel[0] === 'bans' ? 'Campeão banido' : `${RN[sel[1]]} ${sel[0] === 'foes' ? 'inimigo' : 'do seu time'}: digite e tecle Enter`;
  $('#ask').innerHTML = rows && rows.me < 0 ? `<div class="ask"><b>Qual destes é você?</b><div>${rows.allyRows.map((k, i) => `<button class="btn" data-iam="${i}">${k ? pic(k, 's') : `<span class="pic s">${i + 1}</span>`}${k ? esc(nm(k)) : `${i + 1}ª linha`}</button>`).join('')}</div></div>` : '';
  drawGrid();
  $('#bans').innerHTML = F.bans.length ? '<span class="dim">Banidos</span>' + F.bans.map(k => `<button class="pic s" data-unban="${k}" title="Tirar ${esc(nm(k))}">${esc(nm(k).slice(0, 2))}${img(`/img/champion/${C[k].alias}.png`)}</button>`).join('') : '';
}
let gridOn = true, gridAll = false, gridKey = '';
function drawGrid() {
  const used = new Set([...Object.values(F.allies), ...Object.values(F.foes), ...F.bans]), role = sel[0] === 'bans' ? '' : sel[1];
  const view = [role, gridAll, gridOn].join('|'), key = view + '|' + [...used], el = $('#grid');
  if (key === gridKey && el.firstChild) return;
  const y = gridKey.startsWith(view + '|') ? $('.grid', el)?.scrollTop || 0 : 0; gridKey = key;
  const list = D.champs.filter(c => gridAll || !role || c.pos.includes(role));
  el.innerHTML = `<div class="gh"><button class="link" id="gt" aria-expanded="${gridOn}">${gridOn ? 'Esconder campeões' : 'Mostrar campeões'}</button>${gridOn && role ? `<button class="link" id="ga">${gridAll ? `Só os de ${RN[role].toLowerCase()}` : 'Ver todos'}</button>` : ''}</div>` +
    (gridOn ? `<div class="grid">${list.map(c => `<button data-put="${c.key}" title="${esc(c.name)}" aria-label="${esc(c.name)}" ${used.has(c.key) ? 'disabled' : ''}>${pic(c.key)}</button>`).join('')}</div>` : '');
  if (gridOn) $('.grid', el).scrollTop = y;
}
let dn = 0;
async function refreshDraft() {
  slots(); const my = ++dn;
  try { dres = await api('draft', F); } catch (e) { toast(e.message); return; }
  if (my !== dn || tab !== 'draft') return;
  const mine = F.allies[F.role];
  backdrop(mine || F.foes[F.role] || dres.picks[0]?.champ);
  $('#picks').innerHTML = `<h2>Opções para ${({T: 'o topo', J: 'a selva', M: 'o meio', B: 'atirador', S: 'suporte'})[F.role]}</h2>` +
    (mine ? `<p class="note">Você marcou ${esc(nm(mine))}. <button class="link" data-runes="${mine}">Ver runas e build</button></p>` : '') +
    (S.eloGames < 300 ? `<p class="dim">${S.hasKey ? `Ainda juntando partidas do seu elo (${int(S.eloGames)} de 300). Por enquanto, ` : 'Sem a chave da Riot, '}as sugestões usam a composição, o seu estilo e o que você já jogou.</p>` : '') +
    (S.model?.learned ? `<p class="dim">Pesos aprendidos com ${int(S.model.games)} partidas do seu elo. Em ${int(S.model.testN)} que ficaram de fora, o draft sozinho apontou o vencedor em ${p1(S.model.acc)} (± ${num(S.model.margin * 100)}). <button class="link" data-go="cfg">Ver o que pesa</button></p>` : '') +
    `<ul class="picks">${dres.picks.slice(0, 8).map(p => `<li class="pk"><div class="art" style="${bgArt(p.champ)}"><b>${esc(nm(p.champ))}</b></div><ul class="why">${p.reasons.filter(r => p.n < 30 || !r.text.includes("de vitória no seu elo em")).slice(0, 4).map(r => `<li class="${r.text.startsWith('Equilibrado') ? 'eq' : r.pts < 0 ? 'neg' : ''}">${esc(r.text)}${cf(r.conf)}</li>`).join('') || '<li>Joga bem nesta rota</li>'}</ul>
      <div class="num"><div>${p.n >= 30 ? `<strong>${p1(p.wr)}</strong>± ${num(p.margin * 100)} em ${int(p.n)} jogos${cf(p.conf)}` : p.n ? `Só ${pl(p.n, 'jogo', 'jogos')} no elo` : p.myN ? `<strong>${p.myW} de ${p.myN}</strong>vitórias suas` : 'Sem partidas ainda'}</div><div><button class="btn" data-pick="${p.champ}">Marcar</button><button class="btn" data-runes="${p.champ}">Runas</button></div></div></li>`).join('')}</ul>`;
  $('#bansug').innerHTML = dres.bans.length ? `<h3>Banimentos a considerar</h3><ul>${dres.bans.map(b => `<li>${pic(b.champ, 's')}<span><b>${esc(nm(b.champ))}</b>${esc(b.text)}</span></li>`).join('')}</ul>` : '';
  const opp = F.foes[F.role], note = opp && S.notes?.['vs:' + opp];
  $('#notes').innerHTML = (dres.notes.length ? '<h3>Composição</h3>' + dres.notes.map(n => `<p class="note">${esc(n)}</p>`).join('') : '') +
    (opp ? `<h3 style="margin-top:16px">Sua nota contra ${esc(nm(opp))}</h3><textarea id="vs" placeholder="Ex.: respeitar o nível 2">${esc(note)}</textarea>` : '');
  if (opp) $('#vs').onchange = e => saveNote('vs:' + opp, e.target.value);
}
async function saveNote(key, text) { try { await api('note', {key, text}); S.notes = {...S.notes, [key]: text}; toast('Nota salva'); } catch (e) { toast(e.message); } }

/* ---------- leitura de print ---------- */
let ocrW = null, reading = false;
async function ocr() {
  if (!ocrW) ocrW = Tesseract.createWorker('por', 1, {workerPath: '/ocr/worker.min.js', corePath: '/ocr/tesseract-core-simd-lstm.wasm.js', langPath: location.origin + '/ocr', workerBlobURL: false, cacheMethod: 'none', gzip: true});
  return ocrW;
}
async function rowTexts(bmp, c) {
  const w = await ocr(); await w.setParameters({tessedit_pageseg_mode: '6'});
  const read = async (x0, x1) => {
    const out = [];
    for (let i = 0; i < 5; i++) {
      const cv = document.createElement('canvas'), sx = c.x + x0 * c.w, sw = (x1 - x0) * c.w, sy = c.y + (.105 + .0634 * i - .0175) * c.w, sh = .035 * c.w, k = Math.max(1, 96 / sh);
      cv.width = sw * k; cv.height = sh * k; const g = cv.getContext('2d', {willReadFrequently: true}); g.imageSmoothingQuality = 'high'; g.drawImage(bmp, sx, sy, sw, sh, 0, 0, cv.width, cv.height);
      const d = g.getImageData(0, 0, cv.width, cv.height), a = d.data; let lo = 255, hi = 0; const L = new Uint8Array(a.length / 4);
      for (let p = 0; p < L.length; p++) { const v = Math.max(a[p * 4], a[p * 4 + 1], a[p * 4 + 2]); L[p] = v; if (v < lo) lo = v; if (v > hi) hi = v; }
      if (hi - lo < 40) { out.push([]); continue; }
      for (let p = 0; p < L.length; p++) a[p * 4] = a[p * 4 + 1] = a[p * 4 + 2] = 255 - 255 * (L[p] - lo) / (hi - lo);
      g.putImageData(d, 0, 0);
      const t = (await w.recognize(cv)).data.text; out.push(t.split('\n').map(s => s.trim()).filter(Boolean).slice(0, 4));
    }
    return out;
  };
  return {ally: await read(.0935, .235), foe: await read(.765, .934)};
}
async function readShot(blob) {
  if (reading || !D) return; reading = true;
  if (tab !== 'draft') go('draft');
  const b = $('#shot'), t = $('b', b); b.setAttribute('aria-busy', 'true'); t.textContent = 'Lendo o print...';
  try {
    const r = await fetch('/api/print', {method: 'POST', headers: {'X-App': TOK}, body: blob}), j = await r.json();
    if (!r.ok) throw new Error(j.error);
    let tx = {ally: [], foe: []}; try { tx = await rowTexts(await createImageBitmap(blob), j.client); } catch (e) { console.warn(e); }
    rows = await api('rows', {allies: j.allies, foes: j.foes, allyText: tx.ally, foeText: tx.foe});
    F.allies = rows.allies; F.foes = rows.foes; if (j.bans?.length) F.bans = j.bans.filter(k => ![...Object.values(F.allies), ...Object.values(F.foes)].includes(k));
    if (rows.me >= 0) setRole(rows.rowRoles[rows.me]);
    sel = ['foes', F.role];
    const n = Object.keys(F.allies).length + Object.keys(F.foes).length;
    toast(`Li ${pl(n, 'campeão', 'campeões')}${F.bans.length ? ` e ${pl(F.bans.length, 'banimento', 'banimentos')}` : ''}${rows.me >= 0 ? `. Sua rota: ${RN[F.role].toLowerCase()}` : ''}. Confira antes de usar.`);
  } catch (e) { toast(e.message || 'Não consegui ler esse print.'); }
  reading = false; b.removeAttribute('aria-busy'); t.textContent = 'Ler print da seleção';
  if (tab === 'draft') refreshDraft();
}
function setRole(r) { F.role = r; keep('role', r); $$('.roles button', $('#draft')).forEach(x => x.setAttribute('aria-pressed', x.dataset.role === r)); }
function iAm(i) { setRole(rows.rowRoles[i]); rows.me = i; refreshDraft(); }
async function fromClipboard() {
  try { for (const it of await navigator.clipboard.read()) { const ty = it.types.find(t => t.startsWith('image/')); if (ty) return readShot(await it.getType(ty)); } toast('Não há print copiado. Na janela do LoL, aperte Alt+PrtSc e volte aqui.'); }
  catch { toast('Aperte Ctrl+V para colar o print aqui.'); }
}
addEventListener('paste', e => { const f = [...e.clipboardData.files].find(f => f.type.startsWith('image/')); if (f) { e.preventDefault(); readShot(f); } });
addEventListener('dragover', e => { e.preventDefault(); document.body.classList.add('drag'); });
addEventListener('dragleave', e => { if (!e.relatedTarget) document.body.classList.remove('drag'); });
addEventListener('drop', e => { e.preventDefault(); document.body.classList.remove('drag'); const f = [...e.dataTransfer.files].find(f => f.type.startsWith('image/')); if (f) readShot(f); });

/* ---------- partida ---------- */
const kk = n => n >= 1e6 ? num(n / 1e6) + ' mi' : n >= 1000 ? int(n / 1000) + ' mil' : int(n);
function livePlayer(p, right) {
  if (!p) return '<div class="lp"></div>';
  const n = p.w + p.l, on = p.recent.filter(x => x.champ === p.champ), rw = p.recent.filter(x => x.win).length;
  const info = p.hidden ? '<div class="rk"><span>Joga com o nome oculto.<br>Dados não disponíveis.</span></div>' :
    `<div class="rk">${tierPic(p.tier)}<span><b>${p.tier ? `${TIER[p.tier] || p.tier} ${['MASTER', 'GRANDMASTER', 'CHALLENGER'].includes(p.tier) ? '' : p.rank}` : p.loaded ? 'Sem elo' : 'Buscando'}</b>${n ? `<br>${pc(p.w, n)} de vitória em ${int(n)} jogos${cf(n >= 600 ? 3 : n >= 150 ? 2 : n >= 38 ? 1 : 0)}` : ''}<br>${p.mastery ? `${kk(p.mastery)} de maestria` : p.loaded ? 'Primeiros jogos com ele' : ''}${on.length ? `<br>Com ele em ${on.length} dos últimos ${p.recent.length}` : ''}</span></div>`;
  return `<div class="lp ${right ? 'r' : ''} ${p.me ? 'me' : ''}" style="${bgArt(p.champ)}"><div class="nm"><b>${esc(nm(p.champ))}</b><small title="${esc(p.name)}">${p.hidden ? 'Oculto' : p.me ? 'Você' : esc(p.name.split('#')[0])}</small></div>${info}
    <div class="rec" title="${p.recent.length ? `${rw} vitórias nas últimas ${p.recent.length} ranqueadas` : ''}">${p.recent.map(x => `<span class="${x.win ? 'w' : ''}">${pic(x.champ, 's')}${x.k}/${x.d}/${x.a}</span>`).join('')}</div></div>`;
}
async function drawLive() {
  let j; try { j = await api('live'); } catch { return; }
  if (tab !== 'live') return;
  const el = $('#live');
  if (!j.live) {
    el.innerHTML = `<div class="empty"><h2>${j.msg ? 'Partida não disponível' : 'Nenhuma partida agora'}</h2><p>${esc(j.msg) || (S.hasKey ? 'Quando sua partida começar, esta tela abre sozinha com o elo, a maestria e os últimos jogos de cada um. Costuma levar até 1 minuto depois da tela de carregamento.' : 'Coloque sua chave da Riot em Ajustes para ver os dados da partida.')}</p></div>`; backdrop(''); return;
  }
  const by = (a, r) => j.live.players.find(p => p.ally === a && p.role === r), me = j.live.players.find(p => p.me);
  backdrop(me?.champ);
  el.innerHTML = `<h2>${QUEUE[j.live.queue] || 'Partida'} em andamento</h2><p class="dim">Dados públicos de antes da partida.${j.live.loading ? ' Ainda buscando os jogos recentes, seu oponente de rota primeiro.' : ''} Rotas deduzidas pelos campeões.${j.live.unknown ? ' Você está com o nome oculto, então não dá para saber qual lado é o seu: o time azul está à esquerda.' : ''}</p>` +
    ROLES.map(([r, n]) => { const l = j.lanes.find(x => x.role === r); return `<div class="lane">${livePlayer(by(true, r))}<div class="vs2">${rolePic(r)}${l && l.n >= 8 ? `<strong>${p1(l.wr)}</strong><span>${j.live.unknown ? 'para o azul' : 'para o seu lado'}<br>${int(l.n)} jogos${cf(l.conf)}</span>` : `<span>${n}<br>sem amostra</span>`}</div>${livePlayer(by(false, r), 1)}</div>`; }).join('') +
    `<div class="two" style="margin-top:24px"><div><h2>Para a sua rota</h2>${j.tips.map(t => `<p class="note">${esc(t.text)}${cf(t.conf)}</p>`).join('') || '<p class="dim">Ainda sem partidas suficientes para uma dica confiável.</p>'}</div>
     <div>${me && by(false, me.role) ? `<h2>Sua nota contra ${esc(nm(by(false, me.role).champ))}</h2><textarea id="lv" placeholder="Ex.: respeitar o nível 2">${esc(S.notes?.['vs:' + by(false, me.role).champ])}</textarea><p style="margin-top:10px"><button class="btn" id="lb">Ver runas e build</button></p>` : ''}</div></div>`;
  if ($('#lv')) { $('#lv').onchange = e => saveNote('vs:' + by(false, me.role).champ, e.target.value); $('#lb').onclick = () => { B = {champ: me.champ, role: me.role}; F.foes = Object.fromEntries(j.live.players.filter(p => !p.ally).map(p => [p.role, p.champ])); go('build'); }; }
}

/* ---------- runas e build ---------- */
let B = {champ: 'gangplank', role: 'T'}, bres = null, src = 'elo', page = 0;
async function drawBuild() {
  if (!C[B.champ]) B.champ = D.champs[0].key;
  const el = $('#build');
  backdrop('');
  el.innerHTML = `<div class="hero" style="${bgArt(B.champ)}"><div><h2>${esc(nm(B.champ))}</h2><div class="roles">${ROLES.map(([r, n]) => `<button data-role="${r}" aria-pressed="${r === B.role}">${rolePic(r)}${n}</button>`).join('')}</div></div><div class="find"><input placeholder="Trocar de campeão" autocomplete="off" spellcheck="false" aria-label="Trocar de campeão"><div class="drop" hidden></div></div></div><div id="bb"></div>`;
  search($('.find', el), k => { B.champ = k; const p = C[k].pos; if (p && !p.includes(B.role)) B.role = p[0]; page = 0; drawBuild(); });
  try { bres = await api('build', {...B, foes: F.foes}); } catch (e) { toast(e.message); return; }
  src = bres.elo.n >= 10 || !bres.mine.n ? 'elo' : 'mine'; if (page) page = 0;
  bodyBuild();
  el.onclick = e => {
    const b = e.target.closest('button'); if (!b) return;
    if (b.dataset.role) { B.role = b.dataset.role; page = 0; drawBuild(); }
    else if (b.dataset.src) { src = b.dataset.src; page = 0; bodyBuild(); }
    else if (b.dataset.page) { page = +b.dataset.page; bodyBuild(); }
    else if (b.id === 'cp') copy(JSON.stringify(itemSet()), 'Copiado. No cliente: Coleção, Itens, Importar conjunto, e cole.');
  };
}
const runeById = () => { const m = {}; for (const s of D.runes) { m[s.id] = s; for (const l of s.slots) for (const r of l) m[r.id] = r; } return m; };
function runeTree(key) {
  const v = key.split(',').map(Number), a = D.runes.find(s => s.id === v[0]), b = D.runes.find(s => s.id === v[5]);
  if (!a || !b) return '<p>Página de runas de um patch antigo.</p>';
  const on = new Set(v), line = (l, k) => `<div class="row ${k ? 'key' : ''}">${l.map(r => `<img class="rn ${on.has(r.id) ? 'on' : ''}" src="/img/rune/${esc(r.icon)}" alt="${on.has(r.id) ? esc(r.name) : ''}" title="${esc(r.name)}">`).join('')}</div>`;
  const pickd = s => s.slots.flat().filter(r => on.has(r.id)).map(r => esc(r.name)).join(', ');
  return `<div class="tree"><div><h3>${img('/img/rune/' + a.icon)}${esc(a.name)}</h3>${a.slots.map((l, i) => line(l, !i)).join('')}<p class="dim" style="font-size:13.5px;margin:0">${pickd(a)}</p></div><div><h3>${img('/img/rune/' + b.icon)}${esc(b.name)}</h3>${b.slots.slice(1).map(l => line(l)).join('')}<p class="dim" style="font-size:13.5px;margin:0">${pickd(b)}</p><div class="sh">${SHROWS.map((row, i) => `<div class="row">${row.map(x => `<img class="rn sm ${v[8 + i] === x ? 'on' : ''}" src="/img/rune/perk-images/StatMods/StatMods${STAT[x]}Icon.png" alt="${v[8 + i] === x ? SHARD[x] : ''}" title="${SHARD[x]}">`).join('')}<span>${SHARD[v[8 + i]] || ''}</span></div>`).join('')}</div></div></div>`;
}
const lvl = x => { const n = x.n, p = n ? x.w / n : 0, z = 1.96, m = n ? z / (1 + z * z / n) * Math.sqrt(p * (1 - p) / n + z * z / (4 * n * n)) : 1; return m <= .04 ? 3 : m <= .08 ? 2 : m <= .16 ? 1 : 0; };
const sg = x => (x > 0 ? '+' : x < 0 ? '−' : '') + num(Math.abs(x * 100)) ;
const slotIt = x => `<div class="it">${itemPic(x.id)}<span><b>${esc(D.items[x.id]?.name || x.id)}</b>${Math.round(x.pick * 100)}% compram${x.min ? `, aos ${int(x.min)} min` : ''}<br>${x.n < 20 ? `só ${pl(x.n, 'jogo', 'jogos')}` : `<span class="${x.sure ? x.diff > 0 ? 'good' : 'bad' : ''}">${x.sure ? `${sg(x.diff)} pontos de vitória` : 'na média'}</span> em ${int(x.n)}`}</span></div>`;
const it = (x, n) => `<div class="it">${itemPic(x.id)}<span><b>${esc(D.items[x.id]?.name || x.id)}</b>${Math.round(x.pick * 100)}% das partidas<br>vence ${pc(x.w, x.n)} em ${int(x.n)}${cf(lvl(x))}</span></div>`;
function bodyBuild() {
  const s = bres[src], by = src === 'elo' ? bres.buy : bres.myBuy, rn = runeById();
  const tabs = `<div class="roles" style="margin-bottom:18px"><button data-src="elo" aria-pressed="${src === 'elo'}">Seu elo (${pl(bres.elo.n, 'jogo', 'jogos')})</button><button data-src="mine" aria-pressed="${src === 'mine'}">Suas partidas (${int(bres.mine.n)})</button></div>`;
  if (!s.n) { $('#bb').innerHTML = tabs + `<p>${src === 'elo' ? (S.hasKey ? `Nenhuma partida de ${esc(nm(B.champ))} ${B.role === 'S' ? 'suporte' : 'nesta rota'} apareceu na coleta ainda. Deixe o app aberto que ela continua sozinha.` : 'Coloque sua chave da Riot em Ajustes para começar a juntar builds do seu elo.') : 'Você ainda não jogou com ele nesta rota.'}</p>`; return; }
  if (page >= s.runes.length) page = 0;
  const warn = s.n >= 30 ? `<p>${p1(s.w / s.n)} de vitória em ${int(s.n)} jogos${cf(lvl(s))}</p>` : s.n < 30 ? `<p class="dim">Amostra pequena: use como ideia, não como regra.</p>` : '';
  $('#bb').innerHTML = tabs + warn + `<div class="two"><div><h2>Runas</h2><div class="pages">${s.runes.map((r, i) => { const v = r.key.split(','); return `<button data-page="${i}" aria-pressed="${i === page}">${rn[v[1]] ? img('/img/rune/' + rn[v[1]].icon) : ''}${rn[v[5]] ? `<img class="sub" src="/img/rune/${esc(rn[v[5]].icon)}" alt="">` : ''}<span>${esc(rn[v[1]]?.name || 'Página')} com ${esc(rn[v[5]]?.name || '')}<br>${pl(r.n, 'jogo', 'jogos')}, vence ${pc(r.w, r.n)}${cf(lvl(r))}</span></button>`; }).join('')}</div>${s.runes.length ? runeTree(s.runes[page].key) : ''}
    <h2 style="margin-top:22px">Feitiços</h2><div class="seq">${s.spells.map(x => `<div class="it">${spells(x.key)}<span><b>${x.key.split(',').map(i => SPELL[i]?.[1] || i).join(' e ')}</b>${pl(x.n, 'jogo', 'jogos')}</span></div>`).join('')}</div></div>
   <div>${bres.notes.length || by.versus.length ? `<h2>Contra este time</h2>${by.versus.length ? `<div class="items">${by.versus.map(x => `<div class="it">${itemPic(x.id)}<span><b>${esc(D.items[x.id]?.name)}</b>${Math.round(x.pick * 100)}% compram contra ${esc(x.label)}<br>nos outros jogos, ${Math.round(x.usual * 100)}% (${int(x.n)} jogos)</span></div>`).join('')}</div>` : ''}${bres.notes.map(n => `<p class="note">${esc(n)}</p>`).join('')}<br>` : ''}
    ${by.n >= 5 ? `<h2>Ordem de compra</h2><p class="dim">${pl(by.n, 'partida', 'partidas')} com a compra minuto a minuto${cf(lvl(by))}. Cada item é comparado só com quem chegou ao mesmo ponto, para item caro não parecer melhor do que é.</p>
     <div class="slots">${by.slots.map((v, i) => `<div><h3>${i + 1}º item</h3>${v.map(slotIt).join('') || '<span class="dim">Sem dados</span>'}</div>`).join('')}</div>
     <div class="slots two2"><div><h3>Botas</h3>${by.boots.map(slotIt).join('') || '<span class="dim">Sem dados</span>'}</div><div><h3>Início</h3>${by.starts.map(x => `<div class="it">${x.key.split(',').map(i => itemPic(+i, 's')).join('')}<span>${Math.round(100 * x.n / by.n)}%</span></div>`).join('') || '<span class="dim">Sem dados</span>'}<h3 style="margin-top:14px">Habilidades</h3>${by.skills.map(x => `<p style="margin:0 0 4px"><b>${x.key.split('').join(' depois ')}</b> <span class="dim">em ${pl(x.n, 'jogo', 'jogos')}</span></p>`).join('') || '<span class="dim">Sem dados</span>'}</div></div>` : `<p class="dim">A ordem de compra aparece depois de 5 partidas com ele (${by.n} até agora). O app dá prioridade aos campeões que você abre aqui.</p>`}
    ${s.supp.length ? `<h2>Item de suporte</h2><div class="items">${s.supp.map(it).join('')}</div>` : ''}
    <details class="rd" ${by.n >= 5 ? '' : 'open'}><summary>Itens no fim da partida</summary><p class="dim">Aqui a vitória engana: quem está ganhando completa mais itens.</p><div class="items">${[...s.boots, ...s.items].map(it).join('') || '<span class="dim">Sem dados</span>'}</div></details>
    <button class="btn main" id="cp">Copiar conjunto para a loja</button><p class="dim" style="margin-top:8px">Depois, no cliente do LoL, abra Coleção, Itens, e importe o conjunto colando o texto.</p></div></div>`;
}
function itemSet() {
  const s = bres[src], by = src === 'elo' ? bres.buy : bres.myBuy, blocks = [];
  const bl = (type, ids) => { if (ids.length) blocks.push({type, items: ids.map(id => ({id: String(id), count: 1}))}); };
  const st = by.starts[0] ? by.starts[0].key.split(',').map(Number) : bres.start;
  bl('Início', st); bl('Item de suporte', s.supp.map(x => x.id));
  if (by.n >= 5) { by.slots.forEach((v, i) => bl(`${i + 1}º item`, v.map(x => x.id))); bl('Botas', by.boots.map(x => x.id)); bl('Contra este time', by.versus.map(x => x.id)); }
  else { bl('Botas', s.boots.map(x => x.id)); bl('Mais usados', s.items.map(x => x.id)); }
  return {title: `Último Pick ${nm(B.champ)} ${RN[B.role]}`, associatedMaps: [11], associatedChampions: [C[B.champ].id], blocks};
}

/* ---------- partidas ---------- */
let G = {role: '', ranked: false}, gres = null, hot = '', shown = 20;
const P = (x, y) => [x / 100, 149 - y / 100];
function map(deaths, hl, times) {
  const L = d => `<path d="${d}" fill="none" stroke="#6d93a1" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" filter="url(#ch)"/>`;
  return `<svg class="map" viewBox="0 0 149 149" role="img" aria-label="Mapa com ${deaths.length} mortes"><defs><filter id="ch" x="-20%" y="-20%" width="140%" height="140%"><feTurbulence baseFrequency=".55" numOctaves="2" seed="4"/><feDisplacementMap in="SourceGraphic" scale="1.5"/></filter></defs>
  <path d="M12 26 Q48 52 74 76 T124 124" fill="none" stroke="#1d4a56" stroke-width="13" stroke-linecap="round"/>
  ${L('M14 116 L14 26 Q14 14 27 14 L116 14')}${L('M33 134 L122 134 Q135 134 135 121 L135 33')}${L('M36 113 L113 36')}${L('M5 109 A36 36 0 0 1 40 144')}${L('M109 5 A36 36 0 0 0 144 40')}
  <text x="6" y="128" fill="#4ecbc4" font-size="6" font-weight="700">sua base</text>
  ${deaths.map(d => { const [x, y] = P(d.x, d.y), on = !hl || (hl === 'early' ? d.t < 840 : (d.why || []).includes(hl)); return on || times ? `<g stroke="${hl && on ? '#ffc44d' : '#eef3f0'}" stroke-width="1.5" stroke-linecap="round" opacity="${deaths.length > 60 && !hl ? .55 : .92}"><path d="M${x - 2} ${y - 2}l4 4m0-4l-4 4"/>${times ? `<text x="${x + 3.5}" y="${y + 2}" font-size="5.6" stroke="none" fill="#eef3f0">${mmss(d.t)}</text>` : ''}</g>` : ''; }).join('')}</svg>`;
}
async function drawGames() {
  try { gres = await api(`matches?role=${G.role}&ranked=${G.ranked ? 1 : 0}`); } catch (e) { toast(e.message); return; }
  if (tab !== 'games') return;
  const a = gres.analysis, el = $('#games'); backdrop(a.champs[0]?.champ);
  const head = `<div class="roles"><button data-role="" aria-pressed="${!G.role}">Todas as rotas</button>${ROLES.map(([r, n]) => `<button data-role="${r}" aria-pressed="${r === G.role}">${rolePic(r)}${n}</button>`).join('')}<label class="chk" style="margin:0 0 0 10px"><input type="checkbox" id="rk" ${G.ranked ? 'checked' : ''}>Só ranqueadas</label></div>`;
  const syncing = S.syncDone < S.syncTotal ? `<p class="dim">Lendo suas partidas: ${S.syncDone} de ${S.syncTotal}. A análise vai melhorando enquanto isso.</p>` : '';
  if (!a.n) el.innerHTML = head + (syncing || `<p>${!S.hasKey ? 'Coloque sua chave da Riot e seu Riot ID em Ajustes para analisar suas partidas.' : 'Nenhuma partida com esse filtro.'}</p>`);
  else {
    const row = l => `<tr><td>${pic(l.champ, 's')}</td><td>${esc(nm(l.champ))}</td><td class="n">${l.w} V ${l.n - l.w} D</td><td class="n">${pc(l.w, l.n)}${cf(lvl(l))}</td></tr>`;
    el.innerHTML = head + syncing + `<div class="ana"><div><h2>O que mais se repete nas derrotas</h2><p class="dim">${pl(a.n, 'partida', 'partidas')}, ${pc(a.w, a.n)} de vitórias. As barras são a sua taxa de vitória. Só aparece o que dificilmente é coincidência; clique para ver no mapa.</p>
      ${a.patterns.length ? a.patterns.slice(0, 5).map(p => `<button class="pat" data-p="${p.id}" aria-pressed="${p.id === hot}"><span><b>${esc(p.title)}</b><span class="tip">${esc(p.tip)}</span><span class="meta">Confiança ${CONF[p.conf]}${cf(p.conf)}</span></span>${p.withWr < 0 ? `<span class="meta">Em ${p.games} das ${p.of} partidas em que você saiu na frente</span>` : `<span class="wb"><span>Acontece</span><i style="--v:${p.withWr * 100}%;--c:var(--foe)"></i><em>${Math.round(p.withWr * 100)}%</em><span></span><span>${pl(p.games, 'jogo', 'jogos')}</span><span></span><span>Não</span><i style="--v:${p.withoutWr * 100}%;--c:var(--good)"></i><em>${Math.round(p.withoutWr * 100)}%</em><span></span><span>${pl(p.of - p.games, 'jogo', 'jogos')}</span><span></span></span>`}</button>`).join('') : `<p>${a.n < 10 ? 'Ainda são poucas partidas para apontar um padrão com segurança.' : 'Nenhum erro se destaca nas derrotas com esse filtro.'}</p>`}</div>
      <div><h2>Onde você morre</h2>${map(a.deaths, hot === 'lead' || !['early', 'gank', 'alone', 'objective', 'bounty'].includes(hot) ? '' : hot)}<p class="dim" style="margin-top:8px;font-size:13px">${pl(a.deaths.length, 'morte', 'mortes')}. O mapa está sempre virado para a sua base ficar embaixo.</p></div></div>
     ${gres.bench.length ? `<h2>Onde dá para ganhar mais</h2><p class="dim">Sua média comparada com ${int(S.eloGames)} partidas do seu elo. Jogar melhor nesses números anda junto com vencer, mas não garante a vitória.</p><table style="margin-bottom:34px"><tr><th></th><th class="n">Você</th><th class="n">Quem joga assim vence</th><th class="n">Próxima faixa</th><th class="n">Quem chega lá vence</th><th>Confiança</th></tr>${gres.bench.slice(0, 5).map(t => `<tr><td>${rolePic(t.role)}${RN[t.role]}: ${esc(t.label.toLowerCase())}</td><td class="n">${num(t.mine, t.dec)} <span class="dim">(${pl(t.myN, 'jogo', 'jogos')})</span></td><td class="n">${p1(t.wr)} <span class="dim">em ${int(t.n)}</span></td><td class="n">${num(t.goalLo, t.dec)} a ${num(t.goalHi, t.dec)}</td><td class="n good">${p1(t.goalWr)} <span class="dim">em ${int(t.goalN)}</span></td><td>${CONF[t.conf]}${cf(t.conf)}</td></tr>`).join('')}</table>` : ''}
     <div class="cols"><div><h2>Evolução</h2>${a.trends.length ? `<table><tr><th></th><th class="n">${a.trendN} anteriores</th><th class="n">${a.trendN} últimas</th></tr>${a.trends.map(t => { const d = +t.now.toFixed(t.dec) - +t.prev.toFixed(t.dec), g = d === 0 ? '' : (d > 0) !== t.lowerIsBetter ? 'good' : 'bad'; return `<tr><td>${esc(t.label)}</td><td class="n">${num(t.prev, t.dec)}${t.unit}</td><td class="n ${g}">${num(t.now, t.dec)}${t.unit}</td></tr>`; }).join('')}</table>` : '<p class="dim">Aparece com 10 partidas ou mais.</p>'}
       ${a.avgs.length ? `<h2 style="margin-top:22px">Você e seus oponentes de rota</h2><table><tr><th></th><th class="n">Você</th><th class="n">Eles</th></tr>${a.avgs.map(t => `<tr><td>${esc(t.label)}</td><td class="n ${t.me >= t.opp ? 'good' : 'bad'}">${num(t.me)}</td><td class="n">${num(t.opp)}</td></tr>`).join('')}</table>` : ''}</div>
       <div><h2>Seus campeões</h2><table>${a.champs.slice(0, 8).map(row).join('')}</table></div>
       <div><h2>Oponentes difíceis</h2>${a.hard.length ? `<table>${a.hard.slice(0, 8).map(row).join('')}</table>` : '<p class="dim">Nenhum oponente de rota enfrentado 3 vezes ou mais está te vencendo.</p>'}</div></div>
     <h2>Partidas</h2>${gres.matches.slice(0, shown).map(m => `<button class="g ${m.win ? 'w' : ''}" data-m="${esc(m.id)}"><i></i>${pic(m.champ)}<span class="vs"><span><b>${esc(nm(m.champ))}</b><small>contra ${esc(nm(m.opp))}</small></span>${pic(m.opp, 's')}</span><span>${m.k}/${m.d}/${m.a}<small>${rolePic(m.role)}${RN[m.role]}</small></span><span>${num(m.cs / (m.dur / 60))}/min<small>${m.cs} de farm</small></span><span class="mi">${spells(m.spells)}<i></i>${bag(m)}</span><span class="fl">${(m.flags || []).slice(0, 1).map(f => esc(D.flags[f].Title)).join('')}</span><span>${m.win ? 'Vitória' : 'Derrota'}<small>${new Date(m.when).toLocaleDateString('pt-BR', {day: '2-digit', month: '2-digit'})}</small></span></button>`).join('')}${gres.matches.length > shown ? '<p style="margin-top:14px"><button class="btn" id="more">Mostrar mais</button></p>' : ''}`;
  }
  el.onclick = e => {
    const b = e.target.closest('button'); if (!b) return;
    if ('role' in b.dataset) { G.role = b.dataset.role; hot = ''; shown = 20; drawGames(); }
    else if (b.dataset.p) { hot = hot === b.dataset.p ? '' : b.dataset.p; drawGames(); }
    else if (b.dataset.m) openMatch(gres.matches.find(m => m.id === b.dataset.m));
    else if (b.id === 'more') { shown += 40; drawGames(); }
  };
  $('#rk').onchange = e => { G.ranked = e.target.checked; drawGames(); };
}
const bag = m => (m.items || []).filter(i => D.items[i]).map(i => itemPic(i, 's')).join('');
const WHY = {gank: 'pego por mais de um inimigo', alone: 'longe do time, no lado inimigo', objective: 'logo antes de um objetivo do inimigo', bounty: 'entregou recompensa'};
function goldChart(g) {
  const W = 560, H = 190, l = 46, b = 22, max = Math.max(500, ...g.map(Math.abs)), step = max > 6000 ? 4000 : max > 3000 ? 2000 : max > 1200 ? 1000 : 500, top = Math.ceil(max / step) * step;
  const x = i => l + i * (W - l - 8) / Math.max(1, g.length - 1), y = v => 10 + (H - b - 10) * (1 - (v + top) / (2 * top));
  const pts = g.map((v, i) => `${x(i).toFixed(1)},${y(v).toFixed(1)}`).join(' ');
  return `<svg viewBox="0 0 ${W} ${H}" width="100%" role="img" aria-label="Diferença de ouro por minuto contra o oponente de rota"><g font-size="11.5" fill="#a3b9c0">${[top, 0, -top].map(v => `<line x1="${l}" x2="${W - 8}" y1="${y(v)}" y2="${y(v)}" stroke="${v ? '#24434f' : '#6d93a1'}"/><text x="${l - 7}" y="${y(v) + 4}" text-anchor="end">${v > 0 ? '+' : ''}${int(v)}</text>`).join('')}${g.map((_, i) => i && i % 5 === 0 ? `<text x="${x(i)}" y="${H - 5}" text-anchor="middle">${i} min</text>` : '').join('')}</g>
   <polyline points="${pts}" fill="none" stroke="#ffc44d" stroke-width="2.2" stroke-linejoin="round"/>${g.map((v, i) => `<rect x="${x(i) - 6}" y="0" width="12" height="${H - b}" fill="transparent"><title>${i} min: ${v > 0 ? '+' : ''}${int(v)} de ouro</title></rect>`).join('')}</svg>`;
}
function openMatch(m) {
  const d = $('#dlg'), dz = (m.deaths || []).map(x => m.blue ? x : {...x, x: 14870 - x.x, y: 14980 - x.y});
  d.innerHTML = `<div class="dh">${pic(m.champ, 'l')}<div><h2 style="margin:0">${esc(nm(m.champ))} contra ${esc(nm(m.opp))}</h2><span class="dim">${m.win ? 'Vitória' : 'Derrota'} em ${mmss(m.dur)}, ${QUEUE[m.queue] || ''}, ${m.k}/${m.d}/${m.a}, ${Math.round(m.kp * 100)}% de participação</span></div><button class="btn" id="x">Fechar</button></div>
   <div class="teamline">${[m.champ, ...(m.allies || [])].map(c => pic(c, 's')).join('')}<span class="dim">contra</span>${(m.foes || []).map(c => pic(c, 's')).join('')}<i></i>${spells(m.spells)}<i></i>${bag(m)}</div>
   <div class="dg"><div>${(m.goldDiff || []).length > 1 ? `<h3>Ouro contra o oponente de rota</h3>${goldChart(m.goldDiff)}` : '<p>A Riot não tem a linha do tempo desta partida.</p>'}
     ${m.flags?.length ? `<h3 style="margin-top:16px">Pontos para rever</h3>${m.flags.map(f => `<p class="note"><b>${esc(D.flags[f].Title)}.</b> ${esc(D.flags[f].Tip)}</p>`).join('')}` : ''}
     ${m.buys?.length ? `<h3 style="margin-top:16px">Ordem dos itens</h3><div class="seq">${m.buys.map(b => `<span class="it">${itemPic(b.item, 's')}${mmss(b.t)}</span>`).join('')}</div>` : ''}
     ${m.runes ? `<details class="rd"><summary>Runas que você usou</summary>${runeTree(m.runes)}</details>` : ''}<h3 style="margin-top:14px">Sua anotação</h3><textarea id="mn" placeholder="O que você faria diferente?">${esc(S.notes?.['jogo:' + m.id])}</textarea></div>
    <div>${dz.length ? map(dz, '', true) + `<h3 style="margin-top:14px">Suas mortes</h3><ol class="d">${dz.map(x => `<li><b>${mmss(x.t)}</b>${x.by ? pic(x.by, 's') : ''}<span>${x.by ? 'Para ' + esc(nm(x.by)) + (x.n > 1 ? ` e mais ${x.n - 1}` : '') : 'Para torre, tropas ou monstro'}${(x.why || []).length ? '<br><span class="dim">' + x.why.map(w => WHY[w]).join('; ') + '</span>' : ''}</span></li>`).join('')}</ol>` : m.d ? '' : '<p>Você não morreu nesta partida.</p>'}</div></div>`;
  $('#x').onclick = () => d.close();
  $('#mn').onchange = e => saveNote('jogo:' + m.id, e.target.value);
  d.onclick = e => { if (e.target === d) d.close(); };
  d.showModal();
}

/* ---------- ajustes ---------- */
const SERVERS = {br1: 'Brasil', la1: 'América Latina Norte', la2: 'América Latina Sul', na1: 'América do Norte', euw1: 'Europa Oeste', eun1: 'Europa Nórdica e Leste', tr1: 'Turquia', ru: 'Rússia', me1: 'Oriente Médio', kr: 'Coreia', jp1: 'Japão', oc1: 'Oceania', sg2: 'Sudeste Asiático', tw2: 'Taiwan', vn2: 'Vietnã'};
const REG = `Personal, non-commercial desktop tool for my own use. It shows my own match history and stats, post-game review of my own games, and aggregated, anonymous champion statistics (win rates, runes, items by role) for my rank. During champion select I type the picks in, or paste a screenshot I took myself, and it lists several champion options with reasons. When my own game starts it shows a pre-game card with public data (rank, mastery, recent ranked games) for the players in it.

It does NOT use the League Client (LCU) API or the Live Client Data API, does not read game memory, does not capture the screen, has no overlay, and does not track anything that happens during the match (no cooldowns, timers, gold or positions). Players with hidden identity (null PUUID) stay hidden.

Endpoints: ACCOUNT-V1 by-riot-id, LEAGUE-V4 entries, CHAMPION-MASTERY-V4 by-champion, SPECTATOR-V5 active-games (my own PUUID only), MATCH-V5 (ids, match, timeline). Static data from Data Dragon. The API key is entered by the user and stored encrypted on the local machine.`;
function drawCfg() {
  backdrop((S.styles?.T || '').slice(6));
  const st = S.styles || {}, opt = (r, v, t) => `<option value="${v}" ${(st[r] || '') === v ? 'selected' : ''}>${t}</option>`;
  const main = r => (st[r] || '').startsWith('champ:') ? st[r].slice(6) : '';
  $('#cfg').innerHTML = `<div class="cfg"><div>
   <section><h2>Conectar com a Riot</h2><ol class="steps"><li>Abra o portal de desenvolvedores e entre com a sua conta Riot. <button class="link" id="portal">Abrir o portal no navegador</button></li><li>Para testar hoje, copie a chave de desenvolvimento da página inicial. Ela vence em 24 horas.</li><li>Para usar sempre, registre o app em Register Product, opção Personal API Key. <button class="link" id="reg">Copiar a descrição pronta</button></li></ol>
    <div class="f"><label for="k">Chave da Riot</label><input id="k" type="password" autocomplete="off" placeholder="${S.hasKey ? 'Chave salva. Cole outra para trocar' : 'RGAPI-...'}"><small>Fica cifrada pelo Windows neste computador e só é enviada à própria Riot.</small></div>
    <div class="f"><label for="id">Seu Riot ID</label><input id="id" value="${esc(S.riotId)}" placeholder="Nome#TAG" spellcheck="false"></div>
    <div class="f"><label for="pf">Servidor</label><select id="pf">${Object.entries(SERVERS).map(([k, v]) => `<option value="${k}" ${k === S.platform ? 'selected' : ''}>${v}</option>`).join('')}</select></div>
    <button class="btn main" id="save">Salvar</button> ${S.hasKey ? '<button class="btn" id="forget">Apagar a chave</button>' : ''}</section>
   <section><h2>Versão e atualizações</h2><p>Você está na versão <b>${esc(S.app)}</b>, com os dados do patch ${esc(S.version)}. <span id="upst"></span></p><p><button class="btn main" id="upc">Procurar atualização</button> <button class="btn" id="upn">Ver novidades</button></p><small class="dim">O app confere sozinho ao abrir e a cada 1 hora.</small></section>
   <section><h2>Estatísticas do elo</h2><p>${int(S.eloGames)} partidas ranqueadas guardadas dos dois últimos patches. A coleta anda enquanto o app está aberto, dentro do limite da sua chave.</p>
    ${Object.entries(TIER).slice(0, 7).map(([k, v]) => `<label class="chk"><input type="checkbox" data-tier="${k}" ${S.tiers.includes(k) ? 'checked' : ''}>${tierPic(k)}${v}</label>`).join('')}<label class="chk" style="margin-top:12px"><input type="checkbox" id="col" ${S.collect ? 'checked' : ''}>Coletar partidas do elo</label><small class="dim">Cada escolha de elos guarda a própria coleta.</small><p style="margin-top:10px"><button class="btn" id="savet">Salvar elos</button></p></section></div>
  <div><section><h2>O que pesa no draft</h2>${S.model?.testN ? `<p>${S.model.learned ? `Aprendido com ${int(S.model.games)} partidas. Testei em ${int(S.model.testN)} que ficaram de fora: olhando só o draft, acertou o vencedor em <b>${p1(S.model.acc)}</b> (± ${num(S.model.margin * 100)}). No terço em que estava mais seguro, ${p1(S.model.topAcc)}.` : `Testei em ${int(S.model.testN)} partidas e a composição ainda não ajudou a prever o vencedor. Por isso ela não está pontuando; o app testa de novo conforme junta mais partidas.`} Acaso puro daria 50%, então trate como um empurrão: o jogo decide muito mais.</p>
    <table><tr><th>Fator</th><th class="n">Efeito</th><th>Confiança</th></tr>${S.model.factors.map((f, i) => `<tr><td>${esc(f.label)}</td><td class="n">${!f.used ? `<span class="dim">${i < 3 && !S.model.learned ? 'provisório' : 'não pesa'}</span>` : i < 3 ? 'varia' : `<span class="${f.effect > 0 ? 'good' : 'bad'}">${f.effect > 0 ? '+' : '−'}${num(Math.abs(f.effect))} pontos</span>`}</td><td>${f.used ? CONF[f.conf] + cf(f.conf) : '<span class="dim">sem prova</span>'}</td></tr>`).join('')}</table>` : `<p>Com 1.500 partidas do elo, o app passa a medir quanto cada fator pesa e testa o próprio acerto (${int(S.model?.games || S.eloGames)} até agora). Até lá usa pesos provisórios baixos.</p>`}</section>
   <section><h2>Seu estilo por rota</h2><p class="dim">Só ajuda a ordenar as opções. Não conta como chance de vitória.</p>${ROLES.map(([r, n]) => `<div class="f"><label for="s${r}">${rolePic(r)}${n}</label><select id="s${r}" data-style="${r}">${opt(r, '', 'Qualquer coisa')}${opt(r, 'h', 'Hypercarry')}${opt(r, 'p', 'Proteger o time')}${opt(r, 'e', 'Iniciar luta')}${opt(r, 't', 'Tanque')}${opt(r, 'd', 'Mergulhar e matar rápido')}${opt(r, 'k', 'Dano de longe')}${opt(r, 's', 'Pressionar a lateral')}<optgroup label="Um campeão principal">${D.champs.map(c => `<option value="champ:${c.key}" ${main(r) === c.key ? 'selected' : ''}>${esc(c.name)}</option>`).join('')}</optgroup></select></div>`).join('')}</section>
   <section><h2>Regras da Riot</h2><p>O app foi feito para ficar do lado de fora do jogo:</p><ul class="rules"><li>Não abre, lê nem altera o cliente ou o jogo, e não olha a memória nem os processos deles.</li><li>Não captura a tela: só lê o print que você mesmo tira e cola. A leitura é feita neste computador.</li><li>Não tem overlay e não acompanha nada do que acontece na partida, como tempo de habilidade, ouro ou posição.</li><li>Não aceita fila, não escolhe, não bane e não aplica runas por você.</li><li>Na partida, mostra só dados públicos de antes dela. Quem joga com o nome oculto continua oculto, e na seleção de campeões nenhum nome é buscado.</li><li>Dá várias opções com motivos, e a decisão é sua.</li><li>Seus dados vêm só da API oficial, com a sua chave, no limite que a Riot define.</li><li>Os ícones vêm do Data Dragon da Riot. Os de rota e de elo vêm do CommunityDragon, um acervo mantido por voluntários.</li></ul><p>A Riot pede que todo app seja registrado. A chave pessoal do passo 3 é esse registro. Ela vale para uso seu: antes de distribuir para outras pessoas, registre como produto público.</p></section></div></div>`;
  const upst = () => { const u = S.update || {}; $('#upst').textContent = u.new ? `A ${u.new.version} já está disponível.` : u.error ? `Não deu para conferir agora: ${u.error}.` : u.checked ? `É a mais nova (conferido às ${new Date(u.checked).toLocaleTimeString('pt-BR', {hour: '2-digit', minute: '2-digit'})}).` : ''; $('#upc').textContent = u.new ? 'Atualizar agora' : 'Procurar atualização'; };
  upst();
  $('#upc').onclick = async e => { if (S.update?.new) { doUpdate(); scrollTo(0, 0); return; } e.target.disabled = true; e.target.textContent = 'Procurando'; try { S.update = await api('update/check', {}); upHide = ''; drawUpdate(); } catch (x) { toast(x.message); } e.target.disabled = false; upst(); };
  $('#upn').onclick = async () => showNews(await api('changelog'), 'Novidades');
  const save = async (b, ok) => { try { await api('config', b); toast(ok); await poll(); drawCfg(); } catch (e) { toast(e.message); } };
  $('#save').onclick = () => { const b = {riotId: $('#id').value, platform: $('#pf').value}, k = $('#k').value.trim(); if (k) b.key = k; save(b, 'Salvo'); };
  if ($('#forget')) $('#forget').onclick = () => save({forgetKey: true}, 'Chave apagada');
  $('#savet').onclick = () => save({tiers: $$('[data-tier]').filter(x => x.checked).map(x => x.dataset.tier), collect: $('#col').checked}, 'Elos salvos');
  $$('[data-style]').forEach(s => s.onchange = () => save({styles: Object.fromEntries($$('[data-style]').map(x => [x.dataset.style, x.value]))}, 'Estilo salvo'));
  $('#portal').onclick = () => api('portal', {}).catch(e => toast(e.message));
  $('#reg').onclick = () => copy(REG, 'Descrição copiada. Cole no campo de descrição do portal.');
}

/* ---------- atualização ---------- */
const KIND = {novo: 'Novo', melhoria: 'Melhoria', correcao: 'Correção', aviso: 'Atenção'};
const newsItems = v => `<ul>${v.map(i => `<li><b>${KIND[i.tipo] || ''}:</b> ${esc(i.texto)}</li>`).join('')}</ul>`;
let upHide = '', upErr = '', upBusy = false;
function drawUpdate() {
  const u = S.update || {}, n = u.new, el = $('#up');
  $('#upb').hidden = !n || upHide !== n.version || upBusy;
  let h = '';
  if (n && (upHide !== n.version || upBusy)) h = upBusy ? `<span><b>Baixando a versão ${esc(n.version)}</b>. O app fecha e abre sozinho no fim.</span><progress max="100"></progress>` :
    `<span><b>Saiu a versão ${esc(n.version)}</b>${n.title ? ': ' + esc(n.title) : ''}${upErr ? `<br>${esc(upErr)}` : ''}</span><button data-u="go">Atualizar agora</button><button class="t" data-u="news">Ver novidades</button>${upErr ? '<button class="t" data-u="page">Baixar no GitHub</button>' : ''}<button class="t" data-u="later">Depois</button>`;
  if (el.dataset.h !== h) { el.dataset.h = h; el.innerHTML = h; el.hidden = !h; }
  const p = $('progress', el); if (p && u.pct) p.value = u.pct;
}
function upClick(e) {
  const k = e.target.closest('button')?.dataset.u, n = S.update?.new; if (!k) return;
  if (k === 'go') doUpdate();
  else if (k === 'later') { upHide = n.version; drawUpdate(); }
  else if (k === 'page') api('update/page', {}).catch(x => toast(x.message));
  else if (k === 'news') showNews([{versao: n.version, titulo: n.title, itens: n.items || []}], 'Novidades da próxima versão');
}
$('#up').onclick = upClick; $('#upb').onclick = () => { upHide = ''; drawUpdate(); };
async function doUpdate() {
  if (S.liveId && !confirm('Sua partida está em andamento. Atualizar agora fecha o app por alguns segundos. Continuar?')) return;
  upBusy = true; upErr = ''; drawUpdate();
  try { await api('update/install', {}); $('#up span').innerHTML = '<b>Pronto.</b> Reabrindo na versão nova.'; }
  catch (e) { upBusy = false; upErr = e.message; drawUpdate(); }
}
function showNews(list, title) {
  const d = $('#news');
  d.innerHTML = `<div class="dh"><h2 style="margin:0">${esc(title)}</h2><button class="btn">Fechar</button></div>${list.map(v => `<h3>${esc(v.versao)}${v.titulo ? `: ${esc(v.titulo)}` : ''}${v.data ? ` <span class="dim">${v.data.split('-').reverse().join('/')}</span>` : ''}</h3>${newsItems(v.itens)}`).join('')}`;
  $('button', d).onclick = () => d.close(); d.onclick = e => { if (e.target === d) d.close(); };
  if (!d.open) d.showModal();
}
async function afterUpdate() {
  if (S.ui?.seen === S.app) return;
  const old = S.ui?.seen; keep('seen', S.app);
  if (old || S.riotId) { const v = (await api('changelog')).filter(x => x.versao === S.app); if (v.length) showNews(v, 'O que mudou'); }
}

/* ---------- geral ---------- */
function go(t) {
  tab = t; for (const m of ['draft', 'live', 'build', 'games', 'cfg']) $('#' + m).hidden = m !== t;
  $$('nav button').forEach(b => b.dataset.tab === t ? b.setAttribute('aria-current', 'page') : b.removeAttribute('aria-current'));
  scrollTo(0, 0);
  if (D) ({draft: drawDraft, live: drawLive, build: drawBuild, games: drawGames, cfg: drawCfg})[t]();
}
$('nav').onclick = e => { const b = e.target.closest('button'); if (b) go(b.dataset.tab); };
function drawTop() {
  const solo = (S.leagues || []).find(l => l.queue === 'RANKED_SOLO_5x5');
  const who = S.riotId ? `<span>${solo ? tierPic(solo.tier) : ''}</span><span><b>${esc(S.riotId)}</b><br>${solo ? `${TIER[solo.tier] || solo.tier} ${solo.rank}, ${solo.lp} PdL` : S.syncDone < S.syncTotal ? 'Lendo partidas' : 'Sem elo solo/duo'}</span>` : '';
  if ($('#who').dataset.h !== who) { $('#who').dataset.h = who; $('#who').innerHTML = who; }
  const m = S.staticError && !S.ready ? [S.staticError, 0] : S.error ? [S.error, S.keyBad] : S.ready && (!S.hasKey || !S.riotId) ? ['Falta conectar com a Riot para ver suas partidas e as estatísticas do seu elo.', 1] : null;
  const bar = $('#bar'), html = m && !(m[1] && tab === 'cfg' && !S.keyBad) ? esc(m[0]) + (m[1] && tab !== 'cfg' ? '<button>Ir para Ajustes</button>' : '') : '';
  if (bar.dataset.h !== html) { bar.dataset.h = html; bar.innerHTML = html; bar.hidden = !html; const b = $('button', bar); if (b) b.onclick = () => { go('cfg'); drawTop(); }; }
}
let lastG = -1, lastE = -1, lastL = 0, lastDraw = 0;
async function poll() {
  S = await api('state');
  if (!D && S.ready) { D = await api('static'); C = Object.fromEntries(D.champs.map(c => [c.key, c])); if (RN[S.ui?.role]) F.role = S.ui.role; sel = ['foes', F.role]; gridOn = S.ui?.grid !== '0'; if (S.styles?.T?.startsWith('champ:')) B = {champ: S.styles.T.slice(6), role: 'T'}; if (S.riotId || S.hasKey) go('draft'); else go('cfg'); lastG = S.games; lastE = S.eloGames; afterUpdate().catch(() => {}); }
  if (!D && !S.staticError) { $('#draft').hidden = false; $('#draft').innerHTML = '<p>Baixando os dados do patch atual.</p>'; }
  drawTop(); drawUpdate();
  $('#on').hidden = !S.liveId;
  if (D && S.liveId !== lastL) { lastL = S.liveId; if (S.liveId) { go('live'); toast('Sua partida começou'); } else if (tab === 'live') drawLive(); }
  const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement?.tagName) && document.activeElement.value;
  if (D && !typing) {
    if (tab === 'live' && S.liveId && document.activeElement?.tagName !== 'TEXTAREA') drawLive();
    if (tab === 'games' && S.games !== lastG && !$('#dlg').open && (S.syncDone >= S.syncTotal || Date.now() - lastDraw > 12000)) { lastDraw = Date.now(); lastG = S.games; drawGames(); }
    if (tab === 'draft' && (S.games !== lastG || S.eloGames - lastE >= 25)) { lastG = S.games; lastE = S.eloGames; refreshDraft(); }
  }
}
(async function loop() { try { await poll(); } catch {} setTimeout(loop, 3000); })();
