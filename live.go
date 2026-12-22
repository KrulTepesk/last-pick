package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode"
)

// Partida atual pela API oficial (SPECTATOR-V5). Só dados públicos que já existiam
// antes da partida: elo, maestria e jogos recentes. Quem joga oculto segue oculto e
// nada do que acontece dentro da partida é acompanhado.

type Recent struct {
	Champ string `json:"champ"`
	Win   bool   `json:"win"`
	K     int    `json:"k"`
	D     int    `json:"d"`
	A     int    `json:"a"`
}
type LivePlayer struct {
	Champ   string   `json:"champ"`
	Role    string   `json:"role"`
	Ally    bool     `json:"ally"`
	Me      bool     `json:"me"`
	Hidden  bool     `json:"hidden"`
	Name    string   `json:"name"`
	Spells  string   `json:"spells"`
	Tier    string   `json:"tier"`
	Rank    string   `json:"rank"`
	LP      int      `json:"lp"`
	W       int      `json:"w"`
	L       int      `json:"l"`
	Mastery int      `json:"mastery"`
	Recent  []Recent `json:"recent"`
	Loaded  bool     `json:"loaded"`
	puuid   string
	team    int
	champID int
}
type Live struct {
	ID      int64         `json:"id"`
	Queue   int           `json:"queue"`
	Players []*LivePlayer `json:"players"`
	Loading bool          `json:"loading"`
	Partial bool          `json:"partial"` // só o que o jogo informa: a API pública não liberou o resto
	filled  bool          // a busca dos dados pelos nomes já começou
	gid     int64         // código da partida na API pública
	Unknown bool          `json:"unknown"` // não deu para saber qual time é o seu
}

func (a *App) runLive(ctx context.Context, r *Riot, me Account) {
	for ctx.Err() == nil {
		g, err := r.active(ctx, me.Puuid)
		a.logLive("sua conta: " + r.said)
		if errors.Is(err, errNotFound) {
			if o, ok := a.activeByOthers(ctx, r, me); ok {
				g, err = o, nil
			}
		}
		wait := 20 * time.Second
		a.mu.Lock()
		if ctx.Err() != nil {
			a.mu.Unlock()
			return
		}
		a.liveAt = time.Now()
		if a.local != nil && (a.live == nil || a.live.gid == 0) {
			wait = 10 * time.Second // a partida começou e a Riot ainda não respondeu
		}
		switch {
		case errors.Is(err, errHidden):
			a.keepLocal(ctx, r, me)
			if a.live != nil {
				a.liveMsg = ""
				break
			}
			a.liveMsg = "A Riot está escondendo a sua partida dos apps. Isso acontece com o Modo Streamer ligado. Para ver os dados aqui, desligue no cliente do LoL, em Configurações, Geral, e entre na próxima partida."
		case errors.Is(err, errNotFound):
			a.keepLocal(ctx, r, me)
			a.liveMsg = ""
		case errors.Is(err, errKey):
			a.keepLocal(ctx, r, me)
			a.liveMsg = "Sua chave da Riot não tem acesso à partida atual."
			wait = 5 * time.Minute
		case err != nil:
			a.keepLocal(ctx, r, me)
			if a.live == nil { // com a partida já na tela, uma falha passageira não apaga nada
				a.liveMsg = "Não consegui consultar a partida agora: " + err.Error() + ". Tento de novo sozinho."
			}
		case err == nil && (a.live == nil || a.live.gid != g.ID):
			a.liveMsg = ""
			if g.Map == 11 && goodQueues[g.Queue] && len(g.P) == 10 {
				if o := a.live; o != nil && o.gid == 0 && o.filled && o.visible() >= g.visible() {
					o.gid, o.Queue = g.ID, g.Queue // os dados já vieram pelos nomes que o jogo mostra
					break
				}
				l := a.newLive(g, me)
				if a.live != nil && a.live.gid == 0 {
					l.ID = a.live.ID // é a mesma partida que o jogo já tinha informado
				}
				a.live = l
				go a.fillLive(ctx, r, l)
			} else if a.keepLocal(ctx, r, me); a.live == nil {
				a.liveMsg = "Este modo de jogo não é coberto pelo app."
			}
		}
		a.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-a.liveNow: // botão "Conferir agora"
		case <-time.After(wait):
		}
	}
}

