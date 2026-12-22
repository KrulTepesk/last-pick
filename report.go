package main

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

const reportVersion = 3

// Report é o resumo de uma partida sua. Dos outros jogadores fica só o campeão.
type Report struct {
	V        int      `json:"v"`
	ID       string   `json:"id"`
	When     int64    `json:"when"`
	Dur      int      `json:"dur"`
	Queue    int      `json:"queue"`
	Patch    string   `json:"patch"`
	Role     string   `json:"role"`
	Champ    string   `json:"champ"`
	Opp      string   `json:"opp"`
	Win      bool     `json:"win"`
	K        int      `json:"k"`
	D        int      `json:"d"`
	A        int      `json:"a"`
	CS       int      `json:"cs"`
	KP       float64  `json:"kp"`
	DmgShare float64  `json:"dmgShare"`
	Vision   int      `json:"vision"`
	OppVis   int      `json:"oppVision"`
	OppCS    int      `json:"oppCs"`
	Pinks    int      `json:"pinks"`
	Items    []int    `json:"items"`
	Buys     []Buy    `json:"buys"`
	Start    []int    `json:"start"`
	Skills   string   `json:"skills"`
	Runes    string   `json:"runes"`
	Spells   string   `json:"spells"`
	Allies   []string `json:"allies"`
	Foes     []string `json:"foes"`
	Blue     bool     `json:"blue"`
	GoldDiff []int    `json:"goldDiff"` // por minuto, contra seu oponente de rota
	CSd10    int      `json:"csd10"`
	CS10     int      `json:"cs10"`
	CS15     int      `json:"cs15"`
	Deaths   []Death  `json:"deaths"`
	Flags    []string `json:"flags"`
	HasTL    bool     `json:"hasTl"`
}
type Buy struct {
	Item int `json:"item"`
	T    int `json:"t"`
}
type Death struct {
	T      int      `json:"t"`
	X      int      `json:"x"`
	Y      int      `json:"y"`
	By     string   `json:"by"`
	N      int      `json:"n"`
	Bounty int      `json:"bounty"`
	Why    []string `json:"why"`
}

type flagInfo struct{ Title, Tip string }

var flagText = map[string]flagInfo{
	"early":     {"3 ou mais mortes antes dos 14 minutos", "Depois da segunda morte na rota, jogue pelo farm embaixo da torre até o próximo item, em vez de tentar recuperar a troca."},
	"gank":      {"Morte na rota para 2 ou mais inimigos", "Antes de avançar a onda, confira onde o caçador inimigo apareceu por último. Sem essa informação, segure a onda no seu lado."},
	"alone":     {"Morte longe do time, no lado inimigo, depois dos 14 minutos", "Só passe do rio na lateral quando souber onde estão pelo menos 3 inimigos."},
	"objective": {"Morte até 1 minuto antes de o inimigo pegar dragão, Arauto ou Barão", "Um minuto antes do objetivo, pare de disputar onda lateral: volte à base ou chegue junto com o time."},
	"lead":      {"Derrota depois de estar 500 de ouro à frente aos 15 minutos", "Com vantagem, reveja o que fez entre 15 e 25 minutos: é ali que ela costuma ser devolvida."},
	"cs":        {"15 ou mais de farm atrás do oponente aos 10 minutos", "Treine os 10 primeiros minutos e aceite perder troca para não perder onda batendo na torre."},
	"csdrop":    {"Farm por minuto cai mais de 30% depois da rota", "Entre um objetivo e outro, pegue a onda lateral mais próxima antes de agrupar."},
	"vision":    {"Placar de visão bem abaixo do oponente da mesma função", "Compre sentinela de controle em cada volta à base e use o amuleto assim que recarregar."},
	"kp":        {"Participação em menos de 40% dos abates do time", "Olhe o mapa a cada onda limpa e vá junto quando o time começar uma luta perto."},
	"bounty":    {"Entregou recompensa de 300 ou mais de ouro", "Com recompensa na cabeça, sua morte vale mais que o abate. Entre na luta por último."},
}

func cheb(p Pt, x, y int) float64 { return math.Hypot(float64(p.X-x), float64(p.Y-y)) }

