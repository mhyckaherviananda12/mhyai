package engine

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"

	"github.com/go-pdf/fpdf"
)

// Menerjemahkan perintah gambar di halaman PDF menjadi tulisan, garis, kotak, dan gambar beserta letaknya.
// Satuannya poin, dihitung dari pojok kiri atas halaman.

type pdfFont struct {
	name   string
	face   string
	bold   bool
	italic bool
	two    bool // satu huruf memakai dua bita
	width  map[int]float64
	plain  float64 // lebar bawaan
	uni    map[int]string
	enc    *[256]string
	scale  float64 // satuan lebarnya, beda untuk huruf Type3
	tex    bool
	poor   bool // hurufnya tidak bisa diterjemahkan
}

// Nama-nama huruf di tabel PDF

var glyphNames = func() map[string]string {
	out := map[string]string{"space": " ", "exclam": "!", "quotedbl": `"`, "numbersign": "#", "dollar": "$", "percent": "%", "ampersand": "&", "quotesingle": "'", "quoteright": "’", "quoteleft": "‘",
		"parenleft": "(", "parenright": ")", "asterisk": "*", "plus": "+", "comma": ",", "hyphen": "-", "period": ".", "slash": "/", "colon": ":", "semicolon": ";", "less": "<", "equal": "=", "greater": ">",
		"question": "?", "at": "@", "bracketleft": "[", "backslash": `\`, "bracketright": "]", "asciicircum": "^", "underscore": "_", "grave": "`", "braceleft": "{", "bar": "|", "braceright": "}", "asciitilde": "~",
		"exclamdown": "¡", "cent": "¢", "sterling": "£", "fraction": "⁄", "yen": "¥", "florin": "ƒ", "section": "§", "currency": "¤", "quotedblleft": "“", "quotedblright": "”", "guillemotleft": "«", "guillemotright": "»",
		"guilsinglleft": "‹", "guilsinglright": "›", "fi": "fi", "fl": "fl", "ff": "ff", "ffi": "ffi", "ffl": "ffl", "f_i": "fi", "f_l": "fl", "f_f": "ff", "f_f_i": "ffi", "f_f_l": "ffl", "t_i": "ti", "t_t": "tt",
		"endash": "–", "emdash": "—", "dagger": "†", "daggerdbl": "‡", "periodcentered": "·", "middot": "·", "paragraph": "¶", "bullet": "•", "quotesinglbase": "‚", "quotedblbase": "„", "ellipsis": "…", "perthousand": "‰",
		"questiondown": "¿", "acute": "´", "circumflex": "ˆ", "tilde": "˜", "macron": "¯", "breve": "˘", "dotaccent": "˙", "dieresis": "¨", "ring": "˚", "cedilla": "¸", "ogonek": "˛", "caron": "ˇ",
		"AE": "Æ", "ae": "æ", "OE": "Œ", "oe": "œ", "Oslash": "Ø", "oslash": "ø", "Lslash": "Ł", "lslash": "ł", "germandbls": "ß", "dotlessi": "ı", "ordfeminine": "ª", "ordmasculine": "º", "Eth": "Ð", "eth": "ð", "Thorn": "Þ", "thorn": "þ",
		"copyright": "©", "registered": "®", "trademark": "™", "degree": "°", "plusminus": "±", "onehalf": "½", "onequarter": "¼", "threequarters": "¾", "onesuperior": "¹", "twosuperior": "²", "threesuperior": "³", "multiply": "×", "divide": "÷",
		"logicalnot": "¬", "brokenbar": "¦", "mu": "µ", "Euro": "€", "nbspace": " ", "sfthyphen": "-", "minus": "−", "notequal": "≠", "lessequal": "≤", "greaterequal": "≥", "approxequal": "≈", "similar": "∼", "equivalence": "≡",
		"infinity": "∞", "partialdiff": "∂", "summation": "∑", "summationtext": "∑", "summationdisplay": "∑", "product": "∏", "integral": "∫", "integraltext": "∫", "integraldisplay": "∫", "radical": "√", "radicalbig": "√", "arrowright": "→", "arrowleft": "←", "arrowup": "↑", "arrowdown": "↓",
		"arrowboth": "↔", "arrowdblright": "⇒", "arrowdblboth": "⇔", "element": "∈", "notelement": "∉", "universal": "∀", "existential": "∃", "emptyset": "∅", "union": "∪", "intersection": "∩", "logicaland": "∧", "logicalor": "∨",
		"gradient": "∇", "nabla": "∇", "delta1": "δ", "prime": "′", "asteriskmath": "∗", "dotmath": "⋅", "openbullet": "◦", "bardbl": "‖", "angbracketleft": "⟨", "angbracketright": "⟩", "proportional": "∝", "checkmark": "✓", "lozenge": "◊",
		"circle": "○", "filledbox": "■", "H22073": "□", "square": "□", "H18543": "▪", "triagrt": "►", "H18533": "●", "epsilon1": "ε", "phi1": "φ", "theta1": "ϑ", "ell": "ℓ", "circlemultiply": "⊗", "circleplus": "⊕", "visiblespace": " "}
	for i, n := range []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"} {
		out[n] = string(rune('0' + i))
		out[n+"oldstyle"] = string(rune('0' + i))
	}
	for c := 'A'; c <= 'Z'; c++ {
		out[string(c)], out[string(c+32)] = string(c), string(c+32)
	}
	marks := map[string]string{"grave": "ÀÈÌÒÙ àèìòù", "acute": "ÁÉÍÓÚÝĆŃŚŹ áéíóúýćńśź", "circumflex": "ÂÊÎÔÛ âêîôû", "tilde": "ÃÑÕ ãñõ", "dieresis": "ÄËÏÖÜŸ äëïöüÿ", "ring": "ÅŮ åů", "caron": "ČĎĚŇŘŠŤŽ čďěňřšťž", "cedilla": "ÇŞ çş", "macron": "ĀĒĪŌŪ āēīōū", "breve": "ĂĞ ăğ", "ogonek": "ĄĘ ąę", "dotaccent": "ĖĠİŻ ėġż"}
	bases := map[string]string{"grave": "AEIOU aeiou", "acute": "AEIOUYCNSZ aeiouycnsz", "circumflex": "AEIOU aeiou", "tilde": "ANO ano", "dieresis": "AEIOUY aeiouy", "ring": "AU au", "caron": "CDENRSTZ cdenrstz", "cedilla": "CS cs", "macron": "AEIOU aeiou", "breve": "AG ag", "ogonek": "AE ae", "dotaccent": "EGIZ egz"}
	for m, list := range marks {
		b := []rune(bases[m])
		for i, c := range []rune(list) {
			if c != ' ' {
				out[string(b[i])+m] = string(c)
			}
		}
	}
	greek := strings.Fields("Alpha Α Beta Β Gamma Γ Delta Δ Epsilon Ε Zeta Ζ Eta Η Theta Θ Iota Ι Kappa Κ Lambda Λ Mu Μ Nu Ν Xi Ξ Omicron Ο Pi Π Rho Ρ Sigma Σ Tau Τ Upsilon Υ Phi Φ Chi Χ Psi Ψ Omega Ω " +
		"alpha α beta β gamma γ delta δ epsilon ε zeta ζ eta η theta θ iota ι kappa κ lambda λ nu ν xi ξ omicron ο pi π rho ρ sigma σ sigma1 ς tau τ upsilon υ phi φ chi χ psi ψ omega ω")
	for i := 0; i+1 < len(greek); i += 2 {
		out[greek[i]] = greek[i+1]
	}
	return out
}()

