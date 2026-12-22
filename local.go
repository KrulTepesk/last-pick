package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

// Reconhecimento automático, sempre só leitura e só neste computador:
//
//   - Partida em andamento: Live Client Data API, a API local oficial do jogo
//     (developer.riotgames.com/docs/lol). Lê uma vez os campeões, times, rotas e
//     feitiços, tudo o que a tela de carregamento já mostra. Placar, itens, ouro,
//     tempos e eventos não são lidos.
//   - Seleção de campeões: API do cliente (LCU). A Riot não dá suporte oficial a ela e
//     pede que o app registrado diga quais endereços usa, então vem desligada. Só lê
//     GET /lol-champ-select/v1/session, ignorando nomes de jogadores, e, para saber qual
//     é a sua conta, /lol-summoner/v1/current-summoner e /riotclient/region-locale.
//
// Nada é enviado ao cliente ou ao jogo: não escolhe, não bane e não aceita fila.

// os dois servidores locais usam certificado próprio, sem autoridade reconhecida
var localHC = &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{
	Proxy:           nil,
	TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if h, _, _ := net.SplitHostPort(addr); h != "127.0.0.1" {
			return nil, errors.New("só este computador")
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, addr)
	},
}}

func localGet(url, pass string, out any) error {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	if pass != "" {
		req.SetBasicAuth("riot", pass)
	}
	res, err := localHC.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return errNotFound
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(out)
}

/* ---------- partida em andamento ---------- */

const liveAPI = "https://127.0.0.1:2999/liveclientdata/"

type localPlayer struct {
	champ, team, role string
	name              string // Nome#TAG, só de quem o próprio jogo mostra
	s1, s2            int
	me                bool
}

type localRaw struct {
	Champ   string `json:"rawChampionName"`
	Shown   string `json:"championName"`
	Game    string `json:"riotIdGameName"`
	Tag     string `json:"riotIdTagLine"`
	Bot     bool   `json:"isBot"`
	Team    string `json:"team"`
	Pos     string `json:"position"`
	RiotID  string `json:"riotId"`
	OldName string `json:"summonerName"`
	Spells  struct {
		One struct {
			Raw string `json:"rawDisplayName"`
		} `json:"summonerSpellOne"`
		Two struct {
			Raw string `json:"rawDisplayName"`
		} `json:"summonerSpellTwo"`
	} `json:"summonerSpells"`
}

var spellIDs = map[string]int{"summonerboost": 1, "summonerexhaust": 3, "summonerflash": 4, "summonerhaste": 6, "summonerheal": 7,
	"summonersmite": 11, "summonerteleport": 12, "summonerdot": 14, "summonerbarrier": 21}

// visible devolve o Riot ID que o jogo mostra, ou "" quando o jogador está oculto.
func (p localRaw) visible(champ string) string {
	n, t := strings.TrimSpace(p.Game), strings.TrimSpace(p.Tag)
	if n == "" || t == "" {
		n, t, _ = strings.Cut(p.RiotID, "#")
		n, t = strings.TrimSpace(n), strings.TrimSpace(t)
	}
	if n == "" || t == "" || p.Bot || strings.EqualFold(n, p.Shown) || strings.EqualFold(n, champ) {
		return ""
	}
	return n + "#" + t
}

func spellFromRaw(s string) int {
	s = strings.ToLower(s)
	for k, id := range spellIDs {
		if strings.Contains(s, k) {
			return id
		}
	}
	return 0
}

var positions = map[string]string{"TOP": "T", "JUNGLE": "J", "MIDDLE": "M", "BOTTOM": "B", "UTILITY": "S"}

