package engine

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func audioMsg(path string) *waE2E.Message {
	return &waE2E.Message{AudioMessage: &waE2E.AudioMessage{DirectPath: proto.String(path)}}
}

func docMsg(path, name, mime, caption string) *waE2E.Message {
	return &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{DirectPath: proto.String(path),
		FileName: proto.String(name), Mimetype: proto.String(mime), Caption: proto.String(caption)}}
}

func TestSesiNgobrol(t *testing.T) {
	r := newRig(t)
	now := time.Now()
	r.now = func() time.Time { return now }
	if out := r.say(text("halo tanpa panggil"), false); len(out) != 0 {
		t.Fatalf("tanpa !ai harus diam, %v", out)
	}
	textOfReply(t, r.say(text("!ai halo"), false))
	now = now.Add(2 * time.Minute)
	textOfReply(t, r.say(text("terus gimana"), false))
	now = now.Add(2 * time.Minute) // geser, dihitung dari pesan terakhir
	textOfReply(t, r.say(text("lanjut"), false))
	// grup belum pernah memanggil
	if out := r.say(text("lanjut"), true); len(out) != 0 {
		t.Fatalf("sesi pribadi tidak boleh berlaku di grup, %v", out)
	}
	now = now.Add(4 * time.Minute)
	if out := r.say(text("masih di situ"), false); len(out) != 0 {
		t.Fatalf("lewat 3 menit harus diam, %v", out)
	}
	textOfReply(t, r.say(text("!ai halo"), false))
	if got := textOfReply(t, r.say(text("!stop"), false)); !strings.Contains(got, "kututup") {
		t.Fatal(got)
	}
	if out := r.say(text("halo"), false); len(out) != 0 {
		t.Fatalf("sesudah !stop harus diam, %v", out)
	}
}

func TestSesiGrupHanyaPemanggil(t *testing.T) {
	r := newRig(t)
	textOfReply(t, r.say(text("!ai halo"), true))
	textOfReply(t, r.say(text("terus"), true))
	other := types.NewJID("628777", types.DefaultUserServer)
	send := func(sender types.JID, m *waE2E.Message) int {
		r.seq++
		r.wa.sent = nil
		r.handle(&events.Message{Message: m, Info: types.MessageInfo{
			MessageSource: types.MessageSource{Chat: types.NewJID("12036", types.GroupServer), Sender: sender, IsGroup: true},
			ID:            fmt.Sprintf("X%d", r.seq), Timestamp: time.Now()}})
		return len(r.wa.sent)
	}
	if send(other, text("aku ikut")) != 0 {
		t.Fatal("orang lain di grup tidak boleh dilanjutkan")
	}
	sender := types.NewJID("628999", types.DefaultUserServer)
	reply := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("iya bro"),
		ContextInfo: &waE2E.ContextInfo{Participant: proto.String(other.String()), QuotedMessage: text("x")}}}
	if send(sender, reply) != 0 {
		t.Fatal("balasan ke orang lain tidak boleh dijawab")
	}
	if send(sender, replying("lihat @628777", nil, other.String())) != 0 {
		t.Fatal("tag orang lain tidak boleh dijawab")
	}
}

func TestVnDibalasVn(t *testing.T) {
	r := newRig(t)
	r.wa.files["/a"] = []byte("OggS")
	textOfReply(t, r.say(text("!ai halo"), false))
	out := r.say(audioMsg("/a"), false)
	if len(out) != 1 || out[0].AudioMessage == nil || !out[0].AudioMessage.GetPTT() {
		t.Fatalf("VN harus dibalas VN, %v", out)
	}
	ttsStatus = 429
	textOfReply(t, r.say(audioMsg("/a"), false))
}

func TestIngatanDanLupa(t *testing.T) {
	r := newRig(t)
	textOfReply(t, r.say(text("!ai namaku Budi"), false))
	textOfReply(t, r.say(text("!ai siapa namaku"), false))
	if !strings.Contains(requests[len(requests)-1], "namaku Budi") {
		t.Fatal("obrolan sebelumnya tidak dikirim")
	}
	// bertahan setelah aplikasi dimulai ulang
	b := newBot(r.dir, r.host, r.wa)
	key := "628999@s.whatsapp.net|628999@s.whatsapp.net"
	if past, _ := b.past(key); len(past) < 4 {
		t.Fatalf("ingatan hilang, %v", past)
	}
	if st, err := os.Stat(b.memoryPath(key)); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatal("izin berkas ingatan", err)
	}
	for i := 0; i < 14; i++ {
		textOfReply(t, r.say(text("lanjut"), false))
	}
	past, summary := r.past(key)
	if summary == "" || len(past) > memoryKeep {
		t.Fatalf("ingatan lama tidak dipadatkan, %d %q", len(past), summary)
	}
	if got := textOfReply(t, r.say(text("! lupa"), false)); !strings.Contains(got, "hapus") {
		t.Fatal(got)
	}
	if past, summary := r.past(key); len(past) != 0 || summary != "" {
		t.Fatal("!lupa tidak menghapus")
	}
}

