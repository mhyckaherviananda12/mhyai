package engine

import (
	"math"
	"strconv"
	"strings"
)

// Menggambar rumus di PDF. Setiap bagian menjadi kotak yang tahu lebar serta tinggi di atas dan di bawah garis dasarnya.

type mbox struct {
	w, up, down float64
	draw        func(x, y float64)
}

var mathScale = [...]float64{1, 1, 0.72, 0.58}

const mathAxis = 0.25 // tinggi garis pecahan di atas garis dasar

func (s *sheet) mathFont(font string, size float64) {
	s.pdf.SetFont("rumus", font, size)
}

func (s *sheet) mathWide(text, font string, size float64) float64 {
	key := "rumus" + font + "|" + strconv.FormatFloat(size, 'f', 2, 64) + "|" + text
	if w, ok := s.lines[key]; ok {
		return w
	}
	s.mathFont(font, size)
	w := s.pdf.GetStringWidth(text)
	s.lines[key] = w
	return w
}

// glyphRun adalah tulisan dengan satu jenis huruf. Kata biasa di dalam rumus memakai huruf dokumennya.
func (s *sheet) glyphRun(text, font string, size float64) mbox {
	em := size * pt
	type part struct {
		text, font string
		body       bool
		w          float64
	}
	var parts []part
	box := mbox{}
	words := font != "I" && len([]rune(text)) > 1 && strings.IndexFunc(text, func(c rune) bool { return c >= 'a' && c <= 'z' }) >= 0
	for _, c := range text {
		p := part{text: string(c), font: font}
		if p.body = glyphs[c] && (words || !mathGlyphs[c] && c > '~'); !p.body {
			if c > '~' && !mathGlyphs[c] {
				continue
			}
			if p.font == "I" && !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 'Α' && c <= 'ω') || p.font == "B" && c > 'ω' {
				p.font = ""
			}
		}
		up, down := 0.68, 0.01
		if strings.ContainsRune("acemnorsuvwxzαγεηικμνοπρστυχω", c) {
			up = 0.46
		}
		if strings.ContainsRune("gjpqyfQβγζημξρςφχψ(),;[]{}|‖", c) {
			down = 0.21
		}
		box.up, box.down = math.Max(box.up, up*em), math.Max(box.down, down*em)
		if k := len(parts); k > 0 && parts[k-1].body == p.body && parts[k-1].font == p.font {
			parts[k-1].text += p.text
		} else {
			parts = append(parts, p)
		}
	}
	for i := range parts {
		p := &parts[i]
		if p.body {
			p.w = s.measure(p.text, p.font, size)
		} else {
			p.w = s.mathWide(p.text, p.font, size)
		}
		box.w += p.w
	}
	box.draw = func(x, y float64) {
		for _, p := range parts {
			if p.body {
				s.pdf.SetFont("isi", p.font, size)
			} else {
				s.mathFont(p.font, size)
			}
			s.pdf.Text(x, y, p.text)
			x += p.w
		}
	}
	return box
}

func (s *sheet) ink(width float64) {
	r, g, b := s.pdf.GetTextColor()
	s.pdf.SetDrawColor(r, g, b)
	s.pdf.SetFillColor(r, g, b)
	s.pdf.SetLineWidth(width)
}

