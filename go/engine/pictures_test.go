package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
)

func TestBacaGambar(t *testing.T) {
	for in, want := range map[string]docPic{
		"![Gambar 1. Panel](foto 1)":                       {"Gambar 1. Panel", "foto 1", ""},
		"![Panel](Foto_2 | Besar)":                         {"Panel", "foto 2", "besar"},
		"![PLC](cari: Siemens S7-300 PLC)":                 {"PLC", "cari siemens s7-300 plc", ""},
		"![Robot](buat a robot (blue) in a lab | kecil)":   {"Robot", "buat a robot (blue) in a lab", "kecil"},
		"![Panel surya](https://contoh.com/panel.jpg)":     {"Panel surya", "cari panel surya", ""},
		"![Gambar 2. Panel surya](images/panel-surya.png)": {"Gambar 2. Panel surya", "cari panel surya", ""},
	} {
		rest, pics := takePics("- " + in)
		if rest != "" || len(pics) != 1 || pics[0] != want {
			t.Errorf("%s menjadi %q %v", in, rest, pics)
		}
	}
	if rest, pics := takePics("Teks ![a](foto 1) ![b](foto 2) sisa"); strings.Join(strings.Fields(rest), " ") != "Teks sisa" || len(pics) != 2 {
		t.Error(rest, pics)
	}
	for q, want := range map[string]bool{
		"masukin foto tadi di bab 2": true, "sisipkan gambar panel surya sesudah latar belakang": true, "tambahin foto ini di bagian hasil": true, "pasang logonya di sampul": true,
		"kasih gambar robot di halaman pertama": true, "ganti gambar 1 di laporan": true,
		"kasih gambar kucing": false, "cara pasang foto profil gimana": false, "tambahin daftar pustaka": false, "kasih tau bagian mana yang salah": false, "ganti latar jadi biru": false,
	} {
		if wantsPicture(q, false) != want {
			t.Errorf("%q", q)
		}
	}
	if !wantsPicture("masukin ini di bagian hasil", true) || wantsPicture("pakai bahasa inggris jelasin bagian ini", true) || wantsPicture("ini apa", true) {
		t.Error("lampiran salah dibaca")
	}
}

func TestKecilkanGambar(t *testing.T) {
	big := image.NewNRGBA(image.Rect(0, 0, 2000, 1000))
	for x := range 1000 {
		for y := range 1000 {
			big.Set(x, y, color.NRGBA{200, 0, 0, 255})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, big)
	p, err := shrink(b.Bytes(), 500)
	if err != nil || p.w != 500 || p.h != 250 {
		t.Fatal(p.w, p.h, err)
	}
	im, _, _ := image.Decode(bytes.NewReader(p.data))
	if r, _, _, _ := im.At(100, 100).RGBA(); r>>8 < 180 {
		t.Fatal("warnanya berubah", r>>8)
	}
	if r, g, _, _ := im.At(400, 100).RGBA(); r>>8 < 250 || g>>8 < 250 {
		t.Fatal("latar bening harus menjadi putih")
	}
	if _, err := shrink([]byte("bukan gambar"), 500); err == nil {
		t.Fatal("harus ditolak")
	}
}

// writes memasang jawaban AI untuk dokumen, dan jawaban pemilihan gambar.
func writes(doc, pick string) {
	apiHook = func(path, body string) (int, string) {
		if !strings.Contains(path, "generateContent") {
			return 0, ""
		}
		answer := doc
		if strings.Contains(body, "memilih gambar") {
			answer = pick
		}
		data, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]string{"text": answer}}}}}})
		return 200, string(data)
	}
}

