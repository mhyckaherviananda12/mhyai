package engine

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
)

// Menyusun tulisan, garis, dan gambar di halaman PDF menjadi paragraf dan tabel.

type pwLine struct {
	loose     float64 // celah antarhuruf yang direnggangkan
	marks     []pdfMark
	x0, x1, y float64
	size      float64
	colon     int     // letak titik dua yang sejajar dengan tetangganya, nol bila tidak ada
	label     string  // nomor atau tanda butir di depannya
	textX     float64 // letak tulisan sesudah nomornya
	first     float64 // lebar kata pertama
	bold      bool
	leader    bool
	page      int
	number    int // nomor halaman di baris ini, nol bila tidak ada
	numberAt  int
}

type pwSpan struct {
	text   string // \t berarti tab
	font   string
	bold   bool
	italic bool
	under  bool
	size   float64
	color  [3]int
	back   ink
	raise  int
	field  string
}

type pwTab struct {
	at     float64
	kind   string
	leader bool
}

type pwPic struct {
	box    pdfBox
	page   int
	float  bool
	wrap   float64 // jarak tulisan yang mengelilinginya
	dx, dy float64
}

type pwPara struct {
	spans              []pwSpan
	lines              []pwLine
	align              string
	left, right, first float64
	before, mult       float64
	after, exact       float64
	tabs               []pwTab
	page               bool // mulai di halaman baru
	level              int  // tingkat judul, nol berarti bukan
	pics               []pwPic
	top, bottom        string   // garis di atas atau di bawahnya, berupa sifat garis Word
	shapes             []pdfBox // kotak warna di belakang tulisan, letaknya di halaman
	gap                float64
	y0, y1             float64
}

type pwCell struct {
	bar             string // garis tebal berwarna di sisi kirinya
	col, span, rows int
	lanjut          bool
	box             pdfBox
	blocks          []pwBlock
	fill            ink
	edge            [4]bool
	middle          bool
}

type pwTable struct {
	box    pdfBox
	cols   []float64
	rows   [][]*pwCell
	high   []float64
	pad    float64
	color  [3]int
	head   bool
	ledges bool // tanpa garis tegak
}

type pwBlock struct {
	para  *pwPara
	table *pwTable
}

type pwPage struct {
	*pdfPage
	box        pdfBox // tempat isinya, di dalam tepi halaman
	head, foot []pwLine
	headPics   []pdfBox
	headRule   string
	no         int
	tables     []*pwTable
	pics       []pdfBox
	lines      []pwLine
	pitch      map[float64]float64 // kelipatan spasi yang biasa untuk tiap ukuran huruf
	lost       int
}

func upOf(m pdfMark) float64 { return faceUp[m.font.face][0] * m.size }

func singleOf(face string, size float64) float64 { return (faceUp[face][0] + faceUp[face][1]) * size }

// Garis

func (p *pwPage) underline() {
	sort.SliceStable(p.marks, func(i, j int) bool { return p.marks[i].y < p.marks[j].y })
	var tall []pdfBox
	for _, r := range p.rules {
		if r.h() > r.w() && r.h() > 4 {
			tall = append(tall, r)
		}
	}
	keep := p.rules[:0:0]
	for _, r := range p.rules {
		if r.w() < 3 || r.h() > 2.5 || r.w() < r.h() {
			keep = append(keep, r)
			continue
		}
		touch := false
		for _, t := range tall {
			touch = touch || t.near(r, 2)
		}
		if touch {
			keep = append(keep, r)
			continue
		}
		from := sort.Search(len(p.marks), func(i int) bool { return p.marks[i].y >= r.y0-60 })
		x0, x1, sum := 1e9, -1e9, 0.0
		var on []int
		for i := from; i < len(p.marks) && p.marks[i].y < r.y1+1; i++ {
			m := &p.marks[i]
			if m.y > r.y1 || r.y0-m.y > 0.24*m.size || m.x+m.w/2 < r.x0 || m.x+m.w/2 > r.x1 {
				continue
			}
			on = append(on, i)
			sum += m.w
			x0, x1 = math.Min(x0, m.x), math.Max(x1, m.x+m.w)
		}
		if len(on) > 0 && sum > r.w()*0.5 && math.Abs(x0-r.x0) < 4 && math.Abs(x1-r.x1) < 4 {
			for _, i := range on {
				p.marks[i].under = true
			}
			continue
		}
		keep = append(keep, r)
	}
	p.rules = keep
}

// bullets mengganti bulatan kecil yang digambar di depan tulisan menjadi tanda butir.
func (p *pwPage) bullets() {
	p.boxes()
	var keep []pdfBox
	for _, a := range append(append([]pdfBox{}, p.art...), p.fills...) {
		if a.w() > 1.2 && a.w() < 7 && math.Abs(a.w()-a.h()) < 1.5 {
			found := false
			for _, m := range p.marks {
				if m.x > a.x1 && m.x-a.x1 < 30 && a.y1 < m.y+1 && a.y0 > m.y-m.size*0.8 {
					b := m
					b.s, b.x, b.w, b.under, b.after = "•", a.x0, a.w(), false, false
					p.marks = append(p.marks, b)
					found = true
					break
				}
			}
			if found {
				continue
			}
		}
	}
	for _, a := range p.art {
		if a.w() > 7 || a.h() > 7 {
			keep = append(keep, a)
		}
	}
	p.art = keep
}

// boxes mengganti kotak centang yang digambar menjadi tandanya.
func (p *pwPage) boxes() {
	var small []pdfBox
	var rest []pdfBox
	for _, r := range p.rules {
		if long := math.Max(r.w(), r.h()); long > 4 && long < 14 {
			small = append(small, r)
		} else {
			rest = append(rest, r)
		}
	}
	for _, g := range cluster(small, 0.8) {
		b := small[g[0]]
		for _, i := range g {
			b = b.join(small[i])
		}
		done := false
		if len(g) == 4 && math.Abs(b.w()-b.h()) < 1.5 {
			for _, m := range p.marks {
				if m.x > b.x1 && m.x-b.x1 < 30 && b.y1 < m.y+m.size*0.4 && b.y0 > m.y-m.size*1.1 {
					c := m
					c.s, c.x, c.w, c.under, c.after = "☐", b.x0, b.w(), false, false
					art := p.art[:0:0]
					for _, a := range p.art {
						if b.near(a, 0) && a.w() < 14 {
							c.s = "☑"
						} else {
							art = append(art, a)
						}
					}
					p.art = art
					p.marks = append(p.marks, c)
					done = true
					break
				}
			}
		}
		if !done {
			for _, i := range g {
				rest = append(rest, small[i])
			}
		}
	}
	p.rules = rest
}

type pwSeg struct{ at, from, to, thick float64 }

func segments(rules []pdfBox, flat bool) []pwSeg {
	var out []pwSeg
	for _, r := range rules {
		if flat && r.w() >= r.h() && r.w() > 3 {
			out = append(out, pwSeg{(r.y0 + r.y1) / 2, r.x0, r.x1, r.h()})
		}
		if !flat && r.h() > r.w() && r.h() > 3 {
			out = append(out, pwSeg{(r.x0 + r.x1) / 2, r.y0, r.y1, r.w()})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if math.Abs(out[i].at-out[j].at) > 1.2 {
			return out[i].at < out[j].at
		}
		return out[i].from < out[j].from
	})
	var join []pwSeg
	for _, s := range out {
		done := false
		for k := len(join) - 1; k >= 0 && join[k].at > s.at-1.6; k-- {
			if s.from <= join[k].to+2.5 && s.to >= join[k].from-2.5 {
				join[k].from, join[k].to, join[k].thick = math.Min(join[k].from, s.from), math.Max(join[k].to, s.to), math.Max(join[k].thick, s.thick)
				done = true
				break
			}
		}
		if !done {
			join = append(join, s)
		}
	}
	return join
}

