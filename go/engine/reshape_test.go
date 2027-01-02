package engine

import (
	"bytes"
	"image"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/go-pdf/fpdf"
	"go.mau.fi/whatsmeow/proto/waE2E"
)

const reshapeSample = "---\ngaya: resmi\n---\n# Laporan Uji\n\n:::sampul\nBudi Santoso\n:::\n\n# BAB I\n# PENDAHULUAN\n\n## A. Latar Belakang\n\n" +
	"Kalimat pembuka yang cukup panjang supaya turun ke baris berikutnya dan terlihat apakah paragrafnya disambung lagi dengan benar sesudah diubah bolak balik.\n\n" +
	"1. Langkah pertama\n2. Langkah kedua\n\n| No | Nama | Nilai |\n|---|---|---:|\n| 1 | Sensor suhu | 25,5 |\n| 2 | Sensor jarak | 30,1 |\n\n![Foto alat](foto 1)\n\n## B. Penutup\n\nSelesai.\n"

func sampleArt() gallery { return gallery{"foto 1": {jpg(400, 200), 400, 200}} }

func wordPart(t *testing.T, data []byte, name string) string {
	t.Helper()
	f, err := openZip(data)
	if err != nil || f.files[name] == nil {
		t.Fatal(name, err)
	}
	return string(zipBig(f.files[name]))
}

func blankShot(int) (image.Image, error) { return image.NewRGBA(image.Rect(0, 0, 595, 842)), nil }

func pdfWords(t *testing.T, data []byte) string {
	t.Helper()
	f, err := openPDF(data)
	if err != nil {
		t.Fatal(err)
	}
	var s strings.Builder
	for _, p := range f.pages(0) {
		for _, l := range linesOf(f.page(p).marks) {
			s.WriteString(l.text() + "\n")
		}
	}
	return s.String()
}

func TestWordKePDF(t *testing.T) {
	doc, _, err := writeWord(reshapeSample, sampleArt())
	if err != nil {
		t.Fatal(err)
	}
	_, want, _, err := writePDF(reshapeSample, sampleArt())
	if err != nil {
		t.Fatal(err)
	}
	out, pages, lost, err := docxToPDF(doc)
	if err != nil || pages != want || len(lost) > 0 || !bytes.Contains(out, []byte("/DCTDecode")) {
		t.Fatal(pages, want, lost, err)
	}
	text := pdfWords(t, out)
	for _, s := range []string{"LAPORAN UJI", "Budi Santoso", "PENDAHULUAN", "A. Latar Belakang", "1. Langkah pertama", "Sensor jarak 30,1", "Gambar 1. Foto alat"} {
		if !strings.Contains(strings.ToUpper(text), strings.ToUpper(s)) {
			t.Errorf("%q hilang dari\n%s", s, text)
		}
	}
}

// docXML membungkus isi dokumen Word buatan tangan.
func docXML(body string) []byte {
	return zipOf(map[string]string{"word/document.xml": `<w:document ` + wordSpaces + `><w:body>` + body + `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720"/></w:sectPr></w:body></w:document>`})
}

func TestWordAneh(t *testing.T) {
	p := func(s string) string { return `<w:p><w:r><w:t xml:space="preserve">` + s + `</w:t></w:r></w:p>` }
	for name, c := range map[string]struct {
		body string
		want []string
	}{
		"kosong":        {"", nil},
		"ganti halaman": {`<w:p><w:r><w:t>Satu</w:t></w:r><w:r><w:br w:type="page"/></w:r><w:r><w:t>Dua</w:t></w:r></w:p>`, []string{"Satu", "Dua"}},
		"kata panjang":  {p(strings.Repeat("panjang", 60)), []string{"panjangpanjang"}},
		"sel gabungan": {`<w:tbl><w:tblPr/><w:tblGrid><w:gridCol w:w="2000"/><w:gridCol w:w="2000"/></w:tblGrid><w:tr><w:tc><w:tcPr><w:vMerge w:val="restart"/></w:tcPr>` + p("Tegak") + `</w:tc><w:tc>` + p("Atas") + `</w:tc></w:tr>` +
			`<w:tr><w:tc><w:tcPr><w:vMerge/></w:tcPr><w:p/></w:tc><w:tc>` + p("Bawah") + `</w:tc></w:tr><w:tr><w:tc><w:tcPr><w:gridSpan w:val="2"/></w:tcPr>` + p("Lebar") + `</w:tc></w:tr></w:tbl>`, []string{"Tegak", "Atas", "Bawah", "Lebar"}},
		"baris setinggi halaman": {`<w:tbl><w:tblGrid><w:gridCol w:w="3000"/></w:tblGrid><w:tr><w:tc>` + strings.Repeat(p("isi sel yang panjang sekali supaya turun"), 150) + `</w:tc></w:tr></w:tbl>` + p("Sesudahnya"), []string{"Sesudahnya"}},
		"kolom tanpa lebar":      {`<w:tbl><w:tr><w:tc>` + p("A1") + `</w:tc><w:tc>` + p("B1") + `</w:tc></w:tr></w:tbl>`, []string{"A1 B1"}},
		"rumus":                  {`<w:p><m:oMath><m:f><m:num><m:r><m:t>a</m:t></m:r></m:num><m:den><m:r><m:t>b</m:t></m:r></m:den></m:f></m:oMath><w:r><w:t> cukup</w:t></w:r></w:p>`, []string{"cukup"}},
		"hasil telusur":          {`<w:p><w:ins><w:r><w:t>masuk</w:t></w:r></w:ins><w:del><w:r><w:delText>buang</w:delText></w:r></w:del></w:p>`, []string{"masuk"}},
		"emoji dan arab":         {p("halo 😀 سلام"), []string{"halo"}},
	} {
		done := make(chan bool)
		go func() {
			defer close(done)
			out, pages, lost, err := docxToPDF(docXML(c.body))
			if err != nil || pages < 1 {
				t.Error(name, pages, err)
				return
			}
			text := pdfWords(t, out)
			for _, w := range c.want {
				if !strings.Contains(strings.ReplaceAll(text, "\n", " "), w) {
					t.Errorf("%s, %q hilang dari %q", name, w, text)
				}
			}
			if name == "emoji dan arab" && lost["huruf"] == 0 {
				t.Error("huruf yang hilang tidak dilaporkan")
			}
		}()
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Fatal(name, "macet")
		}
	}
}

