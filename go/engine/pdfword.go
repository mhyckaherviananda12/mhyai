package engine

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Menulis hasil bacaan PDF sebagai berkas Word yang bisa disunting, lengkap dengan tabel, gambar, kepala dan kaki
// halaman, serta kolomnya. Gambarnya dipotret dari halaman PDF lewat snap.

// snapper mengembalikan potret satu halaman PDF. Halaman pertama bernomor nol.
type snapper func(page int) (image.Image, error)

// errScan menandai PDF yang isinya foto, atau hurufnya tidak bisa diterjemahkan.
var errScan = userError("PDF itu hasil scan, jadi tulisannya perlu dibaca AI dulu.")

type pwSection struct {
	from, to   int // halaman
	cols       int
	gutter     float64
	continuous bool
	blocks     []pwBlock
	w, h       float64
	head, foot []pwLine
	headPics   []pdfBox
	rule       string
	format     string
	start      int
}

type pwDoc struct {
	pages                    []*pwPage
	left, right, top, bottom float64
	sections                 []*pwSection
	headAt, footAt           float64
}

func pdfToWord(data []byte, snap snapper) (out []byte, pages int, lost map[string]int, err error) {
	defer func() {
		if r := recover(); r != nil {
			logs.add("PDF tidak bisa disusun, " + clip(strings.Split(errText(r), "\n")[0], 120))
			out, err = nil, errScan
		}
	}()
	f, err := openPDF(data)
	if err != nil {
		return nil, 0, nil, err
	}
	list := f.pages(0)
	if len(list) > 400 {
		return nil, 0, nil, userError("PDF itu terlalu panjang. Batasnya 400 halaman.")
	}
	d := &pwDoc{}
	marks, bad, total, turns, scans := 0, 0, 0, 0, 0
	lost = map[string]int{}
	for i, p := range list {
		got := &pwPage{pdfPage: f.page(p), no: i}
		d.pages = append(d.pages, got)
		marks, bad, total, turns = marks+len(got.marks), bad+got.bad, total+got.total, turns+got.turns
		for _, b := range got.pdfPage.pics {
			if b.w()*b.h() > got.w*got.h*0.6 && len(got.marks) < 40 {
				scans++
				break
			}
		}
	}
	if marks < 20*len(list) && scans*2 >= len(list) || marks < 5 || bad*4 > total {
		return nil, 0, nil, errScan
	}
	if turns > 3 {
		lost["miring"] = turns
	}
	d.read()
	w := &pwWriter{d: d, snap: snap, shots: map[int]image.Image{}, lost: lost}
	out, err = w.write()
	return out, len(list), lost, err
}

// read menyusun semua halaman.
func (d *pwDoc) read() {
	for _, p := range d.pages {
		p.underline()
		p.bullets()
	}
	d.pitches()
	for _, p := range d.pages {
		p.grids()
		for _, t := range p.tables {
			p.pics = p.pdfPage.pics
			p.fill(t)
			p.pdfPage.pics = p.pics
		}
		p.formulas()
		p.figures()
		p.ledger()
		var rest []pdfMark
		for _, m := range p.marks {
			if !m.gone {
				rest = append(rest, m)
			}
		}
		p.lines = linesOf(rest)
		for i := range p.lines {
			p.lines[i].page = p.no
		}
	}
	d.furniture()
	d.margins()
	d.flow()
}

// pitches mencari spasi baris yang biasa dipakai untuk tiap ukuran huruf.
func (d *pwDoc) pitches() {
	votes := map[float64]map[float64]int{}
	for _, p := range d.pages {
		lines := linesOf(append([]pdfMark{}, p.marks...))
		for i := 1; i < len(lines); i++ {
			a, b := lines[i-1], lines[i]
			if math.Abs(a.size-b.size) > 0.3 || b.y-a.y > a.size*3.4 || b.y-a.y < a.size*0.8 || math.Min(a.x1, b.x1)-math.Max(a.x0, b.x0) < 20 {
				continue
			}
			size := math.Round(a.size)
			if votes[size] == nil {
				votes[size] = map[float64]int{}
			}
			votes[size][math.Round((b.y-a.y)/singleOf(a.marks[0].font.face, a.size)*50)/50]++
		}
	}
	usual := map[float64]float64{}
	for size, v := range votes {
		best := 0
		for m, n := range v {
			if n > best || n == best && m < usual[size] {
				best, usual[size] = n, m
			}
		}
	}
	for _, p := range d.pages {
		p.pitch = usual
	}
}

// furniture memisahkan kepala dan kaki halaman yang berulang dari isinya.
func (d *pwDoc) furniture() {
	if len(d.pages) < 2 {
		// Keterangan dari peramban di ujung atas dan bawah halaman.
		p := d.pages[0]
		p.lines = slices.DeleteFunc(p.lines, func(l pwLine) bool {
			if l.y < p.h*0.035 {
				p.head = append(p.head, l)
			} else if l.y > p.h*0.955 {
				p.foot = append(p.foot, l)
			} else {
				return false
			}
			return true
		})
		return
	}
	type spot struct {
		page, line int
		low        bool
	}
	seen := map[string][]spot{}
	for i, p := range d.pages {
		n := len(p.lines)
		for k := range p.lines {
			low := k >= n-3 && p.lines[k].y > p.h*0.86
			if !low && !(k < 4 && p.lines[k].y < p.h*0.16) {
				continue
			}
			l := &p.lines[k]
			text := strings.TrimSpace(l.text())
			norm := reAnyNum.ReplaceAllString(text, "#")
			if m := reRomanNum.FindStringSubmatch(text); m != nil && romanValue(m[1]) > 0 {
				norm = "#"
			}
			at := math.Round(l.y / 4)
			for _, a := range []float64{at, at + 1} {
				key := fmt.Sprintf("%v|%v|%s", low, a, norm)
				seen[key] = append(seen[key], spot{i, k, low})
			}
		}
	}
	need := max(2, int(math.Ceil(float64(len(d.pages))*0.34)))
	type mark struct{ page, line int }
	pick := map[mark]bool{}
	for key, list := range seen {
		pages := map[int]bool{}
		for _, s := range list {
			pages[s.page] = true
		}
		if len(pages) < need {
			continue
		}
		if strings.Contains(key, "#") {
			// Angka baru dianggap nomor halaman bila ikut naik di setiap halaman.
			rise := map[[2]int]int{}
			for _, s := range list {
				for k, n := range pageNumbers(d.pages[s.page].lines[s.line].text()) {
					rise[[2]int{k, n - s.page}]++
				}
			}
			best, token := 0, 0
			for k, n := range rise {
				if n > best || n == best && k[0] < token {
					best, token = n, k[0]
				}
			}
			if best > 1 {
				for _, s := range list {
					l := &d.pages[s.page].lines[s.line]
					v := pageNumbers(l.text())
					if token < len(v) && (rise[[2]int{token, v[token] - s.page}] > 1 || strings.HasSuffix(key, "|#") && v[token] <= s.page+1) {
						l.number, l.numberAt = v[token], token
					}
				}
			} else if strings.HasSuffix(key, "|#") {
				continue
			}
		}
		for _, s := range list {
			pick[mark{s.page, s.line}] = true
		}
	}
	for i, p := range d.pages {
		var keep []pwLine
		for k, l := range p.lines {
			if !pick[mark{i, k}] {
				keep = append(keep, l)
				continue
			}
			if l.y < p.h/2 {
				p.head = append(p.head, l)
			} else {
				p.foot = append(p.foot, l)
			}
		}
		p.lines = keep
		// Garis di bawah kepala halaman atau di atas kaki halaman.
		for _, r := range slices.Clone(p.rules) {
			if r.w() > p.w*0.4 && r.h() < 4 && (len(p.head) > 0 && r.y0 > p.head[len(p.head)-1].y && r.y0-p.head[len(p.head)-1].y < 14) {
				p.headRule = ruleStyle(r, p.headRule != "")
				p.ruleGone(r, false)
			}
		}
	}
	// Logo yang muncul di tempat yang sama di banyak halaman.
	same := func(a, b pdfBox) bool {
		return math.Abs(a.x0-b.x0)+math.Abs(a.y0-b.y0)+math.Abs(a.x1-b.x1)+math.Abs(a.y1-b.y1) < 6
	}
	for i := range d.pages {
		for _, b := range slices.Clone(d.pages[i].pics) {
			if b.y1 > d.pages[i].h*0.2 {
				continue
			}
			n := 0
			for _, p := range d.pages {
				for _, o := range p.pics {
					if same(b, o) {
						n++
						break
					}
				}
			}
			if n < max(2, len(d.pages)/2) {
				continue
			}
			for _, p := range d.pages {
				p.pics = slices.DeleteFunc(p.pics, func(o pdfBox) bool {
					if same(b, o) {
						p.headPics = append(p.headPics, o)
						return true
					}
					return false
				})
			}
		}
	}
}

