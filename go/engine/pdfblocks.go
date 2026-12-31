package engine

import (
	_ "embed"
	"regexp"
	"strings"
	"unicode"
)

// Isi dokumen ditulis AI dengan Markdown sederhana ditambah blok ::: untuk sampul, tanda tangan, kotak,
// dan perataan. Di sini tulisannya dipilah menjadi potongan yang siap digambar.

//go:embed huruf/daftar.txt
var glyphList string

var glyphs = func() map[rune]bool {
	m := map[rune]bool{' ': true}
	for _, c := range glyphList {
		m[c] = true
	}
	return m
}()

var plainer = strings.NewReplacer("\u00a0", " ", "\u202f", " ", "\u2009", " ", "\u2011", "-", "\u2212", "-", "\t", "    ", "\u25e6", "\u2022", "\u2043", "-",
	"\u2713", "v", "\u2714", "v", "\u2705", "v", "\\*", "*", "\\_", "_", "\\#", "#", "&nbsp;", " ", "&amp;", "&", "&lt;", "<", "&gt;", ">")

// printable membuang karakter yang tidak ada di huruf PDF, misalnya emoji.
func printable(s string) string {
	return besideMath(s, func(s string) string {
		return strings.Map(func(c rune) rune {
			if glyphs[c] || mathGlyphs[c] || superDigit[c] != 0 {
				return c
			}
			return -1
		}, plainer.Replace(s))
	})
}

// onlyBody membuang simbol yang hanya ada di huruf rumus, untuk tulisan yang digambar langsung.
func onlyBody(s string) string {
	return strings.Map(func(c rune) rune {
		if glyphs[c] {
			return c
		}
		return -1
	}, mathWords(s))
}

type docBlock struct {
	kind   string // judul, bab, sub, teks, butir, nomor, centang, kutip, tabel, data, garis, halaman, ttd, kotak, sampul, rata, gambar, rumus, kode, celah
	text   string
	mark   string
	level  int
	align  string
	rows   [][]string
	aligns []string
	inner  []docBlock
	pics   []docPic
	done   bool
}

var (
	reHead     = regexp.MustCompile(`^(#{1,6})\s*(.+?)\s*#*$`)
	reDot      = regexp.MustCompile(`^(\s*)[-*+•▪●]\s+(.*)$`)
	reTick     = regexp.MustCompile(`^\[([ xXv])\]\s*(.*)$`)
	reCount    = regexp.MustCompile(`^(\s*)(\(?(?:\d{1,3}|[a-zA-Z])[.)])\s+(\S.*)$`)
	reRule     = regexp.MustCompile(`^\s*(?:-{3,}|\*{3,}|_{3,}|={3,})\s*$`)
	reSplit    = regexp.MustCompile(`^\s*:?-{2,}:?\s*$|^\s*:?-:?\s*$`)
	reBreak    = regexp.MustCompile(`(?i)^\s*(?:\\?(?:halaman|pagebreak|newpage)|:::\s*halaman(?:\s*baru)?|<!--\s*pagebreak\s*-->|\[halaman baru\])\s*(?::::)?\s*$`)
	reOpen     = regexp.MustCompile(`^\s*:{3,}\s*([\p{L} ]+?)\s*$`)
	reMathLine = regexp.MustCompile(`^\$\$(.+?)\$\$[.,;]?$`)
	reClose    = regexp.MustCompile(`^\s*:{3,}\s*$`)
	reField    = regexp.MustCompile(`^(?:\*\*)?(\p{L}[\p{L}\d /.,()-]{0,30}?)(?:\*\*)?\s*:(?:\*\*)?(?:\s+(.*))?$`)
	reBR       = regexp.MustCompile(`(?i)<br\s*/?>`)
	reChapter  = regexp.MustCompile(`(?i)^(?:bab\s+[ivxlc\d]+\b|pendahuluan\b)`)
)

func cellsOf(t string) []string {
	t = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(t), "|"), "|")
	out := strings.Split(strings.ReplaceAll(t, "\\|", "\x00"), "|")
	for i := range out {
		out[i] = strings.TrimSpace(strings.ReplaceAll(out[i], "\x00", "|"))
	}
	return out
}

