package engine

import (
	"math"
	"strings"
	"unicode"
)

// Rumus di PDF hanya berupa huruf yang tersebar. Rumus yang berdiri sendiri dipotret utuh, sedangkan pecahan kecil di
// tengah kalimat ditulis ulang dengan garis miring.

func (p *pwPage) formulas() {
	type seed struct {
		box  pdfBox
		bar  *pdfBox
		size float64
	}
	var seeds []seed
	top := func(m pdfMark) pdfBox {
		return pdfBox{x0: m.x, y0: m.y - m.size*0.75, x1: m.x + m.w, y1: m.y + m.size*0.22}
	}
	for i := range p.rules {
		r := p.rules[i]
		if r.w() < 4 || r.w() > p.w*0.5 || r.h() > 1.6 {
			continue
		}
		twin := false // garis tabel punya kembaran yang sama panjang
		for k, o := range p.rules {
			twin = twin || k != i && math.Abs(o.x0-r.x0) < 2 && math.Abs(o.x1-r.x1) < 2 && o.w() > o.h() && math.Abs(o.y0-r.y0) > 3
		}
		if twin {
			continue
		}
		box, up, low, size := r, 0, 0, 0.0
		x0, x1 := 1e9, -1e9
		for _, m := range p.marks {
			if m.gone || m.x+m.w/2 < r.x0-1 || m.x+m.w/2 > r.x1+1 {
				continue
			}
			b := top(m)
			if m.y <= r.y1 && r.y0-m.y < m.size*0.95 {
				up++
			} else if b.y0 >= r.y0-m.size*0.3 && b.y0-r.y1 < m.size*0.6 {
				low++
			} else {
				continue
			}
			box, size = box.join(b), math.Max(size, m.size)
			x0, x1 = math.Min(x0, b.x0), math.Max(x1, b.x1)
		}
		// Garis pecahan hampir sama lebar dengan isinya.
		if up == 0 || low == 0 || r.w()-(x1-x0) > size*1.2 {
			continue
		}
		seeds = append(seeds, seed{box, &p.rules[i], size})
	}
	for _, m := range p.marks {
		low := strings.ToLower(m.font.name)
		if m.gone || !strings.HasPrefix(low, "cmex") && !(strings.ContainsAny(m.s, "∑∏∫∮") && (strings.Contains(low, "math") || strings.Contains(low, "symbol") || m.size > 13)) {
			continue
		}
		b := pdfBox{x0: m.x, y0: m.y - m.size*0.9, x1: m.x + m.w, y1: m.y + m.size*0.5}
		if strings.HasPrefix(low, "cmex") {
			b.y0, b.y1 = m.y-m.size*0.1, m.y+m.size*1.5 // huruf ini digantung dari atasnya
		}
		seeds = append(seeds, seed{b, nil, m.size})
	}
	var shots []pdfBox
	for _, s := range seeds {
		done := false
		for _, b := range shots {
			done = done || b.near(s.box, 0)
		}
		if done {
			continue
		}
		// Semua huruf yang sebaris dengan rumusnya.
		box := s.box
		var row []int
		words := 0
		for range 4 {
			row, words = row[:0], 0
			grown := box
			for i, m := range p.marks {
				b := top(m)
				if m.gone || b.y1 < box.y0+1 || b.y0 > box.y1-1 || b.x1 < box.x0-s.size*3.2 || b.x0 > box.x1+s.size*3.2 {
					continue
				}
				row = append(row, i)
				grown = grown.join(b)
			}
			if grown.w() == box.w() && grown.h() == box.h() {
				break
			}
			if grown.h() > s.box.h()+s.size*2.5 {
				break
			}
			box = grown
		}
		run := 0
		for k, i := range row {
			m := p.marks[i]
			low := strings.ToLower(m.font.name)
			plain := !m.font.italic && !strings.Contains(low, "math") && !strings.HasPrefix(low, "cmmi") && !strings.HasPrefix(low, "cmsy")
			if r := []rune(m.s)[0]; plain && unicode.IsLetter(r) {
				run++
				if run == 4 {
					words++
				}
				if k+1 < len(row) && p.marks[row[k+1]].after {
					run = 0
				}
			} else {
				run = 0
			}
		}
		if words < 3 {
			// Nomor rumus di ujung kanan tetap tulisan biasa.
			box.x0, box.x1 = math.Max(0, box.x0-1), box.x1+1
			shots = append(shots, box)
			continue
		}
		if s.bar == nil {
			continue
		}
		p.inlineFraction(*s.bar, row)
	}
	for _, b := range shots {
		p.pdfPage.pics = append(p.pdfPage.pics, b)
		keep := p.rules[:0:0]
		for _, r := range p.rules {
			if !b.has((r.x0+r.x1)/2, (r.y0+r.y1)/2) {
				keep = append(keep, r)
			}
		}
		p.rules = keep
		art := p.art[:0:0]
		for _, a := range p.art {
			if !b.has((a.x0+a.x1)/2, (a.y0+a.y1)/2) {
				art = append(art, a)
			}
		}
		p.art = art
		p.take(b)
	}
}

// inlineFraction menurunkan pembilang dan penyebut ke barisnya menjadi a/b.
func (p *pwPage) inlineFraction(bar pdfBox, row []int) {
	base, size := 0.0, 0.0
	for _, i := range row {
		if m := p.marks[i]; (m.x+m.w < bar.x0 || m.x > bar.x1) && m.size > size {
			base, size = m.y, m.size
		}
	}
	if size == 0 {
		return
	}
	var up, low []int
	wide := [2]float64{}
	for _, i := range row {
		m := p.marks[i]
		if mid := m.x + m.w/2; mid < bar.x0-1 || mid > bar.x1+1 {
			continue
		}
		if m.y <= bar.y1 {
			up, wide[0] = append(up, i), wide[0]+m.w
		} else {
			low, wide[1] = append(low, i), wide[1]+m.w
		}
	}
	if len(up) == 0 || len(low) == 0 {
		return
	}
	slash := p.marks[up[0]]
	slash.s, slash.w, slash.after = "/", bar.w()*0.08, false
	part := (bar.w() - slash.w) / (wide[0] + wide[1])
	x := bar.x0
	set := func(list []int) {
		for _, i := range list {
			m := &p.marks[i]
			m.x, m.y, m.w, m.size, m.after = x, base, m.w*part, size, false
			x += m.w
		}
	}
	set(up)
	slash.x, slash.y, slash.size = x, base, size
	x += slash.w
	set(low)
	p.marks = append(p.marks, slash)
	keep := p.rules[:0:0]
	for _, r := range p.rules {
		if r != bar {
			keep = append(keep, r)
		}
	}
	p.rules = keep
}