func TestFotoMasukDokumen(t *testing.T) {
	r := newRig(t)
	r.wa.files["/satu"], r.wa.files["/dua"], r.wa.files["/tiga"] = jpg(400, 300), jpg(300, 401), jpg(500, 200)
	pictures := func() string {
		t.Helper()
		key := r.key2()
		text, art, _ := r.illustrate(t.Context(), &request{art: r.lastArt(key)}, r.lastDoc(key))
		var out []string
		for _, m := range rePic.FindAllStringSubmatch(text, -1) {
			p := art[readPic(m[1], m[2]).key]
			out = append(out, fmt.Sprintf("%s=%dx%d", m[2], p.w, p.h))
		}
		return strings.Join(out, " ")
	}
	file := func(out []*waE2E.Message, ext string) {
		t.Helper()
		if len(out) == 0 || out[0].DocumentMessage == nil || !strings.HasSuffix(out[0].DocumentMessage.GetFileName(), ext) {
			t.Fatal(out)
		}
	}

	// Foto dikirim dulu tanpa memanggil bot, lalu diminta dimasukkan.
	if out := r.say(img("/satu", ""), false); len(out) != 0 {
		t.Fatal("foto biasa tidak boleh dijawab")
	}
	writes("# Laporan\n\n## Hasil\n\nRangkaian menyala.\n\n![Rangkaian](foto 1)\n", "1")
	file(r.say(text("!ai buatkan laporan praktikum, masukin foto tadi di bagian hasil"), false), ".pdf")
	if q := lastRequest(); !strings.Contains(q, `"Foto 1"`) || !strings.Contains(q, "inlineData") {
		t.Fatal("AI harus melihat fotonya")
	}
	if got := pictures(); got != "foto 1=400x300" {
		t.Fatal(got)
	}

	// Ganti bentuk tetap membawa fotonya tanpa AI dan tanpa mengunduh lagi.
	delete(r.wa.files, "/satu")
	before := len(requests)
	file(r.say(text("jadikan word"), false), ".docx")
	if len(requests) != before {
		t.Fatal("tidak perlu AI")
	}

	// Foto susulan memakai nomor berikutnya. AI lupa memasangnya, jadi dipasang di bagian dokumentasi.
	file(r.say(img("/dua", "!ai masukin foto ini juga di laporannya"), false), ".docx")
	if got := pictures(); got != "foto 1=400x300 foto 2=300x401" {
		t.Fatal(got)
	}
	if !strings.Contains(r.lastDoc(r.key2()), "## Dokumentasi") {
		t.Fatal(r.lastDoc(r.key2()))
	}
	// Foto lain dari album yang sama tidak dijawab sendiri.
	if out := r.say(img("/tiga", ""), false); len(out) != 0 {
		t.Fatal(out)
	}

	// Foto yang cuma bahan tidak dipaksa masuk.
	writes("# Jawaban\n\nIsinya.", "1")
	file(r.say(img("/tiga", "!ai buatkan tugas dari foto ini"), false), ".pdf")
	if got := pictures(); got != "" {
		t.Fatal(got)
	}
	if list, _ := os.ReadDir(filepath.Join(r.dir, "gambar")); len(list) != 1 {
		t.Fatal("gambar dokumen lama harus dihapus", len(list))
	}
	r.say(text("!lupa"), false)
	if list, _ := os.ReadDir(filepath.Join(r.dir, "gambar")); len(list) != 0 || len(r.photos) != 0 {
		t.Fatal("fotonya harus ikut terlupa")
	}

	// Gambar buatan bot juga bisa dimasukkan.
	apiHook = nil
	r.say(text("!gambar robot"), false)
	writes("# Poster\n\n![Robot](foto 1)", "1")
	file(r.say(text("!word poster robot, masukin gambar tadi"), false), ".docx")
	if got := pictures(); got != "foto 1=64x64" {
		t.Fatal(got)
	}
	r.now = func() time.Time { return time.Now().Add(docTTL + time.Hour) }
	r.sweepArt("", "")
	if list, _ := os.ReadDir(filepath.Join(r.dir, "gambar")); len(list) != 0 {
		t.Fatal("gambar lama harus terhapus")
	}
}

func (r *rig) key2() string { q := request{info: r.info(false)}; return q.key() }

func (r *rig) lastDoc(key string) string {
	doc, _, _ := r.lastDocument(key)
	return doc
}