func parseBlocks(lines []string) []docBlock {
	var out []docBlock
	titled := false
	var depth []int // lebar menjorok tiap tingkat daftar yang sedang dibuka
	level := func(space string) int {
		n := len(space)
		for len(depth) > 0 && depth[len(depth)-1] > n {
			depth = depth[:len(depth)-1]
		}
		if len(depth) == 0 || depth[len(depth)-1] < n {
			depth = append(depth, n)
		}
		return min(len(depth)-1, 3)
	}
	for i := 0; i < len(lines); i++ {
		raw := strings.TrimRight(lines[i], " ")
		t := strings.TrimSpace(raw)
		if t == "" {
			if len(out) > 0 && out[len(out)-1].kind != "celah" {
				out = append(out, docBlock{kind: "celah"})
			}
			continue
		}
		if reBreak.MatchString(t) {
			out = append(out, docBlock{kind: "halaman"})
			continue
		}
		if !strings.HasPrefix(t, "|") {
			if rest, pics := takePics(raw); len(pics) > 0 {
				// Tulisan di baris yang sama didahulukan, lalu gambarnya.
				if strings.TrimSpace(rest) != "" {
					out = append(out, parseBlocks([]string{rest})...)
				}
				out, depth = append(out, docBlock{kind: "gambar", pics: pics}), nil
				continue
			}
		}
		if m := reOpen.FindStringSubmatch(t); m != nil {
			var inner []string
			for i++; i < len(lines) && !reClose.MatchString(lines[i]); i++ {
				// Pagar baru tanpa penutup sebelumnya berarti AI lupa menutupnya.
				if reOpen.MatchString(lines[i]) {
					i--
					break
				}
				inner = append(inner, strings.TrimRight(lines[i], " "))
			}
			for len(inner) > 0 && strings.TrimSpace(inner[0]) == "" {
				inner = inner[1:]
			}
			for len(inner) > 0 && strings.TrimSpace(inner[len(inner)-1]) == "" {
				inner = inner[:len(inner)-1]
			}
			kind := strings.ToLower(m[1])
			// Gambar di dalam kotak atau blok perataan dipasang sesudahnya. Di sampul tempatnya sudah pasti.
			var pics []docPic
			if !strings.HasPrefix(kind, "sampul") && !strings.HasPrefix(kind, "cover") {
				var rest []string
				for _, l := range inner {
					left, p := takePics(l)
					if pics = append(pics, p...); len(p) == 0 || strings.TrimSpace(left) != "" {
						rest = append(rest, left)
					}
				}
				inner = rest
			}
			if len(pics) > 0 && strings.TrimSpace(strings.Join(inner, "")) == "" {
				out, depth = append(out, docBlock{kind: "gambar", pics: pics}), nil
				continue
			}
			b := docBlock{text: strings.Join(inner, "\n")}
			switch {
			case len(inner) == 0:
				continue
			case strings.HasPrefix(kind, "sampul"), strings.HasPrefix(kind, "cover"):
				b.kind = "sampul"
			case strings.HasPrefix(kind, "ttd"), strings.HasPrefix(kind, "tanda tangan"):
				b.kind = "ttd"
			case strings.HasPrefix(kind, "kotak"), strings.HasPrefix(kind, "catatan"):
				b.kind, b.inner = "kotak", parseBlocks(inner)
			case strings.HasPrefix(kind, "tengah"):
				b.kind, b.align = "rata", "C"
			case strings.HasPrefix(kind, "kanan"):
				b.kind, b.align = "rata", "R"
			default:
				b.kind = ""
				out = append(out, parseBlocks(inner)...)
			}
			if b.kind != "" {
				out = append(out, b)
			}
			if len(pics) > 0 {
				out = append(out, docBlock{kind: "gambar", pics: pics})
			}
			depth = nil
			continue
		}
		if strings.HasPrefix(t, "```") {
			end := i + 1
			for end < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[end]), "```") {
				end++
			}
			if body := strings.Join(lines[i+1:min(end, len(lines))], "\n"); end < len(lines) && strings.TrimSpace(body) != "" && codeName(strings.Trim(strings.Fields(t + " x")[0], "`"), body) != "" {
				out, depth = append(out, docBlock{kind: "kode", text: strings.Trim(body, "\n")}), nil
				i = end
			}
			continue
		}
		if reClose.MatchString(t) {
			continue
		}
		if m := reMathLine.FindStringSubmatch(t); m != nil {
			out, depth = append(out, docBlock{kind: "rumus", text: m[1]}), nil
			continue
		}
		if m := reHead.FindStringSubmatch(t); m != nil {
			depth = nil
			text := strings.Trim(m[2], "* ")
			switch n := len(m[1]); {
			case n == 1 && !titled:
				titled = true
				out = append(out, docBlock{kind: "judul", text: text})
			case n == 1:
				// "# BAB I" lalu "# PENDAHULUAN" adalah satu judul bab.
				k := len(out) - 1
				for k >= 0 && out[k].kind == "celah" {
					k--
				}
				if k >= 0 && out[k].kind == "bab" && !strings.Contains(out[k].text, "\n") {
					out = append(out[:k], docBlock{kind: "bab", text: out[k].text + "\n" + text})
				} else {
					out = append(out, docBlock{kind: "bab", text: text})
				}
			default:
				out = append(out, docBlock{kind: "sub", level: min(n-1, 3), text: text})
			}
			continue
		}
		if strings.HasPrefix(t, "|") && strings.Count(t, "|") > 1 {
			b := docBlock{kind: "tabel"}
			var pics []docPic
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
				// Gambar di dalam sel dipasang sesudah tabelnya, di selnya tinggal keterangannya.
				_, found := takePics(lines[i])
				pics = append(pics, found...)
				cells, line := cellsOf(rePic.ReplaceAllString(lines[i], "$1")), true
				for _, c := range cells {
					line = line && reSplit.MatchString(c)
				}
				if !line {
					b.rows = append(b.rows, cells[:min(len(cells), 12)])
					continue
				}
				if b.aligns == nil {
					for _, c := range cells {
						left, right := strings.HasPrefix(c, ":"), strings.HasSuffix(c, ":")
						switch {
						case left && right:
							b.aligns = append(b.aligns, "C")
						case right:
							b.aligns = append(b.aligns, "R")
						case left:
							b.aligns = append(b.aligns, "L")
						default:
							b.aligns = append(b.aligns, "")
						}
					}
				}
			}
			i--
			if len(b.rows) > 0 {
				out, depth = append(out, b), nil
			}
			if len(pics) > 0 {
				out = append(out, docBlock{kind: "gambar", pics: pics})
			}
			continue
		}
		if reRule.MatchString(t) {
			out, depth = append(out, docBlock{kind: "garis"}), nil
			continue
		}
		if strings.HasPrefix(t, ">") {
			out = append(out, docBlock{kind: "kutip", text: strings.TrimSpace(strings.TrimLeft(t, "> "))})
			continue
		}
		if m := reDot.FindStringSubmatch(raw); m != nil {
			b := docBlock{kind: "butir", level: level(m[1]), text: m[2]}
			if c := reTick.FindStringSubmatch(m[2]); c != nil {
				b.kind, b.text, b.done = "centang", c[2], c[1] != " "
			}
			out = append(out, b)
			continue
		}
		if m := reCount.FindStringSubmatch(raw); m != nil {
			out = append(out, docBlock{kind: "nomor", level: level(m[1]), mark: m[2], text: m[3]})
			continue
		}
		// Baris menjorok sesudah butir adalah lanjutan butir itu.
		if len(raw)-len(strings.TrimLeft(raw, " ")) >= 2 && len(depth) > 0 {
			out = append(out, docBlock{kind: "lanjut", level: len(depth) - 1, text: t})
			continue
		}
		depth = nil
		// Baris "Nama : isi" yang berurutan disejajarkan titik duanya.
		if rows, n := fields(lines[i:]); n > 1 {
			out = append(out, docBlock{kind: "data", rows: rows})
			i += n - 1
			continue
		}
		for _, part := range reBR.Split(t, -1) {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, docBlock{kind: "teks", text: part})
			}
		}
	}
	return out
}