// localPlayers traduz a lista do jogo. names são os jeitos de reconhecer o próprio
// jogador. Quem usa o modo streamer aparece no jogo com o nome do campeão, e fica oculto
// aqui também: nenhum dado dessa pessoa é buscado.
func localPlayers(raw []localRaw, names []string, myChamp string, known func(string) bool) []localPlayer {
	if len(raw) != 10 {
		return nil
	}
	var out []localPlayer
	me := -1
	same := func(a, b string) bool {
		return a != "" && strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
	}
	for i, p := range raw {
		k := strings.ToLower(p.Champ[strings.LastIndex(p.Champ, "_")+1:])
		if !known(k) {
			return nil
		}
		out = append(out, localPlayer{champ: k, team: p.Team, role: positions[strings.ToUpper(p.Pos)],
			s1: spellFromRaw(p.Spells.One.Raw), s2: spellFromRaw(p.Spells.Two.Raw)})
		out[i].name = p.visible(k)
		for _, n := range names {
			if me < 0 && (same(p.RiotID, n) || same(p.OldName, n)) {
				me = i
			}
		}
	}
	if me < 0 && myChamp != "" { // nome escondido: vale o campeão travado na seleção
		for i := range out {
			if out[i].champ == myChamp {
				me = i
			}
		}
	}
	if me >= 0 {
		out[me].me = true
	}
	return out
}

func (a *App) runLocal() {
	for ; ; time.Sleep(4 * time.Second) {
		a.mu.Lock()
		off, have, st, id, mine := a.cfg.NoLive, a.local != nil, a.st, a.cfg.RiotID, ""
		if a.sel != nil && a.sel.Locked {
			mine = a.sel.Mine
		}
		if mine == "" {
			mine = a.lastPick
		}
		a.mu.Unlock()
		if st == nil {
			continue
		}
		var name string
		err := errNotFound
		if !off {
			err = localGet(liveAPI+"activeplayername", "", &name)
		}
		var ps []localPlayer
		if err == nil && !have { // lê a lista uma vez só; depois confere apenas se a partida continua
			var g struct {
				Map int `json:"mapNumber"`
			}
			var raw []localRaw
			if localGet(liveAPI+"gamestats", "", &g) == nil && g.Map == 11 && localGet(liveAPI+"playerlist", "", &raw) == nil {
				ps = localPlayers(raw, []string{name, id}, mine, func(k string) bool { return st.Champs[k] != nil })
			}
		}
		if ps != nil && id == "" && strings.Contains(name, "#") { // o próprio jogo já diz quem é você
			a.useAccount(name, "", false)
		}
		a.mu.Lock()
		switch {
		case err != nil && have:
			a.local, a.lastPick, a.ended = nil, "", time.Now()
			select {
			case a.syncNow <- true:
			default:
			}
			if a.live != nil && a.live.gid == 0 {
				a.live = nil
			}
		case ps != nil:
			a.local = ps
		}
		if a.local != nil && a.live == nil {
			a.live = a.localLive()
		}
		wake := ps != nil
		if wake && a.live != nil {
			go a.notify("Partida reconhecida", a.liveTitle(), "live")
		}
		a.mu.Unlock()
		if wake {
			select {
			case a.liveNow <- true:
			default:
			}
		}
	}
}

// localLive monta a partida só com o que o jogo informou. Roda com a.mu preso.
func (a *App) localLive() *Live {
	l := &Live{ID: time.Now().UnixMilli(), Partial: true}
	mine := ""
	for _, p := range a.local {
		if p.me {
			mine = p.team
		}
	}
	if mine == "" {
		mine, l.Unknown = "ORDER", true
	}
	for _, p := range a.local {
		q := &LivePlayer{Champ: p.champ, Role: p.role, Ally: p.team == mine, Me: p.me, Spells: spellKey(p.s1, p.s2), Recent: []Recent{},
			Hidden: !p.me && p.name == "", Name: p.name, champID: a.st.Champs[p.champ].ID}
		q.Loaded = q.Hidden || a.key == ""
		if p.me {
			q.Name, q.Loaded = a.cfg.RiotID, true
			for _, e := range a.leagues {
				if e.Queue == "RANKED_SOLO_5x5" {
					q.Tier, q.Rank, q.LP, q.W, q.L = e.Tier, e.Rank, e.LP, e.Wins, e.Losses
				}
			}
			for i, x := range a.mine("", true) {
				if i < 5 {
					q.Recent = append(q.Recent, Recent{x.Champ, x.Win, x.K, x.D, x.A})
				}
			}
		}
		l.Players = append(l.Players, q)
	}
	a.fixRoles(l)
	return l
}