// mathBox menyusun satu bagian rumus. st 0 berdiri sendiri, 1 di dalam kalimat, 2 dan 3 untuk pangkat dan indeks.
func (s *sheet) mathBox(n *mnode, size float64, st int) mbox {
	if n == nil {
		return mbox{draw: func(_, _ float64) {}}
	}
	st = min(st, 3)
	real := size * mathScale[st]
	em := real * pt
	small := min(st+1, 3)
	if st == 0 {
		small = 2
	}
	switch n.kind {
	case mAtom:
		switch {
		case n.class == 's':
			return mbox{w: em * 0.25 * float64(max(1, len([]rune(n.text)))), draw: func(_, _ float64) {}}
		case n.class == 'L':
			k := 1.0
			if st == 0 {
				k = 1.4
			}
			b, half := s.glyphRun(n.text, "", real*k), 0.511
			if !n.limits {
				half = 0.572
			}
			drop := (0.252*k - mathAxis) * em
			b.up, b.down = (half*k+mathAxis)*em, (half*k-mathAxis)*em
			draw := b.draw
			b.draw = func(x, y float64) { draw(x, y+drop) }
			return b
		}
		return s.glyphRun(n.text, n.font, real)
	case mRow:
		return s.mathRow(n.list, size, st)
	case mScript, mStack:
		return s.mathScripts(n, size, st, small)
	case mFrac:
		in := st + 1
		num, den := s.mathBox(n.a, size, in), s.mathBox(n.b, size, in)
		gap, thick, side := 0.08*em, 0.045*em, 0.1*em
		if st == 0 {
			gap = 0.16 * em
		}
		w := math.Max(num.w, den.w) + 2*side
		over, under := mathAxis*em+thick/2+gap+num.down, thick/2+gap+den.up-mathAxis*em
		return mbox{w: w + 2*side, up: over + num.up, down: under + den.down, draw: func(x, y float64) {
			x += side
			num.draw(x+(w-num.w)/2, y-over)
			den.draw(x+(w-den.w)/2, y+under)
			if n.text == "" {
				s.ink(thick)
				s.pdf.Line(x, y-mathAxis*em, x+w, y-mathAxis*em)
			}
		}}
	case mRoot:
		in := s.mathBox(n.a, size, st)
		var index mbox
		if n.b != nil {
			index = s.mathBox(n.b, size, 3)
		}
		in.up, in.down = math.Max(in.up, 0.5*em), math.Max(in.down, 0.05*em)
		lead, sign, thick := math.Max(0, index.w-0.25*em), 0.55*em, 0.045*em
		top, low := in.up+0.13*em, in.down+0.04*em
		return mbox{w: lead + sign + in.w + 0.12*em, up: top + thick, down: low, draw: func(x, y float64) {
			if n.b != nil {
				index.draw(x, y-0.35*em-index.down)
			}
			x += lead
			s.ink(thick)
			mid := y + low - math.Min(top+low, 1.1*em)*0.45
			s.pdf.Line(x+0.02*em, mid+0.05*em, x+0.13*em, mid)
			s.ink(thick * 1.8)
			s.pdf.Line(x+0.13*em, mid, x+0.29*em, y+low)
			s.ink(thick)
			s.pdf.Line(x+0.29*em, y+low, x+0.5*em, y-top)
			s.pdf.Line(x+0.5*em, y-top, x+sign+in.w+0.06*em, y-top)
			in.draw(x+sign, y)
		}}
	case mAccent:
		return s.mathAccent(n, size, st, em)
	case mFence:
		return s.mathFence(n, size, st, em)
	case mGrid:
		return s.mathGrid(n, size, st, em)
	}
	return mbox{draw: func(_, _ float64) {}}
}

func (s *sheet) mathRow(list []*mnode, size float64, st int) mbox {
	em := size * mathScale[min(st, 3)] * pt
	type piece struct {
		x float64
		b mbox
	}
	var parts []piece
	out := mbox{}
	for i, n := range list {
		b := s.mathBox(n, size, st)
		before, after := 0.0, 0.0
		k := n.kindClass()
		wide := 1.0
		if st >= 2 {
			wide = 0.3
		}
		last := i == len(list)-1
		switch {
		case (k == 'b' || k == 'r') && (n.apart || spaced(list, i)):
			before = 0.2 * em * wide
			if k == 'r' {
				before = 0.26 * em * wide
			}
			if after = before; i == 0 {
				before = 0
			}
		case k == 'p' && !last:
			after = 0.17 * em * wide
		case k == 'L' && !last:
			after = 0.14 * em
		case k == 'f':
			if i > 0 && strings.IndexByte("o)", list[i-1].kindClass()) >= 0 {
				before = 0.15 * em
			}
			if !last && list[i+1].kind != mFence && list[i+1].kindClass() != '(' {
				after = 0.2 * em
			}
		}
		out.w += before
		parts = append(parts, piece{out.w, b})
		out.w += b.w + after
		out.up, out.down = math.Max(out.up, b.up), math.Max(out.down, b.down)
	}
	out.draw = func(x, y float64) {
		for _, p := range parts {
			p.b.draw(x+p.x, y)
		}
	}
	return out
}

