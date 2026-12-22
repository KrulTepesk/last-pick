package main

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"runtime"
	"sort"
	"sync"
)

// Leitura de um print que o próprio jogador tirou da seleção de campeões.
// Só recebe a imagem colada na janela: não captura a tela nem olha o cliente.

// Medidas da tela de seleção, em fração da largura do cliente.
const (
	allyX   = 0.0664
	foeX    = 0.9614
	rowY    = 0.1050
	rowStep = 0.0634
	portD   = 0.0440
	banY    = 0.0350
	banStep = 0.03125
	banA    = 0.0236
	banF    = 0.8507
	banD    = 0.0205
)

// integral guarda somas por canal para tirar a média de qualquer bloco na hora.
type integral struct {
	w, h int
	s    [3][]float64
}

func newIntegral(im *image.RGBA) *integral {
	b := im.Bounds()
	g := &integral{w: b.Dx(), h: b.Dy()}
	st := g.w + 1
	for c := range g.s {
		g.s[c] = make([]float64, st*(g.h+1))
	}
	for y := 0; y < g.h; y++ {
		row := im.Pix[y*im.Stride:]
		var acc [3]float64
		for x := 0; x < g.w; x++ {
			for c := 0; c < 3; c++ {
				acc[c] += float64(row[x*4+c])
				g.s[c][(y+1)*st+x+1] = g.s[c][y*st+x+1] + acc[c]
			}
		}
	}
	return g
}

func (g *integral) mean(c, x0, y0, x1, y1 int) float64 {
	st := g.w + 1
	s := g.s[c]
	return (s[y1*st+x1] - s[y0*st+x1] - s[y1*st+x0] + s[y0*st+x0]) / float64((x1-x0)*(y1-y0))
}

type cells [][2]float64

// gridCells são os centros dos blocos, só dentro do círculo quando round.
func gridCells(n int, round bool) cells {
	var out cells
	for j := 0; j < n; j++ {
		for i := 0; i < n; i++ {
			x, y := (float64(i)+.5)/float64(n)-.5, (float64(j)+.5)/float64(n)-.5
			if !round || math.Hypot(x, y) < .45 {
				out = append(out, [2]float64{x, y})
			}
		}
	}
	return out
}

// desc descreve um quadrado de lado d centrado em (cx, cy): cor média de cada
// bloco, sem o brilho geral. Devolve false se sair da imagem ou for liso.
func (g *integral) desc(out []float32, cs cells, n int, cx, cy, d float64) bool {
	half := d / float64(n) / 2
	k := len(cs)
	var tot float64
	for c := 0; c < 3; c++ {
		var m float64
		for i, p := range cs {
			x0, y0 := int(cx+p[0]*d-half), int(cy+p[1]*d-half)
			x1, y1 := int(cx+p[0]*d+half+.5), int(cy+p[1]*d+half+.5)
			if x0 < 0 || y0 < 0 || x1 > g.w || y1 > g.h {
				return false
			}
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if y1 <= y0 {
				y1 = y0 + 1
			}
			if x1 > g.w || y1 > g.h {
				return false
			}
			v := g.mean(c, x0, y0, x1, y1)
			out[c*k+i] = float32(v)
			m += v
		}
		m /= float64(k)
		for i := range cs {
			v := out[c*k+i] - float32(m)
			out[c*k+i] = v
			tot += float64(v) * float64(v)
		}
	}
	if tot/float64(3*k) < 30 {
		return false
	}
	inv := float32(1 / math.Sqrt(tot))
	for i := range out[:3*k] {
		out[i] *= inv
	}
	return true
}

func dot(a, b []float32) (s float32) {
	b = b[:len(a)]
	i := 0
	var s0, s1, s2, s3 float32
	for ; i+4 <= len(a); i += 4 {
		s0 += a[i] * b[i]
		s1 += a[i+1] * b[i+1]
		s2 += a[i+2] * b[i+2]
		s3 += a[i+3] * b[i+3]
	}
	for ; i < len(a); i++ {
		s0 += a[i] * b[i]
	}
	return s0 + s1 + s2 + s3
}

type tmpl struct {
	champ                string
	fine, square, coarse [][]float32 // um por recorte
}

const (
	nFine   = 12
	nCoarse = 6
)

var (
	csFine   = gridCells(nFine, true)
	csSquare = gridCells(nFine, false)
	csCoarse = gridCells(nCoarse, true)
	// o retrato é um recorte da arte centralizada: rosto no meio, zoom variável
	zooms   = []float64{.35, .39, .43, .47, .515, .56}
	centers = []float64{.285, .305, .325, .345}
)

