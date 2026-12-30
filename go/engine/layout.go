package engine

import (
	"regexp"
	"strconv"
	"strings"
)

// Tata letak dokumen ditulis AI di kepala dokumen, di antara dua garis ---, satu pilihan per baris.
// Yang disebut penanya dengan jelas, misalnya "spasi 1,5" atau "tanpa nomor halaman", dipasang lagi di sini
// supaya selalu dituruti walaupun AI lupa menuliskannya.

type layout struct {
	look    string // resmi, modern, atau minimalis
	font    string // serif, sans, atau halus
	size    float64
	space   float64
	w, h    float64
	margin  [4]float64 // kiri, atas, kanan, bawah dalam milimeter
	number  string     // tidak, atau letaknya seperti "bawah tengah". Kosong berarti otomatis
	numText string     // polos, halaman, atau total
	roman   bool       // bagian sebelum isi bernomor romawi
	header  string
	footer  string
	toc     bool
	color   [3]int
	columns int
	indent  bool
	align   string // J, L, C, atau kosong
	upper   bool
	english bool
	figures bool // keterangan gambarnya bernomor
}

var reEnglish = regexp.MustCompile(`(?i)\b(?:the|of|and|is|for|with|this|that)\b`)
var reIndonesian = regexp.MustCompile(`(?i)\b(?:yang|dan|di|untuk|dengan|ini|adalah|pada|dari)\b`)
var reFigureTold = regexp.MustCompile(`(?i)\b(?:gambar|figure)\s+\d`)

func (l layout) contentsTitle() string {
	switch {
	case l.look == "resmi" && l.english:
		return "TABLE OF CONTENTS"
	case l.look == "resmi":
		return "DAFTAR ISI"
	case l.english:
		return "Contents"
	}
	return "Daftar Isi"
}

// caption menyusun keterangan gambar ke n.
func (l layout) caption(text string, n int) (label, rest string) {
	rest = strings.TrimSpace(reFigure.ReplaceAllString(text, ""))
	if !l.figures || rest == "" {
		return "", rest
	}
	if l.english {
		return "Figure " + strconv.Itoa(n) + ". ", rest
	}
	return "Gambar " + strconv.Itoa(n) + ". ", rest
}

var papers = map[string][2]float64{
	"a3": {297, 420}, "a4": {210, 297}, "a5": {148, 210}, "b5": {176, 250},
	"f4": {215, 330}, "folio": {215, 330}, "letter": {215.9, 279.4}, "legal": {215.9, 355.6},
}

var inks = map[string][3]int{
	"hitam": {30, 30, 30}, "biru": {31, 87, 164}, "navy": {24, 43, 86}, "biru tua": {24, 43, 86}, "biru muda": {41, 128, 185},
	"merah": {178, 34, 34}, "maroon": {122, 24, 38}, "merah tua": {122, 24, 38}, "hijau": {33, 115, 70}, "hijau tua": {20, 80, 50},
	"ungu": {98, 60, 150}, "oranye": {200, 95, 20}, "jingga": {200, 95, 20}, "kuning": {176, 130, 10}, "emas": {150, 112, 30}, "pink": {190, 60, 115},
	"merah muda": {190, 60, 115}, "abu": {90, 96, 105}, "abu abu": {90, 96, 105}, "coklat": {115, 75, 45}, "cokelat": {115, 75, 45}, "toska": {15, 118, 110},
}

var fontNames = map[string]string{
	"times": "serif", "times new roman": "serif", "tnr": "serif", "serif": "serif", "cambria": "serif", "georgia": "serif", "garamond": "serif", "book antiqua": "serif",
	"arial": "sans", "helvetica": "sans", "sans": "sans", "verdana": "sans", "tahoma": "sans", "roboto": "sans",
	"calibri": "halus", "poppins": "halus", "inter": "halus", "open sans": "halus", "montserrat": "halus", "lato": "halus", "halus": "halus", "carlito": "halus",
}

var (
	reNumber = regexp.MustCompile(`\d+(?:[.,]\d+)?`)
	reHex    = regexp.MustCompile(`#?([0-9a-fA-F]{6})\b`)
	reOption = regexp.MustCompile(`^\s*([\p{L} ]{3,24}?)\s*[:=]\s*(.*?)\s*$`)
	reFence  = regexp.MustCompile("^\\s*```\\s*(?:markdown|md|text|plaintext)?\\s*$")
)

func numbers(s string) []float64 {
	var out []float64
	for _, m := range reNumber.FindAllString(s, -1) {
		n, _ := strconv.ParseFloat(strings.Replace(m, ",", ".", 1), 64)
		out = append(out, n)
	}
	return out
}

