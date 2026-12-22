package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Só fala com a API pública oficial (developer.riotgames.com) e com o Data Dragon.
// A leitura local da seleção e da partida fica em local.go.

// testBase é preenchido apenas nos testes, na compilação (-ldflags -X).
var testBase = ""

var (
	errKey      = errors.New("chave recusada pela Riot")
	errNotFound = errors.New("não encontrado")
	// a Riot devolve 404 com "filtered" quando esconde a partida de quem usa o modo streamer
	errHidden = fmt.Errorf("%w: escondido pela Riot", errNotFound)
)

var regions = map[string]string{
	"br1": "americas", "la1": "americas", "la2": "americas", "na1": "americas",
	"euw1": "europe", "eun1": "europe", "tr1": "europe", "ru": "europe", "me1": "europe",
	"kr": "asia", "jp1": "asia", "oc1": "sea", "sg2": "sea", "tw2": "sea", "vn2": "sea",
}

type limit struct {
	n   int
	per time.Duration
}

// limiter respeita os limites que a própria Riot informa em cada resposta.
type limiter struct {
	mu     sync.Mutex
	limits []limit
	sent   []time.Time
	until  time.Time
}

func newLimiter() *limiter {
	return &limiter{limits: []limit{{20, time.Second}, {100, 2 * time.Minute}}}
}

func (l *limiter) learn(h string) {
	var out []limit
	for _, p := range strings.Split(h, ",") {
		a, b, ok := strings.Cut(strings.TrimSpace(p), ":")
		n, e1 := strconv.Atoi(a)
		s, e2 := strconv.Atoi(b)
		if ok && e1 == nil && e2 == nil && n > 0 && s > 0 {
			out = append(out, limit{n, time.Duration(s) * time.Second})
		}
	}
	if len(out) > 0 {
		l.mu.Lock()
		l.limits = out
		l.mu.Unlock()
	}
}

func (l *limiter) block(d time.Duration) {
	l.mu.Lock()
	if t := time.Now().Add(d); t.After(l.until) {
		l.until = t
	}
	l.mu.Unlock()
}

// wait segura a chamada até caber no limite. Chamadas de fundo deixam 25% livre.
func (l *limiter) wait(ctx context.Context, background bool) error {
	for {
		l.mu.Lock()
		now := time.Now()
		var d time.Duration
		if l.until.After(now) {
			d = l.until.Sub(now)
		}
		longest := time.Duration(0)
		for _, lim := range l.limits {
			if lim.per > longest {
				longest = lim.per
			}
			max := lim.n - 1 - lim.n/20
			if background {
				max = lim.n * 3 / 5
			}
			if max < 1 {
				max = 1
			}
			cnt, nth := 0, time.Time{}
			for i := len(l.sent) - 1; i >= 0 && now.Sub(l.sent[i]) < lim.per+100*time.Millisecond; i-- {
				cnt++
				if cnt == max {
					nth = l.sent[i]
				}
			}
			if cnt >= max {
				if w := nth.Add(lim.per + 150*time.Millisecond).Sub(now); w > d {
					d = w
				}
			}
		}
		if d <= 0 {
			l.sent = append(l.sent, now)
			for len(l.sent) > 0 && now.Sub(l.sent[0]) > longest+time.Second {
				l.sent = l.sent[1:]
			}
			l.mu.Unlock()
			return nil
		}
		l.mu.Unlock()
		if d > 2*time.Second {
			d = 2 * time.Second
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
		}
	}
}

type Riot struct {
	key, platform string
	regional      *limiter
	plat          *limiter
	hc            *http.Client
	said          string // a resposta da Riot à última consulta de partida, para o diagnóstico
}

func newRiot(key, platform string) *Riot {
	return &Riot{key: key, platform: platform, regional: newLimiter(), plat: newLimiter(),
		hc: &http.Client{Timeout: 25 * time.Second}}
}