// buildReport resume a partida do jogador "puuid". tl pode ser nil.
func buildReport(m *Match, tl *Timeline, puuid string, st *Static) *Report {
	if !m.valid() {
		return nil
	}
	var me, op *Participant
	for i := range m.Info.P {
		if m.Info.P[i].Puuid == puuid {
			me = &m.Info.P[i]
		}
	}
	if me == nil {
		return nil
	}
	r := &Report{V: reportVersion, ID: m.Metadata.MatchID, When: m.Info.Creation, Dur: m.Info.Duration, Queue: m.Info.Queue,
		Patch: patchOf(m.Info.Version), Role: posLetter[me.Pos], Champ: strings.ToLower(me.Champ), Win: me.Win, K: me.K, D: me.D, A: me.A,
		CS: me.cs(), Vision: me.Vision, Pinks: me.Pinks, Runes: me.runes(), Spells: spellKey(me.S1, me.S2), Blue: me.Team == 100}
	kills, dmg := 0, 0
	champ := map[int]string{}
	team := map[int]int{}
	for i := range m.Info.P {
		p := &m.Info.P[i]
		c := strings.ToLower(p.Champ)
		champ[p.ID], team[p.ID] = c, p.Team
		if p.Team == me.Team {
			kills += p.K
			dmg += p.Dmg
			if p != me {
				r.Allies = append(r.Allies, c)
			}
		} else {
			r.Foes = append(r.Foes, c)
			if p.Pos == me.Pos {
				op = p
			}
		}
	}
	if kills > 0 {
		r.KP = float64(me.K+me.A) / float64(kills)
	}
	if dmg > 0 {
		r.DmgShare = float64(me.Dmg) / float64(dmg)
	}
	for _, it := range me.items() {
		if x := st.Items[it]; x != nil && (it != me.Quest || x.Boots) {
			r.Items = append(r.Items, it)
		}
	}
	if op == nil {
		return nil
	}
	r.Opp, r.OppVis, r.OppCS = strings.ToLower(op.Champ), op.Vision, op.cs()

	flags := map[string]bool{}
	min := float64(r.Dur) / 60
	if tl != nil && len(tl.Info.Frames) > 5 {
		r.HasTL = true
		mk, ok := strconv.Itoa(me.ID), strconv.Itoa(op.ID)
		fr := tl.Info.Frames
		for i := range fr {
			a, b := fr[i].PF[mk], fr[i].PF[ok]
			r.GoldDiff = append(r.GoldDiff, a.Gold-b.Gold)
			if i == 10 {
				r.CS10 = a.Minions + a.Jungle
				r.CSd10 = r.CS10 - b.Minions - b.Jungle
			}
			if i == 15 {
				r.CS15 = a.Minions + a.Jungle
			}
		}
		type obj struct{ t int64 }
		var lost []obj
		for i := range fr {
			for _, e := range fr[i].Events {
				if e.Type == "ELITE_MONSTER_KILL" && e.Team != me.Team && e.Team != 0 && e.Monster != "HORDE" {
					lost = append(lost, obj{e.T})
				}
			}
		}
		r.Start, r.Buys, r.Skills = purchases(tl, me.ID, st)
		early := 0
		for i := range fr {
			for _, e := range fr[i].Events {
				switch e.Type {
				case "CHAMPION_KILL":
					if e.Victim != me.ID {
						continue
					}
					d := Death{T: int(e.T / 1000), X: e.Pos.X, Y: e.Pos.Y, By: champ[e.Killer], Bounty: e.Shutdown}
					if e.Killer > 0 {
						d.N = 1
					}
					d.N += len(e.Assists)
					if e.T < 14*60000 {
						early++
						if d.N >= 2 {
							d.Why = append(d.Why, "gank")
						}
					} else {
						// lado inimigo: acima da diagonal do rio para o azul, abaixo para o vermelho
						foeSide := d.X+d.Y > 15800
						if me.Team == 200 {
							foeSide = d.X+d.Y < 13800
						}
						if foeSide {
							// posição dos aliados no minuto mais próximo (a API só dá por minuto)
							j := int((e.T + 30000) / 60000)
							if j >= len(fr) {
								j = len(fr) - 1
							}
							near := false
							for id, t := range team {
								if t == me.Team && id != me.ID && cheb(fr[j].PF[strconv.Itoa(id)].Pos, d.X, d.Y) < 3500 {
									near = true
								}
							}
							if !near {
								d.Why = append(d.Why, "alone")
							}
						}
					}
					for _, o := range lost {
						if o.t > e.T && o.t-e.T <= 60000 {
							d.Why = append(d.Why, "objective")
							break
						}
					}
					if d.Bounty >= 300 {
						d.Why = append(d.Why, "bounty")
					}
					for _, w := range d.Why {
						flags[w] = true
					}
					r.Deaths = append(r.Deaths, d)
				}
			}
		}
		flags["early"] = early >= 3
		if len(r.GoldDiff) > 15 {
			flags["lead"] = !r.Win && r.GoldDiff[15] >= 500
		}
		if r.Role != "S" && len(r.GoldDiff) > 10 {
			flags["cs"] = r.CSd10 <= -15
		}
		if (r.Role == "T" || r.Role == "M" || r.Role == "B") && min >= 22 && r.CS15 > 0 {
			flags["csdrop"] = float64(r.CS-r.CS15)/(min-15) < 0.7*float64(r.CS15)/15
		}
	}
	flags["vision"] = r.OppVis >= 10 && float64(r.Vision) < 0.7*float64(r.OppVis)
	flags["kp"] = kills >= 10 && r.KP < 0.4
	for f, on := range flags {
		if on {
			r.Flags = append(r.Flags, f)
		}
	}
	sort.Strings(r.Flags)
	return r
}

