package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
	"time"
)

/* ---------- histórico de PdL ---------- */

// LP é o seu elo em um momento. V conta os PdL desde o Ferro IV, para medir subida e
// queda mesmo quando muda de divisão.
type LP struct {
	T int64  `json:"t"`
	Q string `json:"q"`
	V int    `json:"v"`
	W int    `json:"w"`
	L int    `json:"l"`
}

func lpValue(tier, rank string, lp int) int {
	i := slices.Index([]string{"IRON", "BRONZE", "SILVER", "GOLD", "PLATINUM", "EMERALD", "DIAMOND"}, tier)
	if i < 0 {
		return 2800 + lp // Mestre para cima não tem divisão
	}
	return i*400 + max(0, slices.Index([]string{"IV", "III", "II", "I"}, rank))*100 + lp
}

// noteLP guarda o elo quando ele muda. Roda com a.mu preso; devolve se há o que salvar.
func (a *App) noteLP(lg []LeagueEntry, now int64) bool {
	changed := false
	for _, e := range lg {
		n := LP{now, e.Queue, lpValue(e.Tier, e.Rank, e.LP), e.Wins, e.Losses}
		var last *LP
		for i := range a.lps {
			if a.lps[i].Q == e.Queue {
				last = &a.lps[i]
			}
		}
		if last == nil || last.V != n.V || last.W != n.W || last.L != n.L {
			a.lps = append(a.lps, n)
			changed = true
		}
	}
	if len(a.lps) > 3000 {
		a.lps = a.lps[len(a.lps)-3000:]
	}
	return changed
}

// lpOf diz quantos PdL a partida valeu. Só responde quando dá para ter certeza: uma
// única partida entre as duas medições, com o mesmo resultado.
func lpOf(lps []LP, r *Report) (int, bool) {
	q := map[int]string{420: "RANKED_SOLO_5x5", 440: "RANKED_FLEX_SR"}[r.Queue]
	if q == "" {
		return 0, false
	}
	end := r.When + int64(r.Dur)*1000
	var p *LP
	for i := range lps {
		c := &lps[i]
		if c.Q != q {
			continue
		}
		if p != nil && p.T < end && c.T >= end-60000 && c.W+c.L == p.W+p.L+1 && (c.W > p.W) == r.Win {
			return c.V - p.V, true
		}
		p = c
	}
	return 0, false
}

/* ---------- meta ---------- */

// Goal é um erro para eliminar, uma partida de cada vez.
type Goal struct {
	ID    string   `json:"id"`
	Since int64    `json:"since"`
	Done  []string `json:"done"`  // cumpridas ou trocadas há pouco, para variar
	Won   string   `json:"won"`   // a última meta cumprida 3 vezes seguidas
	WonAt string   `json:"wonAt"` // e a partida em que isso aconteceu
}

var goalText = map[string]string{
	"early":     "Morrer no máximo 2 vezes antes dos 14 minutos",
	"gank":      "Não morrer na rota para 2 ou mais inimigos",
	"alone":     "Não morrer longe do time no lado inimigo depois dos 14 minutos",
	"objective": "Estar vivo quando o inimigo for pegar dragão, Arauto ou Barão",
	"cs":        "Chegar aos 10 minutos com menos de 15 de farm atrás do oponente",
	"csdrop":    "Manter o ritmo de farm depois dos 15 minutos",
	"vision":    "Terminar com pelo menos 70% da visão do seu oponente",
	"kp":        "Participar de 40% ou mais dos abates do time",
	"bounty":    "Não entregar recompensa de 300 ou mais de ouro",
}

const goalStreak = 3

// goalRun lê as partidas desde que a meta começou, da mais nova para a mais velha.
func goalRun(g Goal, rs []*Report) (hit []bool) {
	for _, r := range rs {
		if r.When >= g.Since && applies(g.ID, r) {
			hit = append(hit, !slices.Contains(r.Flags, g.ID))
		}
	}
	return
}

func streak(hit []bool) (n int) {
	for _, ok := range hit {
		if !ok {
			break
		}
		n++
	}
	return
}

