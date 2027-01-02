package engine

import (
	"math"
	"strconv"
	"strings"

	"github.com/go-pdf/fpdf"
)

// Tabel, gambar, dan kotak di berkas Word.

// Tabel

type dxCell struct {
	n      *xnode
	col    int
	span   int
	merge  string // mulai, lanjut, atau kosong
	props  xstack
	list   []slab
	inner  float64 // tinggi isinya
	height float64 // tinggi kotaknya, termasuk baris yang digabung
	pad    [4]float64
}

type dxRow struct {
	n     *xnode
	cells []*dxCell
	h     float64
	head  bool
	solid bool
}

func (d *dxDraw) table(n *xnode, width float64) []slab {
	f := d.f
	tp := n.kid("tblPr")
	chain := f.chain(tp.val("tblStyle"))
	props := xstack{}
	for _, s := range chain {
		props = props.plus(s.kid("tblPr"))
	}
	props = props.plus(tp)
	side := func(s xstack, box, name string, or float64) float64 {
		for i := len(s) - 1; i >= 0; i-- {
			k := s[i].at(box, name)
			if k == nil && name == "left" {
				k = s[i].at(box, "start")
			}
			if k == nil && name == "right" {
				k = s[i].at(box, "end")
			}
			if k != nil && k.get("w") != "" {
				return k.num("w") * twip
			}
		}
		return or
	}
	sides := [4]string{"top", "left", "bottom", "right"}
	pad := [4]float64{}
	for i, s := range sides {
		or := 0.0
		if i%2 == 1 {
			or = 108 * twip
		}
		pad[i] = side(props, "tblCellMar", s, or)
	}

	var grid []float64
	for _, g := range n.kid("tblGrid").children() {
		if g.name == "gridCol" {
			grid = append(grid, g.num("w")*twip)
		}
	}
	var rows []*dxRow
	count := len(grid)
	for _, tr := range flatten(n.kids) {
		if tr.name != "tr" {
			continue
		}
		r := &dxRow{n: tr}
		rp := tr.kid("trPr")
		at := int(rp.kid("gridBefore").num("val"))
		for _, tc := range flatten(tr.kids) {
			if tc.name != "tc" {
				continue
			}
			c := &dxCell{n: tc, col: at, span: max(1, int(tc.at("tcPr", "gridSpan").num("val")))}
			if m := tc.at("tcPr", "vMerge"); m != nil {
				if c.merge = "lanjut"; m.get("val") == "restart" {
					c.merge = "mulai"
				}
			}
			at += c.span
			r.cells = append(r.cells, c)
		}
		count = max(count, at)
		r.head = rp.kid("tblHeader").yes()
		r.solid = rp.kid("cantSplit").yes()
		rows = append(rows, r)
	}
	if len(rows) == 0 || count == 0 || count > 200 {
		return nil
	}
	sum := 0.0
	for _, g := range grid {
		sum += g
	}
	if len(grid) < count || sum < 5 {
		// Lebar kolomnya tidak ditulis, jadi dicari dari lebar selnya.
		grid = make([]float64, count)
		for _, r := range rows {
			for _, c := range r.cells {
				w := c.n.at("tcPr", "tcW")
				if c.span == 1 && w.get("type") == "dxa" {
					grid[c.col] = math.Max(grid[c.col], w.num("w")*twip)
				}
			}
		}
		known, empty := 0.0, 0
		for _, g := range grid {
			if known += g; g == 0 {
				empty++
			}
		}
		for i, g := range grid {
			if g == 0 {
				grid[i] = math.Max(8, (width-known)/float64(empty))
			}
		}
	}
	sum = 0
	for _, g := range grid {
		sum += g
	}
	scale := 1.0
	switch w := props.kid("tblW"); {
	case w.get("type") == "pct" && w.num("w") > 0:
		part := w.num("w") / 5000
		if strings.HasSuffix(w.get("w"), "%") {
			v, _ := strconv.ParseFloat(strings.TrimSuffix(w.get("w"), "%"), 64)
			part = v / 100
		}
		scale = width * part / sum
	case props.kid("tblLayout").get("type") != "fixed" && sum > width+pad[1]+pad[3]+3:
		scale = width / sum
	}
	edges := make([]float64, count+1)
	for i := range count {
		edges[i+1] = edges[i] + grid[i]*scale
	}
	total := edges[count]
	left := 0.0
	switch props.kid("jc").get("val") {
	case "center":
		left = (width - total) / 2
	case "right", "end":
		left = width - total
	default:
		if left = props.kid("tblInd").num("w") * twip; f.compat < 15 {
			left -= pad[1]
		}
	}
	if fp := tp.kid("tblpPr"); fp != nil {
		switch fp.get("tblpXSpec") {
		case "center":
			left = (width - total) / 2
		case "right":
			left = width - total
		}
	}

	// Bagian tabel yang punya rupa sendiri, misalnya baris judul dan baris selang-seling.
	lookOf := tp.kid("tblLook")
	flag := func(name string, bit uint64, or bool) bool {
		if v := lookOf.get(name); v != "" {
			return v == "1" || v == "true"
		}
		if v, err := strconv.ParseUint(lookOf.get("val"), 16, 32); err == nil {
			return v&bit != 0
		}
		return or
	}
	firstRow, lastRow := flag("firstRow", 0x20, true), flag("lastRow", 0x40, false)
	firstCol, lastCol := flag("firstColumn", 0x80, true), flag("lastColumn", 0x100, false)
	bandRow, bandCol := !flag("noHBand", 0x200, false), !flag("noVBand", 0x400, true)
	band := max(1, int(props.kid("tblStyleRowBandSize").num("val")))
	parts := func(r, c, span int) (names []string) {
		y, x := r, c
		if firstRow {
			y--
		}
		if firstCol {
			x--
		}
		if bandCol && x >= 0 {
			names = append(names, []string{"band1Vert", "band2Vert"}[x%2])
		}
		if bandRow && y >= 0 && !(lastRow && r == len(rows)-1) {
			names = append(names, []string{"band1Horz", "band2Horz"}[y/band%2])
		}
		if firstCol && c == 0 {
			names = append(names, "firstCol")
		}
		if lastCol && c+span >= count {
			names = append(names, "lastCol")
		}
		if firstRow && r == 0 {
			names = append(names, "firstRow")
		}
		if lastRow && r == len(rows)-1 {
			names = append(names, "lastRow")
		}
		return names
	}
	styled := func(names []string, get func(*xnode) *xnode) (out xstack) {
		for _, s := range chain {
			out = out.plus(get(s))
		}
		for _, name := range names {
			for _, s := range chain {
				for _, k := range s.kids {
					if k.name == "tblStylePr" && k.get("type") == name {
						out = out.plus(get(k))
					}
				}
			}
		}
		return out
	}
	kid := func(name string) func(*xnode) *xnode { return func(n *xnode) *xnode { return n.kid(name) } }

	for i, r := range rows {
		for _, c := range r.cells {
			names := parts(i, c.col, c.span)
			c.props = styled(names, kid("tcPr")).plus(c.n.kid("tcPr"))
			for k, s := range sides {
				c.pad[k] = side(c.props, "tcMar", s, pad[k])
			}
			if c.merge == "lanjut" {
				continue
			}
			w := edges[c.col+c.span] - edges[c.col] - c.pad[1] - c.pad[3]
			turn := c.props.kid("textDirection").get("val")
			if high := r.n.at("trPr", "trHeight").num("val") * twip; (turn == "btLr" || turn == "tbRl") && high > 5 {
				// Tulisan yang berdiri.
				inner := d.stack(c.n.kids, high-c.pad[0]-c.pad[2], styled(names, kid("pPr")), styled(names, kid("rPr")), dxPlace{})
				deep := tallOf(inner)
				c.list = []slab{{h: high - c.pad[0] - c.pad[2], draw: func(x, y float64) {
					d.pdf.TransformBegin()
					if turn == "btLr" {
						d.pdf.TransformRotate(90, x, y+high)
						d.pile(inner, x+c.pad[0], y+high+math.Max(0, (w-deep)/2))
					} else {
						d.pdf.TransformRotate(-90, x+w, y)
						d.pile(inner, x+w, y+math.Max(0, (w-deep)/2))
					}
					d.pdf.TransformEnd()
				}}}
			} else {
				c.list = d.stack(c.n.kids, math.Max(3, w), styled(names, kid("pPr")), styled(names, kid("rPr")), dxPlace{})
			}
			c.inner = tallOf(c.list)
		}
	}
	// Tinggi baris, lalu sel yang digabung ke bawah.
	for _, r := range rows {
		for _, c := range r.cells {
			if c.merge == "" {
				r.h = math.Max(r.h, c.inner+c.pad[0]+c.pad[2])
			} else {
				r.h = math.Max(r.h, 3)
			}
		}
		if t := r.n.at("trPr", "trHeight"); t != nil {
			h := t.num("val") * twip
			if t.get("hRule") == "exact" {
				r.h, r.solid = h, true
			} else {
				r.h = math.Max(r.h, h)
			}
		}
	}
	group := make([]bool, len(rows)) // baris yang disatukan oleh sel gabungan
	for i, r := range rows {
		for _, c := range r.cells {
			c.height = r.h
			if c.merge != "mulai" {
				continue
			}
			last := i
			for j := i + 1; j < len(rows); j++ {
				on := false
				for _, o := range rows[j].cells {
					on = on || o.col == c.col && o.merge == "lanjut"
				}
				if !on {
					break
				}
				last = j
			}
			have := 0.0
			for j := i; j <= last; j++ {
				have += rows[j].h
			}
			if lack := c.inner + c.pad[0] + c.pad[2] - have; lack > 0 {
				rows[last].h += lack
				have += lack
			}
			if c.height = have; have < 130 {
				for j := i; j < last; j++ {
					group[j] = true
				}
			}
		}
	}
	for _, r := range rows {
		for _, c := range r.cells {
			if c.merge == "" {
				c.height = r.h
			}
		}
	}

	fill := func(c *dxCell) ink {
		for i := len(c.props) - 1; i >= 0; i-- {
			if s := c.props[i].kid("shd"); s != nil {
				return hexInk(s.get("fill"))
			}
		}
		return ink{}
	}
	edge := func(i int, c *dxCell, name string) *xnode {
		inner, outer := "insideV", false
		switch name {
		case "top":
			inner, outer = "insideH", i == 0
		case "bottom":
			inner, outer = "insideH", i == len(rows)-1
		case "left":
			outer = c.col == 0
		case "right":
			outer = c.col+c.span >= count
		}
		alt := map[string]string{"left": "start", "right": "end"}[name]
		pick := func(b *xnode) *xnode {
			if k := b.kid(name); k != nil || alt == "" {
				return k
			}
			return b.kid(alt)
		}
		if b := pick(c.n.at("tcPr", "tcBorders")); b != nil {
			return b
		}
		names := parts(i, c.col, c.span)
		for k := len(names) - 1; k >= 0; k-- {
			for s := len(chain) - 1; s >= 0; s-- {
				for _, t := range chain[s].kids {
					if t.name != "tblStylePr" || t.get("type") != names[k] {
						continue
					}
					b := t.at("tcPr", "tcBorders")
					flat := strings.HasSuffix(names[k], "Row") || strings.HasSuffix(names[k], "Horz")
					if (name == "left" || name == "right") && flat && !outer || (name == "top" || name == "bottom") && !flat && !outer {
						if e := b.kid(inner); e != nil {
							return e
						}
						continue
					}
					if e := pick(b); e != nil {
						return e
					}
				}
			}
		}
		for s := len(props) - 1; s >= 0; s-- {
			b := props[s].kid("tblBorders")
			if !outer {
				if e := b.kid(inner); e != nil {
					return e
				}
			} else if e := pick(b); e != nil {
				return e
			}
		}
		return nil
	}

	// pieceOf menggambar satu baris, atau sebagian baris yang dipenggal halaman.
	var pieceOf func(i int, lists [][]slab, h float64, whole bool) slab
	pieceOf = func(i int, lists [][]slab, h float64, whole bool) slab {
		r := rows[i]
		s := slab{h: h}
		tall := func(c *dxCell) float64 {
			if whole && c.merge == "mulai" {
				return c.height
			}
			return h
		}
		s.draw = func(x, y float64) {
			x += left
			for _, c := range r.cells {
				if b := fill(c); b.ok && c.merge != "lanjut" {
					d.pdf.SetFillColor(b.c[0], b.c[1], b.c[2])
					d.pdf.Rect(x+edges[c.col], y, edges[c.col+c.span]-edges[c.col], tall(c), "F")
				}
			}
			for k, c := range r.cells {
				if c.merge == "lanjut" {
					continue
				}
				free := tall(c) - c.pad[0] - c.pad[2] - tallOf(lists[k])
				top := y + c.pad[0]
				if free > 0 {
					switch c.props.kid("vAlign").get("val") {
					case "center":
						top += free / 2
					case "bottom":
						top += free
					}
				}
				d.pile(lists[k], x+edges[c.col]+c.pad[1], top)
			}
			for _, c := range r.cells {
				x0, x1 := x+edges[c.col], x+edges[c.col+c.span]
				for _, name := range []string{"top", "left", "bottom", "right"} {
					if name == "top" && c.merge == "lanjut" {
						continue
					}
					if name == "bottom" && c.merge != "" && whole {
						// Garis bawah sel gabungan ada di baris terakhirnya.
						if on := i+1 < len(rows) && continues(rows[i+1], c.col); on {
							continue
						}
					}
					w, ic, kind := penOf(edge(i, c, name))
					switch name {
					case "top":
						d.line(x0, y, x1, y, w, ic, kind)
					case "bottom":
						d.line(x0, y+h, x1, y+h, w, ic, kind)
					case "left":
						d.line(x0, y, x0, y+h, w, ic, kind)
					case "right":
						d.line(x1, y, x1, y+h, w, ic, kind)
					}
				}
			}
		}
		for _, l := range lists {
			for _, o := range l {
				s.notes = append(s.notes, o.notes...)
			}
		}
		if r.solid {
			return s
		}
		s.least = math.Min(h, 14)
		s.split = func(room float64) (slab, slab, bool) {
			some, more := false, 0.0
			a, b := make([][]slab, len(lists)), make([][]slab, len(lists))
			used := 0.0
			for k, c := range r.cells {
				at, y := 0, c.pad[0]
				for at < len(lists[k]) && y+lists[k][at].before+lists[k][at].h+c.pad[2] <= room {
					y += lists[k][at].before + lists[k][at].h + lists[k][at].after
					at++
				}
				// Lempengan yang tidak boleh terpisah ikut pindah semua.
				for at > 0 && at < len(lists[k]) && lists[k][at-1].keep {
					at--
				}
				a[k], b[k] = lists[k][:at], lists[k][at:]
				if at == 0 && len(lists[k]) > 0 && c.merge != "lanjut" {
					return slab{}, slab{}, false
				}
				some = some || at > 0
				used = math.Max(used, tallOf(a[k])+c.pad[0]+c.pad[2])
				if len(b[k]) > 0 {
					more = math.Max(more, tallOf(b[k])+c.pad[0]+c.pad[2])
				}
			}
			if !some || more == 0 {
				return slab{}, slab{}, false
			}
			return pieceOf(i, a, math.Min(room, used), false), pieceOf(i, b, more, false), true
		}
		return s
	}
	var out, head []slab
	for i, r := range rows {
		lists := make([][]slab, len(r.cells))
		for k, c := range r.cells {
			lists[k] = c.list
		}
		s := pieceOf(i, lists, r.h, true)
		if len(r.cells) > 0 {
			if l := r.cells[0].list; len(l) > 0 && l[len(l)-1].keep && i < len(rows)-1 {
				s.keep = true
			}
		}
		if r.head && len(head) == i {
			bare := s
			bare.head, bare.split = nil, nil
			head = append(head, bare)
			s.keep, s.split = true, nil
		} else {
			s.head = head
		}
		s.keep = s.keep || group[i]
		out = append(out, s)
	}
	if len(head) == len(rows) {
		for i := range out {
			out[i].head, out[i].keep = nil, false
		}
	}
	return out
}