// fixRoles completa as rotas que o jogo não informou.
func (a *App) fixRoles(l *Live) {
	for _, ally := range []bool{true, false} {
		var ps []*LivePlayer
		var ch, known []string
		for _, p := range l.Players {
			if p.Ally == ally {
				ps, ch, known = append(ps, p), append(ch, p.Champ), append(known, p.Role)
			}
		}
		for i, r := range assignRoles(a.st, a.ag, ch, known) {
			ps[i].Role = r
		}
	}
}

// useLocal passa para a partida da API as rotas certas e o próprio jogador, que o jogo
// sabe mesmo com o modo streamer ligado. Roda com a.mu preso.
func (a *App) useLocal(l *Live) {
	by := map[string]localPlayer{} // time e campeão: em alguns modos o mesmo campeão aparece dos dois lados
	mine := ""
	for _, p := range a.local {
		by[p.team+p.champ] = p
		if p.me {
			mine = p.team
		}
	}
	side := func(p *LivePlayer) string {
		if p.team == 200 {
			return "CHAOS"
		}
		return "ORDER"
	}
	for _, p := range l.Players {
		if _, ok := by[side(p)+p.Champ]; !ok {
			return // é outra partida
		}
	}
	for _, p := range l.Players {
		q := by[side(p)+p.Champ]
		p.Role = q.role
		if mine != "" {
			p.Ally, p.Me = q.team == mine, q.me
			l.Unknown = false
		}
	}
	a.fixRoles(l)
}

/* ---------- seleção de campeões ---------- */

type Select struct {
	ID     int64             `json:"id"`
	Rev    int               `json:"rev"`
	Role   string            `json:"role"`
	Mine   string            `json:"mine"` // o seu campeão, marcado ou travado
	Locked bool              `json:"locked"`
	Allies map[string]string `json:"allies"`
	Foes   map[string]string `json:"foes"`
	Bans   []string          `json:"bans"`
}

// só os campos usados: nomes e códigos de jogadores ficam de fora
type selRaw struct {
	Me    int `json:"localPlayerCellId"`
	Mine  []selCell
	Their []selCell
	Acts  [][]struct {
		Cell  int    `json:"actorCellId"`
		Champ int    `json:"championId"`
		Type  string `json:"type"`
		Done  bool   `json:"completed"`
	} `json:"actions"`
}
type selCell struct {
	Cell   int    `json:"cellId"`
	Champ  int    `json:"championId"`
	Intent int    `json:"championPickIntent"`
	Pos    string `json:"assignedPosition"`
}

func (s *selRaw) UnmarshalJSON(b []byte) error {
	type plain selRaw
	t := struct {
		*plain
		A []selCell `json:"myTeam"`
		B []selCell `json:"theirTeam"`
	}{plain: (*plain)(s)}
	err := json.Unmarshal(b, &t)
	s.Mine, s.Their = t.A, t.B
	return err
}

