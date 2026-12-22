package main

import (
	"encoding/json"
	"os"
	"path/filepath"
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
	if d := os.Getenv("ULTIMOPICK_DIR"); d != "" {
		return d
	}
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "UltimoPick")
}

func main() {
	waitArg()
	if alreadyOpen() { // antes de tudo: dois ao mesmo tempo gravariam por cima um do outro
		return
	}
	a := newApp(dataDir())
	url, err := a.serve()
	if err != nil {
		alert("Não consegui abrir o Último Pick: " + err.Error())
		os.Exit(1)
	}
	if testBase != "" || updateBase != "" {
		os.WriteFile(filepath.Join(dataDir(), "url"), []byte(url), 0o600)
	}
	a.start()
	go a.upd.loop()
	window(url, dataDir())
	a.save()
}