var reOwnFont = regexp.MustCompile(`(?i)^(?:utf8)?(serif|sans|halus|kode|isi|rumus)(B|I|BI)?$`)

var reGlyphPut = regexp.MustCompile(`dup\s+(\d{1,3})\s*/([A-Za-z0-9._]+)\s+put`)

func glyphText(name string) string {
	if s, ok := glyphNames[name]; ok {
		return s
	}
	base, _, _ := strings.Cut(name, ".")
	if s, ok := glyphNames[base]; ok {
		return s
	}
	for _, p := range []string{"uni", "u"} {
		if h, ok := strings.CutPrefix(base, p); ok && len(h) >= 4 {
			if p == "uni" {
				h = h[:4]
			}
			if v, err := strconv.ParseUint(h, 16, 32); err == nil {
				return string(rune(v))
			}
		}
	}
	return ""
}

var winCodes, macCodes = func() (w, m [256]string) {
	for i := 32; i < 127; i++ {
		w[i], m[i] = string(rune(i)), string(rune(i))
	}
	for i := 160; i < 256; i++ {
		w[i] = string(rune(i))
	}
	w[160], w[173] = " ", "-"
	for i, c := range []rune("€•‚ƒ„…†‡ˆ‰Š‹Œ•Ž••‘’“”•–—˜™š›œ•žŸ") {
		w[128+i] = string(c)
	}
	for i, c := range []rune("ÄÅÇÉÑÖÜáàâäãåçéèêëíìîïñóòôöõúùûü†°¢£§•¶ß®©™´¨≠ÆØ∞±≤≥¥µ∂∑∏π∫ªºΩæø¿¡¬√ƒ≈∆«»… ÀÃÕŒœ–—“”‘’÷◊ÿŸ⁄€‹›ﬁﬂ‡·‚„‰ÂÊÁËÈÍÎÏÌÓÔÒÚÛÙıˆ˜¯˘˙˚¸˝˛ˇ") {
		if 128+i < 240 {
			m[128+i] = string(c)
		} else {
			m[129+i] = string(c)
		}
	}
	m[222], m[223] = "fi", "fl"
	return w, m
}()

func utf16Text(s string) string {
	var u []uint16
	for i := 0; i+1 < len(s); i += 2 {
		u = append(u, uint16(s[i])<<8|uint16(s[i+1]))
	}
	if len(s) == 1 {
		return string(rune(s[0]))
	}
	return string(utf16.Decode(u))
}