// readSelect traduz a seleção do cliente para o draft do app. Roda com a.mu preso.
func (a *App) readSelect(s selRaw) *Select {
	key := func(id int) string {
		if c := a.st.ByID[id]; c != nil {
			return c.Key
		}
		return ""
	}
	out := &Select{Allies: map[string]string{}, Foes: map[string]string{}, Bans: []string{}}
	locked := map[int]bool{}
	for _, g := range s.Acts {
		for _, x := range g {
			k := key(x.Champ)
			if !x.Done || k == "" {
				continue
			}
			if x.Type == "ban" && len(out.Bans) < 10 {
				out.Bans = append(out.Bans, k)
			}
			if x.Type == "pick" {
				locked[x.Cell] = true
			}
		}
	}
	fill := func(cells []selCell, to map[string]string) {
		var ch, known []string
		var idx []int
		for i, c := range cells {
			k := key(c.Champ)
			if k == "" {
				k = key(c.Intent) // o que o aliado mostrou que quer, também visível no cliente
			}
			r := positions[strings.ToUpper(c.Pos)]
			if c.Cell == s.Me {
				out.Role, out.Mine, out.Locked = r, k, locked[c.Cell]
			}
			ch, known, idx = append(ch, k), append(known, r), append(idx, i)
		}
		if len(ch) == 0 || len(ch) > 5 {
			return
		}
		for i, r := range assignRoles(a.st, a.ag, ch, known) {
			if cells[idx[i]].Cell == s.Me && out.Role == "" && ch[i] != "" {
				out.Role = r
			}
			if ch[i] != "" {
				to[r] = ch[i]
			}
		}
	}
	fill(s.Mine, out.Allies)
	fill(s.Their, out.Foes)
	if out.Mine != "" && !out.Locked { // enquanto só está marcado, continua valendo comparar opções
		for r, k := range out.Allies {
			if k == out.Mine {
				delete(out.Allies, r)
			}
		}
	}
	return out
}

// lolDirs são os lugares onde o LoL costuma estar. O cliente deixa ali o arquivo
// "lockfile", com a porta e a senha da API local, enquanto está aberto.
func lolDirs() []string {
	if d := os.Getenv("LASTPICK_LOL"); d != "" {
		return []string{d}
	}
	var out []string
	pd := os.Getenv("ProgramData")
	if b, err := os.ReadFile(filepath.Join(pd, "Riot Games", "Metadata", "league_of_legends.live", "league_of_legends.live.product_settings.yaml")); err == nil && pd != "" {
		for _, l := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(l, ":"); ok && strings.TrimSpace(k) == "product_install_full_path" {
				out = append(out, filepath.FromSlash(strings.Trim(strings.TrimSpace(v), `"'`)))
			}
		}
	}
	for _, d := range []string{"C", "D", "E", "F"} {
		out = append(out, d+`:\Riot Games\League of Legends`)
	}
	return out
}

func lockfile() (port, pass string, ok bool) {
	for _, d := range lolDirs() {
		if b, err := os.ReadFile(filepath.Join(d, "lockfile")); err == nil {
			// LeagueClient:processo:porta:senha:https
			if p := strings.Split(strings.TrimSpace(string(b)), ":"); len(p) == 5 && p[4] == "https" {
				return p[2], p[3], true
			}
		}
	}
	return "", "", false
}

var platforms = map[string]string{"BR": "br1", "LA1": "la1", "LAN": "la1", "LA2": "la2", "LAS": "la2", "NA": "na1", "EUW": "euw1", "EUNE": "eun1", "EUN": "eun1",
	"TR": "tr1", "RU": "ru", "ME": "me1", "ME1": "me1", "KR": "kr", "JP": "jp1", "OC1": "oc1", "OCE": "oc1", "SG": "sg2", "SG2": "sg2", "TW": "tw2", "TW2": "tw2", "VN": "vn2", "VN2": "vn2"}

// clientAccount pergunta ao cliente qual conta está logada.
func clientAccount(port, pass string) (id, platform string, err error) {
	var me struct {
		Name string `json:"gameName"`
		Tag  string `json:"tagLine"`
	}
	var rg struct {
		Region string `json:"region"`
	}
	base := "https://127.0.0.1:" + port
	if err = localGet(base+"/lol-summoner/v1/current-summoner", pass, &me); err != nil {
		return
	}
	if me.Name == "" || me.Tag == "" {
		return "", "", errNotFound
	}
	localGet(base+"/riotclient/region-locale", pass, &rg)
	return me.Name + "#" + me.Tag, platforms[strings.ToUpper(rg.Region)], nil
}

