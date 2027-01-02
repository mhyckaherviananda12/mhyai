package engine

import (
	"bytes"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-pdf/fpdf"
)

// Menata isi berkas Word menjadi halaman PDF. Semua isi dipotong menjadi lempengan, yaitu satu baris tulisan atau satu
// baris tabel, lalu ditumpuk dari atas ke bawah dan dipindah ke halaman berikutnya bila tidak muat.

// slab adalah satu lempengan. Jaraknya dalam milimeter.
type slab struct {
	before, h, after float64
	least            float64 // tinggi terkecil bila boleh dipenggal
	draw             func(x, y float64)
	keep             bool // jangan berpisah dari lempengan berikutnya
	blank            bool // paragraf kosong
	brk, turn        byte // pindah ke halaman p atau kolom c yang baru, sebelum dan sesudahnya
	notes            []string
	head             []slab // baris judul tabel yang diulang di halaman baru
	split            func(room float64) (slab, slab, bool)
}

type dxItem struct {
	kind     byte // t teks, s spasi, T tab, n baris baru, p halaman baru, c kolom baru, g gambar, a jangkar
	text     string
	look     dxType
	w        float64
	up, down float64
	brk      bool // boleh pindah baris sesudahnya
	fill     bool // titik-titik di dalam tab
	draw     func(x, y float64)
	note     string
	field    string
	link     string
	float    *dxShape
}

type dxLine struct {
	items       []dxItem
	x, room     float64
	width       float64
	up, down, h float64
	skip        float64
	end         bool
	brk, turn   byte // pindah sebelum dan sesudah baris ini
}

type dxShape struct {
	w, h   float64
	draw   func(x, y float64)
	anchor *xnode // kosong bila menyatu dengan tulisan
	wrap   string // kosong bila tulisannya tidak menghindar
}

type dxRect struct{ x, y, w, h float64 }

// dxPlace adalah tempat menulis. Letaknya hanya diketahui di badan halaman dan kepala halaman.
type dxPlace struct {
	known  bool
	x, y   float64
	floats *[]dxRect
}

type dxSection struct {
	props        *xnode
	blocks       []*xnode
	heads, foots map[string]string
}

type dxField struct {
	code  string
	shown bool // sudah melewati pemisah
	own   bool // angkanya dihitung di sini
}

type dxDraw struct {
	f       *dxFile
	pdf     *fpdf.Fpdf
	has     map[string]bool
	wide    map[string]float64
	math    *sheet
	fields  []dxField
	part    string
	noteNo  map[string]int
	current int // nomor catatan kaki yang sedang ditulis

	w, h                   float64
	sec                    *dxSection
	page, number, total    int
	format                 string
	x, y, top, bottom      float64
	cols                   int
	colW, colGap           float64
	col                    int
	colTop, colEnd, colLow float64
	full                   float64
	fresh, hard            bool // belum ada isi di kolom ini, dan halamannya sengaja dimulai baru
	floats                 []dxRect
	notes                  []string
	noteH                  float64
	endList                []string
	prev                   *xnode
	marks                  int
	pages                  int
	ending                 bool // sedang menata blok terakhir
}

var faceUp = map[string][2]float64{"serif": {0.933, 0.216}, "sans": {0.938, 0.212}, "halus": {0.952, 0.269}, "kode": {0.833, 0.3}, "rumus": {0.8, 0.25}}

func (d *dxDraw) font(face, style string, size float64) {
	if face == "kode" {
		style = ""
	}
	if face == "rumus" && style == "BI" {
		style = "B"
	}
	if !d.has[face+style] {
		d.has[face+style] = true
		if data, err := fontFiles.ReadFile("huruf/" + face + style + ".ttf"); err == nil {
			d.pdf.AddUTF8FontFromBytes(face, style, data)
		}
	}
	d.pdf.SetFont(face, style, size)
}

func (d *dxDraw) measure(t dxType, s string) float64 {
	key := t.face + t.style + "|" + s
	w, ok := d.wide[key]
	if !ok {
		d.font(t.face, t.style, 100)
		w = d.pdf.GetStringWidth(s) / 100
		d.wide[key] = w
	}
	return w * t.size
}

// Isi paragraf

func (d *dxDraw) hidden() bool {
	for _, f := range d.fields {
		if !f.shown || f.own {
			return true
		}
	}
	return false
}

func (d *dxDraw) add(out *[]dxItem, t dxType, text, link string) {
	if text == "" {
		return
	}
	if t.symbol != "" {
		text = fromSymbol(t.symbol, text)
	}
	if t.caps {
		text = strings.ToUpper(text)
	}
	if t.small {
		// Huruf kapital kecil.
		for len(text) > 0 {
			first, _ := utf8.DecodeRuneInString(text)
			low := unicode.IsLower(first)
			n := strings.IndexFunc(text, func(c rune) bool { return unicode.IsLower(c) != low })
			if n < 0 {
				n = len(text)
			}
			u := t
			if u.small = false; low {
				u.size *= 0.8
			}
			d.add(out, u, strings.ToUpper(text[:n]), link)
			text = text[n:]
		}
		return
	}
	m := faceUp[t.face]
	put := func(s string, t dxType, brk bool) {
		if s == "" {
			return
		}
		up, down := m[0]*t.size*pt, m[1]*t.size*pt
		*out = append(*out, dxItem{kind: 't', text: s, look: t, w: d.measure(t, s), up: math.Max(0, up+t.raise*t.size*pt), down: math.Max(0, down-t.raise*t.size*pt), brk: brk, link: link})
	}
	var word []rune
	flush := func(brk bool) {
		put(string(word), t, brk)
		word = word[:0]
	}
	list := []rune(text)
	for i, c := range list {
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\u2003' || c == '\u2002' || c == '\u3000':
			flush(false)
			*out = append(*out, dxItem{kind: 's', text: " ", look: t, w: d.measure(t, " "), up: m[0] * t.size * pt, down: m[1] * t.size * pt, brk: true, link: link})
			continue
		case c == '\u00a0' || c == '\u202f' || c == '\u2009':
			c = ' '
		case c == '\u2011' || c == '\u2010' || c == '\u2043':
			c = '-'
		case c == '\u00ad' || c == '\u200b' || c == '\u200c' || c == '\u200d' || c == '\ufeff' || c == '\u200e' || c == '\u200f' || c == '\ufe0f':
			continue
		case c == '\u2713' || c == '\u2714' || c == '\u2705' || c == '\u2611':
			c = '✓'
		case c == '\u2610' || c == '\u25a1':
			c = '□'
		case c == '\u25e6':
			c = '○'
		case c == '\u25a0' || c == '\u25fc':
			c = '▪'
		}
		if glyphs[c] {
			word = append(word, c)
			if (c == '-' || c == '–' || c == '—' || c == '/') && len(word) > 1 && i+1 < len(list) && (unicode.IsLetter(list[i+1]) || c != '/' && c != '-' && unicode.IsDigit(list[i+1])) {
				flush(true)
			}
			continue
		}
		if mathGlyphs[c] {
			flush(false)
			u := t
			u.face, u.style = "rumus", ""
			put(string(c), u, false)
			continue
		}
		if unicode.IsPrint(c) && c < 0xE000 {
			d.f.lost["huruf"]++
		}
	}
	flush(false)
}