func fields(lines []string) ([][]string, int) {
	var rows [][]string
	filled := false
	for _, l := range lines {
		m := reField.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil || len(strings.Fields(m[1])) > 4 {
			break
		}
		filled = filled || strings.TrimSpace(m[2]) != ""
		rows = append(rows, []string{m[1], strings.TrimSpace(m[2])})
	}
	if !filled {
		return nil, 0
	}
	return rows, len(rows)
}

// Tulisan tebal, miring, dan bergaris bawah di dalam kalimat.

type piece struct {
	text  string
	style string // gabungan B, I, dan U
	math  *mnode // terisi bila potongannya rumus
}

var inlineMarks = []struct {
	re    *regexp.Regexp
	style string
	tight bool // hanya sah bila tidak menempel pada huruf lain
}{
	{regexp.MustCompile(`\*\*\*([^\s*](?:[^*]*[^\s*])?)\*\*\*`), "BI", false},
	{regexp.MustCompile(`\*\*([^\s*](?:.*?[^\s*])?)\*\*`), "B", false},
	{regexp.MustCompile(`__([^\s_](?:.*?[^\s_])?)__`), "B", true},
	{regexp.MustCompile(`\*([^\s*](?:[^*]*[^\s*])?)\*`), "I", true},
	{regexp.MustCompile(`_([^\s_](?:[^_]*[^\s_])?)_`), "I", true},
	{regexp.MustCompile("`([^`]+)`"), "", false},
	{regexp.MustCompile(`(?i)<u>(.*?)</u>`), "U", false},
	{regexp.MustCompile(`\[([^\]\n]+)\]\(https?://[^)\s]+\)`), "", false},
}