func places(v []float64, gap float64) []float64 {
	sort.Float64s(v)
	var out []float64
	for i := 0; i < len(v); {
		j, sum := i, 0.0
		for j < len(v) && v[j]-v[i] < gap {
			sum += v[j]
			j++
		}
		out = append(out, sum/float64(j-i))
		i = j
	}
	return out
}

func (p *pwPage) take(b pdfBox) []pdfMark {
	var out []pdfMark
	for i := range p.marks {
		m := &p.marks[i]
		if !m.gone && b.has(m.x+m.w/2, m.y-m.size*0.3) {
			m.gone = true
			out = append(out, *m)
		}
	}
	return out
}

func (p *pwPage) grids() {
	// Kotak berwarna yang berisi tulisan juga membentuk tabel walaupun tidak bergaris.
	edges := append([]pdfBox{}, p.rules...)
	for i, f := range p.fills {
		if f.h() > p.h*0.5 || f.h() < 7 || f.w() < 12 || f.color == [3]int{255, 255, 255} || f.w() > p.w*0.96 {
			continue
		}
		var on []int
		for k, m := range p.marks {
			if !m.gone && f.has(m.x+m.w/2, m.y-m.size*0.3) {
				on = append(on, k)
			}
		}
		if len(on) == 0 && !p.beside(i) {
			continue
		}
		if len(on) > 0 && !p.beside(i) {
			// Stabilo di belakang beberapa kata.
			l := p.marks[on[0]]
			inside := f.h() < l.size*1.5
			wide := false
			for _, m := range p.marks {
				wide = wide || math.Abs(m.y-l.y) < 1 && (m.x+m.w < f.x0+1 && f.x0-m.x-m.w < l.size || m.x > f.x1-1 && m.x-f.x1 < l.size)
			}
			if inside && (wide || f.w() < p.w*0.4) {
				for _, k := range on {
					p.marks[k].back = ink{f.color, true}
				}
				p.fills[i].gone = true
				continue
			}
		}
		edges = append(edges, pdfBox{x0: f.x0, x1: f.x1, y0: f.y0, y1: f.y0}, pdfBox{x0: f.x0, x1: f.x1, y0: f.y1, y1: f.y1},
			pdfBox{x0: f.x0, x1: f.x0, y0: f.y0, y1: f.y1}, pdfBox{x0: f.x1, x1: f.x1, y0: f.y0, y1: f.y1})
	}
	// Baris selang-seling warna, baris putih di antaranya ikut disambung.
	var bars []pdfBox
	for _, f := range p.fills {
		if !f.gone && f.color != [3]int{255, 255, 255} && f.h() >= 7 && f.h() < 80 && f.w() > 60 && f.w() < p.w*0.96 {
			bars = append(bars, f)
		}
	}
	if len(bars) > 0 {
		for _, r := range p.rules {
			if r.w() > 60 && r.h() < 3 {
				bars = append(bars, r)
			}
		}
	}
	for _, a := range bars {
		for _, b := range bars {
			if a.h() < 7 || math.Abs(a.x0-b.x0) > 2 || math.Abs(a.x1-b.x1) > 2 {
				continue
			}
			up, low := a.y1, b.y0
			if b.y0 < a.y0 {
				up, low = b.y1, a.y0
			}
			if gap := low - up; gap > 0.5 && gap < math.Min(50, 2*a.h()+6) {
				edges = append(edges, pdfBox{x0: a.x0, x1: a.x0, y0: up - 1, y1: low + 1}, pdfBox{x0: a.x1, x1: a.x1, y0: up - 1, y1: low + 1})
			}
		}
	}
	flat, tall := segments(edges, true), segments(edges, false)
	solidH, solidV := segments(p.rules, true), segments(p.rules, false)
	n := len(flat) + len(tall)
	root := make([]int, n)
	for i := range root {
		root[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if root[i] != i {
			root[i] = find(root[i])
		}
		return root[i]
	}
	const near = 3.0
	for i, h := range flat {
		for j, v := range tall {
			if v.at >= h.from-near && v.at <= h.to+near && h.at >= v.from-near && h.at <= v.to+near {
				root[find(i)] = find(len(flat) + j)
			}
		}
	}
	groups := map[int][2][]pwSeg{}
	for i := range n {
		g := groups[find(i)]
		if i < len(flat) {
			g[0] = append(g[0], flat[i])
		} else {
			g[1] = append(g[1], tall[i-len(flat)])
		}
		groups[find(i)] = g
	}
	type frame struct {
		box    pdfBox
		xs, ys []float64
		g      [2][]pwSeg
	}
	var frames []frame
	for _, g := range groups {
		if len(g[0]) < 2 || len(g[1]) < 2 {
			continue
		}
		var xs, ys []float64
		for _, s := range g[0] {
			ys = append(ys, s.at)
		}
		for _, s := range g[1] {
			xs = append(xs, s.at)
		}
		xs, ys = places(xs, 3), places(ys, 3)
		if len(xs) < 2 || len(ys) < 2 || len(xs) > 60 || len(ys) > 400 {
			continue
		}
		box := pdfBox{x0: xs[0], y0: ys[0], x1: xs[len(xs)-1], y1: ys[len(ys)-1]}
		if len(xs) == 2 && len(ys) == 2 && box.w() > p.w*0.8 && box.h() > p.h*0.8 {
			p.ruleGone(box, true) // bingkai halaman
			continue
		}
		if box.w() >= 15 && box.h() >= 8 {
			frames = append(frames, frame{box, xs, ys, g})
		}
	}
	// Bagan dan grafik juga bergaris, tetapi ada bentuk lain di dalamnya.
	for i, f := range frames {
		odd := 0
		for _, a := range p.art {
			if a.near(f.box, 2) && a.w() > 2 && a.h() > 2 {
				odd++
			}
		}
		for k, b := range p.fills {
			if !b.near(f.box, 0) || b.gone || b.color == [3]int{255, 255, 255} || b.w() > f.box.w()*0.9 || p.onGrid(b, f.xs, f.ys) || p.textIn(b) || p.beside(k) && p.onGrid(b, f.xs, nil) {
				continue
			}
			odd++
		}
		single := len(f.xs) == 2 && len(f.ys) == 2
		lone := true
		if single && f.box.w() < p.w*0.45 {
			for _, a := range p.art {
				lone = lone && !(a.near(f.box, 30) && a.w() > 7 && a.h() > 7)
			}
			for j, o := range frames {
				lone = lone && !(j != i && len(o.xs) == 2 && len(o.ys) == 2 && o.box.w() < p.w*0.45 && o.box.near(f.box, 40))
			}
		}
		cells, filled := (len(f.xs)-1)*(len(f.ys)-1), 0
		close := false
		for _, a := range p.art {
			close = close || a.near(f.box, 15) && a.w() > 7 && a.h() > 7
		}
		if odd > 2 || !lone || close || cells < 6 {
			for r := 0; r+1 < len(f.ys); r++ {
				for c := 0; c+1 < len(f.xs); c++ {
					if p.textIn(pdfBox{x0: f.xs[c], x1: f.xs[c+1], y0: f.ys[r], y1: f.ys[r+1]}) {
						filled++
					}
				}
			}
			if (odd > 2 || !lone) && (cells < 4 || filled*10 < cells*6) || filled == 0 && !(single && lone && !close) {
				p.art = append(p.art, f.box)
				continue
			}
		}
		if len(f.xs) == 2 && len(f.ys) > 2 {
			// Kolomnya tidak bergaris, jadi dicari dari celah tulisannya.
			var inside []pdfMark
			for _, m := range p.marks {
				if !m.gone && f.box.has(m.x+m.w/2, m.y-m.size*0.3) {
					inside = append(inside, m)
				}
			}
			if cols := columnsOf(linesOf(inside), f.box); len(cols) > 2 {
				f.xs = cols
				for _, x := range cols[1 : len(cols)-1] {
					f.g[1] = append(f.g[1], pwSeg{x, f.box.y0, f.box.y1, 0})
				}
			}
		}
		t := p.grid(f.box, f.xs, f.ys, f.g[0], f.g[1])
		if t == nil {
			continue
		}
		for r, row := range t.rows {
			for _, c := range row {
				y0, y1, x0, x1 := f.ys[r], f.ys[r+1], c.box.x0, c.box.x1
				c.edge = [4]bool{covered(solidH, y0, x0, x1), covered(solidV, x0, y0, y1), covered(solidH, y1, x0, x1), covered(solidV, x1, y0, y1)}
			}
		}
		p.tables = append(p.tables, t)
		p.ruleGone(f.box, false)
	}
}

// beside menandai kotak berwarna yang menempel pada kotak lain, seperti baris tabel.
func (p *pwPage) beside(i int) bool {
	f := p.fills[i]
	for k, o := range p.fills {
		if k == i || o.color == [3]int{255, 255, 255} || o.h() < 7 {
			continue
		}
		if math.Abs(o.y0-f.y0) < 2 && math.Abs(o.y1-f.y1) < 2 && (math.Abs(o.x0-f.x1) < 3 || math.Abs(o.x1-f.x0) < 3) || math.Abs(o.x0-f.x0) < 2 && math.Abs(o.x1-f.x1) < 2 && (math.Abs(o.y0-f.y1) < 60 || math.Abs(o.y1-f.y0) < 60) {
			return true
		}
	}
	for _, r := range p.rules {
		if r.near(f, 2) && (r.h() > r.w() && math.Abs(r.x0-f.x0) < 3 || r.w() > r.h() && r.w() > f.w()*0.9) {
			return true
		}
	}
	return false
}

func (p *pwPage) onGrid(b pdfBox, xs, ys []float64) bool {
	hit := func(list []float64, v float64) bool {
		for _, x := range list {
			if math.Abs(x-v) < 3 {
				return true
			}
		}
		return list == nil
	}
	return hit(xs, b.x0) && hit(xs, b.x1) && hit(ys, b.y0) && hit(ys, b.y1)
}

func (p *pwPage) textIn(b pdfBox) bool {
	for _, m := range p.marks {
		if !m.gone && b.has(m.x+m.w/2, m.y-m.size*0.3) {
			return true
		}
	}
	return false
}

func (p *pwPage) ruleGone(b pdfBox, edge bool) {
	keep := p.rules[:0:0]
	for _, r := range p.rules {
		inside := r.x0 >= b.x0-3 && r.x1 <= b.x1+3 && r.y0 >= b.y0-3 && r.y1 <= b.y1+3
		if edge {
			inside = inside && (math.Abs(r.x0-b.x0) < 4 && r.x1-r.x0 < 4 || math.Abs(r.x1-b.x1) < 4 && r.x1-r.x0 < 4 || math.Abs(r.y0-b.y0) < 4 && r.h() < 4 || math.Abs(r.y1-b.y1) < 4 && r.h() < 4)
		}
		if !inside {
			keep = append(keep, r)
		}
	}
	p.rules = keep
}

func covered(list []pwSeg, at, from, to float64) bool {
	sum := 0.0
	for _, s := range list {
		if math.Abs(s.at-at) < 3.2 {
			sum += math.Max(0, math.Min(s.to, to)-math.Max(s.from, from))
		}
	}
	return sum > (to-from)*0.6
}

func (p *pwPage) grid(box pdfBox, xs, ys []float64, flat, tall []pwSeg) *pwTable {
	nc, nr := len(xs)-1, len(ys)-1
	root := make([]int, nc*nr)
	for i := range root {
		root[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if root[i] != i {
			root[i] = find(root[i])
		}
		return root[i]
	}
	for r := range nr {
		for c := range nc {
			if c+1 < nc && !covered(tall, xs[c+1], ys[r], ys[r+1]) {
				root[find(r*nc+c+1)] = find(r*nc + c)
			}
			if r+1 < nr && !covered(flat, ys[r+1], xs[c], xs[c+1]) {
				root[find((r+1)*nc+c)] = find(r*nc + c)
			}
		}
	}
	type area struct{ r0, c0, r1, c1, n int }
	areas := map[int]*area{}
	for r := range nr {
		for c := range nc {
			k := find(r*nc + c)
			a := areas[k]
			if a == nil {
				a = &area{r, c, r, c, 0}
				areas[k] = a
			}
			a.r0, a.c0, a.r1, a.c1 = min(a.r0, r), min(a.c0, c), max(a.r1, r), max(a.c1, c)
			a.n++
		}
	}
	for _, a := range areas {
		if a.n != (a.r1-a.r0+1)*(a.c1-a.c0+1) {
			return nil // bukan kotak, jadi bukan tabel
		}
	}
	t := &pwTable{box: box, cols: xs, pad: 5.4}
	for r := range nr {
		t.high = append(t.high, ys[r+1]-ys[r])
		var row []*pwCell
		for c := 0; c < nc; {
			a := areas[find(r*nc+c)]
			cell := &pwCell{col: c, span: a.c1 - a.c0 + 1, rows: a.r1 - a.r0 + 1, lanjut: r > a.r0, box: pdfBox{x0: xs[a.c0], y0: ys[a.r0], x1: xs[a.c1+1], y1: ys[a.r1+1]}}
			cell.edge = [4]bool{covered(flat, ys[r], xs[a.c0], xs[a.c1+1]), covered(tall, xs[a.c0], ys[r], ys[r+1]), covered(flat, ys[r+1], xs[a.c0], xs[a.c1+1]), covered(tall, xs[a.c1+1], ys[r], ys[r+1])}
			row = append(row, cell)
			c += cell.span
		}
		t.rows = append(t.rows, row)
	}
	for _, rule := range p.rules {
		if rule.near(box, 1) {
			t.color = rule.color
			break
		}
	}
	return t
}

// columnsOf mencari batas kolom, yaitu celah kosong yang sama di semua baris.
func columnsOf(lines []pwLine, box pdfBox) []float64 {
	if len(lines) == 0 {
		return nil
	}
	size := lines[0].size
	n := int(box.w()) + 2
	busy := make([]int, n)
	for _, l := range lines {
		on := make([]bool, n)
		for _, m := range l.marks {
			for x := int(m.x - box.x0); x <= int(m.x+m.w-box.x0); x++ {
				if x >= 0 && x < n {
					on[x] = true
				}
			}
		}
		for x := range on {
			if on[x] {
				busy[x]++
			}
		}
	}
	allow := 0
	if len(lines) > 8 {
		allow = len(lines) / 20
	}
	cols := []float64{box.x0}
	for x := 0; x < n; {
		if busy[x] > allow {
			x++
			continue
		}
		from := x
		for x < n && busy[x] <= allow {
			x++
		}
		if from > 0 && x < n && float64(x-from) > size*0.75 {
			cols = append(cols, box.x0+float64(x)-math.Min(float64(x-from)/2, 10))
		}
	}
	return append(cols, box.x1)
}

// ledger mencari tabel yang hanya punya garis mendatar, seperti di artikel ilmiah.
func (p *pwPage) ledger() {
	flat := segments(p.rules, true)
	for i := 0; i < len(flat); i++ {
		a := flat[i]
		if a.to-a.from < 70 {
			continue
		}
		group := []pwSeg{a}
		for j := i + 1; j < len(flat); j++ {
			if math.Abs(flat[j].from-a.from) < 4 && math.Abs(flat[j].to-a.to) < 4 && flat[j].at-group[len(group)-1].at < p.h*0.5 {
				group = append(group, flat[j])
			}
		}
		if len(group) < 2 {
			continue
		}
		box := pdfBox{x0: a.from, y0: a.at, x1: a.to, y1: group[len(group)-1].at}
		var inside []pdfMark
		for _, m := range p.marks {
			if !m.gone && box.has(m.x+m.w/2, m.y-m.size*0.3) {
				inside = append(inside, m)
			}
		}
		lines := linesOf(inside)
		if len(lines) < 2 || len(group) == 2 && len(lines) < 3 {
			continue
		}
		size := lines[0].size
		cols := columnsOf(lines, box)
		if len(cols) < 3 {
			continue
		}
		// Baris tabelnya dipisah oleh garis, atau oleh kolom pertama yang berisi.
		cuts := map[float64]bool{}
		for _, g := range group {
			cuts[g.at] = true
		}
		ys := []float64{box.y0}
		if len(group)-1 < len(lines) {
			pitch := 1e9
			for k := 1; k < len(lines); k++ {
				if d := lines[k].y - lines[k-1].y; d > size*0.8 {
					pitch = math.Min(pitch, d)
				}
			}
			for k := 1; k < len(lines); k++ {
				between := false
				for c := range cuts {
					between = between || c > lines[k-1].y-1 && c < lines[k].y
				}
				filled := 0
				for c := 0; c+1 < len(cols); c++ {
					for _, m := range lines[k].marks {
						if m.x+m.w/2 > cols[c] && m.x+m.w/2 < cols[c+1] {
							filled++
							break
						}
					}
				}
				first := lines[k].x0 < cols[1]
				if between || first && (filled > 1 || lines[k].y-lines[k-1].y > pitch*1.25) {
					y := (lines[k-1].y+lines[k].y-lines[k].size*0.72)/2 + 1
					for c := range cuts {
						if c > lines[k-1].y-1 && c < lines[k].y {
							y = c
						}
					}
					ys = append(ys, y)
				}
			}
		} else {
			for _, g := range group[1 : len(group)-1] {
				ys = append(ys, g.at)
			}
		}
		ys = append(ys, box.y1)
		sort.Float64s(ys)
		t := &pwTable{box: box, cols: cols, pad: 4, ledges: true}
		for r := 0; r+1 < len(ys); r++ {
			t.high = append(t.high, ys[r+1]-ys[r])
			var row []*pwCell
			for c := 0; c+1 < len(cols); c++ {
				cell := &pwCell{col: c, span: 1, rows: 1, box: pdfBox{x0: cols[c], y0: ys[r], x1: cols[c+1], y1: ys[r+1]}}
				for cut := range cuts {
					cell.edge[0] = cell.edge[0] || math.Abs(cut-ys[r]) < 2
					cell.edge[2] = cell.edge[2] || math.Abs(cut-ys[r+1]) < 2
				}
				row = append(row, cell)
			}
			t.rows = append(t.rows, row)
		}
		p.tables = append(p.tables, t)
		p.ruleGone(box, false)
		p.fill(t)
		flat = segments(p.rules, true)
		i = -1
	}
}

// fill memasukkan tulisan, gambar, dan warna ke dalam sel tabel.
func (p *pwPage) fill(t *pwTable) {
	pad := 1e9
	type part struct {
		c     *pwCell
		lines []pwLine
	}
	var parts []part
	for _, row := range t.rows {
		for _, c := range row {
			if c.lanjut {
				continue
			}
			lines := linesOf(p.take(c.box))
			for _, l := range lines {
				pad = math.Min(pad, l.x0-c.box.x0)
			}
			for i := range p.fills {
				f := &p.fills[i]
				if mid := (f.x0 + f.x1) / 2; c.box.has((c.box.x0+c.box.x1)/2, (f.y0+f.y1)/2) && f.x0 <= c.box.x0+4 && f.x1 >= c.box.x1-4 && f.h() > c.box.h()*0.5 && mid > 0 {
					c.fill = ink{f.color, f.color != [3]int{255, 255, 255}}
					f.gone = true
				}
			}
			parts = append(parts, part{c, lines})
		}
	}
	if t.pad = between(pad-0.3, 0.5, 5.4); t.pad > 4.7 {
		t.pad = 5.4
	}
	// Tinggi baris yang memang mengikuti isinya tidak perlu dipatok.
	full := map[float64]bool{}
	for _, q := range parts {
		if n := len(q.lines); n > 0 && q.c.rows == 1 && q.c.box.h()-(q.lines[n-1].y-q.lines[0].y)-q.lines[0].size*1.2 < 3.5 {
			full[q.c.box.y0] = true
		}
	}
	for r, row := range t.rows {
		if slices.ContainsFunc(row, func(c *pwCell) bool { return c.rows == 1 && full[c.box.y0] }) {
			t.high[r] = 0
		}
	}
	// Garis tebal di sisi kiri kotak catatan.
	for i := range p.fills {
		if f := &p.fills[i]; !f.gone && f.w() < 6 && f.h() > 10 && math.Abs(f.x0-t.box.x0) < 4 && f.y0 > t.box.y0-3 && f.y1 < t.box.y1+3 {
			for _, row := range t.rows {
				if c := row[0]; (c.box.y0+c.box.y1)/2 > f.y0 && (c.box.y0+c.box.y1)/2 < f.y1 {
					c.bar = fmt.Sprintf(`w:val="single" w:sz="%d" w:space="0" w:color="%s"`, int(between(f.w()*8, 4, 48)), hexOf(f.color[0], f.color[1], f.color[2]))
				}
			}
			f.gone = true
		}
	}
	for _, q := range parts {
		c := q.c
		var pics []pdfBox
		keep := p.pics[:0:0]
		for _, b := range p.pics {
			if c.box.has((b.x0+b.x1)/2, (b.y0+b.y1)/2) && b.w() < c.box.w()+6 && b.h() < c.box.h()+6 {
				pics = append(pics, b)
			} else {
				keep = append(keep, b)
			}
		}
		p.pics = keep
		c.blocks = p.region(q.lines, nil, pics, c.box.x0+t.pad, c.box.x1-t.pad, c.box.y0, c.box.y1, true)
		if n := len(q.lines); n > 0 && len(pics) == 0 {
			over, under := q.lines[0].y-q.lines[0].size*0.72-c.box.y0, c.box.y1-q.lines[n-1].y-q.lines[n-1].size*0.1
			if over > 3.5 && math.Abs(over-under) < math.Max(2.5, over*0.3) {
				c.middle = true
				if c.blocks[0].para != nil {
					c.blocks[0].para.before = 0
				}
			}
		}
	}
}

// figures mengumpulkan gambar, grafik, dan bagan yang nanti dipotret dari halamannya.
func (p *pwPage) figures() {
	var parts []pdfBox
	area := p.w * p.h
	count := 0
	for _, m := range p.marks {
		if !m.gone {
			count++
		}
	}
	for _, b := range p.pdfPage.pics {
		if b.w()*b.h() > area*0.55 && count > 60 {
			p.lost++ // gambar latar
			continue
		}
		dup := false
		for _, o := range parts {
			dup = dup || math.Abs(o.x0-b.x0)+math.Abs(o.y0-b.y0)+math.Abs(o.x1-b.x1)+math.Abs(o.y1-b.y1) < 4
		}
		if !dup && b.w() > 6 && b.h() > 6 {
			parts = append(parts, b)
		}
	}
	pics := len(parts)
	var art []pdfBox
	for _, a := range p.art {
		if a.w()*a.h() < area*0.6 {
			art = append(art, a)
		}
	}
	bars := 0
	for _, f := range p.fills {
		if f.gone || f.w()*f.h() > area*0.3 || f.color == [3]int{255, 255, 255} {
			continue
		}
		over := false
		for _, m := range p.marks {
			over = over || !m.gone && f.has(m.x+m.w/2, m.y-m.size*0.3)
		}
		if !over {
			bars++
			art = append(art, f)
		}
	}
	if len(art) > 0 {
		// Garis lurus ikut bila menempel pada bentuk lain, misalnya sumbu grafik.
		all := append([]pdfBox{}, art...)
		for _, r := range p.rules {
			if r.w() < p.w*0.85 {
				all = append(all, r)
			}
		}
		strong := len(art)
		group := cluster(all, 15)
		for _, g := range group {
			n, b := 0, all[g[0]]
			for _, i := range g {
				b = b.join(all[i])
				if i < strong {
					n++
				}
			}
			if n == 0 || b.w() < 28 || b.h() < 20 || len(g) < 3 && n < 2 && b.w()*b.h() < 2500 {
				continue
			}
			parts = append(parts, b)
			p.ruleGone(b, false)
		}
	}
	for i := 0; i < len(parts); i++ { // yang tumpang tindih disatukan
		for j := i + 1; j < len(parts); j++ {
			if parts[i].near(parts[j], -1) || i >= pics && j >= pics && parts[i].near(parts[j], 6) {
				parts[i] = parts[i].join(parts[j])
				parts = append(parts[:j], parts[j+1:]...)
				i = -1
				break
			}
		}
	}
	for i, b := range parts {
		if i >= pics || b.w() > 60 && b.h() > 60 {
			// Angka sumbu dan keterangan yang menempel ikut terpotret.
			if i >= pics {
				for range 2 {
					for _, m := range p.marks {
						m0 := pdfBox{x0: m.x, y0: m.y - m.size*0.75, x1: m.x + m.w, y1: m.y + m.size*0.22}
						if !m.gone && m.size < 11.5 && b.near(m0, 7) && !b.has(m0.x0, m0.y0) && p.alone(m, b) {
							b = b.join(m0)
						}
					}
				}
			}
			grown := b
			grown.x0, grown.y0, grown.x1, grown.y1 = b.x0-0.5, b.y0-0.5, b.x1+0.5, b.y1+0.5
			p.take(grown)
			for k := range p.fills {
				if f := p.fills[k]; grown.has((f.x0+f.x1)/2, (f.y0+f.y1)/2) && f.w() <= grown.w()+4 && f.h() <= grown.h()+4 {
					p.fills[k].gone = true
				}
			}
		}
		b.x0, b.y0, b.x1, b.y1 = math.Max(0, b.x0), math.Max(0, b.y0), math.Min(p.w, b.x1), math.Min(p.h, b.y1)
		parts[i] = b
	}
	p.pics = parts
}

// alone menandai tulisan pendek di dekat grafik, bukan bagian dari paragraf yang lebar.
func (p *pwPage) alone(m pdfMark, b pdfBox) bool {
	x0, x1 := m.x, m.x+m.w
	for range 4 {
		for _, o := range p.marks {
			if math.Abs(o.y-m.y) < 1.5 && o.x < x1+o.size*0.9 && o.x+o.w > x0-o.size*0.9 {
				x0, x1 = math.Min(x0, o.x), math.Max(x1, o.x+o.w)
			}
		}
	}
	return x1-x0 < b.w()*0.6 && x0 > b.x0-45 && x1 < b.x1+45
}

func cluster(list []pdfBox, gap float64) [][]int {
	root := make([]int, len(list))
	for i := range root {
		root[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for root[i] != i {
			root[i] = root[root[i]]
			i = root[i]
		}
		return i
	}
	order := make([]int, len(list))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool { return list[order[a]].x0 < list[order[b]].x0 })
	for a, i := range order {
		for _, j := range order[a+1:] {
			if list[j].x0 > list[i].x1+gap {
				break
			}
			if list[i].near(list[j], gap) {
				root[find(i)] = find(j)
			}
		}
	}
	groups := map[int][]int{}
	for i := range list {
		groups[find(i)] = append(groups[find(i)], i)
	}
	var out [][]int
	for i := range list {
		if g := groups[i]; len(g) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// Baris dan paragraf

var (
	rePDFLabel  = regexp.MustCompile(`^(?:[•●○▪■◦‣►–\-*✓√☐☑]|\(?\d{1,3}[.)]|\(?[a-zA-Z][.)]|\(?(?:[ivx]{1,5}|[IVX]{1,5})[.)]|\d{1,2}(?:\.\d{1,2}){1,4}\.?|\[\d{1,3}\])$`)
	rePDFHead   = regexp.MustCompile(`(?i)^(?:bab|chapter)\s+[ivxlc\d]+\b|^(?:kata pengantar|daftar (?:isi|pustaka|gambar|tabel|lampiran)|abstrak|abstract|pendahuluan|penutup|lampiran|references|introduction)\b`)
	rePDFSub    = regexp.MustCompile(`^(\d{1,2}(?:\.\d{1,2})+|[A-Z])\.?\s`)
	reFormulaNo = regexp.MustCompile(`^\(\S{1,8}\)$`)
	reAnyNum    = regexp.MustCompile(`\d+`)
	reRomanNum  = regexp.MustCompile(`^[\s\-–]*([ivxl]{1,7})[\s\-–]*$`)
)

func linesOf(marks []pdfMark) []pwLine {
	sort.SliceStable(marks, func(i, j int) bool { return marks[i].y < marks[j].y })
	var rows [][]pdfMark
	for _, m := range marks {
		if n := len(rows); n > 0 {
			last := rows[n-1]
			if math.Abs(last[len(last)-1].y-m.y) < 0.13*math.Max(m.size, 6) && math.Abs(last[0].y-m.y) < 0.3*m.size {
				rows[n-1] = append(last, m)
				continue
			}
		}
		rows = append(rows, []pdfMark{m})
	}
	type band struct {
		marks  []pdfMark
		y      float64
		size   float64
		x0, x1 float64
		dead   bool
	}
	bands := make([]band, len(rows))
	for i, r := range rows {
		b := band{marks: r, x0: 1e9, x1: -1e9}
		sizes := map[float64]float64{}
		for _, m := range r {
			sizes[math.Round(m.size*4)/4] += m.w
			b.x0, b.x1 = math.Min(b.x0, m.x), math.Max(b.x1, m.x+m.w)
		}
		most := 0.0
		for s, w := range sizes {
			if w > most {
				most, b.size = w, s
			}
		}
		for _, m := range r {
			if math.Abs(m.size-b.size) < 0.3 {
				b.y = m.y
				break
			}
		}
		bands[i] = b
	}
	// Pangkat dan indeks digabung ke barisnya.
	for i := range bands {
		a := &bands[i]
		for _, j := range []int{i - 1, i + 1, i - 2, i + 2} {
			if j < 0 || j >= len(bands) || bands[j].dead || a.dead {
				continue
			}
			b := &bands[j]
			if a.size > b.size*0.86 {
				// Huruf yang sengaja diturunkan, asal tempatnya di barisnya kosong.
				if len(a.marks) > 3 || len(a.marks) > len(b.marks) || math.Abs(a.y-b.y) > b.size*0.45 {
					continue
				}
				clash := false
				for _, m := range a.marks {
					for _, o := range b.marks {
						clash = clash || m.x+m.w*0.7 > o.x && m.x+m.w*0.3 < o.x+o.w
					}
				}
				if clash {
					continue
				}
			}
			if a.y < b.y-b.size*0.75 || a.y > b.y+b.size*0.4 {
				continue
			}
			touch := 0
			for _, m := range a.marks {
				for _, o := range b.marks {
					if m.x-(o.x+o.w) < b.size*0.5 && m.x+m.w > o.x-b.size*0.5 {
						touch++
						break
					}
				}
			}
			if touch*2 >= len(a.marks) {
				b.marks = append(b.marks, a.marks...)
				b.x0, b.x1 = math.Min(b.x0, a.x0), math.Max(b.x1, a.x1)
				a.dead = true
			}
		}
	}
	var out []pwLine
	for _, b := range bands {
		if b.dead {
			continue
		}
		sort.SliceStable(b.marks, func(i, j int) bool { return b.marks[i].x < b.marks[j].x })
		l := pwLine{marks: dots(b.marks), x0: b.x0, x1: b.x1, y: b.y, size: b.size}
		l.read()
		out = append(out, l)
	}
	return out
}

const leaderMark = "\x01"

// dots mengganti titik-titik panjang menjadi satu tanda.
func dots(marks []pdfMark) []pdfMark {
	var out []pdfMark
	for i := 0; i < len(marks); {
		j := i
		for j < len(marks) && strings.Trim(marks[j].s, ".…") == "" {
			j++
		}
		if n := j - i; n >= 6 || n >= 3 && strings.Contains(marks[i].s, "…") {
			m := marks[i]
			m.s, m.w = leaderMark, marks[j-1].x+marks[j-1].w-m.x
			out = append(out, m)
			i = j
			continue
		}
		out = append(out, marks[i])
		i++
	}
	return out
}

func gapOf(l *pwLine, i int) float64 {
	return l.marks[i].x - (l.marks[i-1].x + l.marks[i-1].w)
}

func apartAt(l *pwLine, i int) bool {
	m := l.marks[i]
	return m.after && gapOf(l, i) > -m.size*0.1 || gapOf(l, i) > (0.13+l.loose)*math.Min(m.size, l.size)
}

// read mencari nomor di depan baris dan lebar kata pertamanya.
func (l *pwLine) read() {
	// Judul yang hurufnya direnggangkan punya celah di setiap hurufnya.
	if len(l.marks) > 3 {
		var gaps []float64
		for i := 1; i < len(l.marks); i++ {
			gaps = append(gaps, gapOf(l, i)/math.Max(1, l.size))
		}
		sort.Float64s(gaps)
		if mid := gaps[len(gaps)/2]; mid > 0.04 {
			l.loose = math.Min(mid, 1)
		}
	}
	word, heavy, all := "", 0.0, 0.0
	end := len(l.marks)
	for i, m := range l.marks {
		if i > 0 && apartAt(l, i) {
			end = i
			break
		}
		word += m.s
	}
	for _, m := range l.marks {
		all += m.w
		if m.font.bold {
			heavy += m.w
		}
		l.leader = l.leader || m.s == leaderMark
	}
	l.bold = heavy > all*0.85
	l.first = l.marks[end-1].x + l.marks[end-1].w - l.x0
	l.textX = l.x0
	if word == "\ufffd" && end < len(l.marks) && gapOf(l, end) > l.size*0.25 {
		l.marks[0].s, word = "•", "•" // tanda butir yang hanya berupa gambar huruf
	}
	if end < len(l.marks) && (rePDFLabel.MatchString(word) || l.bold && len(word) < 3 && reAnyNum.FindString(word) == word && gapOf(l, end) > l.size*0.6) {
		l.label, l.textX = word, l.marks[end].x
	}
}

func (l *pwLine) text() string {
	var s strings.Builder
	for i, m := range l.marks {
		if i > 0 && apartAt(l, i) {
			s.WriteByte(' ')
		}
		s.WriteString(m.s)
	}
	return s.String()
}

// colons mencari baris seperti "Nama : Budi" yang titik duanya sejajar dengan baris tetangganya.
func colons(lines []pwLine) {
	at := func(l *pwLine) int {
		for i, m := range l.marks {
			if i > 0 && i < 40 && m.s == ":" && i+1 < len(l.marks) && apartAt(l, i+1) {
				return i
			}
		}
		return 0
	}
	for i := 1; i < len(lines); i++ {
		a, b := &lines[i-1], &lines[i]
		x, y := at(a), at(b)
		if x > 0 && y > 0 && math.Abs(a.marks[x].x-b.marks[y].x) < 1.5 && math.Abs(a.x0-b.x0) < 3 && b.y-a.y < b.size*3.5 {
			a.colon, b.colon = x, y
		}
	}
}

// region menyusun isi satu kolom atau satu sel menjadi paragraf, tabel, dan gambar.
func (p *pwPage) region(lines []pwLine, tables []*pwTable, pics []pdfBox, left, right, top, bottom float64, cell bool) []pwBlock {
	colons(lines)
	type piece struct {
		y     float64
		lines []pwLine
		table *pwTable
		pics  []pdfBox
	}
	var list []piece
	// Gambar di samping tulisan dibuat mengambang supaya tulisannya tetap di tempatnya.
	var floats, rows []pdfBox
	for _, b := range pics {
		// Rumus dan nomornya menjadi satu paragraf.
		if k := slices.IndexFunc(lines, func(l pwLine) bool {
			return l.y > b.y0 && l.y-l.size*0.5 < b.y1 && reFormulaNo.MatchString(l.text()) && l.x0 > b.x1
		}); k >= 0 {
			l := lines[k]
			list = append(list, piece{y: b.y0, pics: []pdfBox{b}, lines: []pwLine{l}})
			lines = slices.Delete(slices.Clone(lines), k, k+1)
			continue
		}
		beside := false
		for _, l := range lines {
			if l.y-l.size*0.4 > b.y0 && l.y-l.size*0.3 < b.y1 {
				beside = true
			}
		}
		if beside && len(lines) > 0 {
			floats = append(floats, b)
		} else {
			rows = append(rows, b)
		}
	}
	wraps := map[pdfBox]float64{}
	for _, f := range floats {
		// Tulisan yang mengelilingi gambar dianggap selebar biasanya, nanti Word yang memotongnya lagi.
		var on []int
		x0, x1 := 1e9, -1e9
		for i, l := range lines {
			if l.y > f.y0 && l.y-l.size*0.75 < f.y1 {
				on = append(on, i)
				x0, x1 = math.Min(x0, l.x0), math.Max(x1, l.x1)
			}
		}
		if len(on) < 3 {
			continue
		}
		if gap := f.x0 - x1; gap > 0 && gap < 20 && f.x1 > right-20 {
			wraps[f] = gap
			for _, i := range on {
				lines[i].x1 += right - x1
			}
		} else if gap := x0 - f.x1; gap > 0 && gap < 20 && f.x0 < left+20 {
			wraps[f] = gap
			for _, i := range on {
				lines[i].x0 -= x0 - left
				lines[i].textX -= x0 - left
			}
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].y0 < rows[j].y0 })
	for i := 0; i < len(rows); {
		g := []pdfBox{rows[i]}
		j := i + 1
		for j < len(rows) && rows[j].y0 < rows[i].y0+rows[i].h()*0.6 {
			g = append(g, rows[j])
			j++
		}
		sort.Slice(g, func(a, b int) bool { return g[a].x0 < g[b].x0 })
		list = append(list, piece{y: rows[i].y0, pics: g})
		i = j
	}
	for _, t := range tables {
		list = append(list, piece{y: t.box.y0, table: t})
	}
	for _, g := range paragraphs(lines, left, right) {
		list = append(list, piece{y: g[0].y - g[0].size*0.72, lines: g})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].y < list[j].y })

	var out []pwBlock
	at := top
	for i, q := range list {
		next := bottom
		if i+1 < len(list) {
			next = list[i+1].y
		}
		switch {
		case q.table != nil:
			if gap := q.table.box.y0 - at; gap > 1 {
				if n := len(out); n > 0 && out[n-1].para != nil {
					out[n-1].para.after = gap
				} else if gap > 3 && (n > 0 || gap > 12) {
					out = append(out, pwBlock{para: &pwPara{align: "left", exact: gap, y0: at, y1: q.table.box.y0}})
				}
			}
			out = append(out, pwBlock{table: q.table})
			at = q.table.box.y1
		case q.pics != nil:
			b := &pwPara{mult: 1, y0: q.pics[0].y0, align: "left"}
			all := q.pics[0]
			for _, c := range q.pics {
				b.pics = append(b.pics, pwPic{box: c, page: p.no})
				all = all.join(c)
			}
			if len(q.lines) > 0 {
				b.append(&q.lines[0], left, true)
				b.spans[0].text = "\t" + b.spans[0].text
				b.tabs = []pwTab{{at: q.lines[0].x1 - left, kind: "right"}}
			}
			switch mid := (all.x0+all.x1)/2 - (left+right)/2; {
			case len(q.lines) > 0:
				b.first = all.x0 - left
			case math.Abs(mid) < 6:
				b.align = "center"
			case all.x1 > right-4 && all.x0 > left+12:
				b.align = "right"
			default:
				b.left = math.Max(0, all.x0-left)
			}
			b.before = between(all.y0-at, 0, 400)
			b.y1 = all.y1
			at = all.y1 + 2
			out = append(out, pwBlock{para: b})
		default:
			b := shape(q.lines, left, right, cell)
			face := q.lines[0].marks[0].font.face
			one := singleOf(face, q.lines[0].size)
			up := faceUp[face][0] * q.lines[0].size
			if b.mult == 0 {
				// Satu baris saja, jadi jaraknya mengikuti tetangganya.
				b.mult = p.usual(q.lines[0].size)
				if room := next - (q.lines[0].y - up); b.mult*one > room-q.lines[0].size*0.05 {
					b.mult = between((room-q.lines[0].size*0.1)/one, 1, b.mult)
				}
			}
			b.mult = tidyMult(b.mult)
			b.y0 = q.lines[0].y - up
			b.before = between(b.y0-at, 0, 500)
			if b.before < 0.8 {
				b.before = 0
			}
			at = q.lines[len(q.lines)-1].y - up + one*b.mult
			b.y1 = at
			out = append(out, pwBlock{para: b})
		}
	}
	for _, f := range floats {
		// Dijangkarkan ke paragraf terdekat.
		var best *pwPara
		for _, b := range out {
			if b.para != nil && (best == nil || math.Abs(b.para.y0-f.y0) < math.Abs(best.y0-f.y0)) {
				best = b.para
			}
		}
		if best != nil {
			best.pics = append(best.pics, pwPic{box: f, page: p.no, float: true, wrap: wraps[f], dx: f.x0 - left, dy: f.y0 - best.y0})
		}
	}
	return out
}

func tidyMult(m float64) float64 {
	for _, v := range []float64{1, 1.08, 1.15, 1.25, 1.5, 2} {
		if math.Abs(m-v) < 0.022 {
			return v
		}
	}
	return math.Round(between(m, 0.7, 4)*100) / 100
}

func (p *pwPage) usual(size float64) float64 {
	if m := p.pitch[math.Round(size)]; m > 0 {
		return m
	}
	return 1
}

// paragraphs mengelompokkan baris yang satu paragraf.
func paragraphs(lines []pwLine, left, right float64) [][]pwLine {
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].y < lines[j].y })
	var out [][]pwLine
	wide := right - left
	middle := func(l pwLine) bool {
		return math.Abs((l.x0+l.x1)/2-(left+right)/2) < wide*0.012+1 && l.x0-left > 6 && right-l.x1 > 6
	}
	for i, l := range lines {
		if len(out) == 0 {
			out = append(out, []pwLine{l})
			continue
		}
		g := out[len(out)-1]
		prev := g[len(g)-1]
		base := math.Max(prev.size, l.size)
		d := l.y - prev.y
		edge := right
		if len(g) > 2 {
			// Kutipan yang tepi kanannya ikut menjorok.
			even := true
			for _, o := range g {
				even = even && math.Abs(o.x1-g[0].x1) < 2
			}
			if even {
				edge = math.Min(right, g[0].x1)
			}
		}
		short := prev.x1+base*0.2+l.first < edge-2
		same := false
		switch {
		case d > base*3.3 || prev.colon > 0 && l.colon > 0 || math.Abs(prev.size-l.size) > base*0.08 || prev.leader || l.leader:
		case len(g) > 1 && math.Abs(d-(prev.y-g[len(g)-2].y)) > d*0.1+0.6:
		case len(g) == 1 && i+1 < len(lines) && lines[i+1].size == l.size && lines[i+1].y-l.y > base*0.9 && d > (lines[i+1].y-l.y)*1.14+0.6:
		case l.label != "" && (short || l.textX-l.x0 > l.size*0.9 || l.x0 > g[0].x0-3 && l.textX-l.x0-l.first > l.size*0.35 && g[0].label != ""):
		case middle(l) && middle(prev) && math.Abs(l.x0-prev.x0) > 2:
			same = prev.x1-prev.x0+l.first > wide*0.93
		case short:
		case len(g) == 1:
			switch first := g[0]; {
			case first.label != "" && math.Abs(l.x0-first.textX) < 4:
				same = true
			case l.x0 > first.x0+3:
				// Menggantung, atau justru awal paragraf baru yang menjorok.
				same = i+1 < len(lines) && math.Abs(lines[i+1].x0-l.x0) < 2 && lines[i+1].y-l.y < d*1.1 && first.label == "" && l.x0-first.x0 < 60
			default:
				same = first.x0-l.x0 < 75
			}
		default:
			same = math.Abs(l.x0-g[1].x0) < 3
		}
		if same {
			out[len(out)-1] = append(g, l)
		} else {
			out = append(out, []pwLine{l})
		}
	}
	return out
}

