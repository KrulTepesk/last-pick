package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Atualização pelo GitHub, no mesmo esquema do IdleBox: o versao.json da raiz do
// repositório diz qual é a versão nova, de onde baixar e o SHA-256 dela. O app baixa,
// confere, troca o próprio .exe e reabre.

const (
	repo        = "KrulTepesk/last-pick"
	releasesURL = "https://github.com/" + repo + "/releases/latest"
	exeLimit    = 200 << 20
)

// updateBase troca o endereço só nos testes automáticos (-ldflags -X).
var updateBase = ""

//go:embed changelog.json
var changelogJSON []byte

type Manifest struct {
	Version string `json:"versao"`
	Title   string `json:"titulo"`
	Items   []struct {
		Kind string `json:"tipo"`
		Text string `json:"texto"`
	} `json:"itens"`
	Windows struct {
		URL    string `json:"url"`
		SHA256 string `json:"sha256"`
	} `json:"windows"`
}

type Updater struct {
	told    bool
	mu      sync.Mutex
	new     *Manifest // versão mais nova que a atual, quando existe
	checked time.Time
	ok      bool // a última consulta deu certo
	err     string
	busy    bool
	pct     int
}

func verNum(v string) (n [3]int) {
	for i, p := range strings.SplitN(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".", 3) {
		d := 0
		for d < len(p) && p[d] >= '0' && p[d] <= '9' {
			d++
		}
		n[i], _ = strconv.Atoi(p[:d])
	}
	return
}

func newer(a, b string) bool {
	x, y := verNum(a), verNum(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

var updHC = &http.Client{Timeout: 30 * time.Second}

func getJSON(url, accept string) (*Manifest, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "LastPick")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	res, err := updHC.Do(req)
	if err != nil {
		return nil, errors.New("sem conexão com o GitHub")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("o GitHub respondeu %d", res.StatusCode)
	}
	var m Manifest
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&m); err != nil || m.Version == "" {
		return nil, errors.New("o aviso de versão do GitHub veio incompleto")
	}
	return &m, nil
}

func fetchManifest() (*Manifest, error) {
	if updateBase != "" {
		return getJSON(updateBase+"/versao.json", "")
	}
	// a API atualiza em até 1 minuto; o endereço direto guarda cópia por uns 5 e fica de reserva
	if m, err := getJSON("https://api.github.com/repos/"+repo+"/contents/versao.json?ref=main", "application/vnd.github.raw"); err == nil {
		return m, nil
	}
	return getJSON("https://raw.githubusercontent.com/"+repo+"/main/versao.json", "")
}

func (u *Updater) check() {
	m, err := fetchManifest()
	u.mu.Lock()
	defer u.mu.Unlock()
	u.checked, u.ok = time.Now(), err == nil
	if err != nil {
		u.err = err.Error()
		return
	}
	u.err = ""
	defer func() { u.told = true }() // ao abrir, a própria janela já mostra a novidade
	fresh := u.new == nil || u.new.Version != m.Version
	u.new = nil
	if newer(m.Version, appVersion) {
		u.new = m
		if fresh {
			flashWindow()
			if u.told && !watching() {
				balloon("Last Pick "+m.Version+" disponível", "Clique para abrir e atualizar.", "")
			}
		}
	}
}

// loop confere ao abrir e depois a cada hora. Sem conexão, tenta de novo logo em
// seguida e vai espaçando.
func (u *Updater) loop() {
	go cleanupOld()
	retry := 15 * time.Second
	for {
		u.check()
		u.mu.Lock()
		failed := !u.ok
		u.mu.Unlock()
		if failed {
			time.Sleep(retry)
			retry = min(2*retry, time.Hour)
			continue
		}
		retry = 15 * time.Second
		time.Sleep(time.Hour)
	}
}

func (u *Updater) state() map[string]any {
	u.mu.Lock()
	defer u.mu.Unlock()
	s := map[string]any{"error": u.err, "busy": u.busy, "pct": u.pct, "checked": int64(0), "new": nil}
	if !u.checked.IsZero() {
		s["checked"] = u.checked.UnixMilli()
	}
	if u.new != nil {
		s["new"] = map[string]any{"version": u.new.Version, "title": u.new.Title, "items": u.new.Items}
	}
	return s
}

func allowedPrefix() string {
	if updateBase != "" {
		return updateBase + "/"
	}
	return "https://github.com/" + repo + "/releases/download/"
}

// oldPrefix é o endereço de quando o projeto se chamava ultimo-pick. O versao.json ainda
// usa esse endereço, que o GitHub encaminha, porque a 0.4.0 só aceita ele.
const oldPrefix = "https://github.com/KrulTepesk/ultimo-pick/releases/download/"