var realNews, realWiki, realCommons = newsBase, wikiBase, commonsBase

func fakeSearch(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if strings.HasSuffix(q.URL.Path, "/news") {
			fmt.Fprint(w, `<rss xmlns:News="https://www.bing.com/news/search"><channel><item><title>Robot baru</title>`+
				`<link>http://www.bing.com/news/apiclick.aspx?url=https%3a%2f%2fcontoh.id%2frobot&amp;x=1</link>`+
				`<description>Robot &lt;b&gt;baru&lt;/b&gt; dirilis</description><pubDate>Sun, 27 Dec 2026 16:17:00 GMT</pubDate>`+
				`<News:Source>Media</News:Source></item></channel></rss>`)
			return
		}
		fmt.Fprint(w, `{"query":{"pages":{"1":{"index":1,"title":"Robot","extract":"Robot adalah mesin","fullurl":"https://id.wikipedia.org/wiki/Robot"}}}}`)
	}))
	t.Cleanup(s.Close)
	newsBase, wikiBase = s.URL+"/news", s.URL+"/wiki"
}

func TestCari(t *testing.T) {
	r := newRig(t)
	fakeSearch(t)
	hits := searchWeb(t.Context(), "robot")
	if len(hits) != 2 || hits[0].link != "https://contoh.id/robot" || hits[0].snippet != "Robot baru dirilis" {
		t.Fatalf("%+v", hits)
	}
	for in, want := range map[string]string{
		"Ada robot baru [1].\nSUMBER: 1": "https://contoh.id/robot",
		"Jawaban\n**Sumber:** 2":         "wikipedia.org",
		"Jawaban tanpa nomor":            "Hasil pencarian",
	} {
		a, s := splitSources(in, hits)
		if !strings.Contains(s, want) || strings.Contains(a, "SUMBER") || strings.Contains(a, "Sumber") || strings.Contains(a, "[1]") {
			t.Fatalf("%q jadi %q dan %q", in, a, s)
		}
	}
	if _, s := splitSources("Tidak relevan\nSUMBER: 0", hits); s != "" {
		t.Fatal(s)
	}
	for _, q := range []string{"!cari robot", "!ai berita robot terbaru", "!ai cari di internet robot"} {
		if got := textOfReply(t, r.say(text(q), false)); !strings.Contains(got, "https://contoh.id/robot") {
			t.Fatal(q, got)
		}
	}
	n := len(requests)
	textOfReply(t, r.say(text("!ai apa itu PLC"), false))
	if strings.Contains(requests[len(requests)-1], "Hasil pencarian internet") || len(requests) != n+1 {
		t.Fatal("pertanyaan biasa tidak perlu mencari")
	}
}

func zipOf(files map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, c := range files {
		f, _ := z.Create(n)
		f.Write([]byte(c))
	}
	z.Close()
	return b.Bytes()
}

func TestBerkasOffice(t *testing.T) {
	docx := zipOf(map[string]string{"word/document.xml": `<w:document xmlns:w="w"><w:body><w:p><w:r><w:t>Halo </w:t></w:r><w:r><w:t>dunia</w:t></w:r></w:p></w:body></w:document>`})
	xlsx := zipOf(map[string]string{
		"xl/sharedStrings.xml":     `<sst><si><t>Nama</t></si><si><r><t>Nil</t></r><r><t>ai</t></r></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c></row><row><c r="A2"><v>90</v></c></row></sheetData></worksheet>`})
	pptx := zipOf(map[string]string{
		"ppt/slides/slide10.xml": `<p:sld xmlns:a="a" xmlns:p="p"><a:p><a:r><a:t>Akhir</a:t></a:r></a:p></p:sld>`,
		"ppt/slides/slide2.xml":  `<p:sld xmlns:a="a" xmlns:p="p"><a:p><a:r><a:t>Awal</a:t></a:r></a:p></p:sld>`})
	for kind, c := range map[string]struct {
		data []byte
		want string
	}{"docx": {docx, "Halo dunia"}, "xlsx": {xlsx, "Lembar 1\nNama |  | Nilai\n90"}, "pptx": {pptx, "Slide 1\nAwal\n\nSlide 2\nAkhir"}} {
		got, err := officeContent(kind, c.data)
		if err != nil || got != c.want {
			t.Fatalf("%s %q %v", kind, got, err)
		}
	}
	if _, err := officeContent("docx", []byte("bukan zip")); err == nil {
		t.Fatal("harus galat")
	}
	r := newRig(t)
	r.wa.files["/d"] = docx
	const mime = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	if got := textOfReply(t, r.say(docMsg("/d", "tugas.docx", mime, "!rangkum"), false)); got != "*Halo* dari Groq" {
		t.Fatal(got)
	}
	if !strings.Contains(requests[len(requests)-1], "Halo dunia") {
		t.Fatal("isi docx tidak dikirim")
	}
}

