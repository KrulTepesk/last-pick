package main

import (
	"math"
	"math/rand"
	"slices"
)

// Aprende, nas partidas do elo, quanto cada fator do draft pesa de verdade, e mede
// o acerto em partidas separadas que não entraram no aprendizado.

// Draft é uma partida reduzida a campeões por rota: azul T J M B S, vermelho T J M B S.
type Draft struct {
	C   [10]int16
	Win bool // azul venceu
}

type factor struct {
	id, label string
	sign      float64 // sentido esperado do efeito; o contrário é descartado
	guess     float64 // peso provisório enquanto não há partidas suficientes
}

const (
	fBase = iota
	fLane
	fDuo
	fNoMagic
	fNoPhys
	fNoFront
	fNoEngage
	fProtect
	fExposed
	fPeel
	fShred
	nFactors
)

var factors = [nFactors]factor{
	{"base", "Força do campeão no elo", 1, 1},
	{"lane", "Confronto direto na rota", 1, .7},
	{"duo", "Dupla de atirador e suporte", 1, .7},
	{"nomagic", "Time sem dano mágico", -1, -.03},
	{"nophys", "Time sem dano físico", -1, -.03},
	{"nofront", "Time sem linha de frente", -1, -.03},
	{"noengage", "Time sem início de luta", -1, -.02},
	{"protect", "Hypercarry com suporte de proteção", 1, .03},
	{"exposed", "Campeões imóveis contra 2 ou mais que mergulham", -1, -.03},
	{"peel", "Proteção contra 2 ou mais que mergulham", 1, .03},
	{"shred", "Hypercarry contra 3 ou mais tanques", 1, .02},
}