// pickGoal escolhe o erro mais frequente nas suas últimas partidas, com mais peso para
// os que comprovadamente aparecem nas derrotas.
func pickGoal(rs []*Report, avoid []string) string {
	if len(rs) > 25 {
		rs = rs[:25]
	}
	cost := map[string]float64{}
	for _, p := range analyze(rs).Patterns {
		cost[p.ID] = max(0, p.WoWR-p.WithWR)
	}
	best, bs := "", 0.0
	ids := make([]string, 0, len(goalText))
	for f := range goalText {
		ids = append(ids, f)
	}
	sort.Strings(ids)
	for _, f := range ids {
		n, k := 0, 0
		for _, r := range rs {
			if applies(f, r) {
				n++
				if slices.Contains(r.Flags, f) {
					k++
				}
			}
		}
		if n < minSample || k < 2 || slices.Contains(avoid, f) {
			continue
		}
		if s := float64(k) / float64(n) * (.15 + cost[f]); s > bs {
			best, bs = f, s
		}
	}
	return best
}

// checkGoal escolhe a primeira meta e passa para a próxima quando a atual é cumprida 3
// vezes seguidas. Roda com a.mu preso; devolve se há o que salvar.
func (a *App) checkGoal(now int64) bool {
	g, rs := &a.cfg.Goal, a.mine("", false)
	if g.ID != "" && goalText[g.ID] != "" {
		if streak(goalRun(*g, rs)) < goalStreak {
			return false
		}
		g.Won = g.ID
		for _, r := range rs {
			if applies(g.ID, r) {
				g.WonAt = r.ID
				break
			}
		}
	}
	return a.nextGoal(now)
}

func (a *App) nextGoal(now int64) bool {
	g := &a.cfg.Goal
	if g.ID != "" {
		g.Done = append(g.Done, g.ID)
		if len(g.Done) > 3 {
			g.Done = g.Done[len(g.Done)-3:]
		}
	}
	old := g.ID
	g.ID, g.Since = pickGoal(a.mine("", false), g.Done), now
	return old != g.ID || old != ""
}

/* ---------- resumo da partida ---------- */

type Fault struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Why   string `json:"why"`
	Tip   string `json:"tip"`
}
type GoalView struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Tip    string `json:"tip"`
	Streak int    `json:"streak"`
	Hits   int    `json:"hits"`
	Of     int    `json:"of"`
	Here   string `json:"here"` // nesta partida: ok, no ou vazio (não se aplicava)
}
type Summary struct {
	ID      string    `json:"id"`
	LP      *int      `json:"lp"`
	Moments []string  `json:"moments"`
	Faults  []Fault   `json:"faults"`
	Good    []string  `json:"good"`
	Goal    *GoalView `json:"goal"`
	Won     string    `json:"won"` // meta que esta partida completou
}

func clock(s int) string { return fmt.Sprintf("%d:%02d", s/60, s%60) }
func dec1(v float64) string {
	return strings.Replace(fmt.Sprintf("%.1f", v), ".", ",", 1)
}
func gold(v int) string {
	switch {
	case v >= 100:
		return thousands(v) + " à frente"
	case v <= -100:
		return thousands(-v) + " atrás"
	}
	return "empatado"
}
func thousands(v int) string {
	if v >= 1000 {
		return fmt.Sprintf("%d.%03d", v/1000, v%1000)
	}
	return fmt.Sprint(v)
}

// moments acha os trechos de até 5 minutos em que mais mudou a diferença de ouro contra
// o oponente de rota.
func moments(r *Report, opp string) []string {
	g := r.GoldDiff
	const span = 5
	lo, hi, li, hii := 0, 0, 0, 0
	for i := span; i < len(g); i++ {
		if d := g[i] - g[i-span]; d < lo {
			lo, li = d, i
		} else if d > hi {
			hi, hii = d, i
		}
	}
	text := func(i int, deaths bool) string {
		s := fmt.Sprintf("Entre %d e %d minutos você foi de %s para %s", i-span, i, gold(g[i-span]), gold(g[i]))
		n := 0
		for _, d := range r.Deaths {
			if d.T >= (i-span)*60 && d.T < i*60 {
				n++
			}
		}
		if deaths && n == 1 {
			s += ", com 1 morte sua no trecho"
		} else if deaths && n > 1 {
			s += fmt.Sprintf(", com %d mortes suas no trecho", n)
		}
		return s + "."
	}
	out := []string{}
	if lo <= -600 {
		out = append(out, text(li, true))
	}
	if hi >= 600 {
		out = append(out, text(hii, false))
	}
	if len(out) == 0 && len(g) > 15 {
		if v := g[15]; v < 500 && v > -500 {
			out = append(out, fmt.Sprintf("Rota equilibrada contra %s: %s em ouro aos 15 minutos, sem nenhuma virada grande.", opp, gold(v)))
		} else {
			out = append(out, fmt.Sprintf("Aos 15 minutos você estava %s em ouro. A diferença veio aos poucos, sem um lance que mudou tudo.", gold(v)))
		}
	}
	return out
}