func (r *Riot) get(ctx context.Context, regional, bg bool, path string, out any) error {
	host, lim := r.platform, r.plat
	if regional {
		host, lim = regions[r.platform], r.regional
		if host == "sea" && strings.HasPrefix(path, "/riot/account") {
			host = "asia"
		}
	}
	base := "https://" + host + ".api.riotgames.com"
	if testBase != "" {
		base = testBase + "/" + host
	}
	var last error
	for try := 0; try < 4; try++ {
		if err := lim.wait(ctx, bg); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, "GET", base+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("X-Riot-Token", r.key)
		res, err := r.hc.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			last = errors.New("sem conexão com a Riot")
			time.Sleep(time.Duration(try+1) * time.Second)
			continue
		}
		body, rerr := io.ReadAll(io.LimitReader(res.Body, 40<<20))
		res.Body.Close()
		lim.learn(res.Header.Get("X-App-Rate-Limit"))
		if strings.Contains(path, "/spectator/") {
			r.said = strconv.Itoa(res.StatusCode)
			if res.StatusCode != 200 {
				r.said = strings.ToValidUTF8(fmt.Sprintf("%s %.160s", r.said, strings.Join(strings.Fields(string(body)), " ")), "")
			}
		}
		switch {
		case res.StatusCode == 200 && rerr == nil:
			err := json.Unmarshal(body, out)
			// a Riot às vezes troca o tipo de um campo (inteiro vira decimal): o resto segue válido
			var ty *json.UnmarshalTypeError
			if errors.As(err, &ty) && ty.Field != "" {
				return nil
			}
			return err
		case res.StatusCode == 401 || res.StatusCode == 403:
			var e struct {
				Status struct {
					Message string `json:"message"`
				} `json:"status"`
			}
			json.Unmarshal(body, &e)
			part := strings.Split(strings.Trim(path, "/"), "/")
			return fmt.Errorf("%w: %s, em %s", errKey, strings.TrimSpace(fmt.Sprintf("%d %.60s", res.StatusCode, e.Status.Message)), part[min(1, len(part)-1)])
		case res.StatusCode == 404:
			if strings.Contains(strings.ToLower(string(body)), "filtered") {
				return errHidden
			}
			return errNotFound
		case res.StatusCode == 429:
			s, _ := strconv.Atoi(res.Header.Get("Retry-After"))
			if s < 1 {
				s = 5
			}
			lim.block(time.Duration(s+1) * time.Second)
			last = errors.New("limite de consultas atingido")
		case res.StatusCode >= 500:
			last = fmt.Errorf("a Riot respondeu com erro %d", res.StatusCode)
			time.Sleep(time.Duration(try+1) * 2 * time.Second)
		default:
			return fmt.Errorf("a Riot respondeu com erro %d", res.StatusCode)
		}
	}
	return last
}

type Account struct {
	Puuid    string `json:"puuid"`
	GameName string `json:"gameName"`
	TagLine  string `json:"tagLine"`
}

type LeagueEntry struct {
	Queue    string `json:"queueType"`
	Tier     string `json:"tier"`
	Rank     string `json:"rank"`
	LP       int    `json:"leaguePoints"`
	Wins     int    `json:"wins"`
	Losses   int    `json:"losses"`
	Puuid    string `json:"puuid"`
	Inactive bool   `json:"inactive"`
}

func (r *Riot) account(ctx context.Context, name, tag string) (a Account, err error) {
	err = r.get(ctx, true, false, "/riot/account/v1/accounts/by-riot-id/"+url.PathEscape(name)+"/"+url.PathEscape(tag), &a)
	return
}
func (r *Riot) leagues(ctx context.Context, puuid string) (e []LeagueEntry, err error) {
	err = r.get(ctx, false, false, "/lol/league/v4/entries/by-puuid/"+url.PathEscape(puuid), &e)
	return
}
func (r *Riot) ladder(ctx context.Context, tier, div string, page int) (e []LeagueEntry, err error) {
	err = r.get(ctx, false, true, fmt.Sprintf("/lol/league/v4/entries/RANKED_SOLO_5x5/%s/%s?page=%d", tier, div, page), &e)
	return
}
func (r *Riot) ids(ctx context.Context, bg bool, puuid, q string) (ids []string, err error) {
	err = r.get(ctx, true, bg, "/lol/match/v5/matches/by-puuid/"+url.PathEscape(puuid)+"/ids?"+q, &ids)
	return
}
func (r *Riot) match(ctx context.Context, bg bool, id string) (m Match, err error) {
	err = r.get(ctx, true, bg, "/lol/match/v5/matches/"+url.PathEscape(id), &m)
	return
}
func (r *Riot) timeline(ctx context.Context, bg bool, id string) (t Timeline, err error) {
	err = r.get(ctx, true, bg, "/lol/match/v5/matches/"+url.PathEscape(id)+"/timeline", &t)
	return
}

type Mastery struct {
	Level  int `json:"championLevel"`
	Points int `json:"championPoints"`
}

type ActiveGame struct {
	ID    int64 `json:"gameId"`
	Map   int   `json:"mapId"`
	Queue int   `json:"gameQueueConfigId"`
	P     []struct {
		Puuid  *string `json:"puuid"`
		Team   int     `json:"teamId"`
		Champ  int     `json:"championId"`
		S1     int     `json:"spell1Id"`
		S2     int     `json:"spell2Id"`
		RiotID string  `json:"riotId"`
		Bot    bool    `json:"bot"`
	} `json:"participants"`
}

func (r *Riot) mastery(ctx context.Context, puuid string, champ int) (m Mastery, err error) {
	err = r.get(ctx, false, false, fmt.Sprintf("/lol/champion-mastery/v4/champion-masteries/by-puuid/%s/by-champion/%d", url.PathEscape(puuid), champ), &m)
	return
}
func (r *Riot) active(ctx context.Context, puuid string) (g ActiveGame, err error) {
	err = r.get(ctx, false, false, "/lol/spectator/v5/active-games/by-summoner/"+url.PathEscape(puuid), &g)
	return
}

