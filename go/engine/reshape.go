package engine

import (
	"bytes"
	"context"
	"errors"
	"image"
	"math"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Mengubah jenis berkas yang sudah ada, misalnya Word kiriman teman menjadi PDF atau sebaliknya. Semuanya dikerjakan di
// HP tanpa AI, jadi isinya tidak berubah. AI baru dipakai bila tulisannya cuma ada di dalam gambar, misalnya hasil scan.

var (
	reSwap  = regexp.MustCompile(`(?i)\b(?:convert|konver(?:t|si)|ubah|ganti)(?:in|kan)?\b`)
	reSwaps = regexp.MustCompile(`(?i)\b(?:convert|konver(?:t|si)|ubah|ganti)(?:in|kan)?\b|\b(?:bentuk|format|jenis)(?:nya)?\b`)
)

// swapOnly menandai permintaan seperti "convert dokumen ini" yang tidak menyebut tujuannya.
func swapOnly(ask string) bool {
	if len(ask) > 80 || fileKind(ask) != "" || !reSwap.MatchString(ask) {
		return false
	}
	rest := reOnlyKind.ReplaceAllString(reSwaps.ReplaceAllString(ask, " "), " ")
	return strings.TrimSpace(reNoise.ReplaceAllString(rest, " ")) == ""
}

// wantsReshape mengenali permintaan ganti jenis berkas untuk lampiran m.
func wantsReshape(ask string, m media) bool {
	switch {
	case m.doc != nil:
		return onlyKind(ask) || swapOnly(ask)
	case m.image != nil:
		return onlyKind(ask)
	}
	return false
}

func sourceKind(name, mime string) string {
	switch kind := officeKind(name, mime); {
	case strings.HasPrefix(mime, "application/pdf") || strings.EqualFold(path.Ext(name), ".pdf"):
		return "pdf"
	case kind != "":
		return kind
	case strings.HasPrefix(mime, "text/") || textExts[strings.ToLower(path.Ext(name))]:
		return "teks"
	}
	return ""
}

func (b *bot) reshape(ctx context.Context, r *request) error {
	if done, err := b.convert(ctx, r, r.args); done {
		return err
	}
	m := r.source()
	ask := r.args
	kind := fileKind(ask)
	if kind == "" {
		kind = r.kind
	}
	switch {
	case m.image != nil && m.doc == nil:
		if kind == asWord {
			return b.makeDocument(ctx, r)
		}
		r.doing("ubah")
		data, err := b.download(ctx, m.image, m.image.GetFileLength())
		if err != nil {
			return err
		}
		out, n, err := buildPDF([][]byte{data})
		if err != nil {
			return err
		}
		if err := b.sendPDF(ctx, r, out, n); err != nil {
			return err
		}
		if kind == asBoth {
			r.kind, r.args = asWord, "jadikan word"
			return b.makeDocument(ctx, r)
		}
		return nil
	case m.doc == nil:
		if r.quoteText != "" || ask != "" && !onlyKind(ask) && !swapOnly(ask) {
			return b.makeDocument(ctx, r)
		}
		return b.reply(ctx, r, "Kirim atau balas berkasnya, lalu tulis maunya jadi apa, contoh\n!ubah jadi word\n!ubah jadi pdf")
	}
	name := m.doc.GetFileName()
	if name == "" {
		name = m.doc.GetTitle()
	}
	from := sourceKind(name, m.doc.GetMimetype())
	if from == "" || from == "lama" || from == "pptx" {
		return b.makeDocument(ctx, r) // alasannya dijelaskan di sana, dan slide disusun ulang oleh AI
	}
	same := map[string]string{"pdf": asPDF, "docx": asWord}[from]
	other := map[string]string{"pdf": asWord, "docx": asPDF}[from]
	if same != "" && (kind == "" || kind == asBoth || kind == same && reWordName.MatchString(ask) && rePDFName.MatchString(ask)) {
		kind = other
	}
	if kind == "" {
		kind = asPDF
	}
	if kind == same {
		return b.reply(ctx, r, "Berkas itu memang sudah "+kindName(same)+". Kalau mau dijadikan "+kindName(other)+", balas berkasnya dengan *jadikan "+other+"*.")
	}
	r.doing("ubah")
	data, err := b.download(ctx, m.doc, m.doc.GetFileLength())
	if err != nil {
		return err
	}
	title := strings.TrimSpace(strings.TrimSuffix(name, path.Ext(name)))
	if title == "" {
		title = "Dokumen"
	}
	title = strings.Map(func(c rune) rune {
		if c < ' ' || strings.ContainsRune(`/\:*?"<>|`, c) {
			return ' '
		}
		return c
	}, title)
	var out []byte
	pages := 0
	var lost map[string]int
	switch from {
	case "docx":
		out, pages, lost, err = docxToPDF(data)
	case "pdf":
		out, lost, err = b.pdfToWord(data)
	case "xlsx":
		text, cut, err := sheetPages(title, data)
		if err != nil {
			return err
		}
		if err := b.deliver(ctx, r, "jadikan "+kind, text); err != nil || !cut {
			return err
		}
		return b.reply(ctx, r, "Tabelnya panjang sekali, jadi baris-baris terakhirnya tidak ikut.")
	case "teks":
		r.art = b.newArt(r.key())
		return b.deliver(ctx, r, "jadikan "+kind, textPages(name, title, string(data)))
	}
	if err != nil {
		if errors.Is(err, errLocked) {
			return err
		}
		// Dibaca ulang oleh AI. Itu jalan satu-satunya untuk hasil scan.
		logs.add("Berkas dibaca AI, " + err.Error())
		if r.args == "" || !onlyKind(r.args) {
			r.args = "jadikan " + kind
		}
		r.kind = kind
		if err := b.makeDocument(ctx, r); err != nil {
			return err
		}
		if errors.Is(err, errScan) {
			return b.reply(ctx, r, "Berkas itu hasil scan, jadi tulisannya kubaca dengan AI. Cek lagi isinya ya, terutama angka dan nama.")
		}
		return nil
	}
	ext, mime := ".pdf", "application/pdf"
	if kind == asWord {
		ext, mime = ".docx", wordMime
	}
	if err := b.sendFile(ctx, r, out, pages, clip(title, 100)+ext, mime); err != nil {
		return err
	}
	b.remember(r.key(), r.info.PushName, "(mengirim berkas "+name+") jadikan "+kindName(kind), "Berkas \""+name+"\" sudah kuubah menjadi "+kindName(kind)+".")
	if note := lostNote(lost); note != "" {
		return b.reply(ctx, r, note)
	}
	return nil
}

// pdfToWord menyiapkan pemotret halaman untuk gambar di dalam PDF.
func (b *bot) pdfToWord(data []byte) ([]byte, map[string]int, error) {
	file, err := b.tempFile(data, ".pdf")
	if err != nil {
		return nil, nil, err
	}
	defer os.Remove(file)
	out, _, lost, err := pdfToWord(data, func(page int) (image.Image, error) {
		shot, err := b.host.PdfPage(file, page, 1700)
		if err != nil {
			logs.add("Halaman PDF tidak bisa dipotret, " + err.Error())
			return nil, err
		}
		img, _, err := image.Decode(bytes.NewReader(shot))
		return img, err
	})
	return out, lost, err
}

func lostNote(lost map[string]int) string {
	var list []string
	for _, k := range []struct{ key, text string }{
		{"gambar", "gambar yang formatnya tidak kukenal"}, {"grafik", "grafik"}, {"diagram", "diagram SmartArt"},
		{"huruf", "huruf yang tidak kupunya, misalnya Arab atau emoji"}, {"miring", "tulisan yang posisinya miring"}, {"latar", "gambar latar"},
	} {
		if lost[k.key] > 0 {
			list = append(list, k.text)
		}
	}
	if len(list) == 0 {
		return ""
	}
	return "Ada yang tidak bisa ikut dipindahkan, yaitu " + strings.Join(list, ", ") + "."
}

// Berkas teks dan Excel ditulis ulang sebagai dokumen biasa

func textPages(name, title, text string) string {
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "")
	}
	text = strings.TrimPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "\ufeff")
	switch ext := strings.ToLower(path.Ext(name)); ext {
	case ".md":
		return text
	case ".txt", ".log", "":
		return "---\ngaya: minimalis\n---\n" + text
	case ".csv":
		sep := ","
		if first, _, _ := strings.Cut(text, "\n"); strings.Count(first, ";") > strings.Count(first, ",") {
			sep = ";"
		}
		var rows [][]string
		for _, l := range strings.Split(strings.TrimSpace(text), "\n") {
			var row []string
			for _, c := range splitCSV(l, sep[0]) {
				row = append(row, strings.TrimSpace(c))
			}
			rows = append(rows, row)
		}
		out, _ := tablePages(title, []sheetData{{rows: rows}})
		return out
	}
	return "---\ngaya: minimalis\n---\n# " + plainMark(title) + "\n\n```" + strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".") + "\n" + strings.ReplaceAll(text, "```", "'''") + "\n```"
}