func faultWhy(f string, r *Report) string {
	var at []string
	for _, d := range r.Deaths {
		if slices.Contains(d.Why, f) || f == "early" && d.T < 14*60 {
			at = append(at, clock(d.T))
		}
	}
	switch f {
	case "early", "gank", "alone", "objective", "bounty":
		if len(at) > 0 {
			return "Aos " + strings.Join(at, ", ")
		}
	case "lead":
		if len(r.GoldDiff) > 15 {
			return "Aos 15 minutos você estava " + gold(r.GoldDiff[15]) + " em ouro"
		}
	case "cs":
		return fmt.Sprintf("Você tinha %d de farm aos 10 minutos, %d a menos que ele", r.CS10, -r.CSd10)
	case "csdrop":
		return fmt.Sprintf("De %s por minuto até os 15 para %s depois", dec1(float64(r.CS15)/15), dec1(float64(r.CS-r.CS15)/(float64(r.Dur)/60-15)))
	case "vision":
		return fmt.Sprintf("%d de visão contra %d dele", r.Vision, r.OppVis)
	case "kp":
		return fmt.Sprintf("%d%% dos abates do time", int(math.Round(r.KP*100)))
	}
	return ""
}

// strengths compara a partida com a sua própria média na mesma rota.
func strengths(r *Report, rs []*Report) []string {
	var prev []*Report
	for _, x := range rs {
		if x.When < r.When && x.Role == r.Role && len(prev) < 20 {
			prev = append(prev, x)
		}
	}
	out := []string{}
	if len(prev) >= minSample {
		var d, cs, kp float64
		for _, x := range prev {
			d += float64(x.D)
			cs += float64(x.CS) / (float64(x.Dur) / 60)
			kp += x.KP
		}
		n := float64(len(prev))
		d, cs, kp = d/n, cs/n, kp/n
		if float64(r.D) <= d-2 {
			out = append(out, fmt.Sprintf("Morreu %d vezes; sua média é %s.", r.D, dec1(d)))
			if r.D == 1 {
				out[0] = fmt.Sprintf("Morreu 1 vez só; sua média é %s.", dec1(d))
			} else if r.D == 0 {
				out[0] = fmt.Sprintf("Não morreu nenhuma vez; sua média é %s.", dec1(d))
			}
		}
		if v := float64(r.CS) / (float64(r.Dur) / 60); r.Role != "S" && v >= cs+.7 {
			out = append(out, fmt.Sprintf("Farm de %s por minuto; sua média é %s.", dec1(v), dec1(cs)))
		}
		if r.KP >= kp+.12 {
			out = append(out, fmt.Sprintf("Participou de %d%% dos abates; sua média é %d%%.", int(math.Round(r.KP*100)), int(math.Round(kp*100))))
		}
	}
	if len(r.GoldDiff) > 15 && r.GoldDiff[15] >= 500 {
		out = append(out, "Saiu da rota "+gold(r.GoldDiff[15])+" em ouro.")
	}
	if len(out) > 2 {
		out = out[:2]
	}
	return out
}

func (a *App) goalView(at string) *GoalView {
	g := a.cfg.Goal
	if goalText[g.ID] == "" {
		return nil
	}
	rs := a.mine("", false)
	run := goalRun(g, rs)
	v := &GoalView{ID: g.ID, Text: goalText[g.ID], Tip: flagText[g.ID].Tip, Streak: streak(run), Of: len(run)}
	for _, ok := range run {
		if ok {
			v.Hits++
		}
	}
	if r := a.reports[at]; r != nil && r.When >= g.Since && applies(g.ID, r) {
		v.Here = "ok"
		if slices.Contains(r.Flags, g.ID) {
			v.Here = "no"
		}
	}
	return v
}

