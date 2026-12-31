package engine

import (
	"bytes"
	"embed"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-pdf/fpdf"
)

//go:embed huruf/*.ttf
var fontFiles embed.FS

const pt = 25.4 / 72

type entry struct {
	text  string
	level int
	page  int
}

// sheet menggambar satu dokumen. Dokumennya digambar beberapa kali karena jumlah halaman dan
// daftar isi baru diketahui sesudah semuanya tersusun.
type sheet struct {
	pdf    *fpdf.Fpdf
	l      layout
	y      float64
	col    int
	colTop float64
	gap    float64 // jarak yang ditambahkan sebelum potongan berikutnya
	lines  map[string]float64

	cover int // banyaknya halaman sampul
	body  int // halaman pertama isi, dipakai bila bagian awalnya bernomor romawi
	toc   []entry
	found []entry
	last  int // jumlah halaman dari putaran sebelumnya
	start int // halaman pertama isi dari putaran sebelumnya

	art     gallery
	figures int     // gambar bernomor yang sudah dipasang
	lead    float64 // tinggi baris dibanding ukuran hurufnya
	spots   []spot  // letak tulisan di sampul, dipakai juga oleh Word
	band    float64 // tinggi bidang warna di sampul
}

type spot struct {
	lines    []string
	from, to float64
	look     look
}

const pdfLead = 1.16

const coverGap = 3.0 // jarak di bawah gambar di sampul

// drawPDF menata seluruh halaman. Diulang sampai nomor halaman dan daftar isinya cocok.
func drawPDF(text string, lead float64, art gallery) (*sheet, string, error) {
	opts, body := splitLayout(clip(text, 60000))
	l := readLayout(opts, body)
	body = guardTable(findMath(body))
	var lines []string
	for _, s := range strings.Split(body, "\n") {
		lines = append(lines, strings.TrimRight(printable(s), " "))
	}
	l.header, l.footer = onlyBody(l.header), onlyBody(l.footer)
	blocks := parseBlocks(lines)
	var s *sheet
	last, start := 0, 0
	var toc []entry
	for range 5 {
		s = &sheet{l: l, art: art, lead: lead, last: last, start: start, toc: toc, lines: map[string]float64{}}
		if err := s.open(); err != nil {
			return nil, "", err
		}
		s.draw(blocks)
		if err := s.pdf.Error(); err != nil {
			return nil, "", err
		}
		same := s.pdf.PageCount() == last && s.body == start && len(toc) == len(s.found)
		for i := range s.found {
			same = same && toc[i] == s.found[i]
		}
		if same {
			break
		}
		last, start, toc = s.pdf.PageCount(), s.body, s.found
	}
	return s, titleOf(blocks), nil
}

func writePDF(text string, art gallery) ([]byte, int, string, error) {
	s, title, err := drawPDF(text, pdfLead, art)
	if err != nil {
		return nil, 0, "", err
	}
	s.pdf.SetTitle(title, true)
	s.pdf.SetCreator("MhyAi", true)
	var out bytes.Buffer
	if err := s.pdf.Output(&out); err != nil {
		return nil, 0, "", err
	}
	return out.Bytes(), s.pdf.PageCount(), title, nil
}

func titleOf(blocks []docBlock) string {
	for _, b := range blocks {
		if b.kind == "judul" {
			return bare(strings.ReplaceAll(b.text, "\n", " "))
		}
	}
	// Surat berkop dinamai menurut perihalnya.
	for _, b := range blocks {
		for _, r := range b.rows {
			if k := strings.ToLower(strings.TrimSpace(r[0])); b.kind == "data" && (k == "perihal" || k == "hal") && bare(r[1]) != "" {
				if t := bare(r[1]); strings.HasPrefix(strings.ToLower(t), "surat") || strings.HasPrefix(strings.ToLower(t), "undangan") {
					return t
				} else {
					return "Surat " + t
				}
			}
		}
	}
	for _, b := range blocks {
		if b.kind == "sampul" {
			return bare(strings.TrimLeft(strings.SplitN(b.text, "\n", 2)[0], "# "))
		}
		if b.text != "" && b.kind != "ttd" {
			return bare(strings.TrimLeft(strings.SplitN(b.text, "\n", 2)[0], "# "))
		}
	}
	return ""
}

func (s *sheet) open() error {
	s.pdf = fpdf.NewCustom(&fpdf.InitType{UnitStr: "mm", Size: fpdf.SizeType{Wd: s.l.w, Ht: s.l.h}})
	s.pdf.SetMargins(0, 0, 0)
	s.pdf.SetCellMargin(0)
	s.pdf.SetAutoPageBreak(false, 0)
	for _, style := range []string{"", "B", "I", "BI"} {
		data, err := fontFiles.ReadFile("huruf/" + s.l.font + style + ".ttf")
		if err != nil {
			return err
		}
		s.pdf.AddUTF8FontFromBytes("isi", style, data)
	}
	for _, f := range [][3]string{{"rumus", "", "rumus"}, {"rumus", "I", "rumusI"}, {"rumus", "B", "rumusB"}, {"kode", "", "kode"}} {
		data, err := fontFiles.ReadFile("huruf/" + f[2] + ".ttf")
		if err != nil {
			return err
		}
		s.pdf.AddUTF8FontFromBytes(f[0], f[1], data)
	}
	return s.pdf.Error()
}

// Ukuran dan halaman

func (s *sheet) lh(size float64) float64 { return size * pt * s.lead * s.l.space }

func (s *sheet) tight(size float64) float64 { return size * pt * s.lead * math.Min(s.l.space, 1.2) }

func (s *sheet) bottom() float64 { return s.l.h - s.l.margin[3] }

const gutter = 8.0

func (s *sheet) width() float64 {
	full := s.l.w - s.l.margin[0] - s.l.margin[2]
	n := float64(s.l.columns)
	return (full - gutter*(n-1)) / n
}

func (s *sheet) left() float64 { return s.l.margin[0] + float64(s.col)*(s.width()+gutter) }

func (s *sheet) top() bool { return s.y <= s.colTop+0.01 }

func (s *sheet) newPage() {
	s.pdf.AddPage()
	s.col, s.y, s.colTop, s.gap = 0, s.l.margin[1], s.l.margin[1], 0
	s.furniture()
}

func (s *sheet) next() {
	if s.col+1 < s.l.columns {
		s.col++
		s.y, s.gap = s.colTop, 0
		return
	}
	s.newPage()
}

// need pindah ke kolom atau halaman berikutnya bila sisa tempatnya kurang dari h.
func (s *sheet) need(h float64) {
	if s.y+h > s.bottom()+0.01 && !s.top() {
		s.next()
	}
}