func codeOf(s string) int {
	n := 0
	for i := range len(s) {
		n = n<<8 | int(s[i])
	}
	return n
}

// readMap membaca tabel ToUnicode.
func readMap(data []byte) map[int]string {
	out := map[int]string{}
	l := pdfLex{data, 0}
	var stack []any
	for {
		v := l.next(0)
		if e, ok := v.(pdfEnd); ok {
			if e.mark == "" {
				return out
			}
			continue
		}
		w, ok := v.(pdfWord)
		if !ok {
			stack = append(stack, v)
			continue
		}
		switch w {
		case "endbfchar":
			for i := 0; i+1 < len(stack); i += 2 {
				a, ok1 := stack[i].(string)
				b, ok2 := stack[i+1].(string)
				if ok1 && ok2 {
					out[codeOf(a)] = utf16Text(b)
				}
			}
		case "endbfrange":
			for i := 0; i+2 < len(stack); i += 3 {
				a, ok1 := stack[i].(string)
				b, ok2 := stack[i+1].(string)
				if !ok1 || !ok2 {
					continue
				}
				from, to := codeOf(a), min(codeOf(b), codeOf(a)+70000)
				switch t := stack[i+2].(type) {
				case string:
					r := []rune(utf16Text(t))
					if len(r) == 0 {
						continue
					}
					for c := from; c <= to; c++ {
						out[c] = string(r[:len(r)-1]) + string(r[len(r)-1]+rune(c-from))
					}
				case []any:
					for k, x := range t {
						if s, ok := x.(string); ok && from+k <= to {
							out[from+k] = utf16Text(s)
						}
					}
				}
			}
		}
		stack = stack[:0]
	}
}

func (f *pdfFile) font(v any) *pdfFont {
	key := v
	if _, ok := v.(pdfRef); !ok {
		key = nil
	}
	if key != nil {
		if t := f.fonts[key]; t != nil {
			return t
		}
	}
	d := f.dict(v)
	t := &pdfFont{width: map[int]float64{}, scale: 0.001, name: f.name(d["BaseFont"])}
	if key != nil {
		f.fonts[key] = t
	}
	if len(t.name) > 7 && t.name[6] == '+' {
		t.name = t.name[7:]
	}
	if s := f.dict(d["ToUnicode"]); s != nil {
		st, _ := f.get(d["ToUnicode"]).(*pdfStream)
		t.uni = readMap(f.decode(st))
	}
	desc := f.dict(d["FontDescriptor"])
	sub := f.name(d["Subtype"])
	if sub == "Type0" {
		t.two = true
		kid := pdfDict{}
		if list := f.list(d["DescendantFonts"]); len(list) > 0 {
			kid = f.dict(list[0])
		}
		desc = f.dict(kid["FontDescriptor"])
		t.plain = f.num(kid["DW"], 1000)
		w := f.list(kid["W"])
		for i := 0; i < len(w); {
			from := int(f.num(w[i], 0))
			if i+1 >= len(w) {
				break
			}
			if list := f.list(w[i+1]); list != nil {
				for k, x := range list {
					t.width[from+k] = f.num(x, 1000)
				}
				i += 2
				continue
			}
			if i+2 >= len(w) {
				break
			}
			to, v := int(f.num(w[i+1], 0)), f.num(w[i+2], 1000)
			for c := from; c <= to && c < from+70000; c++ {
				t.width[c] = v
			}
			i += 3
		}
		t.poor = len(t.uni) == 0
	} else {
		first := int(f.num(d["FirstChar"], 0))
		for i, x := range f.list(d["Widths"]) {
			t.width[first+i] = f.num(x, 0)
		}
		t.plain = f.num(desc["MissingWidth"], 0)
		if sub == "Type3" {
			t.scale = 0.001
			if m := f.list(d["FontMatrix"]); len(m) == 6 {
				t.scale = math.Abs(f.num(m[0], 0.001))
			}
		}
		enc := winCodes
		base := f.name(d["Encoding"])
		e := f.dict(d["Encoding"])
		if e != nil {
			base = f.name(e["BaseEncoding"])
		}
		if base == "MacRomanEncoding" {
			enc = macCodes
		}
		if base == "" && sub == "Type1" || base == "StandardEncoding" {
			enc['\''], enc['`'] = "’", "‘"
		}
		if base == "" && e == nil && sub != "TrueType" {
			// Huruf LaTeX menyimpan daftar namanya di dalam berkas hurufnya.
			if s, ok := f.get(desc["FontFile"]).(*pdfStream); ok {
				for _, m := range reGlyphPut.FindAllSubmatch(f.decode(s), 256) {
					if c, err := strconv.Atoi(string(m[1])); err == nil && c < 256 {
						if g := glyphText(string(m[2])); g != "" {
							enc[c] = g
						}
					}
				}
			}
		}
		at, named, known := 0, 0, 0
		for _, x := range f.list(e["Differences"]) {
			switch v := f.get(x).(type) {
			case float64:
				at = int(v)
			case pdfName:
				if at >= 0 && at < 256 {
					named++
					if enc[at] = glyphText(string(v)); enc[at] != "" {
						known++
					}
				}
				at++
			}
		}
		t.enc = &enc
		t.poor = len(t.uni) == 0 && (sub == "Type3" && known*2 < named || named > 4 && known*3 < named)
		if len(t.width) == 0 {
			t.plain = 0
		}
	}
	low := strings.ToLower(t.name + " " + f.name(desc["FontFamily"]))
	flags := int(f.num(desc["Flags"], 0))
	t.bold = strings.Contains(low, "bold") || strings.Contains(low, "black") || strings.Contains(low, "heavy") || strings.HasPrefix(low, "cmbx") || strings.Contains(low, "-medi") || f.num(desc["FontWeight"], 400) >= 650 || flags&(1<<18) != 0
	t.italic = strings.Contains(low, "italic") || strings.Contains(low, "oblique") || strings.HasPrefix(low, "cmti") || strings.Contains(low, "-ital") || strings.HasPrefix(low, "cmmi") || flags&64 != 0 && f.num(desc["ItalicAngle"], 0) != 0
	t.tex = strings.HasPrefix(low, "cm") || strings.HasPrefix(low, "lm") || strings.HasPrefix(low, "sfrm") || strings.Contains(low, "nimbus") || strings.HasPrefix(low, "msbm") || strings.HasPrefix(low, "ec-")
	t.face = faceOf(t.name)
	if m := reOwnFont.FindStringSubmatch(t.name); m != nil || t.name == "" {
		// Huruf di PDF buatan bot sendiri.
		if t.face = t.guess(); m != nil {
			t.bold, t.italic = strings.Contains(m[2], "B"), strings.Contains(m[2], "I")
			if m[1] != "isi" && m[1] != "rumus" {
				t.face = m[1]
			}
		}
		t.name = map[string]string{"serif": "Times New Roman", "sans": "Arial", "halus": "Calibri", "kode": "Courier New"}[t.face]
	}
	if t.face == "halus" && flags&2 != 0 && !strings.Contains(low, "calibri") && !strings.Contains(low, "carlito") {
		t.face = "serif"
	}
	if flags&1 != 0 && strings.Contains(low, "cour") {
		t.face = "kode"
	}
	return t
}