func splitCSV(l string, sep byte) []string {
	var out []string
	var now []byte
	in := false
	for i := 0; i < len(l); i++ {
		switch {
		case l[i] == '"' && in && i+1 < len(l) && l[i+1] == '"':
			now = append(now, '"')
			i++
		case l[i] == '"':
			in = !in
		case l[i] == sep && !in:
			out = append(out, string(now))
			now = now[:0]
		default:
			now = append(now, l[i])
		}
	}
	return append(out, string(now))
}

var markSafe = strings.NewReplacer("|", `\|`, "*", `\*`, "_", `\_`, "\n", " ", "$", `\$`)

func plainMark(s string) string { return markSafe.Replace(strings.TrimSpace(s)) }

type sheetData struct {
	name string
	rows [][]string
}

const sheetMost = 52000

// tablePages menulis lembar-lembar Excel sebagai tabel. Tabel yang lebar dibagi menurut kolomnya.
func tablePages(title string, sheets []sheetData) (string, bool) {
	wide, cut := 0, false
	for _, s := range sheets {
		for _, r := range s.rows {
			wide = max(wide, len(r))
		}
	}
	var b strings.Builder
	b.WriteString("---\ngaya: minimalis\n")
	if wide > 6 {
		b.WriteString("arah: mendatar\n")
	}
	b.WriteString("---\n# " + plainMark(title) + "\n\n")
	for _, s := range sheets {
		if len(sheets) > 1 && s.name != "" {
			b.WriteString("## " + plainMark(s.name) + "\n\n")
		}
		cols := 0
		for _, r := range s.rows {
			cols = max(cols, len(r))
		}
		const most = 10
		for from := 0; from < cols; from += most {
			to := min(cols, from+most)
			for i, r := range s.rows {
				if b.Len() > sheetMost {
					cut = true
					break
				}
				for c := from; c < to; c++ {
					v := ""
					if c < len(r) {
						v = plainMark(r[c])
					}
					b.WriteString("| " + v + " ")
				}
				b.WriteString("|\n")
				if i == 0 {
					b.WriteString(strings.Repeat("| --- ", to-from) + "|\n")
				}
			}
			b.WriteString("\n")
		}
	}
	return b.String(), cut
}

