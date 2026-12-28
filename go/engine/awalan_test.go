package engine

import (
	"strings"
	"testing"
)

func TestDropCommand(t *testing.T) {
	for _, c := range []struct{ q, in, want string }{
		{"apa njir", "*!vn cowo*\n\nSaya minta maaf.", "Saya minta maaf."},
		{"apa njir", "!vn cewe halo juga", "halo juga"},
		{"apa njir", "```!vn cowok```\nSiap.", "Siap."},
		{"apa njir", "!ai\n- satu\n- dua", "- satu\n- dua"},
		{"gimana cara vn cowok", "!vn cowo lalu teksnya.", "!vn cowo lalu teksnya."},
		{"halo", "Pakai !vn cowo untuk suara cowok.", "Pakai !vn cowo untuk suara cowok."},
		{"halo", "!vn cowo", "!vn cowo"},
		{"halo", "!aing lapar", "!aing lapar"},
	} {
		if got := dropCommand(c.q, c.in); got != c.want {
			t.Errorf("dropCommand(%q, %q) = %q, mau %q", c.q, c.in, got, c.want)
		}
	}
}

func TestSuaraModelBaru(t *testing.T) {
	r := newRig(t)
	ttsGone = true
	out := r.say(text("!vn cowo ceria halo teman"), false)
	if len(out) != 1 || out[0].AudioMessage == nil {
		t.Fatal(out)
	}
	all := strings.Join(requests, "\n")
	for _, want := range []string{"/gemini-3.8-flash-tts:generateContent", `"text":"halo teman"`,
		`"speech_metadata":{"style":"cheerfully"}`, `"voiceConfig":{"voice":`} {
		if !strings.Contains(all, want) {
			t.Errorf("permintaan suara tidak memuat %s\n%s", want, clip(all, 1500))
		}
	}
}