func (s *sheet) mathScripts(n *mnode, size float64, st, small int) mbox {
	base := s.mathBox(n.a, size, st)
	em := size * mathScale[min(st, 3)] * pt
	sub, sup := s.mathBox(n.b, size, small), s.mathBox(n.c, size, small)
	if n.kind == mStack || st == 0 && n.a.kind == mAtom && n.a.limits {
		gap := 0.12 * em
		w := math.Max(base.w, math.Max(sub.w, sup.w))
		out := mbox{w: w, up: base.up, down: base.down}
		over, under := base.up+gap+sup.down, base.down+gap+sub.up
		if n.c != nil {
			out.up = over + sup.up
		}
		if n.b != nil {
			out.down = under + sub.down
		}
		out.draw = func(x, y float64) {
			base.draw(x+(w-base.w)/2, y)
			sup.draw(x+(w-sup.w)/2, y-over)
			sub.draw(x+(w-sub.w)/2, y+under)
		}
		return out
	}
	rise := math.Max(0.36*em, base.up-0.3*em)
	drop := math.Max(0.16*em, base.down+0.04*em)
	if n.c != nil && n.b != nil {
		drop = math.Max(drop, 0.22*em)
		if near := (rise - sup.down) - (sub.up - drop); near < 0.1*em {
			drop += 0.1*em - near
		}
	}
	lean, back := 0.03*em, 0.0
	if n.a.kind == mAtom && n.a.font == "I" && strings.ContainsAny(n.a.text, "fFTVWYPKHNMUXEBCDJ") {
		lean = 0.1 * em
	}
	if n.a.kind == mAtom && n.a.class == 'L' && !n.a.limits { // indeks integral merapat ke kaki lambangnya
		back, lean = 0.28*em, 0.08*em
	}
	out := mbox{w: base.w + math.Max(sup.w+lean, sub.w-back) + 0.04*em, up: base.up, down: base.down}
	if n.c != nil {
		out.up = math.Max(out.up, rise+sup.up)
	}
	if n.b != nil {
		out.down = math.Max(out.down, drop+sub.down)
	}
	out.draw = func(x, y float64) {
		base.draw(x, y)
		sup.draw(x+base.w+lean, y-rise)
		sub.draw(x+base.w+0.02*em-back, y+drop)
	}
	return out
}

func (s *sheet) mathAccent(n *mnode, size float64, st int, em float64) mbox {
	in := s.mathBox(n.a, size, st)
	out, thick := in, 0.045*em
	mid := in.w / 2
	if n.a.kind == mAtom && n.a.font == "I" {
		mid += 0.05 * em
	}
	top := in.up + 0.1*em
	if n.text == "under" {
		out.down = in.down + 0.14*em
	} else {
		out.up = top + 0.16*em
	}
	half := math.Min(in.w*0.4, 0.22*em)
	if in.w > 0.9*em {
		half = in.w * 0.46
	}
	out.draw = func(x, y float64) {
		in.draw(x, y)
		s.ink(thick)
		c, t := x+mid, y-top
		switch n.text {
		case "bar":
			s.pdf.Line(c-half*1.1, t, c+half*1.1, t)
		case "under":
			s.pdf.Line(x, y+in.down+0.08*em, x+in.w, y+in.down+0.08*em)
		case "hat":
			s.pdf.Line(c-half, t, c, t-0.13*em)
			s.pdf.Line(c, t-0.13*em, c+half, t)
		case "tilde":
			s.pdf.CurveBezierCubic(c-half, t, c-half*0.3, t-0.2*em, c+half*0.3, t+0.1*em, c+half, t-0.08*em, "D")
		case "vec":
			s.pdf.Line(c-half*1.1, t-0.04*em, c+half*1.1, t-0.04*em)
			s.pdf.Line(c+half*1.1-0.1*em, t-0.1*em, c+half*1.1, t-0.04*em)
			s.pdf.Line(c+half*1.1-0.1*em, t+0.02*em, c+half*1.1, t-0.04*em)
		case "dot":
			s.pdf.Circle(c, t-0.02*em, 0.055*em, "F")
		case "ddot":
			s.pdf.Circle(c-0.11*em, t-0.02*em, 0.055*em, "F")
			s.pdf.Circle(c+0.11*em, t-0.02*em, 0.055*em, "F")
		}
	}
	return out
}

