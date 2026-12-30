package engine

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"go.mau.fi/whatsmeow/proto/waE2E"
)

func TestJenisBerkas(t *testing.T) {
	for q, want := range map[string]string{
		"jadikan word":        asWord,
		"jadiin word dong":    asWord,
		"kirim wordnya":       asWord,
		"versi docx-nya mana": asWord,
		"buatkan makalah energi surya dalam bentuk word":      asWord,
		"buatkan makalah tentang energi surya, word":          asWord,
		"buatkan makalah tentang energi surya format word ya": asWord,
		"buatkan makalah tentang energi surya word dong":      asWord,
		"buatkan file word tentang robot":                     asWord,
		"word tentang robot":                                  asWord,
		"ubah pdf tadi jadi word":                             asWord,
		"jangan pdf, word aja":                                asWord,
		"kirim filenya dalam bentuk .docx":                    asWord,
		"ubah word ini jadi pdf":                              asPDF,
		"buatkan pdf jadwal piket":                            asPDF,
		"minta pdf aja jangan word":                           asPDF,
		"buatkan proposal, kirim pdf dan wordnya":             asBoth,
		"kirim word sama pdfnya":                              asBoth,
		"buatkan surat izin pdf + word":                       asBoth,
		"buatkan makalah tentang microsoft word":              "",
		"buatkan modul belajar microsoft word":                "",
		"buatkan makalah tentang cara pakai word":             "",
		"buatkan rpp materi microsoft word dan excel":         "",
		"buatkan surat izin":                                  "",
		"tugas crossword dan password":                        "",
	} {
		if got := fileKind(q); got != want {
			t.Errorf("%q dibaca %q, seharusnya %q", q, got, want)
		}
	}
	for q, want := range map[string]bool{
		"jadikan word dong": true, "kirim wordnya ya kak": true, "versi pdf dan wordnya mana": true, "makalahnya jadiin word": true, "ubah ke word": true,
		"jadikan word tapi spasi 2": false, "buatkan word tentang robot": false, "tambah daftar pustaka lalu kirim wordnya": false, "kirim lagi": false,
	} {
		if onlyKind(q) != want {
			t.Errorf("%q", q)
		}
	}
}

// wordParts membuka berkas Word dan memastikan semua isinya XML yang sah.
func wordParts(t *testing.T, data []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range z.File {
		body := string(zipEntry(f))
		if strings.HasSuffix(f.Name, ".jpeg") {
			if !strings.HasPrefix(body, "\xff\xd8") {
				t.Fatal(f.Name)
			}
			continue
		}
		d := xml.NewDecoder(strings.NewReader(body))
		for {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(f.Name, err)
			}
		}
		out[f.Name] = body
	}
	return out
}

func TestWordLengkap(t *testing.T) {
	data, title, err := writeWord("---\ngaya: resmi\nspasi: 1.5\nmargin: 4 4 3 3\nnomor awal: romawi\ndaftar isi: ya\nkepala: Makalah & Tugas\n---\n# Energi <Surya>\n\n:::sampul\nMakalah\n\nNama: Budi\nNIM: 123\n\nUNIVERSITAS CONTOH\n:::\n\n# KATA PENGANTAR\n\nTerima kasih.\n\n"+
		"# BAB I\n# PENDAHULUAN\n\n## A. Latar\n\nTulisan **tebal** dan *miring* √2 ≤ 3.\n\n1. satu\n   a. anak\n2. dua\n\n## B. Data\n\n1. mulai lagi\n\n| No | Nama |\n|---|---|\n| 1 | A & B |\n\n- [x] selesai\n\n:::ttd\nKetua | Sekretaris\n\nAndi | Siti\n:::\n", nil)
	if err != nil || title != "Energi <Surya>" {
		t.Fatal(title, err)
	}
	p := wordParts(t, data)
	doc := p["word/document.xml"]
	for _, want := range []string{`w:val="Heading1"`, `w:val="Heading2"`, "TOC \\o &quot;1-2&quot;", "PAGEREF _Toc700002", `w:fmt="lowerRoman"`, `w:fmt="decimal" w:start="1"`, "<w:tblHeader/>", "w14:checkbox", "√2 ≤ 3", `w:top="2268"`, `w:left="2268"`, "A &amp; B"} {
		if !strings.Contains(doc, want) {
			t.Error("tidak ada", want)
		}
	}
	if !strings.Contains(p["word/styles.xml"], `w:line="360"`) || !strings.Contains(p["word/styles.xml"], "Times New Roman") {
		t.Error("spasi atau hurufnya salah")
	}
	if !strings.Contains(p["word/header1.xml"], "Makalah &amp; Tugas") || !strings.Contains(p["word/footer1.xml"], " PAGE ") {
		t.Error("kepala atau nomor halamannya salah")
	}
	// Butir, daftar pertama beserta anaknya, dan daftar kedua yang mulai dari satu lagi.
	if n := strings.Count(p["word/numbering.xml"], "<w:num "); n != 3 {
		t.Error("jumlah daftarnya", n)
	}
	read, err := officeContent("docx", data)
	if err != nil || !strings.Contains(read, "Tulisan tebal dan miring") || !strings.Contains(read, "UNIVERSITAS CONTOH") {
		t.Fatal(read, err)
	}
}

