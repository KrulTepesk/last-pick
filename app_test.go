package main

import (
	"context"
	"testing"
	"time"
)

func TestLimiterNeverExceeds(t *testing.T) {
	l := &limiter{limits: []limit{{10, 300 * time.Millisecond}}}
	var at []time.Time
	for i := 0; i < 40; i++ {
		l.wait(context.Background(), i%2 == 0)
		at = append(at, time.Now())
	}
	for i := range at {
		n := 0
		for j := i; j < len(at) && at[j].Sub(at[i]) < 300*time.Millisecond; j++ {
			n++
		}
		if n > 10 {
			t.Fatalf("%d chamadas em uma janela de limite 10", n)
		}
	}
}

func TestPrune(t *testing.T) {
	a := newAgg()
	for _, p := range []string{"16.9", "16.10", "16.11"} {
		a.Patches[p] = newPatch()
	}
	a.prune()
	if a.Patches["16.9"] != nil || a.Patches["16.10"] == nil || len(a.Patches) != 2 {
		t.Fatal(a.Patches)
	}
}

func st0() *Static {
	s := &Static{Champs: map[string]*Champ{}, Items: map[int]*Item{}}
	for k, r := range traitRows() {
		s.Champs[k] = &Champ{Key: k, Name: r.alias, Pos: r.pos, Dmg: r.dmg, Traits: r.traits}
	}
	return s
}

func TestDraftRules(t *testing.T) {
	s := st0()
	sty := Styles{"T": "champ:gangplank", "B": "h", "S": "p"}
	r := suggest(s, newAgg(), nil, sty, guessModel(0), DraftReq{Role: "S", Allies: map[string]string{"B": "jinx"}, Foes: map[string]string{"T": "camille", "M": "zed", "J": "lulu"}, Bans: []string{"janna"}})
	for _, p := range r.Picks {
		if p.Champ == "janna" || p.Champ == "lulu" {
			t.Fatal("sugeriu campeão indisponível ", p.Champ)
		}
	}
	for _, p := range r.Picks[:5] {
		if !s.Champs[p.Champ].has("p") {
			t.Fatal("esperava proteção no topo da lista, veio ", p.Champ)
		}
	}
	if r = suggest(s, newAgg(), nil, sty, guessModel(0), DraftReq{Role: "T"}); r.Picks[0].Champ != "gangplank" {
		t.Fatal(r.Picks[0])
	}
	if r = suggest(s, newAgg(), nil, sty, guessModel(0), DraftReq{Role: "T", Foes: map[string]string{"T": "gangplank"}}); r.Picks[0].Champ == "gangplank" {
		t.Fatal("GP já escolhido pelo inimigo")
	}
}

func TestRolesAndNames(t *testing.T) {
	s := st0()
	got := assignRoles(s, newAgg(), []string{"jinx", "leesin", "gangplank", "lulu", "ahri"}, make([]string, 5))
	for i, w := range []string{"B", "J", "T", "S", "M"} {
		if got[i] != w {
			t.Fatal(got)
		}
	}
	if got = assignRoles(s, newAgg(), []string{"", "leesin", "", "", ""}, []string{"S", "", "", "T", ""}); got[0] != "S" || got[3] != "T" || got[1] != "J" {
		t.Fatal(got)
	}
	if !near(plain("SUPORIE"), "SUPORTE") || near(plain("Zed"), "ZOE") || near("VI", "VEX") {
		t.Fatal("comparação de nomes")
	}
}

func TestConfidence(t *testing.T) {
	for _, c := range []struct {
		n, w, conf int
	}{{10, 9, 0}, {60, 30, 1}, {200, 100, 2}, {1000, 520, 3}} {
		if g := confLevel(WL{c.n, c.w}); g != c.conf {
			t.Fatal(c, g)
		}
	}
}

func TestLiveHiddenSelf(t *testing.T) {
	s := numbered()
	a := &App{st: s, ag: newAgg(), cfg: defaultConfig()}
	g := ActiveGame{ID: 1, Map: 11, Queue: 420}
	names := []string{"gangplank", "leesin", "ahri", "jinx", "lulu", "aatrox", "viego", "zed", "kaisa", "nautilus"}
	for i, n := range names {
		p := struct {
			Puuid  *string `json:"puuid"`
			Team   int     `json:"teamId"`
			Champ  int     `json:"championId"`
			S1     int     `json:"spell1Id"`
			S2     int     `json:"spell2Id"`
			RiotID string  `json:"riotId"`
			Bot    bool    `json:"bot"`
		}{Team: 100 + 100*(i/5), Champ: s.Champs[n].ID, S1: 4, S2: 14, RiotID: "x"}
		g.P = append(g.P, p)
	}
	l := a.newLive(g, Account{Puuid: "eu", GameName: "Krul", TagLine: "BR1"})
	if !l.Unknown || l.Players[0].Role != "T" || l.Players[9].Role != "S" || !l.Players[0].Ally || l.Players[5].Ally {
		t.Fatalf("%+v %+v", l.Players[0], l.Players[9])
	}
	g.P[6].RiotID = "krul#br1"
	if l = a.newLive(g, Account{Puuid: "eu", GameName: "Krul", TagLine: "BR1"}); l.Unknown || !l.Players[6].Me || !l.Players[6].Ally {
		t.Fatal("não reconheceu o próprio jogador")
	}
}