func continues(r *dxRow, col int) bool {
	for _, c := range r.cells {
		if c.col == col && c.merge == "lanjut" {
			return true
		}
	}
	return false
}

// Gambar dan kotak

func (d *dxDraw) picture(id string) (string, picture, bool) {
	name := d.f.links(d.part)[id]
	if p, ok := d.f.pics[name]; ok {
		return name, p, p.w > 0
	}
	var p picture
	if z := d.f.files[name]; z != nil {
		if got, err := shrink(zipBig(z), 2000); err == nil {
			p = got
		}
	}
	if d.f.pics[name] = p; p.w == 0 {
		d.f.lost["gambar"]++
		return name, p, false
	}
	return name, p, true
}

func (d *dxDraw) image(name string, p picture, x, y, w, h float64, crop [4]float64) {
	if w <= 0 || h <= 0 {
		return
	}
	d.pdf.RegisterImageOptionsReader(name, fpdf.ImageOptions{ImageType: "JPG"}, strings.NewReader(string(p.data)))
	if crop == [4]float64{} {
		d.pdf.ImageOptions(name, x, y, w, h, false, fpdf.ImageOptions{ImageType: "JPG"}, 0, "")
		return
	}
	// Bagian yang dipotong disembunyikan di luar bingkainya.
	full := [2]float64{w / math.Max(0.02, 1-crop[0]-crop[2]), h / math.Max(0.02, 1-crop[1]-crop[3])}
	d.pdf.ClipRect(x, y, w, h, false)
	d.pdf.ImageOptions(name, x-full[0]*crop[0], y-full[1]*crop[1], full[0], full[1], false, fpdf.ImageOptions{ImageType: "JPG"}, 0, "")
	d.pdf.ClipEnd()
}

