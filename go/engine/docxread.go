package engine

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"math"
	"path"
	"strconv"
	"strings"
)

// Membaca berkas Word kiriman orang beserta gaya, penomoran, dan gambarnya, supaya bisa ditata ulang menjadi PDF
// tanpa AI. Yang menggambarnya ada di docxpdf.go.

type xnode struct {
	name string
	attr map[string]string // tanpa awalan, kecuali tautan yang berawalan r:
	kids []*xnode
	text string
}

func readXML(data []byte) *xnode {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	root := &xnode{}
	stack := []*xnode{root}
	for count := 0; count < 3000000; count++ {
		tok, err := d.Token()
		if err != nil {
			break
		}
		top := stack[len(stack)-1]
		switch v := tok.(type) {
		case xml.StartElement:
			n := &xnode{name: v.Name.Local}
			if len(v.Attr) > 0 {
				n.attr = make(map[string]string, len(v.Attr))
			}
			for _, a := range v.Attr {
				key := a.Name.Local
				if strings.HasSuffix(a.Name.Space, "/relationships") {
					key = "r:" + key
				}
				n.attr[key] = a.Value
			}
			if len(stack) > 400 {
				return root
			}
			top.kids = append(top.kids, n)
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if top.name == "t" || top.name == "v" || top.name == "instrText" || top.name == "posOffset" || top.name == "align" {
				top.text += string(v)
			}
		}
	}
	return root
}

func (n *xnode) kid(name string) *xnode {
	if n != nil {
		for _, k := range n.kids {
			if k.name == name {
				return k
			}
		}
	}
	return nil
}

// at menelusuri anak demi anak.
func (n *xnode) at(names ...string) *xnode {
	for _, name := range names {
		n = n.kid(name)
	}
	return n
}

// deep mencari keturunan pertama dengan nama itu.
func (n *xnode) deep(name string) *xnode {
	if n == nil {
		return nil
	}
	for _, k := range n.kids {
		if k.name == name {
			return k
		}
		if f := k.deep(name); f != nil {
			return f
		}
	}
	return nil
}

func (n *xnode) get(key string) string {
	if n == nil {
		return ""
	}
	return n.attr[key]
}

func (n *xnode) val(name string) string { return n.kid(name).get("val") }

func (n *xnode) num(key string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSuffix(n.get(key), "pt"), 64)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

// yes membaca sifat ya atau tidak, misalnya <w:b/> dan <w:b w:val="0"/>.
func (n *xnode) yes() bool {
	if n == nil {
		return false
	}
	switch n.get("val") {
	case "0", "false", "off", "none":
		return false
	}
	return true
}

// xstack adalah sifat bertumpuk. Yang belakang mengalahkan yang depan.
type xstack []*xnode

func (s xstack) kid(name string) *xnode {
	for i := len(s) - 1; i >= 0; i-- {
		if k := s[i].kid(name); k != nil {
			return k
		}
	}
	return nil
}

func (s xstack) attr(name string, keys ...string) (float64, bool) {
	for i := len(s) - 1; i >= 0; i-- {
		k := s[i].kid(name)
		for _, key := range keys {
			if k.get(key) != "" {
				return k.num(key), true
			}
		}
	}
	return 0, false
}

func (s xstack) plus(n ...*xnode) xstack {
	out := make(xstack, 0, len(s)+len(n))
	out = append(out, s...)
	for _, k := range n {
		if k != nil {
			out = append(out, k)
		}
	}
	return out
}

const twip = 25.4 / 1440 // milimeter
const emu = 1 / 36000.0

type dxFile struct {
	files  map[string]*zip.File
	styles map[string]*xnode
	plain  string // gaya paragraf bawaan
	defR   *xnode
	defP   *xnode
	levels map[string][]*xnode // tingkat penomoran tiap daftar
	starts map[string]map[int]int
	family map[string]string // daftar yang memakai penomoran sama
	count  map[string]*[9]int
	rels   map[string]map[string]string
	fonts  map[string]string // minor dan major dari tema
	colors map[string]string
	pics   map[string]picture
	notes  map[string]*xnode
	ends   map[string]*xnode
	compat int
	even   bool
	lost   map[string]int // yang tidak bisa ikut dipindahkan
}

func (f *dxFile) part(name string) *xnode {
	if z := f.files[name]; z != nil {
		return readXML(zipBig(z))
	}
	return nil
}

