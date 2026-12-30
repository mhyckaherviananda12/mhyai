package engine

import (
	"bytes"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestTataLetakDiminta(t *testing.T) {
	for ask, want := range map[string]map[string]string{
		"makalah robot spasi 1,5 font arial 11 kertas F4":             {"spasi": "1,5", "huruf": "arial", "ukuran": "11", "kertas": "F4"},
		"surat izin tanpa nomor halaman":                              {"nomor halaman": "tidak"},
		"nomor halamannya pindahin ke kanan atas":                     {"nomor halaman": "atas kanan"},
		"tambahin nomor halaman":                                      {"nomor halaman": "bawah tengah"},
		"jadwal piket landscape gaya modern warna biru tua":           {"arah": "mendatar", "gaya": "modern", "warna": "biru tua"},
		"ringkasan materi dua kolom rata kiri kanan":                  {"kolom": "2", "rata": "kiri kanan"},
		"makalah margin 4 4 3 3 pakai daftar isi":                     {"margin": "4 4 3 3", "daftar isi": "ya"},
		"hapus daftar isinya":                                         {"daftar isi": "tidak"},
		"makalah tentang energi surya":                                {},
		"tabel dua kolom berisi nama dan umur":                        {},
		"laporan tentang ukuran 12 sampel tanah dan nilai spasialnya": {},
	} {
		got := wishes(ask, nil)
		if len(got) != len(want) {
			t.Fatalf("%q menjadi %v", ask, got)
		}
		for k, v := range want {
			if got[k] != v {
				t.Fatalf("%q %s menjadi %q", ask, k, got[k])
			}
		}
	}
	doc := obey("```markdown\n---\ngaya: resmi\nspasi: 2\n---\n# Judul\n\nIsi\n```", "spasi 1")
	if opts, body := splitLayout(doc); opts["spasi"] != "1" || opts["gaya"] != "resmi" || body != "# Judul\n\nIsi" {
		t.Fatal(opts, body)
	}
	if opts, body := splitLayout("---\nIni cuma garis di awal dokumen\n---"); len(opts) != 0 || !strings.HasPrefix(body, "---") {
		t.Fatal(opts, body)
	}
	l := readLayout(map[string]string{"margin": "4 4 3 3 cm", "warna": "#ffffcc", "kertas": "legal", "arah": "mendatar", "ukuran": "90"}, "")
	if l.margin != [4]float64{40, 40, 30, 30} || l.w < l.h || l.size != 20 || l.color[0] > 180 {
		t.Fatal(l)
	}
	if readLayout(nil, "# Surat Izin").number != "tidak" || readLayout(nil, "# Makalah").number != "bawah tengah" {
		t.Fatal("nomor halaman bawaan salah")
	}
}

func TestTulisanDalamKalimat(t *testing.T) {
	for in, want := range map[string]string{
		"a **b** c":                 "a |bB| c",
		"**tebal *dan* x**":         "tebal B|danBI| xB",
		"2*3*4 dan snake_a_b":       "2*3*4 dan snake_a_b",
		"________":                  "________",
		"*miring* _juga_":           "miringI| |jugaI",
		"[MhyAi](https://a.b/c) ok": "MhyAi| ok",
	} {
		var out []string
		for _, p := range inline(in, "") {
			out = append(out, p.text+p.style)
		}
		if got := strings.Join(out, "|"); got != want {
			t.Errorf("%q menjadi %q", in, got)
		}
	}
}

// Tulisan AI yang berantakan tidak boleh membuat PDF gagal atau macet.
// messy berisi dokumen yang tidak rapi dari AI. Semuanya tetap harus menjadi berkas yang sah.
func messy() map[string]string {
	long := strings.Repeat("kata ", 3000)
	return map[string]string{
		"kosong": "", "judul saja": "# ", "emoji": "😀😀", "sampul saja": "# J\n:::sampul\nA\n:::", "pagar terbuka": "# J\n:::kotak\nisi\n\n:::ttd\nA | B",
		"tabel miring": "# J\n| a | b |\n|---|\n| c |\n||\n| d | e | f |", "tabel tanpa isi": "|---|---|", "sel raksasa": "| a | b |\n|---|---|\n| 1 | " + long + "|",
		"kotak raksasa": ":::kotak\n" + long + "\n:::", "kata raksasa": strings.Repeat("a", 5000), "bab banyak": "---\ndaftar isi: ya\nnomor awal: romawi\n---\n# J\n" + strings.Repeat("# BAB I\n# ISI\n\n## A\n\nteks\n\n", 60),
		"pindah halaman": "# J\n\\halaman\n\\halaman\nisi\n\\halaman", "kertas kecil": "---\nkertas: A5\nmargin: 6 6 6 6\nukuran: 20\nkolom: 3\n---\n# Judul yang panjang sekali\n\n" + long[:2000] + "\n\n| satu | dua | tiga |\n|---|---|---|\n| kata panjang | kata | kata |",
		"ttd aneh": ":::ttd\n|\n\n| |\nNama\n:::", "daftar isi kosong": "---\ndaftar isi: ya\n---\nhalo",
		"gambar aneh": "# J\n\n:::sampul\n![logo](foto 3)\n![](foto 9)\n\n![x](foto 1 | besar)\nNama: A\nNIM: B\n:::\n\n![]()\n![](foto 1)\n- ![x](foto 2) ![y](foto 3) ![z](foto 1) ![w](foto 2)\n\n| ![a](foto 1) | b |\n|---|---|\n| c | ![d **e**](foto 2) |\n\n" +
			":::kotak\n![b](foto 1)\n:::\n\n:::kanan\nTeks\n![c](foto 3 | besar)\n:::\n\n# ![judul](foto 1)\n\nteks ![gambar 3. " + long[:600] + "](foto 1) lanjut",
	}
}

// oddArt berisi gambar dengan bentuk yang ekstrem.
func oddArt() gallery {
	out := gallery{}
	for key, size := range map[string][2]int{"foto 1": {1500, 4}, "foto 2": {4, 1500}, "foto 3": {1, 1}} {
		p, _ := shrink(jpg(size[0], size[1]), pictureMax)
		out[key] = p
	}
	return out
}

func TestPDFBerantakan(t *testing.T) {
	for name, text := range messy() {
		for _, look := range []string{"resmi", "modern", "minimalis"} {
			opts, body := splitLayout(text)
			opts["gaya"] = look
			data, pages, _, err := writePDF(joinLayout(opts, body), oddArt())
			if err != nil || pages < 1 || pages > 200 || !bytes.HasPrefix(data, []byte("%PDF")) || bytes.Contains(data, []byte("NaN")) {
				t.Fatal(name, look, pages, err)
			}
		}
	}
}

func TestBerkasDariLampiran(t *testing.T) {
	r := newRig(t)
	r.wa.files["/d"], r.wa.files["/i"], r.wa.files["/a"] = []byte("isi catatan rapat"), jpg(20, 20), []byte("OggS")
	for name, m := range map[string]*waE2E.Message{
		"isi catatan rapat": docMsg("/d", "catatan.txt", "text/plain", "!ai buatkan laporan dari file ini"),
		"image/jpeg":        img("/i", "!ai buatkan makalah dari foto ini"),
		"besok kuliah":      replying("!berkas rapikan", &waE2E.Message{AudioMessage: &waE2E.AudioMessage{DirectPath: proto.String("/a"), Mimetype: proto.String("audio/ogg")}}),
	} {
		out := r.say(m, false)
		if len(out) == 0 || out[0].DocumentMessage == nil || !strings.Contains(strings.Join(requests, "\n"), name) {
			t.Fatal(name, out)
		}
	}
	if c, _, _ := intent("jadikan pdf", mediaOf(img("/i", "")), r.now()); c == "berkas" {
		t.Fatal("foto yang minta jadi pdf bukan bahan tulisan")
	}
}
