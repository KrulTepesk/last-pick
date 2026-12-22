package main

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

// purchases lê, na linha do tempo, o que um jogador comprou e em que ordem.
func purchases(tl *Timeline, pid int, st *Static) (start []int, buys []Buy, skills string) {
	lv := map[int]int{}
	maxed := ""
	seen := map[[2]int64]bool{}
	for i := range tl.Info.Frames {
		for _, e := range tl.Info.Frames[i].Events {
			if e.Part != pid {
				continue
			}
			switch e.Type {
			case "ITEM_PURCHASED":
				if e.T < 75000 {
					start = append(start, e.Item)
				}
				if st.keepItem(e.Item) {
					buys = append(buys, Buy{e.Item, int(e.T / 1000)})
				}
			case "ITEM_UNDO":
				if e.Before == 0 {
					continue
				}
				for n := len(start) - 1; n >= 0 && e.T < 90000; n-- {
					if start[n] == e.Before {
						start = append(start[:n], start[n+1:]...)
						break
					}
				}
				if n := len(buys); n > 0 && buys[n-1].Item == e.Before {
					buys = buys[:n-1]
				}
			case "SKILL_LEVEL_UP":
				// a API às vezes repete o mesmo evento
				k := [2]int64{e.T, int64(e.Skill)}
				if e.Skill < 1 || e.Skill > 3 || seen[k] || e.Level == "EVOLVE" {
					continue
				}
				seen[k] = true
				if lv[e.Skill]++; lv[e.Skill] == 5 {
					maxed += "QWE"[e.Skill-1 : e.Skill]
				}
			}
		}
	}
	if len(maxed) >= 1 {
		rest := []int{}
		for k := 1; k <= 3; k++ {
			if !strings.Contains(maxed, "QWE"[k-1:k]) {
				rest = append(rest, k)
			}
		}
		sort.SliceStable(rest, func(i, j int) bool { return lv[rest[i]] > lv[rest[j]] })
		// com menos de duas dominadas e empate no resto, a ordem não é conhecida
		if len(rest) < 2 || lv[rest[0]] != lv[rest[1]] {
			skills = maxed
			for _, k := range rest {
				skills += "QWE"[k-1 : k]
			}
		}
	}
	return
}

// core são os itens completos na ordem de compra, sem repetir, e a primeira bota.
func core(buys []Buy, st *Static) (items []Buy, boots int) {
	seen := map[int]bool{}
	for _, b := range buys {
		it := st.Items[b.Item]
		if it == nil || seen[b.Item] {
			continue
		}
		seen[b.Item] = true
		if it.Final {
			items = append(items, b)
		} else if it.Boots && boots == 0 {
			boots = b.Item
		}
	}
	return
}

func startKey(v []int) string {
	s := append([]int{}, v...)
	sort.Ints(s)
	o := make([]string, len(s))
	for i, x := range s {
		o[i] = strconv.Itoa(x)
	}
	return strings.Join(o, ",")
}

type SlotStat struct {
	WL
	T int // soma dos segundos em que o item ficou pronto
}

// Order guarda a ordem de compra de um campeão em uma rota.
type Order struct {
	N      WL
	Slot   [3]map[int]*SlotStat
	Reach  [3]WL // quem chegou a ter 1, 2 e 3 itens
	Start  map[string]*WL
	Boots  map[int]*WL
	Skills map[string]*WL
	Sit    map[string]*WL // "phys|3078": item entre os 3 primeiros naquela situação; item 0 é o total
}

func newOrder() *Order {
	o := &Order{Start: map[string]*WL{}, Boots: map[int]*WL{}, Skills: map[string]*WL{}, Sit: map[string]*WL{}}
	for i := range o.Slot {
		o.Slot[i] = map[int]*SlotStat{}
	}
	return o
}

func (o *Order) add(start []int, buys []Buy, skills string, sits []string, win bool, st *Static) {
	o.N.add(win)
	if len(start) > 0 {
		up(o.Start, startKey(start), win)
	}
	if skills != "" {
		up(o.Skills, skills, win)
	}
	items, boots := core(buys, st)
	if boots != 0 {
		up(o.Boots, boots, win)
	}
	for i := 0; i < 3 && i < len(items); i++ {
		s := o.Slot[i][items[i].Item]
		if s == nil {
			s = &SlotStat{}
			o.Slot[i][items[i].Item] = s
		}
		s.add(win)
		s.T += items[i].T
		o.Reach[i].add(win)
	}
	if len(items) < 2 {
		return
	}
	for _, k := range append([]string{"all"}, sits...) {
		up(o.Sit, k+"|0", win)
		if boots != 0 {
			up(o.Sit, k+"|"+strconv.Itoa(boots), win)
		}
		for i := 0; i < 3 && i < len(items); i++ {
			up(o.Sit, k+"|"+strconv.Itoa(items[i].Item), win)
		}
	}
}

var sitLabel = map[string]string{"phys": "times com muito dano físico", "magic": "times com muito dano mágico", "tank": "times com 2 ou mais tanques", "heal": "times com muita cura"}

// situations descreve o time inimigo em poucas palavras-chave.
func situations(foe []*Champ) (s []string) {
	if len(foe) < 4 {
		return
	}
	ph, mg := 0, 0
	for _, c := range foe {
		if c.Dmg == "P" {
			ph++
		} else if c.Dmg == "M" {
			mg++
		}
	}
	if ph >= 3 && ph >= mg+2 {
		s = append(s, "phys")
	}
	if mg >= 3 && mg >= ph+1 {
		s = append(s, "magic")
	}
	if count(foe, "t") >= 2 {
		s = append(s, "tank")
	}
	if count(foe, "u") >= 2 {
		s = append(s, "heal")
	}
	return
}