func zipBig(f *zip.File) []byte {
	if f.UncompressedSize64 > 60<<20 {
		return nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	var b bytes.Buffer
	if _, err := b.ReadFrom(rc); err != nil {
		return nil
	}
	return b.Bytes()
}

func (f *dxFile) links(part string) map[string]string {
	if m, ok := f.rels[part]; ok {
		return m
	}
	m := map[string]string{}
	f.rels[part] = m
	rel := f.part(path.Dir(part) + "/_rels/" + path.Base(part) + ".rels")
	for _, r := range rel.kid("Relationships").children() {
		target := r.get("Target")
		switch {
		case r.get("TargetMode") == "External":
		case strings.HasPrefix(target, "/"):
			target = target[1:]
		default:
			target = path.Join(path.Dir(part), target)
		}
		m[r.get("Id")] = target
	}
	return m
}

func (n *xnode) children() []*xnode {
	if n == nil {
		return nil
	}
	return n.kids
}

func openZip(data []byte) (*dxFile, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errOffice
	}
	f := &dxFile{files: map[string]*zip.File{}, styles: map[string]*xnode{}, levels: map[string][]*xnode{}, starts: map[string]map[int]int{}, family: map[string]string{},
		count: map[string]*[9]int{}, rels: map[string]map[string]string{}, fonts: map[string]string{}, colors: map[string]string{}, pics: map[string]picture{}, notes: map[string]*xnode{}, ends: map[string]*xnode{}, lost: map[string]int{}, compat: 12}
	for _, e := range z.File {
		f.files[e.Name] = e
	}
	return f, nil
}

func openDocx(data []byte) (*dxFile, *xnode, error) {
	f, err := openZip(data)
	if err != nil {
		return nil, nil, err
	}
	const main = "word/document.xml"
	body := f.part(main).at("document", "body")
	if body == nil {
		return nil, nil, errOffice
	}
	styles := f.part("word/styles.xml").kid("styles")
	f.defR, f.defP = styles.at("docDefaults", "rPrDefault", "rPr"), styles.at("docDefaults", "pPrDefault", "pPr")
	for _, s := range styles.children() {
		if s.name != "style" {
			continue
		}
		f.styles[s.get("styleId")] = s
		if s.get("type") == "paragraph" && (s.get("default") == "1" || s.get("default") == "true") {
			f.plain = s.get("styleId")
		}
	}
	numbering := f.part("word/numbering.xml").kid("numbering")
	shapes := map[string]*xnode{}
	for _, n := range numbering.children() {
		if n.name == "abstractNum" {
			shapes[n.get("abstractNumId")] = n
		}
	}
	for _, n := range numbering.children() {
		if n.name != "num" {
			continue
		}
		id, shape := n.get("numId"), n.val("abstractNumId")
		a := shapes[shape]
		if link := a.val("numStyleLink"); link != "" {
			for k, s := range shapes {
				if s.val("styleLink") == link {
					a, shape = s, k
				}
			}
		}
		lv := make([]*xnode, 9)
		put := func(l *xnode) {
			if i, err := strconv.Atoi(l.get("ilvl")); err == nil && i >= 0 && i < 9 {
				lv[i] = l
			}
		}
		for _, l := range a.children() {
			if l.name == "lvl" {
				put(l)
			}
		}
		f.family[id], f.starts[id] = shape, map[int]int{}
		for _, o := range n.kids {
			if o.name != "lvlOverride" {
				continue
			}
			if l := o.kid("lvl"); l != nil {
				put(l)
			}
			if s := o.kid("startOverride"); s != nil {
				i, _ := strconv.Atoi(o.get("ilvl"))
				f.starts[id][i] = int(s.num("val"))
			}
		}
		f.levels[id] = lv
	}
	for name := range f.files {
		if strings.HasPrefix(name, "word/theme/theme") && strings.HasSuffix(name, ".xml") {
			theme := f.part(name).at("theme", "themeElements")
			for _, k := range []string{"minor", "major"} {
				f.fonts[k] = theme.at("fontScheme", k+"Font", "latin").get("typeface")
			}
			for _, c := range theme.kid("clrScheme").children() {
				if v := c.kid("srgbClr").get("val"); v != "" {
					f.colors[c.name] = v
				} else {
					f.colors[c.name] = c.kid("sysClr").get("lastClr")
				}
			}
			break
		}
	}
	settings := f.part("word/settings.xml").kid("settings")
	f.even = settings.kid("evenAndOddHeaders").yes()
	for _, c := range settings.kid("compat").children() {
		if c.get("name") == "compatibilityMode" {
			f.compat = int(c.num("val"))
		}
	}
	for _, e := range []struct {
		part, root, kid string
		to              map[string]*xnode
	}{{"word/footnotes.xml", "footnotes", "footnote", f.notes}, {"word/endnotes.xml", "endnotes", "endnote", f.ends}} {
		for _, n := range f.part(e.part).kid(e.root).children() {
			if n.name == e.kid && (n.get("type") == "" || n.get("type") == "normal") {
				e.to[n.get("id")] = n
			}
		}
	}
	return f, body, nil
}

