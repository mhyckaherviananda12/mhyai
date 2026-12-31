package engine

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Menulis dokumen yang sama dengan PDF sebagai berkas Word. Isinya memakai gaya judul, daftar, tabel, daftar isi, dan
// nomor halaman bawaan Word supaya mudah diedit lagi. Nomor di daftar isinya diambil dari tata letak PDF.

const wordMime = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"

const wordSpaces = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
	`xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math" ` +
	`xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml" mc:Ignorable="w14"`

const xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// Nama huruf Word yang sepadan dengan huruf PDF, dan tinggi baris bawaannya.
var (
	wordFonts = map[string]string{"serif": "Times New Roman", "sans": "Arial", "halus": "Calibri"}
	wordLead  = map[string]float64{"serif": 1.149, "sans": 1.149, "halus": 1.2207}
	ownFonts  = map[string]string{"cambria": "Cambria", "georgia": "Georgia", "garamond": "Garamond", "book antiqua": "Book Antiqua", "helvetica": "Helvetica",
		"verdana": "Verdana", "tahoma": "Tahoma", "roboto": "Roboto", "poppins": "Poppins", "inter": "Inter", "open sans": "Open Sans", "montserrat": "Montserrat", "lato": "Lato"}
)

func tw(mm float64) int { return int(math.Round(mm / 25.4 * 1440)) } // dua puluh per titik

func half(size float64) int { return int(math.Round(size * 2)) }

func hexOf(r, g, b int) string { return fmt.Sprintf("%02X%02X%02X", r, g, b) }

func escape(s string) string {
	var out bytes.Buffer
	_ = xml.EscapeText(&out, []byte(strings.Map(func(c rune) rune {
		if c < ' ' && c != '\n' {
			return -1
		}
		return c
	}, s)))
	return strings.ReplaceAll(out.String(), "&#xA;", "\n")
}

var wordText = strings.NewReplacer("\u202f", " ", "\u2009", " ", "\t", "    ", "\\*", "*", "\\_", "_", "\\#", "#", "&nbsp;", " ", "&amp;", "&", "&lt;", "<", "&gt;", ">")

type wordTab struct {
	at     float64
	kind   string
	dotted bool
}

// wordPara adalah satu paragraf Word. Jaraknya dalam milimeter.
type wordPara struct {
	style         string
	runs          string
	align         string // J, L, C, R, atau kosong bila mengikuti gayanya
	before, after float64
	mult          float64 // kelipatan spasi, nol bila mengikuti gayanya
	exact         float64 // tinggi baris pasti
	left, right   float64
	hang, first   float64
	num, level    int
	tabs          []wordTab
	border, shade string
	page, keep    bool // pindah halaman dulu, dan jangan berpisah dari paragraf berikutnya
	section       string
}

type wordItem struct {
	p     *wordPara
	table string
}

type wordList struct {
	set    [4]bool
	format [4]string
	text   [4]string
	start  [4]int
	next   [4]int
	step   [4]float64
}

type wordSection struct {
	kind    string // nextPage atau continuous
	numbers string // decimal atau lowerRoman
	start   int
	columns int
	cover   bool
	first   bool // halaman pertamanya punya kepala sendiri
}

type wordDoc struct {
	s       *sheet
	l       layout
	face    string
	lang    string
	out     []wordItem
	gap     float64
	pad     float64 // jarak yang selalu ditambahkan, misalnya di bawah garis
	top     bool    // belum ada tulisan di halaman ini
	fresh   bool    // tulisan berikutnya dimulai di halaman baru
	box     bool
	mult    float64
	inner   float64 // lebar tempat menulis
	base    int     // tingkat judul Word untuk subjudul pertama
	lists   []*wordList
	heads   []entry
	marks   int
	section wordSection
	before  map[string]float64 // jarak bawaan tiap gaya
	media   []string           // kunci gambar yang dipakai, urutannya menjadi nama berkasnya
	figures int
	drawn   int
}

// Tulisan