func (s *sheet) space() {
	if !s.top() {
		s.y += s.gap
	}
	s.gap = 0
}

func roman(n int) string {
	var out strings.Builder
	for _, r := range []struct {
		v int
		s string
	}{{100, "c"}, {90, "xc"}, {50, "l"}, {40, "xl"}, {10, "x"}, {9, "ix"}, {5, "v"}, {4, "iv"}, {1, "i"}} {
		for n >= r.v {
			out.WriteString(r.s)
			n -= r.v
		}
	}
	return out.String()
}

// label adalah nomor yang tercetak di halaman ke-p.
func (s *sheet) label(p int) string {
	switch {
	case p <= s.cover:
		return ""
	case s.l.roman && s.start > s.cover+1 && p < s.start:
		return roman(p - s.cover)
	case s.l.roman && s.start > s.cover+1:
		return strconv.Itoa(p - s.start + 1)
	}
	return strconv.Itoa(p - s.cover)
}

// furniture menggambar kepala, kaki, dan nomor halaman.
func (s *sheet) furniture() {
	p, l := s.pdf.PageNo(), s.l
	if p <= s.cover {
		return
	}
	full := l.w - l.margin[0] - l.margin[2]
	small := math.Min(9.5, l.size-1.5)
	if l.look == "resmi" {
		small = math.Min(11, l.size-1)
	}
	put := func(text, where string) {
		if text == "" {
			return
		}
		y := l.margin[1]*0.5 - 2
		if strings.Contains(where, "bawah") {
			y = l.h - l.margin[3]*0.5 - 2
		}
		align := "C"
		if strings.Contains(where, "kiri") {
			align = "L"
		} else if strings.Contains(where, "kanan") {
			align = "R"
		}
		s.pdf.SetFont("isi", "", small)
		s.pdf.SetXY(l.margin[0], y)
		s.pdf.CellFormat(full, 4, text, "", 0, align, false, 0, "")
	}
	s.pdf.SetTextColor(95, 95, 95)
	number := ""
	// Dokumen satu halaman tidak perlu bernomor kecuali diminta.
	if l.number != "tidak" && (s.last-s.cover > 1 || l.numText == "total") {
		number = s.label(p)
		page, of := "Halaman ", " dari "
		if l.english {
			page, of = "Page ", " of "
		}
		switch l.numText {
		case "halaman":
			number = page + number
		case "total":
			if s.last > 0 {
				number = page + number + of + s.label(s.last)
			}
		}
	}
	free := func(side string) string { // sisi yang tidak dipakai nomor halaman
		if number != "" && strings.Contains(l.number, side) && strings.Contains(l.number, "kiri") {
			return side + " kanan"
		}
		return side + " kiri"
	}
	fit := func(text string) string {
		s.pdf.SetFont("isi", "", small)
		for r := []rune(text); s.pdf.GetStringWidth(text) > full*0.75 && len(r) > 4; {
			r = r[:len(r)-1]
			text = strings.TrimSpace(string(r)) + "…"
		}
		return text
	}
	if l.header != "" {
		put(fit(l.header), free("atas"))
		s.pdf.SetDrawColor(200, 200, 200)
		s.pdf.SetLineWidth(0.2)
		s.pdf.Line(l.margin[0], l.margin[1]*0.5+3.5, l.w-l.margin[2], l.margin[1]*0.5+3.5)
	}
	if l.footer != "" {
		put(fit(l.footer), free("bawah"))
	}
	put(number, l.number)
	s.pdf.SetTextColor(25, 25, 25)
}

// Baris tulisan

type word struct {
	pieces []piece
	width  float64
	up     float64 // tinggi rumusnya di atas garis dasar
	down   float64 // dan di bawahnya
	glue   bool    // menempel pada kata sebelumnya, dipakai kata panjang yang dipenggal
}

func (s *sheet) measure(text, style string, size float64) float64 {
	style = strings.ReplaceAll(style, "U", "")
	key := style + "|" + strconv.FormatFloat(size, 'f', 1, 64) + "|" + text
	if w, ok := s.lines[key]; ok {
		return w
	}
	s.pdf.SetFont("isi", style, size)
	w := s.pdf.GetStringWidth(text)
	s.lines[key] = w
	return w
}

func (s *sheet) words(text, style string, size float64) []word {
	var out []word
	var now word
	flush := func() {
		if len(now.pieces) > 0 {
			out = append(out, now)
			now = word{}
		}
	}
	add := func(p piece) {
		now.pieces = append(now.pieces, p)
		if p.math == nil {
			now.width += s.measure(p.text, p.style, size)
			return
		}
		b := s.mathBox(p.math, size, 1)
		now.width += b.w
		now.up, now.down = math.Max(now.up, b.up), math.Max(now.down, b.down)
	}
	for _, p := range inline(text, style) {
		if p.math != nil {
			for i, c := range mathChunks(p.math, cutAny) {
				if i > 0 { // boleh pindah baris di sini, tetapi tanpa spasi
					flush()
					now.glue = true
				}
				add(piece{math: c, style: p.style})
			}
			continue
		}
		for i, part := range strings.Split(p.text, " ") {
			if i > 0 {
				flush()
				now.glue = false
			}
			for _, q := range symbolRuns(part, p.style) {
				add(q)
			}
		}
	}
	flush()
	return out
}

// symbolRuns menyisihkan simbol yang tidak ada di huruf dokumennya, misalnya tanda elemen, supaya digambar dengan huruf rumus.
func symbolRuns(s, style string) []piece {
	var out []piece
	from := 0
	for i, c := range s {
		if glyphs[c] {
			continue
		}
		if i > from {
			out = append(out, piece{text: s[from:i], style: style})
		}
		from = i + utf8.RuneLen(c)
		if n := symbolNode(c); n != nil {
			out = append(out, piece{text: string(c), style: style, math: &mnode{kind: mRow, list: []*mnode{n}}})
		}
	}
	if from < len(s) {
		out = append(out, piece{text: s[from:], style: style})
	}
	return out
}

type row struct {
	words []word
	width float64
	end   bool
}

