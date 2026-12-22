package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	RiotID   string            `json:"riotId"`
	Platform string            `json:"platform"`
	KeyEnc   string            `json:"key"`
	Tiers    []string          `json:"tiers"`
	Collect  bool              `json:"collect"`
	Styles   Styles            `json:"styles"`
	Notes    map[string]string `json:"notes"`
	AutoID   bool              `json:"autoId"` // conta descoberta pelo app, que acompanha o cliente
	Goal     Goal              `json:"goal"`   // o erro que a pessoa está tentando eliminar
	NoTray   bool              `json:"noTray"` // fechar a janela fecha o app
	NoNotify bool              `json:"noNotify"`
	NoLive   bool              `json:"noLive"` // não reconhecer a partida pela API local do jogo
	Client   bool              `json:"client"` // ler a seleção de campeões do cliente
	UI       map[string]string `json:"ui"`     // rota escolhida e outras lembranças da janela
}

func defaultConfig() Config {
	return Config{Platform: "br1", Tiers: []string{"EMERALD", "DIAMOND"}, Collect: true,
		Styles: Styles{"T": "champ:gangplank", "J": "", "M": "", "B": "h", "S": "p"}, Notes: map[string]string{}}
}

type App struct {
	mu          sync.Mutex
	dir         string
	cfg         Config
	key         string
	st          *Static
	ag          *Agg
	reports     map[string]*Report
	skip        map[string]bool // partidas suas que não servem (remake, outro mapa)
	me          Account
	leagues     []LeagueEntry
	stErr       string
	errMsg      string
	keyBad      bool
	sync        struct{ Done, Total int }
	dirty       bool
	vis         *Vision
	live        *Live
	liveMsg     string
	liveAt      time.Time // última resposta sobre a partida atual
	liveNow     chan bool
	liveLog     []string
	askedOthers time.Time
	local       []localPlayer // o que a API local do jogo informou
	sel         *Select       // seleção de campeões em andamento
	lastPick    string        // o campeão travado na última seleção
	clientSt    string
	model       *Model
	upd         Updater
	fitted      int          // partidas usadas no último ajuste
	viewed      []string     // últimos campeões abertos em Runas e build
	hold        atomic.Int64 // até quando a coleta de fundo espera
	cancel      context.CancelFunc
	lps         []LP
	mdir        string    // pasta das suas partidas
	ended       time.Time // quando a última partida acabou
	syncNow     chan bool
	flop        map[string]int // vezes que a Riot falhou em cada partida; na terceira, espera meia hora
	flopAt      time.Time
	older       bool   // as partidas mais antigas já foram lidas
	synced      bool   // a primeira leitura das suas partidas terminou
	fresh       string // partida que acabou de entrar: a janela mostra o resumo
	nav         string // o que abrir quando a pessoa clica em um aviso
}

const wantGames = 100

var goodQueues = map[int]bool{420: true, 440: true, 400: true, 430: true, 480: true, 490: true}

func newApp(dir string) *App {
	a := &App{dir: dir, cfg: defaultConfig(), ag: newAgg(), reports: map[string]*Report{}, skip: map[string]bool{}, flop: map[string]int{}, model: guessModel(0), liveNow: make(chan bool, 1), syncNow: make(chan bool, 1)}
	if b, err := os.ReadFile(filepath.Join(dir, "config.json")); err == nil {
		if json.Unmarshal(b, &a.cfg) != nil {
			a.cfg = defaultConfig()
		}
	}
	if a.cfg.Notes == nil {
		a.cfg.Notes = map[string]string{}
	}
	if a.cfg.Styles == nil {
		a.cfg.Styles = Styles{}
	}
	if a.cfg.UI == nil {
		a.cfg.UI = map[string]string{}
	}
	if regions[a.cfg.Platform] == "" {
		a.cfg.Platform = "br1"
	}
	a.key, _ = unprotect(a.cfg.KeyEnc)
	a.loadAgg()
	return a
}