// walk mengumpulkan isi paragraf menjadi deretan potongan.
func (d *dxDraw) walk(n *xnode, base xstack, link string, out *[]dxItem) {
	for _, k := range n.kids {
		switch k.name {
		case "r":
			d.run(k, base, link, out)
		case "hyperlink":
			to := link
			if u := d.f.links(d.part)[k.get("r:id")]; strings.HasPrefix(u, "http") || strings.HasPrefix(u, "mailto:") {
				to = u
			}
			d.walk(k, base, to, out)
		case "ins", "smartTag", "sdt", "sdtContent", "customXml", "bdo", "dir", "moveTo":
			d.walk(k, base, link, out)
		case "fldSimple":
			if own := ownField(k.get("instr")); own != "" {
				if r := k.kid("r"); r != nil {
					base = d.f.runOf(base, r)
				}
				d.field(own, d.f.typeOf(base), out)
			} else {
				d.walk(k, base, link, out)
			}
		case "oMath", "oMathPara":
			if d.hidden() {
				continue
			}
			st := 1
			if k.name == "oMathPara" {
				st = 0
			}
			for _, line := range mathOf(k) {
				box := d.mathSheet().mathBox(parseMath(line), d.f.typeOf(base).size, st)
				look := d.f.typeOf(base)
				*out = append(*out, dxItem{kind: 'g', w: box.w, up: box.up, down: box.down, draw: func(x, y float64) {
					d.ink(look.color)
					box.draw(x, y)
				}})
				if st == 0 && k.name == "oMathPara" && line != "" && len(mathOf(k)) > 1 {
					*out = append(*out, dxItem{kind: 'n'})
				}
			}
		}
	}
}

func (d *dxDraw) mathSheet() *sheet {
	if d.math == nil {
		for _, style := range []string{"", "B", "I", "BI"} {
			d.pdf.SetFont("Courier", "", 10)
			if data, err := fontFiles.ReadFile("huruf/serif" + style + ".ttf"); err == nil {
				d.pdf.AddUTF8FontFromBytes("isi", style, data)
			}
			if style != "BI" {
				d.font("rumus", style, 10)
			}
		}
		d.math = &sheet{pdf: d.pdf, l: layout{font: "serif", size: 12, space: 1, columns: 1}, lead: pdfLead, lines: map[string]float64{}}
	}
	return d.math
}

func ownField(code string) string {
	f := strings.Fields(strings.ToUpper(code))
	if len(f) > 0 && (f[0] == "PAGE" || f[0] == "NUMPAGES" || f[0] == "SECTIONPAGES") {
		return f[0]
	}
	return ""
}

func (d *dxDraw) field(name string, t dxType, out *[]dxItem) {
	text := countAs(d.format, d.number)
	if name != "PAGE" {
		text = strconv.Itoa(max(d.total, 1))
	}
	from := len(*out)
	d.add(out, t, text, "")
	for i := from; i < len(*out); i++ {
		(*out)[i].field = name
	}
}

func (d *dxDraw) run(r *xnode, base xstack, link string, out *[]dxItem) {
	stack := d.f.runOf(base, r)
	if stack.kid("vanish").yes() || stack.kid("webHidden").yes() && len(d.fields) == 0 {
		return
	}
	t := d.f.typeOf(stack)
	d.content(r, stack, t, link, out)
}

func (d *dxDraw) content(r *xnode, stack xstack, t dxType, link string, out *[]dxItem) {
	blank := dxItem{look: t, up: faceUp[t.face][0] * t.size * pt, down: faceUp[t.face][1] * t.size * pt}
	for _, k := range r.kids {
		switch k.name {
		case "fldChar":
			switch k.get("fldCharType") {
			case "begin":
				d.fields = append(d.fields, dxField{})
			case "separate":
				if n := len(d.fields); n > 0 {
					d.fields[n-1].shown = true
					if own := ownField(d.fields[n-1].code); own != "" {
						d.fields[n-1].own = false
						if !d.hidden() {
							d.field(own, t, out)
						}
						d.fields[n-1].own = true
					}
				}
			case "end":
				if n := len(d.fields); n > 0 {
					last := d.fields[n-1]
					d.fields = d.fields[:n-1]
					if own := ownField(last.code); own != "" && !last.shown && !d.hidden() {
						d.field(own, t, out)
					}
				}
			}
			continue
		case "instrText":
			if n := len(d.fields); n > 0 && !d.fields[n-1].shown {
				d.fields[n-1].code += k.text
			}
			continue
		}
		if d.hidden() {
			continue
		}
		switch k.name {
		case "t":
			d.add(out, t, k.text, link)
		case "noBreakHyphen":
			d.add(out, t, "-", link)
		case "sym":
			u := t
			u.symbol = clip(strings.ToLower(k.get("font")), 3)
			if c, err := strconv.ParseUint(k.get("char"), 16, 32); err == nil {
				d.add(out, u, string(rune(c)), link)
			}
		case "tab", "ptab":
			it := blank
			it.kind, it.text, it.brk = 'T', k.get("alignment"), true
			*out = append(*out, it)
		case "br", "cr":
			it := blank
			switch it.kind = 'n'; k.get("type") {
			case "page":
				it.kind = 'p'
			case "column":
				it.kind = 'c'
			}
			*out = append(*out, it)
		case "footnoteReference", "endnoteReference":
			id := k.get("id")
			if k.name == "endnoteReference" {
				id = "akhir " + id
			}
			if d.noteNo[id] == 0 {
				d.noteNo[id] = len(d.noteNo) + 1
				if strings.HasPrefix(id, "akhir ") {
					d.endList = append(d.endList, id)
				}
			}
			from := len(*out)
			if k.get("customMarkFollows") == "" {
				if t.raise == 0 {
					t.raise, t.size = 0.35, t.size*0.65
				}
				d.add(out, t, strconv.Itoa(d.noteNo[id]), link)
			}
			if from < len(*out) && !strings.HasPrefix(id, "akhir ") {
				(*out)[from].note = id
			}
		case "footnoteRef", "endnoteRef":
			if t.raise == 0 {
				t.raise, t.size = 0.35, t.size*0.65
			}
			d.add(out, t, strconv.Itoa(d.current), "")
		case "AlternateContent":
			pick := k.kid("Choice")
			if req := pick.get("Requires"); req != "wps" && req != "wpg" && req != "wpc" && req != "w14" && req != "wp14" && k.kid("Fallback") != nil || pick == nil {
				pick = k.kid("Fallback")
			}
			if pick != nil {
				d.content(pick, stack, t, link, out)
			}
		case "drawing", "pict", "object":
			for _, s := range d.shapes(k) {
				if s.anchor != nil {
					*out = append(*out, dxItem{kind: 'a', float: &s})
				} else {
					*out = append(*out, dxItem{kind: 'g', w: s.w, up: s.h, brk: true, draw: func(x, y float64) { s.draw(x, y-s.h) }, link: link})
				}
			}
		}
	}
}

func (d *dxDraw) ink(c ink) {
	d.pdf.SetTextColor(c.c[0], c.c[1], c.c[2])
}

// Paragraf

type dxTab struct {
	at     float64
	kind   string
	leader bool
	custom bool
}

func (d *dxDraw) tabs(p xstack) []dxTab {
	set := map[int]dxTab{}
	for _, n := range p {
		for _, t := range n.kid("tabs").children() {
			at := int(t.num("pos"))
			if t.get("val") == "clear" {
				delete(set, at)
				continue
			}
			lead := t.get("leader")
			set[at] = dxTab{float64(at) * twip, t.get("val"), lead != "" && lead != "none", true}
		}
	}
	out := make([]dxTab, 0, len(set))
	for _, t := range set {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].at < out[j].at })
	return out
}

