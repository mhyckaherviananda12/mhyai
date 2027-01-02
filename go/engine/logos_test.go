package engine

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

var realWikiEn, realWikidata = wikiEnBase, wikidataBase

func TestNamaLogo(t *testing.T) {
	for _, c := range []struct{ words, caption, want string }{
		{"yogyakarta state university logo", "Logo Universitas Negeri Yogyakarta", "Universitas Negeri Yogyakarta,yogyakarta state university,Yogyakarta State University"},
		{"logo uny", "Logo UNY", "UNY,uny,Uny"},
		{"logo fakultas teknik universitas negeri yogyakarta", "Lambang resmi Fakultas Teknik Universitas Negeri Yogyakarta (UNY)", "Fakultas Teknik Universitas Negeri Yogyakarta,Universitas Negeri Yogyakarta,fakultas teknik universitas negeri yogyakarta,Fakultas Teknik Universitas Negeri Yogyakarta"},
		{"logo of the institut teknologi bandung png", "", "institut teknologi bandung,Institut Teknologi Bandung"},
		{"logo", "Logo", ""},
	} {
		got := strings.Join(logoNames(c.words, c.caption), ",")
		if c.caption == "Lambang resmi Fakultas Teknik Universitas Negeri Yogyakarta (UNY)" {
			if !strings.HasPrefix(got, "Fakultas Teknik Universitas Negeri Yogyakarta,Universitas Negeri Yogyakarta,") {
				t.Fatal(got)
			}
		} else if got != c.want {
			t.Fatalf("%q, harusnya %q", got, c.want)
		}
	}
	for _, c := range []struct {
		kind, words, caption string
		want                 bool
	}{
		{"cari", "uny logo", "Logo UNY", true}, {"cari", "siemens", "Logo Siemens", true}, {"cari", "logos island beach", "Pantai", false},
		{"buat", "a logo of universitas negeri yogyakarta", "Logo kampus", true}, {"buat", "a modern coffee shop logo", "Logo warung kopi", false}, {"foto", "1", "Logo UNY", false},
	} {
		if isLogo(c.kind, c.words, c.caption) != c.want {
			t.Fatal(c)
		}
	}
}

// fakeWikis meniru Wikipedia, Wikidata, dan Commons dengan bentuk jawaban aslinya.
func fakeWikis(t *testing.T) *[]string {
	var hits []string
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		requestMu.Lock()
		hits = append(hits, q.URL.Path)
		requestMu.Unlock()
		v := q.URL.Query()
		page := func(title, image string) string {
			return fmt.Sprintf(`{"query":{"redirects":[{"from":"UNY","to":"%s"}],"pages":{"1":{"title":"%s","pageimage":"%s","thumbnail":{"source":"%s/berkas.png"}},"-1":{"title":"Lain"}}}}`, title, title, image, s.URL)
		}
		switch {
		case q.URL.Path == "/berkas.png":
			_, _ = w.Write(jpg(960, 981))
		case q.URL.Path == "/id" && (strings.Contains(v.Get("titles"), "Negeri Yogyakarta") || strings.Contains(v.Get("titles"), "UNY")):
			fmt.Fprint(w, page("Universitas Negeri Yogyakarta", "Emblem_of_Yogyakarta_State_University.svg"))
		case q.URL.Path == "/id" && strings.Contains(v.Get("titles"), "Siemens"):
			fmt.Fprint(w, page("Siemens", "Kantor_Siemens.jpg"))
		case q.URL.Path == "/data" && v.Get("search") == "Siemens":
			fmt.Fprint(w, `{"search":[{"id":"Q9","match":{"text":"Siemens Lain"}},{"id":"Q81230","match":{"text":"Siemens"}}]}`)
		case q.URL.Path == "/data" && v.Get("entity") == "Q81230":
			fmt.Fprint(w, `{"claims":{"P154":[{"mainsnak":{"datavalue":{"value":"Lama.svg"}},"rank":"normal","qualifiers":{"P582":[{}]}},{"mainsnak":{"datavalue":{"value":"Siemens-logo.svg"}},"rank":"normal"}],"P17":[{"mainsnak":{"datavalue":{"value":{"id":"Q1"}}},"rank":"normal"}]}}`)
		case q.URL.Path == "/commons" && v.Get("titles") == "File:Siemens-logo.svg":
			fmt.Fprintf(w, `{"query":{"pages":{"5":{"imageinfo":[{"thumburl":"%s/berkas.png"}]}}}}`, s.URL)
		case q.URL.Path == "/commons":
			fmt.Fprint(w, `{"error":{"code":"cirrussearch-too-busy-error","info":"Search is currently too busy."}}`)
		case q.URL.Path == "/en" && v.Get("generator") == "search":
			fmt.Fprintf(w, `{"query":{"pages":{"3":{"index":2},"4":{"index":1,"thumbnail":{"source":"%s/berkas.png"}}}}}`, s.URL)
		default:
			fmt.Fprint(w, `{"query":{"pages":{"-1":{"title":"x"}}},"search":[]}`)
		}
	}))
	t.Cleanup(s.Close)
	wikiBase, wikidataBase, wikiEnBase, commonsBase = s.URL+"/id", s.URL+"/data", s.URL+"/en", s.URL+"/commons"
	return &hits
}