// keepLocal mantém na tela o que o jogo informou quando a API pública não tem a partida,
// e busca os dados públicos de quem aparece com nome no jogo. Roda com a.mu preso.
func (a *App) keepLocal(ctx context.Context, r *Riot, me Account) {
	if a.local == nil {
		a.live = nil
		return
	}
	if a.live == nil {
		a.live = a.localLive()
	}
	l := a.live
	if l.gid != 0 || l.filled {
		return
	}
	for _, p := range l.Players {
		if p.Me {
			p.puuid = me.Puuid
			p.Recent, p.Loaded = []Recent{}, false
		}
	}
	l.filled, l.Loading = true, true
	go a.fillLive(ctx, r, l)
}

func (l *Live) visible() (n int) {
	for _, p := range l.Players {
		if !p.Hidden {
			n++
		}
	}
	return
}

func (g *ActiveGame) visible() (n int) {
	for _, p := range g.P {
		if p.Puuid != nil && *p.Puuid != "" {
			n++
		}
	}
	return
}

// logLive guarda as últimas respostas para o botão "Copiar diagnóstico". Sem nomes nem chave.
func (a *App) logLive(t string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if n := len(a.liveLog); n > 0 && strings.HasSuffix(a.liveLog[n-1], t) {
		a.liveLog = a.liveLog[:n-1]
	}
	a.liveLog = append(a.liveLog, time.Now().Format("15:04:05")+" "+t)
	if len(a.liveLog) > 14 {
		a.liveLog = a.liveLog[1:]
	}
}

// activeByOthers procura a mesma partida pelos outros jogadores dela, quando a consulta
// pela própria conta volta vazia. Os códigos vêm do cliente e servem só para perguntar à
// Riot. Quem ela esconde continua escondido: os dados mostrados são os da resposta dela.
func (a *App) activeByOthers(ctx context.Context, r *Riot, me Account) (g ActiveGame, ok bool) {
	a.mu.Lock()
	on := a.cfg.Client && a.local != nil && (a.live == nil || a.live.gid == 0) && time.Since(a.askedOthers) > time.Minute
	if on {
		a.askedOthers = time.Now()
	}
	a.mu.Unlock()
	if !on {
		return g, false
	}
	port, pass, open := lockfile()
	if !open {
		return g, false
	}
	var f struct {
		Data struct {
			One []struct {
				Puuid string `json:"puuid"`
			} `json:"teamOne"`
			Two []struct {
				Puuid string `json:"puuid"`
			} `json:"teamTwo"`
		} `json:"gameData"`
	}
	if localGet("https://127.0.0.1:"+port+"/lol-gameflow/v1/session", pass, &f) != nil {
		a.logLive("cliente: não informou a partida")
		return g, false
	}
	asked := 0
	for _, p := range append(f.Data.One, f.Data.Two...) {
		if len(p.Puuid) < 30 || p.Puuid == me.Puuid || strings.HasPrefix(p.Puuid, "00000000-") {
			continue
		}
		if ctx.Err() != nil {
			return g, false
		}
		asked++
		x, err := r.active(ctx, p.Puuid)
		if err == nil && a.sameGame(x) {
			a.logLive(fmt.Sprintf("outro jogador: 200, na tentativa %d", asked))
			return x, true
		}
		a.logLive("outro jogador: " + r.said)
		if err != nil && !errors.Is(err, errNotFound) {
			break
		}
	}
	if asked == 0 {
		a.logLive("cliente: não informou outros jogadores")
	}
	return g, false
}

