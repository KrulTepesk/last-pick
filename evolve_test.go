package main

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"
)

func rep(id string, when int64, win bool, flags ...string) *Report {
	return &Report{ID: id, When: when, Dur: 1800, Queue: 420, Role: "T", Champ: "gangplank", Opp: "aatrox", Win: win, D: 5, CS: 210, KP: .5,
		HasTL: true, Flags: flags, GoldDiff: make([]int, 30)}
}

func TestPdLDaPartida(t *testing.T) {
	r := rep("a", 1000_000, true)
	end := r.When + 1800_000
	before := LP{r.When - 5000, "RANKED_SOLO_5x5", lpValue("EMERALD", "I", 90), 10, 10}
	after := LP{end + 60000, "RANKED_SOLO_5x5", lpValue("DIAMOND", "IV", 12), 11, 10}
	if n, ok := lpOf([]LP{before, {1, "RANKED_FLEX_SR", 5, 1, 1}, after}, r); !ok || n != 22 {
		t.Fatal(n, ok)
	}
	two := after
	two.W = 12 // duas partidas entre as medições: não dá para saber
	if _, ok := lpOf([]LP{before, two}, r); ok {
		t.Fatal("inventou os PdL")
	}
	lost := after
	lost.W, lost.L = 10, 11 // o resultado não bate
	if _, ok := lpOf([]LP{before, lost}, r); ok {
		t.Fatal("aceitou resultado trocado")
	}
	if lpValue("MASTER", "I", 30) != 2830 || lpValue("DIAMOND", "I", 99) != 2799 {
		t.Fatal("conta de PdL")
	}
}

func TestMeta(t *testing.T) {
	a := &App{cfg: defaultConfig(), reports: map[string]*Report{}}
	for i := range 12 {
		f := []string{"gank"}
		if i%3 == 0 {
			f = nil
		}
		if i%4 == 0 {
			f = append(f, "vision")
		}
		r := rep(string(rune('a'+i)), int64(i)*1e7, i%3 == 0, f...)
		a.reports[r.ID] = r
	}
	now := int64(13e7)
	if !a.checkGoal(now) || a.cfg.Goal.ID != "gank" {
		t.Fatalf("%+v", a.cfg.Goal)
	}
	add := func(id string, k int64, f ...string) {
		a.reports[id] = rep(id, now+k*1e7, true, f...)
		a.checkGoal(now + k*1e7 + 1)
	}
	add("m1", 1)
	add("m2", 2)
	add("m3", 3, "gank") // quebra a sequência
	if g := a.goalView("m3"); g.Streak != 0 || g.Hits != 2 || g.Of != 3 || g.Here != "no" {
		t.Fatalf("%+v", g)
	}
	add("m4", 4)
	add("m5", 5)
	add("m6", 6)
	g := a.cfg.Goal
	if g.Won != "gank" || g.WonAt != "m6" || g.ID == "gank" || !slices.Contains(g.Done, "gank") {
		t.Fatalf("%+v", g)
	}
	if s := a.summary(a.reports["m6"]); s.Won == "" || s.Goal == nil && g.ID != "" {
		t.Fatalf("%+v", s)
	}
}

func TestMomentos(t *testing.T) {
	r := rep("a", 1, false)
	for i := range r.GoldDiff {
		if i >= 20 {
			r.GoldDiff[i] = -900
		} else if i >= 12 {
			r.GoldDiff[i] = 1200
		}
	}
	r.Deaths = []Death{{T: 18*60 + 5}, {T: 19 * 60}}
	m := moments(r, "Aatrox")
	if len(m) != 2 || !strings.Contains(m[0], "de 1.200 à frente para 900 atrás, com 2 mortes suas") {
		t.Fatal(m)
	}
	if m = moments(rep("b", 1, true), "Aatrox"); len(m) != 1 || !strings.Contains(m[0], "Rota equilibrada") {
		t.Fatal(m)
	}
	slow := rep("c", 1, true)
	for i := range slow.GoldDiff {
		slow.GoldDiff[i] = i * 45
	}
	if m = moments(slow, "Aatrox"); len(m) != 1 || !strings.Contains(m[0], "675 à frente") {
		t.Fatal(m)
	}
	if m = moments(&Report{}, "x"); len(m) != 0 {
		t.Fatal(m)
	}
}

func TestSemanas(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.Local) // terça
	if monday(now).Day() != 21 || monday(time.Date(2026, 12, 20, 23, 0, 0, 0, time.Local)).Day() != 14 {
		t.Fatal("começo da semana")
	}
	var rs []*Report
	for i := range 40 { // da mais nova para a mais velha
		r := rep("x", now.Add(-time.Duration(i)*36*time.Hour).UnixMilli(), rand.Intn(2) == 0)
		rs = append(rs, r)
	}
	w := weeks(rs, now)
	n := 0
	for _, x := range w {
		n += x.N
		if x.N > 0 && (*x.Deaths != 5 || *x.CSM != 7) {
			t.Fatal(*x.Deaths, *x.CSM)
		}
	}
	if n != 40 || len(w) != 10 {
		t.Fatal(n, len(w))
	}
	if len(weeks(nil, now)) != 0 {
		t.Fatal("sem partidas")
	}
}
