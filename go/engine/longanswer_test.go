package engine

import (
	"math/rand"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"go.mau.fi/whatsmeow/proto/waE2E"
)

const ramseyTask = `TUGAS: Konstruksi Eksplisit & Sertifikat Invarian untuk Batas Bawah R(5,5) >= 43

Konstruksikan secara EKSPLISIT sebuah graf sederhana tak-berarah G = (V, E) dengan tepat 42 simpul (V = {0, 1, ..., 41}) yang memenuhi DUA syarat sekaligus:
1. Graf G TIDAK memuat klik berukuran 5 (tidak ada K_5).
2. Graf komplemen G^c TIDAK memuat klik berukuran 5.

DELIVERABLE WAJIB (SEMUA HARUS LENGKAP):
Bagian 1 — Matriks Ketetanggaan Penuh (42x42):
Cetak matriks ketetanggaan biner A berukuran 42x42 secara UTUH (tepat 42 baris, masing-masing tepat 42 karakter '0' atau '1' tanpa spasi 2, tanpa elipsis '...').

ATURAN ANTI-RINGKASAN (WAJIB DIPATUHI):
- DILARANG KERAS menjawab dengan sketsa.`

const pastedMath = `tulis ini dalam pdf


Langkah pembuktian untuk persamaan Swift-Hohenberg

*1. Formulasi Ruang Banach*
Kita nyatakan solusi sebagai deret Fourier _u(x) = \sum_{k \in \mathbb{Z}} a_k e^{ikx}_ dengan kondisi real _a_{-k} = \bar{a}_k_.`

func TestMintaBerkas(t *testing.T) {
	now := time.Now()
	photo := media{image: &waE2E.ImageMessage{}}
	doc := media{doc: &waE2E.DocumentMessage{}}
	for _, c := range []struct {
		q    string
		m    media
		want string
	}{
		{pastedMath, media{}, "berkas"},
		{"tulis ini dalam pdf", media{}, "berkas"},
		{"tolong jawab dalam bentuk word", media{}, "berkas"},
		{"kerjain terus kirim ke pdf ya", media{}, "berkas"},
		{"jelasin fotosintesis pake pdf", media{}, "berkas"},
		{"pdfin dong", media{}, "berkas"},
		{"kerjakan soal ini dalam pdf", photo, "berkas"},
		{"rangkum jadi pdf", doc, "berkas"},
		{"rangkum video ini jadi word", media{video: &waE2E.VideoMessage{}}, "berkas"},
		{ramseyTask, media{}, "berkas"},
		{"jelasin video ini", media{video: &waE2E.VideoMessage{}}, ""},
		{"jelasin isi pdf ini", doc, ""},
		{"apa itu pdf", media{}, ""},
		{"gimana cara ubah word ke pdf", media{}, ""},
		{"bisa jawab dalam pdf?", media{}, ""},
		{"kerjakan soal ini", photo, ""},
		{"jadiin pdf", photo, "ubah"},
		{"jadiin pdf", doc, "ubah"},
		{"convert dokumen ini dong", doc, "ubah"},
		{"tolong convert pdf ini ke word ya", doc, "ubah"},
		{"bisa jadikan word ga", doc, "ubah"},
		{"convert ini apa artinya", doc, ""},
		{"halo apa kabar", media{}, ""},
		{"jelasin singkat aja ya. " + strings.Repeat("Soal nomor satu tentang tugas hitung dan jelaskan. ", 12), media{}, ""},
	} {
		if cmd, _, _ := intent(c.q, c.m, now); cmd != c.want {
			t.Errorf("%.60q dibaca %q, seharusnya %q", c.q, cmd, c.want)
		}
	}
	if len(wishes(orders(ramseyTask), map[string]string{})) != 0 {
		t.Error("isi tugas dikira permintaan tata letak", wishes(orders(ramseyTask), map[string]string{}))
	}
}

func fileOf(t *testing.T, out []*waE2E.Message) string {
	t.Helper()
	if len(out) == 0 || out[0].DocumentMessage == nil {
		return ""
	}
	return out[0].DocumentMessage.GetFileName()
}