func mergeOrder(a *Agg, role, c string) *Order {
	o := newOrder()
	wl := func(d map[string]*WL, s map[string]*WL) {
		for k, v := range s {
			if d[k] == nil {
				d[k] = &WL{}
			}
			d[k].N += v.N
			d[k].W += v.W
		}
	}
	for _, p := range a.Patches {
		x := p.CR[role+"|"+c]
		if x == nil || x.Order == nil {
			continue
		}
		q := x.Order
		o.N.N, o.N.W = o.N.N+q.N.N, o.N.W+q.N.W
		wl(o.Start, q.Start)
		wl(o.Skills, q.Skills)
		wl(o.Sit, q.Sit)
		for k, v := range q.Boots {
			if o.Boots[k] == nil {
				o.Boots[k] = &WL{}
			}
			o.Boots[k].N += v.N
			o.Boots[k].W += v.W
		}
		for i := range q.Slot {
			o.Reach[i].N += q.Reach[i].N
			o.Reach[i].W += q.Reach[i].W
			for k, v := range q.Slot[i] {
				s := o.Slot[i][k]
				if s == nil {
					s = &SlotStat{}
					o.Slot[i][k] = s
				}
				s.N += v.N
				s.W += v.W
				s.T += v.T
			}
		}
	}
	return o
}

type SlotItem struct {
	ID   int     `json:"id"`
	N    int     `json:"n"`
	W    int     `json:"w"`
	Pick float64 `json:"pick"`
	Diff float64 `json:"diff"` // vitória acima ou abaixo da média de quem chegou a esse item
	Sure bool    `json:"sure"` // a diferença passa da oscilação normal
	Min  float64 `json:"min"`
}
type VsItem struct {
	ID    int     `json:"id"`
	Label string  `json:"label"`
	Pick  float64 `json:"pick"`
	Usual float64 `json:"usual"`
	N     int     `json:"n"`
	W     int     `json:"w"`
}
type OrderRes struct {
	N      int          `json:"n"`
	W      int          `json:"w"`
	Slots  [][]SlotItem `json:"slots"`
	Starts []BuildRunes `json:"starts"`
	Boots  []SlotItem   `json:"boots"`
	Skills []BuildRunes `json:"skills"`
	Versus []VsItem     `json:"versus"`
}

func slotItem(id int, w, all WL, t int) SlotItem {
	p, q := float64(w.W)/float64(w.N), float64(all.W)/float64(all.N)
	z := (p - q) / math.Sqrt(math.Max(q*(1-q), .01)/float64(w.N))
	return SlotItem{ID: id, N: w.N, W: w.W, Pick: float64(w.N) / float64(all.N), Diff: p - q, Sure: math.Abs(z) >= 1.64 && w.N >= 20, Min: float64(t) / float64(w.N) / 60}
}

func (o *Order) result(st *Static, opp string, foe []*Champ) OrderRes {
	r := OrderRes{N: o.N.N, W: o.N.W, Slots: [][]SlotItem{}, Versus: []VsItem{}, Boots: []SlotItem{}}
	by := func(v []SlotItem, n int) []SlotItem {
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
	for i := range o.Slot {
		v := []SlotItem{}
		for id, s := range o.Slot[i] {
			v = append(v, slotItem(id, s.WL, o.Reach[i], s.T))
		}
		r.Slots = append(r.Slots, by(v, 4))
	}
	var bt WL
	for _, w := range o.Boots {
		bt.N, bt.W = bt.N+w.N, bt.W+w.W
	}
	for id, w := range o.Boots {
		r.Boots = append(r.Boots, slotItem(id, *w, bt, 0))
	}
	r.Boots = by(r.Boots, 3)
	r.Starts, r.Skills = topWL(o.Start, 2), topWL(o.Skills, 2)

	// o que muda contra este time: item comprado bem mais que o normal
	seen := map[int]bool{}
	keys := situations(foe)
	if opp != "" {
		keys = append([]string{"o:" + opp}, keys...)
	}
	all := deref(o.Sit, "all|0")
	for _, k := range keys {
		t := deref(o.Sit, k+"|0")
		rest := float64(all.N - t.N)
		if t.N < 15 || rest < 15 {
			continue
		}
		var v []VsItem
		for q, w := range o.Sit {
			key, ids, _ := strings.Cut(q, "|")
			id, _ := strconv.Atoi(ids)
			if key != k || id == 0 || seen[id] || w.N < 6 {
				continue
			}
			u := float64(deref(o.Sit, "all|"+ids).N-w.N) / rest
			p := float64(w.N) / float64(t.N)
			m := float64(deref(o.Sit, "all|"+ids).N) / float64(all.N)
			z := (p - u) / math.Sqrt(m*(1-m)*(1/float64(t.N)+1/rest)+1e-9)
			if z >= 1.64 && p >= 1.2*u {
				l := sitLabel[k]
				if l == "" {
					l = st.name(opp)
				}
				v = append(v, VsItem{id, l, p, u, w.N, w.W})
			}
		}
		sort.Slice(v, func(i, j int) bool {
			a, b := v[i].Pick-v[i].Usual, v[j].Pick-v[j].Usual
			if a != b {
				return a > b
			}
			return v[i].ID < v[j].ID
		})
		for i := 0; i < len(v) && i < 3; i++ {
			seen[v[i].ID] = true
			r.Versus = append(r.Versus, v[i])
		}
	}
	return r
}

func topWL(m map[string]*WL, n int) []BuildRunes {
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