func (d *dxDraw) turned(turn float64, x, y, w, h float64, draw func()) {
	if math.Abs(turn) < 0.5 {
		draw()
		return
	}
	d.pdf.TransformBegin()
	d.pdf.TransformRotate(-turn, x+w/2, y+h/2)
	draw()
	d.pdf.TransformEnd()
}

func cropOf(n *xnode) (c [4]float64) {
	for i, k := range []string{"l", "t", "r", "b"} {
		c[i] = n.num(k) / 100000
	}
	return c
}

// art menggambar satu benda DrawingML di kotak x, y, w, h.
func (d *dxDraw) art(n *xnode, part string) func(x, y, w, h float64) {
	switch n.name {
	case "pic":
		fill := n.kid("blipFill")
		name, p, ok := d.picture(fill.kid("blip").get("r:embed"))
		if !ok {
			return nil
		}
		crop := cropOf(fill.kid("srcRect"))
		turn := n.at("spPr", "xfrm").num("rot") / 60000
		ln := n.at("spPr", "ln")
		return func(x, y, w, h float64) {
			d.turned(turn, x, y, w, h, func() {
				d.image(name, p, x, y, w, h, crop)
				if c := d.f.drawInk(ln.kid("solidFill")); c.ok {
					d.pdf.SetDrawColor(c.c[0], c.c[1], c.c[2])
					d.pdf.SetLineWidth(math.Max(0.1, ln.num("w")*emu))
					d.pdf.Rect(x, y, w, h, "D")
				}
			})
		}
	case "wsp", "cxnSp":
		sp := n.kid("spPr")
		shape := sp.kid("prstGeom").get("prst")
		style := n.kid("style")
		fill := d.f.drawInk(sp.kid("solidFill"))
		if g := sp.at("gradFill", "gsLst", "gs"); g != nil {
			fill = d.f.drawInk(g)
		}
		if !fill.ok && sp.kid("noFill") == nil && sp.kid("blipFill") == nil && style.kid("fillRef").num("idx") > 0 {
			fill = d.f.drawInk(style.kid("fillRef"))
		}
		ln := sp.kid("ln")
		pen := d.f.drawInk(ln.kid("solidFill"))
		if !pen.ok && ln.kid("noFill") == nil && style.kid("lnRef").num("idx") > 0 {
			pen = d.f.drawInk(style.kid("lnRef"))
		}
		thick := ln.num("w") * emu
		if thick == 0 {
			thick = 0.26
		}
		xf := sp.kid("xfrm")
		turn := xf.num("rot") / 60000
		flip := (xf.get("flipH") == "1") != (xf.get("flipV") == "1")
		blip := sp.at("blipFill", "blip").get("r:embed")
		body := n.at("txbx", "txbxContent")
		bp := n.kid("bodyPr")
		inset := func(key string, or float64) float64 {
			if bp.get(key) != "" {
				return bp.num(key) * emu
			}
			return or
		}
		l, t, r, b := inset("lIns", 2.54), inset("tIns", 1.27), inset("rIns", 2.54), inset("bIns", 1.27)
		// Warna tulisan bawaan kotak, misalnya putih di atas biru.
		var tableR xstack
		if c := d.f.drawInk(style.kid("fontRef")); c.ok {
			tableR = xstack{{name: "rPr", kids: []*xnode{{name: "color", attr: map[string]string{"val": hexOf(c.c[0], c.c[1], c.c[2])}}}}}
		}
		return func(x, y, w, h float64) {
			mode := ""
			if fill.ok {
				d.pdf.SetFillColor(fill.c[0], fill.c[1], fill.c[2])
				mode = "F"
			}
			if pen.ok {
				d.pdf.SetDrawColor(pen.c[0], pen.c[1], pen.c[2])
				d.pdf.SetLineWidth(thick)
				mode += "D"
			}
			d.turned(turn, x, y, w, h, func() {
				switch {
				case blip != "":
					if name, p, ok := d.picture(blip); ok {
						d.image(name, p, x, y, w, h, cropOf(sp.at("blipFill", "srcRect")))
					}
				case mode == "":
				case strings.Contains(shape, "ine") && shape != "lineInv" && !strings.Contains(shape, "flow") || strings.Contains(shape, "onnector"):
					if !pen.ok {
						break
					}
					x0, y0, x1, y1 := x, y, x+w, y+h
					if flip {
						y0, y1 = y1, y0
					}
					d.pdf.Line(x0, y0, x1, y1)
				case shape == "ellipse" || shape == "flowChartConnector":
					d.pdf.Ellipse(x+w/2, y+h/2, w/2, h/2, 0, mode)
				case strings.HasPrefix(shape, "round") || shape == "flowChartTerminator" || shape == "flowChartAlternateProcess":
					rad := math.Min(w, h) * 0.16
					if shape == "flowChartTerminator" {
						rad = math.Min(w, h) / 2
					}
					d.pdf.RoundedRect(x, y, w, h, rad, "1234", mode)
				case outlines[shape] != nil:
					var pts []fpdf.PointType
					for _, p := range outlines[shape] {
						pts = append(pts, fpdf.PointType{X: x + p[0]*w, Y: y + p[1]*h})
					}
					d.pdf.Polygon(pts, mode)
				default:
					d.pdf.Rect(x, y, w, h, mode)
				}
			})
			if body == nil {
				return
			}
			old := d.part
			d.part = part
			list := d.stack(body.kids, math.Max(3, w-l-r), nil, tableR, dxPlace{})
			d.part = old
			top, free := y+t, h-t-b-tallOf(list)
			if free > 0 {
				switch bp.get("anchor") {
				case "ctr":
					top += free / 2
				case "b":
					top += free
				}
			}
			d.pile(list, x+l, top)
		}
	case "wgp", "grpSp", "wpc":
		xf := n.at("grpSpPr", "xfrm")
		ox, oy := xf.kid("chOff").num("x"), xf.kid("chOff").num("y")
		ew, eh := xf.kid("chExt").num("cx"), xf.kid("chExt").num("cy")
		type child struct {
			draw       func(x, y, w, h float64)
			x, y, w, h float64
		}
		var list []child
		for _, k := range n.kids {
			draw := d.art(k, part)
			if draw == nil {
				continue
			}
			cx := k.at("spPr", "xfrm")
			if k.name == "grpSp" || k.name == "wgp" {
				cx = k.at("grpSpPr", "xfrm")
			}
			list = append(list, child{draw, cx.kid("off").num("x"), cx.kid("off").num("y"), cx.kid("ext").num("cx"), cx.kid("ext").num("cy")})
		}
		return func(x, y, w, h float64) {
			sx, sy := emu, emu
			if ew > 0 && eh > 0 {
				sx, sy = w/ew, h/eh
			}
			for _, c := range list {
				c.draw(x+(c.x-ox)*sx, y+(c.y-oy)*sy, c.w*sx, c.h*sy)
			}
		}
	case "chart":
		if draw := d.chart(n.get("r:id")); draw != nil {
			return draw
		}
		d.f.lost["grafik"]++
	}
	return nil
}