func (s *sheet) mathFence(n *mnode, size float64, st int, em float64) mbox {
	in := s.mathBox(n.a, size, st)
	half := math.Max(in.up-mathAxis*em, in.down+mathAxis*em)
	low := half <= 0.55*em
	if low && n.a.kind != mGrid {
		half = 0.45 * em
	} else {
		half += 0.05 * em
	}
	side := func(sign string, right bool) mbox {
		if sign == "" {
			if right {
				return mbox{w: 0.05 * em, draw: func(_, _ float64) {}}
			}
			return mbox{draw: func(_, _ float64) {}}
		}
		if low && n.a.kind != mGrid || !strings.Contains("()[]{}|‖⟨⟩⌊⌋⌈⌉", sign) {
			return s.glyphRun(sign, "", size*mathScale[st])
		}
		w := 0.34 * em
		if sign == "|" {
			w = 0.24 * em
		} else if sign == "{" || sign == "}" {
			w = 0.46 * em
		}
		return mbox{w: w, draw: func(x, y float64) {
			s.ink(0.055 * em)
			t, b := y-mathAxis*em-half, y-mathAxis*em+half
			// Bentuknya digambar menghadap kanan, lalu dicerminkan untuk penutup.
			a, z := x+w-0.05*em, x+0.09*em
			if strings.Contains(")]}⟩⌋⌉", sign) {
				a, z = x+0.05*em, x+w-0.09*em
			}
			c := (t + b) / 2
			switch sign {
			case "(", ")":
				bend := math.Min(half*0.55, 0.9*em)
				s.pdf.CurveBezierCubic(a, t, z, t+bend, z, b-bend, a, b, "D")
			case "[", "]", "⌊", "⌋", "⌈", "⌉":
				s.pdf.Line(z, t, z, b)
				if !strings.Contains("⌊⌋", sign) {
					s.pdf.Line(z, t, a, t)
				}
				if !strings.Contains("⌈⌉", sign) {
					s.pdf.Line(z, b, a, b)
				}
			case "{", "}":
				m := (a + z) / 2
				r := math.Min(half*0.4, 0.3*em)
				s.pdf.CurveBezierCubic(a, t, m, t, m, t, m, t+r, "D")
				s.pdf.Line(m, t+r, m, c-r)
				s.pdf.CurveBezierCubic(m, c-r, m, c, m, c, z, c, "D")
				s.pdf.CurveBezierCubic(z, c, m, c, m, c, m, c+r, "D")
				s.pdf.Line(m, c+r, m, b-r)
				s.pdf.CurveBezierCubic(m, b-r, m, b, m, b, a, b, "D")
			case "⟨", "⟩":
				s.pdf.Line(a, t, z, c)
				s.pdf.Line(z, c, a, b)
			case "‖":
				s.pdf.Line(x+0.1*em, t, x+0.1*em, b)
				s.pdf.Line(x+0.24*em, t, x+0.24*em, b)
			default:
				s.pdf.Line(x+w/2, t, x+w/2, b)
			}
		}}
	}
	l, r := side(n.open, false), side(n.shut, true)
	return mbox{w: l.w + in.w + r.w, up: math.Max(in.up, half+mathAxis*em), down: math.Max(in.down, half-mathAxis*em), draw: func(x, y float64) {
		l.draw(x, y)
		in.draw(x+l.w, y)
		r.draw(x+l.w+in.w, y)
	}}
}