func (a *App) start() {
	go func() {
		for {
			st, err := loadStatic(a.dir)
			a.mu.Lock()
			if err == nil {
				a.st, a.stErr = st, ""
			} else {
				a.stErr = err.Error()
			}
			a.mu.Unlock()
			if err == nil {
				go a.preload(st)
				break
			}
			time.Sleep(15 * time.Second)
		}
		a.restart()
	}()
	go a.runLocal()
	go a.runSelect()
	go func() {
		for range time.Tick(45 * time.Second) {
			a.save()
			a.mu.Lock()
			playing := a.local != nil
			a.mu.Unlock()
			if !playing { // o ajuste usa o processador: não disputa com o jogo
				a.refit()
			}
		}
	}()
}

func (a *App) tierKey() string { return a.cfg.Platform + ":" + strings.Join(a.cfg.Tiers, "+") }
func (a *App) aggFile(tier string) string {
	return filepath.Join(a.dir, "elo-"+safeName(tier)+".gob")
}

// loadAgg abre a estatística dos elos escolhidos. Cada escolha tem o seu arquivo,
// então trocar de elo e voltar não perde nada.
func (a *App) loadAgg() {
	k := a.tierKey()
	a.model, a.fitted, a.dirty = guessModel(0), 0, false
	for _, f := range []string{a.aggFile(k), filepath.Join(a.dir, "elo.gob")} {
		ag := newAgg()
		if loadGob(f, ag) == nil && ag.Tier == k {
			a.ag = ag
			return
		}
	}
	a.ag = newAgg()
	a.ag.Tier = k
}

// refit reaprende os pesos quando há bastante partida nova. A conta é feita fora da trava.
func (a *App) refit() {
	a.mu.Lock()
	n, st, tier := 0, a.st, a.ag.Tier
	for _, p := range a.ag.Patches {
		n += len(p.Drafts)
	}
	if st == nil || n < minDrafts || a.fitted > 0 && n < a.fitted+max(300, a.fitted/10) {
		a.mu.Unlock()
		return
	}
	ds := a.ag.drafts()
	a.mu.Unlock()
	m := trainModel(ds, st)
	a.mu.Lock()
	if a.ag.Tier == tier {
		a.model, a.fitted = m, n
	}
	a.mu.Unlock()
}

// favorites são os campeões que merecem a linha do tempo completa.
func (a *App) favorites() map[string]bool {
	f := map[string]bool{}
	for _, c := range a.viewed {
		f[c] = true
	}
	for _, s := range a.cfg.Styles {
		if strings.HasPrefix(s, "champ:") {
			f[s[6:]] = true
		}
	}
	n := map[string]int{}
	for _, r := range a.reports {
		n[r.Champ]++
	}
	for range 3 {
		best := ""
		for c, x := range n {
			if !f[c] && x >= 5 && (best == "" || x > n[best]) {
				best = c
			}
		}
		if best != "" {
			f[best] = true
		}
	}
	return f
}

func (a *App) save() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dirty {
		a.ag.prune()
		if saveGob(a.aggFile(a.ag.Tier), a.ag) == nil {
			a.dirty = false
		}
	}
}

func (a *App) saveConfig() error {
	b, _ := json.MarshalIndent(a.cfg, "", " ")
	return writeAtomic(filepath.Join(a.dir, "config.json"), b)
}

// restart recomeça a coleta com a configuração atual.
func (a *App) restart() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.keyBad, a.errMsg = false, ""
	a.me, a.leagues = Account{}, nil
	a.reports, a.skip = map[string]*Report{}, map[string]bool{}
	a.sync.Done, a.sync.Total = 0, 0
	a.lps, a.mdir, a.synced, a.older, a.flopAt = nil, "", false, false, time.Time{}
	a.live, a.liveMsg, a.liveAt = nil, "", time.Time{}
	if a.ag.Tier != a.tierKey() {
		if a.dirty {
			saveGob(a.aggFile(a.ag.Tier), a.ag)
		}
		a.loadAgg()
	}
	if a.key == "" || a.st == nil || !strings.Contains(a.cfg.RiotID, "#") {
		return
	}
	ctx, c := context.WithCancel(context.Background())
	a.cancel = c
	r := newRiot(a.key, a.cfg.Platform)
	go a.runMine(ctx, r)
	if a.cfg.Collect {
		go a.runElo(ctx, r)
	}
}

