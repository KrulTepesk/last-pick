package main

import (
	"encoding/json"
	"math/rand"
	"testing"
)

func numbered() *Static {
	s := st0()
	s.ByID = map[int]*Champ{}
	i := 1
	for _, c := range s.list() {
		c.ID = i
		s.ByID[i] = c
		i++
	}
	return s
}

// simulate cria partidas em que se conhece a verdade: força de cada campeão e w dos fatores.
func simulate(s *Static, n int, w [nFactors]float64, spread float64) []Draft {
	r := rand.New(rand.NewSource(5))
	pool := map[int][]*Champ{}
	str := map[[2]int]float64{}
	for p, l := range "TJMBS" {
		for _, c := range s.list() {
			if len(c.Pos) > 0 && c.Pos[0] == byte(l) {
				pool[p] = append(pool[p], c)
				str[[2]int{p, c.ID}] = r.NormFloat64() * spread
			}
		}
	}
	out := make([]Draft, n)
	for i := range out {
		d := &out[i]
		var tm [2][]*Champ
		z := 0.0
		for k := range 10 {
			c := pool[k%5][r.Intn(len(pool[k%5]))]
			d.C[k] = int16(c.ID)
			tm[k/5] = append(tm[k/5], c)
			z += str[[2]int{k % 5, c.ID}] * float64(1-2*(k/5))
		}
		x, y := compFeats(tm[0], tm[1]), compFeats(tm[1], tm[0])
		for j := range x {
			z += w[j] * (x[j] - y[j])
		}
		d.Win = r.Float64() < sigmoid(z)
	}
	return out
}

func TestModelFindsPlantedEffects(t *testing.T) {
	s := numbered()
	var w [nFactors]float64
	w[fNoFront], w[fProtect] = -.30, .20
	m := trainModel(simulate(s, 12000, w, .12), s)
	t.Logf("aprendeu %v acerto %.3f ± %.3f em %d; mais seguro %.3f; pesos %.2f", m.Learned, m.Acc, m.Margin, m.TestN, m.TopAcc, m.W)
	if !m.Learned || m.Acc < .53 {
		t.Fatal("não aprendeu o que estava nos dados")
	}
	if m.W[fNoFront] > -.08 || m.W[fNoFront] < -.40 {
		t.Fatal("peso longe do verdadeiro", m.W)
	}
	if m.W[fNoEngage] != 0 || m.W[fNoMagic] != 0 {
		t.Fatal("inventou efeito", m.W)
	}
}

func TestModelRejectsNoise(t *testing.T) {
	s := numbered()
	m := trainModel(simulate(s, 6000, [nFactors]float64{}, 0), s)
	t.Logf("ruído: aprendeu %v acerto %.3f pesos %.2f", m.Learned, m.Acc, m.W)
	if m.Acc > .53 || m.Acc < .47 {
		t.Fatal("acerto impossível em puro acaso", m.Acc)
	}
}

func item(s *Static, id int, final, boots bool) {
	s.Items[id] = &Item{ID: id, Final: final, Boots: boots}
}

func TestPurchases(t *testing.T) {
	s := st0()
	item(s, 3078, true, false)
	item(s, 3508, true, false)
	item(s, 3158, false, true)
	item(s, 1055, false, false)
	var tl Timeline
	json.Unmarshal([]byte(`{"info":{"frames":[{"events":[
	{"type":"ITEM_PURCHASED","timestamp":9000,"participantId":1,"itemId":1055},
	{"type":"ITEM_PURCHASED","timestamp":9500,"participantId":2,"itemId":1055},
	{"type":"ITEM_PURCHASED","timestamp":10000,"participantId":1,"itemId":2003},
	{"type":"ITEM_UNDO","timestamp":11000,"participantId":1,"beforeId":2003,"afterId":0},
	{"type":"ITEM_PURCHASED","timestamp":400000,"participantId":1,"itemId":3158},
	{"type":"ITEM_PURCHASED","timestamp":600000,"participantId":1,"itemId":3508},
	{"type":"ITEM_UNDO","timestamp":601000,"participantId":1,"beforeId":3508,"afterId":0},
	{"type":"ITEM_PURCHASED","timestamp":602000,"participantId":1,"itemId":3078},
	{"type":"ITEM_PURCHASED","timestamp":900000,"participantId":1,"itemId":3508}]}]}}`), &tl)
	ev := func(sk int, n int, t0 int64) {
		for i := range n {
			for range 2 { // evento repetido, como a API às vezes manda
				b, _ := json.Marshal(map[string]any{"type": "SKILL_LEVEL_UP", "timestamp": t0 + int64(i), "participantId": 1, "skillSlot": sk, "levelUpType": "NORMAL"})
				f := &tl.Info.Frames[0]
				f.Events = append(f.Events, f.Events[0])
				f.Events[len(f.Events)-1].Item = 0
				json.Unmarshal(b, &f.Events[len(f.Events)-1])
			}
		}
	}
	ev(2, 1, 1)
	ev(1, 5, 1000)
	ev(3, 5, 9000)
	st, b, k := purchases(&tl, 1, s)
	it, bt := core(b, s)
	if startKey(st) != "1055" || k != "QEW" || bt != 3158 || len(it) != 2 || it[0].Item != 3078 || it[1].Item != 3508 {
		t.Fatal(st, b, k)
	}
}

func TestAdcBootsAndOddTypes(t *testing.T) {
	var p Participant
	json.Unmarshal([]byte(`{"item0":3031,"item1":3042,"roleBoundItem":3172}`), &p)
	v := p.items()
	if v[1] != 3004 || v[6] != 3006 {
		t.Fatal("bota da missão ou item evoluído fora do lugar", v)
	}
}

func TestVersusItem(t *testing.T) {
	s := st0()
	item(s, 1, true, false)
	item(s, 2, true, false)
	item(s, 3, true, false)
	o := newOrder()
	for i := range 200 {
		b, sits := []Buy{{1, 600}, {2, 900}}, []string(nil)
		if i%4 == 0 {
			sits = []string{"o:aatrox"}
			if i%8 == 0 {
				b[1].Item = 3
			}
		}
		o.add(nil, b, "", sits, i%2 == 0, s)
	}
	r := o.result(s, "aatrox", nil)
	if len(r.Versus) != 1 || r.Versus[0].ID != 3 || r.Versus[0].N != 25 || r.Slots[0][0].N != 200 {
		t.Fatalf("%+v", r)
	}
}

// Quantas vezes, sem efeito nenhum de composição, ele aceita um que não existe?
func TestFalseDiscovery(t *testing.T) {
	s := numbered()
	bad, tot := 0, 0
	for k := range 12 {
		ds := simulate(s, 4000+k, [nFactors]float64{}, .12)
		r := rand.New(rand.NewSource(int64(k)))
		for i := range ds { // resultado novo a cada rodada, mantendo campeões
			ds[i].Win = r.Float64() < .5
		}
		w, se, _ := fitLogit(crossFeats(ds, s), ds)
		c := clean(w, se)
		for j := fNoMagic; j < nFactors; j++ {
			tot++
			if c[j] != 0 {
				bad++
			}
		}
	}
	t.Logf("efeitos inventados: %d de %d", bad, tot)
	if float64(bad)/float64(tot) > .12 {
		t.Fatal("inventa demais")
	}
}
