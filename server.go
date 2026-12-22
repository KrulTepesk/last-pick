package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

//go:embed ui
var uiFS embed.FS

// selfTest é o arquivo onde a publicação automática confere que a janela funciona.
var selfTest = os.Getenv("LASTPICK_AUTOTESTE")

var keyRe = regexp.MustCompile(`^RGAPI-[0-9a-fA-F-]{36}$`)

func (a *App) serve() (url string, err error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	b := make([]byte, 24)
	rand.Read(b)
	tok := hex.EncodeToString(b)
	host := ln.Addr().String()
	mux := http.NewServeMux()
	api := func(p string, f func(*http.Request) (any, int)) {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			// só a própria janela conhece o código; outros sites não conseguem usar
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-App")), []byte(tok)) != 1 {
				http.Error(w, "negado", 403)
				return
			}
			v, code := f(r)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(code)
			json.NewEncoder(w).Encode(v)
		})
	}
	api("GET /api/state", a.apiState)
	api("GET /api/static", a.apiStatic)
	api("POST /api/config", a.apiConfig)
	api("POST /api/note", a.apiNote)
	api("POST /api/draft", a.apiDraft)
	api("POST /api/build", a.apiBuild)
	api("GET /api/changelog", func(*http.Request) (any, int) { return json.RawMessage(changelogJSON), 200 })
	api("POST /api/update/check", func(*http.Request) (any, int) { a.upd.check(); return a.upd.state(), 200 })
	api("POST /api/update/install", func(*http.Request) (any, int) {
		if err := a.install(); err != nil {
			return msg{upperFirst(err.Error()) + "."}, 500
		}
		return map[string]bool{"ok": true}, 200
	})
	api("POST /api/update/page", func(*http.Request) (any, int) {
		if openURL(releasesURL) != nil {
			return msg{"Não consegui abrir o navegador."}, 500
		}
		return map[string]bool{"ok": true}, 200
	})
	api("GET /api/matches", a.apiMatches)
	api("GET /api/live", a.apiLive)
	api("GET /api/summary", a.apiSummary)
	api("POST /api/goal", a.apiGoal)
	api("POST /api/seen", func(*http.Request) (any, int) { // a janela já abriu o que o aviso pedia
		a.mu.Lock()
		a.fresh, a.nav = "", ""
		a.mu.Unlock()
		return map[string]bool{"ok": true}, 200
	})
	api("POST /api/detect", a.apiDetect)
	api("POST /api/live/now", a.apiLiveNow)
	api("POST /api/print", a.apiPrint)
	api("POST /api/rows", a.apiRows)
	mux.HandleFunc("GET /ocr/{file}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, uiFS, "ui/ocr/"+filepath.Base(r.PathValue("file")))
	})
	api("POST /api/titlebar", func(r *http.Request) (any, int) {
		var in struct{ Color string }
		if read(r, &in) == nil {
			titleBar(in.Color)
		}
		return map[string]bool{"ok": true}, 200
	})
	api("POST /api/portal", func(*http.Request) (any, int) {
		if err := openURL("https://developer.riotgames.com/"); err != nil {
			return msg{"Não consegui abrir. Acesse developer.riotgames.com no navegador."}, 500
		}
		return map[string]bool{"ok": true}, 200
	})
	mux.HandleFunc("GET /img/{kind}/{path...}", a.image)
	mux.HandleFunc("GET /{file}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, uiFS, "ui/"+filepath.Base(r.PathValue("file")))
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, uiFS, "ui/app.html")
	})
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "negado", 403)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; img-src 'self' blob: data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
	go http.Serve(ln, h)
	return "http://" + host + "/#" + tok, nil
}