func penOf(n *xnode) (w float64, c ink, kind string) {
	kind = n.get("val")
	if n == nil || kind == "nil" || kind == "none" || kind == "" {
		return 0, ink{}, ""
	}
	w = between(n.num("sz")/8*pt, 0.09, 2)
	c = hexInk(n.get("color"))
	return w, c, kind
}

func (d *dxDraw) line(x1, y1, x2, y2, w float64, c ink, kind string) {
	if w <= 0 {
		return
	}
	d.pdf.SetDrawColor(c.c[0], c.c[1], c.c[2])
	d.pdf.SetLineWidth(w)
	d.pdf.SetLineCapStyle("square")
	switch {
	case strings.Contains(kind, "dot"):
		d.pdf.SetLineCapStyle("butt")
		d.pdf.SetDashPattern([]float64{w, w * 2}, 0)
	case strings.Contains(kind, "dash"):
		d.pdf.SetLineCapStyle("butt")
		d.pdf.SetDashPattern([]float64{w * 4, w * 3}, 0)
	case strings.HasPrefix(kind, "double") || strings.HasPrefix(kind, "thick") || strings.HasPrefix(kind, "thin") || kind == "triple":
		if x1 == x2 {
			d.pdf.Line(x1-w, y1, x2-w, y2)
			d.pdf.Line(x1+w, y1, x2+w, y2)
		} else {
			d.pdf.Line(x1, y1-w, x2, y2-w)
			d.pdf.Line(x1, y1+w, x2, y2+w)
		}
		return
	}
	d.pdf.Line(x1, y1, x2, y2)
	d.pdf.SetDashPattern([]float64{}, 0)
}

func signature(n *xnode) string {
	if n == nil {
		return ""
	}
	var s strings.Builder
	for _, k := range n.kids {
		s.WriteString(k.name + k.get("val") + k.get("sz") + k.get("color") + ";")
	}
	return s.String()
}

// para menata satu paragraf. prev dan next dipakai untuk jarak dan garis yang menyatu dengan tetangganya.
func (d *dxDraw) para(n, prev, next *xnode, tableP, tableR xstack, width float64, at dxPlace) []slab {
	f := d.f
	p := f.paraOf(n, tableP, tableR)
	mark := f.typeOf(f.runOf(p.r, n.kid("pPr")))
	num := func(name string, keys ...string) float64 {
		v, _ := p.p.attr(name, keys...)
		return v * twip
	}
	left, right, first := num("ind", "left", "start"), num("ind", "right", "end"), 0.0
	for i := len(p.p) - 1; i >= 0; i-- {
		if k := p.p[i].kid("ind"); k.get("hanging") != "" {
			first = -k.num("hanging") * twip
			break
		} else if k.get("firstLine") != "" {
			first = k.num("firstLine") * twip
			break
		}
	}
	var items []dxItem
	text, lvl := f.label(p)
	hang := first < 0
	if lvl != nil && text != "" {
		t := f.typeOf(f.runOf(p.r.plus(n.at("pPr", "rPr")), lvl))
		t.under, t.back = false, ink{}
		if t.symbol != "" {
			t.symbol, t.face = "", "serif"
			if text == "•" {
				t.size *= 1.25
			}
		}
		d.add(&items, t, text, "")
		for i := range items {
			items[i].brk, items[i].up, items[i].down = false, 0, 0
		}
		wide := 0.0
		for _, it := range items {
			wide += it.w
		}
		switch lvl.val("lvlJc") {
		case "right", "end":
			first -= wide
		case "center":
			first -= wide / 2
		}
		switch lvl.val("suff") {
		case "nothing":
		case "space":
			d.add(&items, t, " ", "")
		default:
			items = append(items, dxItem{kind: 'T', text: "nomor", look: t, up: faceUp[t.face][0] * t.size * pt, down: faceUp[t.face][1] * t.size * pt})
		}
	}
	if n.kid("pPr").kid("sectPr") == nil || len(n.kids) > 1 {
		d.walk(n, p.r, "", &items)
	}
	align := p.p.kid("jc").get("val")
	if p.p.kid("bidi").yes() {
		align = map[string]string{"left": "right", "start": "right", "right": "left", "end": "left"}[align]
	}
	for _, k := range n.kids {
		if k.name == "oMathPara" && len(items) > 0 {
			if align == "" || align == "left" || align == "both" {
				align = "center"
			}
			left, first = math.Min(left, 0), 0
		}
	}

	var slabs []slab
	before, after := num("spacing", "before"), num("spacing", "after")
	if v, ok := p.p.attr("spacing", "beforeAutospacing"); ok && v == 1 && p.list == "" {
		before = 14 * pt
	}
	if v, ok := p.p.attr("spacing", "afterAutospacing"); ok && v == 1 && p.list == "" {
		after = 14 * pt
	}
	if p.p.kid("contextualSpacing").yes() {
		if prev != nil && prev.name == "p" && f.styleOf(prev) == p.style {
			before = 0
		}
		if next != nil && next.name == "p" && f.styleOf(next) == p.style {
			after = 0
		}
	}
	// Gambar yang mengambang dipasang lebih dulu supaya tulisannya bisa menghindar.
	var anchored []*dxShape
	var rest []dxItem
	for _, it := range items {
		if it.kind != 'a' {
			rest = append(rest, it)
			continue
		}
		s := it.float
		if !at.known && s.wrap != "" {
			// Di dalam sel, gambar seperti ini diberi tempat sendiri.
			x := 0.0
			if px, ok := d.anchorX(s, 0, width, true); ok {
				x = between(px, 0, math.Max(0, width-s.w))
			}
			slabs = append(slabs, slab{h: s.h + 1, draw: func(fx, fy float64) { s.draw(fx+x, fy) }, keep: true})
			continue
		}
		anchored = append(anchored, s)
		if at.known && s.wrap != "" && at.floats != nil {
			x, y := d.anchorAt(s, at.x, width, at.y)
			*at.floats = append(*at.floats, dxRect{x - 2.5, y - 1, s.w + 5, s.h + 2})
			if s.wrap == "wrapTopAndBottom" {
				(*at.floats)[len(*at.floats)-1] = dxRect{0, y - 1, 1000, s.h + 2}
			}
		}
	}
	items = rest

	mult, rule := 1.0, "auto"
	if v, ok := p.p.attr("spacing", "line"); ok && v > 0 {
		for i := len(p.p) - 1; i >= 0; i-- {
			if r := p.p[i].kid("spacing").get("lineRule"); r != "" {
				rule = r
				break
			}
		}
		if mult = v / 240; rule != "auto" {
			mult = v * twip
		}
	}
	high := func(l *dxLine) {
		textUp, textDown := 0.0, 0.0
		for _, it := range l.items {
			if it.kind == 'g' {
				l.up, l.down = math.Max(l.up, it.up), math.Max(l.down, it.down)
			} else {
				textUp, textDown = math.Max(textUp, it.up), math.Max(textDown, it.down)
			}
		}
		if textUp == 0 && l.up == 0 {
			m := faceUp[mark.face]
			textUp, textDown = m[0]*mark.size*pt, m[1]*mark.size*pt
		}
		l.up, l.down = math.Max(l.up, textUp), math.Max(l.down, textDown)
		switch rule {
		case "auto":
			// Sama seperti Word, jarak tambahannya ada di bawah baris.
			l.h = l.up + l.down + (mult-1)*(textUp+textDown)
			if mult < 1 {
				l.up += (mult - 1) * (textUp + textDown)
			}
		case "atLeast":
			l.h = math.Max(mult, l.up+l.down)
			l.up = l.h - l.down
		default:
			l.h = mult
			l.up = l.h - math.Min(l.down, l.h*0.3)
		}
	}
	avoid := func(y, h float64) (float64, float64, float64) { return 0, 0, 0 }
	if at.known && at.floats != nil && len(*at.floats) > 0 {
		avoid = func(y, h float64) (dl, dr, down float64) {
			for range 20 {
				dl, dr = 0, 0
				low := 0.0
				for _, r := range *at.floats {
					top := at.y + y + down
					if r.y >= top+h-0.2 || r.y+r.h <= top+0.2 || r.x >= at.x+width || r.x+r.w <= at.x {
						continue
					}
					if r.x-at.x < at.x+width-(r.x+r.w) {
						dl = math.Max(dl, r.x+r.w-at.x-left)
					} else {
						dr = math.Max(dr, at.x+width-right-r.x)
					}
					if b := r.y + r.h - top; low == 0 || b < low {
						low = b
					}
				}
				if width-left-right-dl-dr > 25 || low == 0 {
					return dl, dr, down
				}
				down += low
			}
			return 0, 0, down
		}
	}
	shade := hexInk(p.p.kid("shd").get("fill"))
	box := p.p.kid("pBdr")
	same := func(o *xnode) bool {
		if box == nil || o == nil || o.name != "p" {
			return false
		}
		return signature(f.paraOf(o, tableP, tableR).p.kid("pBdr")) == signature(box)
	}
	joinUp, joinDown := same(prev), same(next)
	// Garis atas dan bawah memakan tempat sendiri.
	over, under := 0.0, 0.0
	if w, _, _ := penOf(box.kid("top")); w > 0 && !joinUp {
		over = w + box.kid("top").num("space")*pt
	}
	if w, _, _ := penOf(box.kid("bottom")); w > 0 && !joinDown {
		under = w + box.kid("bottom").num("space")*pt
	}
	lines := d.breakLines(items, d.tabs(p.p), left, first, width-right, hang, high, avoid, before)

	if shade.ok && !joinUp && prev != nil && prev.name == "p" && hexInk(f.paraOf(prev, tableP, tableR).p.kid("shd").get("fill")) == shade && box == nil {
		joinUp = true
	}
	level := -1
	if o := p.p.kid("outlineLvl"); o != nil && at.known && at.floats == &d.floats {
		if level = int(o.num("val")); level > 5 {
			level = -1
		}
	}
	keepLines, orphan := p.p.kid("keepLines").yes(), true
	if w := p.p.kid("widowControl"); w != nil {
		orphan = w.yes()
	}
	for i, l := range lines {
		s := slab{h: l.h + l.skip, brk: l.brk, turn: l.turn, blank: len(items) == 0 && box == nil}
		if i == 0 {
			s.before = before
			s.h += over
			if len(slabs) == 0 && p.p.kid("pageBreakBefore").yes() {
				s.brk = 'p'
			}
		}
		if i == len(lines)-1 {
			s.after = after
			s.h += under
			s.keep = p.p.kid("keepNext").yes()
		} else if lines[i+1].brk == 0 {
			s.keep = keepLines || orphan && (i == 0 || i == len(lines)-2)
		}
		for _, it := range l.items {
			if it.note != "" {
				s.notes = append(s.notes, it.note)
			}
		}
		s.draw = func(x, y float64) {
			if i == 0 {
				for _, a := range anchored {
					ax, ay := d.anchorAt(a, x, width, y)
					a.draw(ax, ay)
				}
				if level >= 0 {
					d.outline(items, level, y)
				}
			}
			if y += l.skip; i == 0 {
				y += over
			}
			x0, x1 := x+left+math.Min(first, 0), x+width-right
			if shade.ok {
				d.pdf.SetFillColor(shade.c[0], shade.c[1], shade.c[2])
				up, low := 0.0, 0.0
				if i == 0 && joinUp {
					up = before
				}
				if i == len(lines)-1 && box == nil && joinDown {
					low = after
				}
				d.pdf.Rect(x0, y-up, x1-x0, l.h+up+low+0.02, "F")
			}
			if box != nil {
				side := func(name string) (float64, ink, string, float64) {
					b := box.kid(name)
					w, c, k := penOf(b)
					return w, c, k, b.num("space") * pt
				}
				lw, lc, lk, lg := side("left")
				rw, rc, rk, rg := side("right")
				if i == 0 && !joinUp {
					w, c, k, g := side("top")
					d.line(x0-lg, y-g, x1+rg, y-g, w, c, k)
				}
				if i == len(lines)-1 && !joinDown {
					w, c, k, g := side("bottom")
					d.line(x0-lg, y+l.h+g, x1+rg, y+l.h+g, w, c, k)
				}
				d.line(x0-lg, y, x0-lg, y+l.h, lw, lc, lk)
				d.line(x1+rg, y, x1+rg, y+l.h, rw, rc, rk)
			}
			d.drawLine(l, x, y+l.up, align)
		}
		slabs = append(slabs, s)
	}
	return slabs
}

