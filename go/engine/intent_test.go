package engine

import (
	"fmt"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
)

func TestIntent(t *testing.T) {
	now := time.Date(2026, 12, 28, 14, 0, 0, 0, time.FixedZone("WIB", 7*3600))
	none := media{}
	photo := media{image: &waE2E.ImageMessage{}}
	video := media{video: &waE2E.VideoMessage{}}
	stk := media{sticker: &waE2E.StickerMessage{}}
	doc := media{doc: &waE2E.DocumentMessage{}}
	cases := []struct {
		in        string
		m         media
		cmd, args string
	}{
		{"buat stiker ini", photo, "s", ""},
		{"tolong buatin sticker dong", photo, "s", ""},
		{"buat sticker ini", video, "s", ""},
		{"jadiin ini stiker", photo, "s", ""},
		{"bisa jadikan foto ini jadi stiker", photo, "s", ""},
		{"stikerin dong", photo, "s", ""},
		{"stiker ini", photo, "s", ""},
		{"buat stiker", none, "s", ""},
		{"buat stiker bulat", photo, "bulat", ""},
		{"bikin stiker gerak", video, "sgif", ""},
		{"buat stiker tanpa background", photo, "nobg", ""},
		{"buat stiker tulisan semangat ya", photo, "s", "semangat ya"},
		{"buatin stiker tulisan semangat", none, "teks", "semangat"},
		{"bikinin stiker kucing lucu", none, "sgambar", "kucing lucu"},
		{"hapus background foto ini", photo, "nobg", ""},
		{"tolong vn suara gitu", none, "vn", ""},
		{"tolong vn selamat pagi semua", none, "vn", "selamat pagi semua"},
		{"vn cewe halo lagi apa", none, "vn", "cewe halo lagi apa"},
		{"buatin vn suara cowok bilang selamat ulang tahun", none, "vn", "cowo selamat ulang tahun"},
		{"bikin pesan suara cewek jelaskan sensor", none, "vn", "cewe jelaskan sensor"},
		{"buatin gambar kucing astronot", none, "gambar", "kucing astronot"},
		{"gambarin naga jadi stiker", none, "sgambar", "naga"},
		{"buat qr https://uny.ac.id", none, "qr", "https://uny.ac.id"},
		{"ingatkan aku 19.00 belajar", none, "ingatkan", "19.00 belajar"},
		{"cek cuaca Sleman hari ini", none, "cuaca", "Sleman"},
		{"rangkum ini", doc, "rangkum", ""},
		{"jadiin foto", stk, "foto", ""},

		// Ini pertanyaan biasa, tetap ke AI.
		{"apa itu stiker", none, "", ""},
		{"stiker itu dibuat dari apa", none, "", ""},
		{"cara buat stiker di photoshop", none, "", ""},
		{"vn itu apa", none, "", ""},
		{"suara apa ini", none, "", ""},
		{"gambar ini apa", photo, "", ""},
		{"buatkan puisi tentang hujan", none, "", ""},
		{"buat foto ini jadi lebih terang", photo, "", ""},
		{"ingatkan aku rumus ohm", none, "", ""},
		{"kenapa cuaca panas", none, "", ""},
		{"rangkum materi kemarin", none, "", ""},
		{"hapus file di laptop gimana", none, "", ""},
		{"jelaskan sensor ultrasonik", none, "", ""},
		{"halo", none, "", ""},
	}
	for _, c := range cases {
		cmd, args, ok := intent(c.in, c.m, now)
		if cmd != c.cmd || args != c.args || ok != (c.cmd != "") {
			t.Errorf("%q: dapat %q %q %v", c.in, cmd, args, ok)
		}
	}
}

func TestPlainRequests(t *testing.T) {
	r := newRig(t)
	if got := textOfReply(t, r.say(text("!ai"), false)); got != "Halo, aku MhyAi. Mau tanya atau dibantu apa?" {
		t.Fatal(got)
	}
	r.wa.files["/f"] = []byte("foto")
	out := r.say(img("/f", "!ai tolong buat stiker ini"), false)
	if len(out) != 1 || out[0].StickerMessage == nil {
		t.Fatal(out)
	}
	out = r.say(text("MhyAi tolong vn selamat pagi"), false)
	if len(out) != 1 || out[0].AudioMessage == nil {
		t.Fatal(out)
	}
}

func TestPilihSuara(t *testing.T) {
	cases := []struct {
		in, rest string
		own      int
		male, ok bool
	}{
		{"ceramahin dia pake suara vn1", "ceramahin dia", 1, false, true},
		{"ceramahin dia pakai vn 2 dong", "ceramahin dia dong", 2, false, true},
		{"ceramahin dia pake suara vn cowo", "ceramahin dia", 0, true, true},
		{"jelasin pelangi, suara cewek ya", "jelasin pelangi", 0, false, true},
		{"pake suara vn1 semangatin dia", "semangatin dia", 1, false, true},
		{"semangatin dia pake vn", "semangatin dia", 0, false, true},
		{"jelaskan sensor pakai suara ultrasonik", "", 0, false, false},
		{"kenapa suara cowok lebih berat", "", 0, false, false},
		{"cara kirim vn di wa", "", 0, false, false},
	}
	for _, c := range cases {
		rest, own, male, ok := voiceAsk(c.in)
		if rest != c.rest || own != c.own || male != c.male || ok != c.ok {
			t.Errorf("%q: %q %d %v %v", c.in, rest, own, male, ok)
		}
	}
}

func TestGantiSuara(t *testing.T) {
	for q, want := range map[string]string{
		"ganti suara cowok": "0 true true", "ulangi pake suara vn2": "2 false true", "pake vn1 aja": "1 false true", "suara cewek dong": "0 false true",
		"coba pakai suara vn cowo": "0 true true", "ceramahin dia pake suara vn1": "1 false false", "halo": "0 false false",
	} {
		own, male, ok := switchVoice(q)
		if got := fmt.Sprint(own, male, ok); got != want {
			t.Errorf("%q: %s", q, got)
		}
	}
}
