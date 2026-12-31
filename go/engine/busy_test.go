package engine

import (
	"context"
	"strings"
	"testing"
	"time"
)

const (
	dayOut  = `{ "error": { "code": 429, "message": "You exceeded your current quota, please check your plan and billing details.", "details": [{"quotaId":"GenerateRequestsPerDayPerProjectPerModel-FreeTier"}] } }`
	busyOut = `{ "error": { "code": 503, "message": "This model is currently experiencing high demand. Please try again later.", "status": "UNAVAILABLE" } }`
)

func lastLogs(n int) string {
	l := logs.lines()
	return strings.Join(l[max(0, len(l)-n):], "\n")
}

// Keadaan di layar pemilik bot, jatah model besar habis dan server Gemini sedang ramai.
func TestServerRamaiSaatBuatBerkas(t *testing.T) {
	r := newRig(t)
	zone.Store(time.FixedZone("WIB", 7*3600))
	defer zone.Store(nil)
	calls := 0
	apiHook = func(path, body string) (int, string) {
		switch {
		case strings.Contains(path, "flash-lite"):
			if calls++; calls < 6 {
				return 503, busyOut
			}
			return 200, candidate("# Hasil\n\nIsinya.")
		case strings.Contains(path, "chat/completions"):
			return 413, `{"error":{"message":"Request too large for model"}}`
		}
		return 429, dayOut
	}
	requests = nil
	if got := fileOf(t, r.say(text("!berkas makalah energi surya"), false)); got != "Hasil.pdf" {
		t.Fatalf("%q setelah %s\n%s", got, models(), lastLogs(12))
	}
	// Model besar tidak dicoba lagi di putaran kedua karena jatahnya memang habis.
	if want := "gemini-3.8-flash gemini-3.6-flash gemini-3.5-flash-lite gemini-3.5-flash-lite gemini-3.5-flash gemini-3.1-flash-lite gemini-3.1-flash-lite gpt-oss-120b gemini-3.5-flash-lite gemini-3.5-flash-lite"; models() != want {
		t.Fatal(models())
	}
	notes := lastLogs(12)
	for _, want := range []string{"gemini-3.8-flash dilewati, jatah gratis hari ini habis, dipakai lagi ", "jam 15.05", "gemini-3.5-flash-lite dilewati, server Gemini sedang ramai", "gpt-oss-120b dilewati, permintaannya terlalu panjang untuk model ini", "Dijawab gemini-3.5-flash-lite", clock(time.Now()).Format("02/01 15.")} {
		if !strings.Contains(notes, want) {
			t.Errorf("%q tidak ada di\n%s", want, notes)
		}
	}
	if strings.Contains(notes, "{") {
		t.Error("galat mentah masih tampil", notes)
	}

	// Pertanyaan biasa langsung pindah model tanpa menunggu.
	wakeAll()
	calls, requests = 0, nil
	r.say(text("!ai apa itu relay"), false)
	if !strings.HasPrefix(models(), "gemini-3.5-flash-lite gemini-3.1-flash-lite") {
		t.Fatal(models())
	}

	// Yang tersisa cuma server ramai, jadi tidak perlu menunggu sampai jatahnya terisi.
	wakeAll()
	calls = -1000
	if got := textOfReply(t, r.sayFrom(text("!berkas makalah energi surya"), true)); !strings.Contains(got, "semenit") {
		t.Fatal(got)
	}

	// Semua jatah habis, jamnya memakai waktu HP.
	wakeAll()
	apiHook = func(string, string) (int, string) { return 429, dayOut }
	if got := textOfReply(t, r.sayFrom(text("!ai apa itu sensor"), true)); !strings.Contains(got, "jam 15.05") {
		t.Fatal(got)
	}
}

func TestModelLambatDiganti(t *testing.T) {
	r := newRig(t)
	defer func(d time.Duration) { heavyLimit = d }(heavyLimit)
	heavyLimit = 80 * time.Millisecond
	apiHook = func(path, body string) (int, string) {
		if strings.Contains(path, "3.8-flash") {
			time.Sleep(200 * time.Millisecond)
		}
		return 200, candidate("# Cepat\n\nIsinya.")
	}
	if got := fileOf(t, r.say(text("!berkas makalah energi surya"), false)); got != "Cepat.pdf" {
		t.Fatalf("%q\n%s", got, lastLogs(5))
	}
	if !strings.Contains(lastLogs(6), "gemini-3.8-flash dilewati, terlalu lama menjawab") {
		t.Fatal(lastLogs(6))
	}
}

// Kegagalan karena waktu habis tetap harus dikabarkan ke penanya.
func TestWaktuHabisTetapDikabari(t *testing.T) {
	r := newRig(t)
	defer func(f func(string) time.Duration) { patience = f }(patience)
	patience = func(string) time.Duration { return 10 * time.Millisecond }
	r.run(&request{info: r.info(false), cmd: "ai"}, func(ctx context.Context, _ *request) error {
		<-ctx.Done()
		return ctx.Err()
	})
	if len(r.wa.sent) != 1 || !strings.Contains(textOf(r.wa.sent[0]), "kelamaan") {
		t.Fatal(r.wa.sent)
	}
}

func TestRuangJawabanGroq(t *testing.T) {
	newRig(t)
	_ = Configure(`{"groqKey":"g"}`)
	apiHook = nil
	for _, c := range []struct {
		kind job
		size int
		want string
	}{{jobUsual, 10, `"max_completion_tokens":2048`}, {jobWrite, 3000, `"max_completion_tokens":6000`}, {jobWrite, 9000, `"max_completion_tokens":4800`}, {jobWrite, 60000, `"max_completion_tokens":2048`}} {
		if _, err := chatAI(context.Background(), c.kind, "", nil, strings.Repeat("a", c.size)); err != nil {
			t.Fatal(err)
		}
		if q := lastRequest(); !strings.Contains(q, c.want) {
			t.Errorf("%d huruf seharusnya %s", c.size, c.want)
		}
	}
}