// sameGame confere se é a partida que o jogo informou.
func (a *App) sameGame(g ActiveGame) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	in := map[string]bool{}
	for _, p := range a.local {
		in[p.champ] = true
	}
	for _, p := range g.P {
		if c := a.st.ByID[p.Champ]; c == nil || !in[c.Key] {
			return false
		}
	}
	return len(g.P) == len(a.local)
}

func (a *App) newLive(g ActiveGame, me Account) *Live {
	l := &Live{ID: g.ID, gid: g.ID, Queue: g.Queue, Loading: true}
	mine := 0
	for _, p := range g.P {
		if p.Puuid != nil && *p.Puuid == me.Puuid {
			mine = p.Team
		}
	}
	if mine == 0 { // com o modo streamer ligado, a Riot esconde até você: tenta pelo Riot ID
		for i := range g.P {
			if strings.EqualFold(g.P[i].RiotID, me.GameName+"#"+me.TagLine) {
				mine, g.P[i].Puuid = g.P[i].Team, &me.Puuid
			}
		}
	}
	if mine == 0 {
		mine, l.Unknown = 100, true
	}
	var side [2][]string
	var idx [2][]int
	smite := [2]int{-1, -1}
	for _, p := range g.P {
		q := &LivePlayer{Ally: p.Team == mine, Spells: spellKey(p.S1, p.S2), Recent: []Recent{}, champID: p.Champ, team: p.Team}
		if c := a.st.ByID[p.Champ]; c != nil {
			q.Champ = c.Key
		}
		if p.Puuid == nil || *p.Puuid == "" {
			q.Hidden, q.Loaded = true, true
		} else {
			q.puuid, q.Name, q.Me = *p.Puuid, p.RiotID, *p.Puuid == me.Puuid
		}
		s := 1
		if q.Ally {
			s = 0
		}
		if p.S1 == 11 || p.S2 == 11 {
			smite[s] = len(side[s])
		}
		side[s] = append(side[s], q.Champ)
		idx[s] = append(idx[s], len(l.Players))
		l.Players = append(l.Players, q)
	}
	for s := range side {
		known := make([]string, len(side[s]))
		if smite[s] >= 0 {
			known[smite[s]] = "J"
		}
		for i, r := range assignRoles(a.st, a.ag, side[s], known) {
			l.Players[idx[s][i]].Role = r
		}
	}
	a.useLocal(l)
	return l
}

func (a *App) fillLive(ctx context.Context, r *Riot, l *Live) {
	a.hold.Store(time.Now().Add(3 * time.Minute).Unix())
	defer a.hold.Store(0)
	var me *LivePlayer
	for _, p := range l.Players {
		if p.Me {
			me = p
		}
	}
	order := []*LivePlayer{}
	for pass := range 3 {
		for _, p := range l.Players {
			rank := 2
			if !p.Ally {
				rank = 1
				if me != nil && p.Role == me.Role {
					rank = 0
				}
			}
			if rank == pass && !p.Hidden {
				order = append(order, p)
			}
		}
	}
	set := func(f func()) { a.mu.Lock(); f(); a.mu.Unlock() }
	for _, p := range order {
		if p.puuid == "" { // veio do jogo: o Riot ID leva ao código do jogador
			name, tag, _ := strings.Cut(p.Name, "#")
			ac, err := r.account(ctx, name, tag)
			if ctx.Err() != nil {
				return
			}
			if err != nil || ac.Puuid == "" {
				set(func() { p.Loaded = true })
				continue
			}
			p.puuid = ac.Puuid
		}
		if lg, err := r.leagues(ctx, p.puuid); err == nil {
			set(func() {
				for _, e := range lg {
					if e.Queue == "RANKED_SOLO_5x5" || e.Queue == "RANKED_FLEX_SR" && l.Queue == 440 && p.Tier == "" {
						p.Tier, p.Rank, p.LP, p.W, p.L = e.Tier, e.Rank, e.LP, e.Wins, e.Losses
					}
				}
			})
		}
		if m, err := r.mastery(ctx, p.puuid, p.champID); err == nil {
			set(func() { p.Mastery = m.Points })
		}
		if ctx.Err() != nil {
			return
		}
	}
	seen := map[string]*Match{}
	for _, p := range order {
		if p.Me {
			set(func() {
				for i, x := range a.mine("", true) {
					if i < 5 {
						p.Recent = append(p.Recent, Recent{x.Champ, x.Win, x.K, x.D, x.A})
					}
				}
				p.Loaded = true
			})
			continue
		}
		if p.puuid == "" {
			continue
		}
		ids, _ := r.ids(ctx, false, p.puuid, "queue=420&start=0&count=5")
		for _, id := range ids {
			m := seen[id]
			if m == nil {
				x, err := r.match(ctx, false, id)
				if err != nil {
					continue
				}
				m = &x
				seen[id] = m
			}
			for i := range m.Info.P {
				if q := &m.Info.P[i]; q.Puuid == p.puuid && !q.Remake {
					set(func() { p.Recent = append(p.Recent, Recent{strings.ToLower(q.Champ), q.Win, q.K, q.D, q.A}) })
				}
			}
		}
		set(func() { p.Loaded = true })
		if ctx.Err() != nil {
			return
		}
	}
	set(func() { l.Loading = false })
}

