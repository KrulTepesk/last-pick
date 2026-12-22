package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// appVersion vem da publicação (-ldflags -X) ou, sem ela, do topo do changelog.json.
var appVersion = ""

func init() {
	var v []struct{ Versao string }
	if appVersion == "" && json.Unmarshal(changelogJSON, &v) == nil && len(v) > 0 {
		appVersion = v[0].Versao
	}
}

func dataDir() string {
	if d := os.Getenv("LASTPICK_DIR"); d != "" {
		return d
	}
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return moveOld(filepath.Join(d, "UltimoPick"), filepath.Join(d, "LastPick"))
}

// moveOld traz os dados de quando o app se chamava Último Pick. Se o Windows não
// deixar mover agora, continua usando a pasta antiga e tenta na próxima vez.
func moveOld(old, dir string) string {
	if _, err := os.Stat(dir); err == nil {
		return dir
	}
	if _, err := os.Stat(old); err != nil {
		return dir
	}
	for range 10 {
		if os.Rename(old, dir) == nil {
			return dir
		}
		time.Sleep(300 * time.Millisecond)
	}
	return old
}

// startHidden diz se o Windows abriu o app ao ligar: ele começa só na bandeja.
func startHidden() bool { return slices.Contains(os.Args[1:], "--bandeja") }

func main() {
	waitArg()
	if alreadyOpen() { // antes de tudo: dois ao mesmo tempo gravariam por cima um do outro
		return
	}
	dir := dataDir()
	a := newApp(dir)
	url, err := a.serve()
	if err != nil {
		alert("Não consegui abrir o Last Pick: " + err.Error())
		os.Exit(1)
	}
	if testBase != "" || updateBase != "" {
		os.WriteFile(filepath.Join(dir, "url"), []byte(url), 0o600)
	}
	a.start()
	noteVersion()
	go a.upd.loop()
	window(url, dir, a)
	a.save()
}