func (f *dxFile) styleOf(n *xnode) string {
	if s := n.kid("pPr").val("pStyle"); f.styles[s] != nil {
		return s
	}
	return f.plain
}

func (d *dxDraw) outline(items []dxItem, level int, y float64) {
	var s strings.Builder
	for _, it := range items {
		switch it.kind {
		case 't', 's':
			s.WriteString(it.text)
		case 'T', 'n':
			s.WriteByte(' ')
		}
	}
	if t := strings.Join(strings.Fields(s.String()), " "); t != "" {
		level = min(level, d.marks)
		d.marks = level + 1
		d.pdf.Bookmark(clip(t, 200), level, y)
	}
}

// breakLines memenggal isi paragraf menjadi baris.
func (d *dxDraw) breakLines(items []dxItem, tabs []dxTab, left, first, edge float64, hang bool, high func(*dxLine), avoid func(y, h float64) (float64, float64, float64), y float64) []dxLine {
	var out []dxLine
	now := dxLine{}
	pos, room := 0.0, 0.0
	guess := 5.0
	open := func(brk byte) {
		now = dxLine{brk: brk, x: left}
		if len(out) == 0 {
			now.x += first
		}
		dl, dr, down := avoid(y, guess)
		now.x, now.skip, room = now.x+dl, down, edge-dr
		pos = now.x
	}
	shut := func(end bool) {
		// Spasi di ujung baris tidak dihitung.
		for len(now.items) > 0 && now.items[len(now.items)-1].kind == 's' && !(end && len(now.items) == 1) {
			pos -= now.items[len(now.items)-1].w
			now.items = now.items[:len(now.items)-1]
		}
		now.end, now.room, now.width = end, room, pos-now.x
		high(&now)
		guess = now.h
		y += now.h + now.skip
		out = append(out, now)
	}
	open(0)
	for i := 0; i < len(items); i++ {
		it := items[i]
		switch it.kind {
		case 'n':
			if len(now.items) == 0 {
				now.items = append(now.items, dxItem{kind: 's', look: it.look, up: it.up, down: it.down})
			}
			shut(true)
			open(0)
			continue
		case 'p', 'c':
			if i == len(items)-1 {
				// Ganti halaman di akhir paragraf berlaku untuk paragraf sesudahnya.
				shut(true)
				out[len(out)-1].turn = it.kind
				return out
			}
			if len(now.items) > 0 {
				shut(true)
				open(it.kind)
			} else {
				now.brk = it.kind
			}
			continue
		case 'T':
			stop, rel := dxTab{at: -1}, pos
			if it.text == "center" || it.text == "right" {
				stop = dxTab{at: edge, kind: it.text}
				if it.text == "center" {
					stop.at = edge / 2
				}
			} else {
				if hang && len(out) == 0 && rel < left-0.01 {
					stop = dxTab{at: left}
				}
				for _, t := range tabs {
					if t.at > rel+0.01 && t.kind != "bar" {
						if stop.at < 0 || t.at < stop.at {
							stop = t
						}
						break
					}
				}
				if stop.at < 0 {
					const step = 720 * twip
					stop.at = (math.Floor(rel/step+0.001) + 1) * step
				}
			}
			after := 0.0
			if stop.kind == "right" || stop.kind == "center" || stop.kind == "end" || stop.kind == "decimal" {
				for _, n := range items[i+1:] {
					if n.kind == 'T' || n.kind == 'n' || n.kind == 'p' || n.kind == 'c' {
						break
					}
					if stop.kind == "decimal" && n.kind == 't' && strings.ContainsAny(n.text, ",.") {
						after += d.measure(n.look, n.text[:strings.IndexAny(n.text, ",.")])
						break
					}
					after += n.w
				}
				if stop.kind == "center" {
					after /= 2
				}
			}
			it.w = math.Max(0, stop.at-rel-after)
			it.fill = stop.leader
			if stop.custom {
				room = math.Max(room, math.Min(stop.at, edge+60)) // tab buatan sendiri boleh melewati tepi kanan
			}
			if pos+it.w > room+0.01 && len(now.items) > 0 && !stop.custom {
				shut(false)
				open(0)
				continue
			}
			now.items = append(now.items, it)
			pos += it.w
			continue
		}
		if it.kind == 's' || pos+it.w <= room+0.02 {
			now.items = append(now.items, it)
			pos += it.w
			continue
		}
		// Tidak muat. Cari tempat pindah baris terakhir.
		cut := len(now.items)
		for cut > 0 && !now.items[cut-1].brk {
			cut--
		}
		if cut > 0 && now.items[cut-1].text != "nomor" {
			i -= len(now.items) - cut
			for _, x := range now.items[cut:] {
				pos -= x.w
			}
			now.items = now.items[:cut]
			shut(false)
			open(0)
			i--
			continue
		}
		if it.kind == 'g' {
			if len(now.items) > 0 && now.items[0].kind != 'T' {
				shut(false)
				open(0)
				i--
				continue
			}
			// Gambar yang lebih lebar dari tempatnya dibiarkan.
			now.items = append(now.items, it)
			pos += it.w
			continue
		}
		// Kata yang lebih panjang dari barisnya dipenggal.
		r := []rune(it.text)
		k := 0
		for k < len(r) && pos+d.measure(it.look, string(r[:k+1])) <= room {
			k++
		}
		if k == 0 && len(now.items) > 0 && now.items[len(now.items)-1].kind != 'T' {
			shut(false)
			open(0)
			i--
			continue
		}
		k = max(k, 1)
		a, b := it, it
		a.text, b.text = string(r[:k]), string(r[k:])
		a.w, b.w = d.measure(it.look, a.text), d.measure(it.look, b.text)
		b.note = ""
		now.items = append(now.items, a)
		pos += a.w
		if b.text == "" {
			continue
		}
		shut(false)
		open(0)
		items = append(append(append([]dxItem{}, items[:i]...), b), items[i+1:]...)
		i--
	}
	if len(now.items) > 0 || len(out) == 0 || now.brk != 0 {
		shut(true)
	} else if last := items[len(items)-1].kind; last == 'n' {
		shut(true)
	}
	return out
}