// shape menentukan perataan, menjorok, dan isi satu paragraf.
func shape(g []pwLine, left, right float64, cell bool) *pwPara {
	p := &pwPara{lines: g, align: "left"}
	slack := 6.0
	if cell {
		slack = 2.5
	}
	wide := right - left
	first := g[0]
	n := len(g)
	centered := true
	for _, l := range g {
		centered = centered && math.Abs((l.x0+l.x1)/2-(left+right)/2) < wide*0.012+1.2
	}
	centered = centered && first.x0-left > slack && right-first.x1 > slack
	if n == 1 {
		switch {
		case centered && first.label == "" && first.colon == 0:
			p.align = "center"
		case right-first.x1 < 2.5 && (first.x0-left > wide*0.3 || cell && first.x0-left > 2.5) && !first.leader:
			p.align = "right"
		default:
			p.left = first.x0 - left
		}
	} else {
		x0, x1 := g[1].x0, 0.0
		for _, l := range g[1:] {
			x0 = math.Min(x0, l.x0)
		}
		even := 0
		for _, l := range g[:n-1] {
			x1 = math.Max(x1, l.x1)
		}
		for _, l := range g[:n-1] {
			if x1-l.x1 < 2.5 {
				even++
			}
		}
		loose := false
		for _, l := range g[1:] {
			loose = loose || l.x0-x0 > 2.5
		}
		switch {
		case centered && (loose || even < n-1):
			p.align = "center"
		case even == n-1 && (n > 2 || right-x1 < 2.5):
			p.align = "both"
		}
		if p.align != "center" {
			p.left, p.first = x0-left, first.x0-x0
			if p.align == "both" && right-x1 > 6 {
				p.right = right - x1
			}
		}
		p.mult = (g[n-1].y - first.y) / float64(n-1) / singleOf(first.marks[0].font.face, first.size)
	}
	if first.label != "" && p.align != "center" {
		if n == 1 || math.Abs(p.left+left-first.textX) < 4 {
			p.left, p.first = first.textX-left, first.x0-first.textX
		} else {
			p.tabs = append(p.tabs, pwTab{at: first.textX - left})
		}
	}
	if math.Abs(p.left) < 1.5 {
		p.left = 0
	}
	if math.Abs(p.first) < 1.5 {
		p.first = 0
	}
	for i := range g {
		p.append(&g[i], left, i == 0)
	}
	// Warna dan huruf dipakai untuk mengenali judul.
	text := p.text()
	if !cell && n <= 3 && len([]rune(text)) < 160 {
		bold := true
		for _, l := range g {
			bold = bold && l.bold
		}
		switch {
		case first.leader || !bold && first.size < 13:
		case rePDFHead.MatchString(text):
			p.level = 1
		case bold && rePDFSub.MatchString(text):
			p.level = min(2+strings.Count(strings.TrimRight(strings.Fields(text)[0], "."), ".")-1, 4)
			p.level = max(p.level, 2)
		}
	}
	return p
}

