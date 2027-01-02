package engine

import (
	"os"
	"strings"
	"testing"
)

// Mesin yang sangat mirip baru terbuka sesudah pemilik suaranya membaca kalimat acak di HP ini.
func TestIzinSuara(t *testing.T) {
	r := newRig(t)
	old := heardText
	defer func() { heardText = old }()
	if _, err := AddVoice(r.dir, "Aku", wavOf(12), r.host); err != nil {
		t.Fatal(err)
	}
	if got := twinState(r.dir, 1); got != "lama" {
		t.Fatal("suara tanpa ciri baru", got)
	}
	tone := "MHYS\x00\x02\x00\x00\x00ab\x06kembar\x01\x00\x00\x00x"
	if err := os.WriteFile(toneFile(r.dir, 1), []byte(tone), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := twinState(r.dir, 1); got != "kunci" || !strings.Contains(Voices(r.dir), `"twin":"kunci"`) {
		t.Fatal("harus menunggu izin", got)
	}

	a, b := VoiceSentence(), VoiceSentence()
	for i := 0; a == b && i < 5; i++ {
		b = VoiceSentence()
	}
	if a == b || !strings.HasPrefix(a, "Aku setuju suaraku ditiru. ") {
		t.Fatal("kalimatnya harus berubah", a, b)
	}
	prove := func(sentence string, seconds int) error {
		return ProveVoice(r.dir, 1, sentence, wavOf(seconds), r.host)
	}
	heardText = a
	if err := prove(a, 2); err == nil || !strings.Contains(err.Error(), "terlalu pendek") {
		t.Fatal(err)
	}
	heardText = "halo apa kabar semuanya"
	if err := prove(a, 7); err == nil || !strings.Contains(err.Error(), "Baca persis") {
		t.Fatal("bacaan lain harus ditolak", err)
	}
	heardText = strings.ToLower(strings.NewReplacer("tujuh", "7", "lima", "5", ".", "").Replace(a))
	r.host.stranger = true
	if err := prove(a, 7); err == nil || strings.Contains(err.Error(), "Exception") || !strings.Contains(err.Error(), "tidak cocok") {
		t.Fatal("orang lain harus ditolak", err)
	}
	if got := twinState(r.dir, 1); got != "kunci" {
		t.Fatal("belum boleh terbuka", got)
	}
	r.host.stranger = false
	if err := prove(a, 7); err != nil {
		t.Fatal(err)
	}
	if got := twinState(r.dir, 1); got != "izin" {
		t.Fatal(got)
	}
	if prove(a, 7); ProveVoice(r.dir, 9, a, wavOf(7), r.host) == nil {
		t.Fatal("suara yang tidak ada harus ditolak")
	}
	for _, broken := range []string{"MHYS", "MHYS\xff", "MHYS\x00\xff\xff\xff\xff", "MHYS\x06kembar\xff\xff\xff\x7fx"} {
		_ = os.WriteFile(toneFile(r.dir, 1), []byte(broken), 0o600)
		_ = twinState(r.dir, 1) // berkas rusak tidak boleh membuat mesinnya mati
	}
}
