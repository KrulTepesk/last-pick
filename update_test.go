package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.10.0", "0.9.9", true}, {"v0.4.1", "0.4.0", true}, {"0.4.0", "0.4.0", false}, {"0.3.9", "0.4.0", false}, {"lixo", "0.4.0", false}} {
		if newer(c.a, c.b) != c.want {
			t.Fatal(c)
		}
	}
}

func TestChangelogHasThisVersion(t *testing.T) {
	var v []struct{ Versao string }
	if err := json.Unmarshal(changelogJSON, &v); err != nil || len(v) == 0 || appVersion != v[0].Versao || !newer(appVersion, "0.0.0") {
		t.Fatal("changelog.json inválido", err)
	}
}

func TestDownloadAndSwap(t *testing.T) {
	antivirusWait = 0
	body := []byte("programa novo")
	h := sha256.Sum256(body)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/versao.json" {
			json.NewEncoder(w).Encode(map[string]any{"versao": "9.9.9", "windows": map[string]string{"url": "http://" + r.Host + "/a.exe", "sha256": hex.EncodeToString(h[:])}})
			return
		}
		w.Write(body)
	}))
	defer srv.Close()
	updateBase = srv.URL
	defer func() { updateBase = "" }()
	u := &Updater{}
	u.check()
	if u.new == nil || u.new.Version != "9.9.9" {
		t.Fatal("não viu a versão nova", u.err)
	}
	b, err := u.download(u.new)
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), "UltimoPick.exe")
	os.WriteFile(exe, []byte("programa atual"), 0o755)
	if err := swapExe(exe, b); err != nil {
		t.Fatal(err)
	}
	now, _ := os.ReadFile(exe)
	old, _ := os.ReadFile(sibling(exe, "antigo"))
	if string(now) != "programa novo" || string(old) != "programa atual" {
		t.Fatal(string(now), string(old))
	}
	bad := *u.new
	bad.Windows.SHA256 = "00"
	if _, err := u.download(&bad); err == nil {
		t.Fatal("aceitou arquivo adulterado")
	}
	bad = *u.new
	bad.Windows.URL = "https://exemplo.com/a.exe"
	if _, err := u.download(&bad); err == nil {
		t.Fatal("aceitou endereço de fora do repositório")
	}
}
