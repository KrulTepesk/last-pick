package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed champs.txt
var champTable string

type Champ struct {
	Key    string `json:"key"` // minúsculo, usado em tudo
	Alias  string `json:"alias"`
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Dmg    string `json:"dmg"`
	Pos    string `json:"pos"`
	Traits string `json:"traits"`
}

func (c *Champ) has(t string) bool { return strings.Contains(c.Traits, t) }

type Item struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Gold  int    `json:"gold"`
	Boots bool   `json:"boots"`
	Final bool   `json:"final"`
	tags  []string
}

type Rune struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
}
type RuneStyle struct {
	Rune
	Slots [][]Rune `json:"slots"`
}

type Static struct {
	Version string
	Champs  map[string]*Champ
	ByID    map[int]*Champ
	Items   map[int]*Item
	Runes   []RuneStyle
}

type traitRow struct{ alias, pos, dmg, traits string }

func traitRows() map[string]traitRow {
	m := map[string]traitRow{}
	for _, l := range strings.Split(champTable, "\n") {
		f := strings.Split(strings.TrimSpace(l), "|")
		if len(f) == 4 && !strings.HasPrefix(l, "#") {
			m[strings.ToLower(f[0])] = traitRow{f[0], f[1], f[2], f[3]}
		}
	}
	return m
}

func ddBase() string {
	if testBase != "" {
		return testBase + "/ddragon"
	}
	return "https://ddragon.leagueoflegends.com"
}

var plainHC = &http.Client{Timeout: 25 * time.Second}

func fetch(u string) ([]byte, error) {
	res, err := plainHC.Get(u)
	if err != nil {
		return nil, errors.New("sem conexão com o Data Dragon")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New("Data Dragon respondeu " + res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 30<<20))
}

func writeAtomic(p string, b []byte) error {
	os.MkdirAll(filepath.Dir(p), 0o700)
	if err := os.WriteFile(p+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

// loadStatic baixa os dados públicos do patch; sem internet usa a última cópia.
func loadStatic(dir string) (*Static, error) {
	names := []string{"champion", "item", "runesReforged"}
	files := map[string][]byte{}
	cache := filepath.Join(dir, "ddragon")
	ver := ""
	if b, err := fetch(ddBase() + "/api/versions.json"); err == nil {
		var vs []string
		if json.Unmarshal(b, &vs) == nil && len(vs) > 0 {
			ver = vs[0]
		}
	}
	old, _ := os.ReadFile(filepath.Join(cache, "version"))
	if ver != "" && ver != string(old) {
		ok := true
		for _, n := range names {
			b, err := fetch(ddBase() + "/cdn/" + ver + "/data/pt_BR/" + n + ".json")
			if err != nil || !json.Valid(b) {
				ok = false
				break
			}
			files[n] = b
		}
		if ok {
			for n, b := range files {
				if err := writeAtomic(filepath.Join(cache, n+".json"), b); err != nil {
					return nil, err
				}
			}
			writeAtomic(filepath.Join(cache, "version"), []byte(ver))
			old = []byte(ver)
		}
	}
	if len(old) == 0 {
		return nil, errors.New("não consegui baixar os dados dos campeões. Verifique a internet")
	}
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(cache, n+".json"))
		if err != nil {
			os.Remove(filepath.Join(cache, "version"))
			return nil, err
		}
		files[n] = b
	}
	return parseStatic(string(old), files)
}