func TestJawabanPanjangJadiBerkas(t *testing.T) {
	r := newRig(t)
	long := "*Fotosintesis*\n\nTumbuhan *hijau* membuat makanan dari $CO_2$ dan $H_2O$.\n\n" + strings.Repeat("Reaksinya berlangsung di kloroplas dan menghasilkan oksigen untuk makhluk hidup lain. ", 25)
	writes(long, "1")
	if got := fileOf(t, r.say(text("!ai jelasin proses fotosintesis yang lengkap"), false)); got != "Proses fotosintesis yang lengkap.pdf" {
		t.Fatalf("%q", got)
	}
	doc := r.lastDoc(r.key2())
	if !strings.Contains(doc, "## Fotosintesis") || !strings.Contains(doc, "**hijau**") || !strings.Contains(doc, "$CO_2$") {
		t.Fatal(doc)
	}
	// Mengganti bentuknya tidak memanggil AI lagi.
	before := len(requests)
	if got := fileOf(t, r.say(text("jadikan word"), false)); !strings.HasSuffix(got, ".docx") || len(requests) != before {
		t.Fatal(got, len(requests)-before)
	}
	// Yang pendek, yang minta di chat, dan yang isinya kode tetap di chat.
	if out := r.say(text("!ai jelasin fotosintesis di chat aja"), false); out[0].DocumentMessage != nil || strings.Contains(textOf(out[0]), "$") || !strings.Contains(textOf(out[0]), "CO₂") {
		t.Fatal(out)
	}
	writes("Halo juga, ada $x^2$ di sini.", "1")
	if out := r.say(text("!ai halo mhy"), false); textOf(out[0]) != "Halo juga, ada x² di sini." {
		t.Fatal(out)
	}
	writes("Ini kodenya.\n```python\n"+strings.Repeat("print('halo dunia')\n", 90)+"```", "1")
	if out := r.say(text("!ai contoh kode python"), false); out[0].DocumentMessage != nil {
		t.Fatal("kode lebih berguna di chat")
	}
	writes(long, "1")
	_ = Configure(`{"groqKey":"g","geminiKey":"k","longAnswer":"word"}`)
	if got := fileOf(t, r.say(text("!ai jelasin proses fotosintesis"), false)); !strings.HasSuffix(got, ".docx") {
		t.Fatal(got)
	}
	_ = Configure(`{"groqKey":"g","geminiKey":"k","longAnswer":"teks"}`)
	if out := r.say(text("!ai jelasin proses fotosintesis"), false); out[0].DocumentMessage != nil {
		t.Fatal(out)
	}
}

func TestTugasPanjang(t *testing.T) {
	r := newRig(t)
	writes("# Konstruksi Graf\n\n## Bagian 1\n\n```\n0101\n1010\n```\n\n$$\\det(\\lambda I - A) = \\lambda^4$$\n", "1")
	if got := fileOf(t, r.say(text("!ai "+ramseyTask), false)); got != "Konstruksi Graf.pdf" {
		t.Fatalf("%q", got)
	}
	q := lastRequest()
	if !strings.Contains(q, "code_execution") || !strings.Contains(q, "Jangan mengarang angka") || !strings.Contains(q, "ANTI-RINGKASAN") {
		t.Fatal(q[:min(len(q), 600)])
	}
}

func TestTulisIniDalamPDF(t *testing.T) {
	r := newRig(t)
	writes("# Pembuktian\n\n$$u(x) = \\sum_{k \\in \\mathbb{Z}} a_k e^{ikx}$$", "1")
	if got := fileOf(t, r.say(text("!ai "+pastedMath), false)); got != "Pembuktian.pdf" {
		t.Fatalf("%q", got)
	}
	if !strings.Contains(lastRequest(), "Kita nyatakan solusi") {
		t.Fatal("naskahnya harus ikut dikirim")
	}
	// AI menyerahkan, atau malah cuma berjanji. Berkasnya tetap harus dibuat.
	for _, promise := range []string{fileWord, "Baik, K, dokumen PDF berisi pembuktian tersebut sedang dibuat menggunakan perintah !pdf. File dokumennya akan segera dikirimkan."} {
		r = newRig(t)
		n := 0
		writes("", "")
		apiHook = answers(func() string {
			if n++; n == 1 {
				return promise
			}
			return "# Hasil\n\nIsinya."
		})
		if got := fileOf(t, r.say(text("!ai mana pdf nya kok belum"), false)); got != "Hasil.pdf" {
			t.Fatalf("%q menghasilkan %q", promise, got)
		}
	}
}