// chain mengembalikan gaya beserta induk-induknya, induk paling atas di depan.
func (f *dxFile) chain(id string) []*xnode {
	var out []*xnode
	for range 12 {
		s := f.styles[id]
		if s == nil {
			break
		}
		out = append([]*xnode{s}, out...)
		id = s.val("basedOn")
	}
	return out
}

// dxPara adalah sifat satu paragraf yang sudah digabung dengan gayanya.
type dxPara struct {
	p     xstack
	r     xstack
	style string
	list  string // nomor daftarnya, kosong bila bukan daftar
	level int
}

// paraOf menggabungkan sifat paragraf. table berisi sifat dari gaya tabel yang memuatnya.
func (f *dxFile) paraOf(n *xnode, tableP, tableR xstack) dxPara {
	ppr := n.kid("pPr")
	d := dxPara{p: xstack{}.plus(f.defP), r: xstack{}.plus(f.defR)}
	d.p, d.r = d.p.plus(tableP...), d.r.plus(tableR...)
	if d.style = ppr.val("pStyle"); f.styles[d.style] == nil {
		d.style = f.plain
	}
	number := func(from *xnode) {
		np := from.kid("numPr")
		if np == nil {
			return
		}
		if l := np.kid("ilvl"); l != nil {
			d.level = int(between(l.num("val"), 0, 8))
		}
		if id := np.kid("numId"); id != nil {
			d.list = id.get("val")
		}
		if lv := f.levels[d.list]; lv != nil && lv[d.level] != nil {
			d.p = d.p.plus(lv[d.level].kid("pPr"))
		}
	}
	for _, s := range f.chain(d.style) {
		// Gaya yang punya nomor tetapi tidak menyebut tingkatnya dicari dari tingkat yang menunjuk gaya itu.
		if np := s.at("pPr", "numPr"); np != nil && np.kid("ilvl") == nil {
			for i, l := range f.levels[np.val("numId")] {
				if l.val("pStyle") == s.get("styleId") {
					d.level = i
				}
			}
		}
		number(s.kid("pPr"))
		d.p, d.r = d.p.plus(s.kid("pPr")), d.r.plus(s.kid("rPr"))
	}
	number(ppr)
	d.p = d.p.plus(ppr)
	if d.list == "0" || f.levels[d.list] == nil {
		d.list = ""
	}
	return d
}

func (f *dxFile) runOf(base xstack, n *xnode) xstack {
	rpr := n.kid("rPr")
	if rpr == nil {
		return base
	}
	if id := rpr.val("rStyle"); id != "" {
		for _, s := range f.chain(id) {
			base = base.plus(s.kid("rPr"))
		}
	}
	return base.plus(rpr)
}

var fontFamilies = []struct{ has, face string }{
	{"courier", "kode"}, {"consol", "kode"}, {"mono", "kode"}, {"lucida console", "kode"},
	{"sans", "sans"}, {"arial", "sans"}, {"helvet", "sans"}, {"verdana", "sans"}, {"tahoma", "sans"}, {"roboto", "sans"}, {"franklin", "sans"}, {"gothic", "sans"}, {"impact", "sans"},
	{"times", "serif"}, {"serif", "serif"}, {"cambria", "serif"}, {"georgia", "serif"}, {"garamond", "serif"}, {"antiqua", "serif"}, {"bookman", "serif"}, {"roman", "serif"}, {"palatino", "serif"},
	{"century", "serif"}, {"tinos", "serif"}, {"liberation s", "serif"}, {"baskerville", "serif"}, {"constantia", "serif"}, {"minion", "serif"}, {"cmr", "serif"}, {"lmroman", "serif"}, {"nimbusrom", "serif"}, {"cmbx", "serif"}, {"cmti", "serif"},
}

// faceOf memilih huruf yang dipunyai bot dan paling mirip dengan huruf aslinya.
func faceOf(name string) string {
	name = strings.ToLower(name)
	if name == "" {
		return "serif"
	}
	for _, f := range fontFamilies {
		if strings.Contains(name, f.has) {
			return f.face
		}
	}
	return "halus"
}