func romanValue(s string) int {
	for n := 1; n < 100; n++ {
		if roman(n) == strings.ToLower(s) {
			return n
		}
	}
	return 0
}

func pageNumbers(text string) []int {
	if m := reRomanNum.FindStringSubmatch(strings.TrimSpace(text)); m != nil {
		return []int{romanValue(m[1])}
	}
	var out []int
	for _, s := range reAnyNum.FindAllString(text, -1) {
		n, _ := strconv.Atoi(s)
		out = append(out, n)
	}
	return out
}

// margins mencari tepi halaman dari letak tulisannya.
func (d *pwDoc) margins() {
	var x0, x1 []float64
	d.top, d.bottom = 1e9, 0
	wide, tall := d.pages[0].w, d.pages[0].h
	for _, p := range d.pages {
		if math.Abs(p.w-wide) > 3 {
			continue
		}
		top, low := 1e9, 0.0
		for _, l := range p.lines {
			x0, x1 = append(x0, l.x0), append(x1, l.x1)
			top, low = math.Min(top, l.y-upOf(l.marks[0])), math.Max(low, l.y+l.size*0.22)
		}
		for _, t := range p.tables {
			top, low = math.Min(top, t.box.y0), math.Max(low, t.box.y1)
			x0, x1 = append(x0, t.box.x0+t.pad), append(x1, t.box.x1-t.pad)
		}
		for _, b := range p.pics {
			top, low = math.Min(top, b.y0), math.Max(low, b.y1)
		}
		d.top, d.bottom = math.Min(d.top, top), math.Max(d.bottom, low)
	}
	edge := func(v []float64, or float64, high bool) float64 {
		if len(v) == 0 {
			return or
		}
		sort.Float64s(v)
		if high {
			slices.Reverse(v)
		}
		need := max(2, len(v)*3/100)
		for i := range v {
			n := 0
			for _, o := range v[i:] {
				if math.Abs(o-v[i]) < 2.2 {
					n++
				}
			}
			if n >= need {
				return v[i]
			}
		}
		return v[0]
	}
	d.left = edge(x0, 72, false)
	if d.left > wide*0.3 { // cuma ada tulisan di tengah
		d.left = 72
	}
	d.right = edge(x1, wide-72, true)
	for _, l := range x1 {
		if l > d.right+3 && l < wide-20 && len(x1) < 12 {
			d.right = l
		}
	}
	if wide-d.right > math.Max(d.left*1.6, 90) {
		d.right = wide - d.left
	}
	d.top = between(d.top, 10, tall*0.3)
	if d.bottom < tall-90 {
		d.bottom = tall - math.Min(90, math.Max(60, d.top))
	}
	d.headAt, d.footAt = 36, 36
	for _, p := range d.pages {
		if len(p.head) > 0 {
			d.headAt = between(p.head[0].y-upOf(p.head[0].marks[0]), 5, 200)
		}
		if len(p.foot) > 0 {
			l := p.foot[len(p.foot)-1]
			d.footAt = between(p.h-l.y-l.size*0.25, 5, 200)
			d.bottom = math.Min(d.bottom, p.foot[0].y-p.foot[0].size)
		}
	}
}

type pwBand struct {
	y0, y1 float64
	cols   int
	cuts   []float64
}

type pwRow struct {
	y, y0, y1 float64
	on        [][2]float64
}

func (r pwRow) right(x float64) bool {
	return slices.ContainsFunc(r.on, func(s [2]float64) bool { return s[0] > x })
}