func (u *Updater) download(m *Manifest) ([]byte, error) {
	if !strings.HasPrefix(m.Windows.URL, allowedPrefix()) && (updateBase != "" || !strings.HasPrefix(m.Windows.URL, oldPrefix)) || strings.Contains(m.Windows.URL, "..") {
		return nil, errors.New("o endereço da atualização não é do repositório oficial")
	}
	hc := &http.Client{Timeout: 15 * time.Minute}
	res, err := hc.Get(m.Windows.URL)
	if err != nil {
		return nil, errors.New("o download falhou. Confira a internet e tente de novo")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.ContentLength > exeLimit {
		return nil, fmt.Errorf("o download falhou (o GitHub respondeu %d)", res.StatusCode)
	}
	var buf bytes.Buffer
	part := make([]byte, 128<<10)
	for {
		n, err := res.Body.Read(part)
		buf.Write(part[:n])
		if buf.Len() > exeLimit {
			return nil, errors.New("o arquivo da atualização é grande demais")
		}
		if res.ContentLength > 0 {
			u.mu.Lock()
			u.pct = int(int64(buf.Len()) * 100 / res.ContentLength)
			u.mu.Unlock()
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("o download foi interrompido. Tente de novo")
		}
	}
	h := sha256.Sum256(buf.Bytes())
	if !strings.EqualFold(hex.EncodeToString(h[:]), strings.TrimSpace(m.Windows.SHA256)) {
		return nil, errors.New("o arquivo baixado não confere com o publicado, então não foi instalado. Tente mais tarde")
	}
	return buf.Bytes(), nil
}

func sibling(exe, tag string) string {
	return strings.TrimSuffix(exe, filepath.Ext(exe)) + "." + tag + filepath.Ext(exe)
}

// swapExe põe o arquivo novo no lugar do atual. O Windows deixa renomear um programa
// aberto, então o atual vira ".antigo"; se algo falhar, ele volta.
func swapExe(exe string, b []byte) error {
	fresh, old := sibling(exe, "novo"), sibling(exe, "antigo")
	if err := os.WriteFile(fresh, b, 0o755); err != nil {
		return errors.New("não consegui gravar na pasta do app. Mova o LastPick.exe para uma pasta sua, como Documentos, e tente de novo")
	}
	time.Sleep(antivirusWait) // dá tempo de o antivírus olhar o arquivo
	if fi, err := os.Stat(fresh); err != nil || fi.Size() != int64(len(b)) {
		os.Remove(fresh)
		return errors.New("o antivírus apagou o arquivo baixado. Baixe a versão nova pela página do GitHub")
	}
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(fresh)
		return errors.New("o Windows não deixou trocar o arquivo do app. Baixe a versão nova pela página do GitHub")
	}
	if err := os.Rename(fresh, exe); err != nil {
		os.Rename(old, exe)
		os.Remove(fresh)
		return errors.New("não consegui trocar o arquivo do app. A versão atual continua funcionando")
	}
	return nil
}

var antivirusWait = 2500 * time.Millisecond

// install baixa, troca e reabre. Devolve erro com o app atual intacto.
func (a *App) install() error {
	u := &a.upd
	u.mu.Lock()
	m := u.new
	if m == nil || u.busy {
		u.mu.Unlock()
		return errors.New("nenhuma atualização para instalar")
	}
	u.busy, u.pct = true, 0
	u.mu.Unlock()
	err := func() error {
		b, err := u.download(m)
		if err != nil {
			return err
		}
		exe, err := os.Executable()
		if err != nil {
			return errors.New("não achei o arquivo do app")
		}
		if exe, err = filepath.EvalSymlinks(exe); err != nil {
			return errors.New("não achei o arquivo do app")
		}
		if err := swapExe(exe, b); err != nil {
			return err
		}
		a.save()
		// o novo espera este fechar antes de abrir
		if err := exec.Command(exe, "--espera", strconv.Itoa(os.Getpid())).Start(); err != nil {
			os.Remove(exe)
			os.Rename(sibling(exe, "antigo"), exe)
			return errors.New("a versão nova não abriu, então mantive a atual")
		}
		return nil
	}()
	u.mu.Lock()
	u.busy = false
	if err != nil {
		u.err = err.Error()
	}
	u.mu.Unlock()
	if err == nil {
		go func() {
			time.Sleep(600 * time.Millisecond) // deixa a janela receber a resposta
			removeTray()
			os.Exit(0)
		}()
	}
	return err
}

// cleanupOld apaga o que sobrou da última troca.
func cleanupOld() {
	if exe, err := os.Executable(); err == nil {
		os.Remove(sibling(exe, "novo"))
		for range 10 {
			if err := os.Remove(sibling(exe, "antigo")); err == nil || os.IsNotExist(err) {
				return
			}
			time.Sleep(time.Second)
		}
	}
}

func waitArg() {
	if len(os.Args) == 3 && os.Args[1] == "--espera" {
		if pid, err := strconv.Atoi(os.Args[2]); err == nil && pid > 0 {
			waitPid(pid)
		}
	}
}