func denied(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "tidak", "tidak ada", "tanpa", "no", "none", "false", "-", "kosong":
		return true
	}
	return false
}

// splitLayout memisahkan pilihan tata letak dari isi dokumen.
func splitLayout(text string) (map[string]string, string) {
	opts := map[string]string{}
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(text), "\r", ""), "\n")
	// AI kadang membungkus seluruh jawabannya dengan pagar kode.
	if len(lines) > 2 && reFence.MatchString(lines[0]) {
		lines = lines[1:]
		if reFence.MatchString(lines[len(lines)-1]) {
			lines = lines[:len(lines)-1]
		}
	}
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return opts, strings.Join(lines, "\n")
	}
	for i := 1; i < len(lines) && i < 30; i++ {
		t := strings.TrimSpace(lines[i])
		if t == "---" {
			return opts, strings.TrimLeft(strings.Join(lines[i+1:], "\n"), "\n")
		}
		if t == "" {
			continue
		}
		m := reOption.FindStringSubmatch(t)
		if m == nil {
			break
		}
		opts[strings.ToLower(strings.TrimSpace(m[1]))] = strings.Trim(m[2], `"'`)
	}
	// Tidak ada penutupnya, jadi garis itu memang bagian isi.
	return map[string]string{}, strings.Join(lines, "\n")
}

var optionOrder = []string{"gaya", "kertas", "arah", "margin", "huruf", "ukuran", "spasi", "rata", "alinea", "kolom", "warna", "nomor halaman", "bentuk nomor", "nomor awal", "kepala", "kaki", "daftar isi"}

func joinLayout(opts map[string]string, body string) string {
	if len(opts) == 0 {
		return body
	}
	var s strings.Builder
	s.WriteString("---\n")
	seen := map[string]bool{}
	for _, k := range optionOrder {
		if v, ok := opts[k]; ok {
			s.WriteString(k + ": " + v + "\n")
		}
		seen[k] = true
	}
	for k, v := range opts {
		if !seen[k] {
			s.WriteString(k + ": " + v + "\n")
		}
	}
	return s.String() + "---\n" + body
}

var (
	wishPaper   = regexp.MustCompile(`(?i)\b(?:(?:ukuran|kertas|format)\s+)+(a3|a4|a5|b5|f4|folio|letter|legal)\b|\b(a3|a5|b5|f4|folio)\b`)
	wishWide    = regexp.MustCompile(`(?i)\b(?:landscape|lanskap|mendatar|(?:arah|posisi|kertas)\s+horizontal)\b`)
	wishTall    = regexp.MustCompile(`(?i)\b(?:portrait|potret)\b|\b(?:arah|posisi|kertas)\s+(?:tegak|vertikal)\b`)
	wishFont    = regexp.MustCompile(`(?i)\b(times new roman|times|arial|calibri|helvetica|cambria|georgia|verdana|tahoma|poppins|montserrat)\b`)
	wishSize    = regexp.MustCompile(`(?i)\b(?:(?:ukuran|size)\s+(?:huruf|font|tulisan)(?:nya)?|(?:huruf|font|tulisan)(?:nya)?\s+(?:ukuran|size)|times new roman|times|arial|calibri|cambria|tnr)\s*(?:ukuran\s+|jadi\s+|size\s+)?(\d{1,2})\b(?:\s*pt)?`)
	wishSpace   = regexp.MustCompile(`(?i)\bspasi(?:nya)?\s*(?:jadi\s+|baris\s+)?(ganda|tunggal|\d(?:[.,]\d+)?)`)
	wishNoNum   = regexp.MustCompile(`(?i)\b(?:tanpa|ga\s?usah|gak\s?usah|nggak usah|tidak usah|jangan(?:\s+(?:ada|pakai|pake|kasih))?|hapus(?:in|kan)?|hilang(?:in|kan)|buang)\s+(?:nomor|nomer|no\.?|angka)\s*(?:halaman|hal)(?:nya)?\b`)
	wishNum     = regexp.MustCompile(`(?i)\b(?:nomor|nomer|no\.?|angka)\s*(?:halaman|hal)(?:nya)?\b([^.\n]{0,50})`)
	wishWhere   = regexp.MustCompile(`(?i)\b(atas|bawah)\b|\b(kiri|kanan|tengah)\b`)
	wishColumns = regexp.MustCompile(`(?i)\b(?:(dua|2|tiga|3)\s+kolom|(?:layout|format|dibagi|jadi)\s+(dua|2|tiga|3)\s+kolom)\b(?:\s+(?:tabel|yaitu|isinya|berisi))?`)
	wishMargin  = regexp.MustCompile(`(?i)\bmargin(?:nya)?\s*(?:jadi\s+)?((?:\d+(?:[.,]\d+)?(?:\s*cm)?[\s,-]*){1,4})`)
	wishNoToc   = regexp.MustCompile(`(?i)\b(?:tanpa|jangan(?:\s+(?:ada|pakai|pake))?|hapus(?:in|kan)?|hilang(?:in|kan)|ga\s?usah|gak\s?usah|tidak usah)\s+daftar isi(?:nya)?\b`)
	wishToc     = regexp.MustCompile(`(?i)\bdaftar isi(?:nya)?\b`)
	wishLook    = regexp.MustCompile(`(?i)\b(?:gaya(?:nya)?|desain(?:nya)?|tampilan(?:nya)?|model(?:nya)?|yang)\s+(modern|minimalis|resmi|formal)\b`)
	wishColor   = regexp.MustCompile(`(?i)\b(?:warna(?:nya)?|nuansa|tema)\s+(?:jadi\s+|warna\s+)?(biru tua|biru muda|merah tua|merah muda|hijau tua|biru|navy|merah|maroon|hijau|ungu|oranye|jingga|kuning|emas|pink|abu abu|abu|coklat|cokelat|toska|hitam)\b`)
	wishJustify = regexp.MustCompile(`(?i)\brata\s+(?:kiri\s+(?:dan\s+)?kanan|kanan\s+(?:dan\s+)?kiri)\b|\bjustify\b`)
	wishLeft    = regexp.MustCompile(`(?i)\brata\s+kiri\b`)
)