func (d *dxDraw) drawLine(l dxLine, x, base float64, align string) {
	x += l.x
	free := l.room - l.x - l.width
	extra, from := 0.0, 0
	switch align {
	case "center":
		x += free / 2
	case "right", "end":
		x += free
	case "both", "distribute":
		gaps := 0
		for i, it := range l.items {
			switch it.kind {
			case 'T':
				gaps, from = 0, i+1
			case 's':
				gaps++
			}
		}
		if (!l.end || align == "distribute") && gaps > 0 && free > 0 {
			extra = free / float64(gaps)
		}
	}
	var text strings.Builder
	start := x
	var look dxType
	flush := func() {
		if text.Len() == 0 {
			return
		}
		d.font(look.face, look.style, look.size)
		d.ink(look.color)
		d.pdf.Text(start, base-look.raise*look.size*pt, text.String())
		text.Reset()
	}
	for i, it := range l.items {
		w := it.w
		if it.kind == 's' && i >= from {
			w += extra
		}
		if it.look.back.ok && (it.kind == 't' || it.kind == 's') {
			b := it.look.back.c
			flush()
			d.pdf.SetFillColor(b[0], b[1], b[2])
			d.pdf.Rect(x, base-it.up, w+0.05, it.up+it.down, "F")
		}
		switch it.kind {
		case 't', 's':
			if text.Len() > 0 && it.look != look {
				flush()
			}
			if text.Len() == 0 {
				start, look = x, it.look
			}
			text.WriteString(it.text)
			if it.kind == 's' && w != it.w {
				flush()
			}
			if it.look.under || it.look.strike {
				size := it.look.size * pt
				if it.look.under {
					d.line(x, base+0.12*size, x+w, base+0.12*size, 0.055*size, it.look.color, "")
				}
				if it.look.strike {
					d.line(x, base-0.26*size, x+w, base-0.26*size, 0.05*size, it.look.color, "")
				}
			}
			if it.link != "" {
				d.pdf.LinkString(x, base-it.up, w, it.up+it.down, it.link)
			}
		case 'T':
			flush()
			if it.fill && w > 1 {
				dot := d.measure(it.look, ".")
				d.ink(it.look.color)
				d.font(it.look.face, it.look.style, it.look.size)
				n := int((w - dot) / dot)
				if n > 0 {
					d.pdf.Text(x+w-float64(n)*dot-dot*0.3, base, strings.Repeat(".", n))
				}
			}
		case 'g':
			flush()
			it.draw(x, base)
			if it.link != "" {
				d.pdf.LinkString(x, base-it.up, w, it.up+it.down, it.link)
			}
		}
		x += w
	}
	flush()
}

// Halaman

func (d *dxDraw) margin(side string) float64 {
	return math.Abs(d.sec.props.kid("pgMar").num(side)) * twip
}

func (d *dxDraw) left() float64 { return d.x + float64(d.col)*(d.colW+d.colGap) }

// setup membaca ukuran halaman dan kolom dari bagian dokumen yang sedang ditata.
func (d *dxDraw) setup() {
	size := d.sec.props.kid("pgSz")
	d.w, d.h = size.num("w")*twip, size.num("h")*twip
	if d.w < 20 || d.h < 20 {
		d.w, d.h = 210, 297
	}
	d.columns()
}

