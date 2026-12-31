package engine

import (
	"strings"
	"testing"
)

func TestImbuhanSeperlunya(t *testing.T) {
	for in, want := range map[string]string{
		"Nah, jadi gini ya, kamu tuh harus istirahat dulu, sih. Jangan begadang terus dong, ya. Nanti sakit loh.":       "Nah, jadi gini, kamu harus istirahat dulu. Jangan begadang terus. Nanti sakit loh.",
		"[marah] Kamu tuh ya, udah dibilangin, masih aja diulangin! [lembut] Ya udah... lain kali jangan gitu lagi ya.": "[marah] Kamu tuh, udah dibilangin, masih aja diulangin! [lembut] Ya udah... lain kali jangan gitu lagi.",
		"Ya, bisa. Kamu ikut kan? Aku tunggu ya.":                     "Ya, bisa. Kamu ikut kan? Aku tunggu.",
		"Eh, kamu di mana? Nih, aku udah sampai. Tuh, kelihatan kan.": "Eh, kamu di mana? Aku udah sampai. Tuh, kelihatan.",
		"Aku tidak pakai imbuhan sama sekali. Jangan gitu.":           "Aku tidak pakai imbuhan sama sekali. Jangan gitu.",
		"[senang] Nah! Itu dia yang aku cari sih.":                    "[senang] Nah! Itu dia yang aku cari.",
		"": "",
	} {
		most := 1
		if strings.Count(want, "loh")+strings.Count(want, "Tuh") > 0 {
			most = 2
		}
		if got := thinParticles(in, most); got != want {
			t.Errorf("\n%s\nmenjadi\n%s\nseharusnya\n%s", in, got, want)
		}
	}
	const many = "Nah, ini sih bagus. Beli dong. Murah kan."
	if got := calmSpeech(many, "bikin vn buat jualan"); got != "Nah, ini bagus. Beli. Murah." {
		t.Error(got)
	}
	if got := calmSpeech(many, "kurangin imbuhannya"); got != "Ini bagus. Beli. Murah." {
		t.Error(got)
	}
	if got := calmSpeech(many, "tambahin imbuhan"); got != many {
		t.Error(got)
	}
}

func TestSuaraTidakKebanyakanImbuhan(t *testing.T) {
	r := newRig(t)
	defer func() { chatText = "**Halo** dari Groq" }()
	writes("Nah, jangan lupa makan ya. Kesehatan kamu tuh penting loh, kan. Istirahat juga dong.", "1")
	r.say(text("!ai ceramahin dia pake vn cowo"), false)
	s, _, ok := r.lastSpeech(r.key2())
	if !ok || s.Text != "Nah, jangan lupa makan. Kesehatan kamu penting. Istirahat juga." {
		t.Fatalf("%q", s.Text)
	}
	// Teks yang minta dibacakan apa adanya tidak diubah.
	r.say(text("!vn cowo Nah, ini tuh bagus sih, ya kan."), false)
	if s, _, _ = r.lastSpeech(r.key2()); s.Text != "Nah, ini tuh bagus sih, ya kan." {
		t.Fatalf("%q", s.Text)
	}
}