func logit(p float64) float64   { return math.Log(p / (1 - p)) }
func sigmoid(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

// compFeats são os fatores de composição de um time contra o outro.
func compFeats(team, foe []*Champ) (f [nFactors]float64) {
	ph, mg := 0, 0
	for _, x := range team {
		if x.has("p") && !x.has("h") && !x.has("d") {
			continue // suportes de proteção não contam como fonte de dano
		}
		if x.Dmg != "M" {
			ph++
		}
		if x.Dmg != "P" {
			mg++
		}
	}
	on := func(i int, b bool) {
		if b {
			f[i] = 1
		}
	}
	dive := count(foe, "d") >= 2
	on(fNoMagic, mg == 0)
	on(fNoPhys, ph == 0)
	on(fNoFront, count(team, "t") == 0)
	on(fNoEngage, count(team, "e") == 0)
	on(fProtect, count(team, "p") > 0 && count(team, "h") > 0)
	if dive {
		f[fExposed] = float64(count(team, "i"))
	}
	on(fPeel, dive && count(team, "p") > 0)
	on(fShred, count(foe, "t") >= 3 && count(team, "h") > 0)
	return
}

type tables struct {
	base map[int32]*WL // rota, campeão
	mu   map[int64]*WL // rota, campeão, oponente
	duo  map[int64]*WL // atirador, suporte
}

func kBase(r int, c int16) int32  { return int32(r)<<16 | int32(c) }
func kMU(r int, a, b int16) int64 { return int64(r)<<32 | int64(a)<<16 | int64(b) }
func kDuo(a, s int16) int64       { return int64(a)<<16 | int64(s) }
func buildTables(ds []Draft) *tables {
	t := &tables{map[int32]*WL{}, map[int64]*WL{}, map[int64]*WL{}}
	for i := range ds {
		d := &ds[i]
		for s := 0; s < 2; s++ {
			win := d.Win == (s == 0)
			for r := 0; r < 5; r++ {
				up(t.base, kBase(r, d.C[s*5+r]), win)
				up(t.mu, kMU(r, d.C[s*5+r], d.C[(1-s)*5+r]), win)
			}
			up(t.duo, kDuo(d.C[s*5+3], d.C[s*5+4]), win)
		}
	}
	return t
}

func baseLogit(w WL) float64 { return logit(shrink(w, .5, 150)) }

// deltaLogit é o quanto o resultado foge do esperado, puxado para zero em amostra pequena.
func deltaLogit(w WL, expected, k float64) float64 {
	if w.N == 0 {
		return 0
	}
	e := sigmoid(expected)
	return logit(shrink(w, e, k)) - expected
}

func deref[K comparable](m map[K]*WL, k K) WL {
	if w := m[k]; w != nil {
		return *w
	}
	return WL{}
}

func (t *tables) feats(d *Draft, st *Static) (f [nFactors]float64) {
	var b [10]float64
	var teams [2][]*Champ
	for s := 0; s < 2; s++ {
		sg := 1.0
		if s == 1 {
			sg = -1
		}
		for r := 0; r < 5; r++ {
			c := d.C[s*5+r]
			b[s*5+r] = baseLogit(deref(t.base, kBase(r, c)))
			f[fBase] += sg * b[s*5+r]
			if x := st.ByID[int(c)]; x != nil {
				teams[s] = append(teams[s], x)
			}
		}
		f[fDuo] += sg * deltaLogit(deref(t.duo, kDuo(d.C[s*5+3], d.C[s*5+4])), b[s*5+3]+b[s*5+4], 80)
	}
	for r := 0; r < 5; r++ {
		f[fLane] += deltaLogit(deref(t.mu, kMU(r, d.C[r], d.C[5+r])), b[r]-b[5+r], 60)
	}
	x, y := compFeats(teams[0], teams[1]), compFeats(teams[1], teams[0])
	for i := fNoMagic; i < nFactors; i++ {
		f[i] = x[i] - y[i]
	}
	return
}

// crossFeats calcula os fatores de cada partida sem usar o resultado dela mesma.
func crossFeats(ds []Draft, st *Static) [][nFactors]float64 {
	const K = 5
	out := make([][nFactors]float64, len(ds))
	for k := 0; k < K; k++ {
		var rest []Draft
		for i := range ds {
			if i%K != k {
				rest = append(rest, ds[i])
			}
		}
		t := buildTables(rest)
		for i := k; i < len(ds); i += K {
			out[i] = t.feats(&ds[i], st)
		}
	}
	return out
}

// fitLogit ajusta os pesos por Newton, com um freio que puxa para o palpite neutro.
func fitLogit(x [][nFactors]float64, ds []Draft) (w, se [nFactors]float64, icpt float64) {
	const n = nFactors + 1
	var prior, prec, b [n]float64
	for j := 0; j < nFactors; j++ {
		if j <= fDuo {
			prior[j], prec[j] = .5, 1/(.6*.6)
		} else {
			prec[j] = 1 / (.12 * .12)
		}
	}
	prec[nFactors] = 1
	copy(b[:], prior[:])
	var inv [n][n]float64
	for it := 0; it < 12; it++ {
		var g [n]float64
		var h [n][n]float64
		for j := 0; j < n; j++ {
			g[j] = -prec[j] * (b[j] - prior[j])
			h[j][j] = prec[j]
		}
		for i := range x {
			var v [n]float64
			copy(v[:], x[i][:])
			v[nFactors] = 1
			z := 0.0
			for j := range v {
				z += b[j] * v[j]
			}
			p, y := sigmoid(z), 0.0
			if ds[i].Win {
				y = 1
			}
			for j := range v {
				g[j] += (y - p) * v[j]
				for k := 0; k <= j; k++ {
					h[j][k] += p * (1 - p) * v[j] * v[k]
				}
			}
		}
		for j := range h {
			for k := j + 1; k < n; k++ {
				h[j][k] = h[k][j]
			}
		}
		inv = invert(h)
		step := 0.0
		for j := range b {
			d := 0.0
			for k := range g {
				d += inv[j][k] * g[k]
			}
			b[j] += d
			step = math.Max(step, math.Abs(d))
		}
		if step < 1e-6 {
			break
		}
	}
	for j := 0; j < nFactors; j++ {
		w[j], se[j] = b[j], math.Sqrt(inv[j][j])
	}
	return w, se, b[nFactors]
}

func invert(a [nFactors + 1][nFactors + 1]float64) (r [nFactors + 1][nFactors + 1]float64) {
	n := len(a)
	for i := range r {
		r[i][i] = 1
	}
	for c := 0; c < n; c++ {
		p := c
		for i := c; i < n; i++ {
			if math.Abs(a[i][c]) > math.Abs(a[p][c]) {
				p = i
			}
		}
		a[c], a[p] = a[p], a[c]
		r[c], r[p] = r[p], r[c]
		d := a[c][c]
		for k := 0; k < n; k++ {
			a[c][k] /= d
			r[c][k] /= d
		}
		for i := 0; i < n; i++ {
			if f := a[i][c]; i != c && f != 0 {
				for k := 0; k < n; k++ {
					a[i][k] -= f * a[c][k]
					r[i][k] -= f * r[c][k]
				}
			}
		}
	}
	return
}

type FactorInfo struct {
	Label  string  `json:"label"`
	Effect float64 `json:"effect"` // pontos de chance de vitória; 0 nos três primeiros
	Used   bool    `json:"used"`
	Conf   int     `json:"conf"`
}

type Model struct {
	W       [nFactors]float64 `json:"-"`
	Learned bool              `json:"learned"` // passou no teste e está valendo
	Games   int               `json:"games"`
	TestN   int               `json:"testN"`
	Acc     float64           `json:"acc"`    // acerto em todas as partidas de teste
	Margin  float64           `json:"margin"` // margem do acerto
	TopN    int               `json:"topN"`   // terço em que ele estava mais seguro
	TopAcc  float64           `json:"topAcc"`
	Factors []FactorInfo      `json:"factors"`
}

const minDrafts = 1500

func guessModel(n int) *Model {
	m := &Model{Games: n, Factors: []FactorInfo{}}
	for i, f := range factors {
		m.W[i] = f.guess
	}
	return m
}

// clean zera o que não se provou: efeito fraco ou no sentido contrário do esperado.
func clean(w, se [nFactors]float64) (o [nFactors]float64) {
	for i := range w {
		need := 1.0
		if i > fDuo {
			need = 1.64
		}
		if w[i]*factors[i].sign > 0 && math.Abs(w[i]) >= need*se[i] {
			o[i] = w[i]
			if i <= fDuo {
				o[i] = math.Min(o[i], 1.2)
			}
		}
	}
	return
}

func trainModel(ds []Draft, st *Static) *Model {
	if len(ds) < minDrafts {
		return guessModel(len(ds))
	}
	ds = append([]Draft{}, ds...)
	rand.New(rand.NewSource(1)).Shuffle(len(ds), func(i, j int) { ds[i], ds[j] = ds[j], ds[i] })
	cut := len(ds) * 4 / 5
	tr, te := ds[:cut], ds[cut:]
	w0, se0, ic := fitLogit(crossFeats(tr, st), tr)
	use := clean(w0, se0)
	t := buildTables(tr)
	type pred struct{ p, y float64 }
	var ps []pred
	blue := 0.0
	for i := range tr {
		if tr[i].Win {
			blue++
		}
	}
	blue /= float64(len(tr))
	hit, ll, l0 := 0, 0.0, 0.0
	abs := []float64{}
	for i := range te {
		f, z := t.feats(&te[i], st), ic
		for j := range f {
			z += use[j] * f[j]
		}
		p, y := sigmoid(z), 0.0
		if te[i].Win {
			y = 1
		}
		if (p >= .5) == te[i].Win {
			hit++
		}
		ll -= y*math.Log(p) + (1-y)*math.Log(1-p)
		l0 -= y*math.Log(blue) + (1-y)*math.Log(1-blue)
		ps = append(ps, pred{p, y})
		abs = append(abs, math.Abs(p-.5))
	}
	m := guessModel(len(ds))
	m.TestN = len(te)
	m.Acc, m.Margin = float64(hit)/float64(len(te)), margin(WL{len(te), hit})
	lim := quantile(abs, 2.0/3)
	top := WL{}
	for _, q := range ps {
		if math.Abs(q.p-.5) >= lim {
			top.add((q.p >= .5) == (q.y == 1))
		}
	}
	if top.N > 0 {
		m.TopN, m.TopAcc = top.N, float64(top.W)/float64(top.N)
	}
	// só passa a valer se prever melhor que não olhar o draft
	m.Learned = ll < l0
	w, se, _ := fitLogit(crossFeats(ds, st), ds)
	fin := clean(w, se)
	if m.Learned {
		m.W = fin
	} else { // testado e reprovado: composição deixa de pontuar
		for i := fNoMagic; i < nFactors; i++ {
			m.W[i] = 0
		}
	}
	for i, f := range factors {
		z := math.Abs(w[i]) / se[i]
		in := FactorInfo{Label: f.label, Used: fin[i] != 0, Conf: 0}
		if !m.Learned {
			in.Used = false
		}
		switch {
		case z >= 2.33:
			in.Conf = 3
		case z >= 1.64:
			in.Conf = 2
		case z >= 1:
			in.Conf = 1
		}
		if i > fDuo {
			in.Effect = w[i] * 25
		}
		m.Factors = append(m.Factors, in)
	}
	return m
}

func quantile(v []float64, q float64) float64 {
	s := slices.Sorted(slices.Values(v))
	return s[int(q*float64(len(s)-1))]
}