// wishes membaca permintaan tata letak yang disebut dengan jelas.
func wishes(ask string, has map[string]string) map[string]string {
	out := map[string]string{}
	if m := wishPaper.FindStringSubmatch(ask); m != nil {
		out["kertas"] = strings.ToUpper(m[1] + m[2])
	}
	if wishWide.MatchString(ask) {
		out["arah"] = "mendatar"
	} else if wishTall.MatchString(ask) {
		out["arah"] = "tegak"
	}
	if m := wishFont.FindString(ask); m != "" {
		out["huruf"] = m
	}
	if m := wishSize.FindStringSubmatch(ask); m != nil {
		if n, _ := strconv.Atoi(m[1]); n >= 8 && n <= 20 {
			out["ukuran"] = m[1]
		}
	}
	if m := wishSpace.FindStringSubmatch(ask); m != nil {
		out["spasi"] = strings.NewReplacer("ganda", "2", "tunggal", "1").Replace(strings.ToLower(m[1]))
	}
	if wishNoNum.MatchString(ask) {
		out["nomor halaman"] = "tidak"
	} else if m := wishNum.FindStringSubmatch(ask); m != nil {
		v, h := "", ""
		for _, w := range wishWhere.FindAllStringSubmatch(m[1], -1) {
			if w[1] != "" && v == "" {
				v = strings.ToLower(w[1])
			}
			if w[2] != "" && h == "" {
				h = strings.ToLower(w[2])
			}
		}
		old := strings.ToLower(has["nomor halaman"])
		switch {
		case v != "" || h != "":
			if v == "" {
				v = "bawah"
			}
			if h == "" {
				h = "tengah"
			}
			out["nomor halaman"] = v + " " + h
		case denied(old):
			out["nomor halaman"] = "bawah tengah"
		}
	}
	if m := wishColumns.FindStringSubmatch(ask); m != nil && !strings.Contains(strings.ToLower(ask), "tabel") {
		out["kolom"] = strings.NewReplacer("dua", "2", "tiga", "3").Replace(strings.ToLower(m[1] + m[2]))
	}
	if m := wishMargin.FindStringSubmatch(ask); m != nil {
		out["margin"] = strings.TrimSpace(m[1])
	}
	if wishNoToc.MatchString(ask) {
		out["daftar isi"] = "tidak"
	} else if wishToc.MatchString(ask) {
		out["daftar isi"] = "ya"
	}
	if m := wishLook.FindStringSubmatch(ask); m != nil {
		out["gaya"] = strings.ToLower(m[1])
	}
	if m := wishColor.FindStringSubmatch(ask); m != nil {
		out["warna"] = strings.ToLower(m[1])
	}
	if wishJustify.MatchString(ask) {
		out["rata"] = "kiri kanan"
	} else if wishLeft.MatchString(ask) {
		out["rata"] = "kiri"
	}
	return out
}

// obey memasang permintaan yang jelas ke kepala dokumen.
func obey(text, ask string) string {
	opts, body := splitLayout(text)
	for k, v := range wishes(ask, opts) {
		opts[k] = v
	}
	return joinLayout(opts, body)
}

func between(v, low, high float64) float64 { return max(low, min(high, v)) }