func (s *sheet) wrap(text, style string, size, width, first float64) []row {
	gap := s.measure(" ", "", size)
	var out []row
	var now row
	room := width - first
	push := func(end bool) {
		now.end = end
		out = append(out, now)
		now, room = row{}, width
	}
	queue := s.words(text, style, size)
	for len(queue) > 0 {
		w := queue[0]
		queue = queue[1:]
		extra := w.width
		if len(now.words) > 0 && !w.glue {
			extra += gap
		}
		if now.width+extra <= room+0.01 {
			now.words = append(now.words, w)
			now.width += extra
			continue
		}
		if len(now.words) > 0 && w.width <= width {
			push(false)
			queue = append([]word{w}, queue...)
			continue
		}
		// Kata yang lebih lebar dari barisnya, misalnya tautan, dipenggal.
		p := w.pieces[0]
		if p.math != nil || len(w.pieces) > 1 && w.up > 0 { // rumus tidak bisa dipenggal
			if len(now.words) > 0 {
				push(false)
				queue = append([]word{w}, queue...)
				continue
			}
			now.words, now.width = append(now.words, w), room
			push(false)
			continue
		}
		r, free := []rune(p.text), room-now.width
		if len(now.words) > 0 {
			free -= gap
		}
		n := 0
		for n < len(r) && s.measure(string(r[:n+1]), p.style, size) <= free {
			n++
		}
		if n == 0 {
			if len(now.words) > 0 {
				push(false)
				queue = append([]word{w}, queue...)
				continue
			}
			n = 1
		}
		now.words = append(now.words, word{pieces: []piece{{text: string(r[:n]), style: p.style}}, width: s.measure(string(r[:n]), p.style, size)})
		now.width = room
		rest := word{glue: true}
		if n < len(r) {
			rest.pieces = append(rest.pieces, piece{text: string(r[n:]), style: p.style})
		}
		rest.pieces = append(rest.pieces, w.pieces[1:]...)
		for _, q := range rest.pieces {
			rest.width += s.measure(q.text, q.style, size)
		}
		push(false)
		if len(rest.pieces) > 0 {
			queue = append([]word{rest}, queue...)
		}
	}
	if len(now.words) > 0 || len(out) == 0 {
		push(true)
	}
	return out
}

// put menggambar satu baris dengan garis dasar di dalam tinggi h.
func (s *sheet) put(r row, x, y, width, h, size float64, align string) {
	gap := s.measure(" ", "", size)
	if align == "C" {
		x += (width - r.width) / 2
	} else if align == "R" {
		x += width - r.width
	} else if align == "J" && !r.end && len(r.words) > 1 && r.width > width*0.6 {
		gap += (width - r.width) / float64(len(r.words)-1)
	}
	for i, w := range r.words {
		if i > 0 && !w.glue {
			x += gap
		}
		for k, p := range w.pieces {
			if p.math != nil {
				b := s.mathBox(p.math, size, 1)
				b.draw(x, y+h/2+0.3*size*pt)
				x += b.w
				continue
			}
			s.pdf.SetFont("isi", p.style, size)
			s.pdf.SetXY(x, y)
			text, wide := p.text, s.measure(p.text, p.style, size)
			// Spasi ikut ditulis supaya teksnya bisa disalin utuh dari PDF.
			if k == len(w.pieces)-1 && i < len(r.words)-1 && !strings.Contains(p.style, "U") {
				text += " "
			}
			s.pdf.CellFormat(wide, h, text, "", 0, "L", false, 0, "")
			x += wide
		}
	}
}

// spread mengembalikan tambahan tinggi di atas dan di bawah satu baris yang memuat rumus tinggi.
func (r row) spread(line, size float64) (top, bottom float64) {
	base := line/2 + 0.3*size*pt
	for _, w := range r.words {
		if w.up > 0 {
			top, bottom = math.Max(top, w.up+0.06*size*pt-base), math.Max(bottom, w.down+0.06*size*pt-(line-base))
		}
	}
	return top, bottom
}

// tall adalah tinggi semua baris termasuk tambahannya.
func tall(rows []row, line, size float64) float64 {
	sum := 0.0
	for _, r := range rows {
		a, b := r.spread(line, size)
		sum += line + a + b
	}
	return sum
}

type look struct {
	style  string
	size   float64
	line   float64
	align  string
	first  float64
	indent float64 // jarak dari tepi kiri kolom
	right  float64 // jarak dari tepi kanan kolom
}

func (s *sheet) text(t string, k look) {
	width := s.width() - k.indent - k.right
	rows := s.wrap(t, k.style, k.size, width, k.first)
	// Jangan tinggalkan satu baris sendirian di ujung halaman.
	if len(rows) > 2 && s.y+2*k.line > s.bottom() {
		s.need(2 * k.line)
	}
	for i, r := range rows {
		if len(rows) > 3 && i == len(rows)-2 && s.y+2*k.line > s.bottom() {
			s.need(2 * k.line)
		}
		over, under := r.spread(k.line, k.size)
		s.need(k.line + over + under)
		s.y += over
		x, w := s.left()+k.indent, width
		if i == 0 {
			x, w = x+k.first, w-k.first
		}
		s.put(r, x, s.y, w, k.line, k.size, k.align)
		s.y += k.line + under
	}
}

func (s *sheet) accent() { s.pdf.SetTextColor(s.l.color[0], s.l.color[1], s.l.color[2]) }

func (s *sheet) black() { s.pdf.SetTextColor(25, 25, 25) }

// tint mencampur warna dokumen dengan putih.
func (s *sheet) tint(part float64) (int, int, int) {
	mix := func(c int) int { return int(255 - (255-float64(c))*part) }
	return mix(s.l.color[0]), mix(s.l.color[1]), mix(s.l.color[2])
}

// Isi dokumen

func (s *sheet) draw(blocks []docBlock) {
	covered, chapters := false, 0
	first := -1 // bab pertama, tempat daftar isi disisipkan sebelumnya
	for i, b := range blocks {
		covered = covered || b.kind == "sampul"
		if b.kind == "bab" {
			chapters++
			if first < 0 && reChapter.MatchString(bare(b.text)) {
				first = i
			}
		}
	}
	title := titleOf(blocks)
	if covered {
		for _, b := range blocks {
			if b.kind == "sampul" {
				s.cover = 1
				s.drawCover(title, b.text)
				break
			}
		}
	} else {
		s.newPage()
	}
	fresh := covered // halaman isi pertama sesudah sampul
	contents := !s.l.toc
	split := covered || s.l.toc && chapters > 1
	begin := func() {
		if fresh {
			s.newPage()
			fresh = false
		}
	}
	for i := 0; i < len(blocks); i++ {
		b := blocks[i]
		if b.kind == "sampul" {
			continue
		}
		if b.kind == "judul" && covered {
			continue // sudah ada di sampul
		}
		if b.kind == "celah" {
			if !fresh {
				s.gap = math.Max(s.gap, s.lh(s.l.size)*0.45)
			}
			continue
		}
		// Daftar isi diletakkan sebelum bab pertama, atau sesudah judul bila tidak ada bab.
		if !contents && b.kind != "judul" && (first < 0 || i == first) {
			begin()
			contents = true
			if first >= 0 && !s.top() {
				s.newPage()
			}
			s.drawContents()
			if split {
				fresh = true
			}
		}
		if b.kind == "bab" && split && !fresh && !s.top() {
			fresh = true
		}
		begin()
		if i == first && s.body == 0 {
			s.body = s.pdf.PageNo()
		}
		s.drawBlock(b)
	}
	if s.pdf.PageCount() == 0 || fresh && s.pdf.PageCount() == s.cover && len(blocks) == 0 {
		s.newPage()
	}
}