func TestPDFKeWord(t *testing.T) {
	pdf, _, _, err := writePDF(reshapeSample, sampleArt())
	if err != nil {
		t.Fatal(err)
	}
	out, _, lost, err := pdfToWord(pdf, blankShot)
	if err != nil || len(lost) > 0 {
		t.Fatal(lost, err)
	}
	text, err := officeContent("docx", out)
	if err != nil {
		t.Fatal(err)
	}
	flat := strings.Join(strings.Fields(text), " ")
	for _, s := range []string{"LAPORAN UJI", "Kalimat pembuka yang cukup panjang supaya turun ke baris berikutnya dan terlihat apakah paragrafnya disambung lagi dengan benar sesudah diubah bolak balik.", "Langkah kedua", "Sensor suhu", "30,1", "Selesai."} {
		if !strings.Contains(strings.ToUpper(flat), strings.ToUpper(s)) {
			t.Errorf("%q hilang dari\n%s", s, flat)
		}
	}
	doc := wordPart(t, out, "word/document.xml")
	if strings.Count(doc, "<w:tbl>") != 1 || strings.Count(doc, "<w:tc>") != 9 || strings.Count(doc, "<pic:pic ") != 1 || !strings.Contains(doc, `<w:outlineLvl w:val="0"/>`) {
		t.Fatal(strings.Count(doc, "<w:tbl>"), strings.Count(doc, "<w:tc>"), strings.Count(doc, "<pic:pic "))
	}
	// Hasilnya sendiri harus bisa dibuka lagi.
	if _, pages, _, err := docxToPDF(out); err != nil || pages < 2 {
		t.Fatal(pages, err)
	}
}

func TestPDFTerkunci(t *testing.T) {
	build := func(user string) []byte {
		p := fpdf.New("P", "mm", "A4", "")
		p.SetProtection(fpdf.CnProtectPrint, user, "pemilik")
		p.AddPage()
		p.SetFont("Times", "", 12)
		p.MultiCell(0, 6, "Tulisan di dalam PDF yang dilindungi dari penyuntingan.", "", "L", false)
		var b bytes.Buffer
		_ = p.Output(&b)
		return b.Bytes()
	}
	out, _, _, err := pdfToWord(build(""), blankShot)
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := officeContent("docx", out); !strings.Contains(text, "dilindungi dari penyuntingan") {
		t.Fatal(text)
	}
	if _, _, _, err := pdfToWord(build("rahasia"), blankShot); err != errLocked {
		t.Fatal(err)
	}
}

// Berkas rusak tidak boleh membuat bot macet.
func TestBerkasRusak(t *testing.T) {
	pdf, _, _, _ := writePDF(reshapeSample, sampleArt())
	doc, _, _ := writeWord(reshapeSample, sampleArt())
	rnd := rand.New(rand.NewSource(7))
	for i := range 60 {
		for k, src := range [][]byte{pdf, doc} {
			bad := append([]byte{}, src...)
			if i%3 == 0 {
				bad = bad[:rnd.Intn(len(bad))]
			}
			for range 1 + rnd.Intn(40) {
				if len(bad) > 0 {
					bad[rnd.Intn(len(bad))] = byte(rnd.Intn(256))
				}
			}
			done := make(chan bool)
			go func() {
				defer close(done)
				if k == 0 {
					_, _, _, _ = pdfToWord(bad, blankShot)
				} else {
					_, _, _, _ = docxToPDF(bad)
				}
			}()
			select {
			case <-done:
			case <-time.After(20 * time.Second):
				t.Fatal("macet di contoh", i, k)
			}
		}
	}
}