func TestBuatBerkas(t *testing.T) {
	r := newRig(t)
	for _, q := range []string{"!berkas surat izin", "!surat izin sakit", "!ai buatkan surat izin", "!ai tolong buatkan pdf jadwal piket", "!ai bikin jadwal belajar dalam bentuk pdf", "!ai buatkan tugas tentang robot", "!ai jadikan itu pdf", "!ai kerjakan soal nomor 1 dalam bentuk pdf"} {
		out := r.say(text(q), false)
		if len(out) == 0 || out[0].DocumentMessage == nil || !strings.HasSuffix(out[0].DocumentMessage.GetFileName(), ".pdf") {
			t.Fatalf("%s tidak jadi berkas, %v", q, out)
		}
	}
	for _, q := range []string{"buat stiker ini", "cara ubah word jadi pdf", "ubah word jadi pdf gimana", "buatkan pantun"} {
		if c, _, _ := intent(q, media{}, time.Now()); c == "berkas" {
			t.Fatal(q)
		}
	}
	data, pages, title, err := writePDF("# SURAT IZIN 😀\n\nKepada Yth. “Dosen”\n- satu — dua\n"+"\n| No | Nama kegiatan | Keterangan |\n|---|---|---|\n| 1 | Praktikum | "+strings.Repeat("isi sel yang panjang ", 12)+"|\n| 2 | Ujian | selesai |\n\n"+strings.Repeat("Paragraf panjang sekali. ", 600), nil)
	if err != nil || pages < 2 || title != "SURAT IZIN" || !bytes.HasPrefix(data, []byte("%PDF")) {
		t.Fatal(pages, title, err)
	}
	_ = os.WriteFile("/tmp/mhyai-surat.pdf", data, 0o600)
}

// Memeriksa jawaban asli layanan pencarian. Hanya dijalankan bila MHYAI_LIVE diisi,
// dan tidak menggagalkan build karena layanan luar bisa berubah atau menolak.
func TestCariNyata(t *testing.T) {
	if os.Getenv("MHYAI_LIVE") == "" {
		t.Skip("tanpa internet")
	}
	newsBase, wikiBase = realNews, realWiki
	for name, f := range map[string]func() []hit{
		"berita":    func() []hit { return searchNews(t.Context(), "teknologi robot") },
		"wikipedia": func() []hit { return searchWiki(t.Context(), "robot") },
	} {
		hits := f()
		t.Logf("NYATA %s %d hasil", name, len(hits))
		for _, h := range hits {
			t.Logf("NYATA %s | %s | %s", clip(h.title, 60), clip(h.link, 80), h.source)
		}
	}
	for _, line := range logs.lines() {
		t.Log("NYATA " + line)
	}
}

func TestMenuSatuBaris(t *testing.T) {
	for _, l := range strings.Split(menuText, "\n") {
		if n := len([]rune(strings.NewReplacer("`", "", "> ", "", "*", "", "_", "").Replace(l))); n > 24 {
			t.Errorf("baris menu terlalu panjang %d %q", n, l)
		}
	}
	for _, c := range menuText {
		if c > 0x2000 {
			t.Errorf("menu masih memuat simbol %q", c)
		}
	}
}

func TestUbahBerkas(t *testing.T) {
	r := newRig(t)
	defer func() { chatText = "**Halo** dari Groq" }()
	pdf := func(q string) {
		t.Helper()
		out := r.say(text(q), false)
		if len(out) == 0 || out[0].DocumentMessage == nil {
			t.Fatalf("%q harus dibalas PDF, %v", q, out)
		}
	}
	pdf("!ai buatkan tugas rangkuman fuzzy")
	// Lanjutan tanpa !ai, dengan kata kerja yang jelas.
	pdf("hapus bagian identitas semua")
	pdf("kirim lagi filenya")
	// Salah ketik dikenali AI.
	chatText = "REVISI"
	pdf("hapua bagian identittas semua")
	chatText = "Logika fuzzy itu logika samar."
	if got := textOfReply(t, r.say(text("fuzzy itu apa?"), false)); got != chatText {
		t.Fatal(got)
	}
	// Dokumen sudah bukan balasan terakhir, jadi kata kerja saja tidak cukup.
	if got := textOfReply(t, r.say(text("ganti topik, ceritakan robot"), false)); got != chatText {
		t.Fatal(got)
	}
	pdf("!ai buat ulang pdfnya tanpa identitas")
	r.say(text("!lupa"), false)
	if doc, _, _ := r.lastDocument("x"); doc != "" {
		t.Fatal("dokumen harus ikut terlupa")
	}
}
