package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var realV *Vision

func realVision(t *testing.T) *Vision {
	if realV != nil {
		return realV
	}
	if os.Getenv("LASTPICK_ARTE") == "" {
		t.Skip("defina LASTPICK_ARTE com as artes baixadas")
	}
	art, ic := map[string][]byte{}, map[string][]byte{}
	for k, r := range traitRows() {
		if b, err := os.ReadFile(filepath.Join(os.Getenv("LASTPICK_ARTE"), "centered", r.alias+"_0.jpg")); err == nil {
			art[k] = b
			ic[k], _ = os.ReadFile(filepath.Join(os.Getenv("LASTPICK_ARTE"), "icones", r.alias+".png"))
		}
	}
	if len(art) == 0 {
		t.Skip("sem artes reais")
	}
	t0 := time.Now()
	realV = newVision(art, ic)
	t.Log("preparo", time.Since(t0), len(realV.t))
	return realV
}

func TestReference(t *testing.T) {
	v := realVision(t)
	fs, _ := filepath.Glob(filepath.Join(os.Getenv("LASTPICK_ARTE"), "referencia.*"))
	if len(fs) == 0 {
		t.Skip()
	}
	b, _ := os.ReadFile(fs[0])
	t0 := time.Now()
	r, err := v.analyze(b)
	t.Log(time.Since(t0), err, r.Client, r.Allies, r.Foes, r.Bans, r.scores)
}

func TestSynthetic(t *testing.T) {
	v := realVision(t)
	fs, _ := filepath.Glob(filepath.Join(os.Getenv("LASTPICK_ARTE"), "telas", "*.json"))
	okP, tot, wrong, bans, btot, fails := 0, 0, 0, 0, 0, 0
	var worst time.Duration
	for _, f := range fs {
		var w struct {
			Allies, Foes, Bans []string
			W                  int
			Full               bool
		}
		j, _ := os.ReadFile(f)
		json.Unmarshal(j, &w)
		b, _ := os.ReadFile(strings.TrimSuffix(f, ".json") + ".png")
		t0 := time.Now()
		r, err := v.analyze(b)
		worst = max(worst, time.Since(t0))
		if err != nil {
			fails++
			t.Log(f, err)
			tot += 10
			continue
		}
		g := 0
		for i := range 5 {
			for _, p := range [][2]string{{w.Allies[i], r.Allies[i]}, {w.Foes[i], r.Foes[i]}} {
				tot++
				if p[0] == p[1] {
					okP++
					g++
				} else if p[1] != "" {
					wrong++
					t.Log(f, "queria", p[0], "leu", p[1])
				}
			}
		}
		if g < 10 {
			t.Log(filepath.Base(f), g, r.Client, w.W, w.Full, w.Allies, r.Allies, w.Foes, r.Foes)
		}
		btot += len(w.Bans)
		for _, x := range r.Bans {
			if slices.Contains(w.Bans, x) {
				bans++
			} else {
				t.Log(f, "ban errado", x)
			}
		}
	}
	t.Logf("retratos %d/%d, errados %d, bans %d/%d, falhas %d, pior tempo %v", okP, tot, wrong, bans, btot, fails, worst)
}

func TestSmaller(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	for i := range im.Pix {
		im.Pix[i] = 200
	}
	var b bytes.Buffer
	png.Encode(&b, im)
	s, err := smaller(b.Bytes(), 480)
	if err != nil {
		t.Fatal(err)
	}
	o, _, err := image.Decode(bytes.NewReader(s))
	if err != nil || o.Bounds().Dx() != 480 || o.Bounds().Dy() != 270 {
		t.Fatal(err, o.Bounds())
	}
	if r, _, _, _ := o.At(479, 269).RGBA(); r>>8 < 196 || r>>8 > 204 {
		t.Fatal("cor mudou", r>>8)
	}
}