type Pattern struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Tip     string   `json:"tip"`
	Games   int      `json:"games"`
	Of      int      `json:"of"`
	WithWR  float64  `json:"withWr"`
	WoWR    float64  `json:"withoutWr"`
	Conf    int      `json:"conf"`
	Matches []string `json:"matches"`
}
type Avg struct {
	Label string  `json:"label"`
	Me    float64 `json:"me"`
	Opp   float64 `json:"opp"`
	Unit  string  `json:"unit"`
}
type Trend struct {
	Label string  `json:"label"`
	Prev  float64 `json:"prev"`
	Now   float64 `json:"now"`
	Dec   int     `json:"dec"`
	Lower bool    `json:"lowerIsBetter"`
	Unit  string  `json:"unit"`
	Real  bool    `json:"real"` // a diferença dificilmente é só variação entre partidas
}
type ChampLine struct {
	Champ string `json:"champ"`
	N     int    `json:"n"`
	W     int    `json:"w"`
}
type Analysis struct {
	N        int         `json:"n"`
	W        int         `json:"w"`
	Patterns []Pattern   `json:"patterns"`
	Avgs     []Avg       `json:"avgs"`
	Trends   []Trend     `json:"trends"`
	TrendN   int         `json:"trendN"`
	Champs   []ChampLine `json:"champs"`
	Hard     []ChampLine `json:"hard"`
	Deaths   []Death     `json:"deaths"`
}

const minSample = 5

var needTL = map[string]bool{"early": true, "gank": true, "alone": true, "objective": true, "cs": true, "csdrop": true, "bounty": true}

// applies diz se dava para medir este erro na partida.
func applies(f string, r *Report) bool {
	return !((needTL[f] && !r.HasTL) || (f == "cs" && r.Role == "S") || (f == "csdrop" && (r.Role == "S" || r.Role == "J")))
}