func (d *dxDraw) columns() {
	if d.sec.props.kid("pgMar") == nil {
		d.sec.props.kids = append(d.sec.props.kids, &xnode{name: "pgMar", attr: map[string]string{"top": "1440", "left": "1440", "right": "1440", "bottom": "1440", "header": "720", "footer": "720"}})
	}
	d.x = d.margin("left") + d.margin("gutter")
	d.full = math.Max(20, d.w-d.x-d.margin("right"))
	c := d.sec.props.kid("cols")
	d.cols, d.colGap, d.col = max(1, min(6, int(c.num("num")))), c.num("space")*twip, 0
	if d.cols > 1 && d.colGap == 0 && c.get("space") == "" {
		d.colGap = 12.7
	}
	d.colW = (d.full - d.colGap*float64(d.cols-1)) / float64(d.cols)
	d.colEnd, d.colLow = 0, 0
}

func (d *dxDraw) newPage() {
	d.finishNotes()
	d.pdf.AddPageFormat("P", fpdf.SizeType{Wd: d.w, Ht: d.h})
	d.page++
	d.number++
	d.floats, d.col, d.fresh, d.colEnd, d.colLow = nil, 0, true, 0, 0
	d.top, d.bottom = d.margin("top"), d.h-d.margin("bottom")
	kind := "default"
	if d.sec.props.kid("titlePg").yes() && d.pages == 0 {
		kind = "first"
	} else if d.f.even && d.number%2 == 0 {
		kind = "even"
	}
	d.pages++
	part, keep := d.part, d.fields
	d.fields = nil
	if name := d.sec.heads[kind]; name != "" {
		d.part = name
		var floats []dxRect
		at := dxPlace{true, d.x, d.margin("header"), &floats}
		list := d.stack(d.f.part(name).kid("hdr").children(), d.full, nil, nil, at)
		if h := tallOf(list); h > 0 && d.sec.props.kid("pgMar").num("top") >= 0 {
			d.top = math.Max(d.top, at.y+h)
		}
		d.pile(list, d.x, at.y)
	}
	if name := d.sec.foots[kind]; name != "" {
		d.part = name
		list := d.stack(d.f.part(name).kid("ftr").children(), d.full, nil, nil, dxPlace{})
		y := d.h - d.margin("footer") - tallOf(list)
		d.bottom = math.Min(d.bottom, y)
		d.pile(list, d.x, y)
	}
	d.part, d.fields = part, keep
	if b := d.sec.props.kid("pgBorders"); b != nil && (b.get("display") != "firstPage" || d.pages == 1) {
		x0, y0, x1, y1 := 0.0, 0.0, d.w, d.h
		sign := 1.0
		if b.get("offsetFrom") != "page" {
			x0, y0, x1, y1, sign = d.x, d.margin("top"), d.x+d.full, d.h-d.margin("bottom"), -1
		}
		x0, y0 = x0+sign*b.kid("left").num("space")*pt, y0+sign*b.kid("top").num("space")*pt
		x1, y1 = x1-sign*b.kid("right").num("space")*pt, y1-sign*b.kid("bottom").num("space")*pt
		for _, s := range []struct {
			name       string
			a, b, c, e float64
		}{{"top", x0, y0, x1, y0}, {"bottom", x0, y1, x1, y1}, {"left", x0, y0, x0, y1}, {"right", x1, y0, x1, y1}} {
			w, c, k := penOf(b.kid(s.name))
			d.line(s.a, s.b, s.c, s.e, w, c, k)
		}
	}
	d.y, d.colTop = d.top, d.top
}

func tallOf(list []slab) (h float64) {
	for _, s := range list {
		h += s.before + s.h + s.after
	}
	return h
}

// pile menggambar semua lempengan tanpa pindah halaman.
func (d *dxDraw) pile(list []slab, x, y float64) {
	for _, s := range list {
		y += s.before
		s.draw(x, y)
		y += s.h + s.after
	}
}

const noteGap = 2.5

func (d *dxDraw) noteSlabs(id string) []slab {
	n := d.f.notes[id]
	if n == nil {
		return nil
	}
	old, part := d.current, d.part
	d.current, d.part = d.noteNo[id], "word/footnotes.xml"
	list := d.stack(n.kids, d.colW, nil, nil, dxPlace{})
	d.current, d.part = old, part
	return list
}

func (d *dxDraw) finishNotes() {
	if len(d.notes) == 0 {
		return
	}
	y := d.limit() + noteGap/2
	d.line(d.left(), y, d.left()+math.Min(50, d.colW), y, 0.2, ink{}, "")
	y += noteGap / 2
	for _, id := range d.notes {
		list := d.noteSlabs(id)
		d.pile(list, d.left(), y)
		y += tallOf(list)
	}
	d.notes, d.noteH = nil, 0
}

func (d *dxDraw) limit() float64 {
	b := d.bottom
	if d.colEnd > 0 {
		b = math.Min(b, d.colEnd)
	}
	return b - d.noteH
}

func (d *dxDraw) next() {
	d.colLow = math.Max(d.colLow, d.y)
	if d.col+1 < d.cols {
		low := d.colLow
		d.finishNotes()
		d.col++
		d.y, d.fresh, d.hard, d.colLow = d.colTop, true, false, low
		return
	}
	d.newPage()
	d.hard = false
}

// place menumpuk lempengan di badan halaman.
func (d *dxDraw) place(list []slab) {
	for i := 0; i < len(list); i++ {
		s := list[i]
		if s.brk != 0 {
			if s.brk == 'p' && !(d.fresh && d.hard && i == 0) || s.brk == 'c' {
				if s.brk == 'p' {
					d.col = d.cols
				}
				d.next()
				d.hard = true
			}
			s.brk = 0
		}
		extra := func() float64 {
			h := 0.0
			for _, id := range s.notes {
				h += tallOf(d.noteSlabs(id))
			}
			if h > 0 && len(d.notes) == 0 {
				h += noteGap
			}
			return h
		}()
		need := s.before + s.h + extra
		chain := need
		for j := i; j+1 < len(list) && list[j].keep && list[j+1].brk == 0; j++ {
			h := list[j+1].h
			if n := list[j+1]; n.split != nil && !n.keep {
				h = n.least
			}
			chain += list[j].after + list[j+1].before + h
		}
		if chain < (d.bottom-d.top)*0.9 {
			need = chain
		}
		room := d.limit() - d.y
		if need > room+0.05 && !(d.fresh && s.h+extra > room && s.split == nil) {
			if s.split != nil && (room > 12 || d.fresh) {
				if a, b, ok := s.split(room - s.before); ok {
					d.y += s.before
					a.draw(d.left(), d.y)
					d.next()
					d.repeat(s.head)
					b.head = s.head
					list[i] = b
					i--
					continue
				}
			}
			if d.ending && s.blank && i == len(list)-1 {
				return // paragraf kosong di ujung dokumen tidak perlu halaman sendiri
			}
			if !d.fresh {
				d.next()
				if len(s.head) > 0 {
					d.repeat(s.head)
				}
				i--
				continue
			}
		}
		if d.fresh && !d.hard {
			s.before = 0
		}
		if extra > 0 {
			d.notes = append(d.notes, s.notes...)
			d.noteH += extra
		}
		d.y += s.before
		s.draw(d.left(), d.y)
		d.y += s.h + s.after
		d.fresh, d.hard = false, false
		if s.turn != 0 {
			if s.turn == 'p' {
				d.col = d.cols
			}
			d.next()
			d.hard = true
		}
	}
}

func (d *dxDraw) repeat(head []slab) {
	for _, s := range head {
		s.draw(d.left(), d.y)
		d.y += s.h
	}
}

// Kumpulan paragraf dan tabel