func readLayout(opts map[string]string, body string) layout {
	get := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := opts[k]; ok {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	l := layout{look: "resmi", font: "serif", size: 12, space: 1.5, columns: 1, numText: "polos", color: inks["hitam"]}
	head := strings.ToLower(clip(strings.TrimLeft(body, "# \n:"), 60))
	letter := strings.Contains(head, "surat") || strings.Contains(head, "undangan")
	if letter {
		l.space = 1.15
	}
	switch look := strings.ToLower(get("gaya", "tema")); {
	case strings.Contains(look, "modern"), strings.Contains(look, "kreatif"):
		l.look, l.font, l.size, l.space, l.color = "modern", "halus", 11.5, 1.2, inks["biru"]
	case strings.Contains(look, "minimal"):
		l.look, l.font, l.size, l.space = "minimalis", "sans", 10.5, 1.3
	}
	if f, ok := fontNames[strings.ToLower(get("huruf", "font"))]; ok {
		l.font = f
	}
	if n := numbers(get("ukuran", "ukuran huruf")); len(n) > 0 {
		l.size = between(n[0], 8, 20)
	}
	if n := numbers(get("spasi")); len(n) > 0 {
		l.space = between(n[0], 1, 3)
	}
	paper, ok := papers[strings.ToLower(get("kertas", "ukuran kertas"))]
	if !ok {
		paper = papers["a4"]
	}
	l.w, l.h = paper[0], paper[1]
	if a := strings.ToLower(get("arah", "orientasi")); strings.Contains(a, "datar") || strings.Contains(a, "landscape") || strings.Contains(a, "lanskap") {
		l.w, l.h = l.h, l.w
	}
	side := 25.0
	if l.look != "resmi" {
		side = 22
	}
	if l.w < 180 {
		side = 16
	}
	l.margin = [4]float64{side, side, side, side}
	if n := numbers(get("margin")); len(n) > 0 {
		for i := range l.margin {
			v := n[0]
			switch {
			case len(n) >= 4 || len(n) == 3 && i < 3:
				v = n[i]
			case len(n) == 3:
				v = n[2]
			case len(n) == 2:
				v = n[i%2]
			}
			if v <= 10 { // sentimeter
				v *= 10
			}
			l.margin[i] = between(v, 8, 60)
		}
	}
	if c, ok := inks[strings.ToLower(strings.ReplaceAll(get("warna"), "-", " "))]; ok {
		l.color = c
	} else if m := reHex.FindStringSubmatch(get("warna")); m != nil {
		n, _ := strconv.ParseUint(m[1], 16, 32)
		l.color = [3]int{int(n >> 16), int(n >> 8 & 255), int(n & 255)}
	}
	// Tinta yang terlalu muda tidak terbaca di atas kertas putih.
	for l.color[0]*3+l.color[1]*6+l.color[2] > 1500 {
		for i := range l.color {
			l.color[i] = l.color[i] * 85 / 100
		}
	}
	l.number = strings.ToLower(get("nomor halaman"))
	if _, set := opts["nomor halaman"]; set && denied(l.number) {
		l.number = "tidak"
	} else if l.number == "" && letter {
		l.number = "tidak"
	} else if !strings.Contains(l.number, "atas") && !strings.Contains(l.number, "bawah") {
		l.number = "bawah tengah"
		if l.look == "modern" {
			l.number = "bawah kanan"
		}
	}
	switch f := strings.ToLower(get("bentuk nomor")); {
	case strings.Contains(f, "dari"), strings.Contains(f, "total"):
		l.numText = "total"
	case strings.Contains(f, "halaman"):
		l.numText = "halaman"
	}
	l.roman = strings.Contains(strings.ToLower(get("nomor awal")), "romawi")
	if v := get("kepala", "header"); !denied(v) {
		l.header = v
	}
	if v := get("kaki", "footer"); !denied(v) {
		l.footer = v
	}
	l.toc = !denied(get("daftar isi"))
	l.indent = !denied(get("alinea", "menjorok"))
	if n := numbers(get("kolom")); len(n) > 0 {
		l.columns = int(between(n[0], 1, 3))
	}
	switch r := strings.ToLower(get("rata")); {
	case strings.Contains(r, "kanan") && strings.Contains(r, "kiri"), strings.Contains(r, "justify"):
		l.align = "J"
	case strings.Contains(r, "tengah"):
		l.align = "C"
	case r != "":
		l.align = "L"
	case l.look == "resmi":
		l.align = "J"
	default:
		l.align = "L"
	}
	l.english = len(reEnglish.FindAllString(body, 400)) > 2*len(reIndonesian.FindAllString(body, 400))
	l.figures = l.look == "resmi" || reFigureTold.MatchString(rePic.ReplaceAllString(body, ""))
	return l
}
