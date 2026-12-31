package engine

import (
	"fmt"
	"math"
	"strings"
)

// Rumus Word yang asli, jadi bisa diketuk dan diedit di Word.

func (d *wordDoc) mathProps(style, color string, size float64) string {
	p := strings.TrimSuffix(strings.TrimPrefix(d.props(strings.NewReplacer("B", "", "I", "", "U", "").Replace(style), color, size), "<w:rPr>"), "</w:rPr>")
	return `<w:rPr><w:rFonts w:ascii="Cambria Math" w:hAnsi="Cambria Math"/>` + p + `</w:rPr>`
}

func mathRun(text, font, props string) string {
	if text == "" {
		return ""
	}
	kind := `<m:sty m:val="` + map[string]string{"": "p", "I": "i", "B": "b"}[font] + `"/>`
	if font == "" && strings.Contains(text, " ") {
		kind = "<m:nor/>" // kata biasa di dalam rumus
	}
	return `<m:r><m:rPr>` + kind + `</m:rPr>` + props + `<m:t xml:space="preserve">` + escape(text) + `</m:t></m:r>`
}

func ommlRow(list []*mnode, props string) string {
	var out strings.Builder
	text, font := "", ""
	flush := func() {
		out.WriteString(mathRun(text, font, props))
		text = ""
	}
	for i := 0; i < len(list); i++ {
		n := list[i]
		if k := n.kindClass(); (k == 'L' || k == 'f') && (n.kind == mAtom || n.kind == mScript) {
			// Lambang besar dan fungsi memuat suku sesudahnya, karena Word menampilkan kotak kosong bila isinya tidak ada.
			if end := operand(list, i+1); end > i+1 {
				flush()
				body := ommlRow(list[i+1:end], props)
				if k == 'L' {
					out.WriteString(nary(n, body, props))
				} else {
					out.WriteString(`<m:func><m:fName>` + omml(n, props) + `</m:fName><m:e>` + body + `</m:e></m:func>`)
				}
				i = end - 1
				continue
			}
		}
		if n.kind == mAtom {
			t := n.text
			if n.font != font {
				flush()
				font = n.font
			}
			text += t
			continue
		}
		flush()
		out.WriteString(omml(n, props))
	}
	flush()
	return out.String()
}

// operand mencari akhir suku yang dimulai di posisi i.
func operand(list []*mnode, i int) int {
	for deep := 0; i < len(list); i++ {
		switch k := list[i].kindClass(); {
		case k == '(':
			deep++
		case k == ')':
			if deep--; deep < 0 {
				return i
			}
		case deep == 0 && (k == 'r' || k == 'p' || k == 'b' && spaced(list, i)):
			return i
		}
	}
	return i
}

func nary(n *mnode, body, props string) string {
	sign, under, over := n, (*mnode)(nil), (*mnode)(nil)
	if n.kind == mScript {
		sign, under, over = n.a, n.b, n.c
	}
	loc := "subSup"
	if sign.limits {
		loc = "undOvr"
	}
	hide := func(x *mnode, tag string) string {
		if x == nil {
			return `<m:` + tag + ` m:val="1"/>`
		}
		return ""
	}
	return `<m:nary><m:naryPr><m:chr m:val="` + escape(sign.text) + `"/><m:limLoc m:val="` + loc + `"/>` + hide(under, "subHide") + hide(over, "supHide") + `</m:naryPr>` +
		`<m:sub>` + omml(under, props) + `</m:sub><m:sup>` + omml(over, props) + `</m:sup><m:e>` + body + `</m:e></m:nary>`
}