// summary monta o resumo de uma partida. Roda com a.mu preso.
func (a *App) summary(r *Report) Summary {
	rs := a.mine("", false)
	opp := r.Opp
	if a.st != nil && a.st.Champs[r.Opp] != nil {
		opp = a.st.Champs[r.Opp].Name
	}
	s := Summary{ID: r.ID, Moments: moments(r, opp), Faults: []Fault{}, Good: strengths(r, rs), Goal: a.goalView(r.ID)}
	if n, ok := lpOf(a.lps, r); ok {
		s.LP = &n
	}
	if a.cfg.Goal.WonAt == r.ID {
		s.Won = goalText[a.cfg.Goal.Won]
	}
	// primeiro os erros que mais custam a você, depois os outros
	order := []string{}
	for _, p := range analyze(rs).Patterns {
		order = append(order, p.ID)
	}
	rank := func(f string) int {
		if f == a.cfg.Goal.ID {
			return -1
		}
		if i := slices.Index(order, f); i >= 0 {
			return i
		}
		return 50 + slices.Index([]string{"lead", "objective", "early", "gank", "alone", "bounty", "cs", "csdrop", "kp", "vision"}, f)
	}
	fl := slices.Clone(r.Flags)
	sort.SliceStable(fl, func(i, j int) bool { return rank(fl[i]) < rank(fl[j]) })
	for _, f := range fl {
		if t, ok := flagText[f]; ok && len(s.Faults) < 3 {
			s.Faults = append(s.Faults, Fault{f, t.Title, faultWhy(f, r), t.Tip})
		}
	}
	return s
}

func (a *App) apiSummary(r *http.Request) (any, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rp := a.reports[r.URL.Query().Get("id")]
	if rp == nil {
		return msg{"partida não encontrada"}, 404
	}
	return map[string]any{"match": rp, "summary": a.summary(rp)}, 200
}

// apiGoal mostra a meta; com {"next":true} troca por outra.
func (a *App) apiGoal(r *http.Request) (any, int) {
	var in struct{ Next bool }
	read(r, &in)
	a.mu.Lock()
	defer a.mu.Unlock()
	if in.Next && a.cfg.Goal.ID != "" {
		a.nextGoal(time.Now().UnixMilli())
		if a.cfg.Goal.ID == "" { // acabaram os erros frequentes: volta aos já vistos
			a.cfg.Goal.Done = nil
			a.nextGoal(time.Now().UnixMilli())
		}
		a.saveConfig()
	}
	return map[string]any{"goal": a.goalView("")}, 200
}

/* ---------- evolução por semana ---------- */

// Week resume as partidas de uma semana, de segunda a domingo. Sem dado, o campo é nil.
type Week struct {
	Start  int64    `json:"start"`
	N      int      `json:"n"`
	W      int      `json:"w"`
	Deaths *float64 `json:"deaths"`
	CSM    *float64 `json:"csm"`
	Gold15 *float64 `json:"gold15"`
	KP     *float64 `json:"kp"`
	Err    *float64 `json:"err"`
}

func monday(t time.Time) time.Time {
	d := (int(t.Weekday()) + 6) % 7
	return time.Date(t.Year(), t.Month(), t.Day()-d, 0, 0, 0, 0, t.Location())
}

const maxWeeks = 12

func weeks(rs []*Report, now time.Time) []Week {
	if len(rs) == 0 {
		return []Week{}
	}
	first := monday(now).AddDate(0, 0, -7*(maxWeeks-1))
	if o := monday(time.UnixMilli(rs[len(rs)-1].When).In(now.Location())); o.After(first) {
		first = o
	}
	out := []Week{}
	for s := first; !s.After(now); s = s.AddDate(0, 0, 7) {
		w, end := Week{Start: s.UnixMilli()}, s.AddDate(0, 0, 7).UnixMilli()
		var sum [5]float64
		var n [5]int
		add := func(i int, v float64) { sum[i] += v; n[i]++ }
		for _, r := range rs {
			if r.When < w.Start || r.When >= end {
				continue
			}
			w.N++
			if r.Win {
				w.W++
			}
			add(0, float64(r.D))
			if r.Role != "S" {
				add(1, float64(r.CS)/(float64(r.Dur)/60))
			}
			if len(r.GoldDiff) > 15 {
				add(2, float64(r.GoldDiff[15]))
			}
			add(3, r.KP*100)
			if r.HasTL {
				add(4, float64(len(r.Flags)))
			}
		}
		for i, p := range []**float64{&w.Deaths, &w.CSM, &w.Gold15, &w.KP, &w.Err} {
			if n[i] > 0 {
				v := sum[i] / float64(n[i])
				*p = &v
			}
		}
		out = append(out, w)
	}
	return out
}

func (a *App) lpFile() string { return a.mdir + "-pdl.json" }

func (a *App) loadLP() {
	a.lps = nil
	if b, err := os.ReadFile(a.lpFile()); err == nil {
		json.Unmarshal(b, &a.lps)
	}
}
func (a *App) saveLP() {
	if b, err := json.Marshal(a.lps); err == nil && a.mdir != "" {
		writeAtomic(a.lpFile(), b)
	}
}