type Vision struct{ t []tmpl }

func toRGBA(im image.Image) *image.RGBA {
	r := image.NewRGBA(image.Rect(0, 0, im.Bounds().Dx(), im.Bounds().Dy()))
	draw.Draw(r, r.Bounds(), im, im.Bounds().Min, draw.Src)
	return r
}

// newVision prepara as referências: art são as artes centralizadas (retratos) e
// icons os ícones quadrados (banimentos).
func newVision(art, icons map[string][]byte) *Vision {
	keys := []string{}
	for k := range art {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	v := &Vision{t: make([]tmpl, len(keys))}
	sem := make(chan bool, max(1, runtime.NumCPU()/2))
	var wg sync.WaitGroup
	for i, k := range keys {
		wg.Add(1)
		sem <- true
		go func() {
			defer func() { <-sem; wg.Done() }()
			t := tmpl{champ: k}
			if im, _, err := image.Decode(bytes.NewReader(art[k])); err == nil {
				g := newIntegral(toRGBA(im))
				w, h := float64(g.w), float64(g.h)
				for zi, z := range zooms {
					for ci, c := range centers {
						f := make([]float32, 3*len(csFine))
						if g.desc(f, csFine, nFine, w/2, h*c, h*z) {
							t.fine = append(t.fine, f)
						}
						if zi%2 == 1 && ci%2 == 1 {
							q := make([]float32, 3*len(csCoarse))
							if g.desc(q, csCoarse, nCoarse, w/2, h*c, h*z) {
								t.coarse = append(t.coarse, q)
							}
						}
					}
				}
			}
			if im, _, err := image.Decode(bytes.NewReader(icons[k])); err == nil {
				g := newIntegral(toRGBA(im))
				s := float64(g.w)
				for _, z := range []float64{.84, .92} {
					q := make([]float32, 3*len(csSquare))
					if g.desc(q, csSquare, nFine, s/2, s/2, s*z) {
						t.square = append(t.square, q)
					}
				}
			}
			v.t[i] = t
		}()
	}
	wg.Wait()
	return v
}

type hit struct {
	champ         string
	score, second float32
	x, y          float64
}

// slot procura o melhor campeão em volta de um ponto esperado.
func (v *Vision) slot(g *integral, cx, cy, d, reach float64, square bool) hit {
	cs := csFine
	if square {
		cs = csSquare
	}
	buf := make([]float32, 3*len(cs))
	best := make([]float32, len(v.t))
	bi := -1
	var h hit
	ks := []float64{1}
	if square {
		ks = []float64{.94, 1.04}
	}
	try := func(x, y float64) {
		for _, k := range ks {
			if !g.desc(buf, cs, nFine, x, y, d*k) {
				continue
			}
			for i := range v.t {
				ts := v.t[i].fine
				if square {
					ts = v.t[i].square
				}
				for _, t := range ts {
					if s := dot(buf, t); s > best[i] {
						best[i] = s
						if s > h.score {
							bi = i
							h.champ, h.score, h.x, h.y = v.t[i].champ, s, x, y
						}
					}
				}
			}
		}
	}
	// primeiro uma varredura larga, depois o ajuste fino em volta do melhor ponto
	step := math.Max(1, d*.1)
	for dy := -reach; dy <= reach+.01; dy += step {
		for dx := -reach; dx <= reach+.01; dx += step {
			try(cx+dx, cy+dy)
		}
	}
	bx, by := h.x, h.y
	if bi >= 0 && h.score > .6 {
		for _, o := range [][2]float64{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {1, 1}, {-1, 1}, {1, -1}} {
			try(bx+o[0]*step/2, by+o[1]*step/2)
		}
	}
	for i, s := range best {
		if i != bi && s > h.second {
			h.second = s
		}
	}
	return h
}

func (h hit) ok() bool { return h.score >= .78 && h.score-h.second >= .06 }

type Client struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
}

type PrintRes struct {
	Client Client   `json:"client"`
	Allies []string `json:"allies"` // de cima para baixo, "" quando vazio
	Foes   []string `json:"foes"`
	Bans   []string `json:"bans"`
	scores []float32
	hits   []hit
}