var outlines = map[string][][2]float64{
	"triangle": {{0.5, 0}, {1, 1}, {0, 1}}, "rtTriangle": {{0, 0}, {1, 1}, {0, 1}}, "diamond": {{0.5, 0}, {1, 0.5}, {0.5, 1}, {0, 0.5}}, "flowChartDecision": {{0.5, 0}, {1, 0.5}, {0.5, 1}, {0, 0.5}},
	"parallelogram": {{0.2, 0}, {1, 0}, {0.8, 1}, {0, 1}}, "flowChartInputOutput": {{0.2, 0}, {1, 0}, {0.8, 1}, {0, 1}}, "trapezoid": {{0.2, 0}, {0.8, 0}, {1, 1}, {0, 1}},
	"hexagon": {{0.2, 0}, {0.8, 0}, {1, 0.5}, {0.8, 1}, {0.2, 1}, {0, 0.5}}, "flowChartPreparation": {{0.2, 0}, {0.8, 0}, {1, 0.5}, {0.8, 1}, {0.2, 1}, {0, 0.5}},
	"rightArrow": {{0, 0.25}, {0.6, 0.25}, {0.6, 0}, {1, 0.5}, {0.6, 1}, {0.6, 0.75}, {0, 0.75}}, "leftArrow": {{1, 0.25}, {0.4, 0.25}, {0.4, 0}, {0, 0.5}, {0.4, 1}, {0.4, 0.75}, {1, 0.75}},
	"downArrow": {{0.25, 0}, {0.75, 0}, {0.75, 0.6}, {1, 0.6}, {0.5, 1}, {0, 0.6}, {0.25, 0.6}}, "upArrow": {{0.25, 1}, {0.75, 1}, {0.75, 0.4}, {1, 0.4}, {0.5, 0}, {0, 0.4}, {0.25, 0.4}},
	"homePlate": {{0, 0}, {0.8, 0}, {1, 0.5}, {0.8, 1}, {0, 1}}, "chevron": {{0, 0}, {0.8, 0}, {1, 0.5}, {0.8, 1}, {0, 1}, {0.2, 0.5}},
}

