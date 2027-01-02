package engine

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMintaFoto(t *testing.T) {
	for q, want := range map[string]string{
		"cari gambar kucing oren":                    "kucing oren 1 false",
		"cariin foto candi borobudur dong":           "candi borobudur 1 false",
		"tolong cariin aku 3 foto sapi perah ya":     "sapi perah 3 false",
		"bisa cari gambar motor bekas di google":     "motor bekas 1 false",
		"cari dua gambar tentang PLC siemens":        "PLC siemens 2 false",
		"cari 20 foto gunung":                        "gunung 5 false",
		"kirim foto Gunung Merapi":                   "Gunung Merapi 1 false",
		"minta gambar sensor ultrasonik":             "sensor ultrasonik 1 false",
		"kirim logo UNY":                             "UNY 1 true",
		"cariin lambang Universitas Gadjah Mada yah": "Universitas Gadjah Mada 1 true",
		"cari foto di internet bunga edelweis":       "bunga edelweis 1 false",

		"kirim gambar naga terbang": "", "buatin gambar kucing": "", "cari foto tadi": "", "kirim fotonya": "", "cari foto profil budi": "", "kirim foto kamu": "",
		"cari gambar plc buat makalahnya": "", "cari foto lalu masukin ke dokumen": "", "cara cari gambar di google": "", "cari info robot": "", "gambar ini apa": "",
		"kirim foto ini jadi stiker": "", "cari gambar": "", "minta gambar naga jadi stiker": "",
	} {
		got := ""
		if what, n, logo, ok := lookAsk(q); ok {
			got = fmt.Sprintf("%s %d %v", what, n, logo)
		}
		if got != want {
			t.Errorf("%q: %q, harusnya %q", q, got, want)
		}
	}
	if !wantsPicture("cari gambar plc buat makalahnya", false) || wantsPicture("cari gambar plc", false) {
		t.Fatal("permintaan gambar untuk dokumen salah dikenali")
	}
}

// Berkas yang sama di Wikipedia Indonesia, Inggris, dan Commons cuma dihitung satu.
func TestFotoKembar(t *testing.T) {
	const a = "https://thumb.wikimedia.org/wikipedia/commons/thumb/8/8c/Pradaksina.jpg/960px-Pradaksina.jpg?utm_source=id.wikipedia.org"
	const b = "https://thumb.wikimedia.org/wikipedia/commons/thumb/8/8c/Pradaksina.jpg/1280px-Pradaksina.jpg?utm_source=en.wikipedia.org"
	const c = "https://upload.wikimedia.org/wikipedia/commons/8/8c/Pradaksina.jpg?utm_source=commons.wikimedia.org"
	if sameFile(a) != "pradaksina.jpg" || sameFile(a) != sameFile(b) || sameFile(b) != sameFile(c) || sameFile(a) == sameFile("https://x/960px-Lain.jpg") {
		t.Fatal(sameFile(a), sameFile(b), sameFile(c))
	}
	r := newRig(t)
	_ = r
	apiHook = func(path, _ string) (int, string) {
		if path == "/wiki" || path == "/wiki-en" {
			return 200, `{"query":{"pages":{"1":{"title":"Borobudur","pageimage":"Pradaksina.jpg","thumbnail":{"source":"https://x/960px-Pradaksina.jpg?utm_source=` + path[1:] + `"}}}}}`
		}
		return 0, ""
	}
	if files, err := gather(t.Context(), []string{"borobudur"}, "", 1); err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
}