// adjust acerta a janela pelo desvio médio dos retratos reconhecidos.
func (v *Vision) adjust(g *integral, c Client) Client {
	r, _ := v.read(g, c)
	var ax, fx, dy, na, nf float64
	for i, h := range r.hits[:10] {
		if !h.ok() {
			continue
		}
		dy += h.y - (c.Y + (rowY+float64(i%5)*rowStep)*c.W)
		if i < 5 {
			ax += h.x - (c.X + allyX*c.W)
			na++
		} else {
			fx += h.x - (c.X + foeX*c.W)
			nf++
		}
	}
	if na+nf == 0 {
		return c
	}
	c.Y += dy / (na + nf)
	if na >= 2 && nf >= 2 {
		w := c.W + (fx/nf-ax/na)/(foeX-allyX)
		c.X += ax/na - allyX*(w-c.W)
		c.W = w
	} else {
		c.X += (ax + fx) / (na + nf)
	}
	return c
}

func (v *Vision) read(g *integral, c Client) (r PrintRes, n int) {
	r.Client = c
	type job struct {
		x, y, d, reach float64
		sq             bool
	}
	var js []job
	for _, x := range []float64{allyX, foeX} {
		for i := 0; i < 5; i++ {
			js = append(js, job{c.X + x*c.W, c.Y + (rowY+float64(i)*rowStep)*c.W, portD * c.W, .009 * c.W, false})
		}
	}
	for _, x := range []float64{banA, banF} {
		for i := 0; i < 5; i++ {
			js = append(js, job{c.X + (x+float64(i)*banStep)*c.W, c.Y + banY*c.W, banD * c.W, .004 * c.W, true})
		}
	}
	hs := make([]hit, len(js))
	r.hits = hs
	var wg sync.WaitGroup
	for i, j := range js {
		wg.Add(1)
		go func() {
			defer wg.Done()
			hs[i] = v.slot(g, j.x, j.y, j.d, j.reach, j.sq)
		}()
	}
	wg.Wait()
	seen := map[string]bool{}
	for i, h := range hs {
		k := ""
		r.scores = append(r.scores, h.score)
		if (h.ok() || i >= 10 && h.score >= .72 && h.score-h.second >= .08) && !seen[h.champ] {
			k = h.champ
			seen[k] = true
		}
		switch {
		case i < 5:
			r.Allies = append(r.Allies, k)
		case i < 10:
			r.Foes = append(r.Foes, k)
		case k != "":
			r.Bans = append(r.Bans, k)
		}
		if i < 10 && k != "" {
			n++
		}
	}
	return
}

// locate acha a janela do cliente dentro de um print da tela inteira.
func (v *Vision) locate(g *integral, shrink float64) (Client, bool) {
	type cand struct {
		c Client
		s float64
	}
	var ws []float64
	// tamanhos que o cliente oferece, com e sem a escala do Windows
	for _, w := range []float64{1024, 1280, 1600, 1920, 1152, 1408, 1440, 1536, 2000} {
		if w <= float64(g.w)*1.02 {
			ws = append(ws, w/shrink)
		}
	}
	outs := make([][]cand, len(ws))
	sem := make(chan bool, runtime.NumCPU())
	var wg sync.WaitGroup
	for wi, w := range ws {
		wg.Add(1)
		sem <- true
		go func() {
			defer func() { <-sem; wg.Done() }()
			step := w * .008
			nx, ny := int(float64(g.w)/step), int(float64(g.h)/step)
			m := make([]float32, nx*ny)
			buf := make([]float32, 3*len(csCoarse))
			for y := 0; y < ny; y++ {
				for x := 0; x < nx; x++ {
					if !g.desc(buf, csCoarse, nCoarse, float64(x)*step, float64(y)*step, portD*w) {
						continue
					}
					var b float32
					for i := range v.t {
						for _, t := range v.t[i].coarse {
							if s := dot(buf, t); s > b {
								b = s
							}
						}
					}
					m[y*nx+x] = b
				}
			}
			at := func(x, y float64) float64 {
				xi, yi := int(x/step+.5), int(y/step+.5)
				b := float32(0)
				for j := yi - 1; j <= yi+1; j++ {
					for i := xi - 1; i <= xi+1; i++ {
						if i >= 0 && j >= 0 && i < nx && j < ny && m[j*nx+i] > b {
							b = m[j*nx+i]
						}
					}
				}
				return math.Max(0, float64(b)-.72)
			}
			var all []cand
			for y := -.03 * w; y+.5*w <= float64(g.h)+.06*w; y += step {
				for x := -.03 * w; x+w <= float64(g.w)+.03*w; x += step {
					s := 0.0
					for i := 0; i < 5; i++ {
						yy := y + (rowY+float64(i)*rowStep)*w
						s += at(x+allyX*w, yy) + at(x+foeX*w, yy)
					}
					if s > .1 {
						all = append(all, cand{Client{x, y, w}, s})
					}
				}
			}
			sort.Slice(all, func(i, j int) bool { return all[i].s > all[j].s })
			for _, c := range all {
				far := true
				for _, o := range outs[wi] {
					far = far && (math.Abs(o.c.X-c.c.X) > 3*step || math.Abs(o.c.Y-c.c.Y) > 3*step)
				}
				if far {
					if outs[wi] = append(outs[wi], c); len(outs[wi]) == 5 {
						break
					}
				}
			}
		}()
	}
	wg.Wait()
	var out []cand
	for _, o := range outs {
		out = append(out, o...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].s > out[j].s })
	var bs float64
	var bc Client
	bn := 0
	for i := 0; i < len(out) && i < 24; i++ {
		r, _ := v.read(g, out[i].c)
		if s, n := r.weight(); s > bs {
			bs, bn, bc = s, n, out[i].c
		}
		if bn >= 14 {
			break
		}
	}
	if bn == 0 {
		return bc, false
	}
	// parte do retrato mais certo e testa em que linha, lado e tamanho ele se encaixa
	r, _ := v.read(g, bc)
	var a hit
	for _, h := range r.hits[:10] {
		if h.ok() && h.score-h.second > a.score-a.second {
			a = h
		}
	}
	for _, w := range ws {
		for _, col := range []float64{allyX, foeX} {
			for row := 0; row < 5 && bn < 14 && a.champ != ""; row++ {
				c := Client{a.x - col*w, a.y - (rowY+float64(row)*rowStep)*w, w}
				if c.X < -.03*w || c.Y < -.03*w || c.X+w > float64(g.w)+.03*w || c.Y+.5*w > float64(g.h)+.06*w {
					continue
				}
				r, _ := v.read(g, c)
				if s, n := r.weight(); s > bs {
					bs, bn, bc = s, n, c
				}
			}
		}
	}
	return bc, bn >= 2
}