// bands mencari bagian halaman yang ditulis dua kolom.
func (p *pwPage) bands(left, right float64) []pwBand {
	whole := []pwBand{{y0: -1e9, y1: 1e9, cols: 1}}
	var rows []pwRow
	for _, l := range p.lines {
		r := pwRow{y: l.y, y0: l.y - l.size, y1: l.y + l.size*0.3}
		for i, m := range l.marks {
			if n := len(r.on); i > 0 && m.x-r.on[n-1][1] < l.size*0.9 {
				r.on[n-1][1] = math.Max(r.on[n-1][1], m.x+m.w)
			} else {
				r.on = append(r.on, [2]float64{m.x, m.x + m.w})
			}
		}
		rows = append(rows, r)
	}
	for _, t := range p.tables {
		rows = append(rows, pwRow{y: t.box.y0, y0: t.box.y0, y1: t.box.y1, on: [][2]float64{{t.box.x0, t.box.x1}}})
	}
	for _, b := range p.pics {
		rows = append(rows, pwRow{y: b.y0, y0: b.y0, y1: b.y1, on: [][2]float64{{b.x0, b.x1}}})
	}
	if len(rows) < 10 {
		return whole
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].y < rows[j].y })
	wide := right - left
	// try menghitung bagian yang benar-benar terbagi oleh celah di cuts.
	try := func(cuts []float64) (out []pwBand, total int) {
		n := len(cuts) + 1
		edges := append(append([]float64{left}, cuts...), right)
		count, width := make([]int, n), make([]float64, n)
		from := 0
		shut := func(to int) {
			// Satu dua baris pendek sesudah semua kolomnya selesai bukan bagian kolom kiri.
			last := to - 1
			for last > from && !rows[last].right(cuts[0]) {
				last--
			}
			if k := to - 1 - last; k > 0 && k < 3 && last > from && rows[last+1].y-rows[last].y > rows[last+1].y1-rows[last+1].y0+6 {
				count[0] -= k
				to = last + 1
			}
			good, sum := true, 0
			for k := range n {
				good = good && count[k] >= 5 && width[k]/float64(max(1, count[k])) > (edges[k+1]-edges[k])*0.6
				sum += count[k]
			}
			if good {
				a, b := -1e9, 1e9
				if from > 0 {
					a = (rows[from-1].y1 + rows[from].y0) / 2
				}
				if to < len(rows) {
					b = (rows[to-1].y1 + rows[to].y0) / 2
				}
				out = append(out, pwBand{y0: a, y1: b, cols: n, cuts: cuts})
				total += sum
			}
			count, width = make([]int, n), make([]float64, n)
		}
		for i, q := range rows {
			cross := false
			part := make([][2]float64, n)
			for _, s := range q.on {
				k := 0
				for c, x := range cuts {
					cross = cross || s[0] < x+3 && s[1] > x-3
					if s[0] > x {
						k = c + 1
					}
				}
				if part[k][1] == 0 {
					part[k] = s
				}
				part[k] = [2]float64{math.Min(part[k][0], s[0]), math.Max(part[k][1], s[1])}
			}
			if cross {
				shut(i)
				from = i + 1
				continue
			}
			for k, s := range part {
				if s[1] > s[0] {
					count[k]++
					width[k] += s[1] - s[0]
				}
			}
		}
		shut(len(rows))
		return out, total
	}
	best, score := []pwBand(nil), 0
	for x := left + wide*0.35; x < left+wide*0.65; x++ {
		if out, total := try([]float64{x}); total > score {
			best, score = out, total
		}
	}
	// Tiga kolom, celahnya di sekitar sepertiga dan dua pertiga halaman.
	free := func(a, b float64) (at float64) {
		most := 0
		for x := left + wide*a; x < left+wide*b; x++ {
			n := 0
			for _, q := range rows {
				if !slices.ContainsFunc(q.on, func(s [2]float64) bool { return s[0] < x+3 && s[1] > x-3 }) {
					n++
				}
			}
			if n > most {
				most, at = n, x
			}
		}
		return at
	}
	if out, total := try([]float64{free(0.25, 0.42), free(0.58, 0.75)}); total > score {
		best, score = out, total
	}
	if score == 0 {
		return whole
	}
	var out []pwBand
	at := -1e9
	for _, b := range best {
		if b.y0 > at+1 {
			out = append(out, pwBand{y0: at, y1: b.y0, cols: 1})
		}
		out = append(out, b)
		at = b.y1
	}
	if at < 1e8 {
		out = append(out, pwBand{y0: at, y1: 1e9, cols: 1})
	}
	return out
}

// flow menyambung isi semua halaman menjadi bagian-bagian dokumen.
func (d *pwDoc) flow() {
	format := func(p *pwPage) (string, int) {
		for _, l := range append(slices.Clone(p.foot), p.head...) {
			if l.number == 0 {
				continue
			}
			if reRomanNum.MatchString(strings.TrimSpace(l.text())) {
				return "lowerRoman", l.number - p.no
			}
			return "decimal", l.number - p.no
		}
		return "", 0
	}
	same := func(a, b *pwPage) bool {
		fa, na := format(a)
		fb, nb := format(b)
		return math.Abs(a.w-b.w) < 3 && math.Abs(a.h-b.h) < 3 && fa == fb && na == nb && len(a.head) == len(b.head) && len(a.foot) == len(b.foot)
	}
	parts := 1
	for i := 1; i < len(d.pages); i++ {
		if !same(d.pages[i-1], d.pages[i]) {
			parts++
		}
	}
	if parts > 4 && parts > len(d.pages)/3 {
		full := same
		same = func(a, b *pwPage) bool { return a.no > 0 && math.Abs(a.w-b.w) < 3 || full(a, b) }
	}
	var now *pwSection
	first := 1 // nomor halaman pertama sebelum diketahui
	for i, p := range d.pages {
		left, right, top, bottom := d.left, d.right, d.top, d.bottom
		if math.Abs(p.w-d.pages[0].w) > 3 || math.Abs(p.h-d.pages[0].h) > 3 { // ukuran halaman lain punya tepi sendiri
			one := &pwDoc{pages: []*pwPage{p}}
			one.margins()
			left, right, top, bottom = one.left, one.right, one.top, one.bottom
		}
		p.box = pdfBox{x0: left, y0: top, x1: right, y1: bottom}
		fresh := i == 0 || !same(d.pages[i-1], p)
		for _, band := range p.bands(left, right) {
			type zone struct{ x0, x1 float64 }
			var zones []zone
			part := func(x float64) int {
				k := 0
				for _, c := range band.cuts {
					if x >= c {
						k++
					}
				}
				return k
			}
			for k := range band.cols {
				zones = append(zones, zone{1e9, -1e9})
				for _, l := range p.lines {
					if l.y > band.y0 && l.y < band.y1 {
						for _, m := range l.marks {
							if part(m.x+m.w/2) == k {
								zones[k].x0, zones[k].x1 = math.Min(zones[k].x0, m.x), math.Max(zones[k].x1, m.x+m.w)
							}
						}
					}
				}
			}
			// Word membuat semua kolom sama lebar, jadi tepinya dirapikan.
			zones[0].x0 = left
			zones[len(zones)-1].x1 = right
			var blocks []pwBlock
			for k, z := range zones {
				in := func(x float64) bool { return part(x) == k }
				var marks []pdfMark
				for _, l := range p.lines {
					if l.y <= band.y0 || l.y > band.y1 {
						continue
					}
					for _, m := range l.marks {
						if in(m.x + m.w/2) {
							marks = append(marks, m)
						}
					}
				}
				var tables []*pwTable
				for _, t := range p.tables {
					if mid := (t.box.y0 + t.box.y1) / 2; mid > band.y0 && mid <= band.y1 && in((t.box.x0+t.box.x1)/2) {
						tables = append(tables, t)
					}
				}
				var pics []pdfBox
				for _, b := range p.pics {
					if mid := (b.y0 + b.y1) / 2; mid > band.y0 && mid <= band.y1 && in((b.x0+b.x1)/2) {
						pics = append(pics, b)
					}
				}
				lines := linesOf(marks)
				from, to := math.Max(top, band.y0), math.Min(bottom, band.y1)
				got := p.region(lines, tables, pics, z.x0, z.x1, from, to, false)
				p.borders(got, z.x0-60, z.x1+60, band.y0, band.y1)
				if k > 0 {
					blocks = stitch(blocks, got, z.x1)
				} else {
					blocks = got
				}
			}
			if len(blocks) == 0 && !fresh {
				continue
			}
			gap := 0.0
			if band.cols > 1 {
				gap = between(zones[1].x0-zones[0].x1, 4, 60)
			}
			if fresh || now == nil || now.cols != band.cols {
				f, off := format(p)
				s := &pwSection{from: i, cols: band.cols, gutter: gap, w: p.w, h: p.h, continuous: !fresh, head: p.head, foot: p.foot, headPics: p.headPics, rule: p.headRule, format: f}
				if fresh && f != "" && p.no+off != first {
					s.start = p.no + off
				}
				if !fresh && now != nil { // kepala dan kaki halamannya meneruskan yang tadi
					s.head, s.foot, s.headPics, s.rule, s.format = now.head, now.foot, now.headPics, now.rule, now.format
				}
				if s.continuous && now != nil && now.to < i {
					// Ganti jumlah kolom tepat di awal halaman.
					s.continuous = false
				}
				d.sections = append(d.sections, s)
				now = s
				now.blocks = blocks
			} else if now.to < i {
				prev := d.pages[i-1]
				now.blocks = d.turn(now.blocks, blocks, prev, right)
			} else {
				now.blocks = append(now.blocks, blocks...)
			}
			now.to, fresh = i, false
		}
		if f, off := format(p); f != "" {
			first = p.no + off + 1
		} else {
			first++
		}
	}
}