func (p *pwPara) text() string {
	var s strings.Builder
	for _, x := range p.spans {
		s.WriteString(x.text)
	}
	return strings.Join(strings.Fields(s.String()), " ")
}

func (p *pwPara) put(s pwSpan) {
	if n := len(p.spans); n > 0 {
		last := p.spans[n-1]
		last.text, s.field = s.text, ""
		if last == s {
			p.spans[n-1].text += s.text
			return
		}
	}
	p.spans = append(p.spans, s)
}

func spanOf(m pdfMark, l *pwLine) pwSpan {
	s := pwSpan{text: m.s, back: m.back, font: wordFontOf(m.font), bold: m.font.bold, italic: m.font.italic, under: m.under, size: math.Round(m.size*2) / 2, color: m.color}
	if m.size < l.size*0.88 && math.Abs(m.y-l.y) > l.size*0.08 {
		s.size = math.Round(l.size*2) / 2
		if s.raise = 1; m.y > l.y {
			s.raise = -1
		}
	}
	return s
}

// append menambahkan satu baris PDF ke paragrafnya.
func (p *pwPara) append(l *pwLine, left float64, first bool) {
	if !first && len(p.spans) > 0 {
		last := &p.spans[len(p.spans)-1]
		glue := false
		if strings.HasSuffix(last.text, "-") && len(l.marks) > 0 {
			r := []rune(strings.TrimRight(last.text, "-"))
			next, _ := firstWord(l)
			glue = len(r) > 0 && unicode.IsLetter(r[len(r)-1]) && len(next) > 0
			if glue && l.marks[0].font.tex && unicode.IsLower(next[0]) {
				// Pemenggalan kata dari LaTeX dibuang, kecuali kata ulang.
				f := strings.Fields(string(r))
				half := []rune(f[len(f)-1])
				if k := min(4, len(next)); !strings.Contains(strings.ToLower(string(half)), string(next[:k])) {
					last.text = string(r)
				}
			}
		}
		if !glue && !strings.HasSuffix(last.text, " ") {
			last.text += " "
		}
	}
	var gaps []float64
	for i := 1; i < len(l.marks); i++ {
		if apartAt(l, i) {
			gaps = append(gaps, gapOf(l, i))
		}
	}
	sort.Float64s(gaps)
	usual := 0.0
	if len(gaps) > 2 {
		usual = gaps[len(gaps)/2]
	}
	labelled := !first || l.label == ""
	for i, m := range l.marks {
		if l.colon > 0 && first && (i == l.colon || i == l.colon+1) {
			s := spanOf(l.marks[i-1], l)
			s.text, s.under, s.raise = "\t", false, 0
			p.put(s)
			p.tabs = append(p.tabs, pwTab{at: m.x - left})
			p.put(spanOf(m, l))
			continue
		}
		if i > 0 && apartAt(l, i) {
			gap := gapOf(l, i)
			back := spanOf(l.marks[i-1], l)
			back.raise = 0
			back.under = back.under && m.under
			switch {
			case m.s == leaderMark || l.marks[i-1].s == leaderMark:
			case !labelled && math.Abs(m.x-l.textX) < 0.5:
				labelled = true
				back.text, back.under = "\t", false
				p.put(back)
			case gap > 2.2*l.size && (gap > usual*2.5 || usual > l.size*1.5) && p.align != "both":
				back.text, back.under = "\t", false
				p.put(back)
				p.tabs = append(p.tabs, pwTab{at: m.x - left})
			default:
				back.text = " "
				p.put(back)
			}
		}
		if m.s == leaderMark {
			s := spanOf(m, l)
			s.text = "\t"
			p.put(s)
			if i+1 < len(l.marks) {
				p.tabs = append(p.tabs, pwTab{at: l.x1 - left, kind: "right", leader: true})
			} else {
				p.tabs = append(p.tabs, pwTab{at: m.x + m.w - left, kind: "right", leader: true})
			}
			continue
		}
		p.put(spanOf(m, l))
	}
}