func (f *dxFile) fontName(r xstack) string {
	for i := len(r) - 1; i >= 0; i-- {
		n := r[i].kid("rFonts")
		if t := n.get("asciiTheme"); t != "" {
			return f.fonts[strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(t, "HAnsi"), "Ascii"), "Bidi")]
		}
		if a := n.get("ascii"); a != "" {
			return a
		}
		if a := n.get("hAnsi"); a != "" {
			return a
		}
	}
	return ""
}

type ink struct {
	c  [3]int
	ok bool
}

func hexInk(s string) ink {
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return ink{}
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return ink{}
	}
	return ink{[3]int{int(v >> 16), int(v >> 8 & 255), int(v & 255)}, true}
}

// drawInk membaca warna di dalam gambar, misalnya isi kotak.
func (f *dxFile) drawInk(n *xnode) ink {
	for _, c := range n.children() {
		out := ink{}
		switch c.name {
		case "srgbClr":
			out = hexInk(c.get("val"))
		case "sysClr":
			out = hexInk(c.get("lastClr"))
		case "prstClr":
			out = hexInk(map[string]string{"black": "000000", "white": "FFFFFF", "red": "FF0000", "blue": "0000FF", "green": "008000", "yellow": "FFFF00", "gray": "808080"}[c.get("val")])
		case "schemeClr":
			name := c.get("val")
			if to := map[string]string{"tx1": "dk1", "tx2": "dk2", "bg1": "lt1", "bg2": "lt2"}[name]; to != "" {
				name = to
			}
			out = hexInk(f.colors[name])
		}
		if !out.ok {
			continue
		}
		mod, off := 1.0, 0.0
		if m := c.kid("lumMod"); m != nil {
			mod = m.num("val") / 100000
		}
		if m := c.kid("lumOff"); m != nil {
			off = m.num("val") / 100000
		}
		for i := range out.c {
			out.c[i] = int(between(float64(out.c[i])*mod+255*off, 0, 255))
		}
		return out
	}
	return ink{}
}

var markInks = map[string]string{"yellow": "FFFF00", "green": "00FF00", "cyan": "00FFFF", "magenta": "FF00FF", "blue": "0000FF", "red": "FF0000", "darkBlue": "000080", "darkCyan": "008080",
	"darkGreen": "008000", "darkMagenta": "800080", "darkRed": "800000", "darkYellow": "808000", "darkGray": "808080", "lightGray": "C0C0C0", "black": "000000"}

// dxType adalah rupa satu potongan tulisan.
type dxType struct {
	face   string
	style  string // B, I, atau BI
	size   float64
	color  ink
	back   ink
	under  bool
	strike bool
	raise  float64 // bagian dari ukuran huruf, di atas garis dasar
	caps   bool
	small  bool
	symbol string // huruf simbol yang isinya perlu diterjemahkan
}

func (f *dxFile) typeOf(r xstack) dxType {
	t := dxType{size: 10}
	name := f.fontName(r)
	switch low := strings.ToLower(name); {
	case low == "symbol", strings.HasPrefix(low, "wingdings"), strings.HasPrefix(low, "webdings"):
		t.symbol, t.face = low[:3], "serif"
	default:
		t.face = faceOf(name)
	}
	if s := r.kid("sz"); s != nil && s.num("val") > 0 {
		t.size = between(s.num("val")/2, 1, 400)
	}
	if r.kid("b").yes() {
		t.style = "B"
	}
	if r.kid("i").yes() {
		t.style += "I"
	}
	t.under, t.strike = r.kid("u").yes(), r.kid("strike").yes() || r.kid("dstrike").yes()
	t.caps, t.small = r.kid("caps").yes(), r.kid("smallCaps").yes()
	t.color = hexInk(r.kid("color").get("val"))
	if h := r.kid("highlight"); h != nil {
		t.back = hexInk(markInks[h.get("val")])
	} else if s := r.kid("shd"); s != nil {
		t.back = hexInk(s.get("fill"))
	}
	switch r.kid("vertAlign").get("val") {
	case "superscript":
		t.raise, t.size = 0.35, t.size*0.65
	case "subscript":
		t.raise, t.size = -0.14, t.size*0.65
	default:
		if p := r.kid("position"); p != nil {
			t.raise = p.num("val") / 2 / t.size
		}
	}
	return t
}

