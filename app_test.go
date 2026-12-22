package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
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

func TestPartidaEscondida(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	old := testBase
	testBase = srv.URL
	defer func() { testBase = old }()
	r := newRiot("k", "br1")
	body = `{"message":"Not Found","implementationDetails":"filtered"}`
	if _, err := r.active(context.Background(), "x"); !errors.Is(err, errHidden) || !errors.Is(err, errNotFound) {
		t.Fatal(err)
	}
	body = `{"message":"Data not found - spectator game info isn't found"}`
	if _, err := r.active(context.Background(), "x"); errors.Is(err, errHidden) || !errors.Is(err, errNotFound) {
		t.Fatal(err)
	}
}

func TestSelecaoDoCliente(t *testing.T) {
	s := numbered()
	a := &App{st: s, ag: newAgg(), cfg: defaultConfig()}
	id := func(k string) int { return s.Champs[k].ID }
	b, _ := json.Marshal(map[string]any{"localPlayerCellId": 2,
		"myTeam": []any{
			map[string]any{"cellId": 0, "championId": id("leesin"), "assignedPosition": "jungle", "gameName": "Fulano"},
			map[string]any{"cellId": 1, "championId": 0, "championPickIntent": id("ahri"), "assignedPosition": "middle"},
			map[string]any{"cellId": 2, "championId": id("gangplank"), "assignedPosition": "top"}},
		"theirTeam": []any{map[string]any{"cellId": 5, "championId": id("aatrox"), "assignedPosition": ""}},
		"actions": []any{[]any{map[string]any{"actorCellId": 0, "championId": id("zed"), "type": "ban", "completed": true}},
			[]any{map[string]any{"actorCellId": 2, "championId": id("gangplank"), "type": "pick", "completed": false}}}})
	var r selRaw
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	x := a.readSelect(r)
	if x.Role != "T" || x.Mine != "gangplank" || x.Locked || x.Allies["J"] != "leesin" || x.Allies["M"] != "ahri" || x.Allies["T"] != "" || len(x.Foes) != 1 || len(x.Bans) != 1 || x.Bans[0] != "zed" {
		t.Fatalf("%+v", x)
	}
	r.Acts[1][0].Done = true
	if x = a.readSelect(r); !x.Locked || x.Allies["T"] != "gangplank" {
		t.Fatalf("%+v", x)
	}
}

func TestJogadoresDoJogo(t *testing.T) {
	var raw []localRaw
	ch := []string{"Gangplank", "LeeSin", "Ahri", "Jinx", "Lulu", "Aatrox", "Viego", "Zed", "Kaisa", "Nautilus"}
	pos := []string{"TOP", "JUNGLE", "MIDDLE", "BOTTOM", "UTILITY"}
	for i, c := range ch {
		p := localRaw{Champ: "game_character_displayname_" + c, Team: []string{"ORDER", "CHAOS"}[i/5], Pos: pos[i%5], RiotID: "Outro#" + c}
		p.Spells.One.Raw = "GeneratedTip_SummonerSpell_SummonerFlash_DisplayName"
		raw = append(raw, p)
	}
	all := func(string) bool { return true }
	raw[0].RiotID = "Krul#BR1"
	ps := localPlayers(raw, []string{"krul#br1"}, "", all)
	if len(ps) != 10 || !ps[0].me || ps[1].role != "J" || ps[0].s1 != 4 || ps[5].team != "CHAOS" {
		t.Fatalf("%+v", ps)
	}
	raw[0].RiotID = "Gangplank" // modo streamer: só o campeão travado diz quem é você
	if ps = localPlayers(raw, []string{"krul#br1"}, "gangplank", all); !ps[0].me {
		t.Fatal("não achou o próprio jogador")
	}
}

func TestDadosDoNomeAntigo(t *testing.T) {
	d := t.TempDir()
	old, dir := filepath.Join(d, "UltimoPick"), filepath.Join(d, "LastPick")
	if moveOld(old, dir) != dir {
		t.Fatal("sem dados antigos deve usar a pasta nova")
	}
	os.MkdirAll(old, 0o755)
	os.WriteFile(filepath.Join(old, "config.json"), []byte("{}"), 0o600)
	if moveOld(old, dir) != dir {
		t.Fatal("não moveu")
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Fatal("a pasta antiga ficou")
	}
}

func TestNomeVisivel(t *testing.T) {
	for _, c := range []struct {
		p    localRaw
		want string
	}{
		{localRaw{Game: "Fulano", Tag: "BR1", Shown: "Kayle"}, "Fulano#BR1"},
		{localRaw{RiotID: "Fulano#BR1", Shown: "Kayle"}, "Fulano#BR1"},
		{localRaw{RiotID: "Kayle", Shown: "Kayle"}, ""},
		{localRaw{Game: "Kayle", Tag: "BR1", Shown: "Kayle"}, ""},
		{localRaw{Game: "Fulano", Tag: "BR1", Bot: true}, ""},
		{localRaw{}, ""},
	} {
		if g := c.p.visible("kayle"); g != c.want {
			t.Errorf("%+v: %q", c.p, g)
		}
	}
}

func TestChaveRecusadaVolta(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) < 3 {
			w.WriteHeader(401)
			w.Write([]byte(`{"status":{"message":"Unknown apikey","status_code":401}}`))
			return
		}
		w.Write([]byte(`{"puuid":"x"}`))
	}))
	defer srv.Close()
	old, every := testBase, recheckEvery
	testBase, recheckEvery = srv.URL, 5*time.Millisecond
	defer func() { testBase, recheckEvery = old, every }()
	a := newApp(t.TempDir())
	a.key, a.cfg.RiotID = "RGAPI-abcd-1234", "Krul#BR1"
	_, err := newRiot(a.key, "br1").account(context.Background(), "Krul", "BR1")
	a.fail(context.Background(), err)
	a.mu.Lock()
	if !a.keyBad || !strings.Contains(a.errMsg, "1234 (401 Unknown apikey, em account)") {
		t.Fatal(a.errMsg)
	}
	a.mu.Unlock()
	for range 200 {
		time.Sleep(5 * time.Millisecond)
		a.mu.Lock()
		ok := !a.keyBad
		a.mu.Unlock()
		if ok {
			return
		}
	}
	t.Fatal("não voltou sozinho")
}