// weight mede o quanto uma posição da janela explica o print: retratos e banimentos.
func (r PrintRes) weight() (s float64, n int) {
	for i, h := range r.hits {
		if h.ok() || i >= 10 && h.score >= .75 && h.score-h.second >= .08 {
			s += float64(h.score-h.second) + .3
			n++
		}
	}
	return
}

var errPrint = errors.New("não reconheci a seleção de campeões. Clique na janela do LoL, aperte Alt+PrtSc e cole aqui, depois que alguém já tiver escolhido")

func (v *Vision) analyze(b []byte) (PrintRes, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width < 600 || cfg.Height < 300 || cfg.Width*cfg.Height > 40_000_000 {
		return PrintRes{}, errors.New("essa imagem é pequena demais ou não é um print")
	}
	im, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return PrintRes{}, errors.New("não consegui abrir essa imagem")
	}
	rgba := toRGBA(im)
	k := 1
	for rgba.Bounds().Dx()/k > 2100 {
		k++
	}
	if k > 1 {
		rgba = shrinkBy(rgba, k)
	}
	g := newIntegral(rgba)
	var best PrintRes
	n := 0
	total := 0
	if a := float64(g.w) / float64(g.h); a > 1.73 && a < 1.83 {
		best, n = v.read(g, Client{0, 0, float64(g.w)})
		_, total = best.weight()
	}
	if total < 6 {
		if c, ok := v.locate(g, float64(k)); ok {
			r, m := v.read(g, v.adjust(g, c))
			// dentro da tela inteira só vale com bastante evidência; melhor avisar que chutar
			if _, t := r.weight(); t >= 7 && t > total {
				best, n, total = r, m, t
			}
		}
	}
	if n < 1 || total < 6 {
		return PrintRes{}, errPrint
	}
	f := float64(k)
	best.Client = Client{best.Client.X * f, best.Client.Y * f, best.Client.W * f}
	return best, nil
}

func shrinkBy(im *image.RGBA, k int) *image.RGBA {
	w, h := im.Bounds().Dx()/k, im.Bounds().Dy()/k
	o := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			for c := 0; c < 3; c++ {
				s := 0
				for j := 0; j < k; j++ {
					for i := 0; i < k; i++ {
						s += int(im.Pix[(y*k+j)*im.Stride+(x*k+i)*4+c])
					}
				}
				o.Pix[y*o.Stride+x*4+c] = uint8(s / (k * k))
			}
			o.Pix[y*o.Stride+x*4+3] = 255
		}
	}
	return o
}