func parseStatic(ver string, f map[string][]byte) (*Static, error) {
	s := &Static{Version: ver, Champs: map[string]*Champ{}, ByID: map[int]*Champ{}, Items: map[int]*Item{}}
	var cj struct {
		Data map[string]struct {
			ID   string   `json:"id"`
			Key  string   `json:"key"`
			Name string   `json:"name"`
			Tags []string `json:"tags"`
			Info struct {
				Attack int `json:"attack"`
				Magic  int `json:"magic"`
			} `json:"info"`
		} `json:"data"`
	}
	if err := json.Unmarshal(f["champion"], &cj); err != nil {
		return nil, err
	}
	rows := traitRows()
	for _, c := range cj.Data {
		id, _ := strconv.Atoi(c.Key)
		k := strings.ToLower(c.ID)
		ch := &Champ{Key: k, Alias: c.ID, ID: id, Name: c.Name}
		if r, ok := rows[k]; ok {
			ch.Pos, ch.Dmg, ch.Traits = r.pos, r.dmg, r.traits
		} else { // campeão novo: deduz pelas classes oficiais
			ch.Dmg = "P"
			if c.Info.Magic > c.Info.Attack {
				ch.Dmg = "M"
			}
			for _, t := range c.Tags {
				switch t {
				case "Marksman":
					ch.Pos += "B"
					ch.Traits += "hi"
				case "Support":
					ch.Pos += "S"
					ch.Traits += "p"
				case "Mage":
					ch.Pos += "M"
				case "Assassin":
					ch.Pos += "MJ"
					ch.Traits += "d"
				case "Tank":
					ch.Pos += "TJ"
					ch.Traits += "t"
				case "Fighter":
					ch.Pos += "TJ"
				}
			}
		}
		s.Champs[k] = ch
		s.ByID[id] = ch
	}
	var ij struct {
		Data map[string]struct {
			Name string `json:"name"`
			Gold struct {
				Total int  `json:"total"`
				Buy   bool `json:"purchasable"`
			} `json:"gold"`
			Into []string        `json:"into"`
			Tags []string        `json:"tags"`
			Maps map[string]bool `json:"maps"`
		} `json:"data"`
	}
	if err := json.Unmarshal(f["item"], &ij); err != nil {
		return nil, err
	}
	html := regexp.MustCompile(`<[^>]*>`)
	for k, it := range ij.Data {
		id, _ := strconv.Atoi(k)
		x := &Item{ID: id, Name: html.ReplaceAllString(it.Name, ""), Gold: it.Gold.Total, tags: it.Tags}
		cons := false
		for _, t := range it.Tags {
			x.Boots = x.Boots || t == "Boots"
			cons = cons || t == "Consumable" || t == "Trinket"
		}
		x.Boots = x.Boots && it.Gold.Total >= 800
		x.Boots = x.Boots && baseItem[id] == 0
		x.Final = baseItem[id] == 0 && it.Gold.Buy && !x.Boots && !cons && len(it.Into) == 0 && it.Gold.Total >= 2000 && it.Maps["11"]
		s.Items[id] = x
	}
	var rj []struct {
		Rune
		Slots []struct {
			Runes []Rune `json:"runes"`
		} `json:"slots"`
	}
	if err := json.Unmarshal(f["runesReforged"], &rj); err != nil {
		return nil, err
	}
	for _, r := range rj {
		st := RuneStyle{Rune: r.Rune}
		for _, sl := range r.Slots {
			st.Slots = append(st.Slots, sl.Runes)
		}
		s.Runes = append(s.Runes, st)
	}
	if len(s.Champs) == 0 || len(s.Items) == 0 {
		return nil, errors.New("dados do patch incompletos")
	}
	return s, nil
}

func (s *Static) list() []*Champ {
	out := make([]*Champ, 0, len(s.Champs))
	for _, c := range s.Champs {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s *Static) name(k string) string {
	if c := s.Champs[k]; c != nil {
		return c.Name
	}
	return k
}

// base troca itens que evoluem durante a partida pelo que se compra na loja.
var baseItem = map[int]int{3042: 3004, 3040: 3003, 3121: 3119, 3013: 3010,
	3168: 3008, 3170: 3009, 3171: 3158, 3172: 3006, 3173: 3111, 3174: 3047, 3175: 3020, 3176: 3010}

func shopItem(id int) int {
	if b := baseItem[id]; b != 0 {
		return b
	}
	return id
}
