package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

type DraftReq struct {
	Role   string            `json:"role"`   // T J M B S
	Allies map[string]string `json:"allies"` // rota -> campeão
	Foes   map[string]string `json:"foes"`
	Bans   []string          `json:"bans"`
}

type Reason struct {
	Text string  `json:"text"`
	Pts  float64 `json:"pts"`
	Conf int     `json:"conf"` // -1 quando não vem de estatística
}
type Suggestion struct {
	Champ   string   `json:"champ"`
	Score   float64  `json:"score"`
	Reasons []Reason `json:"reasons"`
	N       int      `json:"n"`
	WR      float64  `json:"wr"`
	Margin  float64  `json:"margin"`
	Conf    int      `json:"conf"`
	MyN     int      `json:"myN"`
	MyW     int      `json:"myW"`
}
type BanIdea struct {
	Champ string  `json:"champ"`
	Text  string  `json:"text"`
	pts   float64 `json:"-"`
}
type DraftRes struct {
	Picks []Suggestion `json:"picks"`
	Bans  []BanIdea    `json:"bans"`
	Notes []string     `json:"notes"`
}

// style são as preferências por rota: letra de traço ou "champ:nome".
type Styles map[string]string

func shrink(w WL, center, k float64) float64 {
	return (float64(w.W) + center*k) / (float64(w.N) + k)
}

func pct(x float64) string { return strings.Replace(fmt.Sprintf("%.1f%%", x*100), ".", ",", 1) }

func games(n int) string {
	if n == 1 {
		return "1 jogo"
	}
	return fmt.Sprintf("%d jogos", n)
}

func personal(rs []*Report, role, champ, opp string) (w WL) {
	for _, r := range rs {
		if (role == "" || r.Role == role) && (champ == "" || r.Champ == champ) && (opp == "" || r.Opp == opp) {
			w.add(r.Win)
		}
	}
	return
}

// candidates são os campeões que de fato jogam a rota.
func candidates(st *Static, ag *Agg, rs []*Report, role string) map[string]bool {
	out := map[string]bool{}
	total := ag.games()
	for k, c := range st.Champs {
		n := ag.champ(role, k).N
		switch {
		case total >= 300 && n >= 5 && float64(n) >= float64(2*total)*0.004:
			out[k] = true
		case total < 300 && strings.Contains(c.Pos, role):
			out[k] = true
		}
	}
	mine := map[string]int{}
	for _, r := range rs {
		if r.Role == role {
			mine[r.Champ]++
		}
	}
	for k, n := range mine {
		if n >= 3 && st.Champs[k] != nil {
			out[k] = true
		}
	}
	return out
}

func vals(m map[string]string, st *Static) (out []*Champ) {
	for _, r := range []string{"T", "J", "M", "B", "S"} {
		if c := st.Champs[m[r]]; c != nil {
			out = append(out, c)
		}
	}
	return
}
func count(cs []*Champ, t string) (n int) {
	for _, c := range cs {
		if c.has(t) {
			n++
		}
	}
	return
}
func names(cs []*Champ, t string) string {
	var v []string
	for _, c := range cs {
		if c.has(t) {
			v = append(v, c.Name)
		}
	}
	if len(v) > 1 {
		return strings.Join(v[:len(v)-1], ", ") + " e " + v[len(v)-1]
	}
	return strings.Join(v, "")
}

