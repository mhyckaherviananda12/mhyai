package engine

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"io"
	"regexp"
	"strconv"
)

// Membaca isi berkas PDF tanpa pustaka tambahan, yaitu benda-bendanya, aliran datanya, dan halamannya. Tulisannya
// diterjemahkan di pdftext.go, lalu disusun menjadi Word di pdfword.go.

type (
	pdfName   string
	pdfDict   map[string]any
	pdfRef    int
	pdfWord   string // perintah gambar
	pdfStream struct {
		dict pdfDict
		raw  []byte
		num  int
	}
)

var (
	errLocked = userError("PDF itu dikunci kata sandi, jadi tidak bisa kubuka. Kirim yang tidak dikunci ya.")
	errPDF    = userError("PDF itu rusak atau tidak bisa dibaca. Coba simpan ulang lalu kirim lagi.")
)

// Pembaca benda

type pdfLex struct {
	b []byte
	i int
}

func pdfSpace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}

func pdfDelim(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func (l *pdfLex) skip() {
	for l.i < len(l.b) {
		c := l.b[l.i]
		if c == '%' {
			for l.i < len(l.b) && l.b[l.i] != '\n' && l.b[l.i] != '\r' {
				l.i++
			}
			continue
		}
		if !pdfSpace(c) {
			return
		}
		l.i++
	}
}

func unhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

type pdfEnd struct{ mark string }

// next membaca satu benda. Di ujung data hasilnya pdfEnd.
func (l *pdfLex) next(deep int) any {
	l.skip()
	if l.i >= len(l.b) || deep > 60 {
		return pdfEnd{}
	}
	c := l.b[l.i]
	switch c {
	case '/':
		l.i++
		var out []byte
		for l.i < len(l.b) && !pdfSpace(l.b[l.i]) && !pdfDelim(l.b[l.i]) {
			if l.b[l.i] == '#' && l.i+2 < len(l.b) && unhex(l.b[l.i+1]) >= 0 && unhex(l.b[l.i+2]) >= 0 {
				out = append(out, byte(unhex(l.b[l.i+1])<<4|unhex(l.b[l.i+2])))
				l.i += 3
				continue
			}
			out = append(out, l.b[l.i])
			l.i++
		}
		return pdfName(out)
	case '(':
		return l.text()
	case '[':
		l.i++
		var out []any
		for {
			v := l.next(deep + 1)
			if e, ok := v.(pdfEnd); ok {
				if e.mark == "]" || e.mark == "" {
					return out
				}
				continue
			}
			if w, ok := v.(pdfWord); ok {
				if w == "R" && len(out) >= 2 {
					if n, ok := out[len(out)-2].(float64); ok {
						out = append(out[:len(out)-2], pdfRef(n))
					}
				}
				continue
			}
			out = append(out, v)
		}
	case ']', '}':
		l.i++
		return pdfEnd{"]"}
	case '{', ')':
		l.i++
		return l.next(deep + 1)
	case '<':
		if l.i+1 < len(l.b) && l.b[l.i+1] == '<' {
			l.i += 2
			return l.dict(deep)
		}
		l.i++
		var out []byte
		half := -1
		for l.i < len(l.b) && l.b[l.i] != '>' {
			if v := unhex(l.b[l.i]); v >= 0 {
				if half < 0 {
					half = v
				} else {
					out = append(out, byte(half<<4|v))
					half = -1
				}
			}
			l.i++
		}
		l.i++
		if half >= 0 {
			out = append(out, byte(half<<4))
		}
		return string(out)
	case '>':
		l.i++
		if l.i < len(l.b) && l.b[l.i] == '>' {
			l.i++
		}
		return pdfEnd{">>"}
	}
	from := l.i
	for l.i < len(l.b) && !pdfSpace(l.b[l.i]) && !pdfDelim(l.b[l.i]) {
		l.i++
	}
	word := string(l.b[from:l.i])
	if c == '+' || c == '-' || c == '.' || c >= '0' && c <= '9' {
		if v, err := strconv.ParseFloat(word, 64); err == nil {
			return v
		}
		// Angka yang ditulis salah, misalnya --5 atau 1.2.3.
		neg, v, dot := false, 0.0, 0.0
		for _, d := range word {
			switch {
			case d == '-':
				neg = true
			case d == '.' && dot == 0:
				dot = 1
			case d >= '0' && d <= '9':
				if dot > 0 {
					dot /= 10
					v += float64(d-'0') * dot
				} else {
					v = v*10 + float64(d-'0')
				}
			}
		}
		if neg {
			v = -v
		}
		return v
	}
	switch word {
	case "true":
		return true
	case "false":
		return false
	case "null":
		return nil
	case "":
		l.i++
		return l.next(deep + 1)
	}
	return pdfWord(word)
}

func (l *pdfLex) text() string {
	l.i++
	var out []byte
	for deep := 1; l.i < len(l.b); l.i++ {
		c := l.b[l.i]
		switch c {
		case '(':
			deep++
		case ')':
			if deep--; deep == 0 {
				l.i++
				return string(out)
			}
		case '\r':
			if l.i+1 < len(l.b) && l.b[l.i+1] == '\n' {
				l.i++
			}
			c = '\n'
		case '\\':
			l.i++
			if l.i >= len(l.b) {
				return string(out)
			}
			c = l.b[l.i]
			switch c {
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			case 'b':
				c = '\b'
			case 'f':
				c = '\f'
			case '\r':
				if l.i+1 < len(l.b) && l.b[l.i+1] == '\n' {
					l.i++
				}
				continue
			case '\n':
				continue
			default:
				if c >= '0' && c <= '7' {
					v := 0
					for k := 0; k < 3 && l.i < len(l.b) && l.b[l.i] >= '0' && l.b[l.i] <= '7'; k++ {
						v = v*8 + int(l.b[l.i]-'0')
						l.i++
					}
					l.i--
					c = byte(v)
				}
			}
		}
		out = append(out, c)
	}
	return string(out)
}

func (l *pdfLex) dict(deep int) pdfDict {
	d := pdfDict{}
	var list []any
	for {
		v := l.next(deep + 1)
		if e, ok := v.(pdfEnd); ok {
			if e.mark == ">>" || e.mark == "" {
				break
			}
			continue
		}
		if w, ok := v.(pdfWord); ok {
			if w == "R" && len(list) >= 2 {
				if n, ok := list[len(list)-2].(float64); ok {
					list = append(list[:len(list)-2], pdfRef(n))
				}
				continue
			}
			if w == "endobj" || w == "stream" {
				break
			}
			continue
		}
		list = append(list, v)
	}
	for i := 0; i+1 < len(list); i += 2 {
		if k, ok := list[i].(pdfName); ok {
			d[string(k)] = list[i+1]
		} else {
			i--
		}
	}
	return d
}

// Berkasnya

type pdfFile struct {
	b       []byte
	at      map[int]int
	inside  map[int][2]int // nomor wadah dan urutannya
	done    map[int]any
	busy    map[int]bool
	trailer pdfDict
	key     []byte
	aes     bool
	v5      bool
	clear   bool // isinya tidak disandi
	fonts   map[any]*pdfFont
}

func openPDF(data []byte) (f *pdfFile, err error) {
	defer func() {
		if r := recover(); r != nil {
			f, err = nil, errPDF
		}
	}()
	if i := bytes.Index(data[:min(len(data), 2048)], []byte("%PDF")); i > 0 {
		data = data[i:]
	}
	f = &pdfFile{b: data, at: map[int]int{}, inside: map[int][2]int{}, done: map[int]any{}, busy: map[int]bool{}, trailer: pdfDict{}, fonts: map[any]*pdfFont{}}
	if i := bytes.LastIndex(data, []byte("startxref")); i >= 0 {
		l := pdfLex{data, i + 9}
		if n, ok := l.next(0).(float64); ok {
			f.index(int(n), map[int]bool{})
		}
	}
	if len(f.pages(1)) == 0 {
		f.rebuild()
	}
	if err := f.unlock(); err != nil {
		return nil, err
	}
	if len(f.pages(1)) == 0 {
		return nil, errPDF
	}
	return f, nil
}

func (f *pdfFile) index(at int, seen map[int]bool) {
	if at < 0 || at >= len(f.b) || seen[at] {
		return
	}
	seen[at] = true
	l := pdfLex{f.b, at}
	first := l.next(0)
	merge := func(d pdfDict) {
		for k, v := range d {
			if _, ok := f.trailer[k]; !ok {
				f.trailer[k] = v
			}
		}
	}
	if w, ok := first.(pdfWord); ok && w == "xref" {
		for {
			a := l.next(0)
			from, ok := a.(float64)
			if !ok {
				break
			}
			n, _ := l.next(0).(float64)
			for k := range int(n) {
				off, ok1 := l.next(0).(float64)
				_, _ = l.next(0).(float64)
				kind, _ := l.next(0).(pdfWord)
				if num := int(from) + k; ok1 && kind == "n" && off > 0 {
					if _, have := f.at[num]; !have {
						if _, have := f.inside[num]; !have {
							f.at[num] = int(off)
						}
					}
				}
			}
		}
		d, _ := l.next(0).(pdfDict)
		merge(d)
		if n, ok := d["XRefStm"].(float64); ok {
			f.index(int(n), seen)
		}
		if n, ok := d["Prev"].(float64); ok {
			f.index(int(n), seen)
		}
		return
	}
	s, ok := f.object(at, -1).(*pdfStream)
	if !ok || s.dict["Type"] != pdfName("XRef") {
		return
	}
	merge(s.dict)
	data := f.decode(s)
	var w [3]int
	if list, ok := s.dict["W"].([]any); ok && len(list) >= 3 {
		for i := range w {
			n, _ := list[i].(float64)
			w[i] = int(n)
		}
	}
	size := w[0] + w[1] + w[2]
	if size <= 0 || size > 40 {
		return
	}
	spans, _ := s.dict["Index"].([]any)
	if len(spans) < 2 {
		spans = []any{0.0, s.dict["Size"]}
	}
	for i := 0; i+1 < len(spans); i += 2 {
		from, _ := spans[i].(float64)
		count, _ := spans[i+1].(float64)
		for k := range int(count) {
			if len(data) < size {
				break
			}
			var v [3]int
			v[0] = 1
			p := 0
			for j := range w {
				if w[j] > 0 {
					v[j] = 0
				}
				for range w[j] {
					v[j] = v[j]<<8 | int(data[p])
					p++
				}
			}
			data = data[size:]
			num := int(from) + k
			if _, have := f.at[num]; have {
				continue
			}
			if _, have := f.inside[num]; have {
				continue
			}
			switch v[0] {
			case 1:
				f.at[num] = v[1]
			case 2:
				f.inside[num] = [2]int{v[1], v[2]}
			}
		}
	}
	if n, ok := s.dict["Prev"].(float64); ok {
		f.index(int(n), seen)
	}
}

var (
	reObj     = regexp.MustCompile(`(?:^|[^\d])(\d{1,9})[ \t\r\n]+\d{1,5}[ \t\r\n]+obj\b`)
	reTrailer = regexp.MustCompile(`trailer\s*<<`)
)

// rebuild mencari semua benda satu per satu bila daftar isinya rusak.
func (f *pdfFile) rebuild() {
	f.at, f.inside, f.done = map[int]int{}, map[int][2]int{}, map[int]any{}
	for _, m := range reObj.FindAllSubmatchIndex(f.b, -1) {
		n, _ := strconv.Atoi(string(f.b[m[2]:m[3]]))
		f.at[n] = m[2]
	}
	for _, m := range reTrailer.FindAllIndex(f.b, -1) {
		l := pdfLex{f.b, m[1]}
		for k, v := range l.dict(0) {
			f.trailer[k] = v
		}
	}
	var nums []int
	for n := range f.at {
		nums = append(nums, n)
	}
	for _, n := range nums {
		switch v := f.get(pdfRef(n)).(type) {
		case *pdfStream:
			if v.dict["Type"] == pdfName("ObjStm") {
				list, _ := f.boxed(n)
				for i, k := range list {
					if _, have := f.at[k]; !have {
						f.inside[k] = [2]int{n, i}
					}
				}
			}
			if v.dict["Type"] == pdfName("XRef") {
				for _, k := range []string{"Root", "Encrypt", "ID"} {
					if v.dict[k] != nil && f.trailer[k] == nil {
						f.trailer[k] = v.dict[k]
					}
				}
			}
		case pdfDict:
			if v["Type"] == pdfName("Catalog") && f.trailer["Root"] == nil {
				f.trailer["Root"] = pdfRef(n)
			}
		}
	}
	if f.dict(f.trailer["Root"]) == nil {
		for n := range f.inside {
			if d := f.dict(pdfRef(n)); d["Type"] == pdfName("Catalog") {
				f.trailer["Root"] = pdfRef(n)
			}
		}
	}
}

// object membaca benda yang dimulai di posisi itu. want -1 berarti nomornya bebas.
func (f *pdfFile) object(at, want int) any {
	if at < 0 || at >= len(f.b) {
		return nil
	}
	l := pdfLex{f.b, at}
	num, ok := l.next(0).(float64)
	if _, ok2 := l.next(0).(float64); !ok || !ok2 || want >= 0 && int(num) != want {
		return nil
	}
	if w, ok := l.next(0).(pdfWord); !ok || w != "obj" {
		return nil
	}
	v := l.next(0)
	d, ok := v.(pdfDict)
	if !ok {
		if n, isNum := v.(float64); isNum { // bisa jadi rujukan, misalnya "5 0 R"
			if _, isNum := l.next(0).(float64); isNum {
				if w, _ := l.next(0).(pdfWord); w == "R" {
					return pdfRef(n)
				}
			}
		}
		return f.open(v, int(num))
	}
	l.skip()
	if !bytes.HasPrefix(f.b[l.i:], []byte("stream")) {
		return f.open(d, int(num))
	}
	l.i += 6
	if l.i < len(f.b) && f.b[l.i] == '\r' {
		l.i++
	}
	if l.i < len(f.b) && f.b[l.i] == '\n' {
		l.i++
	}
	size := -1
	if n, ok := f.get(d["Length"]).(float64); ok && n >= 0 && l.i+int(n) <= len(f.b) {
		rest := f.b[l.i+int(n):]
		if bytes.HasPrefix(bytes.TrimLeft(rest[:min(len(rest), 20)], " \r\n\t"), []byte("endst")) {
			size = int(n)
		}
	}
	if size < 0 {
		if size = bytes.Index(f.b[l.i:], []byte("endstream")); size < 0 {
			size = len(f.b) - l.i
		}
	}
	open, _ := f.open(d, int(num)).(pdfDict)
	return &pdfStream{open, f.b[l.i : l.i+size], int(num)}
}

// boxed membaca wadah yang berisi beberapa benda.
func (f *pdfFile) boxed(n int) ([]int, []any) {
	s, _ := f.get(pdfRef(n)).(*pdfStream)
	if s == nil {
		return nil, nil
	}
	data := f.decode(s)
	count, _ := f.get(s.dict["N"]).(float64)
	first, _ := f.get(s.dict["First"]).(float64)
	l := pdfLex{data, 0}
	var nums []int
	var out []any
	var offs []int
	for range int(min(count, 100000)) {
		a, ok := l.next(0).(float64)
		b, ok2 := l.next(0).(float64)
		if !ok || !ok2 {
			break
		}
		nums, offs = append(nums, int(a)), append(offs, int(b)+int(first))
	}
	for i := range nums {
		var v any
		if offs[i] < len(data) {
			in := pdfLex{data, offs[i]}
			v = in.next(0)
			if n, ok := v.(float64); ok {
				if _, ok := in.next(0).(float64); ok {
					if w, _ := in.next(0).(pdfWord); w == "R" {
						v = pdfRef(n)
					}
				}
			}
		}
		out = append(out, v)
	}
	return nums, out
}

// get mengikuti rujukan sampai bendanya ketemu.
func (f *pdfFile) get(v any) any {
	for range 20 {
		r, ok := v.(pdfRef)
		if !ok {
			return v
		}
		n := int(r)
		if got, ok := f.done[n]; ok {
			v = got
			continue
		}
		if f.busy[n] {
			return nil
		}
		f.busy[n] = true
		var got any
		if at, ok := f.at[n]; ok {
			if got = f.object(at, n); got == nil {
				// Letaknya meleset sedikit di sebagian berkas.
				from := max(0, at-20)
				if m := reObj.FindSubmatchIndex(f.b[from:min(len(f.b), at+40)]); m != nil {
					got = f.object(from+m[2], n)
				}
			}
		} else if in, ok := f.inside[n]; ok {
			nums, list := f.boxed(in[0])
			for i, k := range nums {
				if _, have := f.done[k]; !have && f.inside[k][0] == in[0] {
					f.done[k] = list[i]
				}
				if k == n {
					got = list[i]
				}
			}
		}
		f.busy[n] = false
		f.done[n] = got
		v = got
	}
	return nil
}

func (f *pdfFile) dict(v any) pdfDict {
	switch d := f.get(v).(type) {
	case pdfDict:
		return d
	case *pdfStream:
		return d.dict
	}
	return nil
}

func (f *pdfFile) list(v any) []any {
	l, _ := f.get(v).([]any)
	return l
}

func (f *pdfFile) num(v any, or float64) float64 {
	if n, ok := f.get(v).(float64); ok {
		return n
	}
	return or
}

func (f *pdfFile) name(v any) string {
	n, _ := f.get(v).(pdfName)
	return string(n)
}

// Penyaring aliran data

func (f *pdfFile) decode(s *pdfStream) []byte {
	if s == nil {
		return nil
	}
	data := s.raw
	if f.key != nil && s.num > 0 && s.dict["Type"] != pdfName("XRef") && !f.clear {
		data = f.decrypt(data, s.num)
	}
	filters, args := f.get(s.dict["Filter"]), f.get(s.dict["DecodeParms"])
	if filters == nil {
		filters, args = f.get(s.dict["F"]), f.get(s.dict["DP"])
	}
	var names, parms []any
	switch v := filters.(type) {
	case pdfName:
		names, parms = []any{v}, []any{args}
	case []any:
		names = v
		parms, _ = args.([]any)
	}
	for i, n := range names {
		var p pdfDict
		if i < len(parms) {
			p = f.dict(parms[i])
		}
		switch f.name(n) {
		case "FlateDecode", "Fl":
			data = f.predict(inflate(data), p)
		case "LZWDecode", "LZW":
			data = f.predict(unlzw(data, f.num(p["EarlyChange"], 1) != 0), p)
		case "ASCIIHexDecode", "AHx":
			l := pdfLex{append([]byte("<"), data...), 0}
			t, _ := l.next(0).(string)
			data = []byte(t)
		case "ASCII85Decode", "A85":
			data = un85(data)
		case "RunLengthDecode", "RL":
			data = unrun(data)
		case "Crypt":
		default:
			return nil // gambar, dibaca dengan cara lain
		}
	}
	return data
}

const pdfMost = 80 << 20

func inflate(data []byte) []byte {
	read := func(r io.Reader, err error) []byte {
		if err != nil {
			return nil
		}
		var b bytes.Buffer
		_, _ = io.Copy(&b, io.LimitReader(r, pdfMost)) // yang rusak di ujung tetap dipakai sebagian
		return b.Bytes()
	}
	z, err := zlib.NewReader(bytes.NewReader(data))
	out := read(z, err)
	if len(out) == 0 && len(data) > 2 {
		if out = read(flate.NewReader(bytes.NewReader(data[2:])), nil); len(out) == 0 {
			out = read(flate.NewReader(bytes.NewReader(data)), nil)
		}
	}
	return out
}

func (f *pdfFile) predict(data []byte, p pdfDict) []byte {
	kind := int(f.num(p["Predictor"], 1))
	if kind < 2 {
		return data
	}
	colors, bits, cols := int(f.num(p["Colors"], 1)), int(f.num(p["BitsPerComponent"], 8)), int(f.num(p["Columns"], 1))
	bpp, row := max(1, (colors*bits+7)/8), (colors*bits*cols+7)/8
	if row <= 0 || row > 1<<24 {
		return data
	}
	if kind == 2 {
		if bits == 8 {
			for from := 0; from+row <= len(data); from += row {
				for i := from + bpp; i < from+row; i++ {
					data[i] += data[i-bpp]
				}
			}
		}
		return data
	}
	out := make([]byte, 0, len(data))
	prev := make([]byte, row)
	for len(data) > 1 {
		kind, line := data[0], make([]byte, row)
		n := copy(line, data[1:])
		data = data[1+n:]
		for i := range line {
			var a, b, c int
			if i >= bpp {
				a, c = int(line[i-bpp]), int(prev[i-bpp])
			}
			b = int(prev[i])
			switch kind {
			case 1:
				line[i] += byte(a)
			case 2:
				line[i] += byte(b)
			case 3:
				line[i] += byte((a + b) / 2)
			case 4:
				p := a + b - c
				pa, pb, pc := p-a, p-b, p-c
				pa, pb, pc = max(pa, -pa), max(pb, -pb), max(pc, -pc)
				switch {
				case pa <= pb && pa <= pc:
					line[i] += byte(a)
				case pb <= pc:
					line[i] += byte(b)
				default:
					line[i] += byte(c)
				}
			}
		}
		out = append(out, line...)
		prev = line
	}
	return out
}

func unlzw(data []byte, early bool) []byte {
	var out []byte
	type item struct{ from, n int }
	var table []item
	width, acc, have := 9, 0, 0
	prev := item{}
	shift := 0
	if early {
		shift = 1
	}
	for _, c := range data {
		acc, have = acc<<8|int(c), have+8
		if have < width {
			continue
		}
		code := acc >> (have - width) & (1<<width - 1)
		have -= width
		acc &= 1<<have - 1
		if code == 256 {
			table, width, prev = table[:0], 9, item{}
			continue
		}
		if code == 257 || len(out) > pdfMost {
			break
		}
		from := len(out)
		switch {
		case code < 256:
			out = append(out, byte(code))
		case code-258 < len(table):
			t := table[code-258]
			out = append(out, out[t.from:t.from+t.n]...)
		case prev.n > 0:
			out = append(out, out[prev.from:prev.from+prev.n]...)
			out = append(out, out[prev.from])
		default:
			return out
		}
		if prev.n > 0 && len(table) < 4096-258 {
			table = append(table, item{prev.from, prev.n + 1})
		}
		prev = item{from, len(out) - from}
		if n := len(table) + 258 + 1 + shift - 1; n >= 1<<width && width < 12 {
			width++
		}
	}
	return out
}

func un85(data []byte) []byte {
	var out []byte
	var v uint32
	n := 0
	for _, c := range data {
		switch {
		case c == '~':
			if n > 1 {
				for k := n; k < 5; k++ {
					v = v*85 + 84
				}
				var b [4]byte
				binary.BigEndian.PutUint32(b[:], v)
				out = append(out, b[:n-1]...)
			}
			return out
		case c == 'z' && n == 0:
			out = append(out, 0, 0, 0, 0)
		case c >= '!' && c <= 'u':
			v = v*85 + uint32(c-'!')
			if n++; n == 5 {
				out = binary.BigEndian.AppendUint32(out, v)
				v, n = 0, 0
			}
		}
	}
	return out
}

func unrun(data []byte) []byte {
	var out []byte
	for i := 0; i < len(data) && data[i] != 128; {
		n := int(data[i])
		i++
		if n < 128 {
			end := min(len(data), i+n+1)
			out = append(out, data[i:end]...)
			i = end
		} else if i < len(data) {
			out = append(out, bytes.Repeat(data[i:i+1], 257-n)...)
			i++
		}
	}
	return out
}

// Sandi. Banyak PDF disandi tanpa kata sandi, hanya supaya tidak bisa disunting.

var pdfPad = []byte("\x28\xBF\x4E\x5E\x4E\x75\x8A\x41\x64\x00\x4E\x56\xFF\xFA\x01\x08\x2E\x2E\x00\xB6\xD0\x68\x3E\x80\x2F\x0C\xA9\xFE\x64\x53\x69\x7A")

func (f *pdfFile) unlock() error {
	e := f.dict(f.trailer["Encrypt"])
	if e == nil {
		return nil
	}
	if f.name(e["Filter"]) != "Standard" {
		return errLocked
	}
	str := func(k string) []byte { s, _ := f.get(e[k]).(string); return []byte(s) }
	v, r, size := int(f.num(e["V"], 0)), int(f.num(e["R"], 2)), int(f.num(e["Length"], 40))/8
	if v >= 4 {
		cf := f.dict(f.dict(e["CF"])[f.name(e["StmF"])])
		switch f.name(cf["CFM"]) {
		case "AESV2":
			f.aes, size = true, 16
		case "AESV3":
			f.aes, f.v5 = true, true
		case "V2":
			size = 16
		default:
			f.clear = true
		}
	}
	o, u := str("O"), str("U")
	if v >= 5 {
		if len(u) < 48 {
			return errLocked
		}
		hash := func(salt []byte) []byte {
			if r == 5 {
				h := sha256.Sum256(salt)
				return h[:]
			}
			return hash6(nil, salt, nil)
		}
		if !bytes.Equal(hash(u[32:40]), u[:32]) {
			return errLocked
		}
		c, err := aes.NewCipher(hash(u[40:48]))
		ue := str("UE")
		if err != nil || len(ue) < 32 {
			return errLocked
		}
		key := make([]byte, 32)
		cipher.NewCBCDecrypter(c, make([]byte, 16)).CryptBlocks(key, ue[:32])
		f.key = key
	} else {
		if v == 1 || size < 5 {
			size = 5
		}
		size = min(size, 16)
		h := md5.New()
		h.Write(pdfPad)
		h.Write(o[:min(32, len(o))])
		_ = binary.Write(h, binary.LittleEndian, uint32(int64(f.num(e["P"], 0))))
		if id := f.list(f.trailer["ID"]); len(id) > 0 {
			s, _ := f.get(id[0]).(string)
			h.Write([]byte(s))
		}
		if b, ok := f.get(e["EncryptMetadata"]).(bool); ok && !b && r >= 4 {
			h.Write([]byte{255, 255, 255, 255})
		}
		key := h.Sum(nil)
		if r >= 3 {
			for range 50 {
				s := md5.Sum(key[:size])
				key = s[:]
			}
		}
		key = key[:size]
		// Dicocokkan dengan kata sandi kosong.
		var test []byte
		if r == 2 {
			test = append([]byte{}, pdfPad...)
			c, _ := rc4.NewCipher(key)
			c.XORKeyStream(test, test)
		} else {
			h := md5.New()
			h.Write(pdfPad)
			if id := f.list(f.trailer["ID"]); len(id) > 0 {
				s, _ := f.get(id[0]).(string)
				h.Write([]byte(s))
			}
			test = h.Sum(nil)
			for i := range 20 {
				k := make([]byte, len(key))
				for j := range key {
					k[j] = key[j] ^ byte(i)
				}
				c, _ := rc4.NewCipher(k)
				c.XORKeyStream(test, test)
			}
		}
		if len(u) < 16 || !bytes.Equal(test[:16], u[:16]) {
			return errLocked
		}
		f.key = key
	}
	// Yang terlanjur dibaca sebelum kuncinya ada dibaca ulang.
	keep := f.done
	f.done = map[int]any{}
	if r, ok := f.trailer["Encrypt"].(pdfRef); ok {
		f.done[int(r)] = keep[int(r)]
	}
	return nil
}

func hash6(pass, salt, extra []byte) []byte {
	first := sha256.Sum256(append(append(append([]byte{}, pass...), salt...), extra...))
	k := first[:]
	for i := 0; ; i++ {
		one := append(append(append([]byte{}, pass...), k...), extra...)
		e := bytes.Repeat(one, 64)
		c, err := aes.NewCipher(k[:16])
		if err != nil {
			return nil
		}
		cipher.NewCBCEncrypter(c, k[16:32]).CryptBlocks(e, e)
		sum := 0
		for _, b := range e[:16] {
			sum += int(b)
		}
		switch sum % 3 {
		case 0:
			h := sha256.Sum256(e)
			k = h[:]
		case 1:
			h := sha512.Sum384(e)
			k = h[:]
		default:
			h := sha512.Sum512(e)
			k = h[:]
		}
		if i >= 63 && int(e[len(e)-1]) <= i-31 {
			return k[:32]
		}
	}
}

func (f *pdfFile) decrypt(data []byte, num int) []byte {
	key := f.key
	if !f.v5 {
		h := md5.New()
		h.Write(key)
		h.Write([]byte{byte(num), byte(num >> 8), byte(num >> 16), 0, 0})
		if f.aes {
			h.Write([]byte("sAlT"))
		}
		key = h.Sum(nil)[:min(16, len(f.key)+5)]
	}
	if !f.aes {
		c, err := rc4.NewCipher(key)
		if err != nil {
			return data
		}
		out := make([]byte, len(data))
		c.XORKeyStream(out, data)
		return out
	}
	if len(data) < 32 {
		return nil
	}
	c, err := aes.NewCipher(key)
	if err != nil {
		return data
	}
	body := data[16 : len(data)-len(data)%16]
	out := make([]byte, len(body))
	cipher.NewCBCDecrypter(c, data[:16]).CryptBlocks(out, body)
	if n := int(out[len(out)-1]); n >= 1 && n <= 16 && n <= len(out) {
		out = out[:len(out)-n]
	}
	return out
}

// open membuka sandi pada tulisan di dalam satu benda.
func (f *pdfFile) open(v any, num int) any {
	if f.key == nil || f.clear {
		return v
	}
	switch v := v.(type) {
	case string:
		return string(f.decrypt([]byte(v), num))
	case []any:
		for i := range v {
			v[i] = f.open(v[i], num)
		}
	case pdfDict:
		for k := range v {
			v[k] = f.open(v[k], num)
		}
	}
	return v
}

// pages mengembalikan halaman beserta sifat yang diwarisi dari induknya. most nol berarti semuanya.
func (f *pdfFile) pages(most int) []pdfDict {
	var out []pdfDict
	seen := map[pdfRef]bool{}
	var walk func(v any, from pdfDict, deep int)
	walk = func(v any, from pdfDict, deep int) {
		if r, ok := v.(pdfRef); ok {
			if seen[r] {
				return
			}
			seen[r] = true
		}
		d := f.dict(v)
		if d == nil || deep > 50 || most > 0 && len(out) >= most {
			return
		}
		p := pdfDict{}
		for _, k := range []string{"Resources", "MediaBox", "CropBox", "Rotate"} {
			if d[k] != nil {
				p[k] = d[k]
			} else if from[k] != nil {
				p[k] = from[k]
			}
		}
		if kids := f.list(d["Kids"]); kids != nil && d["Type"] != pdfName("Page") {
			for _, k := range kids {
				walk(k, p, deep+1)
			}
			return
		}
		p["Contents"] = d["Contents"]
		out = append(out, p)
	}
	walk(f.dict(f.trailer["Root"])["Pages"], nil, 0)
	return out
}