// ruleStyle menulis sifat garis Word. Dua garis berdekatan menjadi garis ganda.
func ruleStyle(r pdfBox, twin bool) string {
	kind := "single"
	if twin {
		kind = "double"
	}
	return fmt.Sprintf(`w:val="%s" w:sz="%d" w:color="%s"`, kind, int(between(math.Round(math.Min(r.w(), r.h())*8), 4, 36)), hexOf(r.color[0], r.color[1], r.color[2]))
}

// borders memasang garis mendatar yang berdiri sendiri ke paragraf di atasnya. Garis dan kotak warna yang tersisa
// digambar di belakang tulisan, di tempat yang sama di halamannya.
func (p *pwPage) borders(blocks []pwBlock, x0, x1, y0, y1 float64) {
	var loose []pdfBox
	done := map[int]bool{}
	for i, r := range p.rules {
		if mid := (r.x0 + r.x1) / 2; done[i] || mid < x0 || mid > x1 || r.y0 < y0 || r.y0 >= y1 {
			continue
		}
		var up, low *pwPara
		for _, b := range blocks {
			if b.para == nil || b.para.exact > 0 {
				continue
			}
			if last := b.para.lines; len(last) > 0 && last[len(last)-1].y < r.y1+1 {
				up = b.para
			} else if low == nil && b.para.y0 > r.y0-2 {
				low = b.para
			}
		}
		if r.w() > (x1-x0-120)*0.85 && r.h() < 4 && up != nil && r.y0-up.lines[len(up.lines)-1].y < 26 && r.y0 < up.y1+22 {
			twin := false
			for k, o := range p.rules {
				if k != i && !done[k] && math.Abs(o.y0-r.y0) < 5 && math.Abs(o.x0-r.x0) < 4 && math.Abs(o.x1-r.x1) < 4 {
					twin, done[k] = true, true
				}
			}
			up.bottom, up.gap = ruleStyle(r, twin), math.Max(1, r.y0-up.lines[len(up.lines)-1].y-up.lines[0].size*0.22)
			if low != nil {
				low.before = math.Max(0, low.before-up.gap)
			}
			continue
		}
		if r.w() > (x1-x0-120)*0.85 && r.h() < 4 && low != nil && low.y0-r.y1 < 30 {
			low.top, low.gap = ruleStyle(r, false), math.Max(1, low.y0-r.y1)
			low.before = math.Max(0, low.before-low.gap)
			continue
		}
		loose = append(loose, r)
	}
	for i := range p.fills {
		f := &p.fills[i]
		if f.gone || f.color == [3]int{255, 255, 255} || f.w() < 3 || f.h() < 2 || f.y0 < y0 || f.y0 >= y1 {
			continue
		}
		f.gone = true
		loose = append(loose, *f)
	}
	if len(loose) == 0 || len(loose) > 400 {
		return
	}
	for _, b := range blocks {
		if b.para != nil {
			b.para.shapes = append(loose, b.para.shapes...)
			return
		}
	}
}

// stitch menyambung dua kumpulan blok. Paragraf yang terpotong di antaranya disatukan lagi.
func stitch(a, b []pwBlock, right float64) []pwBlock {
	if len(a) == 0 || len(b) == 0 {
		return append(a, b...)
	}
	p, q := a[len(a)-1].para, b[0].para
	if p != nil && q != nil && len(p.lines) > 0 && len(q.lines) > 0 && p.level == 0 && q.level == 0 && len(p.pics)+len(q.pics) == 0 {
		last, next := p.lines[len(p.lines)-1], q.lines[0]
		wide := 0.0
		for _, l := range p.lines {
			wide = math.Max(wide, l.x1-l.x0)
		}
		full := last.x1-last.x0+last.size*0.2+next.first > wide-2 && len(p.lines) > 1
		flush := next.label == "" && (len(q.lines) == 1 || math.Abs(next.x0-q.lines[1].x0) < 3)
		if full && flush && math.Abs(last.size-next.size) < 0.6 && p.align != "center" && q.align != "center" && p.align != "right" && !last.leader && !next.leader {
			for i := range q.lines {
				p.append(&q.lines[i], 0, false)
			}
			p.lines = append(p.lines, q.lines...)
			return append(a, b[1:]...)
		}
	}
	if p, t := a[len(a)-1].table, b[0].table; p != nil && t != nil && len(p.cols) == len(t.cols) {
		// Tabel yang berlanjut di halaman berikutnya.
		fit := true
		for i := range p.cols {
			fit = fit && math.Abs(p.cols[i]-t.cols[i]) < 3
		}
		if fit {
			from := 0
			if rowText(p.rows[0]) == rowText(t.rows[0]) && rowText(p.rows[0]) != "" {
				from, p.head = 1, true
			}
			if from < len(t.rows) && len(p.rows) > 0 && sameRow(p.rows[len(p.rows)-1], t.rows[from]) {
				// Baris yang terpotong halaman disatukan lagi.
				for i, c := range p.rows[len(p.rows)-1] {
					c.blocks = stitch(c.blocks, t.rows[from][i].blocks, c.box.x1)
				}
				p.high[len(p.high)-1] = 0 // tingginya mengikuti isinya
				from++
			}
			p.rows, p.high = append(p.rows, t.rows[from:]...), append(p.high, t.high[from:]...)
			return append(a, b[1:]...)
		}
	}
	return append(a, b...)
}

// sameRow menandai baris b sebagai lanjutan baris a, yaitu bila ada selnya yang kosong karena isinya sudah habis di a.
func sameRow(a, b []*pwCell) bool {
	if len(a) != len(b) {
		return false
	}
	over := false
	for i := range a {
		if a[i].span != b[i].span || a[i].rows != 1 || b[i].rows != 1 {
			return false
		}
		x, y := rowText(a[i:i+1]) != "", rowText(b[i:i+1]) != ""
		if y && !x {
			return false
		}
		over = over || x && !y
	}
	return over
}

func rowText(row []*pwCell) string {
	var s strings.Builder
	for _, c := range row {
		for _, b := range c.blocks {
			if b.para != nil {
				s.WriteString(b.para.text() + "|")
			}
		}
	}
	return s.String()
}