type Tip struct {
	Text string `json:"text"`
	Conf int    `json:"conf"`
}
type Lane struct {
	Role   string  `json:"role"`
	WR     float64 `json:"wr"` // do aliado contra o inimigo
	N      int     `json:"n"`
	Margin float64 `json:"margin"`
	Conf   int     `json:"conf"`
}

// apiLiveNow adianta a próxima consulta, no máximo uma a cada 5 segundos.
func (a *App) apiLiveNow(*http.Request) (any, int) {
	a.mu.Lock()
	ok := time.Since(a.liveAt) > 5*time.Second
	a.mu.Unlock()
	if ok {
		select {
		case a.liveNow <- true:
		default:
		}
	}
	return map[string]bool{"ok": true}, 200
}

func (a *App) apiLive(*http.Request) (any, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.live == nil || a.st == nil {
		at := int64(0)
		if !a.liveAt.IsZero() {
			at = a.liveAt.UnixMilli()
		}
		return map[string]any{"live": nil, "msg": a.liveMsg, "log": a.liveLog, "at": at}, 200
	}
	al, fo := map[string]*LivePlayer{}, map[string]*LivePlayer{}
	foes := map[string]string{}
	var me *LivePlayer
	for _, p := range a.live.Players {
		if p.Ally {
			al[p.Role] = p
		} else {
			fo[p.Role] = p
			foes[p.Role] = p.Champ
		}
		if p.Me {
			me = p
		}
	}
	lanes := []Lane{}
	for _, r := range []string{"T", "J", "M", "B", "S"} {
		x, y := al[r], fo[r]
		if x == nil || y == nil {
			continue
		}
		l := Lane{Role: r}
		if w := a.ag.matchup(r, x.Champ, y.Champ); w.N > 0 {
			l.WR, l.N, l.Margin, l.Conf = float64(w.W)/float64(w.N), w.N, margin(w), confLevel(w)
		}
		lanes = append(lanes, l)
	}
	tips := []Tip{}
	if me != nil && fo[me.Role] != nil {
		op, rs := fo[me.Role].Champ, a.mine("", false)
		if w := a.ag.matchup(me.Role, me.Champ, op); w.N >= 8 {
			p, m := float64(w.W)/float64(w.N), margin(w)
			t := "%s contra %s está equilibrado no seu elo: %s de vitória em %s, com margem de %s."
			if p-m > .5 {
				t = "%s leva vantagem contra %s no seu elo: %s de vitória em %s, com margem de %s."
			} else if p+m < .5 {
				t = "%s sofre contra %s no seu elo: %s de vitória em %s, com margem de %s."
			}
			tips = append(tips, Tip{fmt.Sprintf(t, a.st.name(me.Champ), a.st.name(op), pct(p), games(w.N), pct(m)), confLevel(w)})
		}
		if w := personal(rs, me.Role, me.Champ, ""); w.N >= 3 {
			tips = append(tips, Tip{fmt.Sprintf("Você venceu %d de %d com %s nesta rota.", w.W, w.N, a.st.name(me.Champ)), confLevel(w)})
		}
		if w := personal(rs, me.Role, "", op); w.N >= 2 {
			tips = append(tips, Tip{fmt.Sprintf("Contra %s, você venceu %d de %d.", a.st.name(op), w.W, w.N), confLevel(w)})
		}
	}
	for _, n := range foeNotes(vals(foes, a.st)) {
		tips = append(tips, Tip{n, -1})
	}
	cp := *a.live // cópia: os dados continuam chegando enquanto a resposta é escrita
	cp.Players = nil
	for _, p := range a.live.Players {
		q := *p
		q.Recent = append([]Recent{}, p.Recent...)
		cp.Players = append(cp.Players, &q)
	}
	return map[string]any{"live": cp, "log": a.liveLog, "lanes": lanes, "tips": tips, "msg": a.liveMsg}, 200
}