func (s *sheet) drawBlock(b docBlock) {
	size := s.l.size
	line := s.lh(size)
	step := 6.5 // jarak menjorok tiap tingkat daftar
	at := float64(b.level) * step
	switch b.kind {
	case "judul":
		s.drawTitle(b.text)
	case "bab":
		s.drawChapter(b.text)
	case "sub":
		s.drawSub(b)
	case "teks":
		s.space()
		k := look{size: size, line: line, align: s.l.align}
		if s.l.indent && len([]rune(b.text)) > 90 {
			k.first = 12.5
		} else if k.align == "J" && len([]rune(b.text)) < 90 {
			k.align = "L"
		}
		s.text(b.text, k)
	case "lanjut":
		s.text(b.text, look{size: size, line: line, align: s.l.align, indent: at + step})
	case "butir", "nomor", "centang":
		s.space()
		over, under := s.wrap(b.text, "", size, s.width()-at-step, 0)[0].spread(line, size)
		s.need(line + over + under)
		x, top := s.left()+at, s.y+over // tandanya sebaris dengan tulisan pertama
		switch b.kind {
		case "butir":
			if s.l.look != "resmi" {
				s.accent()
			}
			mark := "•"
			if b.level%2 == 1 {
				mark = "–"
			}
			s.put(row{words: []word{{pieces: []piece{{text: mark}}}}}, x+1.5, top, step, line, size, "L")
			s.black()
		case "nomor":
			style := ""
			if s.l.look == "modern" {
				style = "B"
				s.accent()
			}
			step = math.Max(step, s.measure(b.mark, style, size)+1.5)
			s.put(row{words: []word{{pieces: []piece{{text: b.mark, style: style}}}}}, x, top, step, line, size, "L")
			s.black()
		case "centang":
			box := size * pt * 0.75
			y := top + (line-box)/2
			s.pdf.SetLineWidth(0.3)
			s.pdf.SetDrawColor(70, 70, 70)
			s.pdf.Rect(x+0.8, y, box, box, "D")
			if b.done {
				s.pdf.SetLineWidth(0.5)
				s.pdf.Line(x+0.8+box*0.2, y+box*0.55, x+0.8+box*0.42, y+box*0.78)
				s.pdf.Line(x+0.8+box*0.42, y+box*0.78, x+0.8+box*0.82, y+box*0.25)
			}
		}
		align := s.l.align
		if len([]rune(b.text)) < 90 && align == "J" {
			align = "L"
		}
		s.text(b.text, look{size: size, line: line, align: align, indent: at + step})
	case "kutip":
		s.space()
		page, y, x := s.pdf.PageNo(), s.y, s.left()
		s.text(b.text, look{style: "I", size: size, line: line, align: s.l.align, indent: 9, right: 6})
		if s.l.look != "resmi" && page == s.pdf.PageNo() && s.y > y {
			s.pdf.SetFillColor(s.l.color[0], s.l.color[1], s.l.color[2])
			s.pdf.Rect(x+3, y+0.5, 0.9, s.y-y-1, "F")
		}
	case "garis":
		s.space()
		s.need(line)
		s.y += line * 0.3
		s.pdf.SetDrawColor(150, 150, 150)
		s.pdf.SetLineWidth(0.25)
		if s.l.look == "resmi" {
			s.pdf.SetDrawColor(30, 30, 30)
			s.pdf.SetLineWidth(0.5)
		}
		s.pdf.Line(s.left(), s.y, s.left()+s.width(), s.y)
		s.y += line * 0.3
	case "halaman":
		if !s.top() {
			s.newPage()
		}
	case "rata":
		s.space()
		for _, t := range strings.Split(b.text, "\n") {
			style := ""
			if m := reHead.FindStringSubmatch(strings.TrimSpace(t)); m != nil {
				t, style = m[2], "B"
			}
			if strings.TrimSpace(t) == "" {
				s.y += line * 0.5
				continue
			}
			s.text(strings.TrimSpace(t), look{style: style, size: size, line: line, align: b.align})
		}
	case "data":
		s.drawFields(b.rows)
	case "ttd":
		s.drawSigns(b.text)
	case "kotak":
		s.drawBox(b.inner)
	case "tabel":
		s.drawTable(b)
	case "gambar":
		s.drawPics(b.pics)
	case "rumus":
		s.drawMath(b.text)
	case "kode":
		s.drawCode(b.text)
	}
}

func (s *sheet) image(key string, x, y, w, h float64) {
	opt := fpdf.ImageOptions{ImageType: "JPG"}
	s.pdf.RegisterImageOptionsReader(key, opt, bytes.NewReader(s.art[key].data))
	s.pdf.ImageOptions(key, x, y, w, h, false, opt, 0, "")
}

func (s *sheet) drawPics(pics []docPic) {
	size := s.l.size - 1
	line := s.tight(size)
	for _, r := range s.l.picRows(pics, s.art, s.width()) {
		captions, most := make([][]row, len(r.pics)), 0
		for i, p := range r.pics {
			label, text := s.l.caption(p.caption, s.figures+1)
			if text == "" {
				continue
			}
			s.figures++
			captions[i] = s.wrap(label+text, "", size, r.room, 0)
			most = max(most, len(captions[i]))
		}
		s.gap = math.Max(s.gap, 2.5)
		s.space()
		s.need(r.high + 1.5 + float64(most)*line)
		for i, p := range r.pics {
			x := s.left() + float64(i)*(r.room+r.space)
			s.image(p.key, x+(r.room-r.wide[i])/2, s.y, r.wide[i], r.high)
			for n, c := range captions[i] {
				s.put(c, x, s.y+r.high+1.5+float64(n)*line, r.room, line, size, "C")
			}
		}
		s.y += r.high + 1.5 + float64(most)*line
		s.gap = s.lh(s.l.size) * 0.5
	}
}