func TestGambarInternetDanIlustrasi(t *testing.T) {
	r := newRig(t)
	const doc = "# Makalah PLC\n\nPLC adalah pengendali.\n\n![Gambar 1. PLC](cari siemens plc module)\n\nLab.\n\n![Robot biru](buat a blue robot)\n\n![Hantu](cari zzz)\n"
	pick := "2"
	run := func() (string, string) {
		writes(doc, pick)
		ai := apiHook
		apiHook = func(path, body string) (int, string) {
			switch {
			case strings.HasSuffix(path, "/satu.jpg"):
				return 200, string(jpg(300, 200))
			case strings.HasSuffix(path, "/dua.png"):
				return 200, string(jpg(640, 480))
			}
			return ai(path, body)
		}
		out := r.say(text("!ai buatkan makalah plc, kasih gambar"), false)
		if len(out) == 0 || out[0].DocumentMessage == nil {
			t.Fatal(out)
		}
		note := ""
		if len(out) > 1 {
			note = textOf(out[1])
		}
		return r.lastDoc(r.key2()), note
	}
	commons = func(q string) string {
		// Kata terakhir membuat pencarian kosong, jadi harus dicoba lagi dengan kata yang lebih sedikit.
		if strings.Contains(q, "module") || strings.Contains(q, "zzz") {
			return `{"batchcomplete":""}`
		}
		return `{"query":{"pages":{"7":{"index":2,"imageinfo":[{"thumburl":"` + commonsBase + `/dua.png","mime":"image/svg+xml","extmetadata":{"Artist":{"value":"<a href=\"x\">Budi [ID]</a>"},"LicenseShortName":{"value":"CC BY-SA 4.0"}}}]},` +
			`"8":{"index":1,"imageinfo":[{"thumburl":"` + commonsBase + `/satu.jpg","mime":"image/jpeg","extmetadata":{}}]},"9":{"index":3,"imageinfo":[{"url":"x","mime":"video/webm"}]}}}}`
	}
	defer func() { commons = nil }()
	got, note := run()
	if !strings.Contains(got, "![Gambar 1. PLC (Wikimedia Commons, Budi ID, CC BY-SA 4.0)](cari siemens plc module)") || !strings.Contains(got, "![Robot biru](buat a blue robot)") {
		t.Fatal(got)
	}
	if strings.Contains(got, "zzz") || !strings.Contains(note, "Hantu") {
		t.Fatal(got, note)
	}
	// AI menilai tidak ada yang cocok, jadi lebih baik tanpa gambar.
	pick = "0"
	if got, note = run(); strings.Contains(got, "siemens") || !strings.Contains(note, "PLC") {
		t.Fatal(got, note)
	}
}

// Memeriksa pencarian gambar yang asli. Hanya dijalankan bila MHYAI_LIVE diisi, dan tidak menggagalkan build.
func TestGambarNyata(t *testing.T) {
	if os.Getenv("MHYAI_LIVE") == "" {
		t.Skip("tanpa internet")
	}
	commonsBase, wikiBase = realCommons, realWiki
	const tail = "&prop=imageinfo&iiprop=url%7Cmime%7Cextmetadata&iiurlwidth=960"
	for name, u := range map[string]string{
		"lengkap":      commonsBase + "?action=query&format=json&generator=search&gsrnamespace=6&gsrlimit=2&gsrsearch=" + url.QueryEscape("filetype:bitmap|drawing solar panel") + tail,
		"tanpa saring": commonsBase + "?action=query&format=json&generator=search&gsrnamespace=6&gsrlimit=2&gsrsearch=solar+panel" + tail,
		"saring satu":  commonsBase + "?action=query&format=json&generator=search&gsrnamespace=6&gsrlimit=2&gsrsearch=filetype%3Abitmap+solar+panel" + tail,
		"daftar":       commonsBase + "?action=query&format=json&list=search&srnamespace=6&srlimit=2&srsearch=solar+panel",
		"wikipedia":    wikiBase + "?action=query&format=json&generator=search&gsrlimit=2&prop=extracts%7Cinfo&exintro=1&explaintext=1&exlimit=max&inprop=url&gsrsearch=robot",
	} {
		for ua, head := range map[string]map[string]string{"pendek": searchHeaders, "lengkap": commonsHeaders} {
			data, err := doRequest(t.Context(), "Wikimedia", "GET", u, head, nil)
			t.Logf("NYATA mentah %s UA %s, %v, %d byte, %s", name, ua, err, len(data), clip(strings.Join(strings.Fields(string(data)), " "), 700))
		}
	}
	for _, q := range []string{"solar panel roof", "Siemens S7-300 PLC module rack", "Universitas Negeri Yogyakarta logo"} {
		files, err := searchCommons(t.Context(), q)
		t.Logf("NYATA gambar %s, %d hasil, %v", q, len(files), err)
		for i, f := range files {
			if i == 2 {
				break
			}
			data, err := doRequest(t.Context(), "Wikimedia Commons", "GET", f.link, commonsHeaders, nil)
			p, e := shrink(data, pictureMax)
			t.Logf("NYATA gambar %s | %s | %d byte | %dx%d | %v %v", f.link, f.credit, len(data), p.w, p.h, err, e)
		}
	}
}