// turn menyambung isi halaman baru. Halaman yang memang berhenti di tengah diberi batas halaman.
func (d *pwDoc) turn(a, b []pwBlock, prev *pwPage, right float64) []pwBlock {
	if len(a) == 0 || len(b) == 0 {
		return append(a, b...)
	}
	low := 0.0
	switch last := a[len(a)-1]; {
	case last.table != nil:
		low = last.table.box.y1
		if n := len(last.table.rows); n > 0 {
			for _, c := range last.table.rows[n-1] {
				low = c.box.y1
			}
		}
	default:
		low = last.para.y1
	}
	need := 30.0
	if b[0].table != nil {
		need = b[0].table.rows[0][0].box.h() + 4
	} else if p := b[0].para; len(p.lines) > 0 {
		need = p.before + p.lines[0].size*3.4
		if p.level == 1 {
			need = -1e9 // bab baru selalu di halaman baru
		}
	} else if len(p.pics) > 0 {
		need = p.pics[0].box.h() + 10
	}
	if low+need < prev.box.y1-2 {
		if b[0].para != nil {
			b[0].para.page = true
		} else {
			b = append([]pwBlock{{para: &pwPara{page: true, mult: 0.1, align: "left"}}}, b...)
		}
		return append(a, b...)
	}
	return stitch(a, b, right)
}

// Penulis Word

type pwWriter struct {
	d     *pwDoc
	snap  snapper
	shots map[int]image.Image
	order []int
	media [][]byte
	lost  map[string]int
	drawn int
}

func tp(points float64) int { return int(math.Round(points * 20)) }