// useAccount passa a usar a conta encontrada. Uma conta que a pessoa digitou só é
// trocada quando ela pede (force).
func (a *App) useAccount(id, platform string, force bool) bool {
	a.mu.Lock()
	same := strings.EqualFold(a.cfg.RiotID, id) && (platform == "" || platform == a.cfg.Platform)
	if a.cfg.RiotID != "" && !a.cfg.AutoID && !force && !same {
		a.mu.Unlock()
		return false
	}
	changed := !same || !a.cfg.AutoID
	a.cfg.AutoID = true
	if !same {
		a.cfg.RiotID = id
		if platform != "" {
			a.cfg.Platform = platform
		}
	}
	if changed {
		a.saveConfig()
	}
	a.mu.Unlock()
	if !same {
		a.restart()
	}
	return true
}

func (a *App) apiDetect(*http.Request) (any, int) {
	port, pass, ok := lockfile()
	if !ok {
		return msg{"Não encontrei o cliente do LoL. Abra o LoL, entre na sua conta e tente de novo."}, 404
	}
	id, pf, err := clientAccount(port, pass)
	if err != nil {
		return msg{"O cliente do LoL está aberto, mas ainda não informou a conta. Espere ele terminar de carregar e tente de novo."}, 404
	}
	a.useAccount(id, pf, true)
	return map[string]string{"riotId": id}, 200
}

func (a *App) runSelect() {
	wait := time.Second
	var asked time.Time
	askedPort := ""
	for ; ; time.Sleep(wait) {
		wait = 3 * time.Second
		a.mu.Lock()
		on := a.cfg.Client && a.st != nil
		a.mu.Unlock()
		state := ""
		var raw selRaw
		found := false
		if on {
			state = "off"
			if port, pass, ok := lockfile(); ok {
				err := localGet("https://127.0.0.1:"+port+"/lol-champ-select/v1/session", pass, &raw)
				if err == nil || errors.Is(err, errNotFound) {
					state = "on"
				}
				found = err == nil
				if state == "on" && !found && (port != askedPort || time.Since(asked) > time.Minute) {
					if id, pf, err := clientAccount(port, pass); err == nil {
						askedPort, asked = port, time.Now()
						a.useAccount(id, pf, false)
					}
				}
			}
		}
		a.mu.Lock()
		a.clientSt = state
		if !found {
			a.sel = nil
		} else {
			wait = time.Second
			n := a.readSelect(raw)
			if a.sel == nil {
				n.ID = time.Now().UnixMilli()
			} else {
				n.ID, n.Rev = a.sel.ID, a.sel.Rev
			}
			if n.Locked {
				a.lastPick = n.Mine
			}
			if a.sel == nil || !reflect.DeepEqual(*n, *a.sel) {
				n.Rev++
			}
			a.sel = n
		}
		a.mu.Unlock()
	}
}

// liveTitle resume a partida em uma frase. Roda com a.mu preso.
func (a *App) liveTitle() string {
	name := func(k string) string {
		if c := a.st.Champs[k]; c != nil {
			return c.Name
		}
		return k
	}
	for _, p := range a.live.Players {
		if !p.Me {
			continue
		}
		s := "Você está de " + name(p.Champ) + ", " + map[string]string{"T": "topo", "J": "selva", "M": "meio", "B": "atirador", "S": "suporte"}[p.Role]
		for _, q := range a.live.Players {
			if !q.Ally && q.Role == p.Role {
				s += ", contra " + name(q.Champ)
			}
		}
		return s + ". Clique para ver runas e os dados de cada um."
	}
	return "Clique para ver os campeões e as rotas."
}