// guess menebak jenis huruf tanpa nama dari lebar huruf-hurufnya.
func (t *pdfFont) guess() string {
	known := map[string][4]float64{"serif": {444, 444, 500, 500}, "sans": {556, 556, 556, 556}, "halus": {479, 498, 525, 527}}
	if t.bold {
		known = map[string][4]float64{"serif": {500, 444, 556, 500}, "sans": {556, 556, 611, 611}, "halus": {494, 503, 537, 538}}
	}
	best, least := "serif", 1e9
	for face, w := range known {
		sum, n := 0.0, 0
		for c, v := range t.width {
			if i := strings.Index("aeno", t.uni[c]); i >= 0 && len(t.uni[c]) == 1 {
				sum += math.Abs(v - w[i])
				n++
			}
		}
		if n > 0 && sum/float64(n) < least {
			best, least = face, sum/float64(n)
		}
	}
	return best
}

// letters memecah tulisan menjadi huruf beserta lebarnya.
func (t *pdfFont) letters(s string, each func(text string, width float64, space bool)) {
	step := 1
	if t.two {
		step = 2
	}
	for i := 0; i+step <= len(s); i += step {
		c := codeOf(s[i : i+step])
		w, ok := t.width[c]
		if !ok {
			w = t.plain
		}
		text, have := t.uni[c]
		if !have && t.enc != nil {
			text = t.enc[c&255]
			have = text != ""
		}
		if t.enc != nil && have && (text == "\x00" || text == "") {
			text = t.enc[c&255]
		}
		if w == 0 && len(t.width) == 0 {
			// Huruf bawaan PDF tidak menyebut lebarnya.
			w = coreWidth(c, t)
		}
		if !have && c != 32 && w > 0 {
			text = "\ufffd"
		}
		each(text, w*t.scale, !t.two && c == 32)
	}
}

var (
	coreMu    sync.Mutex
	corePDF   *fpdf.Fpdf
	coreKnown = map[string]float64{}
)

// coreWidth mencari lebar huruf bawaan PDF, yaitu Times, Helvetica, dan Courier.
func coreWidth(c int, t *pdfFont) float64 {
	family, style := map[string]string{"serif": "Times", "kode": "Courier"}[t.face], ""
	if family == "" {
		family = "Helvetica"
	}
	if t.bold {
		style = "B"
	}
	if t.italic {
		style += "I"
	}
	key := family + style + strconv.Itoa(c&255)
	coreMu.Lock()
	defer coreMu.Unlock()
	if w, ok := coreKnown[key]; ok {
		return w
	}
	if corePDF == nil {
		corePDF = fpdf.New("P", "pt", "A4", "")
	}
	corePDF.SetFont(family, style, 100)
	w := corePDF.GetStringWidth(string([]byte{byte(c)})) * 10
	coreKnown[key] = w
	return w
}