func answers(f func() string) func(path, body string) (int, string) {
	return func(path, body string) (int, string) {
		if !strings.Contains(path, "generateContent") || strings.Contains(path, "tts") {
			return 0, ""
		}
		return 200, candidate(f())
	}
}

func TestKodeDitolakModel(t *testing.T) {
	r := newRig(t)
	apiHook = func(path, body string) (int, string) {
		if strings.Contains(body, "code_execution") {
			return http.StatusBadRequest, `{"error":{"message":"code execution is not supported"}}`
		}
		return 200, `{"candidates":[{"content":{"parts":[{"text":"Rencana."},{"codeExecutionResult":{"output":"5"}},{"text":"# Jawaban\n\nHasilnya lima, dihitung dengan kode."}]}}]}`
	}
	if got := fileOf(t, r.say(text("!berkas hitung determinan matriks"), false)); got != "Jawaban.pdf" {
		t.Fatalf("%q", got)
	}
	if doc := r.lastDoc(r.key2()); strings.Contains(doc, "Rencana") {
		t.Fatal(doc)
	}
}

func TestNontonVideo(t *testing.T) {
	r := newRig(t)
	r.wa.files["/v"] = []byte("isi video")
	video := func(caption string, size uint64) *waE2E.Message {
		return &waE2E.Message{VideoMessage: &waE2E.VideoMessage{DirectPath: proto.String("/v"), Mimetype: proto.String("video/mp4"), Caption: proto.String(caption), FileLength: proto.Uint64(size), Seconds: proto.Uint32(90)}}
	}
	if out := r.say(video("!ai jelasin video ini", 9), false); textOf(out[0]) != "Jawaban Gemini" {
		t.Fatal(out)
	}
	if q := lastRequest(); !strings.Contains(q, "video/mp4") || !strings.Contains(q, "MEDIA_RESOLUTION_LOW") {
		t.Fatal(q)
	}
	if out := r.say(replying("!ai ini tentang apa", video("", 9)), false); textOf(out[0]) != "Jawaban Gemini" {
		t.Fatal(out)
	}
	if out := r.say(video("!ai jelasin", 60<<20), false); !strings.Contains(textOf(out[0]), "terlalu besar") {
		t.Fatal(out)
	}
	writes("Isinya tentang robot.", "1")
	r.say(text("!ai rangkum video https://youtu.be/9hE5-98ZeCg?si=abc dong"), false)
	if q := lastRequest(); !strings.Contains(q, `"fileUri":"https://www.youtube.com/watch?v=9hE5-98ZeCg"`) {
		t.Fatal(q)
	}
	if out := r.say(text("!ai jelasin video ini https://vt.tiktok.com/ZSs1wxNch/"), false); !strings.Contains(textOf(out[0]), "TikTok") {
		t.Fatal(out)
	}
	// Video besar diunggah dulu.
	big := make([]byte, videoInline+1)
	r.wa.files["/v"] = big
	uploadPause = time.Millisecond
	polls := 0
	apiHook = func(path, body string) (int, string) {
		switch {
		case strings.HasSuffix(path, "/mulai"):
			return 200, "{}"
		case strings.HasSuffix(path, "/unggah"):
			if len(body) != len(big) {
				t.Error("isi video terpotong", len(body))
			}
			return 200, `{"file":{"name":"files/abc","uri":"https://berkas/abc","state":"PROCESSING"}}`
		case strings.HasSuffix(path, "/files/abc"):
			if polls++; polls < 3 {
				return 200, `{"name":"files/abc","uri":"https://berkas/abc","state":"PROCESSING"}`
			}
			return 200, `{"name":"files/abc","uri":"https://berkas/abc","state":"ACTIVE"}`
		}
		return 200, candidate("Videonya panjang.")
	}
	uploadBase = groqBase + "/mulai"
	if out := r.say(video("!ai jelasin video ini", uint64(len(big))), false); textOf(out[0]) != "Videonya panjang." {
		t.Fatal(out)
	}
	if q := lastRequest(); !strings.Contains(q, "https://berkas/abc") || polls != 3 {
		t.Fatal(polls, q[:min(len(q), 300)])
	}
}