// drawCode menggambar kode program atau matriks dengan huruf yang lebarnya sama. Ukurannya mengecil supaya baris terpanjangnya muat.
func (s *sheet) drawCode(t string) {
	const pad = 2.5
	lines := strings.Split(t, "\n")
	size, most := math.Min(9.5, s.l.size-1.5), 0
	for _, l := range lines {
		most = max(most, len([]rune(l)))
	}
	room := s.width() - 2*pad
	size = math.Max(6, math.Min(size, room/(float64(most)*0.6002*pt)))
	fit := max(8, int(room/(size*pt*0.6002)))
	line := size * pt * 1.32
	var rows []string
	for _, l := range lines {
		r := []rune(l)
		for len(r) > fit {
			rows, r = append(rows, string(r[:fit])), r[fit:]
		}
		rows = append(rows, string(r))
	}
	s.gap = math.Max(s.gap, 2)
	s.space()
	s.need(math.Min(float64(len(rows)), 4)*line + 2*pad)
	paint := func(h float64) {
		s.pdf.SetFillColor(243, 244, 246)
		s.pdf.Rect(s.left(), s.y, s.width(), h, "F")
	}
	paint(pad)
	s.y += pad
	for _, l := range rows {
		if s.y+line > s.bottom() {
			s.next()
		}
		paint(line + 0.05)
		s.pdf.SetFont("kode", "", size)
		s.pdf.Text(s.left()+pad, s.y+line/2+0.3*size*pt, l)
		s.y += line
	}
	paint(pad)
	s.y += pad
	s.gap = 3
}

func (s *sheet) drawTitle(t string) {
	s.space()
	switch s.l.look {
	case "modern":
		size := between(s.l.size*2, 18, 26)
		if s.pdf.PageNo() == 1 && s.top() {
			s.pdf.SetFillColor(s.l.color[0], s.l.color[1], s.l.color[2])
			s.pdf.Rect(0, 0, s.l.w, 5, "F")
		}
		s.accent()
		s.wide(t, look{style: "B", size: size, line: size * pt * 1.15, align: "L"})
		s.black()
		s.pdf.SetFillColor(s.l.color[0], s.l.color[1], s.l.color[2])
		s.pdf.Rect(s.l.margin[0], s.y+2, 22, 1.2, "F")
		s.y += 7
	case "minimalis":
		size := between(s.l.size*1.8, 16, 24)
		s.wide(t, look{style: "B", size: size, line: size * pt * 1.18, align: "L"})
		s.pdf.SetDrawColor(180, 180, 180)
		s.pdf.SetLineWidth(0.25)
		s.pdf.Line(s.l.margin[0], s.y+2, s.l.w-s.l.margin[2], s.y+2)
		s.y += 6
	default:
		s.wide(t, look{style: "B", size: s.l.size + 2, line: s.tight(s.l.size + 2), align: "C"})
		s.gap = s.tight(s.l.size) * 0.8
	}
	if s.l.columns > 1 {
		s.y += s.gap
		s.gap = 0
	}
	s.colTop = s.y
	if s.l.columns == 1 {
		s.colTop = s.l.margin[1]
	}
}

// wide menulis selebar halaman walaupun isinya berkolom.
func (s *sheet) wide(t string, k look) {
	n := s.l.columns
	s.l.columns = 1
	s.text(t, k)
	s.l.columns = n
}

func (s *sheet) drawChapter(t string) {
	s.gap = math.Max(s.gap, s.lh(s.l.size)*0.8)
	s.space()
	size := s.l.size + 2
	align := "C"
	if s.l.look != "resmi" {
		size, align = s.l.size*1.5, "L"
		s.accent()
	}
	line := s.tight(size)
	s.need(line*float64(1+strings.Count(t, "\n")) + 3*s.lh(s.l.size))
	s.found = append(s.found, entry{bare(strings.ReplaceAll(t, "\n", " ")), 0, s.pdf.PageNo()})
	for _, part := range strings.Split(t, "\n") {
		s.text(part, look{style: "B", size: size, line: line, align: align})
	}
	s.black()
	s.gap = s.lh(s.l.size) * 0.5
}

func (s *sheet) drawSub(b docBlock) {
	size, style := s.l.size, "B"
	if s.l.look != "resmi" {
		size = s.l.size * []float64{1, 1.25, 1.1, 1}[b.level]
		if b.level == 1 && s.l.look == "modern" {
			s.accent()
		}
	} else if b.level == 3 {
		style = "BI"
	}
	s.gap = math.Max(s.gap, s.lh(s.l.size)*0.6)
	s.space()
	line := s.tight(size)
	if s.l.look == "resmi" {
		line = s.lh(size)
	}
	s.need(line + 2*s.lh(s.l.size))
	s.found = append(s.found, entry{bare(b.text), b.level, s.pdf.PageNo()})
	s.text(b.text, look{style: style, size: size, line: line, align: "L"})
	s.black()
	if s.l.look != "resmi" {
		s.gap = 1.2
	}
}

func (s *sheet) drawContents() {
	size, line := s.l.size, s.tight(s.l.size)*1.25
	s.gap = math.Max(s.gap, 2)
	s.space()
	if s.l.look == "resmi" {
		s.text(s.l.contentsTitle(), look{style: "B", size: size + 2, line: s.tight(size + 2), align: "C"})
	} else {
		s.accent()
		s.text(s.l.contentsTitle(), look{style: "B", size: size * 1.5, line: s.tight(size * 1.5), align: "L"})
		s.black()
	}
	s.y += line * 0.6
	low := 3
	for _, e := range s.toc {
		low = min(low, e.level)
	}
	for _, e := range s.toc {
		if e.level > low+2 {
			continue
		}
		style := ""
		if e.level == 0 {
			style = "B"
		}
		number, dots := s.label(e.page), s.measure(".", "", size)
		right := s.measure(number, "", size)
		k := look{style: style, size: size, line: line, indent: float64(e.level-low) * 6, right: right + 6}
		// Judul dari daftar isi tidak diolah lagi tanda tebalnya.
		rows := s.wrap(e.text, style, size, s.width()-k.indent-k.right, 0)
		s.need(line * float64(len(rows)))
		for i, r := range rows {
			x := s.left() + k.indent
			s.put(r, x, s.y, s.width()-k.indent-k.right, line, size, "L")
			if i == len(rows)-1 {
				end := s.left() + s.width() - right
				from := x + r.width + 1.5
				n := int((end - 1.5 - from) / dots)
				if n > 1 {
					s.pdf.SetFont("isi", "", size)
					s.pdf.SetXY(end-1.5-float64(n)*dots, s.y)
					s.pdf.CellFormat(float64(n)*dots, line, strings.Repeat(".", n), "", 0, "L", false, 0, "")
				}
				s.pdf.SetFont("isi", "", size)
				s.pdf.SetXY(end, s.y)
				s.pdf.CellFormat(right, line, number, "", 0, "L", false, 0, "")
			}
			s.y += line
		}
	}
	s.gap = line
}