func TestWordBerantakan(t *testing.T) {
	long := strings.Repeat("kata ", 3000)
	texts := []string{
		"", "   ", "satu baris saja", "# Judul", "```\n# Judul\nisi\n```", "---\nkolom: 3\narah: mendatar\n---\n# Judul\n\n" + long,
		"| a |\n|---|\n| b |", "| a | b | c |\n| 1 |\n| 1 | 2 | 3 | 4 |\n\n| lagi | tabel |\n|--|--|\n| x | y |", ":::kotak\n| a | b |\n|---|---|\n| 1 | 2 |", ":::sampul\nA\n:::", ":::ttd\nAndi",
		"---\ngaya: modern\n---\n:::sampul\nA\n\nB\n\nC\n\nD\n:::\n\\halaman\n\\halaman\n| a | b |\n|---|---|\n| 1 | " + long + " |\n\n:::kotak\n" + long + "\n:::",
		"---\ngaya: minimalis\ndaftar isi: ya\nkertas: a5\n---\n# X\n\nisi tanpa bab", "---\ndaftar isi: ya\nnomor awal: romawi\n---\n# X\n\n# BAB I\n\n---\n\n---\n\n9. sembilan\n10. sepuluh\n    - anak\n        - cucu\n            - cicit\n                - lagi\n\nZ. huruf\n\x01\x02\u200b\U00010000🎉",
		"> kutip\n\n- [ ]\n- [x] \n\n**\n\n* *\n\n<u></u>", "---\nhuruf: Georgia\nukuran: 20\nmargin: 6\nkertas: a5\n---\n# Judul " + long[:200] + "\n\n:::sampul\n" + long[:900] + "\n\n" + long[:900] + "\n:::",
	}
	for _, text := range messy() {
		for _, look := range []string{"resmi", "modern", "minimalis"} {
			opts, body := splitLayout(text)
			opts["gaya"] = look
			texts = append(texts, joinLayout(opts, body))
		}
	}
	for i, s := range texts {
		data, _, err := writeWord(s, oddArt())
		if err != nil {
			t.Fatal(i, err)
		}
		p := wordParts(t, data)
		if !strings.Contains(p["word/document.xml"], "<w:sectPr>") {
			t.Fatal(i)
		}
		if dir := os.Getenv("MHYAI_WORD"); dir != "" {
			_ = os.WriteFile(dir+"/acak-"+strconv.Itoa(i)+".docx", data, 0o600)
		}
	}
}

func TestKirimWord(t *testing.T) {
	r := newRig(t)
	defer func() { chatText = "**Halo** dari Groq" }()
	names := func(q string) string {
		t.Helper()
		var out []string
		for _, m := range r.say(text(q), false) {
			if d := m.DocumentMessage; d != nil {
				ext := d.GetFileName()[strings.LastIndex(d.GetFileName(), "."):]
				if (ext == ".docx") != (d.GetMimetype() == wordMime) {
					t.Fatal(d.GetFileName(), d.GetMimetype())
				}
				out = append(out, ext)
			}
		}
		return strings.Join(out, " ")
	}
	chatText = "# Energi Surya\n\nIsi makalah."
	for _, c := range [][2]string{
		{"!word surat izin", ".docx"}, {"!ai buatkan makalah energi surya dalam bentuk word", ".docx"}, {"!ai bikin word tentang robot", ".docx"},
		{"!berkas proposal lomba, pdf dan word", ".pdf .docx"}, {"!ai buatkan surat izin", ".pdf"},
	} {
		if got := names(c[0]); got != c[1] {
			t.Fatalf("%s menghasilkan %q", c[0], got)
		}
	}
	// Ganti bentuk tidak memakai AI sama sekali.
	before := len(requests)
	for _, c := range [][2]string{{"jadikan word dong", ".docx"}, {"pdfnya juga", ".pdf"}, {"kirim word dan pdfnya", ".pdf .docx"}, {"!word", ".docx"}} {
		if got := names(c[0]); got != c[1] {
			t.Fatalf("%s menghasilkan %q", c[0], got)
		}
	}
	if len(requests) != before {
		t.Fatal("ganti bentuk tidak perlu AI")
	}
	// Revisi mengikuti bentuk terakhir.
	if got := names("tambahkan penutup"); got != ".docx" {
		t.Fatal(got)
	}
	// Membalas berkas buatan bot.
	doc := &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{FileName: proto.String("Energi Surya.docx"), Mimetype: proto.String(wordMime), DirectPath: proto.String("/tidak-ada")}}
	out := r.say(replying("!ai jadikan pdf", doc), false)
	if len(out) != 1 || out[0].DocumentMessage.GetFileName() != "Energi Surya.pdf" {
		t.Fatal(out)
	}
	// Foto tulisan bisa dijadikan Word.
	r.wa.files["/i"] = jpg(20, 20)
	out = r.say(img("/i", "!ai jadikan word"), false)
	if len(out) == 0 || !strings.HasSuffix(out[0].DocumentMessage.GetFileName(), ".docx") {
		t.Fatal(out)
	}
	if !strings.Contains(lastRequest(), "apa adanya") {
		t.Fatal(lastRequest())
	}
}