func (d *wordDoc) props(style, color string, size float64) string {
	var s strings.Builder
	if strings.Contains(style, "B") {
		s.WriteString("<w:b/><w:bCs/>")
	}
	if strings.Contains(style, "I") {
		s.WriteString("<w:i/><w:iCs/>")
	}
	if color != "" {
		s.WriteString(`<w:color w:val="` + color + `"/>`)
	}
	if size > 0 {
		s.WriteString(fmt.Sprintf(`<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, half(size), half(size)))
	}
	if strings.Contains(style, "U") {
		s.WriteString(`<w:u w:val="single"/>`)
	}
	if s.Len() == 0 {
		return ""
	}
	return "<w:rPr>" + s.String() + "</w:rPr>"
}

func run(text, props string) string {
	if text == "" {
		return ""
	}
	var s strings.Builder
	for i, part := range strings.Split(text, "\n") {
		if i > 0 {
			s.WriteString("<w:r>" + props + "<w:br/></w:r>")
		}
		if part != "" {
			s.WriteString("<w:r>" + props + `<w:t xml:space="preserve">` + escape(part) + "</w:t></w:r>")
		}
	}
	return s.String()
}

func (d *wordDoc) runs(text, style, color string, size float64) string {
	var s strings.Builder
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			s.WriteString("<w:r><w:br/></w:r>")
		}
		for _, p := range inline(line, style) {
			if p.math != nil {
				s.WriteString("<m:oMath>" + omml(p.math, d.mathProps(p.style, color, size)) + "</m:oMath>")
				continue
			}
			s.WriteString(run(p.text, d.props(p.style, color, size)))
		}
	}
	return s.String()
}

const tabRun = "<w:r><w:tab/></w:r>"

func field(code, shown, props string) string {
	return `<w:r>` + props + `<w:fldChar w:fldCharType="begin"/></w:r><w:r>` + props + `<w:instrText xml:space="preserve"> ` + code + ` </w:instrText></w:r><w:r>` + props +
		`<w:fldChar w:fldCharType="separate"/></w:r>` + run(shown, props) + `<w:r>` + props + `<w:fldChar w:fldCharType="end"/></w:r>`
}

func (d *wordDoc) accent() string {
	if d.l.look == "resmi" {
		return ""
	}
	return hexOf(d.l.color[0], d.l.color[1], d.l.color[2])
}

func (d *wordDoc) measure(text, style string, size float64) float64 {
	return d.s.measure(printable(bare(text)), style, size)
}

// Paragraf

// add menambahkan paragraf dengan jarak yang masih tertunda.
func (d *wordDoc) add(p wordPara) *wordPara {
	if d.fresh && !d.top {
		p.page = true
	}
	if p.before = d.gap + d.pad; d.top || p.page {
		p.before = 0
	}
	if p.mult == 0 && p.exact == 0 && p.style == "" {
		p.mult = d.mult
	}
	d.gap, d.pad, d.top, d.fresh = 0, 0, false, false
	d.out = append(d.out, wordItem{p: &p})
	return &p
}

// spacer adalah paragraf kosong setinggi h.
func (d *wordDoc) spacer(h float64) *wordPara {
	return d.add(wordPara{exact: math.Max(h, 0.4), align: "L", runs: ""})
}

// table menambahkan tabel. Jarak di atasnya dititipkan ke paragraf sebelumnya karena tabel tidak punya jarak sendiri.
func (d *wordDoc) table(x string) {
	gap := d.gap + d.pad
	d.gap, d.pad = 0, 0
	switch {
	case d.fresh && !d.top:
		d.spacer(0.4)
	case len(d.out) == 0 || d.top:
	case d.out[len(d.out)-1].p == nil:
		d.spacer(gap)
	default:
		d.out[len(d.out)-1].p.after = gap
	}
	d.gap, d.top, d.fresh = 0, false, false
	d.out = append(d.out, wordItem{table: x})
}

func (d *wordDoc) xml(p *wordPara) string {
	var s strings.Builder
	s.WriteString("<w:p><w:pPr>")
	if p.style != "" {
		s.WriteString(`<w:pStyle w:val="` + p.style + `"/>`)
	}
	if p.keep {
		s.WriteString("<w:keepNext/>")
	}
	if p.page {
		s.WriteString("<w:pageBreakBefore/>")
	}
	if p.num > 0 {
		s.WriteString(fmt.Sprintf(`<w:numPr><w:ilvl w:val="%d"/><w:numId w:val="%d"/></w:numPr>`, p.level, p.num))
	}
	if p.border != "" {
		s.WriteString("<w:pBdr>" + p.border + "</w:pBdr>")
	}
	if p.shade != "" {
		s.WriteString(`<w:shd w:val="clear" w:color="auto" w:fill="` + p.shade + `"/>`)
	}
	if len(p.tabs) > 0 {
		s.WriteString("<w:tabs>")
		for _, t := range p.tabs {
			dots := ""
			if t.dotted {
				dots = ` w:leader="dot"`
			}
			s.WriteString(fmt.Sprintf(`<w:tab w:val="%s"%s w:pos="%d"/>`, t.kind, dots, tw(t.at)))
		}
		s.WriteString("</w:tabs>")
	}
	space := ""
	if math.Abs(p.before-d.before[p.style]) > 0.05 {
		space += fmt.Sprintf(` w:before="%d"`, tw(p.before))
	}
	if p.after > 0 {
		space += fmt.Sprintf(` w:after="%d"`, tw(p.after))
	}
	if p.exact > 0 {
		space += fmt.Sprintf(` w:line="%d" w:lineRule="exact"`, max(tw(p.exact), 10))
	} else if p.mult > 0 {
		space += fmt.Sprintf(` w:line="%d" w:lineRule="auto"`, int(math.Round(p.mult*240)))
	}
	if space != "" {
		s.WriteString("<w:spacing" + space + "/>")
	}
	ind := ""
	if p.left != 0 {
		ind += fmt.Sprintf(` w:left="%d"`, tw(p.left))
	}
	if p.right != 0 {
		ind += fmt.Sprintf(` w:right="%d"`, tw(p.right))
	}
	if p.hang > 0 {
		ind += fmt.Sprintf(` w:hanging="%d"`, tw(p.hang))
	} else if p.first > 0 {
		ind += fmt.Sprintf(` w:firstLine="%d"`, tw(p.first))
	}
	if ind != "" {
		s.WriteString("<w:ind" + ind + "/>")
	}
	if p.align != "" {
		s.WriteString(`<w:jc w:val="` + map[string]string{"J": "both", "L": "left", "C": "center", "R": "right"}[p.align] + `"/>`)
	}
	if p.runs == "" && p.exact > 0 {
		s.WriteString(`<w:rPr><w:sz w:val="2"/><w:szCs w:val="2"/></w:rPr>`)
	}
	s.WriteString(p.section + "</w:pPr>" + p.runs + "</w:p>")
	return s.String()
}

func (d *wordDoc) render(items []wordItem) string {
	var s strings.Builder
	for _, it := range items {
		if it.p != nil {
			s.WriteString(d.xml(it.p))
		} else {
			s.WriteString(it.table)
		}
	}
	return s.String()
}

// Bagian halaman

func (d *wordDoc) sectionXML(c wordSection) string {
	l, m := d.l, d.l.margin
	var s strings.Builder
	s.WriteString("<w:sectPr>")
	head, foot := m[1]*0.5-2, m[3]*0.5-2
	if !c.cover {
		for _, part := range []string{"header", "footer"} {
			s.WriteString(`<w:` + part + `Reference w:type="default" r:id="` + part + `"/>`)
			if c.first {
				s.WriteString(`<w:` + part + `Reference w:type="first" r:id="` + part + `First"/>`)
			}
		}
	} else if l.look == "modern" {
		m[1], head = 0, 0
	}
	if c.first {
		head = 0
	}
	if c.kind != "" {
		s.WriteString(`<w:type w:val="` + c.kind + `"/>`)
	}
	turn := ""
	if l.w > l.h {
		turn = ` w:orient="landscape"`
	}
	s.WriteString(fmt.Sprintf(`<w:pgSz w:w="%d" w:h="%d"%s/><w:pgMar w:top="%d" w:right="%d" w:bottom="%d" w:left="%d" w:header="%d" w:footer="%d" w:gutter="0"/>`,
		tw(l.w), tw(l.h), turn, tw(m[1]), tw(m[2]), tw(m[3]), tw(m[0]), max(0, tw(head)), max(0, tw(foot))))
	if c.numbers != "" || c.start > 0 {
		s.WriteString("<w:pgNumType")
		if c.numbers != "" {
			s.WriteString(` w:fmt="` + c.numbers + `"`)
		}
		if c.start > 0 {
			s.WriteString(fmt.Sprintf(` w:start="%d"`, c.start))
		}
		s.WriteString("/>")
	}
	if c.columns > 1 {
		s.WriteString(fmt.Sprintf(`<w:cols w:num="%d" w:space="%d"/>`, c.columns, tw(gutter)))
	} else {
		s.WriteString(`<w:cols w:space="708"/>`)
	}
	if c.first {
		s.WriteString("<w:titlePg/>")
	}
	return s.String() + "</w:sectPr>"
}

// endSection menutup bagian yang sedang ditulis lalu membuka bagian berikutnya.
func (d *wordDoc) endSection(next wordSection) {
	k := len(d.out) - 1
	if k < 0 || d.out[k].p == nil || d.out[k].p.section != "" {
		d.top, d.fresh = false, false
		d.gap = 0
		d.spacer(0.4)
		k = len(d.out) - 1
	}
	d.out[k].p.section = d.sectionXML(d.section)
	d.section = next
	d.fresh = false
	if next.kind != "continuous" {
		d.top, d.gap = true, 0
	}
}

// Isi dokumen

func (d *wordDoc) line() float64 { return d.s.lh(d.l.size) }

func (d *wordDoc) blocks(blocks []docBlock) {
	for _, b := range blocks {
		d.block(b)
	}
}

func (d *wordDoc) block(b docBlock) {
	const step = 6.5
	at := float64(b.level) * step
	short := len([]rune(b.text)) < 90
	align := ""
	if d.l.align == "J" && (short || d.box) {
		align = "L"
	}
	switch b.kind {
	case "celah":
		if !d.fresh {
			d.gap = math.Max(d.gap, d.line()*0.45)
		}
	case "judul":
		if d.box {
			d.add(wordPara{runs: d.runs(b.text, "B", "", 0), align: "L"})
			return
		}
		d.title(b.text)
	case "bab", "sub":
		if d.box {
			d.add(wordPara{runs: d.runs(b.text, "B", "", 0), align: "L"})
			return
		}
		d.heading(b)
	case "teks":
		p := wordPara{runs: d.runs(b.text, "", "", 0), align: align}
		if d.l.indent && !short && !d.box {
			p.first = 12.5
		}
		d.add(p)
	case "lanjut":
		d.add(wordPara{runs: d.runs(b.text, "", "", 0), left: at + step, align: align})
	case "butir":
		d.add(wordPara{style: "ListParagraph", runs: d.runs(b.text, "", "", 0), num: 1, level: b.level, align: align, mult: d.mult})
	case "nomor":
		d.add(wordPara{style: "ListParagraph", runs: d.runs(b.text, "", "", 0), num: d.number(b), level: b.level, align: align, mult: d.mult})
	case "centang":
		d.add(wordPara{style: "ListParagraph", runs: checkbox(b.done) + tabRun + d.runs(b.text, "", "", 0), left: at + step, hang: step, align: "L", exact: d.line()})
	case "kutip":
		p := wordPara{style: "Quote", runs: d.runs(b.text, "", "", 0), left: 9, right: 6}
		if d.l.look != "resmi" {
			p.border = `<w:left w:val="single" w:sz="20" w:space="12" w:color="` + d.accent() + `"/>`
		}
		d.add(p)
	case "garis":
		color, thick := "969696", 6
		if d.l.look == "resmi" {
			color, thick = "1E1E1E", 12
		}
		d.add(wordPara{exact: d.line() * 0.3, align: "L", border: fmt.Sprintf(`<w:bottom w:val="single" w:sz="%d" w:space="0" w:color="%s"/>`, thick, color)})
		d.pad = d.line() * 0.3
	case "halaman":
		d.fresh = !d.top
	case "rata":
		for _, t := range strings.Split(b.text, "\n") {
			style := ""
			if t = strings.TrimSpace(t); t == "" {
				d.gap += d.line() * 0.5
				continue
			}
			if m := reHead.FindStringSubmatch(t); m != nil {
				t, style = m[2], "B"
			}
			d.add(wordPara{runs: d.runs(t, style, "", 0), align: b.align})
		}
	case "data":
		d.fields(b.rows)
	case "ttd":
		d.signs(b.text)
	case "kotak":
		d.note(b.inner)
	case "tabel":
		d.grid(b)
	case "gambar":
		d.pictures(b.pics)
	case "rumus":
		d.equation(b.text)
	case "kode":
		d.code(b.text)
	}
}

func (d *wordDoc) title(t string) {
	color := d.accent()
	switch d.l.look {
	case "modern":
		d.add(wordPara{style: "Title", runs: d.runs(t, "", "", 0)})
		d.gap = 2
		d.add(wordPara{exact: 1.2, align: "L", shade: color, right: d.l.w - d.l.margin[0] - d.l.margin[2] - 22})
		d.pad = 3.8
	case "minimalis":
		d.add(wordPara{style: "Title", runs: d.runs(t, "", "", 0), border: `<w:bottom w:val="single" w:sz="4" w:space="6" w:color="B4B4B4"/>`})
		d.pad = 4
	default:
		d.add(wordPara{style: "Title", runs: d.runs(t, "", "", 0)})
		d.gap = d.s.tight(d.l.size) * 0.8
	}
	if d.section.columns == 1 && d.l.columns > 1 {
		next := d.section
		next.kind, next.start, next.columns, next.first = "continuous", 0, d.l.columns, false
		d.endSection(next)
	}
}

func (d *wordDoc) heading(b docBlock) {
	level := b.level + d.base
	style := "Heading" + strconv.Itoa(level)
	d.gap = math.Max(d.gap, d.before[style])
	d.marks++
	mark := fmt.Sprintf(`<w:bookmarkStart w:id="%d" w:name="_Toc%d"/>`, d.marks, 700000+d.marks)
	d.heads = append(d.heads, entry{text: bare(strings.ReplaceAll(b.text, "\n", " ")), level: b.level})
	d.add(wordPara{style: style, runs: mark + d.runs(b.text, "", "", 0) + fmt.Sprintf(`<w:bookmarkEnd w:id="%d"/>`, d.marks)})
	switch {
	case b.kind == "bab":
		d.gap = d.line() * 0.5
	case d.l.look != "resmi":
		d.gap = 1.2
	}
}

// number mencari daftar bernomor yang cocok untuk butir ini. Nomor yang tidak meneruskan daftar sebelumnya membuka daftar baru.
func (d *wordDoc) number(b docBlock) int {
	core := strings.Trim(b.mark, "().")
	format, value := "decimal", 1
	if n, err := strconv.Atoi(core); err == nil {
		value = n
	} else if core != "" && core[0] >= 'a' {
		format, value = "lowerLetter", int(core[0]-'a')+1
	} else if core != "" {
		format, value = "upperLetter", int(core[0]-'A')+1
	}
	n := b.level
	text := strings.Replace(b.mark, core, "%"+strconv.Itoa(n+1), 1)
	var l *wordList
	if len(d.lists) > 0 {
		l = d.lists[len(d.lists)-1]
		if l.set[n] && (l.format[n] != format || l.text[n] != text || l.next[n] != value) {
			l = nil
		}
	}
	if l == nil {
		l = &wordList{}
		d.lists = append(d.lists, l)
	}
	if !l.set[n] {
		l.set[n], l.format[n], l.text[n], l.start[n] = true, format, text, value
	}
	l.next[n] = value + 1
	for i := n + 1; i < 4; i++ {
		l.next[i] = l.start[i]
	}
	style := ""
	if d.l.look == "modern" {
		style = "B"
	}
	l.step[n] = math.Max(l.step[n], math.Max(6.5, d.measure(b.mark, style, d.l.size)+1.5))
	return len(d.lists) + 1
}

func checkbox(done bool) string {
	on, sign := "0", "☐"
	if done {
		on, sign = "1", "☒"
	}
	return `<w:sdt><w:sdtPr><w14:checkbox><w14:checked w14:val="` + on + `"/><w14:checkedState w14:val="2612" w14:font="MS Gothic"/><w14:uncheckedState w14:val="2610" w14:font="MS Gothic"/></w14:checkbox></w:sdtPr>` +
		`<w:sdtContent><w:r><w:rPr><w:rFonts w:ascii="MS Gothic" w:eastAsia="MS Gothic" w:hAnsi="MS Gothic" w:hint="eastAsia"/></w:rPr><w:t>` + sign + `</w:t></w:r></w:sdtContent></w:sdt>`
}

func (d *wordDoc) fields(rows [][]string) {
	clean := make([][]string, len(rows))
	for i, r := range rows {
		clean[i] = []string{printable(r[0])}
	}
	key := d.s.keyWidth(clean)
	for _, r := range rows {
		d.add(wordPara{runs: d.runs(r[0], "", "", 0) + tabRun + run(":", "") + tabRun + d.runs(r[1], "", "", 0), align: "L",
			left: key + 3.5, hang: key + 3.5, tabs: []wordTab{{at: key, kind: "left"}, {at: key + 3.5, kind: "left"}}})
	}
}

// Gambar

func (d *wordDoc) drawing(key, alt string, w, h float64) string {
	n := slices.Index(d.media, key)
	if n < 0 {
		d.media = append(d.media, key)
		n = len(d.media) - 1
	}
	d.drawn++
	cx, cy := int(w*36000), int(h*36000)
	name := fmt.Sprintf(`id="%d" name="Gambar %d" descr="%s"`, d.drawn, d.drawn, escape(alt))
	return fmt.Sprintf(`<w:r><w:drawing><wp:inline xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%d" cy="%d"/><wp:docPr %s/>`, cx, cy, name) +
		`<wp:cNvGraphicFramePr><a:graphicFrameLocks xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" noChangeAspect="1"/></wp:cNvGraphicFramePr><a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">` +
		`<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:nvPicPr><pic:cNvPr ` + name + `/><pic:cNvPicPr/></pic:nvPicPr>` +
		fmt.Sprintf(`<pic:blipFill><a:blip r:embed="media%d"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill><pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>`, n+1, cx, cy) +
		`</pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`
}

func (d *wordDoc) pictures(pics []docPic) {
	for _, r := range d.l.picRows(pics, d.s.art, d.inner) {
		var images, captions []wordPara
		for i, p := range r.pics {
			label, text := d.l.caption(p.caption, d.figures+1)
			c := wordPara{style: "Caption"}
			if text != "" {
				d.figures++
				if label != "" {
					// Nomornya milik Word, jadi ikut bergeser bila ada gambar yang ditambah.
					word, _, _ := strings.Cut(label, " ")
					c.runs = run(word+" ", "") + field("SEQ "+word+` \* ARABIC`, strconv.Itoa(d.figures), "") + run(". ", "")
				}
				c.runs += d.runs(text, "", "", 0)
			}
			images = append(images, wordPara{runs: d.drawing(p.key, bare(p.caption), r.wide[i], r.high), align: "C", mult: 1, keep: text != ""})
			captions = append(captions, c)
		}
		d.gap = math.Max(d.gap, 2.5)
		if len(images) == 1 {
			d.add(images[0])
			if captions[0].runs != "" {
				d.gap = 1.5
				d.add(captions[0])
			}
		} else {
			widths := make([]float64, len(images))
			for i := range widths {
				widths[i] = r.room + r.space
			}
			var cells strings.Builder
			for i := range images {
				body := d.xml(&images[i])
				if captions[i].runs != "" {
					captions[i].before = 1.5
					body += d.xml(&captions[i])
				}
				cells.WriteString(cellXML(widths[i], "", body))
			}
			d.table(tableXML(fmt.Sprintf(`<w:tblInd w:w="%d" w:type="dxa"/><w:tblLayout w:type="fixed"/>`, -tw(r.space/2))+margins(0, r.space/2, 0, r.space/2), widths) +
				"<w:tr><w:trPr><w:cantSplit/></w:trPr>" + cells.String() + "</w:tr></w:tbl>")
		}
		d.gap = d.line() * 0.5
	}
}

// Tabel

func tableXML(props string, widths []float64) string {
	total := 0
	for _, w := range widths {
		total += tw(w)
	}
	var s strings.Builder
	s.WriteString(fmt.Sprintf(`<w:tbl><w:tblPr><w:tblW w:w="%d" w:type="dxa"/>%s</w:tblPr><w:tblGrid>`, total, props))
	for _, w := range widths {
		s.WriteString(fmt.Sprintf(`<w:gridCol w:w="%d"/>`, tw(w)))
	}
	return s.String() + "</w:tblGrid>"
}

func cellXML(w float64, props, body string) string {
	return fmt.Sprintf(`<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/>%s</w:tcPr>%s</w:tc>`, tw(w), props, body)
}

func margins(top, left, bottom, right float64) string {
	return fmt.Sprintf(`<w:tblCellMar><w:top w:w="%d" w:type="dxa"/><w:left w:w="%d" w:type="dxa"/><w:bottom w:w="%d" w:type="dxa"/><w:right w:w="%d" w:type="dxa"/></w:tblCellMar>`,
		tw(top), tw(left), tw(bottom), tw(right))
}

func borders(tag string, sides map[string]string) string {
	var s strings.Builder
	for _, side := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
		if v, ok := sides[side]; ok {
			s.WriteString("<w:" + side + " " + v + "/>")
		}
	}
	return "<w:" + tag + ">" + s.String() + "</w:" + tag + ">"
}

func ruled(size int, color string) string {
	return fmt.Sprintf(`w:val="single" w:sz="%d" w:space="0" w:color="%s"`, size, color)
}

func (d *wordDoc) grid(b docBlock) {
	clean := docBlock{aligns: b.aligns}
	for _, r := range b.rows {
		var row []string
		for _, c := range r {
			row = append(row, printable(c))
		}
		clean.rows = append(clean.rows, row)
	}
	size, wide, aligns := d.s.tableShape(clean)
	for i := range wide {
		wide[i] *= d.inner / d.s.width()
	}
	resmi := d.l.look == "resmi"
	sides, color := map[string]string{}, ruled(4, "CDD0D4")
	if resmi {
		color = ruled(4, "3C3C3C")
		sides["left"], sides["right"], sides["insideV"] = color, color, color
		sides["top"] = color
	}
	sides["bottom"], sides["insideH"] = color, color
	var s strings.Builder
	s.WriteString(tableXML(borders("tblBorders", sides)+`<w:tblLayout w:type="fixed"/>`+margins(1.3, 1.8, 1.3, 1.8)+`<w:tblLook w:val="0420" w:firstRow="1" w:lastRow="0" w:firstColumn="0" w:lastColumn="0" w:noHBand="0" w:noVBand="1"/>`, wide))
	for n, r := range b.rows {
		long := 0
		for _, c := range r {
			long = max(long, len([]rune(c)))
		}
		s.WriteString("<w:tr><w:trPr>")
		if long < 1200 {
			s.WriteString("<w:cantSplit/>")
		}
		if n == 0 {
			s.WriteString("<w:tblHeader/>")
		}
		s.WriteString("</w:trPr>")
		for i, w := range wide {
			style, ink, props, align := "", "", "", aligns[i]
			switch {
			case n == 0 && d.l.look == "modern":
				style, ink, props = "B", "FFFFFF", `<w:shd w:val="clear" w:color="auto" w:fill="`+d.accent()+`"/>`
			case n == 0 && resmi:
				style, align, props = "B", "C", `<w:shd w:val="clear" w:color="auto" w:fill="EBEBEB"/>`
			case n == 0:
				style, props = "B", borders("tcBorders", map[string]string{"bottom": ruled(8, "3C3C3C")})
			case n%2 == 0 && d.l.look == "modern":
				props = `<w:shd w:val="clear" w:color="auto" w:fill="` + hexOf(d.s.tint(0.07)) + `"/>`
			}
			if n == 0 {
				props += `<w:vAlign w:val="center"/>`
			}
			text := ""
			if i < len(r) {
				text = r[i]
			}
			var body strings.Builder
			for _, part := range reBR.Split(text, -1) {
				body.WriteString(d.xml(&wordPara{runs: d.runs(strings.TrimSpace(part), style, ink, size), align: align, mult: 1.25 / d.s.lead, keep: n == 0}))
			}
			s.WriteString(cellXML(w, props, body.String()))
		}
		s.WriteString("</w:tr>")
	}
	d.gap = math.Max(d.gap, 1.5)
	d.table(s.String() + "</w:tbl>")
	d.gap = 3.5
}

// note adalah kotak catatan. Isinya ditulis dengan cara yang sama seperti isi dokumen.
func (d *wordDoc) note(inner []docBlock) {
	const pad = 4.0
	keep, gap, mult, wide, top, fresh := d.out, d.gap, d.mult, d.inner, d.top, d.fresh
	d.out, d.gap, d.box, d.top, d.fresh, d.inner = nil, 0, true, true, false, wide-2*pad
	if d.l.look != "resmi" {
		d.mult = math.Min(d.l.space, 1.2) * 1.1
	}
	long := 0
	for _, b := range inner {
		long += len([]rune(b.text)) + 40*len(b.rows) + 60
	}
	d.blocks(inner)
	if len(d.out) == 0 || d.out[len(d.out)-1].p == nil {
		d.gap = 0
		d.spacer(0.4)
	}
	body := d.render(d.out)
	d.out, d.gap, d.mult, d.inner, d.top, d.fresh, d.box = keep, gap, mult, wide, top, fresh, false
	sides, props := map[string]string{}, ""
	if d.l.look == "resmi" {
		for _, side := range []string{"top", "left", "bottom", "right"} {
			sides[side] = ruled(6, "3C3C3C")
		}
	} else {
		sides["left"] = ruled(28, d.accent())
		props = `<w:shd w:val="clear" w:color="auto" w:fill="` + hexOf(d.s.tint(0.08)) + `"/>`
	}
	split := "<w:cantSplit/>"
	if long > 2500 {
		split = ""
	}
	d.gap = math.Max(d.gap, 2)
	d.table(tableXML(borders("tblBorders", sides)+`<w:tblLayout w:type="fixed"/>`+margins(pad-0.8, pad, pad-0.8, pad), []float64{wide}) +
		"<w:tr><w:trPr>" + split + "</w:trPr>" + cellXML(wide, props, body) + "</w:tr></w:tbl>")
	d.gap = 3
}

func (d *wordDoc) signs(t string) {
	lines, cols := signRows(t)
	line, wide, props := d.s.tight(d.l.size)*1.05, d.inner/float64(cols), ""
	if cols == 1 {
		wide = signWidth(d.inner)
		props = fmt.Sprintf(`<w:tblInd w:w="%d" w:type="dxa"/>`, tw(d.inner-wide))
	}
	widths := make([]float64, cols)
	for i := range widths {
		widths[i] = wide
	}
	var s strings.Builder
	s.WriteString(tableXML(props+`<w:tblLayout w:type="fixed"/>`+margins(0, 2, 0, 2), widths))
	for n, cells := range lines {
		high := ""
		if cells == nil {
			high = fmt.Sprintf(`<w:trHeight w:val="%d" w:hRule="atLeast"/>`, tw(line*3.2))
		}
		s.WriteString("<w:tr><w:trPr><w:cantSplit/>" + high + "</w:trPr>")
		for i := range widths {
			text := ""
			if i < len(cells) {
				text = cells[i]
			}
			s.WriteString(cellXML(wide, "", d.xml(&wordPara{runs: d.runs(text, "", "", 0), align: "C", mult: math.Min(d.l.space, 1.2) * 1.05, keep: n < len(lines)-1})))
		}
		s.WriteString("</w:tr>")
	}
	d.gap = math.Max(d.gap, line)
	d.table(s.String() + "</w:tbl>")
	d.gap = line * 0.5
}

// Sampul

func (d *wordDoc) cover(title string) {
	l, y := d.l, d.l.margin[1]
	var inside, after []spot
	sort.SliceStable(d.s.spots, func(i, j int) bool { return d.s.spots[i].from < d.s.spots[j].from })
	for _, p := range d.s.spots {
		if l.look == "modern" && p.from < d.s.band {
			inside = append(inside, p)
		} else {
			after = append(after, p)
		}
	}
	group := func(p spot, color string) {
		g, k := p.lines, p.look
		d.top = false
		d.gap = math.Max(0, p.from-y)
		y = p.to
		put := func(t string) {
			if _, pics := takePics(t); len(pics) > 0 {
				if p, ok := d.s.art[pics[0].key]; ok {
					w, h := l.coverFit(p, pics[0].size, l.w-l.margin[0]-l.margin[2])
					d.add(wordPara{runs: d.drawing(pics[0].key, bare(pics[0].caption), w, h), align: k.align, mult: 1})
					d.gap = coverGap
				}
				return
			}
			q := wordPara{runs: d.runs(t, k.style, color, k.size), align: k.align, exact: k.line}
			if bare(t) == title {
				q.style = "Title"
			}
			d.add(q)
		}
		for len(g) > 0 && strings.HasPrefix(g[0], "![") {
			put(g[0])
			g = g[1:]
		}
		if len(g) > 2 && k.align == "C" {
			if _, n := fields(g[1:]); n == len(g)-1 {
				put(g[0])
				g = g[1:]
			}
		}
		if rows, n := fields(g); n == len(g) && n > 1 && k.align == "C" {
			key, val := 0.0, 0.0
			for _, r := range rows {
				key = math.Max(key, d.measure(r[0], "", k.size))
				val = math.Max(val, d.measure(r[1], "", k.size))
			}
			at := math.Max(0, (l.w-l.margin[0]-l.margin[2]-key-val-6)/2)
			for _, r := range rows {
				d.add(wordPara{runs: d.runs(r[0], "", color, k.size) + tabRun + run(":", d.props("", color, k.size)) + tabRun + d.runs(r[1], "", color, k.size),
					align: "L", exact: k.line, left: at + key + 6, hang: key + 6, tabs: []wordTab{{at: at + key + 2.5, kind: "left"}, {at: at + key + 6, kind: "left"}}})
			}
			return
		}
		for _, t := range g {
			put(t)
		}
	}
	if len(inside) > 0 {
		y = 0
		for _, p := range inside {
			group(p, "FFFFFF")
		}
		body := d.render(d.out)
		d.out = nil
		fill := func(c string) string { return `<w:shd w:val="clear" w:color="auto" w:fill="` + c + `"/>` }
		row := func(h float64, c, text string) string {
			return fmt.Sprintf(`<w:tr><w:trPr><w:cantSplit/><w:trHeight w:val="%d" w:hRule="exact"/></w:trPr>`, tw(h)) + cellXML(l.w, fill(c), text) + "</w:tr>"
		}
		d.out = append(d.out, wordItem{table: tableXML(fmt.Sprintf(`<w:tblInd w:w="%d" w:type="dxa"/><w:tblLayout w:type="fixed"/>`, -tw(l.margin[0]))+margins(0, l.margin[0], 0, l.margin[2]), []float64{l.w}) +
			row(d.s.band, d.accent(), body) + row(2.5, hexOf(d.s.tint(0.55)), d.xml(&wordPara{exact: 1, align: "L"})) + "</w:tbl>"})
		y = d.s.band + 2.5
	}
	for i, p := range after {
		if l.look == "minimalis" && y < d.s.band && p.from > d.s.band {
			d.top = false
			d.gap = math.Max(0, d.s.band-y)
			d.add(wordPara{exact: 1, align: "L", shade: d.accent(), right: l.w - l.margin[0] - l.margin[2] - 30})
			y = d.s.band + 1
		}
		// Sedikit kelonggaran supaya sampulnya tidak meluber ke halaman kedua.
		if i == len(after)-1 {
			y += 5
		}
		group(p, "")
	}
}

// Daftar isi

func (d *wordDoc) contents(heads []entry) {
	low, high := 3, 0
	for _, e := range heads {
		low = min(low, e.level)
	}
	var list []int
	for i, e := range heads {
		if e.level <= low+2 {
			list = append(list, i)
			high = max(high, e.level)
		}
	}
	d.gap = math.Max(d.gap, 2)
	d.add(wordPara{style: "TOCHeading", runs: run(d.l.contentsTitle(), "")})
	if len(list) == 0 {
		return
	}
	d.gap = d.s.tight(d.l.size) * 0.75
	from := len(d.out)
	for n, i := range list {
		e := heads[i]
		page := 0
		if i < len(d.s.toc) {
			page = d.s.toc[i].page
		}
		anchor := fmt.Sprintf("_Toc%d", 700001+i)
		runs := `<w:hyperlink w:anchor="` + anchor + `" w:history="1">` + run(e.text, "") + tabRun + field("PAGEREF "+anchor+` \h`, d.s.label(page), "") + `</w:hyperlink>`
		if n == 0 {
			runs = `<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> ` + fmt.Sprintf(`TOC \o &quot;%d-%d&quot; \h \z \u`, low+d.base, high+d.base) +
				` </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r>` + runs
		}
		if n == len(list)-1 {
			runs += `<w:r><w:fldChar w:fldCharType="end"/></w:r>`
		}
		d.add(wordPara{style: "TOC" + strconv.Itoa(e.level+d.base), runs: runs})
	}
	// Dibungkus supaya Word menampilkan tombol perbarui daftar isi.
	inner := d.render(d.out[from:])
	d.out = append(d.out[:from], wordItem{table: `<w:sdt><w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/><w:docPartUnique/></w:docPartObj></w:sdtPr><w:sdtContent>` + inner + `</w:sdtContent></w:sdt>`})
	d.gap = d.s.tight(d.l.size) * 1.25
}

// Gaya, daftar, serta kepala dan kaki halaman

func (d *wordDoc) styles() string {
	l, size := d.l, d.l.size
	var s strings.Builder
	s.WriteString(xmlHead + `<w:styles ` + wordSpaces + `><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="` + d.face + `" w:hAnsi="` + d.face + `" w:eastAsia="` + d.face + `" w:cs="` + d.face + `"/>` +
		`<w:color w:val="191919"/>` + fmt.Sprintf(`<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, half(size), half(size)) + `<w:lang w:val="` + d.lang + `" w:eastAsia="` + d.lang + `" w:bidi="ar-SA"/></w:rPr></w:rPrDefault>` +
		`<w:pPrDefault><w:pPr><w:spacing w:before="0" w:after="0" w:line="240" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>`)
	style := func(id, name, base, next, more, para, text string) {
		s.WriteString(`<w:style w:type="paragraph" w:styleId="` + id + `"`)
		if id == "Normal" {
			s.WriteString(` w:default="1"`)
		}
		s.WriteString(`><w:name w:val="` + name + `"/>`)
		if base != "" {
			s.WriteString(`<w:basedOn w:val="` + base + `"/>`)
		}
		if next != "" {
			s.WriteString(`<w:next w:val="` + next + `"/>`)
		}
		s.WriteString(more + "<w:pPr>" + para + "</w:pPr><w:rPr>" + text + "</w:rPr></w:style>")
	}
	jc := map[string]string{"J": "both", "C": "center", "L": "left"}[l.align]
	auto := func(mult float64, before float64) string {
		return fmt.Sprintf(`<w:spacing w:before="%d" w:line="%d" w:lineRule="auto"/>`, tw(before), int(math.Round(mult*240)))
	}
	sizes := func(v float64) string {
		return fmt.Sprintf(`<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, half(v), half(v))
	}
	ink := ""
	if c := d.accent(); c != "" {
		ink = `<w:color w:val="` + c + `"/>`
	}
	style("Normal", "Normal", "", "", "<w:qFormat/>", `<w:widowControl/>`+auto(l.space, 0)+`<w:jc w:val="`+jc+`"/>`, "")
	small := math.Min(l.space, 1.2)
	bold := "<w:b/><w:bCs/>"
	switch l.look {
	case "modern":
		style("Title", "Title", "Normal", "Normal", "<w:qFormat/>", "<w:keepNext/>"+auto(1.15/d.s.lead, 0)+`<w:jc w:val="left"/>`, bold+ink+sizes(between(size*2, 18, 26)))
	case "minimalis":
		style("Title", "Title", "Normal", "Normal", "<w:qFormat/>", "<w:keepNext/>"+auto(1.18/d.s.lead, 0)+`<w:jc w:val="left"/>`, bold+sizes(between(size*1.8, 16, 24)))
	default:
		style("Title", "Title", "Normal", "Normal", "<w:qFormat/>", "<w:keepNext/>"+auto(small, 0)+`<w:jc w:val="center"/>`, bold+sizes(size+2))
	}
	for i := 1; i <= 4; i++ {
		id := "Heading" + strconv.Itoa(i)
		level := i - d.base
		para := func(mult float64, align string) string {
			return "<w:keepNext/><w:keepLines/>" + auto(mult, d.before[id]) + `<w:jc w:val="` + align + `"/><w:outlineLvl w:val="` + strconv.Itoa(i-1) + `"/>`
		}
		switch {
		case level == 0 && l.look == "resmi":
			style(id, "heading "+strconv.Itoa(i), "Normal", "Normal", "<w:qFormat/>", para(small, "center"), bold+sizes(size+2))
		case level == 0:
			style(id, "heading "+strconv.Itoa(i), "Normal", "Normal", "<w:qFormat/>", para(small, "left"), bold+ink+sizes(size*1.5))
		case l.look == "resmi":
			text := bold
			if level == 3 {
				text += "<w:i/><w:iCs/>"
			}
			style(id, "heading "+strconv.Itoa(i), "Normal", "Normal", "<w:qFormat/>", para(l.space, "left"), text)
		default:
			text := bold
			if level == 1 && l.look == "modern" {
				text += ink
			}
			style(id, "heading "+strconv.Itoa(i), "Normal", "Normal", "<w:qFormat/>", para(small, "left"), text+sizes(size*[]float64{1, 1.25, 1.1, 1, 1}[level]))
		}
	}
	if l.look == "resmi" {
		style("TOCHeading", "TOC Heading", "Normal", "Normal", "<w:qFormat/>", "<w:keepNext/>"+auto(small, 0)+`<w:jc w:val="center"/>`, bold+sizes(size+2))
	} else {
		style("TOCHeading", "TOC Heading", "Normal", "Normal", "<w:qFormat/>", "<w:keepNext/>"+auto(small, 0)+`<w:jc w:val="left"/>`, bold+ink+sizes(size*1.5))
	}
	low := 3
	for _, e := range d.heads {
		low = min(low, e.level)
	}
	for i := 1; i <= 4; i++ {
		level, text := i-d.base, ""
		if level == 0 {
			text = bold
		}
		at := float64(max(0, level-low)) * 6
		style("TOC"+strconv.Itoa(i), "toc "+strconv.Itoa(i), "Normal", "Normal", "",
			fmt.Sprintf(`<w:tabs><w:tab w:val="right" w:leader="dot" w:pos="%d"/></w:tabs>`, tw(d.s.width()))+auto(small*1.25, 0)+
				fmt.Sprintf(`<w:ind w:left="%d" w:right="%d"/>`, tw(at), tw(8))+`<w:jc w:val="left"/>`, text)
	}
	style("ListParagraph", "List Paragraph", "Normal", "", "<w:qFormat/>", "", "")
	style("Caption", "caption", "Normal", "Normal", "<w:qFormat/>", auto(small, 0)+`<w:jc w:val="center"/>`, sizes(size-1))
	style("Kode", "Kode", "Normal", "", "<w:qFormat/>", `<w:shd w:val="clear" w:color="auto" w:fill="F3F4F6"/>`+auto(1.05, 0)+`<w:jc w:val="left"/>`, `<w:rFonts w:ascii="Courier New" w:hAnsi="Courier New" w:cs="Courier New"/>`+sizes(math.Min(9.5, size-1.5)))
	style("Quote", "Quote", "Normal", "Normal", "<w:qFormat/>", "", "<w:i/><w:iCs/>")
	tiny := math.Min(9.5, size-1.5)
	if l.look == "resmi" {
		tiny = math.Min(11, size-1)
	}
	for _, id := range []string{"Header", "Footer"} {
		style(id, strings.ToLower(id), "Normal", "", "", auto(1, 0)+`<w:jc w:val="left"/>`, `<w:color w:val="5F5F5F"/>`+sizes(tiny))
	}
	return s.String() + "</w:styles>"
}

func (d *wordDoc) numbering() string {
	var s, nums strings.Builder
	ink := ""
	if c := d.accent(); c != "" {
		ink = `<w:color w:val="` + c + `"/>`
	}
	s.WriteString(xmlHead + `<w:numbering ` + wordSpaces + `>`)
	level := func(i, start int, format, text, props string, at, step float64) {
		s.WriteString(fmt.Sprintf(`<w:lvl w:ilvl="%d"><w:start w:val="%d"/><w:numFmt w:val="%s"/><w:lvlText w:val="%s"/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="%d" w:hanging="%d"/></w:pPr><w:rPr>%s</w:rPr></w:lvl>`,
			i, start, format, escape(text), tw(at+step), tw(step), props))
	}
	s.WriteString(`<w:abstractNum w:abstractNumId="1"><w:multiLevelType w:val="hybridMultilevel"/>`)
	for i := range 4 {
		mark := "•"
		if i%2 == 1 {
			mark = "–"
		}
		level(i, 1, "bullet", mark, ink, float64(i)*6.5, 6.5)
	}
	s.WriteString(`</w:abstractNum>`)
	nums.WriteString(`<w:num w:numId="1"><w:abstractNumId w:val="1"/></w:num>`)
	if d.l.look != "modern" {
		ink = ""
	} else {
		ink = "<w:b/><w:bCs/>" + ink
	}
	for n, l := range d.lists {
		s.WriteString(fmt.Sprintf(`<w:abstractNum w:abstractNumId="%d"><w:multiLevelType w:val="multilevel"/>`, n+2))
		for i := range 4 {
			format, text, start, step := []string{"decimal", "lowerLetter", "decimal", "lowerLetter"}[i], "%"+strconv.Itoa(i+1)+[]string{".", ".", ")", ")"}[i], 1, 6.5
			if l.set[i] {
				format, text, start, step = l.format[i], l.text[i], l.start[i], l.step[i]
			}
			level(i, start, format, text, ink, float64(i)*6.5, step)
		}
		s.WriteString(`</w:abstractNum>`)
		nums.WriteString(fmt.Sprintf(`<w:num w:numId="%d"><w:abstractNumId w:val="%d"/></w:num>`, n+2, n+2))
	}
	return s.String() + nums.String() + "</w:numbering>"
}

// furniture menulis kepala atau kaki halaman. first berarti halaman pertama yang memakai garis warna di tepi atasnya.
func (d *wordDoc) furniture(part string, first bool) string {
	l, side, text := d.l, "atas", d.l.header
	if part == "footer" {
		side, text = "bawah", l.footer
	}
	number := ""
	if strings.Contains(l.number, side) && (d.s.last-d.s.cover > 1 || l.numText == "total") {
		all := "NUMPAGES"
		if d.s.cover > 0 || l.roman {
			all = "SECTIONPAGES"
		}
		halaman, dari := "Halaman ", " dari "
		if d.lang == "en-US" {
			halaman, dari = "Page ", " of "
		}
		number = field("PAGE", "1", "")
		switch l.numText {
		case "halaman":
			number = run(halaman, "") + number
		case "total":
			number = run(halaman, "") + number + run(dari, "") + field(all, d.s.label(d.s.last), "")
		}
	}
	full := l.w - l.margin[0] - l.margin[2]
	var cells [3]string
	at := 1
	if strings.Contains(l.number, "kiri") {
		at = 0
	} else if strings.Contains(l.number, "kanan") {
		at = 2
	}
	cells[at] = number
	if text != "" {
		free := 0
		if number != "" && at == 0 {
			free = 2
		}
		cells[free] = run(text, "")
	}
	p := wordPara{style: strings.ToUpper(part[:1]) + part[1:], tabs: []wordTab{{at: full / 2, kind: "center"}, {at: full, kind: "right"}}}
	switch {
	case cells[0] == "" && cells[2] == "":
		p.runs, p.align, p.tabs = cells[1], "C", nil
	case cells[0] == "" && cells[1] == "":
		p.runs, p.align, p.tabs = cells[2], "R", nil
	default:
		p.runs = cells[0]
		if cells[1] != "" || cells[2] != "" {
			p.runs += tabRun + cells[1]
		}
		if cells[2] != "" {
			p.runs += tabRun + cells[2]
		}
	}
	if part == "header" && text != "" {
		p.border = `<w:bottom w:val="single" w:sz="4" w:space="3" w:color="C8C8C8"/>`
	}
	bar := ""
	if part == "header" && d.section0().first {
		top := l.margin[1]*0.5 - 2
		if first {
			bar = d.xml(&wordPara{exact: 5, align: "L", shade: d.accent(), left: -l.margin[0], right: -l.margin[2]})
			top -= 5
		}
		p.before = math.Max(0, top)
	}
	tag := "hdr"
	if part == "footer" {
		tag = "ftr"
	}
	return xmlHead + "<w:" + tag + " " + wordSpaces + ">" + bar + d.xml(&p) + "</w:" + tag + ">"
}

// section0 mengembalikan sifat halaman pertama dokumen tanpa sampul.
func (d *wordDoc) section0() wordSection {
	return wordSection{first: d.l.look == "modern" && d.s.cover == 0}
}

// writeWord menghasilkan berkas Word beserta judulnya.
func writeWord(text string, art gallery) ([]byte, string, error) {
	text = clip(text, 60000)
	opts, body := splitLayout(text)
	l := readLayout(opts, body)
	body = guardTable(findMath(body))
	s, title, err := drawPDF(text, wordLead[l.font], art)
	if err != nil {
		return nil, "", err
	}
	s.toc, s.last = s.found, s.pdf.PageCount()
	d := &wordDoc{s: s, l: l, face: wordFonts[l.font], lang: "id-ID", top: true, inner: s.width(), before: map[string]float64{}}
	if own := ownFonts[strings.ToLower(strings.TrimSpace(opts["huruf"]))]; own != "" {
		d.face = own
	}
	if l.english {
		d.lang = "en-US"
	}
	var lines []string
	for _, t := range strings.Split(body, "\n") {
		lines = append(lines, strings.TrimRight(besideMath(t, wordText.Replace), " "))
	}
	d.compose(parseBlocks(lines), title)

	var out bytes.Buffer
	z := zip.NewWriter(&out)
	first := d.section0().first
	types, links := "", ""
	add := func(name, kind, data string) {
		if kind != "" {
			types += `<Override PartName="/` + name + `" ContentType="application/vnd.openxmlformats-` + kind + `+xml"/>`
		}
		if w, e := z.Create(name); e == nil {
			_, _ = w.Write([]byte(data))
		}
	}
	link := func(id, kind, target string) {
		links += `<Relationship Id="` + id + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/` + kind + `" Target="` + target + `"/>`
	}
	const word = "officedocument.wordprocessingml."
	add("word/document.xml", word+"document.main", xmlHead+`<w:document `+wordSpaces+`><w:body>`+d.render(d.out)+d.sectionXML(d.section)+`</w:body></w:document>`)
	add("word/styles.xml", word+"styles", d.styles())
	link("styles", "styles", "styles.xml")
	add("word/numbering.xml", word+"numbering", d.numbering())
	link("numbering", "numbering", "numbering.xml")
	add("word/settings.xml", word+"settings", xmlHead+`<w:settings `+wordSpaces+`><w:zoom w:percent="100"/><w:defaultTabStop w:val="720"/><w:characterSpacingControl w:val="doNotCompress"/>`+
		`<w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="15"/></w:compat><w:themeFontLang w:val="`+d.lang+`"/></w:settings>`)
	link("settings", "settings", "settings.xml")
	for _, part := range []string{"header", "footer"} {
		add("word/"+part+"1.xml", word+part, d.furniture(part, false))
		link(part, part, part+"1.xml")
		if first {
			add("word/"+part+"2.xml", word+part, d.furniture(part, true))
			link(part+"First", part, part+"2.xml")
		}
	}
	for i, key := range d.media {
		name := "media/gambar" + strconv.Itoa(i+1) + ".jpeg"
		add("word/"+name, "", string(art[key].data))
		link("media"+strconv.Itoa(i+1), "image", name)
	}
	const rels = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
	add("word/_rels/document.xml.rels", "", xmlHead+rels+links+`</Relationships>`)
	now := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	add("docProps/core.xml", "package.core-properties", xmlHead+`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><dc:title>`+
		escape(title)+`</dc:title><dc:creator>MhyAi</dc:creator><dcterms:created xsi:type="dcterms:W3CDTF">`+now+`</dcterms:created><dcterms:modified xsi:type="dcterms:W3CDTF">`+now+`</dcterms:modified></cp:coreProperties>`)
	add("_rels/.rels", "", xmlHead+rels+`<Relationship Id="doc" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>`+
		`<Relationship Id="core" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/></Relationships>`)
	add("[Content_Types].xml", "", xmlHead+`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="jpeg" ContentType="image/jpeg"/>`+types+`</Types>`)
	if err := z.Close(); err != nil {
		return nil, "", err
	}
	return out.Bytes(), title, nil
}

// compose menyusun sampul, daftar isi, dan isi dengan urutan yang sama seperti di PDF.
func (d *wordDoc) compose(blocks []docBlock, title string) {
	l := d.l
	covered, titled, chapters, first := d.s.cover > 0, false, 0, -1
	for i, b := range blocks {
		titled = titled || b.kind == "judul"
		if b.kind == "bab" {
			chapters++
			if first < 0 && reChapter.MatchString(bare(b.text)) {
				first = i
			}
		}
	}
	if chapters > 0 {
		d.base = 1
	}
	line := d.line()
	for i := 1; i <= 4; i++ {
		d.before["Heading"+strconv.Itoa(i)] = line * 0.6
		if i-d.base == 0 {
			d.before["Heading"+strconv.Itoa(i)] = line * 0.8
		}
	}
	var heads []entry
	for _, b := range blocks {
		if b.kind == "bab" || b.kind == "sub" {
			heads = append(heads, entry{text: bare(strings.ReplaceAll(b.text, "\n", " ")), level: b.level})
		}
	}
	d.section = wordSection{columns: l.columns, first: d.section0().first}
	if l.columns > 1 && titled && !covered {
		d.section.columns = 1
	}
	if covered {
		d.section = wordSection{cover: true, columns: 1}
		d.cover(title)
		d.endSection(wordSection{kind: "nextPage", start: 1, columns: l.columns})
	}
	early := l.roman && d.s.start > d.s.cover+1 && first >= 0
	if early {
		d.section.numbers, d.section.start = "lowerRoman", 1
	}
	contents := !l.toc
	split := covered || l.toc && chapters > 1
	for i, b := range blocks {
		if b.kind == "sampul" || b.kind == "judul" && covered || b.kind == "celah" && d.top {
			continue
		}
		if !contents && b.kind != "judul" && b.kind != "celah" && (first < 0 || i == first) {
			contents = true
			if first >= 0 && !d.top {
				d.fresh = true
			}
			d.contents(heads)
			if split {
				d.fresh = true
			}
		}
		if i == first && early {
			d.endSection(wordSection{kind: "nextPage", numbers: "decimal", start: 1, columns: l.columns})
		}
		if b.kind == "bab" && split && !d.top {
			d.fresh = true
		}
		d.block(b)
	}
	// Word meminta ada paragraf sesudah tabel terakhir.
	if k := len(d.out) - 1; k < 0 || d.out[k].p == nil {
		d.gap, d.fresh = 0, false
		d.spacer(0.4)
	}
}
