package main

import (
	"compress/gzip"
	"encoding/gob"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Estatística anônima das partidas do elo escolhido. Nenhum nome ou
// identificador de jogador é guardado aqui, só contagens por campeão.

type WL struct{ N, W int }

func (w *WL) add(win bool) {
	w.N++
	if win {
		w.W++
	}
}

type ChampRole struct {
	WL
	Runes  map[string]*WL
	Items  map[int]*WL
	Spells map[string]*WL
	Order  *Order // só das partidas com linha do tempo
}

type PatchAgg struct {
	Games  int
	CR     map[string]*ChampRole // "T|gangplank"
	MU     map[string]*WL        // "T|gangplank|aatrox": vitórias do primeiro
	Duo    map[string]*WL        // "jinx|lulu" (atirador|suporte)
	Bans   map[string]int
	Drafts []Draft
	Bench  map[string]*WL // "T|cs10|7": vitórias de quem ficou naquela faixa
}

type Agg struct {
	Patches map[string]*PatchAgg
	Seen    map[string]int64
	Tier    string
}

func newAgg() *Agg { return &Agg{Patches: map[string]*PatchAgg{}, Seen: map[string]int64{}} }
func newPatch() *PatchAgg {
	return &PatchAgg{CR: map[string]*ChampRole{}, MU: map[string]*WL{}, Duo: map[string]*WL{}, Bans: map[string]int{}, Bench: map[string]*WL{}}
}

func up[K comparable](m map[K]*WL, k K, win bool) {
	w := m[k]
	if w == nil {
		w = &WL{}
		m[k] = w
	}
	w.add(win)
}

var posLetter = map[string]string{"TOP": "T", "JUNGLE": "J", "MIDDLE": "M", "BOTTOM": "B", "UTILITY": "S"}

func patchOf(v string) string {
	p := strings.SplitN(v, ".", 3)
	if len(p) < 2 {
		return v
	}
	return p[0] + "." + p[1]
}

func (m *Match) valid() bool {
	i := &m.Info
	if i.Map != 11 || len(i.P) != 10 || i.Duration < 300 {
		return false
	}
	for x := range i.P {
		if i.P[x].Remake || posLetter[i.P[x].Pos] == "" {
			return false
		}
	}
	return true
}

const maxDrafts = 60000

func (a *Agg) add(m *Match, tl *Timeline, st *Static) {
	if a.Seen[m.Metadata.MatchID] != 0 {
		return
	}
	a.Seen[m.Metadata.MatchID] = time.Now().Unix()
	if m.Info.Queue != 420 || !m.valid() {
		return
	}
	pk := patchOf(m.Info.Version)
	pa := a.Patches[pk]
	if pa == nil {
		pa = newPatch()
		a.Patches[pk] = pa
	}
	pa.Games++
	by := map[string]*Participant{}
	var side [2][]*Champ
	dr, whole := Draft{}, true
	for i := range m.Info.P {
		p := &m.Info.P[i]
		s := 0
		if p.Team == 200 {
			s = 1
		}
		c := st.Champs[strings.ToLower(p.Champ)]
		if c == nil {
			whole = false
			continue
		}
		side[s] = append(side[s], c)
		dr.C[s*5+strings.Index("TJMBS", posLetter[p.Pos])] = int16(c.ID)
		if s == 0 {
			dr.Win = p.Win
		}
	}
	for _, c := range dr.C {
		whole = whole && c != 0
	}
	if whole && len(pa.Drafts) < maxDrafts {
		pa.Drafts = append(pa.Drafts, dr)
	}
	for i := range m.Info.P {
		p := &m.Info.P[i]
		by[strconv.Itoa(p.Team)+posLetter[p.Pos]] = p
	}
	for i := range m.Info.P {
		p := &m.Info.P[i]
		r, c := posLetter[p.Pos], strings.ToLower(p.Champ)
		cr := pa.CR[r+"|"+c]
		if cr == nil {
			cr = &ChampRole{Runes: map[string]*WL{}, Items: map[int]*WL{}, Spells: map[string]*WL{}}
			pa.CR[r+"|"+c] = cr
		}
		cr.add(p.Win)
		if s := p.runes(); s != "" {
			up(cr.Runes, s, p.Win)
		}
		for _, it := range uniq(p.items()) {
			if it != 0 && st.keepItem(it) {
				up(cr.Items, it, p.Win)
			}
		}
		if pa.Bench == nil {
			pa.Bench = map[string]*WL{}
		}
		for _, b := range benches {
			if v, ok := b.of(p, m.Info.Duration); ok && b.fits(r) {
				up(pa.Bench, r+"|"+b.id+"|"+strconv.Itoa(b.bucket(v)), p.Win)
			}
		}
		up(cr.Spells, spellKey(p.S1, p.S2), p.Win)
		if o := by[strconv.Itoa(300-p.Team)+r]; o != nil {
			up(pa.MU, r+"|"+c+"|"+strings.ToLower(o.Champ), p.Win)
		}
		if tl != nil && len(tl.Info.Frames) > 5 {
			if cr.Order == nil {
				cr.Order = newOrder()
			}
			foe := side[1]
			if p.Team == 200 {
				foe = side[0]
			}
			sits := situations(foe)
			if o := by[strconv.Itoa(300-p.Team)+r]; o != nil {
				sits = append(sits, "o:"+strings.ToLower(o.Champ))
			}
			s, b, k := purchases(tl, p.ID, st)
			cr.Order.add(s, b, k, sits, p.Win, st)
		}
		if r == "B" {
			if s := by[strconv.Itoa(p.Team)+"S"]; s != nil {
				up(pa.Duo, c+"|"+strings.ToLower(s.Champ), p.Win)
			}
		}
	}
	for _, t := range m.Info.Teams {
		for _, b := range t.Bans {
			if c := st.ByID[b.Champ]; c != nil {
				pa.Bans[c.Key]++
			}
		}
	}
}

func (s *Static) keepItem(id int) bool {
	it := s.Items[id]
	return it != nil && (it.Final || it.Boots || suppItem(id))
}

func suppItem(id int) bool {
	return id == 3869 || id == 3870 || id == 3871 || id == 3876 || id == 3877
}

func spellKey(a, b int) string {
	if a > b {
		a, b = b, a
	}
	return strconv.Itoa(a) + "," + strconv.Itoa(b)
}

func uniq(v []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, x := range v {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func patchNum(p string) int {
	a, b, _ := strings.Cut(p, ".")
	x, _ := strconv.Atoi(a)
	y, _ := strconv.Atoi(b)
	return x*100 + y
}

// prune guarda os 2 patches mais novos e esquece ids com mais de 40 dias.
func (a *Agg) prune() {
	for len(a.Patches) > 2 {
		low := ""
		for p := range a.Patches {
			if low == "" || patchNum(p) < patchNum(low) {
				low = p
			}
		}
		delete(a.Patches, low)
	}
	cut := time.Now().Add(-40 * 24 * time.Hour).Unix()
	for k, t := range a.Seen {
		if t < cut {
			delete(a.Seen, k)
		}
	}
}

func (a *Agg) games() (n int) {
	for _, p := range a.Patches {
		n += p.Games
	}
	return
}
func (a *Agg) wl(get func(*PatchAgg) *WL) (w WL) {
	for _, p := range a.Patches {
		if x := get(p); x != nil {
			w.N += x.N
			w.W += x.W
		}
	}
	return
}
func (a *Agg) champ(role, c string) WL {
	return a.wl(func(p *PatchAgg) *WL {
		if x := p.CR[role+"|"+c]; x != nil {
			return &x.WL
		}
		return nil
	})
}
func (a *Agg) matchup(role, c, o string) WL {
	return a.wl(func(p *PatchAgg) *WL { return p.MU[role+"|"+c+"|"+o] })
}
func (a *Agg) duo(adc, sup string) WL {
	return a.wl(func(p *PatchAgg) *WL { return p.Duo[adc+"|"+sup] })
}

// merged soma um mapa de contagens dos patches guardados.
func merged[K comparable](a *Agg, role, c string, get func(*ChampRole) map[K]*WL) map[K]WL {
	out := map[K]WL{}
	for _, p := range a.Patches {
		if x := p.CR[role+"|"+c]; x != nil {
			for k, w := range get(x) {
				o := out[k]
				o.N += w.N
				o.W += w.W
				out[k] = o
			}
		}
	}
	return out
}

func saveGob(p string, v any) error {
	os.MkdirAll(filepath.Dir(p), 0o700)
	f, err := os.Create(p + ".tmp")
	if err != nil {
		return err
	}
	z := gzip.NewWriter(f)
	err = gob.NewEncoder(z).Encode(v)
	if e := z.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

func loadGob(p string, v any) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	return gob.NewDecoder(z).Decode(v)
}

func (a *Agg) drafts() (out []Draft) {
	for _, p := range a.Patches {
		out = append(out, p.Drafts...)
	}
	return
}