func firstWord(l *pwLine) ([]rune, bool) {
	var out []rune
	for i, m := range l.marks {
		if i > 0 && apartAt(l, i) {
			break
		}
		out = append(out, []rune(m.s)...)
	}
	return out, len(out) > 0
}

var fontWords = regexp.MustCompile(`([a-z])([A-Z])`)

// wordFontOf memilih nama huruf yang dikenal Word.
func wordFontOf(f *pdfFont) string {
	low := strings.ToLower(f.name)
	for _, k := range []struct{ has, name string }{{"timesnewroman", "Times New Roman"}, {"times", "Times New Roman"}, {"liberationserif", "Times New Roman"}, {"tinos", "Times New Roman"}, {"nimbusrom", "Times New Roman"},
		{"mhyaiserif", "Times New Roman"}, {"termes", "Times New Roman"}, {"arial", "Arial"}, {"helvetica", "Arial"}, {"liberationsans", "Arial"}, {"arimo", "Arial"}, {"nimbussan", "Arial"}, {"mhyaisans", "Arial"},
		{"calibri", "Calibri"}, {"carlito", "Calibri"}, {"mhyaihalus", "Calibri"}, {"cambria", "Cambria"}, {"caladea", "Cambria"}, {"couriernew", "Courier New"}, {"courier", "Courier New"}, {"liberationmono", "Courier New"},
		{"georgia", "Georgia"}, {"verdana", "Verdana"}, {"tahoma", "Tahoma"}, {"bookantiqua", "Book Antiqua"}, {"garamond", "Garamond"}, {"segoeui", "Segoe UI"}, {"symbol", "Times New Roman"}, {"wingding", "Times New Roman"}} {
		if strings.Contains(strings.ReplaceAll(strings.ReplaceAll(low, "-", ""), " ", ""), k.has) {
			return k.name
		}
	}
	if f.tex || f.name == "" {
		return map[string]string{"serif": "Times New Roman", "sans": "Arial", "kode": "Courier New", "halus": "Calibri"}[f.face]
	}
	name, _, _ := strings.Cut(strings.SplitN(f.name, ",", 2)[0], "-")
	name = strings.TrimSuffix(strings.TrimSuffix(name, "MT"), "PS")
	name = fontWords.ReplaceAllString(name, "$1 $2")
	if name = strings.TrimSpace(name); len(name) < 3 || len(name) > 30 || !unicode.IsLetter([]rune(name)[0]) {
		return map[string]string{"serif": "Times New Roman", "sans": "Arial", "kode": "Courier New", "halus": "Calibri"}[f.face]
	}
	return name
}
