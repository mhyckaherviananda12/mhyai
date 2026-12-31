package engine

import (
	_ "embed"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Rumus LaTeX dari AI. Rumusnya dibaca menjadi pohon, lalu ditulis sebagai simbol biasa di chat, digambar di PDF, atau
// menjadi rumus Word yang bisa diedit. Perintah yang tidak dikenal ditulis apa adanya, jadi tidak pernah gagal.

//go:embed huruf/daftarrumus.txt
var mathList string

var mathGlyphs = func() map[rune]bool {
	m := map[rune]bool{}
	for _, c := range mathList {
		m[c] = true
	}
	return m
}()

const (
	mAtom   = iota
	mRow    // list
	mScript // a pangkal, b bawah, c atas
	mFrac   // a per b, text berisi "tanpa" bila tanpa garis
	mRoot   // a isi, b pangkat akarnya
	mAccent // a isi, text nama tandanya
	mFence  // a isi, open dan shut
	mGrid   // rows, text nama lingkungannya
	mStack  // a pangkal, b bawah, c atas, selalu tegak lurus
)

type mnode struct {
	kind       int
	text       string
	font       string // kosong, I, atau B
	class      byte   // o biasa, b operasi, r relasi, p tanda baca, f fungsi, L operator besar, s spasi, ( buka, ) tutup
	apart      bool   // operasinya tetap berjarak walaupun di ujung potongan
	limits     bool   // batasnya di atas dan bawah pada rumus yang berdiri sendiri
	list       []*mnode
	a, b, c    *mnode
	open, shut string
	rows       [][]*mnode
	tag        string
}

type msym struct {
	text  string
	class byte
}

var mathSymbols = func() map[string]msym {
	out := map[string]msym{}
	for class, list := range map[byte]string{
		'o': `alpha α beta β gamma γ delta δ epsilon ε varepsilon ε zeta ζ eta η theta θ vartheta ϑ iota ι kappa κ lambda λ mu μ nu ν xi ξ pi π varpi ϖ rho ρ varrho ϱ sigma σ varsigma ς tau τ upsilon υ phi φ varphi φ chi χ psi ψ omega ω ` +
			`Gamma Γ Delta Δ Theta Θ Lambda Λ Xi Ξ Pi Π Sigma Σ Upsilon Υ Phi Φ Psi Ψ Omega Ω infty ∞ partial ∂ nabla ∇ forall ∀ exists ∃ nexists ∄ emptyset ∅ varnothing ∅ hbar ℏ ell ℓ Re ℜ Im ℑ aleph ℵ angle ∠ triangle △ square □ Box □ ` +
			`degree ° prime ′ ldots … dots … dotsc … dotsb ⋯ cdots ⋯ vdots ⋮ ddots ⋱ neg ¬ lnot ¬ top ⊤ bot ⊥ therefore ∴ because ∵ % % $ $ # # & & _ _ { { } } | ‖ Vert ‖ vert | lvert | rvert | lVert ‖ rVert ‖ i ı`,
		'b': `pm ± mp ∓ times × div ÷ cdot ⋅ ast ∗ star ⋆ circ ∘ bullet • oplus ⊕ ominus ⊖ otimes ⊗ odot ⊙ cap ∩ cup ∪ setminus ∖ backslash ∖ wedge ∧ land ∧ vee ∨ lor ∨ dagger † sqcup ⊔ sqcap ⊓`,
		'r': `leq ≤ le ≤ leqslant ≤ geq ≥ ge ≥ geqslant ≥ neq ≠ ne ≠ equiv ≡ approx ≈ sim ∼ simeq ≃ cong ≅ propto ∝ ll ≪ gg ≫ in ∈ notin ∉ ni ∋ subset ⊂ subseteq ⊆ subsetneq ⊊ supset ⊃ supseteq ⊇ to → rightarrow → longrightarrow → ` +
			`leftarrow ← gets ← longleftarrow ← Rightarrow ⇒ implies ⇒ Longrightarrow ⇒ Leftarrow ⇐ impliedby ⇐ iff ⇔ Leftrightarrow ⇔ Longleftrightarrow ⇔ leftrightarrow ↔ mapsto ↦ longmapsto ↦ hookrightarrow ↪ perp ⊥ parallel ∥ mid ∣ vdash ⊢ models ⊨ ` +
			`prec ≺ succ ≻ preceq ≼ succeq ≽ triangleq ≜ doteq ≐ coloneqq ≔ uparrow ↑ downarrow ↓ rightleftharpoons ⇌ colon : lt < gt > not ¬`,
		'L': `sum ∑ prod ∏ coprod ∐ int ∫ iint ∬ iiint ∭ oint ∮ bigcup ⋃ bigcap ⋂ bigoplus ⊕ bigotimes ⊗ bigvee ⋁ bigwedge ⋀`,
		'f': `sin sin cos cos tan tan cot cot sec sec csc csc arcsin arcsin arccos arccos arctan arctan sinh sinh cosh cosh tanh tanh log log ln ln lg lg exp exp det det dim dim ker ker deg deg arg arg gcd gcd hom hom Pr Pr ` +
			`lim lim max max min min sup sup inf inf limsup limsup liminf liminf argmax argmax argmin argmin mod mod bmod mod`,
		'(': `lbrace { langle ⟨ lfloor ⌊ lceil ⌈ lbrack [ lparen (`,
		')': `rbrace } rangle ⟩ rfloor ⌋ rceil ⌉ rbrack ] rparen )`,
	} {
		f := strings.Fields(list)
		for i := 0; i+1 < len(f); i += 2 {
			out[f[i]] = msym{f[i+1], class}
		}
	}
	return out
}()

// mathClass mengenali simbol yang ditulis langsung tanpa perintah.
var mathClass = func() map[rune]byte {
	out := map[rune]byte{'+': 'b', '*': 'b', '−': 'b', '=': 'r', '<': 'r', '>': 'r', ':': 'r', ',': 'p', ';': 'p', '(': '(', '[': '(', ')': ')', ']': ')', '·': 'b'}
	for _, s := range mathSymbols {
		if r := []rune(s.text); len(r) == 1 && r[0] > 127 && out[r[0]] == 0 {
			out[r[0]] = s.class
		}
	}
	return out
}()

var (
	boardLetters  = map[string]string{"N": "ℕ", "Z": "ℤ", "Q": "ℚ", "R": "ℝ", "C": "ℂ", "P": "ℙ", "H": "ℍ"}
	scriptLetters = map[string]string{"L": "ℒ", "H": "ℋ", "F": "ℱ", "B": "ℬ", "E": "ℰ", "I": "ℐ", "M": "ℳ", "R": "ℛ"}
	underLimits   = map[string]bool{"lim": true, "max": true, "min": true, "sup": true, "inf": true, "limsup": true, "liminf": true, "argmax": true, "argmin": true, "Pr": true}
	accentNames   = map[string]string{"bar": "bar", "overline": "bar", "hat": "hat", "widehat": "hat", "tilde": "tilde", "widetilde": "tilde", "vec": "vec", "overrightarrow": "vec",
		"dot": "dot", "ddot": "ddot", "underline": "under", "check": "hat", "breve": "tilde", "mathring": "dot"}
	mathSpaces = map[string]string{",": " ", ":": " ", ";": " ", " ": " ", "!": "", "quad": "  ", "qquad": "   ", "enspace": " ", "thinspace": " ", "hspace": " ", "~": " "}
)

type mparser struct {
	s     []rune
	i     int
	depth int
	tag   string
}

// parseMath tidak pernah gagal. Hasilnya selalu berupa deretan.
func parseMath(src string) *mnode {
	p := &mparser{s: []rune(src)}
	row := p.row("")
	for p.i < len(p.s) { // kurung tutup yang berlebih
		p.i++
		row.list = append(row.list, p.row("").list...)
	}
	row.tag = p.tag
	return row
}

func (p *mparser) blank() {
	for p.i < len(p.s) && (unicode.IsSpace(p.s[p.i]) || p.s[p.i] == '$') {
		p.i++
	}
}

// peek mengembalikan nama perintah di posisi ini, atau satu karakter.
func (p *mparser) peek() (string, int) {
	if p.i >= len(p.s) {
		return "", 0
	}
	if p.s[p.i] != '\\' {
		return string(p.s[p.i]), 1
	}
	j := p.i + 1
	for j < len(p.s) && (p.s[j] >= 'a' && p.s[j] <= 'z' || p.s[j] >= 'A' && p.s[j] <= 'Z') {
		j++
	}
	if j == p.i+1 {
		if j < len(p.s) {
			j++
		} else {
			return "", 1
		}
	}
	return string(p.s[p.i:j]), j - p.i
}

// row membaca sampai penutup kelompoknya. stop adalah penutup selain kurung kurawal.
func (p *mparser) row(stop string) *mnode {
	out := &mnode{kind: mRow}
	p.depth++
	defer func() {
		p.depth--
		out.list = pairBars(out.list)
	}()
	for {
		p.blank()
		t, n := p.peek()
		if n == 0 || t == "}" || stop != "" && (t == stop || t == `\right` || t == `\end`) || t == "&" || t == `\\` || t == `\right` || t == `\end` || t == `\cr` {
			return out
		}
		if p.depth > 60 {
			p.i += n
			continue
		}
		var base *mnode
		if t == "^" || t == "_" || t == "'" {
			base = &mnode{kind: mRow}
			if k := len(out.list); k > 0 && out.list[k-1].class != 's' {
				base, out.list = out.list[k-1], out.list[:k-1]
			}
		} else if base = p.atom(); base == nil {
			continue
		}
		out.list = append(out.list, p.scripts(base))
	}
}

// pairBars menjadikan |a| satu kesatuan. Garis tegak yang sendirian, misalnya di P(A|B), menjadi tanda syarat.
func pairBars(list []*mnode) []*mnode {
	bar := func(n *mnode) string {
		if n.kind == mScript && n.a.kind == mAtom {
			n = n.a
		}
		if n.kind == mAtom && n.class == 'o' && (n.text == "|" || n.text == "‖") {
			return n.text
		}
		return ""
	}
	var out []*mnode
	for i := 0; i < len(list); i++ {
		n := list[i]
		sign := bar(n)
		if sign == "" || n.kind != mAtom {
			out = append(out, n)
			continue
		}
		from, end := i+1, -1
		if from < len(list) && sign == "|" && bar(list[from]) == "|" && list[from].kind == mAtom { // || ditulis sebagai dua garis
			sign, from = "‖", from+1
		}
		opens := len(out) == 0 || strings.IndexByte("brp(fLs", out[len(out)-1].kindClass()) >= 0
		for j := from; j < len(list) && opens; j++ {
			if b := bar(list[j]); b == sign && j > from || sign == "‖" && b == "|" && j > from && j+1 < len(list) && bar(list[j+1]) == "|" {
				end = j
				break
			}
		}
		if end < 0 && !opens && sign == "|" { // tidak ada pasangannya
			out = append(out, &mnode{kind: mAtom, text: "∣", class: 'r'})
			continue
		}
		if end < 0 {
			out = append(out, n)
			continue
		}
		fence := &mnode{kind: mFence, open: sign, shut: sign, a: &mnode{kind: mRow, list: pairBars(list[from:end])}}
		last := list[end]
		if sign == "‖" && bar(last) == "|" {
			end++
			last = list[end]
		}
		if last.kind == mScript {
			out = append(out, &mnode{kind: mScript, a: fence, b: last.b, c: last.c})
		} else {
			out = append(out, fence)
		}
		i = end
	}
	return out
}

func (p *mparser) scripts(base *mnode) *mnode {
	var sub, sup *mnode
	add := func(to **mnode, n *mnode) {
		if *to == nil {
			*to = n
		} else {
			*to = &mnode{kind: mRow, list: append(append([]*mnode{}, flat(*to)...), flat(n)...)}
		}
	}
	for {
		p.blank()
		t, n := p.peek()
		switch t {
		case "_":
			p.i += n
			add(&sub, p.arg())
			continue
		case "^":
			p.i += n
			add(&sup, p.arg())
			continue
		case "'":
			p.i += n
			add(&sup, &mnode{kind: mAtom, text: "′", class: 'o'})
			continue
		case `\limits`, `\nolimits`:
			p.i += n
			base.limits = t == `\limits`
			continue
		}
		break
	}
	if sub == nil && sup == nil {
		return base
	}
	if base.kind == mStack { // kurung kurawal besar dan sejenisnya
		if sub != nil {
			base.b = sub
		}
		if sup != nil {
			base.c = sup
		}
		return base
	}
	return &mnode{kind: mScript, a: base, b: sub, c: sup}
}

func flat(n *mnode) []*mnode {
	if n.kind == mRow {
		return n.list
	}
	return []*mnode{n}
}

// arg membaca satu kelompok dalam kurung kurawal atau satu simbol.
func (p *mparser) arg() *mnode {
	p.blank()
	t, n := p.peek()
	if n == 0 || t == "}" || t == "&" {
		return &mnode{kind: mRow}
	}
	if t == "{" {
		p.i += n
		out := p.row("}")
		if t, n = p.peek(); t == "}" {
			p.i += n
		}
		return out
	}
	if t == "^" || t == "_" {
		p.i += n
		return p.arg()
	}
	if len(t) == 1 && t[0] >= '0' && t[0] <= '9' { // x^12 hanya memangkatkan angka pertama
		p.i++
		return &mnode{kind: mAtom, text: t, class: 'o'}
	}
	if p.depth++; p.depth > 60 {
		p.i += n
		return &mnode{kind: mRow}
	}
	defer func() { p.depth-- }()
	if a := p.atom(); a != nil {
		return a
	}
	return &mnode{kind: mRow}
}

// raw membaca isi kurung kurawal sebagai tulisan biasa.
func (p *mparser) raw() string {
	p.blank()
	if p.i >= len(p.s) || p.s[p.i] != '{' {
		t, n := p.peek()
		p.i += n
		return t
	}
	from, deep := p.i+1, 0
	for ; p.i < len(p.s); p.i++ {
		switch p.s[p.i] {
		case '{':
			deep++
		case '}':
			if deep--; deep == 0 {
				out := string(p.s[from:p.i])
				p.i++
				return out
			}
		}
	}
	return string(p.s[min(from, len(p.s)):])
}

func (p *mparser) fence() string {
	p.blank()
	t, n := p.peek()
	if s, ok := mathSymbols[strings.TrimPrefix(t, `\`)]; ok && strings.HasPrefix(t, `\`) {
		t = s.text
	}
	if utf8.RuneCountInString(t) != 1 { // bukan kurung, jadi biarkan dibaca sebagai isi
		return ""
	}
	p.i += n
	if t == "." {
		return ""
	}
	return t
}

func (p *mparser) atom() *mnode {
	t, n := p.peek()
	at := p.i
	p.i += n
	if t == "" {
		return nil
	}
	if !strings.HasPrefix(t, `\`) {
		c := []rune(t)[0]
		switch {
		case c == '{':
			p.i = at
			return p.arg()
		case c == '~':
			return &mnode{kind: mAtom, text: " ", class: 's'}
		case c >= '0' && c <= '9':
			for p.i < len(p.s) && (p.s[p.i] >= '0' && p.s[p.i] <= '9' || (p.s[p.i] == '.' || p.s[p.i] == ',') && p.i+1 < len(p.s) && p.s[p.i+1] >= '0' && p.s[p.i+1] <= '9') {
				p.i++
			}
			return &mnode{kind: mAtom, text: string(p.s[at:p.i]), class: 'o'}
		case c == '-':
			return &mnode{kind: mAtom, text: "−", class: 'b'}
		case c == '*':
			return &mnode{kind: mAtom, text: "∗", class: 'b'}
		case unicode.IsLetter(c) && mathClass[c] == 0:
			return &mnode{kind: mAtom, text: t, font: "I", class: 'o'}
		}
		if k := mathClass[c]; k != 0 {
			return &mnode{kind: mAtom, text: t, class: k, limits: k == 'L' && !strings.ContainsRune("∫∬∭∮", c)}
		}
		return &mnode{kind: mAtom, text: t, class: 'o'}
	}
	name := t[1:]
	if space, ok := mathSpaces[name]; ok {
		if name == "hspace" {
			p.raw()
		}
		if space == "" {
			return nil
		}
		return &mnode{kind: mAtom, text: space, class: 's'}
	}
	if a, ok := accentNames[name]; ok {
		return &mnode{kind: mAccent, text: a, a: p.arg()}
	}
	switch name {
	case "frac", "dfrac", "tfrac", "cfrac":
		a := p.arg()
		return &mnode{kind: mFrac, a: a, b: p.arg()}
	case "binom", "dbinom", "tbinom":
		a := p.arg()
		return &mnode{kind: mFence, open: "(", shut: ")", a: &mnode{kind: mFrac, a: a, b: p.arg(), text: "tanpa"}}
	case "sqrt":
		var index *mnode
		if p.blank(); p.i < len(p.s) && p.s[p.i] == '[' {
			p.i++
			index = p.row("]")
			if q, k := p.peek(); q == "]" {
				p.i += k
			}
		}
		return &mnode{kind: mRoot, a: p.arg(), b: index}
	case "text", "textrm", "textnormal", "mbox", "mathrm", "operatorname", "textit", "textsf", "mathsf", "mathtt", "texttt", "textbf", "mathbf", "boldsymbol", "bm", "pmb", "mathit":
		if p.i < len(p.s) && p.s[p.i] == '*' {
			p.i++
		}
		if name == "mathbf" || name == "boldsymbol" || name == "bm" || name == "pmb" || name == "mathit" {
			in, font := p.arg(), "B"
			if name == "mathit" {
				font = "I"
			}
			refont(in, font)
			return in
		}
		out := &mnode{kind: mAtom, text: strings.NewReplacer(`\_`, "_", `\%`, "%", `\&`, "&", `\ `, " ", `\,`, " ", "~", " ", "$", "").Replace(p.raw()), class: 'o'}
		if strings.HasSuffix(name, "bf") {
			out.font = "B"
		}
		if name == "operatorname" {
			out.class, out.limits = 'f', underLimits[strings.ReplaceAll(out.text, " ", "")]
		}
		if out.text == "" {
			return nil
		}
		return out
	case "mathbb", "mathds", "mathcal", "mathscr", "mathfrak":
		in, table := p.arg(), scriptLetters
		if name == "mathbb" || name == "mathds" {
			table = boardLetters
		}
		for _, x := range flat(in) {
			if s := table[x.text]; s != "" {
				x.text, x.font = s, ""
			} else if name == "mathbb" && x.kind == mAtom {
				x.font = "B"
			}
		}
		return in
	case "left":
		open := p.fence()
		in := p.row(`\right`)
		out := &mnode{kind: mFence, open: open, a: in}
		if q, k := p.peek(); q == `\right` {
			p.i += k
			out.shut = p.fence()
		}
		return out
	case "right":
		p.fence()
		return nil
	case "big", "Big", "bigg", "Bigg", "bigl", "Bigl", "biggl", "Biggl", "bigr", "Bigr", "biggr", "Biggr", "bigm", "Bigm", "middle":
		f := p.fence()
		if f == "" {
			return nil
		}
		class := mathClass[[]rune(f)[0]]
		if class == 0 {
			class = 'o'
		}
		return &mnode{kind: mAtom, text: f, class: class}
	case "begin":
		return p.grid(p.raw())
	case "end":
		p.raw()
		return nil
	case "overset", "stackrel":
		over := p.arg()
		return &mnode{kind: mStack, c: over, a: p.arg()}
	case "underset":
		under := p.arg()
		return &mnode{kind: mStack, b: under, a: p.arg()}
	case "overbrace", "underbrace":
		return &mnode{kind: mStack, a: p.arg()}
	case "boxed", "cancel", "bcancel", "mathop", "mathbin", "mathrel", "mathord", "mathstrut", "smash", "ensuremath":
		return p.arg()
	case "color", "label", "vspace", "phantom", "hphantom", "vphantom":
		p.raw()
		return nil
	case "textcolor", "colorbox":
		p.raw()
		return p.arg()
	case "tag":
		if p.i < len(p.s) && p.s[p.i] == '*' {
			p.i++
		}
		p.tag = p.raw()
		return nil
	case "displaystyle", "textstyle", "scriptstyle", "scriptscriptstyle", "limits", "nolimits", "notag", "nonumber", "hline", "rm", "bf", "it", "cr", "allowbreak", "null", "":
		return nil
	case "pmod":
		return &mnode{kind: mFence, open: "(", shut: ")", a: &mnode{kind: mRow, list: []*mnode{{kind: mAtom, text: "mod", class: 'f'}, p.arg()}}}
	case "not":
		next := p.atom()
		if next != nil && next.kind == mAtom {
			if s := map[string]string{"=": "≠", "∈": "∉", "≡": "≢", "⊂": "⊄", "∃": "∄", "∣": "∤", "∼": "≁", "≈": "≉"}[next.text]; s != "" {
				next.text = s
			}
		}
		return next
	}
	if s, ok := mathSymbols[name]; ok {
		out := &mnode{kind: mAtom, text: s.text, class: s.class}
		switch {
		case s.class == 'L':
			out.limits = !strings.Contains(name, "int")
		case s.class == 'f':
			out.limits = underLimits[name]
		case s.class == 'o' && s.text >= "α" && s.text <= "ϱ":
			out.font = "I"
		}
		return out
	}
	return &mnode{kind: mAtom, text: name, class: 'o'}
}

func refont(n *mnode, font string) {
	if n == nil {
		return
	}
	if n.kind == mAtom && n.class == 'o' && (font != "I" || n.font == "") {
		n.font = font
	}
	for _, x := range append([]*mnode{n.a, n.b, n.c}, n.list...) {
		refont(x, font)
	}
}

func (p *mparser) grid(name string) *mnode {
	name = strings.TrimSuffix(name, "*")
	if name == "array" || name == "alignedat" || name == "alignat" {
		p.raw()
	}
	if p.i < len(p.s) && p.s[p.i] == '[' { // pilihan letak seperti [t]
		for p.i < len(p.s) && p.s[p.i] != ']' {
			p.i++
		}
		p.i++
	}
	out := &mnode{kind: mGrid, text: name}
	now := []*mnode{}
	for {
		now = append(now, p.row(`\end`))
		t, n := p.peek()
		p.i += n
		if t == "&" {
			continue
		}
		if len(now) > 1 || len(now[0].list) > 0 {
			out.rows = append(out.rows, now)
		}
		now = nil
		if t == `\\` || t == `\cr` {
			if p.blank(); p.i < len(p.s) && p.s[p.i] == '[' {
				for p.i < len(p.s) && p.s[p.i] != ']' {
					p.i++
				}
				p.i++
			}
			continue
		}
		if t == "}" {
			continue
		}
		if t == `\end` {
			p.raw()
		}
		break
	}
	switch name {
	case "pmatrix":
		return &mnode{kind: mFence, open: "(", shut: ")", a: out}
	case "bmatrix":
		return &mnode{kind: mFence, open: "[", shut: "]", a: out}
	case "Bmatrix":
		return &mnode{kind: mFence, open: "{", shut: "}", a: out}
	case "vmatrix":
		return &mnode{kind: mFence, open: "|", shut: "|", a: out}
	case "Vmatrix":
		return &mnode{kind: mFence, open: "‖", shut: "‖", a: out}
	case "cases":
		return &mnode{kind: mFence, open: "{", a: out}
	}
	return out
}

/* ---------- Rumus sebagai simbol biasa ---------- */

var superscripts, subscripts = pairs("0⁰1¹2²3³4⁴5⁵6⁶7⁷8⁸9⁹+⁺−⁻=⁼(⁽)⁾aᵃbᵇcᶜdᵈeᵉfᶠgᵍhʰiⁱjʲkᵏlˡmᵐnⁿoᵒpᵖrʳsˢtᵗuᵘvᵛwʷxˣyʸzᶻAᴬBᴮDᴰEᴱGᴳHᴴIᴵJᴶKᴷLᴸMᴹNᴺOᴼPᴾRᴿTᵀUᵁVⱽWᵂβᵝγᵞδᵟθᶿφᵠχᵡ′′∗*°°"),
	pairs("0₀1₁2₂3₃4₄5₅6₆7₇8₈9₉+₊−₋=₌(₍)₎aₐeₑhₕiᵢjⱼkₖlₗmₘnₙoₒpₚrᵣsₛtₜuᵤvᵥxₓβᵦγᵧρᵨφᵩχᵪ")

func pairs(s string) map[rune]rune {
	r, out := []rune(s), map[rune]rune{}
	for i := 0; i+1 < len(r); i += 2 {
		out[r[i]] = r[i+1]
	}
	return out
}

func raised(s string, table map[rune]rune) (string, bool) {
	var out strings.Builder
	for _, c := range strings.ReplaceAll(s, " ", "") {
		if c == ',' {
			out.WriteRune(c)
			continue
		}
		x, ok := table[c]
		if !ok {
			return "", false
		}
		out.WriteRune(x)
	}
	return out.String(), true
}

// symbolNode menjadikan satu simbol sebagai rumus, atau nil bila tidak bisa digambar. Huruf kecil di atas dan di bawah
// seperti ₖ dikembalikan ke pangkat dan indeks yang sebenarnya.
func symbolNode(c rune) *mnode {
	if mathGlyphs[c] {
		return &mnode{kind: mAtom, text: string(c), class: 'o'}
	}
	for i, table := range []map[rune]rune{subscripts, superscripts} {
		for from, to := range table {
			if to != c {
				continue
			}
			small := &mnode{kind: mAtom, text: string(from), class: 'o'}
			if unicode.IsLetter(from) {
				small.font = "I"
			}
			if i == 0 {
				return &mnode{kind: mScript, a: &mnode{kind: mRow}, b: small}
			}
			return &mnode{kind: mScript, a: &mnode{kind: mRow}, c: small}
		}
	}
	return nil
}

func simple(s string) bool {
	n := 0
	for _, c := range s {
		if !unicode.IsLetter(c) && !unicode.IsDigit(c) && !unicode.Is(unicode.Mn, c) && c != '.' && c != '∞' && c != '′' && superDigit[c] == 0 {
			return false
		}
		n++
	}
	return n > 0
}

var superDigit = func() map[rune]rune {
	out := map[rune]rune{}
	for _, t := range []map[rune]rune{superscripts, subscripts} {
		for _, x := range t {
			if x > 127 {
				out[x] = 1
			}
		}
	}
	return out
}()

// alone berarti bagian pecahannya jelas walaupun tanpa kurung.
func alone(n *mnode) bool {
	list := flat(n)
	for len(list) == 1 && list[0].kind == mRow {
		list = list[0].list
	}
	if len(list) == 2 && (list[0].text == "∂" || list[0].text == "d") {
		return true
	}
	return len(list) == 1 && list[0].kind != mFrac && list[0].kind != mGrid
}

func wrapped(s string) string {
	if simple(s) {
		return s
	}
	return "(" + s + ")"
}

// plain menulis rumus dengan simbol biasa, misalnya ∑(k∈ℤ) aₖeⁱᵏˣ.
func (n *mnode) plain() string {
	if n == nil {
		return ""
	}
	switch n.kind {
	case mAtom:
		return n.text
	case mRow:
		return rowPlain(n.list)
	case mScript, mStack:
		base := n.a.plain()
		big := n.kind == mStack || n.a.kind == mAtom && (n.a.class == 'L' || n.a.class == 'f')
		tail := false
		if n.b != nil {
			s := n.b.plain()
			if x, ok := raised(s, subscripts); ok {
				base += x
			} else if s = strings.ReplaceAll(s, " ", ""); big {
				base, tail = base+"("+s+")", true
			} else if simple(s) {
				base += "_" + s
			} else {
				base += "[" + s + "]"
			}
		}
		if n.c != nil {
			s := n.c.plain()
			if x, ok := raised(s, superscripts); ok {
				if n.a.kind == mFrac || n.a.kind == mAccent && !simple(base) {
					base = "(" + base + ")"
				}
				base += x
			} else {
				base += "^" + wrapped(strings.ReplaceAll(s, " ", ""))
			}
			tail = tail || big
		}
		if tail || n.a.kind == mAtom && n.a.class == 'L' {
			base += " "
		}
		return strings.ReplaceAll(base, "′′", "″")
	case mFrac:
		if n.text != "" {
			return n.a.plain() + " pilih " + n.b.plain()
		}
		top, under := n.a.plain(), n.b.plain()
		if !alone(n.a) {
			top = wrapped(top)
		}
		if !alone(n.b) {
			under = "(" + under + ")"
		}
		return top + "/" + under
	case mRoot:
		sign := "√"
		if n.b != nil {
			if s := n.b.plain(); s == "3" {
				sign = "∛"
			} else if x, ok := raised(s, superscripts); ok {
				sign = x + "√"
			}
		}
		return sign + wrapped(n.a.plain())
	case mAccent:
		mark := map[string]string{"bar": "\u0304", "hat": "\u0302", "tilde": "\u0303", "vec": "\u20d7", "dot": "\u0307", "ddot": "\u0308", "under": "\u0332"}[n.text]
		s := n.a.plain()
		if utf8.RuneCountInString(s) == 1 {
			return s + mark
		}
		if n.text == "bar" || n.text == "under" {
			var out strings.Builder
			for _, c := range s {
				out.WriteRune(c)
				if unicode.IsLetter(c) || unicode.IsDigit(c) {
					out.WriteString(map[string]string{"bar": "\u0305", "under": "\u0332"}[n.text])
				}
			}
			return out.String()
		}
		r := []rune(s)
		if len(r) == 0 {
			return ""
		}
		return string(r[0]) + mark + string(r[1:])
	case mFence:
		if n.a.kind == mGrid && n.open == "(" {
			return "[" + n.a.plain() + "]"
		}
		if n.a.kind == mGrid && n.shut == "" {
			return "{ " + n.a.plain()
		}
		return n.open + n.a.plain() + n.shut
	case mGrid:
		var rows []string
		for _, r := range n.rows {
			var cells []string
			for _, c := range r {
				if s := strings.TrimSpace(c.plain()); s != "" {
					cells = append(cells, s)
				}
			}
			join := ", "
			if n.lines() {
				join = " "
			}
			rows = append(rows, strings.Join(cells, join))
		}
		if n.lines() {
			return strings.Join(rows, "\n")
		}
		return strings.Join(rows, "; ")
	}
	return ""
}

// lines berarti barisnya rumus yang berurutan, bukan matriks.
func (n *mnode) lines() bool {
	switch n.text {
	case "aligned", "align", "split", "gathered", "gather", "equation", "eqnarray", "alignedat", "alignat", "multline":
		return true
	}
	return false
}

// spaced menentukan apakah operasi di posisi i memang di antara dua bagian. Tanda minus di depan tidak diberi jarak.
func spaced(list []*mnode, i int) bool {
	switch c := list[i].kindClass(); c {
	case 'r':
		return true
	case 'b':
		if list[i].apart {
			return true
		}
		for j := i - 1; j >= 0; j-- {
			switch list[j].kindClass() {
			case 's':
				continue
			case 'b', 'r', 'p', '(', 'f', 'L':
				return false
			}
			return i+1 < len(list)
		}
	}
	return false
}

func (n *mnode) kindClass() byte {
	switch {
	case n.kind == mAtom:
		return n.class
	case (n.kind == mScript || n.kind == mStack) && n.a != nil && n.a.kind == mAtom && (n.a.class == 'L' || n.a.class == 'f' || n.a.class == 'r'):
		return n.a.class
	}
	return 'o'
}

func rowPlain(list []*mnode) string {
	var out strings.Builder
	for i, n := range list {
		s := n.plain()
		// 2 lalu 1/3 lalu x harus terbaca 2(1/3)x, bukan 21/3x.
		before := i > 0 && (strings.IndexByte("o)", list[i-1].kindClass()) >= 0 || list[i-1].kind == mAtom && list[i-1].class == 'f')
		after := i+1 < len(list) && strings.IndexByte("oLf(", list[i+1].kindClass()) >= 0
		if n.kind == mFrac && (before || after) {
			s = "(" + s + ")"
		} else if n.kind == mRoot && after {
			s += " "
		}
		switch k := n.kindClass(); {
		case (k == 'r' || k == 'b') && spaced(list, i):
			s = " " + s + " "
		case k == 'p':
			s += " "
		case k == 'f' && i+1 < len(list) && list[i+1].kind != mFence && list[i+1].kindClass() != '(':
			s += " "
		}
		out.WriteString(s)
	}
	return strings.TrimSpace(strings.Join(strings.FieldsFunc(out.String(), func(c rune) bool { return c == ' ' }), " "))
}

/* ---------- Mencari rumus di dalam tulisan ---------- */

var (
	reMathBlock  = regexp.MustCompile(`(?s)\\\[(.+?)\\\]`)
	reMathInline = regexp.MustCompile(`(?s)\\\((.+?)\\\)`)
	reMathFence  = regexp.MustCompile("(?s)```(?:math|latex|tex)\\s*\n(.+?)```")
	reMathDollar = regexp.MustCompile(`(?s)\$\$(.+?)\$\$`)
	reMathEnv    = regexp.MustCompile(`(?s)\\begin\{(equation|align|gather|multline|eqnarray)\*?\}.*?\\end\{(?:equation|align|gather|multline|eqnarray)\*?\}`)
	reMathOne    = regexp.MustCompile(`\$([^\s$](?:[^$\n]*?[^\s$\\])?)\$`)
	reMathItem   = regexp.MustCompile(`(?m)^\s*(?:\|.*\$\$.*|(?:[-*•]|\d{1,3}[.)])\s+\$\$[^$\n]+\$\$\s*)$`)
	reMathCode   = regexp.MustCompile("`(\\$[^`\n]+\\$)`")
	// Rumus yang tanda dolarnya hilang, misalnya hasil salin dari chat yang memakai garis bawah.
	reMathLost = regexp.MustCompile(`(^|[\s(,])_([^\n]*?)_([\s.,;:)!?]|$)`)
	reTexy     = regexp.MustCompile(`\\[a-zA-Z]{2,}|[\^_]\{`)
	reMoney    = regexp.MustCompile(`^[\d.,\s]+(?:juta|ribu|miliar|k|m|usd|sampai|to|dan|and|-)?[\d.,\s]*$`)
)

// findMath menyeragamkan semua cara menulis rumus menjadi $satu baris$ dan $$berdiri sendiri$$.
func findMath(s string) string {
	return besideCode(s, findMathIn)
}

var reAnyFence = regexp.MustCompile("(?ms)^[ \\t]*```([a-zA-Z0-9+#]*)[^\n]*\n(.*?)^[ \\t]*```[ \\t]*$")

// besideCode menjalankan f pada tulisan di luar blok kode.
func besideCode(s string, f func(string) string) string {
	if !strings.Contains(s, "```") {
		return f(s)
	}
	var out strings.Builder
	at := 0
	for _, m := range reAnyFence.FindAllStringSubmatchIndex(s, -1) {
		if codeName(s[m[2]:m[3]], s[m[4]:m[5]]) == "" {
			continue
		}
		out.WriteString(f(s[at:m[0]]))
		out.WriteString(s[m[0]:m[1]])
		at = m[1]
	}
	out.WriteString(f(s[at:]))
	return out.String()
}

// codeName mengembalikan nama bahasa blok kode, atau kosong bila isinya sebenarnya rumus atau dokumen biasa.
func codeName(name, body string) string {
	switch name = strings.ToLower(name); name {
	case "math", "latex", "tex", "markdown", "md":
		return ""
	case "", "text", "plaintext", "txt":
		if strings.HasPrefix(strings.TrimSpace(body), "#") || strings.HasPrefix(strings.TrimSpace(body), "---") {
			return ""
		}
		return "teks"
	}
	return name
}

func findMathIn(s string) string {
	if !strings.ContainsAny(s, "$\\") && !strings.Contains(s, "```") {
		return s
	}
	// Di dalam tabel dan butir daftar, rumusnya tetap sebaris.
	if strings.Contains(s, "$$") {
		s = reMathItem.ReplaceAllStringFunc(s, func(m string) string { return strings.ReplaceAll(m, "$$", "$") })
	}
	block := func(in string) string {
		return "\n$$" + strings.Join(strings.Fields(in), " ") + "$$\n"
	}
	s = reMathFence.ReplaceAllStringFunc(s, func(m string) string {
		return block(strings.Trim(reMathFence.FindStringSubmatch(m)[1], "$ \n"))
	})
	s = reMathCode.ReplaceAllString(s, "$1")
	s = reMathBlock.ReplaceAllStringFunc(s, func(m string) string { return block(m[2 : len(m)-2]) })
	s = reMathInline.ReplaceAllStringFunc(s, func(m string) string {
		return "$" + strings.Join(strings.Fields(m[2:len(m)-2]), " ") + "$"
	})
	s = reMathDollar.ReplaceAllStringFunc(s, func(m string) string { return block(m[2 : len(m)-2]) })
	if !strings.Contains(s, "$$") {
		s = reMathEnv.ReplaceAllStringFunc(s, block)
	}
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if !strings.Contains(line, "$") && strings.Contains(line, `\`) {
			line = reMathLost.ReplaceAllStringFunc(line, func(m string) string {
				p := reMathLost.FindStringSubmatch(m)
				if !reTexy.MatchString(p[2]) {
					return m
				}
				return p[1] + "$" + strings.TrimSpace(p[2]) + "$" + p[3]
			})
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// isMath membedakan rumus dari harga seperti $5 dan $10.
func isMath(s string) bool { return strings.TrimSpace(s) != "" && !reMoney.MatchString(s) }

// mathSpans mengembalikan letak rumus sebaris di s, masing masing awal, akhir, dan isinya.
func mathSpans(s string) [][4]int {
	var out [][4]int
	for off := 0; off < len(s); {
		m := reMathOne.FindStringSubmatchIndex(s[off:])
		if m == nil {
			break
		}
		a, z := off+m[0], off+m[1]
		// Angka sesudah tanda penutup berarti itu harga berikutnya.
		if a > 0 && s[a-1] == '\\' || z < len(s) && s[z] >= '0' && s[z] <= '9' || !isMath(s[off+m[2]:off+m[3]]) {
			off = a + 1
			continue
		}
		out = append(out, [4]int{a, z, off + m[2], off + m[3]})
		off = z
	}
	return out
}

// besideMath menjalankan f pada tulisan di luar rumus saja.
func besideMath(s string, f func(string) string) string {
	if !strings.Contains(s, "$") {
		return f(s)
	}
	var out strings.Builder
	at := 0
	for _, m := range mathSpans(s) {
		out.WriteString(f(s[at:m[0]]))
		out.WriteString(s[m[0]:m[1]])
		at = m[1]
	}
	out.WriteString(f(s[at:]))
	return out.String()
}

// mathWords mengubah semua rumus menjadi simbol biasa, untuk chat dan judul berkas.
func mathWords(s string) string {
	if !strings.ContainsAny(s, "$\\") {
		return s
	}
	return besideCode(s, mathWordsIn)
}

func mathWordsIn(s string) string {
	s = findMathIn(s)
	s = reMathDollar.ReplaceAllStringFunc(s, func(m string) string { return parseMath(m[2 : len(m)-2]).plain() })
	var out strings.Builder
	at := 0
	for _, m := range mathSpans(s) {
		out.WriteString(looseTex(s[at:m[0]]))
		out.WriteString(parseMath(s[m[2]:m[3]]).plain())
		at = m[1]
	}
	out.WriteString(looseTex(s[at:]))
	return reManyLines.ReplaceAllString(out.String(), "\n\n")
}

var reManyLines = regexp.MustCompile(`[ \t]*\n(?:[ \t]*\n)+[ \t]*`)

// guardTable melindungi garis tegak di dalam rumus supaya tidak dikira pemisah kolom.
func guardTable(s string) string {
	if !strings.Contains(s, "$") {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if !strings.HasPrefix(strings.TrimSpace(l), "|") {
			continue
		}
		var out strings.Builder
		at := 0
		for _, m := range mathSpans(l) {
			out.WriteString(l[at:m[0]])
			out.WriteString(strings.ReplaceAll(strings.ReplaceAll(l[m[0]:m[1]], `\|`, `\Vert `), "|", `\vert `))
			at = m[1]
		}
		lines[i] = out.String() + l[at:]
	}
	return strings.Join(lines, "\n")
}

var reLooseTex = regexp.MustCompile(`\\([a-zA-Z]{2,})`)

// looseTex mengganti perintah LaTeX yang tercecer di luar tanda dolar.
func looseTex(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	return reLooseTex.ReplaceAllStringFunc(s, func(m string) string {
		if x, ok := mathSymbols[m[1:]]; ok {
			return x.text
		}
		return m
	})
}