func upperFirst(s string) string {
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

type msg struct {
	Error string `json:"error"`
}

func (a *App) apiState(r *http.Request) (any, int) {
	boot := autoStart()
	a.mu.Lock()
	defer a.mu.Unlock()
	if selfTest != "" { // usado só na publicação, para provar que a janela abriu e carregou
		b, _ := json.Marshal(map[string]any{"janela": r.UserAgent(), "app": appVersion, "pronto": a.st != nil && a.vis != nil, "erro": a.stErr})
		os.WriteFile(selfTest, b, 0o600)
	}
	lg := a.leagues
	if lg == nil {
		lg = []LeagueEntry{}
	}
	var out []map[string]any
	for _, l := range lg {
		out = append(out, map[string]any{"queue": l.Queue, "tier": l.Tier, "rank": l.Rank, "lp": l.LP, "wins": l.Wins, "losses": l.Losses})
	}
	c := a.cfg
	id := c.RiotID
	if a.me.GameName != "" {
		id = a.me.GameName + "#" + a.me.TagLine
	}
	ver := ""
	if a.st != nil {
		ver = a.st.Version
	}
	notes := maps.Clone(c.Notes) // cópia: a resposta é escrita fora da trava
	liveID := int64(0)
	if a.live != nil {
		liveID = a.live.ID
	}
	return map[string]any{"liveId": liveID, "canRead": a.vis != nil, "ready": a.st != nil, "staticError": a.stErr, "version": ver, "hasKey": a.key != "", "keyEnd": tail(a.key), "keyBad": a.keyBad, "error": a.errMsg,
		"riotId": id, "platform": c.Platform, "tiers": c.Tiers, "collect": c.Collect, "styles": c.Styles, "notes": notes, "ui": maps.Clone(c.UI), "update": a.upd.state(), "model": a.model,
		"leagues": out, "games": len(a.reports), "syncDone": a.sync.Done, "syncTotal": a.sync.Total, "eloGames": a.ag.games(), "app": appVersion,
		"sel": a.sel, "client": c.Client, "clientSt": a.clientSt, "noLive": c.NoLive,
		"noTray": c.NoTray, "noNotify": c.NoNotify, "boot": boot, "fresh": a.fresh, "nav": a.nav, "goal": a.goalView("")}, 200
}

func (a *App) apiStatic(*http.Request) (any, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.st == nil {
		return msg{"carregando"}, 503
	}
	return map[string]any{"champs": a.st.list(), "items": a.st.Items, "runes": a.st.Runes, "flags": flagText}, 200
}

func read(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

func (a *App) apiConfig(r *http.Request) (any, int) {
	var in struct {
		RiotID   *string           `json:"riotId"`
		Platform *string           `json:"platform"`
		Key      *string           `json:"key"`
		Tiers    []string          `json:"tiers"`
		Collect  *bool             `json:"collect"`
		Styles   Styles            `json:"styles"`
		NoLive   *bool             `json:"noLive"`
		Client   *bool             `json:"client"`
		NoTray   *bool             `json:"noTray"`
		NoNotify *bool             `json:"noNotify"`
		Boot     *bool             `json:"boot"`
		Forget   bool              `json:"forgetKey"`
		UI       map[string]string `json:"ui"`
	}
	if read(r, &in) != nil {
		return msg{"pedido inválido"}, 400
	}
	a.mu.Lock()
	again := false
	fail := func(s string) (any, int) { a.mu.Unlock(); return msg{s}, 400 }
	if in.RiotID != nil {
		id := strings.TrimSpace(*in.RiotID)
		n, t, ok := strings.Cut(id, "#")
		if id != "" && (!ok || strings.TrimSpace(n) == "" || strings.TrimSpace(t) == "") {
			return fail("Escreva o Riot ID com a tag, por exemplo Krul#BR1.")
		}
	}
	if in.Key != nil && !keyRe.MatchString(strings.TrimSpace(*in.Key)) {
		return fail("Essa chave não parece completa. Ela começa com RGAPI- e tem 42 caracteres.")
	}
	if in.Platform != nil && regions[*in.Platform] == "" {
		return fail("Servidor desconhecido.")
	}
	if in.Tiers != nil && len(in.Tiers) == 0 {
		return fail("Escolha pelo menos um elo.")
	}
	for _, t := range in.Tiers {
		if !strings.Contains("|IRON|BRONZE|SILVER|GOLD|PLATINUM|EMERALD|DIAMOND|", "|"+t+"|") {
			return fail("Elo desconhecido.")
		}
	}
	if in.Key != nil {
		enc, err := protect(strings.TrimSpace(*in.Key))
		if err != nil {
			return fail("O Windows não conseguiu proteger a chave, então ela não foi salva.")
		}
		a.key, a.cfg.KeyEnc, again = strings.TrimSpace(*in.Key), enc, true
	}
	if in.Forget {
		a.key, a.cfg.KeyEnc, again = "", "", true
	}
	if in.RiotID != nil && strings.TrimSpace(*in.RiotID) != a.cfg.RiotID {
		a.cfg.AutoID = false
		a.cfg.RiotID, again = strings.TrimSpace(*in.RiotID), true
	}
	if in.Platform != nil && *in.Platform != a.cfg.Platform {
		a.cfg.Platform, again = *in.Platform, true
	}
	if in.Tiers != nil && strings.Join(in.Tiers, "+") != strings.Join(a.cfg.Tiers, "+") {
		a.cfg.Tiers, again = in.Tiers, true
	}
	if in.Collect != nil && *in.Collect != a.cfg.Collect {
		a.cfg.Collect, again = *in.Collect, true
	}
	if in.NoLive != nil {
		a.cfg.NoLive = *in.NoLive
	}
	if in.Client != nil {
		a.cfg.Client = *in.Client
	}
	if in.NoTray != nil {
		a.cfg.NoTray = *in.NoTray
	}
	if in.NoNotify != nil {
		a.cfg.NoNotify = *in.NoNotify
	}
	if in.Boot != nil {
		if err := setAutoStart(*in.Boot); err != nil {
			return fail("O Windows não deixou mudar isso: " + err.Error())
		}
	}
	for k, v := range in.UI {
		if len(k) < 20 && len(v) < 40 && len(a.cfg.UI) < 20 {
			a.cfg.UI[k] = v
		}
	}
	if in.Styles != nil {
		a.cfg.Styles = in.Styles
	}
	err := a.saveConfig()
	a.mu.Unlock()
	if err != nil {
		return msg{"Não consegui salvar os ajustes: " + err.Error()}, 500
	}
	if again {
		a.restart()
	}
	return map[string]bool{"ok": true}, 200
}

func (a *App) apiNote(r *http.Request) (any, int) {
	var in struct{ Key, Text string }
	if read(r, &in) != nil || in.Key == "" || len(in.Key) > 120 {
		return msg{"pedido inválido"}, 400
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if strings.TrimSpace(in.Text) == "" {
		delete(a.cfg.Notes, in.Key)
	} else {
		a.cfg.Notes[in.Key] = in.Text
	}
	if err := a.saveConfig(); err != nil {
		return msg{"Não consegui salvar a anotação."}, 500
	}
	return map[string]bool{"ok": true}, 200
}

func (a *App) apiDraft(r *http.Request) (any, int) {
	var q DraftReq
	if read(r, &q) != nil || !strings.Contains("TJMBS", q.Role) || len(q.Role) != 1 {
		return msg{"pedido inválido"}, 400
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.st == nil {
		return msg{"carregando"}, 503
	}
	return suggest(a.st, a.ag, a.mine("", false), a.cfg.Styles, a.model, q), 200
}

func (a *App) apiBuild(r *http.Request) (any, int) {
	var q struct {
		Champ, Role string
		Foes        map[string]string
	}
	if read(r, &q) != nil {
		return msg{"pedido inválido"}, 400
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.st == nil || a.st.Champs[q.Champ] == nil {
		return msg{"campeão desconhecido"}, 400
	}
	if len(a.viewed) == 0 || a.viewed[len(a.viewed)-1] != q.Champ {
		if a.viewed = append(a.viewed, q.Champ); len(a.viewed) > 2 {
			a.viewed = a.viewed[1:]
		}
	}
	return build(a.st, a.ag, a.mine("", false), q.Champ, q.Role, q.Foes), 200
}

func (a *App) apiMatches(r *http.Request) (any, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rs := a.mine(r.URL.Query().Get("role"), r.URL.Query().Get("ranked") == "1")
	return map[string]any{"matches": rs, "analysis": analyze(rs), "bench": benchTips(a.ag, rs),
		"weeks": weeks(rs, time.Now()), "pdl": a.lps}, 200
}

var imgRe = regexp.MustCompile(`^[A-Za-z0-9_./-]+\.(png|svg|jpg)$`)

// imgURL diz de onde vem cada ícone. Tudo do Data Dragon da Riot, menos rotas e
// elos, que ele não oferece e vêm do CommunityDragon.
func imgURL(ver, kind, p string) string {
	cd := "https://raw.communitydragon.org/latest/plugins/rcp-fe-lol-static-assets/global/default/"
	if testBase != "" {
		cd = testBase + "/cdragon/"
	}
	switch kind {
	case "champion", "item", "spell":
		return ddBase() + "/cdn/" + ver + "/img/" + kind + "/" + filepath.Base(p)
	case "art":
		return ddBase() + "/cdn/img/champion/centered/" + filepath.Base(p)
	case "rune":
		return ddBase() + "/cdn/img/" + p
	case "pos":
		return cd + "svg/position-" + filepath.Base(p)
	case "tier":
		return cd + "images/ranked-mini-crests/" + filepath.Base(p)
	}
	return ""
}

func (a *App) loadImage(ver, kind, p string) ([]byte, error) {
	if kind == "thumb" { // a arte reduzida: a tela usa muitas ao mesmo tempo
		f := filepath.Join(a.dir, "arte", "p-"+safeName(p))
		if b, err := os.ReadFile(f); err == nil && len(b) > 0 {
			return b, nil
		}
		b, err := a.loadImage(ver, "art", p)
		if err != nil {
			return nil, err
		}
		if s, err := smaller(b, 480); err == nil {
			writeAtomic(f, s)
			return s, nil
		}
		return b, nil
	}
	u := imgURL(ver, kind, p)
	if u == "" || !imgRe.MatchString(p) || strings.Contains(p, "..") {
		return nil, errNotFound
	}
	f := filepath.Join(a.dir, "img", ver, kind, safeName(p))
	if kind == "art" { // a arte quase nunca muda: não baixa de novo a cada patch
		f = filepath.Join(a.dir, "arte", safeName(p))
	}
	if b, err := os.ReadFile(f); err == nil && len(b) > 0 {
		return b, nil
	}
	b, err := fetch(u)
	if err != nil {
		return nil, err
	}
	writeAtomic(f, b)
	return b, nil
}

// preload baixa os ícones do patch uma vez, para aparecerem na hora e sem internet.
func (a *App) preload(st *Static) {
	type job struct{ kind, path string }
	var jobs []job
	for _, r := range []string{"top", "jungle", "middle", "bottom", "utility"} {
		jobs = append(jobs, job{"pos", r + "-light.svg"})
	}
	for _, t := range []string{"iron", "bronze", "silver", "gold", "platinum", "emerald", "diamond", "master", "grandmaster", "challenger"} {
		jobs = append(jobs, job{"tier", t + ".svg"})
	}
	for _, c := range st.list() {
		jobs = append(jobs, job{"champion", c.Alias + ".png"})
	}
	for _, s := range st.Runes {
		jobs = append(jobs, job{"rune", s.Icon})
		for _, l := range s.Slots {
			for _, r := range l {
				jobs = append(jobs, job{"rune", r.Icon})
			}
		}
	}
	for _, n := range []string{"AdaptiveForce", "AttackSpeed", "CDRScaling", "MovementSpeed", "HealthPlus", "HealthScaling", "Tenacity"} {
		jobs = append(jobs, job{"rune", "perk-images/StatMods/StatMods" + n + "Icon.png"})
	}
	for _, n := range []string{"Boost", "Exhaust", "Flash", "Haste", "Heal", "Smite", "Teleport", "Dot", "Barrier"} {
		jobs = append(jobs, job{"spell", "Summoner" + n + ".png"})
	}
	for id := range st.Items {
		if id < 10000 && st.keepItem(id) {
			jobs = append(jobs, job{"item", strconv.Itoa(id) + ".png"})
		}
	}
	for _, c := range st.list() {
		jobs = append(jobs, job{"art", c.Alias + "_0.jpg"})
	}
	ch := make(chan job)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				for try := 0; try < 3; try++ {
					if _, err := a.loadImage(st.Version, j.kind, j.path); err == nil {
						break
					}
					time.Sleep(time.Duration(try+1) * time.Second)
				}
			}
		}()
	}
	for _, j := range jobs {
		ch <- j
	}
	close(ch)
	wg.Wait()
	art, ic := map[string][]byte{}, map[string][]byte{}
	for k, c := range st.Champs {
		if b, err := a.loadImage(st.Version, "art", c.Alias+"_0.jpg"); err == nil {
			art[k] = b
			a.loadImage(st.Version, "thumb", c.Alias+"_0.jpg")
			ic[k], _ = a.loadImage(st.Version, "champion", c.Alias+".png")
		}
	}
	if len(art) > 0 {
		v := newVision(art, ic)
		a.mu.Lock()
		a.vis = v
		a.mu.Unlock()
	}
	if es, err := os.ReadDir(filepath.Join(a.dir, "img")); err == nil {
		for _, e := range es {
			if e.Name() != st.Version {
				os.RemoveAll(filepath.Join(a.dir, "img", e.Name()))
			}
		}
	}
}

func (a *App) image(w http.ResponseWriter, r *http.Request) {
	p := r.PathValue("path")
	a.mu.Lock()
	st := a.st
	a.mu.Unlock()
	if st == nil {
		http.NotFound(w, r)
		return
	}
	b, err := a.loadImage(st.Version, r.PathValue("kind"), p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ct := "image/png"
	if strings.HasSuffix(p, ".jpg") {
		ct = "image/jpeg"
	}
	if strings.HasSuffix(p, ".svg") {
		ct = "image/svg+xml"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.Header().Set("Cache-Control", "max-age=604800, immutable")
	w.Write(b)
}