// Isi halaman

type matrix [6]float64

func (a matrix) mul(b matrix) matrix {
	return matrix{a[0]*b[0] + a[1]*b[2], a[0]*b[1] + a[1]*b[3], a[2]*b[0] + a[3]*b[2], a[2]*b[1] + a[3]*b[3], a[4]*b[0] + a[5]*b[2] + b[4], a[4]*b[1] + a[5]*b[3] + b[5]}
}

func (a matrix) at(x, y float64) (float64, float64) {
	return x*a[0] + y*a[2] + a[4], x*a[1] + y*a[3] + a[5]
}

type pdfMark struct {
	s       string
	x, y, w float64 // y adalah garis dasarnya
	size    float64
	font    *pdfFont
	color   [3]int
	under   bool
	gone    bool // sudah masuk tabel, gambar, atau kepala halaman
	after   bool // ada spasi sebelum huruf ini di berkasnya
	back    ink
}

type pdfBox struct {
	x0, y0, x1, y1 float64
	color          [3]int
	gone           bool
}

func (b pdfBox) w() float64 { return b.x1 - b.x0 }
func (b pdfBox) h() float64 { return b.y1 - b.y0 }

func (b pdfBox) join(o pdfBox) pdfBox {
	return pdfBox{x0: math.Min(b.x0, o.x0), y0: math.Min(b.y0, o.y0), x1: math.Max(b.x1, o.x1), y1: math.Max(b.y1, o.y1), color: b.color}
}

func (b pdfBox) near(o pdfBox, gap float64) bool {
	return b.x0-gap <= o.x1 && o.x0-gap <= b.x1 && b.y0-gap <= o.y1 && o.y0-gap <= b.y1
}

func (b pdfBox) has(x, y float64) bool { return x >= b.x0 && x <= b.x1 && y >= b.y0 && y <= b.y1 }

type pdfPage struct {
	w, h  float64
	marks []pdfMark
	pics  []pdfBox
	rules []pdfBox // garis lurus tipis, mendatar atau tegak
	fills []pdfBox // kotak berwarna
	art   []pdfBox // lengkungan, garis miring, dan bentuk lain
	bad   int      // huruf yang tidak bisa diterjemahkan
	total int
	turns int // huruf yang miring atau tegak
}

type pdfState struct {
	ctm          matrix
	fill, stroke [3]int
	fillN        int
	width        float64
	font         *pdfFont
	size         float64
	char, word   float64
	stretch      float64
	lead, rise   float64
	mode         int
	clip         pdfBox
	tint, tintS  bool
}

func (f *pdfFile) page(p pdfDict) (out *pdfPage) {
	box := func(k string) (b [4]float64, ok bool) {
		l := f.list(p[k])
		if len(l) != 4 {
			return b, false
		}
		for i := range b {
			b[i] = f.num(l[i], 0)
		}
		b = [4]float64{math.Min(b[0], b[2]), math.Min(b[1], b[3]), math.Max(b[0], b[2]), math.Max(b[1], b[3])}
		return b, b[2]-b[0] > 10 && b[3]-b[1] > 10
	}
	b, ok := box("CropBox")
	if !ok {
		if b, ok = box("MediaBox"); !ok {
			b = [4]float64{0, 0, 595, 842}
		}
	}
	w, h := b[2]-b[0], b[3]-b[1]
	m := matrix{1, 0, 0, -1, -b[0], b[3]}
	switch turn := ((int(f.num(p["Rotate"], 0))%360 + 360) % 360); turn {
	case 90:
		m = m.mul(matrix{0, 1, -1, 0, h, 0})
		w, h = h, w
	case 180:
		m = m.mul(matrix{-1, 0, 0, -1, w, h})
	case 270:
		m = m.mul(matrix{0, -1, 1, 0, 0, w})
		w, h = h, w
	}
	out = &pdfPage{w: w, h: h}
	defer func() {
		if r := recover(); r != nil {
			logs.add("Ada bagian halaman PDF yang tidak bisa dibaca")
		}
	}()
	var data []byte
	switch c := f.get(p["Contents"]).(type) {
	case *pdfStream:
		data = f.decode(c)
	case []any:
		for _, x := range c {
			if s, ok := f.get(x).(*pdfStream); ok {
				data = append(append(data, f.decode(s)...), '\n')
			}
		}
	}
	st := pdfState{ctm: m, stretch: 1, width: 1, fillN: 1, clip: pdfBox{x1: w, y1: h}}
	r := &pdfRun{f: f, out: out}
	r.run(data, f.dict(p["Resources"]), st, 0)
	return out
}

type pdfRun struct {
	f     *pdfFile
	out   *pdfPage
	steps int
}