func flatten(list []*xnode) []*xnode {
	var out []*xnode
	for _, n := range list {
		switch n.name {
		case "p", "tbl", "tr", "tc", "sectPr":
			out = append(out, n)
		case "sdt", "sdtContent", "ins", "customXml", "moveTo":
			out = append(out, flatten(n.kids)...)
		case "AlternateContent":
			if c := n.kid("Choice"); c != nil {
				out = append(out, flatten(c.kids)...)
			}
		}
	}
	return out
}

// stack menata blok di dalam sel, kepala halaman, atau kotak.
func (d *dxDraw) stack(blocks []*xnode, width float64, tableP, tableR xstack, at dxPlace) []slab {
	blocks = flatten(blocks)
	var out []slab
	for i, n := range blocks {
		var prev, next *xnode
		if i > 0 {
			prev = blocks[i-1]
		}
		if i+1 < len(blocks) {
			next = blocks[i+1]
		}
		var list []slab
		switch n.name {
		case "p":
			list = d.para(n, prev, next, tableP, tableR, width, at)
			// Paragraf kosong sesudah tabel di ujung sel hanya syarat dari Word.
			if prev != nil && prev.name == "tbl" && next == nil && len(list) == 1 && !at.known && len(n.kids) <= 1 {
				list = nil
			}
		case "tbl":
			list = d.table(n, width)
		}
		out = append(out, list...)
		at.y += tallOf(list)
	}
	return out
}

func (d *dxDraw) body(sections []*dxSection) {
	for i, s := range sections {
		kind := s.props.val("type")
		joined := i > 0 && kind == "continuous"
		d.sec = s
		start := s.props.kid("pgNumType")
		if start.get("fmt") != "" {
			d.format = start.get("fmt")
		} else if i > 0 {
			d.format = ""
		}
		if start.get("start") != "" {
			d.number = int(start.num("start")) - 1
			if joined {
				d.number++
			}
		}
		if joined {
			d.y = math.Max(d.y, d.colLow)
			d.finishNotes()
			d.columns()
			d.colTop, d.fresh = d.y, d.y <= d.top+0.01
		} else {
			d.pages = 0
			if i > 0 {
				d.finishNotes()
			}
			d.setup()
			if kind == "oddPage" && d.number%2 == 1 || kind == "evenPage" && d.number%2 == 0 && i > 0 {
				d.newPage()
			}
			d.newPage()
			d.hard = true
		}
		blocks := s.blocks
		balanced := d.cols > 1 && i+1 < len(sections) && sections[i+1].props.val("type") == "continuous"
		var hold []slab
		for k, n := range blocks {
			var prev, next *xnode
			if k > 0 {
				prev = blocks[k-1]
			}
			if k+1 < len(blocks) {
				next = blocks[k+1]
			}
			at := dxPlace{true, d.left(), d.y + tallOf(hold), &d.floats}
			if balanced {
				at = dxPlace{}
			}
			if n.name == "p" && !balanced {
				d.makeRoom(n, at.y)
				at.x, at.y = d.left(), d.y+tallOf(hold)
			}
			if n.name == "p" {
				hold = append(hold, d.para(n, prev, next, nil, nil, d.colW, at)...)
			} else if n.name == "tbl" {
				hold = append(hold, d.table(n, d.colW)...)
			}
			// Yang tidak boleh terpisah dari tetangganya ditahan dulu.
			if balanced || len(hold) > 0 && hold[len(hold)-1].keep && next != nil && len(hold) < 200 {
				continue
			}
			d.ending = i == len(sections)-1 && next == nil
			d.place(hold)
			hold = nil
		}
		if balanced {
			d.balance(hold)
		}
		d.place(hold)
	}
	if len(d.endList) > 0 {
		list := []slab{{before: 4, h: 2, draw: func(x, y float64) { d.line(x, y, x+50, y, 0.2, ink{}, "") }}}
		d.part = "word/endnotes.xml"
		for _, id := range d.endList {
			if n := d.f.ends[strings.TrimPrefix(id, "akhir ")]; n != nil {
				d.current = d.noteNo[id]
				list = append(list, d.stack(n.kids, d.colW, nil, nil, dxPlace{})...)
			}
		}
		d.place(list)
	}
	d.finishNotes()
}

// makeRoom pindah halaman lebih dulu bila gambar mengambang di paragraf itu tidak muat di sisa halaman.
func (d *dxDraw) makeRoom(n *xnode, y float64) {
	a := n.deep("anchor")
	if a == nil || d.fresh || a.kid("wrapNone") != nil || a.kid("positionV").get("relativeFrom") != "paragraph" {
		return
	}
	h := a.kid("extent").num("cy") * emu
	if at := a.at("positionV", "posOffset"); at != nil {
		v, _ := strconv.ParseFloat(strings.TrimSpace(at.text), 64)
		h += v * emu
	}
	if y+h > d.bottom+2 && h < d.bottom-d.top {
		d.next()
	}
}

// balance mencari tinggi kolom terkecil yang masih memuat semuanya, supaya kolomnya sama panjang.
func (d *dxDraw) balance(list []slab) {
	fits := func(h float64) bool {
		col, y := 0, 0.0
		for _, s := range list {
			if y > 0 && y+s.before+s.h > h {
				if col++; col >= d.cols {
					return false
				}
				y = 0
			}
			y += s.before + s.h + s.after
		}
		return true
	}
	room := d.limit() - d.y
	if !fits(room) {
		return
	}
	low, high := 0.0, room
	for range 14 {
		if mid := (low + high) / 2; fits(mid) {
			high = mid
		} else {
			low = mid
		}
	}
	d.colEnd = d.y + high + 0.1
}

// docxToPDF mengubah berkas Word menjadi PDF. lost berisi hal yang tidak bisa ikut.
func docxToPDF(data []byte) (out []byte, pages int, lost map[string]int, err error) {
	defer func() {
		if r := recover(); r != nil {
			logs.add("Word tidak bisa ditata, " + clip(strings.TrimSpace(strings.Split(errText(r), "\n")[0]), 120))
			out, err = nil, errOffice
		}
	}()
	total := 0
	for range 2 {
		f, body, err := openDocx(data)
		if err != nil {
			return nil, 0, nil, err
		}
		var sections []*dxSection
		now := &dxSection{}
		heads, foots := map[string]string{}, map[string]string{}
		shut := func(props *xnode) {
			if now.props = props; props == nil {
				now.props = &xnode{name: "sectPr"}
			}
			links := f.links("word/document.xml")
			next := [2]map[string]string{{}, {}}
			for k, old := range []map[string]string{heads, foots} {
				for a, b := range old {
					next[k][a] = b
				}
			}
			for _, k := range now.props.kids {
				switch k.name {
				case "headerReference":
					next[0][k.get("type")] = links[k.get("r:id")]
				case "footerReference":
					next[1][k.get("type")] = links[k.get("r:id")]
				}
			}
			heads, foots = next[0], next[1]
			now.heads, now.foots = heads, foots
			sections = append(sections, now)
			now = &dxSection{}
		}
		for _, n := range flatten(body.kids) {
			if n.name == "sectPr" {
				shut(n)
				continue
			}
			s := n.at("pPr", "sectPr")
			if n.name != "p" || s == nil {
				now.blocks = append(now.blocks, n)
				continue
			}
			// Paragraf yang cuma membawa batas bagian tidak perlu baris sendiri.
			if len(n.kids) > 1 || len(now.blocks) == 0 {
				now.blocks = append(now.blocks, n)
			}
			shut(s)
		}
		if len(now.blocks) > 0 || len(sections) == 0 {
			shut(nil)
		}
		d := &dxDraw{f: f, has: map[string]bool{}, wide: map[string]float64{}, noteNo: map[string]int{}, part: "word/document.xml", total: total}
		d.pdf = fpdf.NewCustom(&fpdf.InitType{UnitStr: "mm", Size: fpdf.SizeType{Wd: 210, Ht: 297}})
		d.pdf.SetMargins(0, 0, 0)
		d.pdf.SetCellMargin(0)
		d.pdf.SetAutoPageBreak(false, 0)
		d.pdf.SetCreator("MhyAi", true)
		d.body(sections)
		if d.page > 2000 {
			return nil, 0, nil, userError("Dokumennya terlalu panjang.")
		}
		if err := d.pdf.Error(); err != nil {
			return nil, 0, nil, err
		}
		if same := d.page == total; total == 0 && d.page > 0 && usesTotal(f) && !same {
			total = d.page
			continue
		}
		var b bytes.Buffer
		if err := d.pdf.Output(&b); err != nil {
			return nil, 0, nil, err
		}
		return b.Bytes(), d.page, f.lost, nil
	}
	return nil, 0, nil, errOffice
}