func analyze(rs []*Report) Analysis {
	a := Analysis{N: len(rs), Patterns: []Pattern{}, Avgs: []Avg{}, Trends: []Trend{}, Champs: []ChampLine{}, Hard: []ChampLine{}, Deaths: []Death{}}
	ch, hard := map[string]*WL{}, map[string]*WL{}
	hits := map[string]*WL{}
	where := map[string][]string{}
	for _, r := range rs {
		if r.Win {
			a.W++
		}
		up(ch, r.Champ, r.Win)
		up(hard, r.Opp, r.Win)
		for _, f := range r.Flags {
			if f == "lead" {
				continue // só existe em derrota; entra separado
			}
			up(hits, f, r.Win)
			where[f] = append(where[f], r.ID)
		}
		for _, d := range r.Deaths {
			// espelha o lado vermelho para ler tudo como se fosse o time azul
			if !r.Blue {
				d.X, d.Y = 14870-d.X, 14980-d.Y
			}
			a.Deaths = append(a.Deaths, d)
		}
	}
	for f, w := range hits {
		of, ow := 0, 0
		for _, r := range rs {
			if !applies(f, r) {
				continue
			}
			of++
			if r.Win {
				ow++
			}
		}
		if w.N < minSample || of-w.N < minSample {
			continue
		}
		p := Pattern{ID: f, Title: flagText[f].Title, Tip: flagText[f].Tip, Games: w.N, Of: of,
			WithWR: float64(w.W) / float64(w.N), WoWR: float64(ow-w.W) / float64(of-w.N), Matches: where[f]}
		// só entra o que dificilmente é coincidência (teste de duas proporções)
		n1, n2 := float64(w.N), float64(of-w.N)
		pool := float64(ow) / float64(of)
		z := 0.0
		if sd := math.Sqrt(pool * (1 - pool) * (1/n1 + 1/n2)); sd > 0 {
			z = (p.WoWR - p.WithWR) / sd
		}
		p.Conf = 1
		if z >= 1.64 {
			p.Conf = 2
		}
		if z >= 2.33 {
			p.Conf = 3
		}
		if z >= 1.28 {
			a.Patterns = append(a.Patterns, p)
		}
	}
	sort.Slice(a.Patterns, func(i, j int) bool {
		x, y := a.Patterns[i], a.Patterns[j]
		return float64(x.Games)*(x.WoWR-x.WithWR) > float64(y.Games)*(y.WoWR-y.WithWR)
	})
	ahead, lostLead := 0, 0
	var lm []string
	for _, r := range rs {
		if len(r.GoldDiff) > 15 && r.GoldDiff[15] >= 500 {
			ahead++
			if !r.Win {
				lostLead++
				lm = append(lm, r.ID)
			}
		}
	}
	if ahead >= minSample && float64(lostLead)/float64(ahead) >= 0.35 {
		a.Patterns = append(a.Patterns, Pattern{ID: "lead", Title: flagText["lead"].Title, Tip: flagText["lead"].Tip, Games: lostLead, Of: ahead, WithWR: -1, WoWR: -1, Conf: confLevel(WL{ahead, ahead - lostLead}), Matches: lm})
	}

	mean := func(set []*Report, f func(*Report) (float64, bool)) (float64, int) {
		s, n := 0.0, 0
		for _, r := range set {
			if v, ok := f(r); ok {
				s += v
				n++
			}
		}
		if n == 0 {
			return 0, 0
		}
		return s / float64(n), n
	}
	pm := func(v int, r *Report) float64 { return float64(v) / (float64(r.Dur) / 60) }
	noSup := func(r *Report) bool { return r.Role != "S" }
	csm, n := mean(rs, func(r *Report) (float64, bool) { return pm(r.CS, r), noSup(r) })
	if n > 0 {
		o, _ := mean(rs, func(r *Report) (float64, bool) { return pm(r.OppCS, r), noSup(r) })
		a.Avgs = append(a.Avgs, Avg{"Farm por minuto", csm, o, ""})
	}
	if v, n := mean(rs, func(r *Report) (float64, bool) { return pm(r.Vision, r), true }); n > 0 {
		o, _ := mean(rs, func(r *Report) (float64, bool) { return pm(r.OppVis, r), true })
		a.Avgs = append(a.Avgs, Avg{"Visão por minuto", v, o, ""})
	}

	// evolução: partidas mais novas contra as anteriores (rs vem do mais novo ao mais velho)
	h := len(rs) / 2
	if h > 20 {
		h = 20
	}
	if h >= minSample {
		now, prev := rs[:h], rs[h:2*h]
		a.TrendN = h
		add := func(l, u string, dec int, lower bool, f func(*Report) (float64, bool)) {
			x, n1 := mean(now, f)
			y, n2 := mean(prev, f)
			if n1 >= minSample && n2 >= minSample {
				v := func(set []*Report, m float64, n int) float64 {
					q, _ := mean(set, func(r *Report) (float64, bool) { z, ok := f(r); return (z - m) * (z - m), ok })
					return q / float64(n-1)
				}
				se := math.Sqrt(v(now, x, n1) + v(prev, y, n2))
				a.Trends = append(a.Trends, Trend{l, y, x, dec, lower, u, se > 0 && math.Abs(x-y) >= 1.64*se})
			}
		}
		add("Mortes por partida", "", 1, true, func(r *Report) (float64, bool) { return float64(r.D), true })
		add("Ouro contra a rota aos 15", "", 0, false, func(r *Report) (float64, bool) {
			if len(r.GoldDiff) > 15 {
				return float64(r.GoldDiff[15]), true
			}
			return 0, false
		})
		add("Farm por minuto", "", 1, false, func(r *Report) (float64, bool) { return pm(r.CS, r), noSup(r) })
		add("Participação em abates", "%", 0, false, func(r *Report) (float64, bool) { return r.KP * 100, true })
	}
	lines := func(m map[string]*WL) []ChampLine {
		out := []ChampLine{}
		for c, w := range m {
			out = append(out, ChampLine{c, w.N, w.W})
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].N != out[j].N {
				return out[i].N > out[j].N
			}
			return out[i].Champ < out[j].Champ
		})
		return out
	}
	a.Champs = lines(ch)
	for _, l := range lines(hard) {
		if l.N >= 3 && l.W*2 < l.N {
			a.Hard = append(a.Hard, l)
		}
	}
	sort.SliceStable(a.Hard, func(i, j int) bool {
		return a.Hard[i].N-2*a.Hard[i].W > a.Hard[j].N-2*a.Hard[j].W
	})
	return a
}
