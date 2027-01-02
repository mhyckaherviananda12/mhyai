package engine

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/go-pdf/fpdf"
)

// Grafik bawaan Word tidak disimpan sebagai gambar, jadi digambar ulang dari angka yang tersimpan di dalamnya.

type dxSeries struct {
	name   string
	labels []string
	x, y   []float64
	color  ink
	points map[int]ink
}

func cached(n *xnode) (words []string, values []float64) {
	for _, k := range []string{"strRef", "numRef", "multiLvlStrRef"} {
		if r := n.kid(k); r != nil {
			n = r
			break
		}
	}
	for _, k := range []string{"strCache", "numCache", "strLit", "numLit", "multiLvlStrCache"} {
		if c := n.kid(k); c != nil {
			n = c
			break
		}
	}
	if l := n.kid("lvl"); l != nil {
		n = l
	}
	size := int(n.kid("ptCount").num("val"))
	for _, p := range n.children() {
		if p.name == "pt" {
			size = max(size, int(p.num("idx"))+1)
		}
	}
	if size > 5000 {
		return nil, nil
	}
	words, values = make([]string, size), make([]float64, size)
	for i := range values {
		values[i] = math.NaN()
	}
	for _, p := range n.children() {
		if p.name != "pt" {
			continue
		}
		i := int(p.num("idx"))
		words[i] = p.kid("v").words()
		if v, err := strconv.ParseFloat(strings.TrimSpace(words[i]), 64); err == nil {
			values[i] = v
		}
	}
	return words, values
}

func richText(n *xnode) string {
	var s strings.Builder
	var walk func(*xnode)
	walk = func(n *xnode) {
		for _, k := range n.children() {
			if k.name == "t" {
				s.WriteString(k.text)
			}
			walk(k)
		}
	}
	walk(n)
	return s.String()
}

var chartInks = [][3]int{{68, 114, 196}, {237, 125, 49}, {165, 165, 165}, {255, 192, 0}, {91, 155, 213}, {112, 173, 71}, {38, 68, 120}, {158, 72, 14}}

// ticks memilih angka sumbu yang bulat.
func ticks(low, high float64) (float64, float64, float64) {
	if high <= low {
		high = low + 1
	}
	raw := (high - low) / 5
	step := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if step*m >= raw*0.999 {
			step *= m
			break
		}
	}
	return math.Floor(low/step+1e-9) * step, math.Ceil(high/step-1e-9) * step, step
}

func chartNumber(v, step float64, format string) string {
	if strings.Contains(format, "%") {
		return strconv.FormatFloat(v*100, 'f', max(0, strings.Count(format, "0")-1), 64) + "%"
	}
	places := 0
	for s := step; places < 6 && math.Abs(s-math.Round(s)) > 1e-6*math.Abs(s)+1e-12; places++ {
		s *= 10
	}
	return strconv.FormatFloat(v, 'f', places, 64)
}