func TestLogoSampul(t *testing.T) {
	r := newRig(t)
	hits := fakeWikis(t)
	make := func(pic, pick string) (string, string) {
		writes("# Makalah PLC\n\n:::sampul\n"+pic+"\n\nDisusun oleh\nMhycka\n\nUniversitas Negeri Yogyakarta\n2027\n:::\n\n# BAB I\n\nPLC adalah pengendali.\n", pick)
		out := r.say(text("!ai buatin dokumen makalah lengkap dengan logo uny isinya tentang plc"), false)
		if len(out) == 0 || out[0].DocumentMessage == nil {
			t.Fatal(out)
		}
		note := ""
		if len(out) > 1 {
			note = textOf(out[1])
		}
		return r.lastDoc(r.key2()), note
	}
	// Logo dari halaman lembaganya, tanpa keterangan sumber yang mengotori sampul.
	const uny = "![Logo Universitas Negeri Yogyakarta](cari logo universitas negeri yogyakarta)"
	if got, note := make(uny, "0"); !strings.Contains(got, uny) || note != "" {
		t.Fatal(got, note)
	}
	// Dokumen berikutnya memakai simpanan HP, tanpa internet sama sekali.
	*hits = nil
	if got, note := make(uny, "0"); !strings.Contains(got, uny) || note != "" || len(*hits) != 0 {
		t.Fatal(got, note, *hits)
	}
	// Halamannya cuma berisi foto gedung, jadi logonya dari Wikidata. Logo lama yang sudah diganti dilewati.
	if got, note := make("![Logo Siemens](cari siemens logo)", "0"); !strings.Contains(got, "(cari siemens logo)") || note != "" {
		t.Fatal(got, note)
	}
	// Commons sibuk, jadi gambar biasa diambil dari artikel Wikipedia asalkan AI menyatakan cocok.
	if got, note := make("![Panel PLC](cari plc panel)", "1"); !strings.Contains(got, "![Panel PLC (Wikipedia)](cari plc panel)") || note != "" {
		t.Fatal(got, note)
	}
	if got, note := make("![Panel lain](cari other panel)", "0"); strings.Contains(got, "other panel") || !strings.Contains(note, "Panel lain") {
		t.Fatal(got, note)
	}
}

// Memeriksa logo yang asli. Hanya dijalankan bila MHYAI_LIVE diisi, dan tidak menggagalkan build.
func TestLogoNyata(t *testing.T) {
	if os.Getenv("MHYAI_LIVE") == "" {
		t.Skip("tanpa internet")
	}
	commonsBase, wikiBase, wikiEnBase, wikidataBase, wikiWait = realCommons, realWiki, realWikiEn, realWikidata, 1500*time.Millisecond
	for _, q := range []string{"Logo Universitas Negeri Yogyakarta", "Logo UNY", "Logo Universitas Gadjah Mada", "Logo Institut Teknologi Bandung", "Logo Universitas Mulawarman",
		"Logo Politeknik Negeri Bandung", "Logo Universitas Ahmad Dahlan", "Logo Siemens", "Logo Arduino", "Logo Kementerian Pendidikan dan Kebudayaan"} {
		names := logoNames(strings.ToLower(q), q)
		a, e1 := pageLogo(t.Context(), wikiBase, names)
		b, e2 := dataLogo(t.Context(), names)
		data, err := fetchLogo(t.Context(), names)
		p, e := shrink(data, pictureMax)
		t.Logf("NYATA %s | %dx%d | halaman %s %v | data %s %v | %v %v", q, p.w, p.h, clip(a, 110), e1, clip(b, 110), e2, err, e)
	}
}
