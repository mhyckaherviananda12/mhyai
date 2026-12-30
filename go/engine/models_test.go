package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// models mengurutkan model yang dipanggil sejak requests dikosongkan.
func models() string {
	var out []string
	for _, q := range requests {
		path, body, _ := strings.Cut(q, " ")
		switch {
		case strings.Contains(path, ":generateContent"):
			out = append(out, strings.TrimSuffix(path[strings.LastIndex(path, "/")+1:], ":generateContent"))
		case strings.HasSuffix(path, "/chat/completions"):
			_, m, _ := strings.Cut(body, `"model":"openai/`)
			m, _, _ = strings.Cut(m, `"`)
			out = append(out, m)
		}
	}
	return strings.Join(out, " ")
}

func TestPilihModel(t *testing.T) {
	r := newRig(t)
	defer func() { chatText = "**Halo** dari Groq" }()
	ask := func(q, want string) string {
		t.Helper()
		requests = nil
		got := textOfReply(t, r.sayFrom(text(q), true))
		if models() != want {
			t.Errorf("%q memakai %q, harusnya %q", q, models(), want)
		}
		return got
	}
	ask("!ai halo", "gpt-oss-20b")
	ask("!ai makasih ya", "gpt-oss-20b")
	ask("!ai apa itu PLC", "gemini-3.5-flash-lite")
	ask("!ai oke jelasin lagi dong", "gemini-3.5-flash-lite")
	if !strings.Contains(requests[0], passWord) || !strings.Contains(requests[0], `"thinkingLevel":"low"`) {
		t.Fatal("petunjuk oper belum ikut", requests[0])
	}

	// Model ringan menilai soalnya susah, lalu dioper. Jawaban opernya tidak pernah terkirim.
	apiHook = func(path, body string) (int, string) {
		if strings.Contains(path, "flash-lite") && strings.Contains(body, passWord) {
			return 200, `{"candidates":[{"content":{"parts":[{"text":"SOALSUSAH"}]}}]}`
		}
		return 0, ""
	}
	if got := ask("!ai buktikan akar dua irasional", "gemini-3.5-flash-lite gemini-3.8-flash"); got != "*Halo* dari Groq" {
		t.Fatal(got)
	}
	if strings.Contains(requests[1], passWord) {
		t.Fatal("model besar tidak boleh mengoper lagi")
	}

	// Jatah harian model besar habis, jadi diistirahatkan dan tidak dioper lagi.
	pass := apiHook
	apiHook = func(path, body string) (int, string) {
		if strings.Contains(path, "3.8-flash") || strings.Contains(path, "3.6-flash") {
			return 429, `{"error":{"code":429,"details":[{"quotaId":"GenerateRequestsPerDayPerProjectPerModel-FreeTier"},{"retryDelay":"12s"}]}}`
		}
		return pass(path, body)
	}
	ask("!ai hitung integral ini", "gemini-3.5-flash-lite gemini-3.8-flash gemini-3.6-flash gemini-3.5-flash-lite")
	ask("!ai hitung lagi yang tadi", "gemini-3.5-flash-lite")
	if p, yes := pauseOf("gemini-3.8-flash", time.Now()); !yes || time.Until(p.until) < 5*time.Minute {
		t.Fatal("jatah harian harus istirahat sampai terisi lagi", p)
	}

	// Semua habis, penanya diberi tahu jamnya dan API tidak dipanggil lagi.
	apiHook = func(path, body string) (int, string) {
		if strings.Contains(path, "chat/completions") {
			return 429, `{"error":{"message":"Rate limit reached on requests per day (RPD): Limit 100, Used 100. Please try again in 2h14m3.5s. Need more?"}}`
		}
		return 429, `{"error":{"details":[{"quotaId":"GenerateRequestsPerDay"}]}}`
	}
	requests = nil
	if got := textOfReply(t, r.sayFrom(text("!ai apa itu sensor"), true)); !strings.Contains(got, "sekitar jam") {
		t.Fatal(got)
	}
	ask("!ai apa itu motor", "")
	if p, _ := pauseOf("openai/gpt-oss-120b", time.Now()); time.Until(p.until) < 2*time.Hour || time.Until(p.until) > 3*time.Hour {
		t.Fatal("lama istirahat Groq harus dari pesannya", p.until)
	}

	// Kunci disimpan ulang berarti semua model dicoba lagi.
	apiHook = nil
	_ = Configure(`{"geminiKey":"m"}`)
	ask("!ai halo", "gemini-3.5-flash-lite")
	_ = Configure(`{"groqKey":"g"}`)
	ask("!ai apa itu PLC", "gpt-oss-120b")

	// Model yang tidak kenal pengaturan berpikir tetap dipakai.
	_ = Configure(`{"geminiKey":"m"}`)
	apiHook = func(path, body string) (int, string) {
		if strings.Contains(body, "thinkingLevel") {
			return 400, `{"error":{"message":"Thinking level is not supported for this model."}}`
		}
		return 0, ""
	}
	ask("!ai apa itu relay", "gemini-3.5-flash-lite gemini-3.5-flash-lite")
	ask("!ai apa itu kontaktor", "gemini-3.5-flash-lite")
}