func omml(n *mnode, props string) string {
	if n == nil {
		return ""
	}
	part := func(tag string, x *mnode) string {
		in := omml(x, props)
		if in == "" { // tanpa ini Word menampilkan kotak kosong
			in = mathRun("\u200b", "", props)
		}
		return "<m:" + tag + ">" + in + "</m:" + tag + ">"
	}
	switch n.kind {
	case mAtom:
		return mathRun(n.text, n.font, props)
	case mRow:
		return ommlRow(n.list, props)
	case mScript, mStack:
		if n.kind == mStack || n.a.kind == mAtom && n.a.limits {
			out := omml(n.a, props)
			if n.b != nil {
				out = `<m:limLow><m:e>` + out + `</m:e>` + part("lim", n.b) + `</m:limLow>`
			}
			if n.c != nil {
				out = `<m:limUpp><m:e>` + out + `</m:e>` + part("lim", n.c) + `</m:limUpp>`
			}
			return out
		}
		switch {
		case n.b != nil && n.c != nil:
			return `<m:sSubSup>` + part("e", n.a) + part("sub", n.b) + part("sup", n.c) + `</m:sSubSup>`
		case n.b != nil:
			return `<m:sSub>` + part("e", n.a) + part("sub", n.b) + `</m:sSub>`
		}
		return `<m:sSup>` + part("e", n.a) + part("sup", n.c) + `</m:sSup>`
	case mFrac:
		kind := ""
		if n.text != "" {
			kind = `<m:fPr><m:type m:val="noBar"/></m:fPr>`
		}
		return `<m:f>` + kind + part("num", n.a) + part("den", n.b) + `</m:f>`
	case mRoot:
		if n.b == nil {
			return `<m:rad><m:radPr><m:degHide m:val="1"/></m:radPr><m:deg/>` + part("e", n.a) + `</m:rad>`
		}
		return `<m:rad>` + part("deg", n.b) + part("e", n.a) + `</m:rad>`
	case mAccent:
		switch n.text {
		case "bar":
			return `<m:bar><m:barPr><m:pos m:val="top"/></m:barPr>` + part("e", n.a) + `</m:bar>`
		case "under":
			return `<m:bar><m:barPr><m:pos m:val="bot"/></m:barPr>` + part("e", n.a) + `</m:bar>`
		}
		mark := map[string]string{"hat": "\u0302", "tilde": "\u0303", "vec": "\u20d7", "dot": "\u0307", "ddot": "\u0308"}[n.text]
		return `<m:acc><m:accPr><m:chr m:val="` + mark + `"/></m:accPr>` + part("e", n.a) + `</m:acc>`
	case mFence:
		return `<m:d><m:dPr><m:begChr m:val="` + escape(n.open) + `"/><m:endChr m:val="` + escape(n.shut) + `"/></m:dPr>` + part("e", n.a) + `</m:d>`
	case mGrid:
		if len(n.rows) == 0 {
			return ""
		}
		if n.lines() || n.text == "cases" {
			var rows strings.Builder
			for _, r := range n.rows {
				line := &mnode{kind: mRow}
				for i, c := range r {
					if i > 0 && n.text == "cases" {
						line.list = append(line.list, &mnode{kind: mAtom, text: "\u2003", class: 's'})
					}
					line.list = append(line.list, c.list...)
				}
				rows.WriteString(part("e", line))
			}
			return `<m:eqArr>` + rows.String() + `</m:eqArr>`
		}
		cols := 1
		for _, r := range n.rows {
			cols = max(cols, len(r))
		}
		var rows strings.Builder
		for _, r := range n.rows {
			rows.WriteString("<m:mr>")
			for i := range cols {
				var c *mnode
				if i < len(r) {
					c = r[i]
				}
				rows.WriteString(part("e", c))
			}
			rows.WriteString("</m:mr>")
		}
		return fmt.Sprintf(`<m:m><m:mPr><m:mcs><m:mc><m:mcPr><m:count m:val="%d"/><m:mcJc m:val="center"/></m:mcPr></m:mc></m:mcs></m:mPr>`, cols) + rows.String() + `</m:m>`
	}
	return ""
}

func (d *wordDoc) equation(src string) {
	n := parseMath(src)
	if len(n.list) == 0 {
		return
	}
	em := d.l.size * pt
	d.gap = math.Max(d.gap, 0.5*em)
	props := d.mathProps("", "", 0)
	if n.tag == "" {
		d.add(wordPara{runs: "<m:oMathPara><m:oMath>" + omml(n, props) + "</m:oMath></m:oMathPara>", align: "C", mult: 1})
	} else {
		d.add(wordPara{runs: tabRun + "<m:oMath>" + omml(n, props) + "</m:oMath>" + tabRun + run("("+n.tag+")", ""), align: "L", mult: 1,
			tabs: []wordTab{{at: d.inner / 2, kind: "center"}, {at: d.inner, kind: "right"}}})
	}
	d.gap = 0.45 * em
}

func (d *wordDoc) code(t string) {
	lines, most := strings.Split(t, "\n"), 0
	for _, l := range lines {
		most = max(most, len([]rune(l)))
	}
	// Baris terpanjang harus muat supaya matriks dan kode tidak terlipat.
	size, usual := math.Max(6, math.Floor(2*(d.inner-1)/(float64(most)*0.6002*pt))/2), math.Min(9.5, d.l.size-1.5)
	if size >= usual {
		size = 0
	}
	props := d.props("", "", size)
	d.gap = math.Max(d.gap, 2)
	d.add(wordPara{style: "Kode", runs: run(t, props)})
	d.gap = 3
}