// assignRoles distribui os campeões pelas rotas pela frequência de cada um no elo.
func assignRoles(st *Static, ag *Agg, champs, known []string) []string {
	const L = "TJMBS"
	n := len(champs)
	w := make([][5]float64, n)
	for i, c := range champs {
		var cnt [5]float64
		tot := 0.0
		for r := range 5 {
			cnt[r] = .02 + float64(ag.champ(L[r:r+1], c).N)
			if x := st.Champs[c]; x != nil {
				if j := strings.IndexByte(x.Pos, L[r]); j >= 0 {
					cnt[r] += 6 / float64(1+2*j)
				}
			}
			tot += cnt[r]
		}
		for r := range 5 {
			if c != "" {
				w[i][r] = math.Log(cnt[r] / tot)
			}
			if known[i] != "" && known[i] != L[r:r+1] {
				w[i][r] -= 50
			}
		}
	}
	best, out := math.Inf(-1), make([]string, n)
	cur := make([]int, n)
	var rec func(i, used int, s float64)
	rec = func(i, used int, s float64) {
		if i == n {
			if s > best {
				best = s
				for k, r := range cur {
					out[k] = L[r : r+1]
				}
			}
			return
		}
		for r := range 5 {
			if used&(1<<r) == 0 {
				cur[i] = r
				rec(i+1, used|1<<r, s+w[i][r])
			}
		}
	}
	if n <= 5 {
		rec(0, 0, 0)
	}
	return out
}

func (a *App) apiPrint(r *http.Request) (any, int) {
	b, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 40<<20))
	if err != nil {
		return msg{"Essa imagem é grande demais."}, 400
	}
	a.mu.Lock()
	v := a.vis
	a.mu.Unlock()
	if v == nil {
		return msg{"Ainda estou baixando a arte dos campeões. Tente de novo em um minuto."}, 503
	}
	a.hold.Store(time.Now().Add(6 * time.Minute).Unix()) // guarda consultas para quando a partida abrir
	res, err := v.analyze(b)
	if err != nil {
		return msg{upperFirst(err.Error()) + "."}, 422
	}
	return res, 200
}

func plain(s string) string {
	rep := strings.NewReplacer("Á", "A", "Â", "A", "Ã", "A", "À", "A", "É", "E", "Ê", "E", "Í", "I", "Ó", "O", "Ô", "O", "Õ", "O", "Ú", "U", "Ç", "C")
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, rep.Replace(strings.ToUpper(s)))
}