func (s *sheet) mathGrid(n *mnode, size float64, st int, em float64) mbox {
	lines := n.lines()
	in := max(st, 1)
	if lines {
		in = st
	}
	cols := 0
	for _, r := range n.rows {
		cols = max(cols, len(r))
	}
	wide := make([]float64, cols)
	boxes := make([][]mbox, len(n.rows))
	ups, downs := make([]float64, len(n.rows)), make([]float64, len(n.rows))
	for i, r := range n.rows {
		ups[i], downs[i] = 0.68*em, 0.2*em
		for j, c := range r {
			// Tanda sama dengan di awal sel tetap berjarak dari sel sebelumnya.
			if lines && j > 0 && len(c.list) > 0 && strings.IndexByte("rb", c.list[0].kindClass()) >= 0 {
				c.list[0].apart = true
			}
			b := s.mathBox(c, size, in)
			boxes[i] = append(boxes[i], b)
			wide[j] = math.Max(wide[j], b.w)
			ups[i], downs[i] = math.Max(ups[i], b.up), math.Max(downs[i], b.down)
		}
	}
	gapX, gapY := 0.85*em, 0.28*em
	if lines {
		gapX = 0.26 * em
		if cols == 1 {
			gapX = 0
		}
	}
	out, total := mbox{}, 0.0
	for j, w := range wide {
		if out.w += w; j > 0 {
			out.w += gapX
		}
	}
	for i := range n.rows {
		if total += ups[i] + downs[i]; i > 0 {
			total += gapY
		}
	}
	out.up, out.down = total/2+mathAxis*em, total/2-mathAxis*em
	out.draw = func(x, y float64) {
		y -= out.up
		for i, r := range boxes {
			y += ups[i]
			at := x
			for j, b := range r {
				shift := (wide[j] - b.w) / 2
				if n.text == "cases" || lines && cols > 1 && j%2 == 1 {
					shift = 0
				} else if lines && cols > 1 {
					shift = wide[j] - b.w
				}
				b.draw(at+shift, y)
				at += wide[j] + gapX
			}
			y += downs[i] + gapY
		}
	}
	return out
}

const (
	cutPart = iota // hanya di antara rumus yang dipisah koma atau jarak lebar
	cutRelation
	cutAny
)

// mathChunks memotong rumus sesudah tanda sama dengan atau operasinya, supaya bisa pindah baris.
func mathChunks(n *mnode, mode int) []*mnode {
	var out []*mnode
	now := &mnode{kind: mRow}
	for i, x := range n.list {
		now.list = append(now.list, x)
		k := x.kindClass()
		if (k == 'r' && mode >= cutRelation || k == 'b' && mode == cutAny) && i+1 < len(n.list) && spaced(n.list, i) {
			x.apart = true
			out, now = append(out, now), &mnode{kind: mRow}
		} else if (k == 'p' && mode == cutAny || k == 's' && len([]rune(x.text)) > 1) && i+1 < len(n.list) {
			out, now = append(out, now), &mnode{kind: mRow}
		}
	}
	if len(now.list) > 0 {
		out = append(out, now)
	}
	return out
}

// drawMath menggambar rumus yang berdiri sendiri di tengah. Yang terlalu lebar dipotong di tanda sama dengannya.
func (s *sheet) drawMath(src string) {
	n := parseMath(src)
	if len(n.list) == 0 {
		return
	}
	size, room := s.l.size, s.width()
	em := size * pt
	var tag mbox
	if n.tag != "" {
		tag = s.glyphRun("("+n.tag+")", "", size)
		room -= tag.w + 4
	}
	rows := []mbox{s.mathBox(n, size, 0)}
	if rows[0].w > room {
		for mode := cutPart; mode <= cutAny; mode++ {
			rows = nil
			now, most := &mnode{kind: mRow}, 0.0
			add := func() {
				b := s.mathBox(now, size, 0)
				rows, most = append(rows, b), math.Max(most, b.w)
			}
			for _, c := range mathChunks(n, mode) {
				try := &mnode{kind: mRow, list: append(append([]*mnode{}, now.list...), c.list...)}
				if len(now.list) > 0 && s.mathBox(try, size, 0).w > room {
					add()
					now = c
				} else {
					now = try
				}
			}
			if add(); most <= room {
				break
			}
		}
	}
	s.gap = math.Max(s.gap, 0.5*em)
	s.space()
	for i, b := range rows {
		if b.w > s.width() { // satu bagian yang tetap terlalu lebar dikecilkan
			less := size * s.width() / b.w
			if len(rows) == 1 {
				b = s.mathBox(n, less, 0)
			}
		}
		up, down := math.Max(b.up, 0.7*em), math.Max(b.down, 0.2*em)
		s.need(up + down)
		s.y += up
		b.draw(s.left()+(s.width()-b.w)/2, s.y)
		if n.tag != "" && i == len(rows)-1 {
			tag.draw(s.left()+s.width()-tag.w, s.y)
		}
		s.y += down + 0.25*em
	}
	s.gap = 0.45 * em
}