// sheetPages membaca isi berkas Excel beserta format angkanya.
func sheetPages(title string, data []byte) (string, bool, error) {
	f, err := openZip(data)
	if err != nil {
		return "", false, err
	}
	var shared []string
	for _, si := range f.part("xl/sharedStrings.xml").kid("sst").children() {
		shared = append(shared, richText(si))
	}
	styles := f.part("xl/styles.xml").kid("styleSheet")
	codes := map[int]string{3: "#,##0", 4: "#,##0.00", 9: "0%", 10: "0.00%", 14: "dd/mm/yyyy", 15: "d-mmm-yy", 16: "d-mmm", 17: "mmm-yy", 18: "h:mm", 19: "h:mm", 20: "h:mm", 21: "h:mm:ss", 22: "dd/mm/yyyy h:mm", 2: "0.00", 1: "0", 37: "#,##0", 38: "#,##0", 39: "#,##0.00", 40: "#,##0.00", 45: "h:mm:ss", 46: "h:mm:ss", 47: "h:mm:ss"}
	for _, n := range styles.kid("numFmts").children() {
		codes[int(n.num("numFmtId"))] = n.get("formatCode")
	}
	var formats []string
	for _, x := range styles.kid("cellXfs").children() {
		formats = append(formats, codes[int(x.num("numFmtId"))])
	}
	links := f.links("xl/workbook.xml")
	book := f.part("xl/workbook.xml").kid("workbook")
	old := book.kid("workbookPr").get("date1904")
	var sheets []sheetData
	for _, s := range book.kid("sheets").children() {
		if st := s.get("state"); st == "hidden" || st == "veryHidden" {
			continue
		}
		part := links[s.get("r:id")]
		if !strings.Contains(part, "worksheets/") {
			continue
		}
		one := sheetData{name: s.get("name")}
		used := map[int]bool{}
		for _, row := range f.part(part).at("worksheet", "sheetData").children() {
			var cells []string
			filled := false
			for _, c := range row.kids {
				col := 0
				for _, ch := range c.get("r") {
					if ch < 'A' || ch > 'Z' {
						break
					}
					col = col*26 + int(ch-'A') + 1
				}
				if col == 0 {
					col = len(cells) + 1
				}
				if col > 200 {
					break
				}
				for len(cells) < col {
					cells = append(cells, "")
				}
				v := c.kid("v").words()
				switch c.get("t") {
				case "s":
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 && n < len(shared) {
						v = shared[n]
					}
				case "inlineStr":
					v = richText(c.kid("is"))
				case "b":
					v = map[string]string{"1": "TRUE", "0": "FALSE"}[v]
				case "str", "e":
				default:
					code := ""
					if n := int(c.num("s")); n >= 0 && n < len(formats) {
						code = formats[n]
					}
					v = cellNumber(v, code, old == "1" || old == "true")
				}
				if cells[col-1] = strings.TrimSpace(v); v != "" {
					used[col-1], filled = true, true
				}
			}
			if filled {
				one.rows = append(one.rows, cells)
			}
			if len(one.rows) > 5000 {
				break
			}
		}
		if len(one.rows) == 0 {
			continue
		}
		// Kolom yang kosong semua dibuang.
		var keep []int
		for c := range used {
			keep = append(keep, c)
		}
		sort.Ints(keep)
		for i, r := range one.rows {
			tidy := make([]string, len(keep))
			for k, c := range keep {
				if c < len(r) {
					tidy[k] = r[c]
				}
			}
			one.rows[i] = tidy
		}
		sheets = append(sheets, one)
	}
	if len(sheets) == 0 {
		return "", false, userError("Tidak ada isi yang bisa dibaca di berkas itu.")
	}
	text, cut := tablePages(title, sheets)
	return text, cut, nil
}