func editDist(a, b string) int {
	x, y := []rune(a), []rune(b)
	p := make([]int, len(y)+1)
	for j := range p {
		p[j] = j
	}
	for i := range x {
		d := p[0]
		p[0]++
		for j := range y {
			c := d
			if x[i] != y[j] {
				c++
			}
			d = p[j+1]
			p[j+1] = min(c, p[j+1]+1, p[j]+1)
		}
	}
	return p[len(y)]
}

func near(a, b string) bool { return a != "" && editDist(a, b) <= len([]rune(b))/5 }

var roleWords = map[string]string{"TOPO": "T", "TOP": "T", "SELVA": "J", "JUNGLE": "J", "CACADOR": "J", "MEIO": "M", "MID": "M", "MIDDLE": "M",
	"INFERIOR": "B", "ATIRADOR": "B", "BOT": "B", "BOTTOM": "B", "SUPORTE": "S", "SUPPORT": "S"}

// apiRows junta o que a imagem mostrou com os textos lidos ao lado de cada retrato.
func (a *App) apiRows(r *http.Request) (any, int) {
	var q struct {
		Allies, Foes      []string
		AllyText, FoeText [][]string // linhas lidas ao lado de cada retrato
		Sure, Whole       bool
	}
	if read(r, &q) != nil || len(q.Allies) != 5 || len(q.Foes) != 5 {
		return msg{"pedido inválido"}, 400
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.st == nil {
		return msg{"carregando"}, 503
	}
	name, _, _ := strings.Cut(a.cfg.RiotID, "#")
	me, known := -1, make([]string, 5)
	champOf := func(lines []string) string {
		for _, l := range lines {
			t := plain(l)
			best, bd := "", 99
			for k, c := range a.st.Champs {
				if n := plain(c.Name); len(t) >= 2 && near(t, n) {
					if d := editDist(t, n); d < bd {
						best, bd = k, d
					}
				}
			}
			if best != "" {
				return best
			}
		}
		return ""
	}
	proof := 0 // retratos e textos que combinam com uma seleção de campeões
	for _, k := range append(append([]string{}, q.Allies...), q.Foes...) {
		if k != "" && !q.Whole {
			proof++
		}
	}
	fix := func(side []string, text [][]string) {
		for i := range side {
			if i < len(text) {
				if c := champOf(text[i]); c != "" {
					proof++
					side[i] = c // o nome escrito vale mais: a imagem pode estar com skin
				}
			}
		}
	}
	fix(q.Allies, q.AllyText)
	fix(q.Foes, q.FoeText)
	for i := range q.AllyText {
		if i > 4 {
			break
		}
		for _, l := range q.AllyText[i] {
			t := plain(l)
			for w, r := range roleWords {
				if t == w || len(w) > 4 && near(t, w) {
					known[i] = r
					proof++
				}
			}
			if n := plain(name); len(n) >= 3 && near(t, n) {
				me = i
				proof++
			}
		}
	}
	// na tela inteira as imagens enganam: se o texto foi lido e não combina, é outro lugar
	if !q.Sure && (proof < 3 || q.Whole && proof < 5) || q.Whole && proof < 3 && len(q.AllyText) > 0 {
		return msg{upperFirst(errPrint.Error()) + "."}, 422
	}
	res := map[string]any{"proof": proof, "sure": q.Sure, "me": me, "allyRows": q.Allies}
	ar := assignRoles(a.st, a.ag, q.Allies, known)
	fr := assignRoles(a.st, a.ag, q.Foes, make([]string, 5))
	al, fo := map[string]string{}, map[string]string{}
	for i := range 5 {
		if q.Allies[i] != "" {
			al[ar[i]] = q.Allies[i]
		}
		if q.Foes[i] != "" {
			fo[fr[i]] = q.Foes[i]
		}
	}
	res["allies"], res["foes"], res["rowRoles"], res["rolesRead"] = al, fo, ar, known
	return res, 200
}
