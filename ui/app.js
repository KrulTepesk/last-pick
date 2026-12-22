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

const RAW = {}; // o texto da última resposta: igual quer dizer que não há o que redesenhar
async function api(path, body) {
  const r = await fetch('/api/' + path, {method: body ? 'POST' : 'GET', headers: {'X-App': TOK, 'Content-Type': 'application/json'}, body: body && JSON.stringify(body)});
  const t = await r.text(), j = JSON.parse(t);
  RAW[path] = t;
  if (!r.ok) throw new Error(j.error || 'Falhou');
  return j;
}
/* Atualiza só o que mudou na tela, sem remontar: nada pisca, a rolagem fica no lugar e
   as mudanças de estado animam. Listas usam data-key para reconhecer cada item. */
const keyOf = n => n.nodeType === 1 ? n.dataset.key || n.id : '';
function morphKids(a, b) {
  const old = new Map(); for (const n of a.childNodes) { const k = keyOf(n); if (k) old.set(k, n); }
  let at = a.firstChild;
  for (let n = b.firstChild, next; n; n = next) {
    next = n.nextSibling; const k = keyOf(n);
    const m = k ? old.get(k) : at && !keyOf(at) && at.nodeName === n.nodeName ? at : null;
    if (m && m.nodeName === n.nodeName) { if (m === at) at = at.nextSibling; else a.insertBefore(m, at); morphNode(m, n); }
    else a.insertBefore(n, at);
  }
  while (at) { const n = at.nextSibling; at.remove(); at = n; }
}
function morphNode(a, b) {
  if (a.nodeType !== 1) { if (a.nodeValue !== b.nodeValue) a.nodeValue = b.nodeValue; return; }
  for (const {name, value} of b.attributes) if (a.getAttribute(name) !== value && !(name === 'open' && a.tagName === 'DETAILS')) a.setAttribute(name, value);
  for (const {name} of [...a.attributes]) if (!b.hasAttribute(name) && name !== 'open') a.removeAttribute(name);
  if (a.tagName === 'INPUT') { if (a !== document.activeElement) { a.checked = b.checked; } return; }
  if (a.tagName === 'TEXTAREA') { if (a !== document.activeElement && a.defaultValue !== b.defaultValue) a.value = a.defaultValue = b.defaultValue; return; }
  if (!b.hasAttribute('data-keep')) morphKids(a, b);
}
function render(el, html) {
  if (el._h === html && el.firstChild) return;
  el._h = html; const t = document.createElement('template'); t.innerHTML = html; morphKids(el, t.content);
}
const calm = matchMedia('(prefers-reduced-motion: reduce)');
/* move os itens da posição antiga para a nova */
function flip(el, sel, change) {
  const was = new Map($$(sel, el).map(n => [n.dataset.key, n.getBoundingClientRect().top])); change();
  if (!calm.matches) for (const n of $$(sel, el)) { const y = was.get(n.dataset.key); if (y == null) n.animate([{opacity: 0}, {opacity: 1}], 180); else { const d = y - n.getBoundingClientRect().top; if (d) n.animate([{transform: `translateY(${d}px)`}, {transform: 'none'}], {duration: 240, easing: 'cubic-bezier(.2,.8,.2,1)'}); } }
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
const thumb = k => C[k] ? `/img/thumb/${C[k].alias}_0.jpg` : '';
const bgArt = k => k && C[k] ? `background-image:url(${thumb(k)})` : '';
const bigArt = k => k && C[k] ? `background-image:url(${art(k)})` : '';
const CONF = ['muito baixa', 'baixa', 'média', 'alta'];
const cf = c => c < 0 ? '' : `<span class="cf" data-c="${c}" role="img" aria-label="confiança ${CONF[c]}" title="Confiança ${CONF[c]}, pela quantidade de partidas"><i></i><i></i><i></i></span>`;
const p1 = x => num(x * 100, 1) + '%';
let bgNow = '', bgAt = 0;
function backdrop(k) { // duas camadas: uma some enquanto a outra aparece
  const u = k ? art(k) : ''; if (u === bgNow) return; bgNow = u;
  const set = () => { if (u !== bgNow) return; const L = $$('#bg i'); bgAt ^= 1; L[bgAt].style.backgroundImage = u ? `url(${u})` : ''; L[bgAt].className = u ? 'on' : ''; L[bgAt ^ 1].className = ''; };
  if (!u) set(); else { const i = new Image(); i.onload = i.onerror = set; i.src = u; }
}
const nm = k => C[k]?.name || k;
const img = u => `<img src="${esc(u)}" alt="" loading="lazy" decoding="async">`;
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
const TITLE = {T: 'o topo', J: 'a selva', M: 'o meio', B: 'atirador', S: 'suporte'};
let picking = false, find = '', all = false, focus = ''; // escolha de campeão aberta, busca, todos os campeões, opção em destaque
function place(k) {
  for (const t of ['allies', 'foes']) for (const r in F[t]) if (F[t][r] === k) delete F[t][r];
  F.bans = F.bans.filter(b => b !== k);
  if (sel[0] === 'bans') { if (F.bans.length < 10) F.bans.push(k); }
  else {
    F[sel[0]][sel[1]] = k;
    const order = [...ROLES.map(r => ['foes', r[0]]), ...ROLES.map(r => ['allies', r[0]])], i = order.findIndex(o => o[0] === sel[0] && o[1] === sel[1]);
    sel = order.slice(i + 1).concat(order.slice(0, i + 1)).find(o => !F[o[0]][o[1]] && !(o[0] === 'allies' && o[1] === F.role)) || sel;
  }
  picking = false; find = ''; $('#q').value = ''; refreshDraft();
}
const found = () => {
  const q = norm(find), role = sel[0] === 'bans' ? '' : sel[1];
  if (!q) return D.champs.filter(c => all || !role || c.pos.includes(role));
  return D.champs.map(c => { const n = norm(c.name); return [NICK[q] === c.key || n === q ? 0 : n.startsWith(q) || c.key.startsWith(q) ? 1 : n.includes(q) ? 2 : 9, c]; }).filter(x => x[0] < 9).sort((a, b) => a[0] - b[0]).map(x => x[1]);
};
function drawDraft() {
  render($('#draft'), `<div class="teams">
   <section class="ally"><h2>Seu time</h2><div id="sa" data-keep></div><div class="side" id="bansug" data-keep></div></section>
   <section class="mid"><div class="top"><div class="roles" role="group" aria-label="Sua rota">${ROLES.map(([r, n]) => `<button data-role="${r}" aria-pressed="${r === F.role}">${rolePic(r)}${n}</button>`).join('')}</div>
      <button class="shot" id="shot" title="Na janela do LoL, aperte Alt+PrtSc. Depois clique aqui ou use Ctrl+V."><b>Ler print</b><kbd>Ctrl+V</kbd></button></div>
     <div class="find"><input id="q" autocomplete="off" spellcheck="false" aria-label="Buscar campeão"><button class="btn" id="tb">Banir</button><button class="btn" id="clr">Limpar</button></div>
     <div id="ask" data-keep></div><div class="bans" id="bans" data-keep></div><div id="pick" data-keep></div><div id="picks" data-keep></div></section>
   <section class="foe"><h2>Time inimigo</h2><div id="sf" data-keep></div><div class="side" id="notes" data-keep></div></section></div>`);
  const q = $('#q');
  q.oninput = () => { find = q.value; slots(); };
  q.onkeydown = e => {
    if (e.key === 'Enter' && norm(find)) { const c = found()[0]; if (c) { e.preventDefault(); place(c.key); q.focus(); } }
    else if (e.key === 'Escape') { find = q.value = ''; picking = false; slots(); }
  };
  $('#draft').onclick = e => {
    const b = e.target.closest('button'); if (!b) return;
    if (b.id === 'shot') fromClipboard();
    else if (b.dataset.go) go(b.dataset.go);
    else if (b.dataset.iam) iAm(+b.dataset.iam);
    else if (b.dataset.role) { setRole(b.dataset.role); focus = ''; refreshDraft(); }
    else if (b.dataset.slot) { const [t, r] = b.dataset.slot.split(':'), same = sel[0] === t && sel[1] === r; picking = !(same && picking); sel = [t, r]; slots(); if (picking) $('#q').focus({preventScroll: true}); }
    else if (b.dataset.put) place(b.dataset.put);
    else if (b.id === 'all') { all = !all; slots(); }
    else if (b.id === 'rm') { delete F[sel[0]][sel[1]]; picking = false; refreshDraft(); }
    else if (b.id === 'no') { picking = false; find = ''; $('#q').value = ''; if (sel[0] === 'bans') sel = ['foes', F.role]; slots(); }
    else if (b.id === 'tb') { const on = sel[0] === 'bans' && picking; sel = on ? ['foes', F.role] : ['bans', '']; picking = !on; slots(); if (!on) $('#q').focus(); }
    else if (b.id === 'clr') { F.allies = {}; F.foes = {}; F.bans = []; rows = null; picking = false; focus = ''; sel = ['foes', F.role]; refreshDraft(); }
    else if (b.dataset.unban) { F.bans = F.bans.filter(x => x !== b.dataset.unban); refreshDraft(); }
    else if (b.dataset.pick) { F.allies[F.role] = b.dataset.pick; focus = b.dataset.pick; refreshDraft(); }
    else if (b.dataset.runes) { B = {champ: b.dataset.runes, role: F.role}; go('build'); }
    else if (b.dataset.focus) { focus = b.dataset.focus; drawPicks(); $('#picks').scrollIntoView({block: 'nearest', behavior: calm.matches ? 'auto' : 'smooth'}); }
  };
  refreshDraft();
}
const used = () => new Set([...Object.values(F.allies), ...Object.values(F.foes), ...F.bans]);
function slots() {
  for (const [t, el] of [['allies', '#sa'], ['foes', '#sf']]) render($(el), ROLES.map(([r, n]) => {
    const k = F[t][r], on = (picking || find) && sel[0] === t && sel[1] === r, me = t === 'allies' && r === F.role;
    return `<button class="slot ${me ? 'me' : ''} ${k ? '' : 'no'}" data-slot="${t}:${r}" aria-pressed="${!!on}">${k ? `<i class="ph" data-key="a-${k}" style="${bgArt(k)}"></i>` : `<img class="wm" src="/img/pos/${PF[r]}-light.svg" alt="">`}<span><b>${k ? esc(nm(k)) : n}</b><small>${rolePic(r)}${k ? n : 'Escolher'}${me ? ' (você)' : ''}</small></span></button>`;
  }).join(''));
  $('#tb').classList.toggle('main', sel[0] === 'bans');
  $('#q').placeholder = sel[0] === 'bans' ? 'Campeão banido' : `${RN[sel[1]]} ${sel[0] === 'foes' ? 'inimigo' : 'do seu time'}: digite e tecle Enter`;
  render($('#ask'), rows && rows.me < 0 ? `<div class="ask"><b>Qual destes é você?</b><div>${rows.allyRows.map((k, i) => `<button class="btn" data-iam="${i}">${k ? pic(k, 's') : `<span class="pic s">${i + 1}</span>`}${k ? esc(nm(k)) : `${i + 1}ª linha`}</button>`).join('')}</div></div>` : '');
  render($('#bans'), F.bans.length ? '<span class="dim">Banidos</span>' + F.bans.map(k => `<button class="pic s" data-key="b-${k}" data-unban="${k}" title="Tirar ${esc(nm(k))}">${esc(nm(k).slice(0, 2))}${img(`/img/champion/${C[k].alias}.png`)}</button>`).join('') : '');
  const open = picking || !!find, u = used(), role = sel[0] === 'bans' ? '' : sel[1], list = open ? found() : [];
  $('#picks').hidden = open;
  render($('#pick'), open ? `<div class="picker"><div class="ph2"><h2>${sel[0] === 'bans' ? 'Quem foi banido?' : `${RN[role]} ${sel[0] === 'foes' ? 'inimigo' : 'do seu time'}`}</h2>${role && !find ? `<button class="link" id="all">${all ? `Só os de ${RN[role].toLowerCase()}` : 'Ver todos'}</button>` : ''}${role && F[sel[0]][role] ? '<button class="link" id="rm">Deixar vazio</button>' : ''}<button class="btn" id="no">Fechar</button></div>
    ${list.length ? `<div class="grid">${list.map((c, i) => `<button data-key="g-${c.key}" data-put="${c.key}" class="${find && !i ? 'first' : ''}" ${u.has(c.key) && !find ? 'disabled' : ''}>${pic(c.key)}<span>${esc(c.name)}</span></button>`).join('')}</div>` : '<p class="dim">Nenhum campeão com esse nome.</p>'}</div>` : '');
}
let dn = 0;
async function refreshDraft() {
  slots(); const my = ++dn;
  try { dres = await api('draft', F); } catch (e) { toast(e.message); return; }
  if (my !== dn || tab !== 'draft') return;
  drawPicks();
  render($('#bansug'), dres.bans.length ? `<h3>Banimentos a considerar</h3><ul>${dres.bans.map(b => `<li data-key="s-${b.champ}">${pic(b.champ, 's')}<span><b>${esc(nm(b.champ))}</b>${esc(b.text)}</span></li>`).join('')}</ul>` : '');
  const opp = F.foes[F.role], note = opp && S.notes?.['vs:' + opp];
  render($('#notes'), (!Object.keys(F.foes).length ? '<h3>Preencher rápido</h3><p class="note">Na janela do LoL, aperte Alt+PrtSc. Volte aqui e use Ctrl+V: o app lê os campeões, os banimentos e a sua rota.</p>' + (S.client ? `<p class="dim">${S.clientSt === 'on' ? 'Cliente do LoL conectado: a seleção entra aqui sozinha.' : 'Abra o cliente do LoL: a seleção entra aqui sozinha.'}</p>` : '<p><button class="btn" data-go="cfg:auto">Preencher sozinho</button></p>') : '') + (dres.notes.length ? '<h3>Composição</h3>' + dres.notes.map(n => `<p class="note">${esc(n)}</p>`).join('') : '') +
    (opp ? `<div data-key="n-${opp}"><h3 style="margin-top:16px">Sua nota contra ${esc(nm(opp))}</h3><textarea id="vs" placeholder="Ex.: respeitar o nível 2">${esc(note)}</textarea></div>` : ''));
  if (opp) $('#vs').onchange = e => saveNote('vs:' + opp, e.target.value);
}
const why = (p, n) => p.reasons.filter(r => p.n < 30 || !r.text.includes('de vitória no seu elo em')).slice(0, n);
const whyLi = r => `<li class="${r.text.startsWith('Equilibrado') ? 'eq' : r.pts < 0 ? 'neg' : ''}">${esc(r.text)}${cf(r.conf)}</li>`;
function drawPicks() {
  const mine = F.allies[F.role], top = dres.picks.slice(0, 8), h = top.find(p => p.champ === focus) || top.find(p => p.champ === mine) || top[0];
  backdrop(mine || h?.champ);
  flip($('#picks'), '.pk', () => render($('#picks'), !h ? '<p>Nenhuma opção disponível.</p>' : `<h2>Opções para ${TITLE[F.role]}</h2>
    <article class="star" data-key="star-${h.champ}"><i class="ph" style="${bigArt(h.champ)}"></i><div class="tx"><h3>${esc(nm(h.champ))}</h3><ul class="why">${why(h, 5).map(whyLi).join('') || '<li>Joga bem nesta rota</li>'}</ul>
      <div class="acts">${mine === h.champ ? '<span class="done">Seu campeão</span>' : `<button class="btn main" data-pick="${h.champ}">Marcar no meu time</button>`}<button class="btn" data-runes="${h.champ}">Runas e build</button></div></div>
      <div class="big">${h.n >= 30 ? `<strong>${p1(h.wr)}</strong><span>de vitória no seu elo<br>± ${num(h.margin * 100)} em ${int(h.n)} jogos${cf(h.conf)}</span>` : h.myN ? `<strong>${h.myW} de ${h.myN}</strong><span>vitórias suas com ele</span>` : ''}</div></article>
    <div id="kit" data-key="kit" data-keep ${mine ? '' : 'hidden'}></div>
    <ul class="picks">${top.filter(p => p !== h).map(p => `<li data-key="p-${p.champ}" class="pk"><button data-focus="${p.champ}"><i class="ph" style="${bgArt(p.champ)}"></i><b>${esc(nm(p.champ))}</b><span class="one ${!why(p, 1).length ? 'nil' : why(p, 1)[0]?.text.startsWith('Equilibrado') ? 'eq' : why(p, 1)[0]?.pts < 0 ? 'neg' : ''}">${esc(why(p, 1)[0]?.text || '')}</span><span class="wr">${p.n >= 30 ? `<strong>${p1(p.wr)}</strong>${cf(p.conf)}<small>${int(p.n)} jogos</small>` : p.myN ? `<strong>${p.myW}/${p.myN}</strong><small>suas</small>` : ''}</span></button></li>`).join('')}</ul>
    <p class="dim foot">${S.eloGames < 300 ? `${S.hasKey ? `Ainda juntando partidas do seu elo (${int(S.eloGames)} de 300). Por enquanto, ` : 'Sem a chave da Riot, '}as sugestões usam a composição, o seu estilo e o que você já jogou.` : S.model?.learned ? `Em ${int(S.model.testN)} partidas de teste, o draft sozinho apontou o vencedor em ${p1(S.model.acc)} (± ${num(S.model.margin * 100)}). <button class="link" data-go="cfg:pesa">Ver o que pesa</button>` : `Baseado em ${int(S.eloGames)} partidas do seu elo.`}</p>`));
  if (mine && $('#kit')) drawKit($('#kit'), mine, F.role, F.foes);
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
  const b = $('#shot'), t = $('b', b); b.setAttribute('aria-busy', 'true'); t.textContent = 'Lendo'; picking = false; find = '';
  try {
    const r = await fetch('/api/print', {method: 'POST', headers: {'X-App': TOK}, body: blob}), j = await r.json();
    if (!r.ok) throw new Error(j.error);
    const bmp = await createImageBitmap(blob); let fail; rows = null;
    for (const c of [j, ...(j.alt || [])]) if (!rows || rows.proof < 8 && !rows.sure) { // cada posição possível da janela precisa se confirmar
      let tx = {ally: [], foe: []}; try { tx = await rowTexts(bmp, c.client); } catch (e) { console.warn(e); }
      try { const got = await api('rows', {allies: c.allies, foes: c.foes, allyText: tx.ally, foeText: tx.foe, sure: c.sure, whole: c.whole}); if (!rows || got.proof > rows.proof) { rows = got; j.bans = c.bans; } } catch (e) { fail = e; }
    }
    if (!rows) throw fail;
    F.allies = rows.allies; F.foes = rows.foes; if (j.bans?.length) F.bans = j.bans.filter(k => ![...Object.values(F.allies), ...Object.values(F.foes)].includes(k));
    if (rows.me >= 0) setRole(rows.rowRoles[rows.me]);
    sel = ['foes', F.role];
    const n = Object.keys(F.allies).length + Object.keys(F.foes).length;
    toast(`Li ${pl(n, 'campeão', 'campeões')}${F.bans.length ? ` e ${pl(F.bans.length, 'banimento', 'banimentos')}` : ''}${rows.me >= 0 ? `. Sua rota: ${RN[F.role].toLowerCase()}` : ''}. Confira antes de usar.`);
  } catch (e) { toast(e.message || 'Não consegui ler esse print.'); }
  reading = false; b.removeAttribute('aria-busy'); t.textContent = 'Ler print'; focus = '';
  if (tab === 'draft') refreshDraft();
}
function setRole(r) { F.role = r; keep('role', r); if (sel[0] !== 'bans' && !picking) sel = ['foes', r]; $$('.roles button', $('#draft')).forEach(x => x.setAttribute('aria-pressed', x.dataset.role === r)); }
function iAm(i) { setRole(rows.rowRoles[i]); rows.me = i; refreshDraft(); }
async function fromClipboard() {
  try { for (const it of await navigator.clipboard.read()) { const ty = it.types.find(t => t.startsWith('image/')); if (ty) return readShot(await it.getType(ty)); } toast('Não há print copiado. Na janela do LoL, aperte Alt+PrtSc e volte aqui.'); }
  catch { toast('Aperte Ctrl+V para colar o print aqui.'); }
}
addEventListener('paste', e => { const f = [...e.clipboardData.files].find(f => f.type.startsWith('image/')); if (f) { e.preventDefault(); readShot(f); } });
addEventListener('dragover', e => { e.preventDefault(); document.body.classList.add('drag'); });
addEventListener('dragleave', e => { if (!e.relatedTarget) document.body.classList.remove('drag'); });
addEventListener('drop', e => { e.preventDefault(); document.body.classList.remove('drag'); const f = [...e.dataTransfer.files].find(f => f.type.startsWith('image/')); if (f) readShot(f); });

/* ---------- runas e itens do seu campeão, prontos no draft e na partida ---------- */
/* a melhor página é a que mais vence com segurança: o piso da margem de erro, entre as
   que têm uso de verdade. Sem amostra para isso, vale a mais usada. */
const floor = x => { const n = x.n, p = x.w / n, z = 1.96; return (p + z * z / (2 * n) - z * Math.sqrt(p * (1 - p) / n + z * z / (4 * n * n))) / (1 + z * z / n); };
function bestPage(v) {
  const tot = v.reduce((a, x) => a + x.n, 0), ok = v.map((x, i) => [i, x]).filter(x => x[1].n >= Math.max(20, tot * .08));
  if (!ok.length) return {i: 0, sure: false};
  return {i: ok.sort((a, b) => floor(b[1]) - floor(a[1]))[0][0], sure: true};
}
const kits = new Map();
async function drawKit(el, champ, role, foes) {
  const key = JSON.stringify([champ, role, foes, S.eloGames / 50 | 0, S.games]); el.dataset.want = key;
  let b = kits.get(key);
  if (!b) { try { b = await api('build', {champ, role, foes}); } catch { return; } kits.set(key, b); if (kits.size > 30) kits.delete(kits.keys().next().value); }
  if (el.dataset.want !== key) return;
  const mine = b.elo.n < 10 && b.mine.n > b.elo.n, s = mine ? b.mine : b.elo, by = mine ? b.myBuy : b.buy, rn = runeById();
  if (!s.runes?.length) { render(el, `<div class="kit"><h2>Runas para ${esc(nm(champ))}</h2><p class="dim">${S.hasKey ? 'Ainda não há partidas dele nesta rota na coleta. O app dá prioridade aos campeões que você escolhe.' : 'Coloque sua chave da Riot em Ajustes para juntar partidas do seu elo.'}</p></div>`); return; }
  const {i, sure} = bestPage(s.runes), p = s.runes[i], v = p.key.split(',');
  render(el, `<div class="kit"><h2>Runas para ${esc(nm(champ))}</h2><p>${sure ? 'A que mais vence' : 'A mais usada'}: <b>${esc(rn[v[1]]?.name || '')} com ${esc(rn[v[5]]?.name || '')}</b>, ${pc(p.w, p.n)} de vitória em ${pl(p.n, 'jogo', 'jogos')}${mine ? ' seus' : ' do seu elo'}${cf(lvl(p))}</p>
    ${runeTree(p.key)}<div class="kr">${s.spells[0] ? `<div><h3>Feitiços</h3>${spells(s.spells[0].key)}</div>` : ''}${by.starts[0] ? `<div><h3>Início</h3>${by.starts[0].key.split(',').map(x => itemPic(+x, 's')).join('')}</div>` : ''}${by.n >= 5 ? `<div><h3>Itens em ordem</h3>${by.slots.map(x => x[0] ? itemPic(x[0].id) : '').join('')}</div>${by.boots[0] ? `<div><h3>Botas</h3>${itemPic(by.boots[0].id)}</div>` : ''}${by.skills[0] ? `<div><h3>Habilidades</h3><b class="sk">${by.skills[0].key.split('').join(' ')}</b></div>` : ''}` : ''}<button class="btn" data-runes="${champ}" data-rr="${role}">Ver tudo</button></div></div>`);
}

/* ---------- partida ---------- */
const kk = n => n >= 1e6 ? num(n / 1e6) + ' mi' : n >= 1000 ? int(n / 1000) + ' mil' : int(n);
function livePlayer(p, right, partial) {
  if (!p) return '<div class="lp"></div>';
  const n = p.w + p.l, on = p.recent.filter(x => x.champ === p.champ), rw = p.recent.filter(x => x.win).length;
  const info = p.hidden ? `<div class="rk"><span>${partial ? 'O jogo não mostra o nome.<br>Esperando a Riot.' : 'Joga com o nome oculto.<br>Dados não disponíveis.'}</span></div>` :
    `<div class="rk">${tierPic(p.tier)}<span><b>${p.tier ? `${TIER[p.tier] || p.tier} ${['MASTER', 'GRANDMASTER', 'CHALLENGER'].includes(p.tier) ? '' : p.rank}` : p.loaded ? S.hasKey ? 'Sem elo' : 'Falta a chave da Riot' : 'Buscando'}</b>${n ? `<br><span title="Vitórias na fila ranqueada nesta temporada">${pc(p.w, n)} em ${int(n)} jogos</span>${cf(n >= 600 ? 3 : n >= 150 ? 2 : n >= 38 ? 1 : 0)}` : ''}<br>${p.mastery ? `${kk(p.mastery)} de maestria` : p.loaded && S.hasKey ? 'Primeiros jogos com ele' : ''}${on.length ? `<br>Com ele em ${on.length} dos últimos ${p.recent.length}` : ''}</span></div>`;
  return `<div class="lp ${right ? 'r' : ''} ${p.me ? 'me' : ''}" ><i class="ph" style="${bgArt(p.champ)}"></i><div class="nm"><b>${esc(nm(p.champ))}</b><small title="${esc(p.name)}">${p.hidden ? partial ? RN[p.role] : 'Oculto' : p.me ? 'Você' : esc(p.name.split('#')[0])}</small></div>${info}
    <div class="rec" title="${p.recent.length ? `${rw} vitórias nas últimas ${p.recent.length} ranqueadas` : ''}">${p.recent.map(x => `<span class="${x.win ? 'w' : ''}">${pic(x.champ, 's')}${x.k}/${x.d}/${x.a}</span>`).join('')}</div></div>`;
}
let liveSeen = '';
async function drawLive(calm) { // calm: chamado sozinho a cada poucos segundos
  let j; try { j = await api('live'); } catch { return; }
  const seen = RAW.live + RAW.state; if (calm === 'calm' && seen === liveSeen) return; liveSeen = seen;
  if (tab !== 'live') return;
  const el = $('#live');
  if (!j.live) {
    let m = null; if (S.hasKey && S.games) { m = kits.get('home' + S.games); if (!m) { try { m = await api('matches?role=&ranked=0'); kits.set('home' + S.games, m); } catch {} } if (tab !== 'live') return; }
    const solo = (S.leagues || []).find(l => l.queue === 'RANKED_SOLO_5x5'), top = m?.analysis.champs[0]?.champ || (S.styles?.T || '').slice(6), last = m?.matches.slice(0, 20) || [], n = solo ? solo.wins + solo.losses : 0;
    render(el, `<div class="home"><h2>${j.msg ? 'Partida escondida' : 'Pronto para a próxima'}</h2><p class="lead">${esc(j.msg) || (S.noLive && !S.hasKey ? 'Ligue o reconhecimento em Ajustes, Automático.' : 'Quando a partida começar, esta tela abre sozinha com os dez campeões, as rotas e as suas runas.')}</p>
      ${solo ? `<div class="rank">${tierPic(solo.tier)}<div><b>${TIER[solo.tier] || solo.tier} ${solo.rank}</b><span>${solo.lp} PdL, ${pc(solo.wins, n)} de vitória em ${int(n)} jogos</span></div></div>` : ''}
      ${last.length ? `<div class="form">${last.slice().reverse().map(x => `<i class="${x.win ? 'w' : ''}" title="${esc(nm(x.champ))}: ${x.win ? 'vitória' : 'derrota'}"></i>`).join('')}<span>${last.filter(x => x.win).length} vitórias nas últimas ${last.length}</span></div>` : ''}
      ${S.hasKey ? `<p class="acts"><button class="btn main" id="ln">Conferir agora</button>${j.at ? `<span class="dim">Última consulta à Riot às ${new Date(j.at).toLocaleTimeString('pt-BR')}</span>` : ''}</p>` : `<p class="acts"><button class="btn main" data-go="cfg:conta">Conectar com a Riot</button></p>`}</div>
      ${goalCard(S.goal, true)}${m?.analysis.champs.length ? `<h2>Seus campeões</h2><div class="cards">${m.analysis.champs.slice(0, 5).map(c => `<button class="card" data-key="c-${c.champ}" data-runes="${c.champ}"><i class="ph" style="${bgArt(c.champ)}"></i><span><b>${esc(nm(c.champ))}</b><small>${pc(c.w, c.n)} em ${pl(c.n, 'jogo', 'jogos')}</small></span></button>`).join('')}</div>` : ''}`); backdrop(top);
    el.onclick = e => { const b = e.target.closest('button'); if (b?.dataset.swap) swapGoal(); else if (b?.dataset.runes) { B = {champ: b.dataset.runes, role: (C[b.dataset.runes].pos || 'T')[0]}; go('build'); } else if (b?.dataset.go) go(b.dataset.go); };
    if ($('#ln')) $('#ln').onclick = async () => { await api('live/now', {}).catch(() => {}); toast('Conferindo com a Riot'); setTimeout(() => { if (tab === 'live') drawLive(); }, 1800); }; return;
  }
  const by = (a, r) => j.live.players.find(p => p.ally === a && p.role === r), me = j.live.players.find(p => p.me);
  backdrop(me?.champ);
  const opp = me && by(false, me.role);
  el.onclick = null;
  render(el, `<h2 class="big2">${me ? `Você está de ${esc(nm(me.champ))}, ${RN[me.role].toLowerCase()}${opp ? `, contra ${esc(nm(opp.champ))}` : ''}` : `${QUEUE[j.live.queue] || 'Partida'} em andamento`}</h2><p class="dim">${j.live.partial ? `Campeões e rotas informados pelo próprio jogo. ${esc(j.msg) || (S.hasKey ? j.live.players.filter(p => p.hidden).length > 5 ? '' : `Elo, maestria e jogos recentes são públicos.${j.live.loading ? ' Ainda buscando, seu oponente de rota primeiro.' : ''}` : 'Coloque sua chave da Riot em Ajustes para ver elo e jogos recentes.')}` : 'Dados públicos de antes da partida.'}${j.live.loading ? ' Ainda buscando os jogos recentes, seu oponente de rota primeiro.' : ''}${j.live.partial ? '' : ' Rotas do jogo, ou deduzidas pelos campeões.'}${j.live.unknown ? ' Você está com o nome oculto, então não dá para saber qual lado é o seu: o time azul está à esquerda.' : ''}</p>` +
    (j.live.partial && j.live.players.filter(p => p.hidden).length > 1 ? `<div class="ask"><b>Faltam os dados dos outros jogadores</b><p>A Riot ainda não entregou esta partida pela sua conta. ${S.client ? 'O app também está perguntando pelos outros jogadores dela, a cada minuto.' : 'O app pode procurar a mesma partida pelos outros jogadores dela, se você deixar ele ler o cliente do LoL.'} Se nada aparecer, desligue no LoL a opção do Modo Streamer que esconde o nome dos outros jogadores: aí o app busca cada um direto pelo nick.</p><div>${S.client ? '' : '<button class="btn main" id="lcli">Ligar a leitura do cliente</button>'}<button class="btn" id="diag">Copiar diagnóstico</button></div></div>` : '') +
    (S.goal ? `<p class="mg"><small>Sua meta</small><b>${esc(S.goal.text)}</b></p>` : '') + ROLES.map(([r, n]) => { const l = j.lanes.find(x => x.role === r); return `<div class="lane">${livePlayer(by(true, r), 0, j.live.partial)}<div class="vs2">${rolePic(r)}${l && l.n >= 8 ? `<strong>${p1(l.wr)}</strong><span>${j.live.unknown ? 'para o azul' : 'para o seu lado'}<br>${int(l.n)} jogos${cf(l.conf)}</span>` : `<span>${n}<br>sem amostra</span>`}</div>${livePlayer(by(false, r), 1, j.live.partial)}</div>`; }).join('') +
    `<div id="lkit" data-keep></div><div class="two" style="margin-top:24px"><div><h2>Para a sua rota</h2>${j.tips.map(t => `<p class="note">${esc(t.text)}${cf(t.conf)}</p>`).join('') || '<p class="dim">Ainda sem partidas suficientes para uma dica confiável.</p>'}</div>
     <div>${me && by(false, me.role) ? `<h2>Sua nota contra ${esc(nm(by(false, me.role).champ))}</h2><textarea id="lv" placeholder="Ex.: respeitar o nível 2">${esc(S.notes?.['vs:' + by(false, me.role).champ])}</textarea><p style="margin-top:10px"><button class="btn" id="lb">Ver runas e build</button></p>` : ''}</div></div>`);
  if (me) drawKit($('#lkit'), me.champ, me.role, Object.fromEntries(j.live.players.filter(p => !p.ally).map(p => [p.role, p.champ])));
  if ($('#lcli')) $('#lcli').onclick = async () => { try { await api('config', {client: true}); await poll(); await api('live/now', {}); toast('Ligado. Procurando a partida'); drawLive(); } catch (e) { toast(e.message); } };
  if ($('#diag')) $('#diag').onclick = () => copy(`Last Pick ${S.app}, patch ${S.version}, servidor ${S.platform}\nleitura do cliente: ${S.client ? S.clientSt : 'desligada'}\njogadores com nome no jogo: ${j.live.players.filter(p => !p.hidden).length} de 10\n${(j.log || []).join('\n')}`, 'Diagnóstico copiado. Ele não tem nomes nem a sua chave.');
  $('#lkit').onclick = e => { const b = e.target.closest('[data-runes]'); if (b) { B = {champ: b.dataset.runes, role: b.dataset.rr}; go('build'); } };
  if ($('#lv')) { $('#lv').onchange = e => saveNote('vs:' + by(false, me.role).champ, e.target.value); $('#lb').onclick = () => { B = {champ: me.champ, role: me.role}; F.foes = Object.fromEntries(j.live.players.filter(p => !p.ally).map(p => [p.role, p.champ])); go('build'); }; }
}

/* ---------- runas e build ---------- */
let B = {champ: 'gangplank', role: 'T'}, bres = null, src = 'elo', page = -1;
async function drawBuild() {
  if (!C[B.champ]) B.champ = D.champs[0].key;
  const el = $('#build');
  backdrop(B.champ);
  render(el, `<div class="hero"><i class="ph" data-key="h-${B.champ}" style="${bigArt(B.champ)}"></i><div><h2>${esc(nm(B.champ))}</h2><div class="roles">${ROLES.map(([r, n]) => `<button data-role="${r}" aria-pressed="${r === B.role}">${rolePic(r)}${n}</button>`).join('')}</div></div><div class="find"><input placeholder="Trocar de campeão" autocomplete="off" spellcheck="false" aria-label="Trocar de campeão"><div class="drop" data-keep hidden></div></div></div><div id="bb" data-keep></div>`);
  search($('.find', el), k => { B.champ = k; const p = C[k].pos; if (p && !p.includes(B.role)) B.role = p[0]; page = -1; drawBuild(); });
  const want = B.champ + B.role; let got;
  try { got = await api('build', {...B, foes: F.foes}); } catch (e) { toast(e.message); return; }
  if (want !== B.champ + B.role) return; bres = got;
  src = bres.elo.n >= 10 || !bres.mine.n ? 'elo' : 'mine'; page = -1;
  bodyBuild();
  el.onclick = e => {
    const b = e.target.closest('button'); if (!b) return;
    if (b.dataset.role) { B.role = b.dataset.role; page = -1; drawBuild(); }
    else if (b.dataset.src) { src = b.dataset.src; page = -1; bodyBuild(); }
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
  if (!s.n) { render($('#bb'), tabs + `<p>${src === 'elo' ? (S.hasKey ? `Nenhuma partida de ${esc(nm(B.champ))} ${B.role === 'S' ? 'suporte' : 'nesta rota'} apareceu na coleta ainda. Deixe o app aberto que ela continua sozinha.` : 'Coloque sua chave da Riot em Ajustes para começar a juntar builds do seu elo.') : 'Você ainda não jogou com ele nesta rota.'}</p>`); return; }
  const best = bestPage(s.runes); if (page < 0 || page >= s.runes.length) page = best.i;
  const warn = s.n >= 30 ? `<p>${p1(s.w / s.n)} de vitória em ${int(s.n)} jogos${cf(lvl(s))}</p>` : s.n < 30 ? `<p class="dim">Amostra pequena: use como ideia, não como regra.</p>` : '';
  render($('#bb'), tabs + warn + `<div class="two"><div><h2>Runas</h2><div class="pages">${s.runes.map((r, i) => { const v = r.key.split(','); return `<button data-page="${i}" aria-pressed="${i === page}">${rn[v[1]] ? img('/img/rune/' + rn[v[1]].icon) : ''}${rn[v[5]] ? `<img class="sub" src="/img/rune/${esc(rn[v[5]].icon)}" alt="">` : ''}<span>${esc(rn[v[1]]?.name || 'Página')} com ${esc(rn[v[5]]?.name || '')}<br>${pl(r.n, 'jogo', 'jogos')}, vence ${pc(r.w, r.n)}${cf(lvl(r))}${i === best.i ? `<br><em>${best.sure ? 'A que mais vence' : 'A mais usada'}</em>` : ''}</span></button>`; }).join('')}</div>${s.runes.length ? runeTree(s.runes[page].key) : ''}
    <h2 style="margin-top:22px">Feitiços</h2><div class="seq">${s.spells.map(x => `<div class="it">${spells(x.key)}<span><b>${x.key.split(',').map(i => SPELL[i]?.[1] || i).join(' e ')}</b>${pl(x.n, 'jogo', 'jogos')}</span></div>`).join('')}</div></div>
   <div>${bres.notes.length || by.versus.length ? `<h2>Contra este time</h2>${by.versus.length ? `<div class="items">${by.versus.map(x => `<div class="it">${itemPic(x.id)}<span><b>${esc(D.items[x.id]?.name)}</b>${Math.round(x.pick * 100)}% compram contra ${esc(x.label)}<br>nos outros jogos, ${Math.round(x.usual * 100)}% (${int(x.n)} jogos)</span></div>`).join('')}</div>` : ''}${bres.notes.map(n => `<p class="note">${esc(n)}</p>`).join('')}<br>` : ''}
    ${by.n >= 5 ? `<h2>Ordem de compra</h2><p class="dim">${pl(by.n, 'partida', 'partidas')} com a compra minuto a minuto${cf(lvl(by))}. Cada item é comparado só com quem chegou ao mesmo ponto, para item caro não parecer melhor do que é.</p>
     <div class="slots">${by.slots.map((v, i) => `<div><h3>${i + 1}º item</h3>${v.map(slotIt).join('') || '<span class="dim">Sem dados</span>'}</div>`).join('')}</div>
     <div class="slots two2"><div><h3>Botas</h3>${by.boots.map(slotIt).join('') || '<span class="dim">Sem dados</span>'}</div><div><h3>Início</h3>${by.starts.map(x => `<div class="it">${x.key.split(',').map(i => itemPic(+i, 's')).join('')}<span>${Math.round(100 * x.n / by.n)}%</span></div>`).join('') || '<span class="dim">Sem dados</span>'}<h3 style="margin-top:14px">Habilidades</h3>${by.skills.map(x => `<p style="margin:0 0 4px"><b>${x.key.split('').join(' depois ')}</b> <span class="dim">em ${pl(x.n, 'jogo', 'jogos')}</span></p>`).join('') || '<span class="dim">Sem dados</span>'}</div></div>` : `<p class="dim">A ordem de compra aparece depois de 5 partidas com ele (${by.n} até agora). O app dá prioridade aos campeões que você abre aqui.</p>`}
    ${s.supp.length ? `<h2>Item de suporte</h2><div class="items">${s.supp.map(it).join('')}</div>` : ''}
    <details class="rd" ${by.n >= 5 ? '' : 'open'}><summary>Itens no fim da partida</summary><p class="dim">Aqui a vitória engana: quem está ganhando completa mais itens.</p><div class="items">${[...s.boots, ...s.items].map(it).join('') || '<span class="dim">Sem dados</span>'}</div></details>
    <button class="btn main" id="cp">Copiar conjunto para a loja</button><p class="dim" style="margin-top:8px">Depois, no cliente do LoL, abra Coleção, Itens, e importe o conjunto colando o texto.</p></div></div>`);
}
function itemSet() {
  const s = bres[src], by = src === 'elo' ? bres.buy : bres.myBuy, blocks = [];
  const bl = (type, ids) => { if (ids.length) blocks.push({type, items: ids.map(id => ({id: String(id), count: 1}))}); };
  const st = by.starts[0] ? by.starts[0].key.split(',').map(Number) : bres.start;
  bl('Início', st); bl('Item de suporte', s.supp.map(x => x.id));
  if (by.n >= 5) { by.slots.forEach((v, i) => bl(`${i + 1}º item`, v.map(x => x.id))); bl('Botas', by.boots.map(x => x.id)); bl('Contra este time', by.versus.map(x => x.id)); }
  else { bl('Botas', s.boots.map(x => x.id)); bl('Mais usados', s.items.map(x => x.id)); }
  return {title: `Last Pick ${nm(B.champ)} ${RN[B.role]}`, associatedMaps: [11], associatedChampions: [C[B.champ].id], blocks};
}

/* ---------- partidas ---------- */
let G = {role: '', ranked: false}, gres = null, hot = '', shown = 20;
const P = (x, y) => [x / 100, 149 - y / 100];
function map(deaths, hl, times) {
  const L = d => `<path d="${d}" fill="none" stroke="var(--chalk)" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" filter="url(#ch)"/>`;
  return `<svg class="map" viewBox="0 0 149 149" role="img" aria-label="Mapa com ${deaths.length} mortes"><defs><filter id="ch" x="-20%" y="-20%" width="140%" height="140%"><feTurbulence baseFrequency=".55" numOctaves="2" seed="4"/><feDisplacementMap in="SourceGraphic" scale="1.5"/></filter></defs>
  <path d="M12 26 Q48 52 74 76 T124 124" fill="none" stroke="var(--river)" stroke-width="13" stroke-linecap="round"/>
  ${L('M14 116 L14 26 Q14 14 27 14 L116 14')}${L('M33 134 L122 134 Q135 134 135 121 L135 33')}${L('M36 113 L113 36')}${L('M5 109 A36 36 0 0 1 40 144')}${L('M109 5 A36 36 0 0 0 144 40')}
  <text x="6" y="128" fill="var(--ally)" font-size="6" font-weight="700">sua base</text>
  ${deaths.map(d => { const [x, y] = P(d.x, d.y), on = !hl || (hl === 'early' ? d.t < 840 : (d.why || []).includes(hl)); return on || times ? `<g stroke="${hl && on ? 'var(--mark)' : 'var(--text)'}" stroke-width="1.5" stroke-linecap="round" opacity="${deaths.length > 60 && !hl ? .55 : .92}"><path d="M${x - 2} ${y - 2}l4 4m0-4l-4 4"/>${times ? `<text x="${x + 3.5}" y="${y + 2}" font-size="5.6" stroke="none" fill="var(--text)">${mmss(d.t)}</text>` : ''}</g>` : ''; }).join('')}</svg>`;
}
/* gráficos pequenos, uma medida em cada: a semana no eixo, o valor na dica */
function ticks(lo, hi) {
  if (hi - lo < 1e-9) { lo -= 1; hi += 1; }
  const raw = (hi - lo) / 2, p = 10 ** Math.floor(Math.log10(raw)), step = [1, 2, 2.5, 5, 10].map(x => x * p).find(x => x >= raw) || 10 * p;
  const a = Math.floor(lo / step) * step, out = []; for (let v = a; v < hi + step * .999; v += step) out.push(+v.toFixed(6)); return out;
}
function lines(id, pts, show) { // pts: {x: rótulo, v, sub, thin}
  const W = 340, H = 142, l = 44, b = 20, top = 10, got = pts.map((p, i) => [p, i]).filter(q => q[0].v != null), vs = got.map(q => q[0].v), t = ticks(Math.min(...vs), Math.max(...vs)), lo = t[0], hi = t[t.length - 1];
  const x = i => l + 8 + i * (W - l - 24) / Math.max(1, pts.length - 1), y = v => top + (H - b - top) * (1 - (v - lo) / (hi - lo)), w = (W - l - 24) / Math.max(1, pts.length - 1), every = Math.ceil(pts.length / 4);
  return `<svg class="ln" data-ln="${id}" viewBox="0 0 ${W} ${H}" width="100%" role="img" aria-label="${got.map(q => `${q[0].x}: ${show(q[0].v)}`).join('; ')}">
    <g class="ax">${t.map(v => `<line x1="${l}" x2="${W - 8}" y1="${y(v)}" y2="${y(v)}"/><text x="${l - 6}" y="${y(v) + 4}" text-anchor="end">${show(v, true)}</text>`).join('')}${pts.map((p, i) => (pts.length - 1 - i) % every ? '' : `<text x="${x(i)}" y="${H - 4}" text-anchor="middle">${p.x}</text>`).join('')}</g>
    <polyline points="${got.map(([p, i]) => `${x(i).toFixed(1)},${y(p.v).toFixed(1)}`).join(' ')}"/>
    ${got.map(([p, i]) => `<circle cx="${x(i).toFixed(1)}" cy="${y(p.v).toFixed(1)}" r="4" class="${p.thin ? 'thin' : ''}"/>`).join('')}
    ${got.map(([p, i]) => `<rect tabindex="0" x="${(x(i) - Math.max(12, w / 2)).toFixed(1)}" y="0" width="${Math.max(24, w).toFixed(1)}" height="${H - b}" data-x="${x(i).toFixed(1)}" data-v="${esc(show(p.v))}" data-s="${esc(p.sub)}"/>`).join('')}<line class="hair" y1="${top}" y2="${H - b}" hidden/></svg>`;
}
let tipEl; // uma dica só, movida entre os gráficos
function chartTip(e) {
  const t = e.target.closest?.('.ln rect'); $$('.hair').forEach(h => h.setAttribute('hidden', ''));
  tipEl ||= document.body.appendChild(Object.assign(document.createElement('div'), {id: 'tip', hidden: true}));
  if (!t || e.type === 'focusout') { tipEl.hidden = true; return; }
  const h = $('.hair', t.ownerSVGElement), q = t.getBoundingClientRect(); h.setAttribute('x1', t.dataset.x); h.setAttribute('x2', t.dataset.x); h.removeAttribute('hidden');
  const st = document.createElement('b'), sp = document.createElement('span'); st.textContent = t.dataset.v; sp.textContent = t.dataset.s; tipEl.replaceChildren(st, sp); tipEl.hidden = false;
  const w = tipEl.offsetWidth; tipEl.style.left = Math.max(8, Math.min(innerWidth - w - 12, q.left + q.width / 2 - w / 2)) + 'px'; tipEl.style.top = Math.max(8, q.top - tipEl.offsetHeight - 6) + 'px';
}
for (const ev of ['pointerover', 'focusin', 'focusout']) document.addEventListener(ev, chartTip);
addEventListener('scroll', () => { if (tipEl) tipEl.hidden = true; }, {passive: true});
const dm = t => new Date(t).toLocaleDateString('pt-BR', {day: '2-digit', month: '2-digit'});
const lpName = v => { if (v >= 2800) return `Mestre ${v - 2800} PdL`; const d = Math.floor(v / 100); return `${Object.values(TIER)[d >> 2]} ${['IV', 'III', 'II', 'I'][d & 3]}, ${v % 100} PdL`; };
const lpShort = v => v >= 2800 ? 'Mestre' : `${Object.values(TIER)[Math.floor(v / 400)]?.slice(0, 3)} ${['IV', 'III', 'II', 'I'][Math.floor(v / 100) & 3]}`;
const METRICS = [['deaths', 'Mortes por partida', 1, 'Mortes por partida', 1], ['csm', 'Farm por minuto', 1, 'Farm por minuto', 0], ['gold15', 'Ouro contra a rota aos 15 min', 0, 'Ouro contra a rota aos 15', 0], ['kp', 'Participação em abates', 0, 'Participação em abates', 0], ['err', 'Erros por partida', 1, '', 1]];
function evolution(res) {
  const W = res.weeks || [], days = new Map();
  for (const p of res.pdl || []) if (p.q === 'RANKED_SOLO_5x5') days.set(new Date(p.t).toDateString(), p);
  const card = (t, body, cap) => `<figure><figcaption><b>${t}</b>${cap || ''}</figcaption>${body}</figure>`, un = k => k === 'kp' ? '%' : '';
  const cards = METRICS.map(([k, name, dec, lbl, low]) => {
    if (W.filter(w => w[k] != null).length < 2) return '';
    const t = res.analysis.trends.find(t => t.label === lbl), f = v => (k === 'gold15' && v > 0 ? '+' : '') + (k === 'gold15' ? int(Math.round(v)) : num(v, dec)) + un(k);
    let cap = ''; if (t) { const d = +t.now.toFixed(t.dec) - +t.prev.toFixed(t.dec); cap = `<span class="${!d || !t.real ? '' : d > 0 !== !!low ? 'good' : 'bad'}">${!d ? `${f(t.now)}, igual às ${res.analysis.trendN} anteriores` : `De ${f(t.prev)} para ${f(t.now)} nas últimas ${res.analysis.trendN}${t.real ? '' : ', variação normal'}`}</span>`; }
    return card(name, lines(k, W.map(w => ({x: dm(w.start), v: w[k], thin: w.n < 3, sub: `Semana de ${dm(w.start)}, ${pl(w.n, 'partida', 'partidas')}`})), f), cap);
  }).join('');
  const lp = [...days.values()], lpc = lp.length > 1 ? card('PdL na solo/duo', lines('pdl', lp.slice(-30).map(p => ({x: dm(p.t), v: p.v, sub: `${dm(p.t)}, ${p.w} V ${p.l} D`})), (v, ax) => ax ? lpShort(v) : lpName(v)), `<span>${lpName(lp[lp.length - 1].v)}</span>`) : '';
  if (!cards && !lpc) return '<h2>Sua evolução</h2><p class="dim" style="margin-bottom:28px">Aparece quando houver partidas em pelo menos 2 semanas.</p>';
  return `<h2>Sua evolução</h2><p class="dim">Cada ponto é uma semana. Ponto vazado tem menos de 3 partidas e diz pouco.${lpc ? '' : ' O gráfico de PdL começa a contar agora e aparece no segundo dia com partidas.'}</p><div class="evo">${cards}${lpc}</div>
    <details class="rd evt"><summary>Ver em tabela</summary><table><tr><th>Semana</th><th class="n">Partidas</th><th class="n">Vitórias</th>${METRICS.map(m => `<th class="n">${m[1]}</th>`).join('')}</tr>${W.filter(w => w.n).reverse().map(w => `<tr><td>${dm(w.start)}</td><td class="n">${w.n}</td><td class="n">${w.w}</td>${METRICS.map(([k, , dec]) => `<td class="n">${w[k] == null ? '' : num(w[k], dec) + un(k)}</td>`).join('')}</tr>`).join('')}</table></details>`;
}
/* meta: um erro de cada vez */
const goalDots = g => `<span class="gd" role="img" aria-label="${g.streak} de 3 seguidas">${[0, 1, 2].map(i => `<i class="${i < g.streak ? 'on' : ''}"></i>`).join('')}</span>`;
const goalCard = (g, swap) => !g ? '' : `<div class="goal"><div><small>Sua meta</small><b>${esc(g.text)}</b><span>${esc(g.tip)}</span></div><div class="gs">${goalDots(g)}<span>${g.of ? `Cumprida em ${g.hits} de ${pl(g.of, 'partida', 'partidas')}` : 'Começa na próxima partida'}<br>3 seguidas e o app passa para a próxima</span>${swap ? '<button class="link" data-swap="1">Trocar meta</button>' : ''}</div></div>`;
async function swapGoal() { try { S.goal = (await api('goal', {next: true})).goal; gkey = ''; toast('Meta trocada'); if (tab === 'games') drawGames(); else drawLive(); } catch (e) { toast(e.message); } }
async function openSummary(id, again) {
  let j; try { j = await api('summary?id=' + encodeURIComponent(id)); } catch (e) { if (!again) toast(e.message); return; }
  const m = j.match, s = j.summary, g = s.goal, d = $('#dlg'), lp = s.lp == null ? '' : `<strong class="${s.lp >= 0 ? 'good' : 'bad'}">${s.lp > 0 ? '+' : s.lp < 0 ? '−' : ''}${Math.abs(s.lp)}</strong><span>PdL</span>`;
  d.innerHTML = `<div class="sum"><div class="st ${m.win ? 'w' : ''}"><i class="ph" style="${bigArt(m.champ)}"></i><div><small>${m.win ? 'Vitória' : 'Derrota'} em ${mmss(m.dur)}, ${QUEUE[m.queue] || ''}</small><h2>${esc(nm(m.champ))} <em>contra ${esc(nm(m.opp))}</em></h2><p>${m.k}/${m.d}/${m.a}, ${num(m.cs / (m.dur / 60))} de farm por minuto, ${Math.round(m.kp * 100)}% dos abates</p></div><div class="pts">${lp}</div></div>
    ${s.won ? `<p class="won"><b>Meta cumprida 3 vezes seguidas:</b> ${esc(s.won)}. A próxima está aqui embaixo.</p>` : ''}
    <div class="dg"><div><h3>${s.faults.length ? 'O que rever' : 'Partida limpa'}</h3>${s.faults.length ? s.faults.map(f => `<div class="flt"><b>${esc(f.title)}</b>${f.why ? `<span>${esc(f.why)}</span>` : ''}<p>${esc(f.tip)}</p></div>`).join('') : '<p>Nenhum dos erros que o app acompanha apareceu.</p>'}</div>
    <div>${s.moments.length ? `<h3>Contra ${esc(nm(m.opp))}</h3>${s.moments.map(t => `<p class="note">${esc(t)}</p>`).join('')}` : ''}${s.good.length ? `<h3 style="margin-top:18px">O que foi bem</h3>${s.good.map(t => `<p class="note ok">${esc(t)}</p>`).join('')}` : ''}</div></div>
    ${g ? `<div class="goal"><div><small>${s.won ? 'Sua próxima meta' : g.here === 'ok' ? 'Meta cumprida nesta partida' : g.here === 'no' ? 'A meta escapou nesta' : 'Meta para a próxima'}</small><b>${esc(g.text)}</b><span>${esc(g.tip)}</span></div><div class="gs">${goalDots(g)}<span>${g.streak ? `${pl(g.streak, 'seguida', 'seguidas')} de 3` : g.of ? `Cumprida em ${g.hits} de ${g.of}` : 'Começa na próxima'}</span></div></div>` : ''}
    <div class="acts sb"><button class="btn main" id="x">Fechar</button><button class="btn" id="full">Ver a partida completa</button></div></div>`;
  $('#x').onclick = () => d.close(); $('#full').onclick = () => { d.close(); openMatch(m); };
  d.onclick = e => { if (e.target === d) d.close(); };
  if (!d.open) d.showModal();
  d.dataset.sum = id;
  if (s.lp == null && !again && Date.now() - m.when < 7200000 && QUEUE[m.queue]) setTimeout(() => { if (d.open && d.dataset.sum === id && $('.sum', d)) openSummary(id, true); }, 45000); // os PdL chegam um pouco depois
}
let gkey = '';
async function drawGames() {
  const key = JSON.stringify([G, hot, shown, S.riotId, S.games, S.syncDone < S.syncTotal && S.syncDone, S.eloGames / 50 | 0, S.goal]);
  if (key === gkey) { backdrop(gres.analysis.champs[0]?.champ); return; } // nada mudou desde a última vez
  try { gres = await api(`matches?role=${G.role}&ranked=${G.ranked ? 1 : 0}`); } catch (e) { toast(e.message); return; }
  if (tab !== 'games') return;
  gkey = key;
  const a = gres.analysis, el = $('#games'); backdrop(a.champs[0]?.champ);
  const head = `<div class="roles"><button data-role="" aria-pressed="${!G.role}">Todas as rotas</button>${ROLES.map(([r, n]) => `<button data-role="${r}" aria-pressed="${r === G.role}">${rolePic(r)}${n}</button>`).join('')}<label class="chk" style="margin:0 0 0 10px"><input type="checkbox" id="rk" ${G.ranked ? 'checked' : ''}>Só ranqueadas</label></div>`;
  const syncing = S.syncDone < S.syncTotal ? `<p class="dim">Lendo suas partidas: ${S.syncDone} de ${S.syncTotal}. A análise vai melhorando enquanto isso.</p>` : '';
  if (!a.n) render(el, head + (syncing || `<p>${!S.hasKey ? 'Coloque sua chave da Riot e seu Riot ID em Ajustes para analisar suas partidas.' : 'Nenhuma partida com esse filtro.'}</p>`));
  else {
    const row = l => `<tr><td>${pic(l.champ, 's')}</td><td>${esc(nm(l.champ))}</td><td class="n">${l.w} V ${l.n - l.w} D</td><td class="n">${pc(l.w, l.n)}${cf(lvl(l))}</td></tr>`;
    render(el, head + syncing + (() => { const M = gres.matches, t = M.reduce((q, m) => [q[0] + m.k, q[1] + m.d, q[2] + m.a, q[3] + m.cs, q[4] + m.dur / 60], [0, 0, 0, 0, 0]); return `<div class="nums"><div><strong>${int(a.n)}</strong><span>partidas</span></div><div><strong>${pc(a.w, a.n)}</strong><span>de vitória</span></div><div><strong>${num((t[0] + t[2]) / Math.max(1, t[1]))}</strong><span>abates e assistências por morte</span></div><div><strong>${num(t[3] / Math.max(1, t[4]))}</strong><span>de farm por minuto</span></div></div>`; })() + `<div class="form" role="img" aria-label="${gres.matches.slice(0, 30).filter(m => m.win).length} vitórias nas últimas ${Math.min(30, a.n)}">${gres.matches.slice(0, 30).reverse().map(m => `<i class="${m.win ? 'w' : ''}" title="${esc(nm(m.champ))}: ${m.win ? 'vitória' : 'derrota'}"></i>`).join('')}<span class="dim">${gres.matches.slice(0, 30).filter(m => m.win).length} vitórias nas últimas ${Math.min(30, a.n)}</span></div>${goalCard(S.goal, true)}${evolution(gres)}<div class="ana"><div><h2>O que mais se repete nas derrotas</h2><p class="dim">As barras são a sua taxa de vitória. Só aparece o que dificilmente é coincidência; clique para ver no mapa.</p>
      ${a.patterns.length ? a.patterns.slice(0, 5).map(p => `<button class="pat" data-p="${p.id}" aria-pressed="${p.id === hot}"><span><b>${esc(p.title)}</b><span class="tip">${esc(p.tip)}</span><span class="meta">Confiança ${CONF[p.conf]}${cf(p.conf)}</span></span>${p.withWr < 0 ? `<span class="meta">Em ${p.games} das ${p.of} partidas em que você saiu na frente</span>` : `<span class="wb"><span>Acontece</span><i style="--v:${p.withWr * 100}%;--c:var(--foe)"></i><em>${Math.round(p.withWr * 100)}%</em><span></span><span>${pl(p.games, 'jogo', 'jogos')}</span><span></span><span>Não</span><i style="--v:${p.withoutWr * 100}%;--c:var(--good)"></i><em>${Math.round(p.withoutWr * 100)}%</em><span></span><span>${pl(p.of - p.games, 'jogo', 'jogos')}</span><span></span></span>`}</button>`).join('') : `<p>${a.n < 10 ? 'Ainda são poucas partidas para apontar um padrão com segurança.' : 'Nenhum erro se destaca nas derrotas com esse filtro.'}</p>`}</div>
      <div><h2>Onde você morre</h2>${map(a.deaths, hot === 'lead' || !['early', 'gank', 'alone', 'objective', 'bounty'].includes(hot) ? '' : hot)}<p class="dim" style="margin-top:8px;font-size:13px">${pl(a.deaths.length, 'morte', 'mortes')}. O mapa está sempre virado para a sua base ficar embaixo.</p></div></div>
     ${gres.bench.length ? `<h2>Onde dá para ganhar mais</h2><p class="dim">Sua média comparada com ${int(S.eloGames)} partidas do seu elo. Jogar melhor nesses números anda junto com vencer, mas não garante a vitória.</p><table style="margin-bottom:34px"><tr><th></th><th class="n">Você</th><th class="n">Quem joga assim vence</th><th class="n">Próxima faixa</th><th class="n">Quem chega lá vence</th><th>Confiança</th></tr>${gres.bench.slice(0, 5).map(t => `<tr><td>${rolePic(t.role)}${RN[t.role]}: ${esc(t.label.toLowerCase())}</td><td class="n">${num(t.mine, t.dec)} <span class="dim">(${pl(t.myN, 'jogo', 'jogos')})</span></td><td class="n">${p1(t.wr)} <span class="dim">em ${int(t.n)}</span></td><td class="n">${num(t.goalLo, t.dec)} a ${num(t.goalHi, t.dec)}</td><td class="n good">${p1(t.goalWr)} <span class="dim">em ${int(t.goalN)}</span></td><td>${CONF[t.conf]}${cf(t.conf)}</td></tr>`).join('')}</table>` : ''}
     <div class="cols"><div>${a.avgs.length ? `<h2>Você e seus oponentes de rota</h2><table><tr><th></th><th class="n">Você</th><th class="n">Eles</th></tr>${a.avgs.map(t => `<tr><td>${esc(t.label)}</td><td class="n ${t.me >= t.opp ? 'good' : 'bad'}">${num(t.me)}</td><td class="n">${num(t.opp)}</td></tr>`).join('')}</table>` : ''}</div>
       <div><h2>Seus campeões</h2><table>${a.champs.slice(0, 8).map(row).join('')}</table></div>
       <div><h2>Oponentes difíceis</h2>${a.hard.length ? `<table>${a.hard.slice(0, 8).map(row).join('')}</table>` : '<p class="dim">Nenhum oponente de rota enfrentado 3 vezes ou mais está te vencendo.</p>'}</div></div>
     <h2>Partidas</h2>${gres.matches.slice(0, shown).map(m => `<button class="g ${m.win ? 'w' : ''}" data-key="m-${esc(m.id)}" data-m="${esc(m.id)}"><i></i>${pic(m.champ)}<span class="vs"><span><b>${esc(nm(m.champ))}</b><small>contra ${esc(nm(m.opp))}</small></span>${pic(m.opp, 's')}</span><span>${m.k}/${m.d}/${m.a}<small>${rolePic(m.role)}${RN[m.role]}</small></span><span>${num(m.cs / (m.dur / 60))}/min<small>${m.cs} de farm</small></span><span class="mi">${spells(m.spells)}<i></i>${bag(m)}</span><span class="fl">${(m.flags || []).slice(0, 1).map(f => esc(D.flags[f].Title)).join('')}</span><span>${m.win ? 'Vitória' : 'Derrota'}<small>${new Date(m.when).toLocaleDateString('pt-BR', {day: '2-digit', month: '2-digit'})}</small></span></button>`).join('')}${gres.matches.length > shown ? '<p style="margin-top:14px"><button class="btn" id="more">Mostrar mais</button></p>' : ''}`);
  }
  el.onclick = e => {
    const b = e.target.closest('button'); if (!b) return;
    if ('role' in b.dataset) { G.role = b.dataset.role; hot = ''; shown = 20; drawGames(); }
    else if (b.dataset.p) { hot = hot === b.dataset.p ? '' : b.dataset.p; drawGames(); }
    else if (b.dataset.m) openMatch(gres.matches.find(m => m.id === b.dataset.m));
    else if (b.dataset.swap) swapGoal();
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
  return `<svg viewBox="0 0 ${W} ${H}" width="100%" role="img" aria-label="Diferença de ouro por minuto contra o oponente de rota"><g font-size="11.5" fill="var(--dim)">${[top, 0, -top].map(v => `<line x1="${l}" x2="${W - 8}" y1="${y(v)}" y2="${y(v)}" stroke="${v ? 'var(--rule)' : 'var(--chalk)'}"/><text x="${l - 7}" y="${y(v) + 4}" text-anchor="end">${v > 0 ? '+' : ''}${int(v)}</text>`).join('')}${g.map((_, i) => i && i % 5 === 0 ? `<text x="${x(i)}" y="${H - 5}" text-anchor="middle">${i} min</text>` : '').join('')}</g>
   <polyline points="${pts}" fill="none" stroke="var(--mark)" stroke-width="2.2" stroke-linejoin="round"/>${g.map((v, i) => `<rect x="${x(i) - 6}" y="0" width="12" height="${H - b}" fill="transparent"><title>${i} min: ${v > 0 ? '+' : ''}${int(v)} de ouro</title></rect>`).join('')}</svg>`;
}
function openMatch(m) {
  const d = $('#dlg'), dz = (m.deaths || []).map(x => m.blue ? x : {...x, x: 14870 - x.x, y: 14980 - x.y});
  d.innerHTML = `<div class="dh">${pic(m.champ, 'l')}<div><h2 style="margin:0">${esc(nm(m.champ))} contra ${esc(nm(m.opp))}</h2><span class="dim">${m.win ? 'Vitória' : 'Derrota'} em ${mmss(m.dur)}, ${QUEUE[m.queue] || ''}, ${m.k}/${m.d}/${m.a}, ${Math.round(m.kp * 100)}% de participação</span></div><button class="btn" id="rs">Resumo</button><button class="btn" id="x">Fechar</button></div>
   <div class="teamline">${[m.champ, ...(m.allies || [])].map(c => pic(c, 's')).join('')}<span class="dim">contra</span>${(m.foes || []).map(c => pic(c, 's')).join('')}<i></i>${spells(m.spells)}<i></i>${bag(m)}</div>
   <div class="dg"><div>${(m.goldDiff || []).length > 1 ? `<h3>Ouro contra o oponente de rota</h3>${goldChart(m.goldDiff)}` : '<p>A Riot não tem a linha do tempo desta partida.</p>'}
     ${m.flags?.length ? `<h3 style="margin-top:16px">Pontos para rever</h3>${m.flags.map(f => `<p class="note"><b>${esc(D.flags[f].Title)}.</b> ${esc(D.flags[f].Tip)}</p>`).join('')}` : ''}
     ${m.buys?.length ? `<h3 style="margin-top:16px">Ordem dos itens</h3><div class="seq">${m.buys.map(b => `<span class="it">${itemPic(b.item, 's')}${mmss(b.t)}</span>`).join('')}</div>` : ''}
     ${m.runes ? `<details class="rd"><summary>Runas que você usou</summary>${runeTree(m.runes)}</details>` : ''}<h3 style="margin-top:14px">Sua anotação</h3><textarea id="mn" placeholder="O que você faria diferente?">${esc(S.notes?.['jogo:' + m.id])}</textarea></div>
    <div>${dz.length ? map(dz, '', true) + `<h3 style="margin-top:14px">Suas mortes</h3><ol class="d">${dz.map(x => `<li><b>${mmss(x.t)}</b>${x.by ? pic(x.by, 's') : ''}<span>${x.by ? 'Para ' + esc(nm(x.by)) + (x.n > 1 ? ` e mais ${x.n - 1}` : '') : 'Para torre, tropas ou monstro'}${(x.why || []).length ? '<br><span class="dim">' + x.why.map(w => WHY[w]).join('; ') + '</span>' : ''}</span></li>`).join('')}</ol>` : m.d ? '' : '<p>Você não morreu nesta partida.</p>'}</div></div>`;
  $('#x').onclick = () => d.close();
  $('#rs').onclick = () => { d.close(); openSummary(m.id); };
  $('#mn').onchange = e => saveNote('jogo:' + m.id, e.target.value);
  d.onclick = e => { if (e.target === d) d.close(); };
  d.showModal();
}

/* ---------- ajustes ---------- */
const SERVERS = {br1: 'Brasil', la1: 'América Latina Norte', la2: 'América Latina Sul', na1: 'América do Norte', euw1: 'Europa Oeste', eun1: 'Europa Nórdica e Leste', tr1: 'Turquia', ru: 'Rússia', me1: 'Oriente Médio', kr: 'Coreia', jp1: 'Japão', oc1: 'Oceania', sg2: 'Sudeste Asiático', tw2: 'Taiwan', vn2: 'Vietnã'};
const REG = `Last Pick is a free, non-commercial Windows companion app for League of Legends, for my own use. Source: https://github.com/KrulTepesk/last-pick

It shows my match history and post-game review, anonymous champion stats for my rank (win rates, runes, items, matchups), several champion options with reasons in champ select, and a card with public pre-game data (rank, mastery, recent ranked games) when my game starts.

Riot API: ACCOUNT-V1, LEAGUE-V4, CHAMPION-MASTERY-V4, SPECTATOR-V5 (only the game I am in), MATCH-V5. Static data: Data Dragon.

Local APIs, read-only:
- Live Client Data: activeplayername, gamestats (map number only), playerlist (champions, teams, positions, spells and the Riot IDs the game shows, looked up with ACCOUNT-V1).
- LCU, optional, off by default. GET only:
/lol-champ-select/v1/session: picks, bans, my position.
/lol-summoner/v1/current-summoner and /riotclient/region-locale: my own Riot ID and server.
/lol-gameflow/v1/session: only if SPECTATOR-V5 returns 404 for my PUUID while I am in a game. PUUIDs of that game are used to ask SPECTATOR-V5 for it, and only its answer is shown.

It never writes to the client or game: no auto-accept, pick, ban or rune import. No memory reading, screen capture, overlay, or tracking of cooldowns, timers, gold or positions. Players hidden by streamer mode stay hidden. The API key is entered by the user and stored encrypted on their PC.`;
const THEMES = [['petroleo', 'Petróleo', '#0d1a21', '#ffc44d', '#4ecbc4', '#ff7a66'], ['neon', 'Neon', '#0c0a1c', '#b794ff', '#22d3ee', '#ff4d8d'], ['sangue', 'Lua de sangue', '#160a0d', '#ff8a5c', '#6fc9d6', '#ff4b55'], ['noite', 'Noite azul', '#081226', '#7db4ff', '#57e0d0', '#ff7b9c'], ['floresta', 'Floresta élfica', '#0a1610', '#c9dd6a', '#5fd3a4', '#ff8763']];
function theme(t) {
  const x = THEMES.find(a => a[0] === t) || THEMES[0];
  if (document.documentElement.dataset.theme !== x[0]) { document.documentElement.dataset.theme = x[0]; api('titlebar', {color: x[2]}).catch(() => {}); }
}
const SECT = [['conta', 'Conta da Riot'], ['aparencia', 'Aparência'], ['auto', 'Automático'], ['fundo', 'Segundo plano'], ['estilo', 'Seu estilo'], ['elo', 'Partidas do elo'], ['pesa', 'O que pesa no draft'], ['versao', 'Versão'], ['regras', 'Regras da Riot']];
let sect = 'conta';
function drawCfg() {
  backdrop((S.styles?.T || 'champ:gangplank').slice(6) || 'gangplank');
  const st = S.styles || {}, opt = (r, v, t) => `<option value="${v}" ${(st[r] || '') === v ? 'selected' : ''}>${t}</option>`;
  const main = r => (st[r] || '').startsWith('champ:') ? st[r].slice(6) : '';
  const M = S.model || {}, u = S.update || {};
  const body = {
    conta: () => `<h2>${S.hasKey && S.riotId ? 'Conta da Riot' : 'Conecte sua conta para começar'}</h2><ol class="steps"><li>Abra o portal de desenvolvedores e entre com a sua conta Riot. <button class="link" id="portal">Abrir o portal no navegador</button></li><li>Para testar hoje, copie a chave de desenvolvimento da página inicial. Ela vence em 24 horas.</li><li>Para usar sempre, registre o app em Register Product, opção Personal API Key. <button class="link" id="reg">Copiar a descrição pronta</button></li></ol>
      <div class="f"><label for="k">Chave da Riot</label><input id="k" type="password" autocomplete="off" placeholder="${S.hasKey ? `Chave salva, termina em ${S.keyEnd}. Cole outra para trocar` : 'RGAPI-...'}"><small>Fica cifrada pelo Windows neste computador e só é enviada à própria Riot.</small></div>
      <div class="f"><label for="id">Seu Riot ID</label><input id="id" value="${esc(S.riotId)}" placeholder="Nome#TAG" spellcheck="false"> <button class="btn" id="det">Usar a conta aberta no LoL</button><small>Com o cliente aberto, o app descobre o nick e o servidor.${S.client ? ' Se você trocar de conta no LoL, ele acompanha.' : ''}</small></div>
      <div class="f"><label for="pf">Servidor</label><select id="pf">${Object.entries(SERVERS).map(([k, v]) => `<option value="${k}" ${k === S.platform ? 'selected' : ''}>${v}</option>`).join('')}</select></div>
      <button class="btn main" id="save">Salvar</button> ${S.hasKey ? '<button class="btn" id="forget">Apagar a chave</button>' : ''}`,
    aparencia: () => `<h2>Aparência</h2><p class="dim">O fundo acompanha o campeão que você está vendo em qualquer tema.</p><div class="themes">${THEMES.map(([k, n, a, m, c, f]) => `<button data-theme-id="${k}" aria-pressed="${document.documentElement.dataset.theme === k}" style="--a:${a};--m:${m};--c:${c};--f:${f}"><i></i><b>${n}</b></button>`).join('')}</div>`,
    auto: () => `<h2>Reconhecimento automático</h2><p>O app descobre sozinho o seu campeão, a sua rota, seus aliados e os inimigos. Ele só lê: não escolhe, não bane, não aceita fila e não muda nada no LoL.</p>
      <div class="opt"><label class="chk"><input type="checkbox" id="alive" ${S.noLive ? '' : 'checked'}><b>Durante a partida</b></label><p>Usa a API local do próprio jogo, documentada pela Riot. O app lê uma vez os campeões, times, rotas, feitiços e nicks, que já aparecem na tela de carregamento. Placar, ouro, itens e tempos ficam de fora.</p></div>
      <div class="opt"><label class="chk"><input type="checkbox" id="acli" ${S.client ? 'checked' : ''}><b>No cliente do LoL</b></label><p>Lê a seleção de campeões e qual conta está logada, para você não precisar digitar o nick. Na partida, ajuda a achar os dados quando a Riot não responde pela sua conta.</p><p>Usa a API do cliente. A Riot não dá suporte oficial a ela, então pode parar em qualquer atualização. A Riot também pede que o app esteja registrado e diga quais endereços usa. <button class="link" id="reg">Copie a descrição pronta</button> e cole no registro do app no <button class="link" id="portal">portal da Riot</button>.</p>${S.client ? `<p class="dim">${S.clientSt === 'on' ? 'Cliente do LoL encontrado.' : 'Cliente do LoL não encontrado. Ele precisa estar aberto.'}</p>` : ''}</div>
      <p class="dim">Na seleção, os nomes dos outros jogadores são ignorados. Na partida, o app busca os dados públicos só de quem aparece com nome no jogo. Quem usa o Modo Streamer continua oculto.</p>`,
    fundo: () => `<h2>Segundo plano</h2><p>Quanto mais tempo o app fica ligado, mais partidas do seu elo ele junta, e melhores ficam as runas, as builds e o draft. Fechado na bandeja, ele usa bem menos memória que com a janela aberta.</p>
      <div class="opt"><label class="chk"><input type="checkbox" id="tray" ${S.noTray ? '' : 'checked'}><b>Continuar na bandeja ao fechar a janela</b></label><p>O ícone fica perto do relógio. Um clique abre o app; o botão direito tem a opção Sair.</p></div>
      <div class="opt"><label class="chk"><input type="checkbox" id="boot" ${S.boot ? 'checked' : ''}><b>Abrir com o Windows, na bandeja</b></label><p>Começa sem janela, já juntando partidas.</p></div>
      <div class="opt"><label class="chk"><input type="checkbox" id="ntf" ${S.noNotify ? '' : 'checked'}><b>Mostrar avisos</b></label><p>Quando a partida for reconhecida, quando o resumo ficar pronto e quando sair versão nova. O Windows costuma segurar avisos durante jogos em tela cheia.</p></div>`,
    estilo: () => `<h2>Seu estilo por rota</h2><p class="dim">Só ajuda a ordenar as opções. Não conta como chance de vitória.</p>${ROLES.map(([r, n]) => `<div class="f"><label for="s${r}">${rolePic(r)}${n}</label><select id="s${r}" data-style="${r}">${opt(r, '', 'Qualquer coisa')}${opt(r, 'h', 'Hypercarry')}${opt(r, 'p', 'Proteger o time')}${opt(r, 'e', 'Iniciar luta')}${opt(r, 't', 'Tanque')}${opt(r, 'd', 'Mergulhar e matar rápido')}${opt(r, 'k', 'Dano de longe')}${opt(r, 's', 'Pressionar a lateral')}<optgroup label="Um campeão principal">${D.champs.map(c => `<option value="champ:${c.key}" ${main(r) === c.key ? 'selected' : ''}>${esc(c.name)}</option>`).join('')}</optgroup></select></div>`).join('')}`,
    elo: () => `<h2>Partidas do elo</h2><p>${int(S.eloGames)} partidas ranqueadas guardadas dos dois últimos patches. A coleta anda enquanto o app está aberto, inclusive na bandeja, dentro do limite da sua chave.</p>${Object.entries(TIER).slice(0, 7).map(([k, v]) => `<label class="chk"><input type="checkbox" data-tier="${k}" ${S.tiers.includes(k) ? 'checked' : ''}>${tierPic(k)}${v}</label>`).join('')}<label class="chk" style="margin-top:12px"><input type="checkbox" id="col" ${S.collect ? 'checked' : ''}>Coletar partidas do elo</label><small class="dim">Cada escolha de elos guarda a própria coleta.</small><p style="margin-top:12px"><button class="btn main" id="savet">Salvar elos</button></p>`,
    pesa: () => `<h2>O que pesa no draft</h2>${M.testN ? `<p>${M.learned ? `Aprendido com ${int(M.games)} partidas. Testei em ${int(M.testN)} que ficaram de fora: olhando só o draft, acertou o vencedor em <b>${p1(M.acc)}</b> (± ${num(M.margin * 100)}). No terço em que estava mais seguro, ${p1(M.topAcc)}.` : `Testei em ${int(M.testN)} partidas e a composição ainda não ajudou a prever o vencedor. Por isso ela não está pontuando; o app testa de novo conforme junta mais partidas.`} Acaso puro daria 50%, então trate como um empurrão: o jogo decide muito mais.</p>
      <table><tr><th>Fator</th><th class="n">Efeito</th><th>Confiança</th></tr>${M.factors.map((f, i) => `<tr><td>${esc(f.label)}</td><td class="n">${!f.used ? `<span class="dim">${i < 3 && !M.learned ? 'provisório' : 'não pesa'}</span>` : i < 3 ? 'varia' : `<span class="${f.effect > 0 ? 'good' : 'bad'}">${f.effect > 0 ? '+' : '−'}${num(Math.abs(f.effect))} pontos</span>`}</td><td>${f.used ? CONF[f.conf] + cf(f.conf) : '<span class="dim">sem prova</span>'}</td></tr>`).join('')}</table>` : `<p>Com 1.500 partidas do elo, o app passa a medir quanto cada fator pesa e testa o próprio acerto (${int(M.games || S.eloGames)} até agora). Até lá usa pesos provisórios baixos.</p>`}`,
    versao: () => `<h2>Versão ${esc(S.app)}</h2><p>Dados do patch ${esc(S.version)}. ${u.new ? `A ${esc(u.new.version)} já está disponível.` : u.error ? `Não deu para conferir agora: ${esc(u.error)}.` : u.checked ? `É a mais nova (conferido às ${new Date(u.checked).toLocaleTimeString('pt-BR', {hour: '2-digit', minute: '2-digit'})}).` : ''}</p><p><button class="btn main" id="upc">${u.new ? 'Atualizar agora' : 'Procurar atualização'}</button> <button class="btn" id="upn">Ver novidades</button></p><p class="dim">O app confere sozinho ao abrir e a cada 1 hora.</p>`,
    regras: () => `<h2>Regras da Riot</h2><p>O app foi feito para ficar do lado de fora do jogo:</p><ul class="rules"><li>Não altera o cliente nem o jogo, e não olha a memória nem os processos deles.</li><li>Só lê, pelas APIs locais da própria Riot, os campeões, as rotas e os feitiços da partida e, se você ligar, a seleção de campeões. Os dois se desligam em Automático.</li><li>Não captura a tela: só lê o print que você mesmo tira e cola. A leitura é feita neste computador.</li><li>Não tem overlay e não acompanha nada do que acontece na partida, como tempo de habilidade, ouro ou posição.</li><li>Não aceita fila, não escolhe, não bane e não aplica runas por você.</li><li>Na partida, mostra só dados públicos de antes dela. Quem joga com o nome oculto continua oculto, e na seleção de campeões nenhum nome é buscado.</li><li>Dá várias opções com motivos, e a decisão é sua.</li><li>Elo, partidas e estatísticas vêm só da API oficial, com a sua chave, no limite que a Riot define.</li><li>Os ícones vêm do Data Dragon da Riot. Os de rota e de elo vêm do CommunityDragon, um acervo mantido por voluntários.</li></ul><p>A Riot pede que todo app seja registrado. A chave pessoal é esse registro. Ela vale para uso seu: antes de distribuir para outras pessoas, registre como produto público.</p>`
  }[sect]();
  render($('#cfg'), `<div class="cfg"><aside>${SECT.map(([k, n]) => `<button data-sect="${k}" aria-pressed="${k === sect}">${n}</button>`).join('')}</aside><section class="sheet" data-key="s-${sect}">${body}</section></div>`);
  const idf = $('#id'); if (idf && idf !== document.activeElement) idf.value = S.riotId;
  const save = async (b, ok) => { try { await api('config', b); toast(ok); await poll(); drawCfg(); return true; } catch (e) { toast(e.message); } };
  const on = (id, f) => { const x = $('#' + id); if (x) x.onclick = f; };
  $('#cfg').onclick = e => {
    const b = e.target.closest('button'); if (!b) return;
    if (b.dataset.sect) { sect = b.dataset.sect; drawCfg(); }
    else if (b.dataset.themeId) { theme(b.dataset.themeId); keep('theme', b.dataset.themeId); drawCfg(); }
  };
  on('save', () => { const b = {riotId: $('#id').value, platform: $('#pf').value}, k = $('#k').value.trim(); if (k) b.key = k; save(b, 'Salvo').then(ok => { if (ok && $('#k')) $('#k').value = ''; }); });
  on('det', async () => { try { const x = await api('detect', {}); await poll(); $('#cfg')._h = ''; const i = $('#id'); if (i) i.value = x.riotId; $('#pf').value = S.platform; drawCfg(); toast('Conta encontrada: ' + x.riotId); } catch (e) { toast(e.message); } });
  on('forget', () => save({forgetKey: true}, 'Chave apagada'));
  const chk = (id, f) => { const x = $('#' + id); if (x) x.onchange = () => save(f(x.checked), x.checked ? 'Ligado' : 'Desligado'); };
  chk('alive', v => ({noLive: !v})); chk('acli', v => ({client: v})); chk('tray', v => ({noTray: !v})); chk('boot', v => ({boot: v})); chk('ntf', v => ({noNotify: !v}));
  on('savet', () => save({tiers: $$('[data-tier]').filter(x => x.checked).map(x => x.dataset.tier), collect: $('#col').checked}, 'Elos salvos'));
  $$('[data-style]').forEach(s => s.onchange = () => save({styles: Object.fromEntries($$('[data-style]').map(x => [x.dataset.style, x.value]))}, 'Estilo salvo'));
  on('portal', () => api('portal', {}).catch(e => toast(e.message)));
  on('reg', () => copy(REG, 'Descrição copiada. Cole no campo de descrição do portal.'));
  on('upc', async e => { if (S.update?.new) { doUpdate(); return; } e.target.disabled = true; e.target.textContent = 'Procurando'; try { S.update = await api('update/check', {}); upHide = ''; drawUpdate(); } catch (x) { toast(x.message); } $('#cfg')._h = ''; drawCfg(); const b = $('#upc'); if (b) b.disabled = false; });
  on('upn', async () => showNews(await api('changelog'), 'Novidades'));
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
function mark() { // o destaque desliza até a aba aberta
  const b = $('nav button[aria-current]'), i = $('#ind'); if (b) { i.style.width = b.offsetWidth + 'px'; i.style.transform = `translateX(${b.offsetLeft}px)`; }
}
const scrolls = {};
function go(t) {
  let s; [t, s] = t.split(':'); if (s) sect = s;
  const same = t === tab && !$('#' + t).hidden;
  scrolls[tab] = scrollY; tab = t;
  const show = () => {
    for (const m of ['draft', 'live', 'build', 'games', 'cfg']) $('#' + m).hidden = m !== t;
    $$('nav button').forEach(b => b.dataset.tab === t ? b.setAttribute('aria-current', 'page') : b.removeAttribute('aria-current'));
    mark(); scrollTo(0, scrolls[t] || 0);
    if (D) ({draft: drawDraft, live: drawLive, build: drawBuild, games: drawGames, cfg: drawCfg})[t]();
  };
  show(); if (!same && !calm.matches) $('#' + t).animate([{opacity: .35}, {opacity: 1}], 130);
}
$('nav').onclick = e => { const b = e.target.closest('button'); if (b) go(b.dataset.tab); };
addEventListener('resize', mark); document.fonts?.ready.then(mark);
/* Ctrl+1 a 5 trocam de aba; Ctrl+F busca campeão no draft */
addEventListener('keydown', e => {
  if (e.ctrlKey && e.key >= '1' && e.key <= '5') { e.preventDefault(); go(['draft', 'live', 'build', 'games', 'cfg'][e.key - 1]); }
  else if (e.ctrlKey && e.key.toLowerCase() === 'f' && tab === 'draft') { e.preventDefault(); $('#q')?.focus(); }
});
function drawTop() {
  const solo = (S.leagues || []).find(l => l.queue === 'RANKED_SOLO_5x5');
  const who = S.riotId ? `<span>${solo ? tierPic(solo.tier) : ''}</span><span><b>${esc(S.riotId)}</b><br>${solo ? `${TIER[solo.tier] || solo.tier} ${solo.rank}, ${solo.lp} PdL` : S.syncDone < S.syncTotal ? 'Lendo partidas' : 'Sem elo solo/duo'}</span>` : '';
  if ($('#who').dataset.h !== who) { $('#who').dataset.h = who; $('#who').innerHTML = who; }
  const m = S.staticError && !S.ready ? [S.staticError, 0] : S.error ? [S.error, S.keyBad] : S.ready && (!S.hasKey || !S.riotId) ? ['Falta conectar com a Riot para ver suas partidas e as estatísticas do seu elo.', 1] : null;
  const bar = $('#bar'), html = m && !(m[1] && tab === 'cfg' && !S.keyBad) ? esc(m[0]) + (m[1] && tab !== 'cfg' ? '<button>Conectar</button>' : '') : '';
  if (bar.dataset.h !== html) { bar.dataset.h = html; bar.innerHTML = html; bar.hidden = !html; const b = $('button', bar); if (b) b.onclick = () => { go('cfg:conta'); drawTop(); }; }
}
let selRev = '', selId = 0, selLock = '';
function applySelect() { // o que o cliente mostra entra no draft sozinho
  const x = S.sel, k = x ? x.id + ':' + x.rev : ''; if (!D || !x || k === selRev) return;
  const first = x.id !== selId; selRev = k; selId = x.id; rows = null;
  if (first) { selLock = ''; picking = false; find = ''; }
  F.allies = {...x.allies}; F.foes = {...x.foes}; F.bans = [...x.bans];
  if (x.role && x.role !== F.role) { focus = ''; setRole(x.role); }
  if (x.mine && !x.locked) focus = x.mine;
  else if (x.locked && selLock !== x.mine) { selLock = focus = x.mine; B = {champ: x.mine, role: F.role}; }
  if (first) { if (tab !== 'draft') go('draft'); else refreshDraft(); toast(x.role ? `Seleção reconhecida. Sua rota: ${RN[x.role].toLowerCase()}` : 'Seleção reconhecida'); }
  else if (tab === 'draft') refreshDraft();
}
let lastG = -1, lastE = -1, lastL = 0, lastDraw = 0;
async function poll() {
  const was = S.riotId, old = RAW.state; S = await api('state');
  if (D && tab === 'cfg' && was !== undefined && was !== S.riotId && document.activeElement?.tagName !== 'INPUT') drawCfg();
  if (!D && S.ready) { D = await api('static'); C = Object.fromEntries(D.champs.map(c => [c.key, c])); if (RN[S.ui?.role]) F.role = S.ui.role; sel = ['foes', F.role]; theme(S.ui?.theme); if (S.styles?.T?.startsWith('champ:')) B = {champ: S.styles.T.slice(6), role: 'T'}; if (S.riotId || S.hasKey) go('draft'); else go('cfg'); lastG = S.games; lastE = S.eloGames; afterUpdate().catch(() => {}); }
  if (!D && !S.staticError) { $('#draft').hidden = false; render($('#draft'), '<div class="load"><b>Last Pick</b><i></i><span>Baixando os dados do patch atual</span></div>'); }
  if (RAW.state !== old || !D) { drawTop(); drawUpdate(); applySelect(); $('#on').hidden = !S.liveId; }
  const want = S.nav || (S.fresh && !S.liveId && !S.sel ? 'resumo:' + S.fresh : '');
  if (D && want && !$('#dlg').open && !$('#news').open) { // clique em um aviso, ou partida que acabou de ser lida
    await api('seen', {}); S.nav = S.fresh = '';
    if (want.startsWith('resumo:')) { go('games'); openSummary(want.slice(7)); } else if (want) go(want);
  }
  if (D && S.liveId !== lastL) { lastL = S.liveId; if (S.liveId) { go('live'); toast('Sua partida começou'); } else if (tab === 'live') drawLive(); }
  const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement?.tagName) && document.activeElement.value;
  if (D && !typing) {
    if (tab === 'live' && document.activeElement?.tagName !== 'TEXTAREA') drawLive('calm');
    if (tab === 'games' && S.games !== lastG && !$('#dlg').open && (S.syncDone >= S.syncTotal || Date.now() - lastDraw > 12000)) { lastDraw = Date.now(); lastG = S.games; drawGames(); }
    if (tab === 'draft' && (S.games !== lastG || S.eloGames - lastE >= 25)) { lastG = S.games; lastE = S.eloGames; refreshDraft(); }
  }
}
let nextPoll, polling;
async function loop() { // com a janela escondida não consulta nada; ao voltar, confere na hora
  clearTimeout(nextPoll); if (polling) return; polling = true;
  try { await poll(); } catch {}
  polling = false;
  if (!document.hidden) nextPoll = setTimeout(loop, !D ? 400 : S.sel ? 900 : S.syncDone < S.syncTotal || S.liveId ? 2000 : 3000);
}
document.addEventListener('visibilitychange', () => document.hidden ? clearTimeout(nextPoll) : loop());
loop();
