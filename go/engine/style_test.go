package engine

import (
	"strings"
	"testing"
)

func TestGayaBicara(t *testing.T) {
	r := newRig(t)
	defer func() { chatText, heardText = "**Halo** dari Groq", "besok kuliah jam berapa" }()
	if _, err := AddVoice(r.dir, "Aku", wavOf(12), r.host); err != nil {
		t.Fatal(err)
	}
	// Tanpa catatan, tidak ada yang berubah.
	if out := r.sayFrom(text("!ai buatkan vn ucapan ulang tahun buat Budi pake suara vn1"), true); len(out) != 1 || out[0].AudioMessage == nil {
		t.Fatal(out)
	}
	if err := SetVoiceStyle(r.dir, 1, "  santai,\n suka manggil bro "); err != nil {
		t.Fatal(err)
	}
	if v, _ := findVoice(r.dir, 1); v.Style != "santai, suka manggil bro" || !strings.Contains(Voices(r.dir), "manggil bro") {
		t.Fatal(v)
	}
	if err := RenameVoice(r.dir, 1, "spesial"); err != nil {
		t.Fatal(err)
	}
	r.host.calls = nil
	out := r.sayFrom(text("!ai buatkan vn ucapan ulang tahun buat Budi pake suara vn1"), true)
	if len(out) != 2 || out[0].AudioMessage == nil || out[1].ExtendedTextMessage.GetText() != aiVoiceMark {
		t.Fatal(out)
	}
	if !strings.Contains(strings.Join(requests, "\n"), "suka manggil bro") {
		t.Fatal("catatan gaya tidak dikirim ke AI")
	}
	// Mengubah ucapan tadi tetap memakai gaya dan tandanya.
	requests = nil
	if out := r.sayFrom(text("lebih singkat dong"), true); len(out) != 2 || !strings.Contains(strings.Join(requests, "\n"), "suka manggil bro") {
		t.Fatal(out)
	}
	// Kalimat sendiri dibacakan apa adanya tanpa tanda.
	r.hangUp(r.info(true).Chat.String() + "|" + r.info(true).Sender.String())
	if out := r.sayFrom(text("!vn1 halo semua"), true); len(out) != 1 || out[0].AudioMessage == nil {
		t.Fatal(out)
	}
	// Suara biasa tidak ikut memakai catatannya.
	requests = nil
	r.sayFrom(text("!ai buatkan vn ucapan selamat pagi pake suara cowok"), true)
	if strings.Contains(strings.Join(requests, "\n"), "suka manggil bro") {
		t.Fatal("catatan bocor ke suara lain")
	}

	chatText = "Santai dan *ceria*, sering menyapa kawan."
	if got, err := SuggestStyle("kayak penyiar radio"); err != nil || got != "Santai dan ceria, sering menyapa kawan." {
		t.Fatal(got, err)
	}
	heardText = "halo bro apa kabar semua hari ini kita gas lagi ya"
	if got, err := StyleFromSample(wavOf(12)); err != nil || got == "" || !strings.Contains(requests[len(requests)-1], "kita gas lagi") {
		t.Fatal(got, err)
	}
	heardText = "halo"
	if _, err := StyleFromSample(wavOf(12)); err == nil {
		t.Fatal("rekaman kosong harus ditolak")
	}
	chatText = "TIDAK TAHU"
	if _, err := SuggestStyle("tetangga sebelah rumah"); err == nil {
		t.Fatal("orang yang tidak dikenal tidak boleh dikarang")
	}
	if SetVoiceStyle(r.dir, 9, "x") == nil || SetVoiceStyle(r.dir, 1, "") != nil {
		t.Fatal("penyimpanan catatan salah")
	}
}