// shapes membaca gambar di dalam satu potongan tulisan.
func (d *dxDraw) shapes(n *xnode) []dxShape {
	var out []dxShape
	if n.name == "drawing" {
		for _, k := range n.kids {
			if k.name != "inline" && k.name != "anchor" {
				continue
			}
			s := dxShape{w: k.kid("extent").num("cx") * emu, h: k.kid("extent").num("cy") * emu}
			data := k.at("graphic", "graphicData")
			var draw func(x, y, w, h float64)
			for _, g := range data.children() {
				if draw = d.art(g, d.part); draw == nil && g.name == "relIds" {
					d.f.lost["diagram"]++
				}
				break
			}
			if draw == nil {
				if s.w < 1 || s.h < 1 {
					continue
				}
				draw = func(x, y, w, h float64) {}
			}
			s.draw = func(x, y float64) { draw(x, y, s.w, s.h) }
			if k.name == "anchor" {
				s.anchor = k
				for _, w := range k.kids {
					if strings.HasPrefix(w.name, "wrap") && w.name != "wrapNone" {
						s.wrap = w.name
					}
				}
			}
			out = append(out, s)
		}
		return out
	}
	// Gambar gaya lama. Yang diambil hanya gambar dan kotak tulisannya.
	for _, k := range n.kids {
		if k.name != "shape" && k.name != "rect" && k.name != "roundrect" {
			continue
		}
		css := map[string]string{}
		for _, p := range strings.Split(k.get("style"), ";") {
			if a, b, ok := strings.Cut(p, ":"); ok {
				css[strings.TrimSpace(a)] = strings.TrimSpace(b)
			}
		}
		size := func(v string) float64 {
			unit := pt
			for name, u := range map[string]float64{"pt": pt, "in": 25.4, "mm": 1, "cm": 10, "px": 25.4 / 96} {
				if strings.HasSuffix(v, name) {
					v, unit = strings.TrimSuffix(v, name), u
				}
			}
			n, _ := strconv.ParseFloat(v, 64)
			return n * unit
		}
		s := dxShape{w: size(css["width"]), h: size(css["height"])}
		if k.get("hr") == "t" {
			out = append(out, dxShape{w: 160, h: 0.5, draw: func(x, y float64) { d.line(x, y, x+d.colW, y, 0.2, ink{[3]int{160, 160, 160}, true}, "") }})
			continue
		}
		if s.w < 1 || s.h < 0.2 {
			continue
		}
		if img := k.kid("imagedata"); img != nil {
			name, p, ok := d.picture(img.get("r:id"))
			if !ok {
				continue
			}
			s.draw = func(x, y float64) { d.image(name, p, x, y, s.w, s.h, [4]float64{}) }
		} else if body := k.at("textbox", "txbxContent"); body != nil {
			part := d.part
			s.draw = func(x, y float64) {
				if k.get("stroked") != "f" {
					d.pdf.SetDrawColor(0, 0, 0)
					d.pdf.SetLineWidth(0.2)
					d.pdf.Rect(x, y, s.w, s.h, "D")
				}
				old := d.part
				d.part = part
				d.pile(d.stack(body.kids, s.w-5, nil, nil, dxPlace{}), x+2.5, y+1.3)
				d.part = old
			}
		} else {
			continue
		}
		if css["position"] == "absolute" {
			off := func(key string) *xnode {
				return &xnode{name: "posOffset", text: strconv.Itoa(int(size(css[key]) / emu))}
			}
			s.anchor = &xnode{name: "anchor", kids: []*xnode{{name: "positionH", attr: map[string]string{"relativeFrom": "column"}, kids: []*xnode{off("margin-left")}},
				{name: "positionV", attr: map[string]string{"relativeFrom": "paragraph"}, kids: []*xnode{off("margin-top")}}}}
			if w := k.kid("wrap"); w != nil && w.get("type") != "none" {
				s.wrap = "wrapSquare"
			}
		}
		out = append(out, s)
	}
	return out
}