// chart mengembalikan penggambar grafik, atau kosong bila jenisnya tidak dikenal.
func (d *dxDraw) chart(id string) func(x, y, w, h float64) {
	part := d.f.links(d.part)[id]
	root := d.f.part(part).kid("chartSpace").kid("chart")
	plot := root.kid("plotArea")
	if plot == nil {
		return nil
	}
	kind, flat, stacked, percent := "", false, false, false
	var all []dxSeries
	lines := map[int]bool{}
	for _, g := range plot.kids {
		name := strings.TrimSuffix(strings.TrimSuffix(g.name, "Chart"), "3D")
		switch name {
		case "bar", "line", "pie", "doughnut", "scatter", "area", "ofPie":
		default:
			continue
		}
		if kind == "" {
			kind = name
		}
		if name == "bar" {
			flat = g.val("barDir") == "bar"
			stacked = strings.Contains(strings.ToLower(g.val("grouping")), "stacked")
			percent = g.val("grouping") == "percentStacked"
		}
		for _, s := range g.kids {
			if s.name != "ser" {
				continue
			}
			one := dxSeries{points: map[int]ink{}}
			if w, _ := cached(s.kid("tx")); len(w) > 0 {
				one.name = w[0]
			} else {
				one.name = s.at("tx", "v").words()
			}
			one.labels, _ = cached(s.kid("cat"))
			_, one.y = cached(s.kid("val"))
			if name == "scatter" {
				one.labels, one.x = cached(s.kid("xVal"))
				_, one.y = cached(s.kid("yVal"))
			}
			if one.color = d.f.drawInk(s.at("spPr", "solidFill")); !one.color.ok {
				if one.color = d.f.drawInk(s.at("spPr", "ln", "solidFill")); !one.color.ok {
					one.color = ink{chartInks[len(all)%len(chartInks)], true}
				}
			}
			for _, p := range s.kids {
				if c := d.f.drawInk(p.at("spPr", "solidFill")); p.name == "dPt" && c.ok {
					one.points[int(p.kid("idx").num("val"))] = c
				}
			}
			lines[len(all)] = name == "line" || name == "scatter"
			all = append(all, one)
		}
	}
	if kind == "" || len(all) == 0 {
		return nil
	}
	title := richText(root.kid("title"))
	if title == "" && root.kid("title") != nil && len(all) == 1 && root.val("autoTitleDeleted") != "1" {
		title = all[0].name
	}
	legend := root.kid("legend") != nil
	shown := plot.deep("dLbls").kid("showVal").yes()
	part100 := plot.deep("dLbls").kid("showPercent").yes()
	var names [2]string
	format := ""
	for _, a := range plot.kids {
		if a.name == "catAx" || a.name == "dateAx" {
			names[0] = richText(a.kid("title"))
		}
		if a.name == "valAx" {
			if t := richText(a.kid("title")); kind == "scatter" && names[0] == "" && (a.val("axPos") == "b" || a.val("axPos") == "t") {
				names[0] = t
			} else {
				names[1] = t
			}
			format = a.kid("numFmt").get("formatCode")
		}
	}
	return func(x, y, w, h float64) {
		grey := dxType{face: "halus", size: between(h/8, 6, 9), color: ink{[3]int{80, 80, 80}, true}}
		say := func(s string, t dxType, x, y float64, align string) {
			var items []dxItem
			d.add(&items, t, s, "")
			wide := 0.0
			for _, it := range items {
				wide += it.w
			}
			switch align {
			case "C":
				x -= wide / 2
			case "R":
				x -= wide
			}
			d.drawLine(dxLine{items: items, end: true}, x, y, "left")
		}
		d.pdf.SetFillColor(255, 255, 255)
		d.pdf.SetDrawColor(217, 217, 217)
		d.pdf.SetLineWidth(0.2)
		d.pdf.Rect(x, y, w, h, "FD")
		em := grey.size * pt
		top, bottom, left, right := y+em, y+h-em, x+em, x+w-em
		if title != "" {
			big := grey
			big.size *= 1.45
			say(title, big, x+w/2, top+em*1.1, "C")
			top += em * 2.2
		}
		if legend {
			var keys []string
			var inks []ink
			if kind == "pie" || kind == "doughnut" || kind == "ofPie" {
				for i, l := range all[0].labels {
					c, ok := all[0].points[i]
					if !ok {
						c = ink{chartInks[i%len(chartInks)], true}
					}
					keys, inks = append(keys, l), append(inks, c)
				}
			} else {
				for _, s := range all {
					keys, inks = append(keys, s.name), append(inks, s.color)
				}
			}
			full := 0.0
			for _, k := range keys {
				full += d.measure(grey, onlyBody(k)) + em*2.4
			}
			lx := x + math.Max(em, (w-full)/2)
			for i, k := range keys {
				wide := d.measure(grey, onlyBody(k)) + em*2.4
				if lx+wide > x+w && i > 0 {
					lx = x + em
					bottom -= em * 1.5
				}
				c := inks[i].c
				d.pdf.SetFillColor(c[0], c[1], c[2])
				d.pdf.Rect(lx, bottom-em*0.7, em*0.7, em*0.7, "F")
				say(k, grey, lx+em, bottom, "L")
				lx += wide
			}
			bottom -= em * 1.7
		}
		if kind == "pie" || kind == "doughnut" || kind == "ofPie" {
			s, sum := all[0], 0.0
			for _, v := range s.y {
				if v > 0 {
					sum += v
				}
			}
			rad := math.Min(right-left, bottom-top) / 2 * 0.95
			cx, cy, at := (left+right)/2, (top+bottom)/2, -math.Pi/2
			for i, v := range s.y {
				if !(v > 0) || sum == 0 {
					continue
				}
				c, ok := s.points[i]
				if !ok {
					c = ink{chartInks[i%len(chartInks)], true}
				}
				turn := v / sum * 2 * math.Pi
				pts := []fpdf.PointType{{X: cx, Y: cy}}
				for k := 0; k <= int(turn/0.05)+1; k++ {
					a := at + math.Min(turn, float64(k)*0.05)
					pts = append(pts, fpdf.PointType{X: cx + rad*math.Cos(a), Y: cy + rad*math.Sin(a)})
				}
				d.pdf.SetFillColor(c.c[0], c.c[1], c.c[2])
				d.pdf.SetDrawColor(255, 255, 255)
				d.pdf.SetLineWidth(0.3)
				d.pdf.Polygon(pts, "FD")
				if shown || part100 {
					t := chartNumber(v, v, "")
					if part100 {
						t = fmt.Sprintf("%.0f%%", v/sum*100)
					}
					a := at + turn/2
					say(t, grey, cx+rad*0.65*math.Cos(a), cy+rad*0.65*math.Sin(a)+em*0.3, "C")
				}
				at += turn
			}
			if kind == "doughnut" {
				d.pdf.SetFillColor(255, 255, 255)
				d.pdf.Circle(cx, cy, rad*0.55, "F")
			}
			return
		}
		// Grafik bersumbu
		low, high, count := 0.0, math.Inf(-1), 0
		xlow, xhigh := math.Inf(1), math.Inf(-1)
		for _, s := range all {
			count = max(count, len(s.y))
			for _, v := range s.x {
				if !math.IsNaN(v) {
					xlow, xhigh = math.Min(xlow, v), math.Max(xhigh, v)
				}
			}
			for _, v := range s.y {
				if !math.IsNaN(v) {
					low, high = math.Min(low, v), math.Max(high, v)
				}
			}
		}
		if count == 0 || math.IsInf(high, 0) {
			return
		}
		if stacked {
			high = 0
			for i := range count {
				sum := 0.0
				for _, s := range all {
					if i < len(s.y) && s.y[i] > 0 {
						sum += s.y[i]
					}
				}
				high = math.Max(high, sum)
			}
			if percent {
				high = 1
				format = "0%"
			}
		}
		if (kind == "line" || kind == "scatter") && low == 0 {
			least := math.Inf(1)
			for _, s := range all {
				for _, v := range s.y {
					least = math.Min(least, v)
				}
			}
			if least > 0 && (high-least) < high/6 {
				low = least - (high-least)*0.2
			}
		}
		low, high, step := ticks(low, high*1.02)
		labels := all[0].labels
		if kind == "scatter" {
			labels = nil
		}
		if names[1] != "" && !flat {
			d.pdf.TransformBegin()
			d.pdf.TransformRotate(90, left+em*0.8, (top+bottom)/2)
			say(names[1], grey, left+em*0.8, (top+bottom)/2, "C")
			d.pdf.TransformEnd()
			left += em * 1.6
		}
		if names[0] != "" {
			say(names[0], grey, (left+right)/2, bottom, "C")
			bottom -= em * 1.6
		}
		wide := 0.0
		for v := low; v <= high+step/2; v += step {
			wide = math.Max(wide, d.measure(grey, chartNumber(v, step, format)))
		}
		if flat {
			for _, l := range labels {
				wide = math.Max(wide, math.Min((right-left)*0.35, d.measure(grey, onlyBody(l))))
			}
		}
		left += wide + em*0.6
		bottom -= em * 1.5
		spanX, spanY := right-left, bottom-top
		for v := low; v <= high+step/2; v += step {
			at := (v - low) / (high - low)
			if flat {
				px := left + at*spanX
				d.line(px, top, px, bottom, 0.15, ink{[3]int{217, 217, 217}, true}, "")
				say(chartNumber(v, step, format), grey, px, bottom+em*1.3, "C")
			} else {
				py := bottom - at*spanY
				d.line(left, py, right, py, 0.15, ink{[3]int{217, 217, 217}, true}, "")
				say(chartNumber(v, step, format), grey, left-em*0.5, py+em*0.3, "R")
			}
		}
		slot := spanX / float64(count)
		if flat {
			slot = spanY / float64(count)
		}
		skip := 1
		if !flat && len(labels) > 0 {
			most := 0.0
			for _, l := range labels {
				most = math.Max(most, d.measure(grey, onlyBody(l)))
			}
			skip = max(1, int(math.Ceil((math.Min(most, spanX*0.25)+em*0.4)/slot)))
		}
		for i, l := range labels {
			if i%skip != 0 {
				continue
			}
			if flat {
				say(l, grey, left-em*0.5, bottom-(float64(i)+0.5)*slot+em*0.3, "R")
				continue
			}
			r := []rune(onlyBody(l))
			for len(r) > 3 && d.measure(grey, string(r)) > slot*float64(skip) {
				r = r[:len(r)-1]
			}
			say(string(r), grey, left+(float64(i)+0.5)*slot, bottom+em*1.3, "C")
		}
		x0, xstep := 0.0, 1.0
		xend := 1.0
		if kind == "scatter" && !math.IsInf(xlow, 0) {
			if xlow > 0 && xlow < (xhigh-xlow) {
				xlow = 0
			}
			x0, xend, xstep = ticks(xlow, xhigh)
			for v := x0; v <= xend+xstep/2; v += xstep {
				say(chartNumber(v, xstep, ""), grey, left+(v-x0)/(xend-x0)*spanX, bottom+em*1.3, "C")
			}
		}
		bars := 0
		for i := range all {
			if !lines[i] && kind != "area" {
				bars++
			}
		}
		base := (0 - low) / (high - low)
		piled := make([]float64, count)
		n := 0
		for k, s := range all {
			c := s.color.c
			if !lines[k] && kind != "area" {
				thick := slot * 0.68 / float64(max(1, bars))
				if stacked {
					thick = slot * 0.6
				}
				for i, v := range s.y {
					if math.IsNaN(v) {
						continue
					}
					from, to := base, (v-low)/(high-low)
					if stacked {
						if percent {
							sum := 0.0
							for _, o := range all {
								if i < len(o.y) && o.y[i] > 0 {
									sum += o.y[i]
								}
							}
							v /= math.Max(sum, 1e-12)
						}
						from, to = (piled[i]-low)/(high-low), (piled[i]+v-low)/(high-low)
						piled[i] += v
					}
					fill := c
					if p, ok := s.points[i]; ok {
						fill = p.c
					}
					d.pdf.SetFillColor(fill[0], fill[1], fill[2])
					off := (float64(i)+0.5)*slot - thick*float64(bars)/2 + float64(n)*thick
					if stacked {
						off = (float64(i)+0.5)*slot - thick/2
					}
					a, b := math.Min(from, to), math.Max(from, to)
					if flat {
						d.pdf.Rect(left+a*spanX, bottom-off-thick, (b-a)*spanX, thick*0.94, "F")
						if shown {
							say(chartNumber(v, v, ""), grey, left+b*spanX+em*0.3, bottom-off-thick/2+em*0.3, "L")
						}
					} else {
						d.pdf.Rect(left+off, bottom-b*spanY, thick*0.94, (b-a)*spanY, "F")
						if shown {
							say(chartNumber(v, v, ""), grey, left+off+thick/2, bottom-b*spanY-em*0.3, "C")
						}
					}
				}
				n++
				continue
			}
			var pts []fpdf.PointType
			for i, v := range s.y {
				if math.IsNaN(v) {
					continue
				}
				px := left + (float64(i)+0.5)*slot
				if kind == "scatter" && i < len(s.x) {
					px = left + (s.x[i]-x0)/(xend-x0)*spanX
				}
				pts = append(pts, fpdf.PointType{X: px, Y: bottom - (v-low)/(high-low)*spanY})
			}
			if kind == "area" && len(pts) > 1 {
				d.pdf.SetFillColor(c[0], c[1], c[2])
				d.pdf.Polygon(append([]fpdf.PointType{{X: pts[0].X, Y: bottom}}, append(pts, fpdf.PointType{X: pts[len(pts)-1].X, Y: bottom})...), "F")
				continue
			}
			d.pdf.SetDrawColor(c[0], c[1], c[2])
			d.pdf.SetFillColor(c[0], c[1], c[2])
			d.pdf.SetLineWidth(0.6)
			d.pdf.SetLineCapStyle("round")
			for i := range pts {
				if i > 0 && (kind != "scatter" || len(pts) > 1 && plot.deep("scatterStyle").get("val") != "marker" && plot.deep("ser").at("spPr", "ln", "noFill") == nil) {
					d.pdf.Line(pts[i-1].X, pts[i-1].Y, pts[i].X, pts[i].Y)
				}
				d.pdf.Circle(pts[i].X, pts[i].Y, 0.7, "F")
				if shown {
					say(chartNumber(s.y[i], s.y[i], ""), grey, pts[i].X, pts[i].Y-em*0.6, "C")
				}
			}
		}
	}
}