func toRGB(v []float64) [3]int {
	c := func(x float64) int { return int(math.Round(between(x, 0, 1) * 255)) }
	switch len(v) {
	case 1:
		return [3]int{c(v[0]), c(v[0]), c(v[0])}
	case 3:
		return [3]int{c(v[0]), c(v[1]), c(v[2])}
	case 4:
		k := 1 - v[3]
		return [3]int{c((1 - v[0]) * k), c((1 - v[1]) * k), c((1 - v[2]) * k)}
	}
	return [3]int{}
}

func (r *pdfRun) run(data []byte, res pdfDict, st pdfState, deep int) {
	f, out := r.f, r.out
	l := pdfLex{data, 0}
	var args []any
	var stack []pdfState
	num := func(i int) float64 {
		if i < len(args) {
			n, _ := args[i].(float64)
			return n
		}
		return 0
	}
	nums := func() []float64 {
		var v []float64
		for _, a := range args {
			if n, ok := a.(float64); ok {
				v = append(v, n)
			}
		}
		return v
	}
	tm, line := matrix{1, 0, 0, 1, 0, 0}, matrix{1, 0, 0, 1, 0, 0}
	type seg struct {
		x0, y0, x1, y1 float64
		curve          bool
	}
	var path []seg
	var px, py, sx, sy float64
	clip := false
	add := func(x, y float64, curve bool) {
		path = append(path, seg{px, py, x, y, curve})
		px, py = x, y
	}
	show := func(s string) {
		t := st.font
		if t == nil {
			return
		}
		m := tm.mul(st.ctm)
		size := st.size * math.Hypot(m[2], m[3])
		straight := math.Abs(m[1]) < 0.02*math.Abs(m[0]) && m[0]*st.size > 0
		spaced := false
		t.letters(s, func(text string, width float64, space bool) {
			w := width * st.size
			step := w + st.char
			if space {
				step += st.word
			}
			step *= st.stretch
			x, y := matrix{1, 0, 0, 1, 0, st.rise}.mul(tm).mul(st.ctm).at(0, 0)
			out.total++
			if text == "\ufffd" {
				out.bad++
			}
			if !straight && strings.TrimSpace(text) != "" {
				out.turns++
			}
			if clean := strings.TrimSpace(fromLigature.Replace(strings.ReplaceAll(text, "\ufffd", "\ue001"))); clean == "" {
				spaced = true
			} else if straight && st.mode != 3 && st.mode != 7 && size > 0.5 && x > -5 && x < out.w+5 && y > -5 && y < out.h+20 && len(out.marks) < 400000 {
				out.marks = append(out.marks, pdfMark{s: strings.ReplaceAll(clean, "\ue001", "\ufffd"), x: x, y: y, w: w * st.stretch * math.Hypot(tm[0], tm[1]) * math.Hypot(st.ctm[0], st.ctm[1]), size: size, font: t, color: st.fill, after: spaced})
				spaced = false
			}
			tm = matrix{1, 0, 0, 1, step, 0}.mul(tm)
		})
	}
	paint := func(fill, stroke bool) {
		defer func() {
			if clip && len(path) > 0 {
				b := pdfBox{x0: 1e9, y0: 1e9, x1: -1e9, y1: -1e9}
				for _, s := range path {
					b = b.join(pdfBox{x0: math.Min(s.x0, s.x1), y0: math.Min(s.y0, s.y1), x1: math.Max(s.x0, s.x1), y1: math.Max(s.y0, s.y1)})
				}
				c := &st.clip
				c.x0, c.y0, c.x1, c.y1 = math.Max(c.x0, b.x0), math.Max(c.y0, b.y0), math.Min(c.x1, b.x1), math.Min(c.y1, b.y1)
			}
			clip, path = false, nil
		}()
		if !fill && !stroke || len(path) == 0 || len(out.art) > 60000 || len(out.rules) > 60000 {
			return
		}
		cut := func(b pdfBox) (pdfBox, bool) {
			b.x0, b.y0, b.x1, b.y1 = math.Max(b.x0, st.clip.x0), math.Max(b.y0, st.clip.y0), math.Min(b.x1, st.clip.x1), math.Min(b.y1, st.clip.y1)
			return b, b.x1 >= b.x0 && b.y1 >= b.y0
		}
		all := pdfBox{x0: 1e9, y0: 1e9, x1: -1e9, y1: -1e9}
		square := true
		for _, s := range path {
			all = all.join(pdfBox{x0: math.Min(s.x0, s.x1), y0: math.Min(s.y0, s.y1), x1: math.Max(s.x0, s.x1), y1: math.Max(s.y0, s.y1)})
			if s.curve || math.Abs(s.x0-s.x1) > 0.3 && math.Abs(s.y0-s.y1) > 0.3 {
				square = false
			}
		}
		b, ok := cut(all)
		if !ok {
			return
		}
		if fill {
			b.color = st.fill
			white := st.fill[0] > 250 && st.fill[1] > 250 && st.fill[2] > 250
			switch {
			case square && len(path) <= 5 && (b.w() < 2.6 || b.h() < 2.6):
				if !white && (b.w() > 4 || b.h() > 4) {
					out.rules = append(out.rules, b)
				}
			case square && len(path) <= 5:
				out.fills = append(out.fills, b)
			case square && len(path)%4 == 0 || square && len(path)%5 == 0:
				// Beberapa kotak dalam satu perintah.
				n := 4
				if len(path)%5 == 0 {
					n = 5
				}
				for i := 0; i+n <= len(path); i += n {
					one := pdfBox{x0: 1e9, y0: 1e9, x1: -1e9, y1: -1e9}
					for _, s := range path[i : i+n] {
						one = one.join(pdfBox{x0: math.Min(s.x0, s.x1), y0: math.Min(s.y0, s.y1), x1: math.Max(s.x0, s.x1), y1: math.Max(s.y0, s.y1)})
					}
					if one, ok = cut(one); !ok {
						continue
					}
					if one.color = st.fill; one.w() < 2.6 || one.h() < 2.6 {
						if !white {
							out.rules = append(out.rules, one)
						}
					} else {
						out.fills = append(out.fills, one)
					}
				}
			case !white:
				out.art = append(out.art, b)
			}
		}
		if stroke {
			white := st.stroke[0] > 250 && st.stroke[1] > 250 && st.stroke[2] > 250
			if white {
				return
			}
			thick := st.width * math.Sqrt(math.Abs(st.ctm[0]*st.ctm[3]-st.ctm[1]*st.ctm[2]))
			for _, s := range path {
				one := pdfBox{x0: math.Min(s.x0, s.x1), y0: math.Min(s.y0, s.y1), x1: math.Max(s.x0, s.x1), y1: math.Max(s.y0, s.y1)}
				if one, ok = cut(one); !ok || one.w() < 0.1 && one.h() < 0.1 {
					continue
				}
				if one.color = st.stroke; s.curve || one.w() > 0.6 && one.h() > 0.6 {
					out.art = append(out.art, one)
					continue
				}
				if one.w() >= one.h() {
					one.y0, one.y1 = one.y0-thick/2, one.y1+thick/2
				} else {
					one.x0, one.x1 = one.x0-thick/2, one.x1+thick/2
				}
				out.rules = append(out.rules, one)
			}
		}
	}
	space := func(name string) bool { // warna campuran yang angkanya kebalikan dari terangnya
		v := f.get(pdfName(name))
		if c := f.dict(res["ColorSpace"])[name]; c != nil {
			v = f.get(c)
		}
		if a, ok := v.([]any); ok && len(a) > 0 {
			return f.name(a[0]) == "Separation" || f.name(a[0]) == "DeviceN"
		}
		return false
	}
	paintInk := func(tint bool) ([3]int, bool) {
		v := nums()
		if len(v) == 0 {
			return [3]int{200, 200, 200}, false
		}
		if tint && len(v) == 1 {
			v[0] = 1 - v[0]
		}
		return toRGB(v), true
	}
	for {
		r.steps++
		if r.steps > 6000000 {
			return
		}
		v := l.next(0)
		if e, ok := v.(pdfEnd); ok {
			if e.mark == "" {
				return
			}
			continue
		}
		op, ok := v.(pdfWord)
		if !ok {
			if args = append(args, v); len(args) > 2000 {
				args = args[1000:]
			}
			continue
		}
		switch op {
		case "q":
			if len(stack) < 500 {
				stack = append(stack, st)
			}
		case "Q":
			if n := len(stack); n > 0 {
				st, stack = stack[n-1], stack[:n-1]
			}
		case "cm":
			st.ctm = matrix{num(0), num(1), num(2), num(3), num(4), num(5)}.mul(st.ctm)
		case "w":
			st.width = num(0)
		case "BT":
			tm, line = matrix{1, 0, 0, 1, 0, 0}, matrix{1, 0, 0, 1, 0, 0}
		case "Tf":
			if len(args) >= 2 {
				name, _ := args[len(args)-2].(pdfName)
				if v := f.dict(res["Font"])[string(name)]; v != nil {
					st.font = f.font(v)
				}
				st.size, _ = args[len(args)-1].(float64)
			}
		case "Tc":
			st.char = num(0)
		case "Tw":
			st.word = num(0)
		case "Tz":
			st.stretch = num(0) / 100
		case "TL":
			st.lead = num(0)
		case "Ts":
			st.rise = num(0)
		case "Tr":
			st.mode = int(num(0))
		case "Td", "TD":
			if op == "TD" {
				st.lead = -num(1)
			}
			line = matrix{1, 0, 0, 1, num(0), num(1)}.mul(line)
			tm = line
		case "Tm":
			line = matrix{num(0), num(1), num(2), num(3), num(4), num(5)}
			tm = line
		case "T*":
			line = matrix{1, 0, 0, 1, 0, -st.lead}.mul(line)
			tm = line
		case "Tj", "'", `"`:
			if op != "Tj" {
				if op == `"` {
					st.word, st.char = num(0), num(1)
				}
				line = matrix{1, 0, 0, 1, 0, -st.lead}.mul(line)
				tm = line
			}
			if len(args) > 0 {
				s, _ := args[len(args)-1].(string)
				show(s)
			}
		case "TJ":
			if len(args) > 0 {
				list, _ := args[len(args)-1].([]any)
				for _, x := range list {
					switch x := x.(type) {
					case string:
						show(x)
					case float64:
						tm = matrix{1, 0, 0, 1, -x / 1000 * st.size * st.stretch, 0}.mul(tm)
					}
				}
			}
		case "g":
			st.fill = toRGB([]float64{num(0)})
			st.tint = false
		case "G":
			st.stroke = toRGB([]float64{num(0)})
		case "rg":
			st.fill = toRGB([]float64{num(0), num(1), num(2)})
		case "RG":
			st.stroke = toRGB([]float64{num(0), num(1), num(2)})
		case "k":
			st.fill = toRGB([]float64{num(0), num(1), num(2), num(3)})
		case "K":
			st.stroke = toRGB([]float64{num(0), num(1), num(2), num(3)})
		case "cs", "CS":
			if len(args) > 0 {
				name, _ := args[0].(pdfName)
				if op == "cs" {
					st.tint, st.fill = space(string(name)), [3]int{}
				} else {
					st.tintS, st.stroke = space(string(name)), [3]int{}
				}
			}
		case "sc", "scn":
			st.fill, _ = paintInk(st.tint)
		case "SC", "SCN":
			st.stroke, _ = paintInk(st.tintS)
		case "m":
			px, py = st.ctm.at(num(0), num(1))
			sx, sy = px, py
		case "l":
			x, y := st.ctm.at(num(0), num(1))
			add(x, y, false)
		case "c":
			x, y := st.ctm.at(num(4), num(5))
			add(x, y, true)
		case "v", "y":
			x, y := st.ctm.at(num(2), num(3))
			add(x, y, true)
		case "h":
			if px != sx || py != sy {
				add(sx, sy, false)
			}
		case "re":
			x, y, w, h := num(0), num(1), num(2), num(3)
			px, py = st.ctm.at(x, y)
			sx, sy = px, py
			for _, c := range [][2]float64{{x + w, y}, {x + w, y + h}, {x, y + h}, {x, y}} {
				a, b := st.ctm.at(c[0], c[1])
				add(a, b, false)
			}
		case "W", "W*":
			clip = true
		case "n":
			paint(false, false)
		case "f", "F", "f*":
			paint(true, false)
		case "S", "s":
			if op == "s" && (px != sx || py != sy) {
				add(sx, sy, false)
			}
			paint(false, true)
		case "B", "B*", "b", "b*":
			if op[0] == 'b' && (px != sx || py != sy) {
				add(sx, sy, false)
			}
			paint(true, true)
		case "sh":
			if st.clip.w() > 3 && st.clip.h() > 3 && st.clip.w() < out.w*0.97 {
				out.art = append(out.art, st.clip)
			}
		case "BI":
			// Gambar yang ditulis langsung di halaman. Isinya dilewati.
			for {
				v := l.next(0)
				if w, ok := v.(pdfWord); ok && w == "ID" {
					break
				}
				if e, ok := v.(pdfEnd); ok && e.mark == "" {
					return
				}
			}
			for l.i++; l.i+2 < len(l.b); l.i++ {
				if l.b[l.i] == 'E' && l.b[l.i+1] == 'I' && pdfSpace(l.b[l.i-1]) && (l.i+2 >= len(l.b) || pdfSpace(l.b[l.i+2])) {
					l.i += 2
					break
				}
			}
			r.picture(st)
		case "Do":
			if len(args) == 0 || deep > 12 {
				break
			}
			name, _ := args[len(args)-1].(pdfName)
			x, _ := f.get(f.dict(res["XObject"])[string(name)]).(*pdfStream)
			if x == nil {
				break
			}
			switch f.name(x.dict["Subtype"]) {
			case "Image":
				r.picture(st)
			case "Form":
				in := st
				if m := f.list(x.dict["Matrix"]); len(m) == 6 {
					in.ctm = matrix{f.num(m[0], 1), f.num(m[1], 0), f.num(m[2], 0), f.num(m[3], 1), f.num(m[4], 0), f.num(m[5], 0)}.mul(st.ctm)
				}
				own := f.dict(x.dict["Resources"])
				if own == nil {
					own = res
				}
				r.run(f.decode(x), own, in, deep+1)
			}
		}
		args = args[:0]
	}
}

func (r *pdfRun) picture(st pdfState) {
	b := pdfBox{x0: 1e9, y0: 1e9, x1: -1e9, y1: -1e9}
	for _, c := range [][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
		x, y := st.ctm.at(c[0], c[1])
		b = b.join(pdfBox{x0: x, y0: y, x1: x, y1: y})
	}
	b.x0, b.y0, b.x1, b.y1 = math.Max(b.x0, st.clip.x0), math.Max(b.y0, st.clip.y0), math.Min(b.x1, st.clip.x1), math.Min(b.y1, st.clip.y1)
	if b.w() > 2 && b.h() > 2 && len(r.out.pics) < 5000 {
		r.out.pics = append(r.out.pics, b)
	}
}