func (s *sheet) keyWidth(rows [][]string) float64 {
	key := 0.0
	for _, r := range rows {
		key = math.Max(key, s.measure(r[0], "", s.l.size))
	}
	return math.Min(key, s.width()*0.45) + 2.5
}

func (s *sheet) drawFields(rows [][]string) {
	s.space()
	size, line := s.l.size, s.lh(s.l.size)
	key := s.keyWidth(rows)
	for _, r := range rows {
		over, under := s.wrap(r[1], "", size, s.width()-key-3.5, 0)[0].spread(line, size)
		s.need(line + over + under)
		x, y := s.left(), s.y+over
		s.put(row{words: s.words(r[0], "", size)}, x, y, key, line, size, "L")
		s.put(row{words: []word{{pieces: []piece{{text: ":"}}}}}, x+key, y, 3, line, size, "L")
		s.text(r[1], look{size: size, line: line, align: "L", indent: key + 3.5})
	}
}

// signRows memilah tanda tangan menjadi baris dan kolom. Kolomnya dipisah garis tegak, baris tanpa isi menjadi
// ruang tanda tangan.
func signRows(t string) ([][]string, int) {
	lines := strings.Split(t, "\n")
	cols, blank := 1, false
	for _, l := range lines {
		cols = max(cols, strings.Count(strings.Trim(strings.TrimSpace(l), "|"), "|")+1)
		blank = blank || strings.Trim(l, "| ") == ""
	}
	cols = min(cols, 4)
	if !blank && len(lines) > 1 {
		// AI lupa memberi ruang tanda tangan, jadi disisipkan sebelum nama.
		at := len(lines) - 1
		for i, l := range lines {
			if i > 0 && strings.ContainsAny(l, "([*_") {
				at = i
				break
			}
		}
		lines = append(lines[:at], append([]string{""}, lines[at:]...)...)
	}
	var out [][]string
	for _, l := range lines {
		if strings.Trim(l, "| ") == "" {
			if len(out) == 0 || out[len(out)-1] != nil {
				out = append(out, nil)
			}
			continue
		}
		cells := strings.Split(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(l), "||"), "||"), "|")
		cells = cells[:min(len(cells), cols)]
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		out = append(out, cells)
	}
	return out, cols
}

func (s *sheet) drawSigns(t string) {
	lines, cols := signRows(t)
	size, line := s.l.size, s.tight(s.l.size)*1.05
	s.gap = math.Max(s.gap, line)
	s.space()
	s.need(line * float64(len(lines)+3))
	wide := s.width() / float64(cols)
	from := s.left()
	if cols == 1 {
		wide = signWidth(s.width())
		from += s.width() - wide
	}
	for _, cells := range lines {
		if cells == nil {
			s.y += line * 3.2
			continue
		}
		high := 1
		for i, c := range cells {
			if c == "" {
				continue
			}
			rows := s.wrap(c, "", size, wide-4, 0)
			high = max(high, len(rows))
			for n, r := range rows {
				s.put(r, from+float64(i)*wide+2, s.y+float64(n)*line, wide-4, line, size, "C")
			}
		}
		s.y += line * float64(high)
	}
	s.gap = line * 0.5
}

// signWidth adalah lebar tanda tangan yang sendirian di kanan.
func signWidth(full float64) float64 { return math.Min(full, math.Max(70, full*0.45)) }

func (s *sheet) drawBox(inner []docBlock) {
	size, line, pad := s.l.size, s.lh(s.l.size), 4.0
	if s.l.look != "resmi" {
		line = s.tight(size) * 1.1
	}
	type item struct {
		mark   string
		indent float64
		rows   []row
		gap    float64
	}
	var items []item
	high, gap := 0.0, 0.0
	width := s.width() - 2*pad - 2
	for _, b := range inner {
		if b.kind == "celah" {
			gap = line * 0.4
			continue
		}
		style, texts := "", []string{b.text}
		it := item{indent: float64(b.level) * 6, gap: gap}
		switch b.kind {
		case "judul", "bab", "sub":
			style, it.indent = "B", 0
		case "butir", "centang":
			it.mark = "•"
		case "nomor":
			it.mark = b.mark
		case "data", "tabel":
			texts, it.indent = nil, 0
			for _, r := range b.rows {
				texts = append(texts, strings.TrimSpace(r[0]+" : "+strings.Join(r[1:], "  ")))
			}
		}
		for _, t := range texts {
			if strings.TrimSpace(t) == "" {
				continue
			}
			one := it
			w := width - it.indent
			if it.mark != "" {
				w -= 6
			}
			one.rows = s.wrap(strings.ReplaceAll(t, "\n", " "), style, size, w, 0)
			items = append(items, one)
			high += one.gap + tall(one.rows, line, size)
			it.gap, gap = 0, 0
		}
	}
	if len(items) == 0 {
		return
	}
	s.gap = math.Max(s.gap, 2)
	s.space()
	total := high + 2*pad - 1
	framed := total < s.bottom()-s.l.margin[1]
	if framed {
		s.need(total)
		x := s.left()
		if s.l.look == "resmi" {
			s.pdf.SetDrawColor(60, 60, 60)
			s.pdf.SetLineWidth(0.3)
			s.pdf.Rect(x, s.y, s.width(), total, "D")
		} else {
			s.pdf.SetFillColor(s.tint(0.08))
			s.pdf.Rect(x, s.y, s.width(), total, "F")
			s.pdf.SetFillColor(s.l.color[0], s.l.color[1], s.l.color[2])
			s.pdf.Rect(x, s.y, 1.2, total, "F")
		}
		s.y += pad - 0.5
	}
	for _, it := range items {
		s.y += it.gap
		for i, r := range it.rows {
			over, under := r.spread(line, size)
			if !framed {
				s.need(line + over + under)
			}
			s.y += over
			x, w := s.left()+pad+1+it.indent, width-it.indent
			if it.mark != "" {
				if i == 0 {
					s.put(row{words: []word{{pieces: []piece{{text: it.mark}}}}}, x, s.y, 6, line, size, "L")
				}
				x, w = x+6, w-6
			}
			s.put(r, x, s.y, w, line, size, "L")
			s.y += line + under
		}
	}
	if framed {
		s.y += pad - 0.5
	}
	s.gap = 3
}

