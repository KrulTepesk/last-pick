package main

import (
	"math"
	"sort"
	"strconv"
)

// margin é a margem de erro (95%, intervalo de Wilson) de uma taxa de vitória.
func margin(w WL) float64 {
	if w.N == 0 {
		return 1
	}
	const z = 1.96
	n, p := float64(w.N), float64(w.W)/float64(w.N)
	return z / (1 + z*z/n) * math.Sqrt(p*(1-p)/n+z*z/(4*n*n))
}

// confLevel resume a amostra: 3 alta, 2 média, 1 baixa, 0 muito baixa.
func confLevel(w WL) int {
	switch m := margin(w); {
	case m <= .04:
		return 3
	case m <= .08:
		return 2
	case m <= .16:
		return 1
	}
	return 0
}

// benches são medidas comparáveis com o elo sem depender da linha do tempo.
type bench struct {
	id, label string
	width     float64
	lower     bool // menor é melhor
	dec       int
	noSup     bool
	of        func(p *Participant, dur int) (float64, bool)
	mine      func(r *Report) (float64, bool)
}

func (b *bench) fits(role string) bool      { return !b.noSup || role != "S" }
func (b *bench) bucket(v float64) int       { return int(math.Floor(v/b.width + 1e-9)) }
func (b *bench) mid(i int) (lo, hi float64) { return float64(i) * b.width, float64(i+1) * b.width }

var benches = []*bench{
	{id: "cs10", label: "Farm aos 10 minutos", width: 10, noSup: true,
		of:   func(p *Participant, _ int) (float64, bool) { v := p.Ch.Lane10 + p.Ch.Jg10; return v, v > 5 },
		mine: func(r *Report) (float64, bool) { return float64(r.CS10), r.HasTL && r.CS10 > 0 }},
	{id: "csm", label: "Farm por minuto", width: .5, dec: 1, noSup: true,
		of:   func(p *Participant, d int) (float64, bool) { return float64(p.cs()) / (float64(d) / 60), true },
		mine: func(r *Report) (float64, bool) { return float64(r.CS) / (float64(r.Dur) / 60), true }},
	{id: "dpm", label: "Mortes a cada 10 minutos", width: .5, dec: 1, lower: true,
		of:   func(p *Participant, d int) (float64, bool) { return float64(p.D) / (float64(d) / 600), true },
		mine: func(r *Report) (float64, bool) { return float64(r.D) / (float64(r.Dur) / 600), true }},
	{id: "vpm", label: "Visão por minuto", width: .25, dec: 2,
		of:   func(p *Participant, d int) (float64, bool) { return float64(p.Vision) / (float64(d) / 60), true },
		mine: func(r *Report) (float64, bool) { return float64(r.Vision) / (float64(r.Dur) / 60), true }},
}

type BenchTip struct {
	Role   string  `json:"role"`
	Label  string  `json:"label"`
	Dec    int     `json:"dec"`
	Mine   float64 `json:"mine"`
	MyN    int     `json:"myN"` // suas partidas na média
	WR     float64 `json:"wr"`  // vitória no elo de quem joga como você
	N      int     `json:"n"`
	GoalLo float64 `json:"goalLo"`
	GoalHi float64 `json:"goalHi"`
	GoalWR float64 `json:"goalWr"`
	GoalN  int     `json:"goalN"`
	Conf   int     `json:"conf"`
}

// benchTips mostra quanto o elo vence na sua faixa e na faixa logo acima.
func benchTips(ag *Agg, rs []*Report) []BenchTip {
	out := []BenchTip{}
	for _, role := range []string{"T", "J", "M", "B", "S"} {
		for _, b := range benches {
			if !b.fits(role) {
				continue
			}
			s, n := 0.0, 0
			for _, r := range rs {
				if v, ok := b.mine(r); ok && r.Role == role && n < 30 {
					s += v
					n++
				}
			}
			if n < 5 {
				continue
			}
			m := s / float64(n)
			get := func(i int) WL {
				return ag.wl(func(p *PatchAgg) *WL { return p.Bench[role+"|"+b.id+"|"+strconv.Itoa(i)] })
			}
			i := b.bucket(m)
			g := i + 1
			if b.lower {
				g = i - 1
			}
			a, c := get(i), get(g)
			if g < 0 || a.N < 100 || c.N < 100 {
				continue
			}
			wa, wc := float64(a.W)/float64(a.N), float64(c.W)/float64(c.N)
			if wc-wa < .015 {
				continue
			}
			sd := math.Sqrt(wa*(1-wa)/float64(a.N) + wc*(1-wc)/float64(c.N))
			t := BenchTip{Role: role, Label: b.label, Dec: b.dec, Mine: m, MyN: n, WR: wa, N: a.N, GoalWR: wc, GoalN: c.N}
			t.GoalLo, t.GoalHi = b.mid(g)
			switch z := (wc - wa) / sd; {
			case z >= 2.33:
				t.Conf = 3
			case z >= 1.64:
				t.Conf = 2
			case z >= 1.28:
				t.Conf = 1
			default:
				continue
			}
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].GoalWR-out[i].WR > out[j].GoalWR-out[j].WR })
	return out
}