var (
	reQuoted   = regexp.MustCompile(`"[^"]*"|\[[^\]]*\]|\\.`)
	reDateCode = regexp.MustCompile(`(?i)[yd]|mmm|h:|:s|\bm{1,2}\b.*[/-]`)
)

// cellNumber menulis angka Excel seperti yang terlihat di selnya.
func cellNumber(raw, code string, old bool) string {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return raw
	}
	first, _, _ := strings.Cut(code, ";")
	bare := reQuoted.ReplaceAllString(first, "")
	if bare != "" && !strings.ContainsAny(bare, "#0") && reDateCode.MatchString(bare) && v >= 0 && v < 2958466 {
		base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
		if old {
			base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
		}
		at := base.Add(time.Duration(math.Round(v*86400)) * time.Second)
		low := strings.ToLower(bare)
		day, clock := strings.ContainsAny(low, "yd"), strings.Contains(low, "h")
		switch {
		case day && clock:
			return at.Format("02/01/2006 15.04")
		case clock || strings.Contains(low, ":"):
			if strings.Contains(low, "s") {
				return at.Format("15.04.05")
			}
			return at.Format("15.04")
		case !strings.Contains(low, "d"):
			return at.Format("01/2006")
		}
		return at.Format("02/01/2006")
	}
	places := -1
	if i := strings.IndexByte(bare, '.'); i >= 0 {
		places = 0
		for _, c := range bare[i+1:] {
			if c != '0' && c != '#' {
				break
			}
			places++
		}
	} else if strings.ContainsAny(bare, "0#") {
		places = 0
	}
	percent := strings.Contains(bare, "%")
	if percent {
		v *= 100
	}
	s := ""
	if places < 0 {
		s = strconv.FormatFloat(v, 'f', -1, 64)
		if len(s) > 14 && strings.Contains(s, ".") {
			s = strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', 6, 64), "0"), ".")
		}
	} else {
		s = strconv.FormatFloat(v, 'f', places, 64)
	}
	whole, frac, _ := strings.Cut(s, ".")
	if strings.Contains(bare, ",") {
		neg := strings.HasPrefix(whole, "-")
		whole = strings.TrimPrefix(whole, "-")
		for i := len(whole) - 3; i > 0; i -= 3 {
			whole = whole[:i] + "." + whole[i:]
		}
		if neg {
			whole = "-" + whole
		}
	}
	if s = whole; frac != "" {
		s += "," + frac
	}
	if percent {
		s += "%"
	}
	if strings.Contains(first, "Rp") {
		s = "Rp" + strings.TrimLeftFunc(s, unicode.IsSpace)
	}
	return s
}