func suggest(st *Static, ag *Agg, rs []*Report, sty Styles, md *Model, q DraftReq) DraftRes {
	res := DraftRes{Picks: []Suggestion{}, Bans: []BanIdea{}, Notes: []string{}}
	taken := map[string]bool{}
	for _, b := range q.Bans {
		taken[b] = true
	}
	ally := map[string]string{}
	for r, c := range q.Allies {
		if r != q.Role {
			ally[r] = c
			taken[c] = true
		}
	}
	for _, c := range q.Foes {
		taken[c] = true
	}
	delete(taken, "")
	al, fo := vals(ally, st), vals(q.Foes, st)
	opp := st.Champs[q.Foes[q.Role]]
	cand := candidates(st, ag, rs, q.Role)
	// composição: cada campeão é comparado com a média das opções da rota
	feat := map[string][nFactors]float64{}
	var avg [nFactors]float64
	for k := range cand {
		team := append(append([]*Champ{}, al...), st.Champs[k])
		f := compFeats(team, fo)
		feat[k] = f
		for i := range f {
			avg[i] += f[i] / float64(len(cand))
		}
	}
	known := math.Min(1, float64(len(al))/4) // com o time incompleto, pesa menos
	if len(al) < 2 {
		known = 0
	}
	mine := personal(rs, "", "", "")
	myAvg := shrink(mine, .5, 30)
	for k := range cand {
		if taken[k] {
			continue
		}
		c := st.Champs[k]
		s := Suggestion{Champ: k}
		add := func(p float64, f string, a ...any) {
			s.Score += p
			s.Reasons = append(s.Reasons, Reason{fmt.Sprintf(f, a...), math.Round(p*10) / 10, -1})
		}
		stat := func(w WL, p float64, f string, a ...any) {
			add(p, f, a...)
			s.Reasons[len(s.Reasons)-1].Conf = confLevel(w)
		}
		base := ag.champ(q.Role, k)
		if base.N > 0 {
			s.N, s.WR, s.Margin, s.Conf = base.N, float64(base.W)/float64(base.N), margin(base), confLevel(base)
		}
		if base.N >= 30 {
			stat(base, md.W[fBase]*baseLogit(base)*25, "%s de vitória no seu elo em %s", pct(s.WR), games(base.N))
		}
		if opp != nil {
			mu := ag.matchup(q.Role, k, opp.Key)
			if mu.N >= 8 {
				// só afirma vantagem quando ela passa da oscilação normal dessa amostra
				p := float64(mu.W) / float64(mu.N)
				exp := baseLogit(base) - baseLogit(ag.champ(q.Role, opp.Key))
				pts := md.W[fLane] * (deltaLogit(mu, exp, 60)) * 25
				word := "Equilibrado"
				if z := (p - .5) / math.Sqrt(.25/float64(mu.N)); z >= 1.28 {
					word = "Leva vantagem"
				} else if z <= -1.28 {
					word = "Sofre"
				}
				stat(mu, pts, "%s contra %s: %s em %s", word, opp.Name, pct(p), games(mu.N))
			}
			if p := personal(rs, q.Role, k, opp.Key); p.N >= 2 {
				stat(p, (shrink(p, myAvg, 20)-myAvg)*100, "Você tem %d vitórias em %s com ele contra %s", p.W, games(p.N), opp.Name)
			}
		}
		if q.Role == "B" || q.Role == "S" {
			a, b, o := k, ally["S"], ally["S"]
			if q.Role == "S" {
				a, b, o = ally["B"], k, ally["B"]
			}
			if d := ag.duo(a, b); d.N >= 8 {
				x := shrink(d, 0.5, 80) - 0.5
				if z := (float64(d.W)/float64(d.N) - 0.5) / math.Sqrt(0.25/float64(d.N)); math.Abs(z) >= 1.28 {
					word := "Boa dupla"
					if x < 0 {
						word = "Dupla fraca"
					}
					stat(d, md.W[fDuo]*deltaLogit(d, logit(shrink(ag.champ("B", a), .5, 150))+logit(shrink(ag.champ("S", b), .5, 150)), 80)*25, "%s com %s: %s em %s", word, st.name(o), pct(float64(d.W)/float64(d.N)), games(d.N))
				}
			}
		}
		me := personal(rs, q.Role, k, "")
		s.MyN, s.MyW = me.N, me.W
		if me.N >= 3 {
			fam := math.Min(float64(me.N), 20) / 20
			stat(me, fam+(shrink(me, myAvg, 25)-myAvg)*100, "Você: %d vitórias em %s", me.W, games(me.N))
		}
		switch pref := sty[q.Role]; {
		case strings.HasPrefix(pref, "champ:"):
			if pref[6:] == k {
				add(1.5, "É o seu principal nesta rota")
			}
		case pref == "p" && c.has("p"):
			add(1.5, "Suporte de proteção, o seu estilo")
		case pref == "h" && c.has("h"):
			add(1.5, "Hypercarry, o seu estilo")
		case pref != "" && pref != "p" && pref != "h" && c.has(pref):
			add(1.5, "Combina com o estilo que você escolheu")
		}
		// composição, com o peso que cada fator mostrou ter nas partidas do elo
		f := feat[k]
		for i := fNoMagic; i < nFactors; i++ {
			d := md.W[i] * (f[i] - avg[i]) * 25 * known
			if math.Abs(d) < .05 {
				continue
			}
			tx := ""
			switch i {
			case fNoMagic:
				if f[i] == 0 && c.Dmg != "P" {
					tx = "Traz dano mágico, que falta no time"
				} else if f[i] == 1 {
					tx = "O time ficaria sem dano mágico"
				}
			case fNoPhys:
				if f[i] == 0 && c.Dmg != "M" {
					tx = "Traz dano físico, que falta no time"
				} else if f[i] == 1 {
					tx = "O time ficaria sem dano físico"
				}
			case fNoFront:
				if f[i] == 0 && c.has("t") {
					tx = "Dá linha de frente ao time"
				}
			case fNoEngage:
				if f[i] == 0 && c.has("e") {
					tx = "Dá início de luta ao time"
				}
			case fProtect:
				if f[i] == 1 && c.has("p") && count(al, "h") > 0 {
					tx = "Protege " + names(al, "h")
				} else if f[i] == 1 && c.has("h") {
					tx = names(al, "p") + " protege você"
					if count(al, "p") > 1 {
						tx = names(al, "p") + " protegem você"
					}
				}
			case fExposed:
				if c.has("i") && f[i] > 0 {
					tx = "Pouca mobilidade contra " + names(fo, "d")
				}
			case fPeel:
				if f[i] == 1 && c.has("p") {
					tx = "Segura o mergulho de " + names(fo, "d")
				}
			case fShred:
				if f[i] == 1 && c.has("h") {
					tx = "Dano constante contra muitos tanques"
				}
			}
			if tx != "" {
				add(d, "%s", tx)
			} else {
				s.Score += d
			}
		}
		sort.SliceStable(s.Reasons, func(i, j int) bool { return math.Abs(s.Reasons[i].Pts) > math.Abs(s.Reasons[j].Pts) })
		if s.Reasons == nil {
			s.Reasons = []Reason{}
		}
		res.Picks = append(res.Picks, s)
	}
	sort.Slice(res.Picks, func(i, j int) bool {
		a, b := res.Picks[i], res.Picks[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		return a.Champ < b.Champ
	})
	if len(res.Picks) > 12 {
		res.Picks = res.Picks[:12]
	}

	// banimentos: fortes no elo, ruins para o seu campeão ou para você
	plan := q.Allies[q.Role]
	if p := sty[q.Role]; plan == "" && strings.HasPrefix(p, "champ:") {
		plan = p[6:]
	}
	total := ag.games()
	for k := range candidates(st, ag, nil, q.Role) {
		if taken[k] || k == plan {
			continue
		}
		b := BanIdea{Champ: k}
		w := ag.champ(q.Role, k)
		var tx []string
		if total >= 300 && w.N >= 30 {
			pick := float64(w.N) / float64(2*total)
			b.pts += (shrink(w, 0.5, 150) - 0.5) * 100 * math.Min(1, pick*12)
			tx = append(tx, pct(float64(w.W)/float64(w.N))+" de vitória em "+games(w.N))
		}
		if plan != "" {
			if mu := ag.matchup(q.Role, k, plan); mu.N >= 8 {
				d := shrink(mu, 0.5, 40) - 0.5
				b.pts += d * 100
				if d > 0.004 {
					tx = append(tx, fmt.Sprintf("vence %s em %s de %s", st.name(plan), pct(float64(mu.W)/float64(mu.N)), games(mu.N)))
				}
			}
		}
		if p := personal(rs, q.Role, "", k); p.N >= 3 && p.W*2 < p.N {
			b.pts += (0.5 - shrink(p, 0.5, 6)) * 30
			tx = append(tx, fmt.Sprintf("você perdeu %d de %d contra ele", p.N-p.W, p.N))
		}
		if b.pts > 0.3 && len(tx) > 0 {
			b.Text = strings.Join(tx, ", ")
			res.Bans = append(res.Bans, b)
		}
	}
	sort.Slice(res.Bans, func(i, j int) bool {
		if res.Bans[i].pts != res.Bans[j].pts {
			return res.Bans[i].pts > res.Bans[j].pts
		}
		return res.Bans[i].Champ < res.Bans[j].Champ
	})
	if len(res.Bans) > 5 {
		res.Bans = res.Bans[:5]
	}

	full := al
	if m := st.Champs[q.Allies[q.Role]]; m != nil {
		full = append(append([]*Champ{}, al...), m)
	}
	if len(full) >= 4 {
		if count(full, "t") == 0 {
			res.Notes = append(res.Notes, "Seu time está sem linha de frente.")
		}
		if count(full, "e") == 0 {
			res.Notes = append(res.Notes, "Seu time tem pouco início de luta. Jogar por contra-ataque ajuda.")
		}
	}
	res.Notes = append(res.Notes, foeNotes(fo)...)
	return res
}

func foeNotes(fo []*Champ) (n []string) {
	if len(fo) < 3 {
		return
	}
	ph, mg := 0, 0
	for _, c := range fo {
		if c.Dmg == "P" {
			ph++
		}
		if c.Dmg == "M" {
			mg++
		}
	}
	if ph >= 3 && ph > mg {
		n = append(n, fmt.Sprintf("%d dos %d inimigos causam dano físico: armadura rende mais.", ph, len(fo)))
	}
	if mg >= 3 && mg > ph {
		n = append(n, fmt.Sprintf("%d dos %d inimigos causam dano mágico: resistência mágica rende mais.", mg, len(fo)))
	}
	if count(fo, "u") >= 2 {
		n = append(n, "Muita cura do outro lado ("+names(fo, "u")+"): considere um item que reduz cura.")
	}
	if count(fo, "t") >= 3 {
		n = append(n, "Muitos tanques do outro lado: considere penetração ou dano por vida máxima.")
	}
	return
}

type BuildItem struct {
	ID   int     `json:"id"`
	Pick float64 `json:"pick"`
	N    int     `json:"n"`
	W    int     `json:"w"`
}
type BuildRunes struct {
	Key string `json:"key"`
	N   int    `json:"n"`
	W   int    `json:"w"`
}
type BuildSide struct {
	N      int          `json:"n"`
	W      int          `json:"w"`
	Runes  []BuildRunes `json:"runes"`
	Boots  []BuildItem  `json:"boots"`
	Items  []BuildItem  `json:"items"`
	Supp   []BuildItem  `json:"supp"`
	Spells []BuildRunes `json:"spells"`
}
type BuildRes struct {
	Elo   BuildSide `json:"elo"`
	Mine  BuildSide `json:"mine"`
	Start []int     `json:"start"`
	Order []int     `json:"order"`
	Notes []string  `json:"notes"`
	Buy   OrderRes  `json:"buy"`   // ordem de compra no elo
	MyBuy OrderRes  `json:"myBuy"` // a sua
}

func side(st *Static, w WL, runes, spells map[string]WL, items map[int]WL) BuildSide {
	b := BuildSide{N: w.N, W: w.W, Runes: []BuildRunes{}, Boots: []BuildItem{}, Items: []BuildItem{}, Supp: []BuildItem{}, Spells: []BuildRunes{}}
	top := func(m map[string]WL, n int) []BuildRunes {
		v := []BuildRunes{}
		for k, x := range m {
			v = append(v, BuildRunes{k, x.N, x.W})
		}
		sort.Slice(v, func(i, j int) bool {
			if v[i].N != v[j].N {
				return v[i].N > v[j].N
			}
			return v[i].Key < v[j].Key
		})
		if len(v) > n {
			v = v[:n]
		}
		return v
	}
	b.Runes, b.Spells = top(runes, 3), top(spells, 2)
	for id, x := range items {
		bi := BuildItem{ID: id, N: x.N, W: x.W}
		if w.N > 0 {
			bi.Pick = float64(x.N) / float64(w.N)
		}
		it := st.Items[id]
		switch {
		case suppItem(id):
			b.Supp = append(b.Supp, bi)
		case it == nil:
		case it.Boots:
			b.Boots = append(b.Boots, bi)
		case it.Final:
			b.Items = append(b.Items, bi)
		}
	}
	cut := func(v []BuildItem, n int) []BuildItem {
		sort.Slice(v, func(i, j int) bool {
			if v[i].N != v[j].N {
				return v[i].N > v[j].N
			}
			return v[i].ID < v[j].ID
		})
		if len(v) > n {
			v = v[:n]
		}
		return v
	}
	b.Boots, b.Items, b.Supp = cut(b.Boots, 3), cut(b.Items, 10), cut(b.Supp, 2)
	return b
}

func build(st *Static, ag *Agg, rs []*Report, champ, role string, foes map[string]string) BuildRes {
	res := BuildRes{Start: []int{}, Order: []int{}, Notes: []string{}}
	res.Elo = side(st, ag.champ(role, champ),
		merged(ag, role, champ, func(c *ChampRole) map[string]*WL { return c.Runes }),
		merged(ag, role, champ, func(c *ChampRole) map[string]*WL { return c.Spells }),
		merged(ag, role, champ, func(c *ChampRole) map[int]*WL { return c.Items }))
	ru, sp, it := map[string]*WL{}, map[string]*WL{}, map[int]*WL{}
	starts, orders := map[string]*WL{}, map[string]*WL{}
	keep := map[string][]int{}
	var w WL
	for _, r := range rs {
		if r.Champ != champ || r.Role != role {
			continue
		}
		w.add(r.Win)
		if r.Runes != "" {
			up(ru, r.Runes, r.Win)
		}
		up(sp, r.Spells, r.Win)
		for _, i := range uniq(r.Items) {
			if st.keepItem(i) {
				up(it, i, r.Win)
			}
		}
		if len(r.Start) > 0 {
			s := append([]int{}, r.Start...)
			sort.Ints(s)
			k := fmt.Sprint(s)
			keep[k] = s
			up(starts, k, r.Win)
		}
		var o []int
		for _, b := range r.Buys {
			if x := st.Items[b.Item]; x != nil && x.Final {
				o = append(o, b.Item)
			}
		}
		if o = uniq(o); len(o) >= 3 {
			k := "o" + fmt.Sprint(o[:3])
			keep[k] = o[:3]
			up(orders, k, r.Win)
		}
	}
	plain := func(m map[string]*WL) map[string]WL {
		o := map[string]WL{}
		for k, v := range m {
			o[k] = *v
		}
		return o
	}
	im := map[int]WL{}
	for k, v := range it {
		im[k] = *v
	}
	res.Mine = side(st, w, plain(ru), plain(sp), im)
	best := func(m map[string]*WL) []int {
		bk, bn := "", 0
		for k, v := range m {
			if v.N > bn || (v.N == bn && k < bk) {
				bk, bn = k, v.N
			}
		}
		if bn == 0 {
			return []int{}
		}
		return keep[bk]
	}
	res.Start, res.Order = best(starts), best(orders)
	fo := vals(foes, st)
	res.Notes = append(res.Notes, foeNotes(fo)...)
	res.Buy = mergeOrder(ag, role, champ).result(st, foes[role], fo)
	mo := newOrder()
	for _, r := range rs {
		if r.Champ == champ && r.Role == role && r.HasTL {
			mo.add(r.Start, r.Buys, r.Skills, nil, r.Win, st)
		}
	}
	res.MyBuy = mo.result(st, "", nil)
	return res
}
