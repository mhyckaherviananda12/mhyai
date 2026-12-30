package engine

import (
	"bytes"
	"encoding/binary"
	"os"
	"strings"
	"testing"
)

func TestPenandaEmosi(t *testing.T) {
	for in, want := range map[string]string{
		"[Marah] Kamu tuh ya! [hela nafas] [sayang] Ya udah, jangan diulangi.": "[marah] Kamu tuh ya! [lembut] Ya udah, jangan diulangi.",
		"wkwkwk lucu banget":                     "lucu banget",
		"Hahaha, bisa aja kamu. huft":            "bisa aja kamu.",
		"[senang] Asik! [senang] Hore! [lagu]":   "[senang] Asik! Hore!",
		"parah sih wkwk. [ketawa] Lanjut hehehe": "parah sih. Lanjut",
		"wkwkwk":                                 "wkwkwk",
		"halo [2] apa kabar":                     "halo [2] apa kabar",
		"mahal bahan sihir":                      "mahal bahan sihir",
		"ya udah…lain kali jangan":               "ya udah... lain kali jangan",
		"[sedih] ... aku nggak apa":              "[sedih] aku nggak apa",
	} {
		if got := tidyMood(in); got != want {
			t.Errorf("%q menjadi %q", in, got)
		}
	}
	if got := untag("[marah] Kamu tuh ya! [lembut] Ya udah."); got != "Kamu tuh ya! Ya udah." {
		t.Error(got)
	}
	for in, want := range map[string]string{
		"Woi, jangan berisik! Maaf ya, tadi aku capek.": "[marah] Woi, jangan berisik! [sedih] Maaf ya, tadi aku capek.",
		"Selamat ya! Semoga lancar terus.":              "[senang] Selamat ya! [lembut] Semoga lancar terus.",
		"Hah, seriusan? Rapatnya jam tujuh.":            "[kaget] Hah, seriusan? [biasa] Rapatnya jam tujuh.",
		"Maaf ya... aku telat lagi.":                    "[lembut] Maaf ya... aku telat lagi.",
		"Rapatnya jam tujuh.":                           "Rapatnya jam tujuh.",
		"[lembut] Woi bangun!":                          "[lembut] Woi bangun!",
	} {
		if got := guessMood(in); got != want {
			t.Errorf("tebakan %q menjadi %q", in, got)
		}
	}
	for in, want := range map[string]string{
		"aku kemarin mau datang ke rumah kamu tapi hujannya deras banget": "aku kemarin mau datang ke rumah kamu, tapi hujannya deras banget",
		"aku mau tapi malu": "aku mau tapi malu",
		"kita berangkat besok pagi jam enam, tapi naik apa":                   "kita berangkat besok pagi jam enam, tapi naik apa",
		"[marah] kamu tuh udah dibilangin berkali kali makanya dengerin dong": "[marah] kamu tuh udah dibilangin berkali kali, makanya dengerin dong",
	} {
		if got := breathe(in); got != want {
			t.Errorf("jeda %q menjadi %q", in, got)
		}
	}
}

// Penanda sampai ke mesin suara, tetapi tidak pernah terlihat di tulisan atau dibaca suara biasa.
func TestEkspresiSampaiKeSuara(t *testing.T) {
	r := pickRig(t)
	defer func() { chatText = "**Halo** dari Groq" }()
	chatText = "[marah] Udah dibilangin! [lembut] Ya udah... tidur sana."
	r.host.calls = nil
	r.sayFrom(text("!ai ceramahin dia pake suara raka"), true)
	if len(r.host.calls) != 1 || r.host.calls[0] != "raka "+chatText {
		t.Fatal(r.host.calls)
	}
	s, _, _ := r.lastSpeech((&request{info: r.info(true)}).key())
	if !strings.Contains(s.Text, "[marah]") {
		t.Fatal("penandanya harus ikut diingat untuk diulang", s.Text)
	}
	past, _ := r.past((&request{info: r.info(true)}).key())
	if len(past) == 0 || strings.Contains(past[len(past)-1].text, "[") {
		t.Fatal("ingatan obrolan harus bersih", past)
	}
	requests, r.host.calls = nil, nil
	r.sayFrom(text("ganti suara cowok"), true)
	if len(requests) == 0 || strings.Contains(requests[len(requests)-1], "[marah]") || len(r.host.calls) != 0 {
		t.Fatal(requests, r.host.calls)
	}
	// Teks yang ditulis sendiri dibacakan apa adanya, emosinya dari AI.
	chatText = "[senang] Selamat ulang tahun ya, semoga sehat selalu!"
	r.host.calls = nil
	r.sayFrom(text("!raka selamat ulang tahun ya semoga sehat selalu wkwk"), true)
	if len(r.host.calls) != 1 || r.host.calls[0] != "raka "+chatText {
		t.Fatal(r.host.calls)
	}
}

func TestContohEkspresi(t *testing.T) {
	r := pickRig(t)
	add := func(kind string, seconds int) error { return AddVoiceSample(r.dir, 1, kind, wavOf(seconds), r.host) }
	if add("marah", 2) == nil || add("ketawa", 5) == nil || add("terbang", 8) == nil || AddVoiceSample(r.dir, 9, "marah", wavOf(8), r.host) == nil {
		t.Fatal("contoh yang salah harus ditolak")
	}
	if err := add("marah", 8); err != nil {
		t.Fatal(err)
	}
	if err := add("lembut", 5); err != nil {
		t.Fatal(err)
	}
	old := r.dir + "/suara-1-ketawa.bin"
	_ = os.WriteFile(old, []byte("rekaman lama"), 0o600)
	if list := Voices(r.dir); !strings.Contains(list, `"extra":["marah","lembut"]`) {
		t.Fatal(list)
	}
	if _, err := os.Stat(old); err == nil {
		t.Fatal("rekaman ketawa versi lama harus dihapus")
	}
	box := packVoice(r.dir, 1, []byte("dasar"))
	got := map[string]int{}
	for b := box[4:]; len(b) > 0; {
		n := int(b[0])
		size := int(binary.LittleEndian.Uint32(b[1+n:]))
		got[string(b[1:1+n])] = size
		b = b[5+n+size:]
	}
	if !bytes.HasPrefix(box, []byte("MHYS")) || got[""] != 5 || got["marah"] != 4 || got["lembut"] != 4 {
		t.Fatal(got)
	}
	RemoveVoiceSample(r.dir, 1, "marah")
	if e := extrasOf(r.dir, 1); len(e) != 1 || e[0] != "lembut" {
		t.Fatal(e)
	}
	if err := RemoveVoice(r.dir, 1); err != nil || len(extrasOf(r.dir, 1)) != 0 {
		t.Fatal("contohnya harus ikut terhapus", err)
	}
	if !bytes.Equal(packVoice(r.dir, 2, []byte("polos")), []byte("polos")) {
		t.Fatal("suara tanpa contoh tidak dibungkus")
	}
}