func TestPerintahUbah(t *testing.T) {
	r := newRig(t)
	pdf, _, _, _ := writePDF(reshapeSample, sampleArt())
	doc, _, _ := writeWord(reshapeSample, sampleArt())
	scan, _, _ := buildPDF([][]byte{jpg(600, 800)})
	r.wa.files["/p"], r.wa.files["/w"], r.wa.files["/s"], r.wa.files["/i"], r.wa.files["/t"] = pdf, doc, scan, jpg(300, 200), []byte("nama;nilai\nBudi;90\n")
	r.wa.files["/x"] = zipOf(map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Nilai" r:id="a"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="a" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/styles.xml":              `<styleSheet><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/><xf numFmtId="3"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData><row><c r="A1" t="inlineStr"><is><t>Tanggal</t></is></c><c r="B1" t="inlineStr"><is><t>Biaya</t></is></c></row><row><c r="A2" s="1"><v>46389</v></c><c r="B2" s="2"><v>1500000</v></c></row></sheetData></worksheet>`,
	})
	word := func(caption string) *waE2E.Message { return docMsg("/w", "Tugas Akhir.docx", wordMime, caption) }
	asPdf := func(caption string) *waE2E.Message { return docMsg("/p", "Modul.pdf", "application/pdf", caption) }
	chatText = "# Hasil Baca\n\nIsi dari AI."
	for _, c := range []struct {
		m    *waE2E.Message
		want string
		ai   bool
	}{
		{word("!ai jadikan pdf"), "Tugas Akhir.pdf", false},
		{replying("!ai jadikan ini pdf dong", word("")), "Tugas Akhir.pdf", false},
		{replying("!pdf", word("")), "Tugas Akhir.pdf", false},
		{replying("!ubah", word("")), "Tugas Akhir.pdf", false},
		{asPdf("!ai convert ke word"), "Modul.docx", false},
		{asPdf("!ai tolong convert pdf ini ke word"), "Modul.docx", false},
		{asPdf("!ai convert dokumen ini"), "Modul.docx", false},
		{replying("!word", asPdf("")), "Modul.docx", false},
		{replying("!berkas jadikan word", asPdf("")), "Modul.docx", false},
		{docMsg("/x", "Data.xlsx", "", "!ai jadikan pdf"), "Data.pdf", false},
		{docMsg("/t", "nilai.csv", "text/csv", "!ai jadikan word"), "nilai.docx", false},
		{docMsg("/s", "scan.pdf", "application/pdf", "!ai jadikan word"), ".docx", true},
		{img("/i", "!ai jadikan pdf"), ".pdf", false},
	} {
		before := len(requests)
		out := r.say(c.m, false)
		if len(out) == 0 || !strings.HasSuffix(out[0].GetDocumentMessage().GetFileName(), c.want) {
			t.Fatal(c.want, textOf(c.m), out)
		}
		if used := len(requests) > before; used != c.ai {
			t.Errorf("%s memakai AI %v", c.want, used)
		}
		if c.ai && (len(out) < 2 || !strings.Contains(textOf(out[1]), "hasil scan")) {
			t.Error("tidak memberi tahu soal scan", out)
		}
	}
	if out := r.say(word("!ai jadikan word"), false); len(out) != 1 || !strings.Contains(textOf(out[0]), "memang sudah Word") {
		t.Fatal(out)
	}
	if text, _, _ := sheetPages("Data", r.wa.files["/x"]); !strings.Contains(text, "| 02/01/2027 | 1.500.000 |") {
		t.Fatal(text)
	}
}

func TestAngkaExcel(t *testing.T) {
	for _, c := range [][3]string{{"0.256", "0.0%", "25,6%"}, {"1234567.5", "#,##0.00", "1.234.567,50"}, {"24050630001", "", "24050630001"}, {"46389.5", "dd/mm/yyyy hh:mm", "02/01/2027 12.00"},
		{"0.75", "h:mm", "18.00"}, {"1500", `"Rp"#,##0`, "Rp1.500"}, {"3.14159", "", "3,14159"}, {"teks", "", "teks"}, {"-1234", "#,##0", "-1.234"}} {
		if got := cellNumber(c[0], c[1], false); got != c[2] {
			t.Errorf("%s dengan %s menjadi %s, seharusnya %s", c[0], c[1], got, c[2])
		}
	}
}