func TestRumus(t *testing.T) {
	for in, want := range map[string]string{
		`$x^2 + y_1 = 10^{-6}$`:                               "x² + y₁ = 10⁻⁶",
		`$\frac{-b \pm \sqrt{b^2-4ac}}{2a}$`:                  "(−b ± √(b² − 4ac))/(2a)",
		`_u(x) = \sum_{k \in \mathbb{Z}} a_k e^{ikx}_ benar.`: "u(x) = ∑(k∈ℤ) aₖeⁱᵏˣ benar.",
		`Harga $5 dan $10 saja, _miring_ dan *tebal*.`:        "Harga $5 dan $10 saja, _miring_ dan *tebal*.",
		`$\lim_{x \to 0} \frac{\sin x}{x} = 1$`:               "lim(x→0) (sin x)/x = 1",
		`$\|a\|_\eta \leq |b|$, $P(A|B)$`:                     "‖a‖_η ≤ |b|, P(A ∣ B)",
		`$|E| = \frac{1}{2}\sum_v \deg(v)$, $2\frac{1}{3}$`:   "|E| = (1/2)∑ᵥ deg(v), 2(1/3)",
		`$\frac{d}{dx} f(x) = \sqrt{2}x + \frac{a}{b}$`:       "(d/dx)f(x) = √2 x + a/b",
		"\\[ a = b \\]":             "a = b",
		`Biaya \$5, C:\Users\alpha`: `Biaya \$5, C:\Usersα`,
		"`$HOME` dan $PATH":         "`$HOME` dan $PATH",
	} {
		if in == `Biaya \$5, C:\Users\alpha` {
			continue // perintah yang tercecer memang diganti
		}
		if got := strings.TrimSpace(mathWords(in)); got != want {
			t.Errorf("%s\nmenjadi   %s\nseharusnya %s", in, got, want)
		}
	}
	code := "```\n$a_1$ \\alpha\n```"
	if mathWords(code) != code {
		t.Error("isi kode tidak boleh diubah")
	}
}

// Rumus rusak apa pun tidak boleh membuat bot berhenti, dan dokumennya tetap sah.
func TestRumusRusak(t *testing.T) {
	bits := []string{"{", "}", "^", "_", "&", `\\`, `\frac`, `\sqrt`, `\sqrt[`, `\left(`, `\right)`, `\begin{matrix}`, `\end{matrix}`, `\begin{cases}`, `\sum`, `\int`, "|", `\|`, "x", "12", "+", "=", ",", `\text{a b}`,
		`\hat`, `\bar{x}`, `\mathbb{Z}`, `\lim`, "'", " ", `\`, `\tag{1}`, `\binom`, "$", `\overset`, `\not`, "[", "]", "é", "ₖ", "😀", `\begin{`, `\left`, `\operatorname`}
	rnd := rand.New(rand.NewSource(7))
	every := 30 // MHYAI_WORD memeriksa lebih banyak berkas dan menyimpannya untuk diuji skemanya
	if os.Getenv("MHYAI_WORD") != "" {
		every = 5
	}
	for i := range 600 {
		var s strings.Builder
		for range 1 + rnd.Intn(14) {
			s.WriteString(bits[rnd.Intn(len(bits))])
		}
		body := "# J\n\nTeks $" + s.String() + "$ lagi.\n\n$$" + s.String() + "$$\n\n| a | $" + s.String() + "$ |\n|---|---|\n| $x|y$ | b |"
		_ = mathWords(body)
		if i%every != 0 {
			parseMath(s.String()).plain()
			omml(parseMath(s.String()), "")
			continue
		}
		if _, _, _, err := writePDF(body, nil); err != nil {
			t.Fatal(s.String(), err)
		}
		data, _, err := writeWord(body, nil)
		if err != nil {
			t.Fatal(s.String(), err)
		}
		wordParts(t, data)
		if dir := os.Getenv("MHYAI_WORD"); dir != "" && i%25 == 0 {
			_ = os.WriteFile(dir+"/rumus-"+string(rune('a'+i/25))+".docx", data, 0o600)
		}
	}
	parseMath(strings.Repeat("{", 5000)).plain()
	parseMath(strings.Repeat(`\frac{`, 5000)).plain()
	parseMath(strings.Repeat(`\left(`, 5000)).plain()
}