func TestSuaraDisusunGemini(t *testing.T) {
	r := pickRig(t)
	defer func() { chatText = "**Halo** dari Groq" }()
	chatText = "Jangan begadang ya."
	requests = nil
	r.sayFrom(text("!ai ceramahin dia pake suara raka"), true)
	if models() != "gemini-3.5-flash-lite" {
		t.Fatal(models())
	}
	chatText = "PEJABAT"
	if _, err := SuggestStyle("gaya bicara pak menteri"); err == nil || !strings.Contains(err.Error(), "politisi") {
		t.Fatal(err)
	}
}

func TestBatasHarian(t *testing.T) {
	r := newRig(t)
	keys := `"groqKey":"g","geminiKey":"m"`
	if dailyLimit() != 20 {
		t.Fatal("bawaannya 20")
	}
	_ = Configure(`{` + keys + `,"dailyLimit":3}`)
	now := time.Now()
	r.now = func() time.Time { return now }
	for i := 0; i < 3; i++ {
		if len(r.say(text("!ai apa itu PLC"), i == 1)) != 1 {
			t.Fatal("masih dalam batas")
		}
	}
	// Bantuan, menu, dan stiker tidak memakai jatah.
	if got := textOfReply(t, r.say(text("!ai help"), false)); got != helpText {
		t.Fatal(got)
	}
	requests = nil
	if got := textOfReply(t, r.say(text("!ai apa itu motor"), false)); !strings.Contains(got, "3 permintaan") {
		t.Fatal(got)
	}
	if out := r.say(text("!vn halo semuanya"), false); len(out) != 0 || len(requests) != 0 {
		t.Fatal("cukup diberi tahu sekali", out, requests)
	}
	if len(r.sayFrom(text("!ai apa itu PLC"), true)) != 1 {
		t.Fatal("akun bot sendiri tidak dibatasi")
	}
	data, err := os.ReadFile(filepath.Join(r.dir, "jatah.json"))
	if err != nil || strings.Contains(string(data), "628999") {
		t.Fatal("nomornya tidak boleh tersimpan", string(data), err)
	}
	// Sesudah aplikasi dibuka ulang hitungannya tetap, besoknya mulai dari nol.
	r.used = tally{}
	if len(r.say(text("!ai apa itu PLC"), false)) != 0 {
		t.Fatal("hitungan harus tersimpan")
	}
	now = now.Add(24 * time.Hour)
	if len(r.say(text("!ai apa itu PLC"), false)) != 1 {
		t.Fatal("besoknya harus bisa lagi")
	}
	_ = Configure(`{` + keys + `,"dailyLimit":0}`)
	for i := 0; i < 25; i++ {
		if len(r.say(text("!ai apa itu PLC"), false)) != 1 {
			t.Fatal("0 berarti bebas")
		}
	}
}