var reNumeric = regexp.MustCompile(`^(?:Rp\s?)?[-+]?[\d.,]+\s?%?$|^-$`)

// tableShape menghitung ukuran huruf, lebar tiap kolom, dan perataannya.
func (s *sheet) tableShape(b docBlock) (float64, []float64, []string) {
	cols := 0
	for _, r := range b.rows {
		cols = max(cols, len(r))
	}
	resmi := s.l.look == "resmi"
	size := math.Min(s.l.size, 11.5)
	if !resmi {
		size = s.l.size - 0.5
	}
	size = math.Max(size, 8)
	const padX = 1.8
	avail := s.width()
	low, high := make([]float64, cols), make([]float64, cols)
	sizes := func() (float64, float64) {
		a, z := 0.0, 0.0
		for i := range low {
			low[i], high[i] = 4, 4
			for n, r := range b.rows {
				if i >= len(r) {
					continue
				}
				style := ""
				if n == 0 {
					style = "B"
				}
				for _, part := range reBR.Split(r[i], -1) {
					full := 0.0
					for _, w := range s.words(part, style, size) {
						// Kata yang kelewat panjang, misalnya tautan, boleh dipenggal supaya kolom lain tidak terhimpit.
						low[i] = math.Max(low[i], math.Min(w.width, avail*0.22))
						full += w.width + s.measure(" ", "", size)
					}
					high[i] = math.Max(high[i], full)
				}
			}
			low[i] += 2*padX + 0.3
			high[i] = math.Max(high[i]+2*padX, low[i])
			a += low[i]
			z += high[i]
		}
		return a, z
	}
	sumLow, sumHigh := sizes()
	for sumLow > avail && size > 7.5 {
		size -= 0.5
		sumLow, sumHigh = sizes()
	}
	wide := make([]float64, cols)
	for i := range wide {
		switch {
		case sumLow >= avail:
			wide[i] = low[i] * avail / sumLow
		case sumHigh <= avail:
			// Kolom pendek seperti nomor tidak ikut melebar.
			wide[i] = high[i] + (avail-sumHigh)*high[i]*high[i]/squares(high)
		default:
			// Akar membuat kolom berisi kalimat panjang tidak menghimpit kolom lainnya.
			wide[i] = low[i] + (avail-sumLow)*math.Sqrt(high[i]-low[i])/math.Max(0.001, roots(high, low))
		}
	}
	aligns := make([]string, cols)
	for i := range aligns {
		if i < len(b.aligns) {
			aligns[i] = b.aligns[i]
		}
		if aligns[i] != "" {
			continue
		}
		numeric, long := len(b.rows) > 1, 0
		for _, r := range b.rows[1:] {
			if i < len(r) && r[i] != "" {
				numeric = numeric && reNumeric.MatchString(bare(r[i]))
				long = max(long, len([]rune(r[i])))
			}
		}
		aligns[i] = "L"
		if numeric && long > 0 && long <= 5 {
			aligns[i] = "C"
		} else if numeric && long > 0 {
			aligns[i] = "R"
		}
	}
	return size, wide, aligns
}

func (s *sheet) drawTable(b docBlock) {
	size, wide, aligns := s.tableShape(b)
	cols, resmi, avail := len(wide), s.l.look == "resmi", s.width()
	const padX, padY = 1.8, 1.3
	line := size * pt * 1.25
	type cell struct{ rows []row }
	layoutRow := func(n int) ([]cell, float64) {
		out, most := make([]cell, cols), line
		for i := range out {
			if i < len(b.rows[n]) {
				style := ""
				if n == 0 {
					style = "B"
				}
				for _, part := range reBR.Split(b.rows[n][i], -1) {
					out[i].rows = append(out[i].rows, s.wrap(strings.TrimSpace(part), style, size, wide[i]-2*padX, 0)...)
				}
			}
			most = max(most, tall(out[i].rows, line, size))
		}
		return out, most + 2*padY
	}
	paint := func(n int, cells []cell, from, count int, h float64) {
		x := s.left()
		head := n == 0
		switch {
		case head && s.l.look == "modern":
			s.pdf.SetFillColor(s.l.color[0], s.l.color[1], s.l.color[2])
			s.pdf.Rect(x, s.y, avail, h, "F")
			s.pdf.SetTextColor(255, 255, 255)
		case head && resmi:
			s.pdf.SetFillColor(235, 235, 235)
			s.pdf.Rect(x, s.y, avail, h, "F")
		case s.l.look == "modern" && n%2 == 0:
			s.pdf.SetFillColor(s.tint(0.07))
			s.pdf.Rect(x, s.y, avail, h, "F")
		}
		s.pdf.SetLineWidth(0.2)
		for i, c := range cells {
			if resmi {
				s.pdf.SetDrawColor(60, 60, 60)
				s.pdf.Rect(x, s.y, wide[i], h, "D")
			}
			align := aligns[i]
			if head && resmi {
				align = "C"
			}
			part := c.rows[min(from, len(c.rows)):min(from+count, len(c.rows))]
			y := s.y + padY
			if head {
				y = s.y + (h-tall(part, line, size))/2
			}
			for _, r := range part {
				over, under := r.spread(line, size)
				s.put(r, x+padX, y+over, wide[i]-2*padX, line, size, align)
				y += line + over + under
			}
			x += wide[i]
		}
		if !resmi {
			s.pdf.SetDrawColor(205, 208, 212)
			if head && s.l.look == "minimalis" {
				s.pdf.SetDrawColor(60, 60, 60)
				s.pdf.SetLineWidth(0.4)
			}
			s.pdf.Line(s.left(), s.y+h, s.left()+avail, s.y+h)
		}
		s.black()
		s.y += h
	}
	s.gap = math.Max(s.gap, 1.5)
	s.space()
	head, headHigh := layoutRow(0)
	if len(b.rows) > 1 {
		_, h := layoutRow(1)
		s.need(headHigh + math.Min(h, 30))
	}
	paint(0, head, 0, 999, headHigh)
	room := s.bottom() - s.l.margin[1] - headHigh
	for n := 1; n < len(b.rows); n++ {
		cells, h := layoutRow(n)
		if s.y+h > s.bottom() && h <= room {
			s.next()
			paint(0, head, 0, 999, headHigh)
		}
		if h <= room {
			paint(n, cells, 0, 999, h)
			continue
		}
		// Baris yang lebih tinggi dari satu halaman dilanjutkan di halaman berikutnya.
		most := int(math.Round((h - 2*padY) / line))
		for from := 0; from < most; {
			fit := int((s.bottom() - s.y - 2*padY) / line)
			if fit < 2 {
				s.next()
				paint(0, head, 0, 999, headHigh)
				fit = max(1, int((s.bottom()-s.y-2*padY)/line))
			}
			fit = min(fit, most-from)
			paint(n, cells, from, fit, float64(fit)*line+2*padY)
			from += fit
		}
	}
	s.gap = 3.5
}