type Match struct {
	Metadata struct {
		MatchID string `json:"matchId"`
	} `json:"metadata"`
	Info struct {
		Creation int64  `json:"gameCreation"`
		Duration int    `json:"gameDuration"`
		Version  string `json:"gameVersion"`
		Queue    int    `json:"queueId"`
		Map      int    `json:"mapId"`
		Teams    []struct {
			ID   int `json:"teamId"`
			Bans []struct {
				Champ int `json:"championId"`
			} `json:"bans"`
		} `json:"teams"`
		P []Participant `json:"participants"`
	} `json:"info"`
}

type Participant struct {
	Puuid   string `json:"puuid"`
	ID      int    `json:"participantId"`
	Team    int    `json:"teamId"`
	Champ   string `json:"championName"`
	Pos     string `json:"teamPosition"`
	Win     bool   `json:"win"`
	K       int    `json:"kills"`
	D       int    `json:"deaths"`
	A       int    `json:"assists"`
	Minions int    `json:"totalMinionsKilled"`
	Neutral int    `json:"neutralMinionsKilled"`
	Vision  int    `json:"visionScore"`
	Gold    int    `json:"goldEarned"`
	Dmg     int    `json:"totalDamageDealtToChampions"`
	Phys    int    `json:"physicalDamageDealtToChampions"`
	Magic   int    `json:"magicDamageDealtToChampions"`
	Pinks   int    `json:"visionWardsBoughtInGame"`
	S1      int    `json:"summoner1Id"`
	S2      int    `json:"summoner2Id"`
	Remake  bool   `json:"gameEndedInEarlySurrender"`
	I0      int    `json:"item0"`
	I1      int    `json:"item1"`
	I2      int    `json:"item2"`
	I3      int    `json:"item3"`
	I4      int    `json:"item4"`
	I5      int    `json:"item5"`
	Quest   int    `json:"roleBoundItem"` // vaga da missão de rota; no atirador, a bota
	Ch      struct {
		Lane10 float64 `json:"laneMinionsFirst10Minutes"`
		Jg10   float64 `json:"jungleCsBefore10Minutes"`
		KP     float64 `json:"killParticipation"`
	} `json:"challenges"`
	Perks struct {
		Stat struct {
			Defense int `json:"defense"`
			Flex    int `json:"flex"`
			Offense int `json:"offense"`
		} `json:"statPerks"`
		Styles []struct {
			Style int `json:"style"`
			Sel   []struct {
				Perk int `json:"perk"`
			} `json:"selections"`
		} `json:"styles"`
	} `json:"perks"`
}

func (p *Participant) items() []int {
	v := []int{p.I0, p.I1, p.I2, p.I3, p.I4, p.I5, p.Quest}
	for i := range v {
		v[i] = shopItem(v[i])
	}
	return v
}
func (p *Participant) cs() int { return p.Minions + p.Neutral }

// runes devolve "estilo,4 runas,estilo2,2 runas,3 fragmentos" ou "".
func (p *Participant) runes() string {
	s := p.Perks.Styles
	if len(s) != 2 || len(s[0].Sel) != 4 || len(s[1].Sel) != 2 {
		return ""
	}
	v := []int{s[0].Style}
	for _, x := range s[0].Sel {
		v = append(v, x.Perk)
	}
	v = append(v, s[1].Style)
	a, b := s[1].Sel[0].Perk, s[1].Sel[1].Perk
	if a > b {
		a, b = b, a
	}
	v = append(v, a, b, p.Perks.Stat.Offense, p.Perks.Stat.Flex, p.Perks.Stat.Defense)
	out := make([]string, len(v))
	for i, x := range v {
		if x == 0 {
			return ""
		}
		out[i] = strconv.Itoa(x)
	}
	return strings.Join(out, ",")
}

type Pt struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type Timeline struct {
	Info struct {
		Frames []struct {
			T  int64 `json:"timestamp"`
			PF map[string]struct {
				Gold    int `json:"totalGold"`
				Minions int `json:"minionsKilled"`
				Jungle  int `json:"jungleMinionsKilled"`
				Pos     Pt  `json:"position"`
			} `json:"participantFrames"`
			Events []struct {
				Type     string `json:"type"`
				T        int64  `json:"timestamp"`
				Killer   int    `json:"killerId"`
				Victim   int    `json:"victimId"`
				Part     int    `json:"participantId"`
				Assists  []int  `json:"assistingParticipantIds"`
				Pos      Pt     `json:"position"`
				Item     int    `json:"itemId"`
				Before   int    `json:"beforeId"`
				Team     int    `json:"killerTeamId"`
				Monster  string `json:"monsterType"`
				Shutdown int    `json:"shutdownBounty"`
				Skill    int    `json:"skillSlot"`
				Level    string `json:"levelUpType"`
			} `json:"events"`
		} `json:"frames"`
	} `json:"info"`
}