// fail devolve true quando não adianta insistir.
func (a *App) fail(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		return true
	}
	if errors.Is(err, errKey) {
		first := !a.keyBad
		a.keyBad = true
		_, why, _ := strings.Cut(err.Error(), ": ")
		a.errMsg = "A Riot recusou a chave que termina em " + tail(a.key) + " (" + why + "). Chave recém-criada pode levar alguns minutos para valer, e o app confere de novo sozinho. Se ela for antiga, cole a atual em Ajustes."
		if first {
			go a.recheckKey(a.key, a.cfg.Platform, a.cfg.RiotID)
		}
		if a.cancel != nil {
			a.cancel()
		}
		return true
	}
	a.errMsg = err.Error()
	return false
}

func tail(k string) string { return k[max(0, len(k)-4):] }

// recheckKey testa a chave recusada a cada 45 segundos, por até 15 minutos, e retoma
// tudo quando ela passa a valer.
func (a *App) recheckKey(key, platform, id string) {
	name, tag, _ := strings.Cut(id, "#")
	for range 20 {
		time.Sleep(recheckEvery)
		a.mu.Lock()
		same := a.keyBad && a.key == key
		a.mu.Unlock()
		if !same {
			return // a pessoa já trocou
		}
		ctx, c := context.WithTimeout(context.Background(), 30*time.Second)
		_, err := newRiot(key, platform).account(ctx, strings.TrimSpace(name), strings.TrimSpace(tag))
		c()
		if err == nil || errors.Is(err, errNotFound) {
			a.restart()
			return
		}
	}
}

var recheckEvery = 45 * time.Second

func pause(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

func safeName(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, s)
}

func (a *App) runMine(ctx context.Context, r *Riot) {
	a.mu.Lock()
	name, tag, _ := strings.Cut(a.cfg.RiotID, "#")
	a.mu.Unlock()
	var me Account
	for {
		var err error
		me, err = r.account(ctx, strings.TrimSpace(name), strings.TrimSpace(tag))
		if err == nil {
			break
		}
		if errors.Is(err, errNotFound) {
			a.mu.Lock()
			if ctx.Err() == nil {
				a.errMsg = "Riot ID não encontrado. Confira o nome e a tag em Ajustes."
			}
			a.mu.Unlock()
			return
		}
		if a.fail(ctx, err) || !pause(ctx, 20*time.Second) {
			return
		}
	}
	// pasta pelo Riot ID: o código interno do jogador muda quando a chave muda de projeto
	mdir := filepath.Join(a.dir, "partidas", safeName(r.platform+"-"+strings.ToLower(me.GameName+"-"+me.TagLine)))
	skipFile := filepath.Join(a.dir, "partidas", filepath.Base(mdir)+"-ignoradas.json")
	a.mu.Lock()
	if ctx.Err() != nil {
		a.mu.Unlock()
		return
	}
	a.me, a.errMsg, a.mdir, a.synced = me, "", mdir, false
	a.loadLP()
	var sk []string
	if b, err := os.ReadFile(skipFile); err == nil && json.Unmarshal(b, &sk) == nil {
		for _, id := range sk {
			a.skip[id] = true
		}
	}
	if es, err := os.ReadDir(mdir); err == nil {
		for _, e := range es {
			if b, err := os.ReadFile(filepath.Join(mdir, e.Name())); err == nil {
				var rp Report
				if json.Unmarshal(b, &rp) == nil && rp.V == reportVersion {
					a.reports[rp.ID] = &rp
				}
			}
		}
	}
	a.mu.Unlock()
	go a.runLive(ctx, r, me)
	for {
		err := a.syncOnce(ctx, r, me, mdir, skipFile)
		if err != nil {
			if a.fail(ctx, err) {
				return
			}
		} else {
			a.mu.Lock()
			if ctx.Err() == nil {
				a.errMsg = ""
			}
			a.mu.Unlock()
		}
		// logo depois de uma partida, confere mais vezes até a Riot publicar o resultado
		wait := 3 * time.Minute
		a.mu.Lock()
		if time.Since(a.ended) < 10*time.Minute {
			wait = 20 * time.Second
		}
		a.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-a.syncNow:
		case <-time.After(wait):
		}
	}
}