// inline memilah tulisan menurut gayanya. Rumusnya disisihkan dulu supaya bintang dan garis bawahnya tidak dikira gaya.
func inline(s, style string) []piece {
	spans := mathSpans(s)
	if !strings.Contains(s, "$") || len(spans) == 0 {
		return marks(s, style)
	}
	const hole = '\ue000'
	var text strings.Builder
	var nodes []*mnode
	at := 0
	for _, m := range spans {
		text.WriteString(s[at:m[0]])
		text.WriteRune(hole + rune(len(nodes)))
		nodes = append(nodes, parseMath(s[m[2]:m[3]]))
		at = m[1]
	}
	text.WriteString(s[at:])
	var out []piece
	for _, p := range marks(text.String(), style) {
		from := 0
		for i, c := range p.text {
			if n := int(c - hole); n >= 0 && n < len(nodes) {
				if i > from {
					out = append(out, piece{text: p.text[from:i], style: p.style})
				}
				out = append(out, piece{text: nodes[n].plain(), style: p.style, math: nodes[n]})
				from = i + len(string(c))
			}
		}
		if from < len(p.text) {
			out = append(out, piece{text: p.text[from:], style: p.style})
		}
	}
	return out
}

func marks(s, style string) []piece {
	at, end, from, to, add := len(s), 0, 0, 0, ""
	for _, m := range inlineMarks {
		for off := 0; off < len(s); {
			loc := m.re.FindStringSubmatchIndex(s[off:])
			if loc == nil {
				break
			}
			a, z := off+loc[0], off+loc[1]
			if m.tight && (a > 0 && wordy(lastRune(s[:a])) || z < len(s) && wordy(firstRune(s[z:]))) {
				off = a + 1
				continue
			}
			if a < at {
				at, end, from, to, add = a, z, off+loc[2], off+loc[3], m.style
			}
			break
		}
	}
	if at == len(s) {
		if s == "" {
			return nil
		}
		return []piece{{text: s, style: style}}
	}
	var out []piece
	if at > 0 {
		out = append(out, piece{text: s[:at], style: style})
	}
	inside := style
	for _, c := range add {
		if !strings.ContainsRune(inside, c) {
			inside += string(c)
		}
	}
	out = append(out, marks(s[from:to], inside)...)
	return append(out, marks(s[end:], style)...)
}

func wordy(c rune) bool { return c == '_' || unicode.IsLetter(c) || unicode.IsDigit(c) }

func lastRune(s string) rune {
	r := []rune(s)
	return r[len(r)-1]
}

func firstRune(s string) rune {
	for _, c := range s {
		return c
	}
	return 0
}

// bare mengembalikan tulisan tanpa tanda tebal dan miring.
func bare(s string) string {
	var out strings.Builder
	for _, p := range inline(s, "") {
		out.WriteString(p.text)
	}
	return strings.TrimSpace(out.String())
}