func TestKirimFoto(t *testing.T) {
	r := newRig(t)
	words, pick := "ginger cat", "3, 1"
	apiHook = func(path, body string) (int, string) {
		switch {
		case strings.HasSuffix(path, ".jpg"):
			return 200, string(jpg(300+10*len(path), 200))
		case strings.Contains(path, "generateContent") && strings.Contains(body, "memilih foto"), strings.Contains(path, "/chat/completions") && strings.Contains(body, "memilih foto"):
			return 200, candidate(pick)
		case strings.Contains(body, "kata kunci untuk mencari"):
			if strings.Contains(path, "/chat/completions") {
				return 200, `{"choices":[{"message":{"content":"` + words + `"}}]}`
			}
			return 200, candidate(words)
		}
		return 0, ""
	}
	commons = func(q string) string {
		if !strings.Contains(q, "ginger cat") {
			return `{"batchcomplete":""}`
		}
		one := func(i int) string {
			return fmt.Sprintf(`"%d":{"index":%d,"title":"File:Kucing %d.jpg","imageinfo":[{"thumburl":"%s/kucing%d.jpg","mime":"image/jpeg","extmetadata":{"Artist":{"value":"Ani"}}}]}`, i, i, i, commonsBase, i)
		}
		return `{"query":{"pages":{` + one(1) + "," + one(2) + "," + one(3) + `}}}`
	}
	defer func() { commons = nil }()
	for _, q := range []string{"!ai cariin 2 foto kucing oren dong", "!cari 2 foto kucing oren"} {
		out := r.say(text(q), false)
		if len(out) != 2 || out[0].ImageMessage == nil || out[1].ImageMessage == nil {
			t.Fatal(q, out)
		}
		if got := out[0].ImageMessage.GetCaption() + "|" + out[1].ImageMessage.GetCaption(); got != "🔎 kucing oren\nSumber Wikimedia Commons, Ani|Sumber Wikimedia Commons, Ani" {
			t.Fatal(got)
		}
	}
	if len(r.photos[r.key2()]) == 0 {
		t.Fatal("foto yang ditemukan tidak bisa dipakai untuk dokumen")
	}
	// Tidak ada yang cocok, dan permintaan yang tidak pantas.
	pick = "0"
	if got := textOfReply(t, r.say(text("!ai cari foto kucing oren"), false)); !strings.Contains(got, "tidak ketemu") || !strings.Contains(got, "!gambar kucing oren") {
		t.Fatal(got)
	}
	words = "TIDAK"
	if got := textOfReply(t, r.say(text("!ai cari foto aneh"), false)); got != "Gambar seperti itu tidak bisa kucarikan." {
		t.Fatal(got)
	}
	// Logo memakai jalurnya sendiri.
	fakeWikis(t)
	out := r.say(text("!ai kirim logo UNY"), false)
	if len(out) != 1 || out[0].ImageMessage == nil || out[0].ImageMessage.GetCaption() != "🔎 Logo UNY" {
		t.Fatal(out)
	}
}

// Memeriksa pencarian foto yang asli. Hanya dijalankan bila MHYAI_LIVE diisi, dan tidak menggagalkan build.
func TestFotoNyata(t *testing.T) {
	if os.Getenv("MHYAI_LIVE") == "" {
		t.Skip("tanpa internet")
	}
	commonsBase, wikiBase, wikiEnBase, wikidataBase, wikiWait = realCommons, realWiki, realWikiEn, realWikidata, 1500*time.Millisecond
	for _, c := range [][2]string{{"candi borobudur", "Borobudur temple"}, {"kucing oren", "orange tabby cat"}, {"gunung merapi", "Mount Merapi"}, {"PLC siemens", "Siemens PLC"},
		{"sensor ultrasonik", "ultrasonic sensor HC-SR04"}, {"Joko Widodo", "Joko Widodo"}, {"nasi goreng", "nasi goreng"}, {"ESP32", "ESP32 board"}, {"motor stepper", "stepper motor"}, {"tugu jogja", "Tugu Yogyakarta"}} {
		files, err := gather(t.Context(), c[:], c[1], 4)
		pics, got := loadPictures(t.Context(), files, 4)
		names := ""
		for _, f := range got {
			names += " | " + clip(f.name, 60) + " (" + clip(f.credit, 30) + ")"
		}
		t.Logf("NYATA Foto %s, %d calon, %d terunduh, %v%s", c[0], len(files), len(pics), err, names)
	}
}