func (a *App) syncOnce(ctx context.Context, r *Riot, me Account, mdir, skipFile string) error {
	lg, err := r.leagues(ctx, me.Puuid)
	if err != nil && !errors.Is(err, errNotFound) {
		return err
	}
	a.mu.Lock()
	if ctx.Err() == nil {
		a.leagues = lg
		if a.noteLP(lg, time.Now().UnixMilli()) {
			a.saveLP()
		}
	}
	a.mu.Unlock()
	ids, err := r.ids(ctx, false, me.Puuid, fmt.Sprintf("start=0&count=%d", wantGames))
	if err != nil {
		return err
	}
	a.mu.Lock()
	if time.Since(a.flopAt) > 30*time.Minute {
		a.flop, a.flopAt = map[string]int{}, time.Now()
	}
	var todo []string
	for _, id := range ids {
		if a.reports[id] == nil && !a.skip[id] && a.flop[id] < 3 {
			todo = append(todo, id)
		}
	}
	// uma partida que a Riot não entrega não segura as antigas
	stuck := !slices.ContainsFunc(todo, func(id string) bool { return a.flop[id] == 0 })
	older := stuck && len(a.reports)+len(a.skip)+len(a.flop) < 2*wantGames && len(ids) == wantGames && !a.older
	a.mu.Unlock()
	if older { // com as mais novas em dia, busca as anteriores para a evolução por semana
		more, err := r.ids(ctx, false, me.Puuid, fmt.Sprintf("start=%d&count=%d", wantGames, wantGames))
		if err != nil {
			return err
		}
		a.mu.Lock()
		for _, id := range more {
			if a.reports[id] == nil && !a.skip[id] && a.flop[id] < 3 {
				todo = append(todo, id)
			}
		}
		a.older = !slices.ContainsFunc(todo, func(id string) bool { return a.flop[id] == 0 })
	} else {
		a.mu.Lock()
	}
	a.sync.Done, a.sync.Total = 0, len(todo)
	st := a.st
	a.mu.Unlock()
	bad, skipped := 0, false
	for i, id := range todo {
		m, err := r.match(ctx, false, id)
		if err != nil && !errors.Is(err, errNotFound) {
			// uma partida com problema não pode travar as outras: fica para a próxima rodada
			if bad++; bad >= 3 || errors.Is(err, errKey) || ctx.Err() != nil {
				return err
			}
			a.mu.Lock()
			a.flop[id]++
			a.mu.Unlock()
			continue
		}
		bad = 0
		var rp *Report
		if err == nil && goodQueues[m.Info.Queue] && m.valid() {
			tl, terr := r.timeline(ctx, false, id)
			if errors.Is(terr, errKey) || ctx.Err() != nil {
				return terr
			}
			if terr != nil && !errors.Is(terr, errNotFound) {
				a.mu.Lock()
				a.flop[id]++
				a.mu.Unlock()
				continue
			}
			p := &tl
			if terr != nil {
				p = nil
			}
			rp = buildReport(&m, p, me.Puuid, st)
			a.mu.Lock()
			if ctx.Err() == nil {
				a.ag.add(&m, p, st) // a sua ranqueada também conta para o elo
				a.dirty = true
			}
			a.mu.Unlock()
		}
		if rp != nil {
			b, _ := json.Marshal(rp)
			if err := writeAtomic(filepath.Join(mdir, safeName(id)+".json"), b); err != nil {
				return errors.New("não consegui salvar no disco: " + err.Error())
			}
		}
		a.mu.Lock()
		if ctx.Err() != nil {
			a.mu.Unlock()
			return ctx.Err()
		}
		if rp != nil {
			a.reports[id] = rp
			// só a que acabou agora ganha resumo; as antigas entram caladas
			if end := rp.When + int64(rp.Dur)*1000; a.synced && time.Now().UnixMilli()-end < 45*60000 {
				a.checkGoal(time.Now().UnixMilli())
				a.saveConfig()
				a.fresh, a.ended = id, time.Now().Add(-9*time.Minute) // mais um minuto, para os PdL chegarem
				go a.notify(a.matchTitle(rp), "O resumo está pronto. Clique para ver o que pesou e a sua meta.", "resumo:"+id)
			}
		} else {
			a.skip[id] = true
			skipped = true
		}
		a.sync.Done = i + 1
		a.mu.Unlock()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() == nil {
		a.sync.Done = a.sync.Total
		a.synced = true
		if a.cfg.Goal.ID == "" && a.checkGoal(time.Now().UnixMilli()) {
			a.saveConfig()
		}
		if skipped {
			b, _ := json.Marshal(slices.Collect(maps.Keys(a.skip)))
			writeAtomic(skipFile, b)
		}
	}
	return nil
}

// runElo junta estatística anônima de partidas ranqueadas do elo, sem pressa.
func (a *App) runElo(ctx context.Context, r *Riot) {
	a.mu.Lock()
	tiers, st := append([]string{}, a.cfg.Tiers...), a.st
	a.mu.Unlock()
	if len(tiers) == 0 {
		return
	}
	divs := []string{"I", "II", "III", "IV"}
	for ctx.Err() == nil {
		es, err := r.ladder(ctx, tiers[rand.Intn(len(tiers))], divs[rand.Intn(4)], 1+rand.Intn(5))
		if err != nil {
			if a.fail(ctx, err) || !pause(ctx, 30*time.Second) {
				return
			}
			continue
		}
		rand.Shuffle(len(es), func(i, j int) { es[i], es[j] = es[j], es[i] })
		used := 0
		for _, e := range es {
			if e.Puuid == "" || e.Inactive {
				continue
			}
			if used++; used > 25 {
				break
			}
			since := time.Now().Add(-10 * 24 * time.Hour).Unix()
			ids, err := r.ids(ctx, true, e.Puuid, fmt.Sprintf("queue=420&startTime=%d&start=0&count=8", since))
			if err != nil {
				if errors.Is(err, errNotFound) {
					continue
				}
				if a.fail(ctx, err) || !pause(ctx, 15*time.Second) {
					return
				}
				continue
			}
			for _, id := range ids {
				a.mu.Lock()
				seen := a.ag.Seen[id] != 0
				a.mu.Unlock()
				if seen {
					continue
				}
				for time.Now().Unix() < a.hold.Load() {
					if !pause(ctx, time.Second) {
						return
					}
				}
				m, err := r.match(ctx, true, id)
				if err != nil {
					if errors.Is(err, errNotFound) {
						continue
					}
					if a.fail(ctx, err) || !pause(ctx, 15*time.Second) {
						return
					}
					continue
				}
				var tl *Timeline
				if m.Info.Queue == 420 && m.valid() {
					a.mu.Lock()
					fav := a.favorites()
					a.mu.Unlock()
					want := rand.Intn(6) == 0
					for i := range m.Info.P {
						want = want || fav[strings.ToLower(m.Info.P[i].Champ)]
					}
					if want {
						if t, err := r.timeline(ctx, true, id); err == nil {
							tl = &t
						} else if errors.Is(err, errKey) {
							a.fail(ctx, err)
							return
						}
					}
				}
				a.mu.Lock()
				if ctx.Err() == nil {
					a.ag.add(&m, tl, st)
					a.dirty = true
				}
				a.mu.Unlock()
			}
		}
		if used == 0 && !pause(ctx, 10*time.Second) {
			return
		}
	}
}

// mine devolve suas partidas, da mais nova para a mais velha.
func (a *App) mine(role string, ranked bool) []*Report {
	out := []*Report{}
	for _, r := range a.reports {
		if (role == "" || r.Role == role) && (!ranked || r.Queue == 420 || r.Queue == 440) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].When > out[j].When })
	return out
}

func (a *App) matchTitle(r *Report) string {
	res := "Derrota"
	if r.Win {
		res = "Vitória"
	}
	n := r.Champ
	if a.st != nil && a.st.Champs[r.Champ] != nil {
		n = a.st.Champs[r.Champ].Name
	}
	return fmt.Sprintf("%s de %s, %d/%d/%d", res, n, r.K, r.D, r.A)
}

// notify mostra um aviso do Windows, a não ser que a pessoa já esteja olhando o app.
func (a *App) notify(title, text, nav string) {
	a.mu.Lock()
	off := a.cfg.NoNotify
	a.mu.Unlock()
	if !off && !watching() {
		balloon(title, text, nav)
	}
}