func usesTotal(f *dxFile) bool {
	for name := range f.files {
		if strings.HasPrefix(name, "word/") && strings.HasSuffix(name, ".xml") && (strings.Contains(name, "header") || strings.Contains(name, "footer") || strings.HasSuffix(name, "/document.xml")) {
			if b := zipBig(f.files[name]); bytes.Contains(b, []byte("NUMPAGES")) || bytes.Contains(b, []byte("SECTIONPAGES")) {
				return true
			}
		}
	}
	return false
}

func errText(r any) string {
	if e, ok := r.(error); ok {
		return e.Error()
	}
	if s, ok := r.(string); ok {
		return s
	}
	return "galat"
}

// Rumus Word ditulis ulang sebagai LaTeX supaya digambar dengan penggambar rumus yang sudah ada.

var texSafe = strings.NewReplacer(`\`, `\backslash `, `{`, `\{`, `}`, `\}`, `%`, `\%`, `#`, `\#`, `&`, `\&`, `_`, `\_`, `^`, `\hat{}`, `$`, `\$`)

func mathOf(n *xnode) []string {
	if n.name == "oMath" {
		return []string{texOf(n)}
	}
	var out []string
	for _, k := range n.kids {
		if k.name == "oMath" {
			out = append(out, texOf(k))
		}
	}
	return out
}

func texOf(n *xnode) string {
	if n == nil {
		return ""
	}
	kids := func(n *xnode) string {
		var s strings.Builder
		for _, k := range n.children() {
			s.WriteString(texOf(k))
		}
		return s.String()
	}
	in := func(name string) string { return "{" + kids(n.kid(name)) + "}" }
	prop := func(pr, name, or string) string {
		if k := n.at(pr, name); k != nil {
			return k.get("val")
		}
		return or
	}
	switch n.name {
	case "rPr", "ctrlPr", "fPr", "sSupPr", "sSubPr", "sSubSupPr", "radPr", "dPr", "naryPr", "funcPr", "accPr", "barPr", "limLowPr", "limUppPr", "mPr", "eqArrPr", "groupChrPr", "boxPr", "borderBoxPr", "sPrePr", "phantPr", "oMathParaPr", "argPr":
		return ""
	case "r":
		text := ""
		for _, k := range n.kids {
			if k.name == "t" {
				text += k.text
			}
		}
		if text == "" {
			return ""
		}
		plain := n.at("rPr", "nor").yes() || n.at("rPr", "nor") != nil && n.at("rPr", "nor").get("val") == ""
		if plain || n.at("rPr", "sty").get("val") == "p" && len([]rune(text)) > 1 && strings.IndexFunc(text, unicode.IsLetter) == 0 {
			return `\text{` + texSafe.Replace(text) + `}`
		}
		if n.at("rPr", "sty").get("val") == "b" || n.at("rPr", "sty").get("val") == "bi" {
			return `\mathbf{` + texSafe.Replace(text) + `}`
		}
		return texSafe.Replace(text)
	case "f":
		switch prop("fPr", "type", "bar") {
		case "lin", "skw":
			return in("num") + "/" + in("den")
		}
		return `\frac` + in("num") + in("den")
	case "sSup":
		return in("e") + "^" + in("sup")
	case "sSub":
		return in("e") + "_" + in("sub")
	case "sSubSup":
		return in("e") + "_" + in("sub") + "^" + in("sup")
	case "sPre":
		return "{}_" + in("sub") + "^" + in("sup") + in("e")
	case "rad":
		if deg := kids(n.kid("deg")); deg != "" {
			return `\sqrt[` + deg + `]` + in("e")
		}
		return `\sqrt` + in("e")
	case "d":
		side := func(s string) string {
			switch s {
			case "":
				return "."
			case "{", "}":
				return `\` + s
			case "|":
				return "|"
			case "‖":
				return `\|`
			}
			return s
		}
		var parts []string
		for _, k := range n.kids {
			if k.name == "e" {
				parts = append(parts, kids(k))
			}
		}
		return `\left` + side(prop("dPr", "begChr", "(")) + " " + strings.Join(parts, texSafe.Replace(prop("dPr", "sepChr", "|"))) + `\right` + side(prop("dPr", "endChr", ")")) + " "
	case "nary":
		s := prop("naryPr", "chr", "∫")
		if name := map[string]string{"∑": `\sum`, "∏": `\prod`, "∫": `\int`, "∬": `\iint`, "∭": `\iiint`, "∮": `\oint`, "⋃": `\bigcup`, "⋂": `\bigcap`}[s]; name != "" {
			s = name
		}
		if kids(n.kid("sub")) != "" {
			s += "_" + in("sub")
		}
		if kids(n.kid("sup")) != "" {
			s += "^" + in("sup")
		}
		return s + " " + in("e")
	case "func":
		name := strings.TrimSpace(kids(n.kid("fName")))
		plain := strings.TrimSuffix(strings.TrimPrefix(name, `\text{`), "}")
		if s, ok := mathSymbols[plain]; ok && s.class == 'f' {
			name = `\` + plain
		}
		return name + " " + in("e")
	case "acc":
		cmd := map[string]string{"̂": "hat", "̅": "bar", "̄": "bar", "⃗": "vec", "̃": "tilde", "̇": "dot", "̈": "ddot"}[prop("accPr", "chr", "̂")]
		if cmd == "" {
			cmd = "hat"
		}
		return `\` + cmd + in("e")
	case "bar":
		if prop("barPr", "pos", "bot") == "top" {
			return `\overline` + in("e")
		}
		return `\underline` + in("e")
	case "limLow":
		return in("e") + "_" + in("lim")
	case "limUpp":
		return `\overset` + in("lim") + in("e")
	case "m", "eqArr":
		var rows []string
		for _, k := range n.kids {
			if k.name == "e" {
				rows = append(rows, kids(k))
			}
			if k.name == "mr" {
				var cells []string
				for _, e := range k.kids {
					cells = append(cells, kids(e))
				}
				rows = append(rows, strings.Join(cells, " & "))
			}
		}
		name := "matrix"
		if n.name == "eqArr" {
			name = "aligned"
			for i := range rows {
				rows[i] = strings.ReplaceAll(rows[i], `\&`, "&")
			}
		}
		return `\begin{` + name + `}` + strings.Join(rows, ` \\ `) + `\end{` + name + `}`
	}
	return kids(n)
}
