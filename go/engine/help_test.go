package engine

import (
	"strings"
	"testing"
)

func TestBantuanSingkat(t *testing.T) {
	for _, q := range []string{"help", "Help!", "help me", "bantuan", "halo kak bantuin dong", "kamu bisa apa aja?", "bot ini bisa apa sih", "bisa bantu apa aja", "fitur apa aja",
		"apa aja yang bisa kamu lakukan", "apa saja yang bisa dibantu?", "cara pakai bot ini", "perintahnya apa aja", "bisa apa aja kamu"} {
		if !asksHelp(q) {
			t.Errorf("%q harus dianggap minta bantuan", q)
		}
	}
	for _, q := range []string{"", "halo", "bantu aku bikin surat izin", "help me translate this", "fiturnya apa aja", "ESP32 bisa apa aja", "bisa apa aja", "cara pakainya gimana", "bantuan sosial itu apa"} {
		if asksHelp(q) {
			t.Errorf("%q bukan minta bantuan", q)
		}
	}
	r := newRig(t)
	_ = Configure(`{"groqKey":"g","geminiKey":"m"}`)
	r.say(text("!ai"), false)
	requests = nil
	for _, q := range []string{"help", "!ai kamu bisa apa aja?"} {
		got := textOfReply(t, r.say(text(q), false))
		if got != helpText || len(requests) != 0 {
			t.Fatalf("%q dijawab %q dengan %d panggilan AI", q, got, len(requests))
		}
	}
	if len([]rune(helpText)) > 200 || strings.Count(helpText, "!") != 1 {
		t.Fatal("jawabannya harus pendek", len([]rune(helpText)))
	}
	// Sesudah itu obrolan tetap berlanjut ke AI.
	if got := textOfReply(t, r.say(text("jelaskan sensor ultrasonik"), false)); got != "*Halo* dari Groq" || len(requests) == 0 {
		t.Fatal(got, len(requests))
	}
}