func (d *dxDraw) anchorX(s *dxShape, frame, width float64, local bool) (float64, bool) {
	h := s.anchor.kid("positionH")
	if h == nil {
		return 0, false
	}
	x0, wide := frame, width
	if !local {
		switch h.get("relativeFrom") {
		case "page":
			x0, wide = 0, d.w
		case "margin":
			x0, wide = d.x, d.full
		case "leftMargin", "insideMargin":
			x0, wide = 0, d.x
		case "rightMargin", "outsideMargin":
			x0, wide = d.x+d.full, d.w-d.x-d.full
		}
	}
	if a := h.kid("align"); a != nil {
		switch strings.TrimSpace(a.text) {
		case "center":
			return x0 + (wide-s.w)/2, true
		case "right", "outside":
			return x0 + wide - s.w, true
		}
		return x0, true
	}
	v, _ := strconv.ParseFloat(strings.TrimSpace(h.kid("posOffset").words()), 64)
	return x0 + v*emu, true
}

func (n *xnode) words() string {
	if n == nil {
		return ""
	}
	return n.text
}

// anchorAt menghitung letak gambar mengambang di halaman.
func (d *dxDraw) anchorAt(s *dxShape, frame, width, y float64) (float64, float64) {
	x, _ := d.anchorX(s, frame, width, false)
	v := s.anchor.kid("positionV")
	y0, high := y, 0.0
	switch v.get("relativeFrom") {
	case "page":
		y0, high = 0, d.h
	case "margin":
		y0, high = d.margin("top"), d.h-d.margin("top")-d.margin("bottom")
	case "topMargin":
		y0, high = 0, d.margin("top")
	case "bottomMargin":
		y0, high = d.h-d.margin("bottom"), d.margin("bottom")
	}
	if a := v.kid("align"); a != nil {
		switch strings.TrimSpace(a.text) {
		case "center":
			y0 += (high - s.h) / 2
		case "bottom", "outside":
			y0 += high - s.h
		}
	} else {
		o, _ := strconv.ParseFloat(strings.TrimSpace(v.kid("posOffset").words()), 64)
		y0 += o * emu
	}
	// Word menggeser gambar supaya tidak keluar dari bawah halaman.
	if y0+s.h > d.h && s.h < d.h {
		y0 = d.h - s.h
	}
	return x, y0
}