func (w *pwWriter) shot(pic pwPic) (int, bool) {
	page := w.d.pages[pic.page]
	img, ok := w.shots[pic.page]
	if !ok {
		if len(w.order) > 1 { // cukup dua halaman sekaligus supaya memorinya hemat
			delete(w.shots, w.order[0])
			w.order = w.order[1:]
		}
		if w.snap != nil {
			img, _ = w.snap(pic.page)
		}
		w.shots[pic.page] = img
		w.order = append(w.order, pic.page)
	}
	if img == nil {
		w.lost["gambar"]++
		return 0, false
	}
	b := img.Bounds()
	sx, sy := float64(b.Dx())/page.w, float64(b.Dy())/page.h
	r := image.Rect(b.Min.X+int(pic.box.x0*sx), b.Min.Y+int(pic.box.y0*sy), b.Min.X+int(math.Ceil(pic.box.x1*sx)), b.Min.Y+int(math.Ceil(pic.box.y1*sy))).Intersect(b)
	if r.Dx() < 2 || r.Dy() < 2 {
		return 0, false
	}
	cut := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(cut, cut.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(cut, cut.Bounds(), img, r.Min, draw.Over)
	var out bytes.Buffer
	if jpeg.Encode(&out, cut, &jpeg.Options{Quality: 90}) != nil {
		return 0, false
	}
	w.media = append(w.media, out.Bytes())
	return len(w.media), true
}

func (w *pwWriter) picture(pic pwPic) string {
	n, ok := w.shot(pic)
	if !ok {
		return ""
	}
	w.drawn++
	cx, cy := int(pic.box.w()*12700), int(pic.box.h()*12700)
	name := fmt.Sprintf(`id="%d" name="Gambar %d"`, w.drawn, w.drawn)
	graphic := `<wp:cNvGraphicFramePr><a:graphicFrameLocks xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" noChangeAspect="1"/></wp:cNvGraphicFramePr><a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">` +
		`<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:nvPicPr><pic:cNvPr ` + name + `/><pic:cNvPicPr/></pic:nvPicPr>` +
		fmt.Sprintf(`<pic:blipFill><a:blip r:embed="media%d"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill><pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>`, n, cx, cy) +
		`</pic:pic></a:graphicData></a:graphic>`
	const space = `xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"`
	if !pic.float {
		return fmt.Sprintf(`<w:r><w:drawing><wp:inline %s distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%d" cy="%d"/><wp:docPr %s/>%s</wp:inline></w:drawing></w:r>`, space, cx, cy, name, graphic)
	}
	wrap, behind, gap := "<wp:wrapNone/>", "1", 0
	if pic.wrap > 0 {
		wrap, behind, gap = `<wp:wrapSquare wrapText="bothSides"/>`, "0", int(pic.wrap*12700)
	}
	return fmt.Sprintf(`<w:r><w:drawing><wp:anchor %s distT="0" distB="0" distL="%d" distR="%d" simplePos="0" relativeHeight="%d" behindDoc="%s" locked="0" layoutInCell="1" allowOverlap="1"><wp:simplePos x="0" y="0"/><wp:positionH relativeFrom="column"><wp:posOffset>%d</wp:posOffset></wp:positionH>`+
		`<wp:positionV relativeFrom="paragraph"><wp:posOffset>%d</wp:posOffset></wp:positionV><wp:extent cx="%d" cy="%d"/>%s<wp:docPr %s/>%s</wp:anchor></w:drawing></w:r>`, space, gap, gap, w.drawn, behind, int(pic.dx*12700), int(pic.dy*12700), cx, cy, wrap, name, graphic)
}

// shape menggambar kotak warna di belakang tulisan.
func (w *pwWriter) shape(b pdfBox) string {
	w.drawn++
	cx, cy := int(math.Max(0.5, b.w())*12700), int(math.Max(0.5, b.h())*12700)
	return fmt.Sprintf(`<w:r><mc:AlternateContent><mc:Choice Requires="wps" xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"><w:drawing><wp:anchor xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" distT="0" distB="0" distL="0" distR="0" simplePos="0" relativeHeight="%d" behindDoc="1" locked="0" layoutInCell="0" allowOverlap="1"><wp:simplePos x="0" y="0"/>`+
		`<wp:positionH relativeFrom="page"><wp:posOffset>%d</wp:posOffset></wp:positionH><wp:positionV relativeFrom="page"><wp:posOffset>%d</wp:posOffset></wp:positionV><wp:extent cx="%d" cy="%d"/><wp:wrapNone/><wp:docPr id="%d" name="Kotak %d"/><wp:cNvGraphicFramePr/>`+
		`<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"><wps:wsp><wps:cNvSpPr/><wps:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:ln><a:noFill/></a:ln></wps:spPr><wps:bodyPr/></wps:wsp></a:graphicData></a:graphic></wp:anchor></w:drawing></mc:Choice><mc:Fallback/></mc:AlternateContent></w:r>`,
		w.drawn, int(b.x0*12700), int(b.y0*12700), cx, cy, w.drawn, w.drawn, cx, cy, hexOf(b.color[0], b.color[1], b.color[2]))
}

func (w *pwWriter) props(s pwSpan) string {
	var b strings.Builder
	b.WriteString(`<w:rPr><w:rFonts w:ascii="` + escape(s.font) + `" w:hAnsi="` + escape(s.font) + `" w:cs="` + escape(s.font) + `" w:eastAsia="` + escape(s.font) + `"/>`)
	if s.bold {
		b.WriteString("<w:b/><w:bCs/>")
	}
	if s.italic {
		b.WriteString("<w:i/><w:iCs/>")
	}
	if s.color != [3]int{} {
		b.WriteString(`<w:color w:val="` + hexOf(s.color[0], s.color[1], s.color[2]) + `"/>`)
	}
	b.WriteString(fmt.Sprintf(`<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, half(s.size), half(s.size)))
	if s.under {
		b.WriteString(`<w:u w:val="single"/>`)
	}
	if s.back.ok {
		b.WriteString(`<w:shd w:val="clear" w:color="auto" w:fill="` + hexOf(s.back.c[0], s.back.c[1], s.back.c[2]) + `"/>`)
	}
	switch s.raise {
	case 1:
		b.WriteString(`<w:vertAlign w:val="superscript"/>`)
	case -1:
		b.WriteString(`<w:vertAlign w:val="subscript"/>`)
	}
	return b.String() + "</w:rPr>"
}

var fromLigature = strings.NewReplacer("ﬁ", "fi", "ﬂ", "fl", "ﬀ", "ff", "ﬃ", "ffi", "ﬄ", "ffl", "\ufffd", "", "\u00ad", "", "\uf0b7", "•", "\uf0a7", "▪", "\uf0d8", "›", "\uf0fc", "✓", "\uf02d", "-")

func (w *pwWriter) span(s pwSpan) string {
	pr := w.props(s)
	if s.field != "" {
		return `<w:r>` + pr + `<w:fldChar w:fldCharType="begin"/></w:r><w:r>` + pr + `<w:instrText xml:space="preserve"> ` + s.field + ` </w:instrText></w:r><w:r>` + pr + `<w:fldChar w:fldCharType="separate"/></w:r><w:r>` + pr + `<w:t>` + escape(s.text) + `</w:t></w:r><w:r>` + pr + `<w:fldChar w:fldCharType="end"/></w:r>`
	}
	var b strings.Builder
	for i, part := range strings.Split(s.text, "\t") {
		if i > 0 {
			b.WriteString("<w:r>" + pr + "<w:tab/></w:r>")
		}
		if part = fromLigature.Replace(part); part != "" {
			b.WriteString(`<w:r>` + pr + `<w:t xml:space="preserve">` + escape(part) + `</w:t></w:r>`)
		}
	}
	return b.String()
}

func (w *pwWriter) para(p *pwPara, section string) string {
	var b strings.Builder
	b.WriteString("<w:p><w:pPr>")
	if p.level > 0 {
		b.WriteString("<w:keepNext/>")
	}
	if p.page {
		b.WriteString("<w:pageBreakBefore/>")
	}
	if p.top != "" || p.bottom != "" {
		b.WriteString("<w:pBdr>")
		gap := int(between(p.gap, 1, 30))
		if p.top != "" {
			b.WriteString(fmt.Sprintf(`<w:top %s w:space="%d"/>`, p.top, gap))
		}
		if p.bottom != "" {
			b.WriteString(fmt.Sprintf(`<w:bottom %s w:space="%d"/>`, p.bottom, gap))
		}
		b.WriteString("</w:pBdr>")
	}
	if len(p.tabs) > 0 {
		seen := map[int]bool{}
		sort.SliceStable(p.tabs, func(i, j int) bool { return p.tabs[i].at < p.tabs[j].at })
		b.WriteString("<w:tabs>")
		for _, t := range p.tabs {
			at := tp(t.at)
			if seen[at] || at <= 0 {
				continue
			}
			seen[at] = true
			kind, lead := "left", ""
			if t.kind != "" {
				kind = t.kind
			}
			if t.leader {
				lead = ` w:leader="dot"`
			}
			b.WriteString(fmt.Sprintf(`<w:tab w:val="%s"%s w:pos="%d"/>`, kind, lead, at))
		}
		b.WriteString("</w:tabs>")
	}
	mult := p.mult
	if mult == 0 {
		mult = 1
	}
	if p.page {
		p.before = math.Min(p.before, 300)
	}
	if p.exact > 0 {
		b.WriteString(fmt.Sprintf(`<w:spacing w:before="0" w:after="0" w:line="%d" w:lineRule="exact"/>`, max(20, tp(p.exact))))
	} else {
		b.WriteString(fmt.Sprintf(`<w:spacing w:before="%d" w:after="%d" w:line="%d" w:lineRule="auto"/>`, tp(p.before), tp(p.after), max(20, int(math.Round(mult*240)))))
	}
	if p.left != 0 || p.right != 0 || p.first != 0 {
		b.WriteString(fmt.Sprintf(`<w:ind w:left="%d" w:right="%d"`, tp(p.left), tp(p.right)))
		if p.first < 0 {
			b.WriteString(fmt.Sprintf(` w:hanging="%d"`, tp(-p.first)))
		} else if p.first > 0 {
			b.WriteString(fmt.Sprintf(` w:firstLine="%d"`, tp(p.first)))
		}
		b.WriteString("/>")
	}
	b.WriteString(`<w:jc w:val="` + p.align + `"/>`)
	if p.level > 0 {
		b.WriteString(`<w:outlineLvl w:val="` + strconv.Itoa(p.level-1) + `"/>`)
	}
	if len(p.spans) > 0 {
		b.WriteString(w.props(p.spans[0]))
	}
	b.WriteString(section + "</w:pPr>")
	for _, c := range p.shapes {
		b.WriteString(w.shape(c))
	}
	for i, pic := range p.pics {
		if pic.float {
			b.WriteString(w.picture(pic))
		} else {
			if i > 0 {
				b.WriteString(`<w:r><w:t xml:space="preserve">  </w:t></w:r>`)
			}
			b.WriteString(w.picture(pic))
		}
	}
	for i, s := range p.spans {
		if i == len(p.spans)-1 {
			s.text = strings.TrimRight(s.text, " ")
		}
		b.WriteString(w.span(s))
	}
	return b.String() + "</w:p>"
}

func (w *pwWriter) table(t *pwTable, left float64) string {
	var widths []float64
	total := 0.0
	for i := 0; i+1 < len(t.cols); i++ {
		widths = append(widths, t.cols[i+1]-t.cols[i])
		total += widths[i]
	}
	color := hexOf(t.color[0], t.color[1], t.color[2])
	line := `w:val="single" w:sz="4" w:space="0" w:color="` + color + `"`
	var b strings.Builder
	b.WriteString(fmt.Sprintf(`<w:tbl><w:tblPr><w:tblW w:w="%d" w:type="dxa"/><w:tblInd w:w="%d" w:type="dxa"/><w:tblLayout w:type="fixed"/><w:tblCellMar><w:left w:w="%d" w:type="dxa"/><w:right w:w="%d" w:type="dxa"/></w:tblCellMar></w:tblPr><w:tblGrid>`, tp(total), tp(t.cols[0]-left), tp(t.pad), tp(t.pad)))
	for _, v := range widths {
		b.WriteString(fmt.Sprintf(`<w:gridCol w:w="%d"/>`, tp(v)))
	}
	b.WriteString("</w:tblGrid>")
	for r, row := range t.rows {
		b.WriteString(`<w:tr><w:trPr>`)
		if h := t.high[r] - 0.6; h > 2 && h < 300 {
			b.WriteString(fmt.Sprintf(`<w:trHeight w:val="%d" w:hRule="atLeast"/>`, tp(h)))
		}
		if r == 0 && t.head {
			b.WriteString("<w:tblHeader/>")
		}
		b.WriteString("</w:trPr>")
		for _, c := range row {
			wide := 0.0
			for k := c.col; k < c.col+c.span && k < len(widths); k++ {
				wide += widths[k]
			}
			b.WriteString(fmt.Sprintf(`<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/>`, tp(wide)))
			if c.span > 1 {
				b.WriteString(fmt.Sprintf(`<w:gridSpan w:val="%d"/>`, c.span))
			}
			if c.rows > 1 {
				if c.lanjut {
					b.WriteString("<w:vMerge/>")
				} else {
					b.WriteString(`<w:vMerge w:val="restart"/>`)
				}
			}
			sides := map[string]string{}
			for i, name := range []string{"top", "left", "bottom", "right"} {
				if c.edge[i] {
					sides[name] = line
				}
			}
			if c.bar != "" {
				sides["left"] = c.bar
			}
			b.WriteString(borders("tcBorders", sides))
			if c.fill.ok {
				b.WriteString(`<w:shd w:val="clear" w:color="auto" w:fill="` + hexOf(c.fill.c[0], c.fill.c[1], c.fill.c[2]) + `"/>`)
			}
			if c.middle {
				b.WriteString(`<w:vAlign w:val="center"/>`)
			}
			b.WriteString("</w:tcPr>")
			filled := false
			for _, k := range c.blocks {
				if k.para != nil {
					b.WriteString(w.para(k.para, ""))
					filled = true
				}
			}
			if !filled {
				b.WriteString(`<w:p><w:pPr><w:spacing w:before="0" w:after="0" w:line="240" w:lineRule="auto"/></w:pPr></w:p>`)
			}
			b.WriteString("</w:tc>")
		}
		b.WriteString("</w:tr>")
	}
	return b.String() + "</w:tbl>"
}

// side menulis kepala atau kaki halaman. Nomor halamannya menjadi nomor otomatis Word.
func (w *pwWriter) side(s *pwSection, tag string) string {
	lines, page := s.head, w.d.pages[s.from]
	if tag == "ftr" {
		lines = s.foot
	}
	var b strings.Builder
	b.WriteString(xmlHead + "<w:" + tag + " " + wordSpaces + ">")
	groups := [][]pwLine{}
	for _, l := range lines {
		if n := len(groups); n > 0 && math.Abs(groups[n-1][0].y-l.y) < 2 {
			groups[n-1] = append(groups[n-1], l)
		} else {
			groups = append(groups, []pwLine{l})
		}
	}
	at := 0.0
	for i, g := range groups {
		l := g[0]
		for _, o := range g[1:] {
			l.marks = append(slices.Clone(l.marks), o.marks...)
		}
		sort.SliceStable(l.marks, func(i, j int) bool { return l.marks[i].x < l.marks[j].x })
		l.x0, l.x1 = l.marks[0].x, l.marks[len(l.marks)-1].x+l.marks[len(l.marks)-1].w
		l.label, l.textX = "", l.x0
		p := shape([]pwLine{l}, page.box.x0, page.box.x1, false)
		if n := len(p.tabs); p.align == "left" && n > 0 && l.x1 > page.box.x1-page.w*0.12 && !p.tabs[n-1].leader {
			p.tabs[n-1] = pwTab{at: l.x1 - page.box.x0, kind: "right"} // tulisan di ujung kanan
		}
		p.level, p.mult = 0, 1
		if y := l.y - upOf(l.marks[0]); i > 0 {
			p.before = between(y-at, 0, 100)
		}
		at = l.y - upOf(l.marks[0]) + singleOf(l.marks[0].font.face, l.size)
		for _, o := range g {
			if o.number > 0 {
				p.spans = numbered(p.spans, o, s.format, len(w.d.pages))
			}
		}
		if i == 0 && tag == "hdr" {
			for _, c := range s.headPics {
				p.pics = append(p.pics, pwPic{box: c, page: s.from, float: true, dx: c.x0 - page.box.x0, dy: c.y0 - (l.y - upOf(l.marks[0]))})
			}
		}
		if i == len(groups)-1 && tag == "hdr" && s.rule != "" {
			p.bottom, p.gap = s.rule, 3
		}
		b.WriteString(w.para(p, ""))
	}
	if len(groups) == 0 {
		p := &pwPara{align: "left", mult: 1}
		if tag == "hdr" {
			for _, c := range s.headPics {
				p.pics = append(p.pics, pwPic{box: c, page: s.from, float: true, dx: c.x0 - page.box.x0, dy: c.y0 - w.d.headAt})
			}
		}
		b.WriteString(w.para(p, ""))
	}
	return b.String() + "</w:" + tag + ">"
}

// numbered mengganti angka halaman dengan nomor otomatis.
func numbered(spans []pwSpan, l pwLine, format string, count int) []pwSpan {
	want, skip := l.number, l.numberAt
	var out []pwSpan
	done := false
	for _, x := range spans {
		text := x.text
		var loc []int
		if !done && want > 0 {
			if format == "lowerRoman" {
				if i := strings.Index(strings.ToLower(text), roman(want)); i >= 0 {
					loc = []int{i, i + len(roman(want))}
				}
			} else {
				for _, m := range reAnyNum.FindAllStringIndex(text, -1) {
					if skip == 0 && text[m[0]:m[1]] == strconv.Itoa(want) {
						loc = m
						break
					}
					skip--
				}
			}
		}
		if loc == nil {
			out = append(out, x)
			continue
		}
		done = true
		a, n, b := x, x, x
		a.text, n.text, b.text = text[:loc[0]], text[loc[0]:loc[1]], text[loc[1]:]
		if n.field = "PAGE"; a.text != "" {
			out = append(out, a)
		}
		out = append(out, n)
		if m := reAnyNum.FindStringIndex(b.text); m != nil && b.text[m[0]:m[1]] == strconv.Itoa(count) {
			c, e := b, b
			c.text, e.text, e.field = b.text[:m[0]], b.text[m[0]:m[1]], "NUMPAGES"
			out = append(out, c, e)
			b.text = b.text[m[1]:]
		}
		if b.text != "" {
			out = append(out, b)
		}
	}
	return out
}

func (w *pwWriter) section(s *pwSection, n int) string {
	p := w.d.pages[s.from]
	var b strings.Builder
	b.WriteString("<w:sectPr>")
	b.WriteString(fmt.Sprintf(`<w:headerReference w:type="default" r:id="header%d"/><w:footerReference w:type="default" r:id="footer%d"/>`, n, n))
	if s.continuous {
		b.WriteString(`<w:type w:val="continuous"/>`)
	}
	turn := ""
	if s.w > s.h {
		turn = ` w:orient="landscape"`
	}
	b.WriteString(fmt.Sprintf(`<w:pgSz w:w="%d" w:h="%d"%s/>`, tp(s.w), tp(s.h), turn))
	b.WriteString(fmt.Sprintf(`<w:pgMar w:top="%d" w:right="%d" w:bottom="%d" w:left="%d" w:header="%d" w:footer="%d" w:gutter="0"/>`, tp(p.box.y0), tp(s.w-p.box.x1), tp(math.Max(10, s.h-p.box.y1-12)), tp(p.box.x0), tp(w.d.headAt), tp(w.d.footAt)))
	if s.format != "" || s.start > 0 {
		b.WriteString(`<w:pgNumType`)
		if s.format == "lowerRoman" {
			b.WriteString(` w:fmt="lowerRoman"`)
		}
		if s.start > 0 {
			b.WriteString(fmt.Sprintf(` w:start="%d"`, s.start))
		}
		b.WriteString("/>")
	}
	if s.cols > 1 {
		b.WriteString(fmt.Sprintf(`<w:cols w:num="%d" w:space="%d"/>`, s.cols, tp(s.gutter)))
	} else {
		b.WriteString(`<w:cols w:space="720"/>`)
	}
	return b.String() + "</w:sectPr>"
}

func (w *pwWriter) write() ([]byte, error) {
	var body strings.Builder
	for i, s := range w.d.sections {
		left := w.d.pages[s.from].box.x0
		last := i == len(w.d.sections)-1
		for k, b := range s.blocks {
			end := k == len(s.blocks)-1 && !last
			// Gambar mengambang dihitung dari atas paragrafnya, jadi jarak atasnya dipindah ke paragraf sebelumnya.
			if k+1 < len(s.blocks) && b.para != nil {
				if n := s.blocks[k+1].para; n != nil && n.before > 0 && !n.page && slices.ContainsFunc(n.pics, func(c pwPic) bool { return c.float }) {
					b.para.after, n.before = b.para.after+n.before, 0
				}
			}
			if b.table != nil {
				x0 := left
				if s.cols > 1 {
					// Dihitung dari tepi kolomnya sendiri.
					wide := w.d.pages[s.from].box.w() / float64(s.cols)
					x0 += math.Floor((b.table.box.x0-left+8)/wide) * wide
				}
				body.WriteString(w.table(b.table, x0))
				if k+1 < len(s.blocks) && s.blocks[k+1].table != nil {
					body.WriteString(`<w:p><w:pPr><w:spacing w:before="0" w:after="0" w:line="120" w:lineRule="exact"/></w:pPr></w:p>`)
				}
				if k == len(s.blocks)-1 && last {
					body.WriteString(`<w:p><w:pPr><w:spacing w:before="0" w:after="0" w:line="20" w:lineRule="exact"/></w:pPr></w:p>`)
				}
			} else {
				part := ""
				if end {
					part = w.section(s, i+1)
				}
				body.WriteString(w.para(b.para, part))
				continue
			}
			if end {
				body.WriteString(`<w:p><w:pPr><w:spacing w:before="0" w:after="0" w:line="20" w:lineRule="exact"/>` + w.section(s, i+1) + `</w:pPr></w:p>`)
			}
		}
		if len(s.blocks) == 0 && !last {
			body.WriteString(`<w:p><w:pPr>` + w.section(s, i+1) + `</w:pPr></w:p>`)
		}
	}
	tail := ""
	if n := len(w.d.sections); n > 0 {
		tail = w.section(w.d.sections[n-1], n)
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	types, links := "", ""
	add := func(name, kind, data string) {
		if kind != "" {
			types += `<Override PartName="/` + name + `" ContentType="application/vnd.openxmlformats-` + kind + `+xml"/>`
		}
		if f, err := z.Create(name); err == nil {
			_, _ = f.Write([]byte(data))
		}
	}
	link := func(id, kind, target string) {
		links += `<Relationship Id="` + id + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/` + kind + `" Target="` + target + `"/>`
	}
	const word = "officedocument.wordprocessingml."
	sides := map[string]string{}
	for i, s := range w.d.sections {
		for tag, part := range map[string]string{"hdr": "header", "ftr": "footer"} {
			sides[part+strconv.Itoa(i+1)] = w.side(s, tag)
		}
	}
	add("word/document.xml", word+"document.main", xmlHead+`<w:document `+wordSpaces+`><w:body>`+body.String()+tail+`</w:body></w:document>`)
	font := "Times New Roman"
	size := 12.0
	votes := map[string]int{}
	for _, s := range w.d.sections {
		for _, b := range s.blocks {
			if b.para == nil {
				continue
			}
			for _, x := range b.para.spans {
				votes[x.font+"|"+strconv.FormatFloat(x.size, 'f', 1, 64)] += len(x.text)
			}
		}
	}
	most := 0
	for k, n := range votes {
		if n > most {
			a, b, _ := strings.Cut(k, "|")
			most, font = n, a
			size, _ = strconv.ParseFloat(b, 64)
		}
	}
	add("word/styles.xml", word+"styles", xmlHead+`<w:styles `+wordSpaces+`><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="`+escape(font)+`" w:hAnsi="`+escape(font)+`" w:eastAsia="`+escape(font)+`" w:cs="`+escape(font)+`"/>`+
		fmt.Sprintf(`<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, half(size), half(size))+`<w:lang w:val="id-ID" w:eastAsia="id-ID" w:bidi="ar-SA"/></w:rPr></w:rPrDefault><w:pPrDefault/></w:docDefaults>`+
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style></w:styles>`)
	link("styles", "styles", "styles.xml")
	add("word/settings.xml", word+"settings", xmlHead+`<w:settings `+wordSpaces+`><w:zoom w:percent="100"/><w:defaultTabStop w:val="720"/><w:characterSpacingControl w:val="doNotCompress"/>`+
		`<w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="15"/></w:compat></w:settings>`)
	link("settings", "settings", "settings.xml")
	media := ""
	for i, data := range w.media {
		name := "media/gambar" + strconv.Itoa(i+1) + ".jpeg"
		add("word/"+name, "", string(data))
		media += `<Relationship Id="media` + strconv.Itoa(i+1) + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="` + name + `"/>`
	}
	const rels = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
	for name, data := range sides {
		add("word/"+name+".xml", word+name[:6], data)
		link(name, name[:6], name+".xml")
		if strings.Contains(data, `r:embed="media`) {
			add("word/_rels/"+name+".xml.rels", "", xmlHead+rels+media+`</Relationships>`)
		}
	}
	add("word/_rels/document.xml.rels", "", xmlHead+rels+links+media+`</Relationships>`)
	now := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	add("docProps/core.xml", "package.core-properties", xmlHead+`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><dc:creator>MhyAi</dc:creator><dcterms:created xsi:type="dcterms:W3CDTF">`+now+`</dcterms:created></cp:coreProperties>`)
	add("_rels/.rels", "", xmlHead+rels+`<Relationship Id="doc" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>`+
		`<Relationship Id="core" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/></Relationships>`)
	add("[Content_Types].xml", "", xmlHead+`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="jpeg" ContentType="image/jpeg"/>`+types+`</Types>`)
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