var symbolFont = func() map[string]map[rune]rune {
	out := map[string]map[rune]rune{"sym": {0xB7: '•', 0xAE: '→', 0xAC: '←', 0xDE: '⇒', 0xB3: '≥', 0xA3: '≤', 0xB1: '±', 0xB4: '×', 0xA5: '∞', 0xB0: '°', 0xB9: '≠', 0xBB: '≈', 0xD6: '√', 0xE5: '∑', 0xF2: '∫', 0xCE: '∈', 0xA8: '◊', 0xB6: '∂', 0xD7: '·', 0xB8: '÷', 0x2D: '−'},
		"win": {0x6C: '●', 0x6E: '▪', 0x6F: '□', 0x71: '□', 0x75: '◊', 0x76: '◊', 0x77: '◊', 0x9F: '•', 0xA7: '▪', 0xA8: '□', 0xD8: '›', 0xE0: '→', 0xE8: '→', 0xF0: '→', 0xFC: '✓', 0xFE: '✓', 0xFD: '×', 0xFB: '×', 0x46: '→', 0x4A: '•', 0x2A: '•'},
		"web": {}}
	latin, greek := []rune("abcdefghijklmnopqrstuvwxyzABCDEFGHIKLMNOPQRSTUWXYZ"), []rune("αβχδεφγηιϕκλμνοπθρστυϖωξψζΑΒΧΔΕΦΓΗΙΚΛΜΝΟΠΘΡΣΤΥΩΞΨΖ")
	for i, c := range latin {
		out["sym"][c] = greek[i]
	}
	return out
}()

func fromSymbol(font, s string) string {
	table := symbolFont[font]
	if table == nil {
		return s
	}
	return strings.Map(func(c rune) rune {
		if c >= 0xF000 && c <= 0xF0FF {
			c -= 0xF000
		}
		if to, ok := table[c]; ok {
			return to
		}
		if font != "sym" && c > ' ' {
			return '•'
		}
		return c
	}, s)
}

func letters(n int) string {
	if n < 1 {
		return ""
	}
	return strings.Repeat(string(rune('a'+(n-1)%26)), (n-1)/26+1)
}

func countAs(format string, n int) string {
	switch format {
	case "lowerLetter":
		return letters(n)
	case "upperLetter":
		return strings.ToUpper(letters(n))
	case "lowerRoman":
		return roman(n)
	case "upperRoman":
		return strings.ToUpper(roman(n))
	case "decimalZero":
		if n < 10 {
			return "0" + strconv.Itoa(n)
		}
	case "none":
		return ""
	}
	return strconv.Itoa(n)
}

// label menaikkan hitungan lalu menulis nomor atau tanda butir paragraf itu.
func (f *dxFile) label(d dxPara) (text string, l *xnode) {
	if d.list == "" {
		return "", nil
	}
	lv := f.levels[d.list]
	if l = lv[d.level]; l == nil {
		return "", nil
	}
	start := func(i int) int {
		if s, ok := f.starts[d.list][i]; ok {
			return s
		}
		if s := lv[i].kid("start"); s != nil {
			return int(s.num("val"))
		}
		return 1
	}
	key := f.family[d.list]
	if len(f.starts[d.list]) > 0 {
		key = "sendiri " + d.list
	}
	c := f.count[key]
	if c == nil {
		c = &[9]int{}
		for i := range c {
			c[i] = start(i) - 1
		}
		f.count[key] = c
	}
	c[d.level]++
	for i := d.level + 1; i < 9; i++ {
		c[i] = start(i) - 1
	}
	text = l.val("lvlText")
	if l.val("numFmt") == "bullet" {
		name := strings.ToLower(f.fontName(xstack{l.kid("rPr")}))
		switch {
		case name == "symbol" || strings.HasPrefix(name, "wingdings") || strings.HasPrefix(name, "webdings"):
			return fromSymbol(name[:3], text), l
		case strings.HasPrefix(name, "courier") && text == "o":
			return "○", l
		}
		// Tanda biasa dibiarkan, hanya lambang yang tidak punya huruf yang diterjemahkan.
		return strings.Map(func(c rune) rune {
			if to := symbolFont["sym"][c-0xF000]; c >= 0xF000 && c <= 0xF0FF && to != 0 {
				return to
			}
			return c
		}, text), l
	}
	for i := range 9 {
		mark := "%" + strconv.Itoa(i+1)
		if !strings.Contains(text, mark) {
			continue
		}
		format, n := lv[i].val("numFmt"), c[i]
		if l.kid("isLgl").yes() {
			format = "decimal"
		}
		if i < d.level && n < start(i) { // tingkat atasnya belum pernah muncul
			n = start(i)
		}
		text = strings.ReplaceAll(text, mark, countAs(format, n))
	}
	return text, l
}
