package engine

import (
	"os"
	"strings"
	"testing"
)

func pickRig(t *testing.T) *rig {
	r := newRig(t)
	_ = Configure(`{"groqKey":"g","geminiKey":"m"}`)
	for i, name := range []string{"Raka", "wowo", "Budi Santoso"} {
		if _, err := AddVoice(r.dir, name, wavOf(12), r.host); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(toneFile(r.dir, i+1), []byte([]string{"raka", "wowo", "budi"}[i]), 0o600)
	}
	return r
}

// Suara yang disebut belakangan harus dipakai, bukan suara dari pesan sebelumnya.
func TestGantiKeSuaraBernama(t *testing.T) {
	r := pickRig(t)
	defer func() { chatText = "**Halo** dari Groq" }()
	voice := func(q, want string) {
		t.Helper()
		r.host.calls = nil
		out := r.sayFrom(text(q), true)
		if len(out) != 1 || out[0].AudioMessage == nil || strings.Join(r.host.calls, "|") != want {
			t.Errorf("%q, %v %q, harusnya %q", q, out, r.host.calls, want)
		}
	}
	for _, q := range []string{
		"!ai coba suara wowo", "coba suara wowo", "!ai coba pake suara wowo", "!ai ganti suara wowo dong", "sekarang suara wowo", "!ai coba wowo", "wowo dong", "ganti ke wowo",
		"!ai coba suara vnwowo", "!ai coba suaranya wowo", "!ai coba suara si wowo", "pake wowo aja", "!ai versi wowo", "!ai kalau suara wowo gimana jadinya ya",
	} {
		chatText = "Jangan begadang."
		voice("!ai ceramahin dia pake suara raka", "raka Jangan begadang.")
		chatText = "GANTISUARA wowo."
		voice(q, "wowo Jangan begadang.")
	}
	chatText = "REVISI"
	voice("!ai coba suara budi santoso", "budi Jangan begadang.")
	voice("yg galaaak dkit napa", "budi REVISI")
	voice("yg galaaak dkit napa suara raka gitu lho", "raka REVISI")

	// Permintaan baru dengan suara lain.
	chatText = "Tidur sana."
	voice("!ai ceramahin dia suara wowo", "wowo Tidur sana.")
	voice("!ai ceramahin dia pake budi santoso", "budi Tidur sana.")

	// Suara yang tidak ada tidak diganti diam-diam dengan suara terakhir.
	chatText = "GANTISUARA jono"
	r.host.calls = nil
	if got := textOfReply(t, r.sayFrom(text("!ai coba suara jono"), true)); !strings.Contains(got, "belum ada") || len(r.host.calls) != 0 {
		t.Fatal(got, r.host.calls)
	}

	// Kalimat yang cuma menyebut namanya tetap obrolan biasa.
	chatText = "Oke."
	for _, q := range []string{"!ai kenapa suara wowo serak", "!ai siapa itu wowo", "!ai aku suka suara wowo", "!ai halo wowo", "!ai itu suara wowo?", "!ai wowo kemarin ke mana"} {
		r.host.calls = nil
		if got := textOfReply(t, r.sayFrom(text(q), true)); got != "Oke." || len(r.host.calls) != 0 {
			t.Errorf("%q, %q %q", q, got, r.host.calls)
		}
	}

	// Belum ada ucapan sebelumnya, jadi dibacakan contoh pendek. Orang luar tetap ditolak.
	r = pickRig(t)
	voice("!ai coba suara wowo", "wowo "+sampleSpeech)
	r = pickRig(t)
	if got := textOfReply(t, r.sayFrom(text("!ai coba suara wowo"), false)); !strings.Contains(got, "pemilik") {
		t.Fatal(got)
	}
}