func squares(v []float64) (sum float64) {
	for _, x := range v {
		sum += x * x
	}
	return sum
}

func roots(high, low []float64) (sum float64) {
	for i := range high {
		sum += math.Sqrt(high[i] - low[i])
	}
	return sum
}

// drawCover menggambar halaman sampul. Kelompok baris di blok sampul dipisah baris kosong. Kelompok pertama
// ada di bawah judul, kelompok terakhir di kaki halaman, dan sisanya di tengah.
func (s *sheet) drawCover(title, t string) {
	columns := s.l.columns
	s.l.columns = 1
	defer func() { s.l.columns = columns }()
	s.newPage()
	var groups [][]string
	open := false
	for _, l := range strings.Split(t, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			open = false
			continue
		}
		if strings.HasPrefix(l, "#") && strings.EqualFold(bare(strings.TrimLeft(l, "# ")), title) {
			continue
		}
		if !open {
			groups = append(groups, nil)
			open = true
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], strings.TrimLeft(l, "# "))
	}
	size, line := s.l.size, s.tight(s.l.size)*1.2
	place := func(g []string, y float64, k look) {
		s.y = y
		for len(g) > 0 {
			_, pics := takePics(g[0])
			if len(pics) == 0 {
				break
			}
			if p, ok := s.art[pics[0].key]; ok {
				w, h := s.l.coverFit(p, pics[0].size, s.width())
				x := s.left()
				if k.align == "C" {
					x += (s.width() - w) / 2
				}
				s.image(pics[0].key, x, s.y, w, h)
				s.y += h + coverGap
			}
			g = g[1:]
		}
		if len(g) > 2 && k.align == "C" {
			// Baris seperti "Disusun oleh" di atas nama tidak ikut disejajarkan.
			if _, n := fields(g[1:]); n == len(g)-1 {
				s.text(g[0], k)
				g = g[1:]
			}
		}
		if rows, n := fields(g); n == len(g) && n > 1 && k.align == "C" {
			// Nama dan NIM disejajarkan, lalu bloknya diletakkan di tengah.
			key, val := 0.0, 0.0
			for _, r := range rows {
				key = math.Max(key, s.measure(r[0], "", k.size))
				val = math.Max(val, s.measure(bare(r[1]), "", k.size))
			}
			at := math.Max(0, (s.width()-key-val-6)/2)
			for _, r := range rows {
				s.put(row{words: s.words(r[0], "", k.size)}, s.left()+at, s.y, key, k.line, k.size, "L")
				s.put(row{words: []word{{pieces: []piece{{text: ":"}}}}}, s.left()+at+key+2.5, s.y, 3, k.line, k.size, "L")
				s.text(r[1], look{size: k.size, line: k.line, indent: at + key + 6, align: "L"})
			}
			return
		}
		for _, l := range g {
			s.text(l, k)
		}
	}
	group := func(g []string, y float64, k look) {
		place(g, y, k)
		s.spots = append(s.spots, spot{g, y, s.y, k})
	}
	tall := func(g []string, k look) float64 {
		n := 0
		high := 0.0
		for _, l := range g {
			if _, pics := takePics(l); len(pics) > 0 {
				if p, ok := s.art[pics[0].key]; ok {
					_, h := s.l.coverFit(p, pics[0].size, s.width())
					high += h + coverGap
				}
				continue
			}
			n += len(s.wrap(l, k.style, k.size, s.width()-k.indent-k.right, 0))
		}
		return high + float64(n)*k.line
	}
	if s.l.look == "resmi" {
		k := look{size: size, line: line, align: "C"}
		big := look{style: "B", size: size + 4, line: s.tight(size+4) * 1.1, align: "C"}
		group([]string{title}, s.l.margin[1]+8, big)
		bold := k
		bold.style, bold.size = "B", size+2
		var foot []string
		if len(groups) > 1 {
			foot, groups = groups[len(groups)-1], groups[:len(groups)-1]
		}
		end := s.bottom()
		if foot != nil {
			end -= tall(foot, bold)
			y := s.y
			group(foot, end, bold)
			s.y = y
		}
		free := end - s.y
		for _, g := range groups {
			free -= tall(g, k)
		}
		free = math.Max(4, free/float64(len(groups)+1))
		for i, g := range groups {
			y := s.y + free
			if i == 0 && len(groups) > 1 {
				y = s.y + math.Min(free, 12)
				free += (free - math.Min(free, 12)) / float64(len(groups))
			}
			group(g, y, k)
		}
		return
	}
	// Modern dan minimalis memakai judul besar rata kiri.
	big := between(s.l.size*2.9, 24, 34)
	k := look{style: "B", size: big, line: big * pt * 1.12, align: "L"}
	high := tall([]string{title}, k)
	band := math.Max(s.l.h*0.46, s.l.margin[1]+high+30)
	if s.l.look == "modern" {
		s.pdf.SetFillColor(s.l.color[0], s.l.color[1], s.l.color[2])
		s.pdf.Rect(0, 0, s.l.w, band, "F")
		s.pdf.SetFillColor(s.tint(0.55))
		s.pdf.Rect(0, band, s.l.w, 2.5, "F")
		s.pdf.SetTextColor(255, 255, 255)
	}
	s.y = band - high - 24
	if len(groups) > 0 && len(groups[0]) > 0 && len(groups) > 1 {
		s.y -= tall(groups[0], look{size: size + 2, line: line * 1.1}) - line
	}
	s.band = band
	group([]string{title}, math.Max(s.y, s.l.margin[1]), k)
	if len(groups) > 1 {
		group(groups[0], s.y+4, look{size: size + 2, line: line * 1.1, align: "L"})
		groups = groups[1:]
	}
	s.black()
	if s.l.look == "minimalis" {
		s.pdf.SetFillColor(s.l.color[0], s.l.color[1], s.l.color[2])
		s.pdf.Rect(s.l.margin[0], band, 30, 1, "F")
	}
	plain := look{size: size + 0.5, line: line, align: "L"}
	if len(groups) > 1 {
		foot := groups[len(groups)-1]
		group(foot, s.bottom()-tall(foot, plain), plain)
		groups = groups[:len(groups)-1]
	}
	s.y = band + 14
	for _, g := range groups {
		group(g, s.y, plain)
		s.y += line * 0.8
	}
}
