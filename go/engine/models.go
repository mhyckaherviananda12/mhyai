package engine

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Pemilihan model. Tiap jenis pekerjaan punya urutan modelnya sendiri. Model yang jatahnya habis diistirahatkan
// sampai jatahnya terisi lagi, supaya pesan berikutnya tidak membuang waktu mencobanya.

type job int

const (
	jobUsual job = iota // pertanyaan biasa
	jobLight            // sapaan dan obrolan ringan
	jobHard             // hitungan, kode, analisis
	jobVoice            // isi pesan suara dan gaya bicara
	jobSee              // foto, rekaman, dan PDF
	jobWrite            // dokumen panjang
)

type brain struct {
	name  string
	think string // seberapa dalam berpikir, kosong berarti bawaan modelnya
	groq  bool
	code  bool // boleh menjalankan kode Python untuk menghitung
}

// reCompute mengenali pekerjaan yang hasilnya lebih baik dihitung dengan kode daripada dikira kira.
var reCompute = regexp.MustCompile(`(?i)\b(?:hitung\w*|tentukan|konstruksikan|buktikan|matriks|eksak|integral|turunan|diferensial|determinan|eigen\w*|polinomial|statistik\w*|rata-rata|standar deviasi|varians|regresi|` +
	`korelasi|simulasi|probabilitas|peluang|persamaan|optimasi|graf|faktorisasi|numerik|compute|calculate|solve|prove|python)\b`)

var (
	groqSmall = brain{"openai/gpt-oss-20b", "low", true, false}
	groqBig   = brain{"openai/gpt-oss-120b", "low", true, false}
	lite      = brain{"gemini-3.5-flash-lite", "low", false, false}
	liteOld   = brain{"gemini-3.1-flash-lite", "", false, false}
	liteLast  = brain{"gemini-2.5-flash-lite", "", false, false}
	strong    = brain{"gemini-3.8-flash", "", false, false}
	strongOld = brain{"gemini-3.6-flash", "", false, false}
	flashOld  = brain{"gemini-3.5-flash", "", false, false}

	routes = map[job][]brain{
		jobUsual: {lite, liteOld, groqBig, groqSmall, liteLast},
		jobLight: {groqSmall, lite, liteOld, groqBig, liteLast},
		jobHard:  {strong, strongOld, {lite.name, "high", false, false}, {groqBig.name, "medium", true, false}, flashOld, liteOld},
		jobVoice: {lite, liteOld, groqBig, groqSmall, liteLast},
		jobSee:   {lite, liteOld, flashOld, strongOld, liteLast},
		jobWrite: {strong, strongOld, {lite.name, "medium", false, false}, flashOld, liteOld, groqBig},
	}
)

// Istirahat tiap model, disimpan di RAM saja.
type pause struct {
	until time.Time
	err   error
}

var (
	restMu  sync.Mutex
	resting = map[string]pause{}
	noThink = map[string]bool{} // model yang menolak pengaturan berpikir

	reTryAgain   = regexp.MustCompile(`(?i)try again in ((?:\d+(?:\.\d+)?(?:ms|h|m|s))+)`)
	reRetryDelay = regexp.MustCompile(`"retryDelay"\s*:\s*"(\d+(?:\.\d+)?s)"`)
)

func wakeAll() {
	restMu.Lock()
	defer restMu.Unlock()
	resting, noThink = map[string]pause{}, map[string]bool{}
}

func pauseOf(name string, now time.Time) (pause, bool) {
	restMu.Lock()
	defer restMu.Unlock()
	p, ok := resting[name]
	return p, ok && now.Before(p.until)
}

// restFor menghitung lama istirahat dari jawaban galatnya. Nol berarti boleh langsung dicoba lagi.
func restFor(err error, now time.Time) time.Duration {
	var e *apiError
	if !errors.As(err, &e) {
		return 0
	}
	low := strings.ToLower(e.body)
	switch e.status {
	case http.StatusTooManyRequests:
		if strings.Contains(low, "limit: 0") {
			return 24 * time.Hour
		}
		if strings.Contains(low, "perday") {
			// Jatah harian Gemini terisi lagi tengah malam waktu Pasifik, sekitar jam 15 WIB.
			next := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 8, 5, 0, 0, time.UTC)
			if !next.After(now) {
				next = next.Add(24 * time.Hour)
			}
			return next.Sub(now)
		}
		for _, re := range []*regexp.Regexp{reTryAgain, reRetryDelay} {
			if m := re.FindStringSubmatch(e.body); m != nil {
				if d, err := time.ParseDuration(m[1]); err == nil {
					return min(d+time.Second, 24*time.Hour)
				}
			}
		}
		if strings.Contains(low, "per day") {
			return time.Hour
		}
		return time.Minute
	case http.StatusNotFound:
		return 12 * time.Hour
	case http.StatusUnauthorized, http.StatusForbidden:
		return 10 * time.Minute
	case http.StatusServiceUnavailable:
		return 20 * time.Second
	}
	return 0
}

// runAI mencoba model satu per satu sesuai jenis pekerjaannya.
func runAI(ctx context.Context, kind job, system string, history []turn, parts []part) (string, error) {
	c := cfg()
	media := false
	words := ""
	for _, p := range parts {
		media = media || p.data != nil || p.uri != ""
		words = strings.TrimSpace(words + "\n\n" + p.text)
	}
	if c.GeminiKey == "" && (media || c.GroqKey == "") {
		if media {
			return "", userError("Kunci Gemini belum diisi di aplikasi MhyAi.")
		}
		return "", userError("Kunci Groq belum diisi di aplikasi MhyAi.")
	}
	var first error
	var wake time.Time
	for _, m := range routes[kind] {
		if m.groq && (media || c.GroqKey == "") || !m.groq && c.GeminiKey == "" {
			continue
		}
		now := time.Now()
		if p, yes := pauseOf(m.name, now); yes {
			if first == nil || !isQuota(first) && isQuota(p.err) {
				first = p.err
			}
			if isQuota(p.err) && (wake.IsZero() || p.until.Before(wake)) {
				wake = p.until
			}
			continue
		}
		var a string
		var err error
		if m.groq {
			a, err = groqOne(ctx, m, system, append(append([]turn{}, history...), turn{"user", words}))
		} else {
			m.code = (kind == jobHard || kind == jobWrite) && reCompute.MatchString(words)
			a, err = geminiOne(ctx, m, system, history, parts)
		}
		if err == nil {
			logs.add("Dijawab " + m.name)
			return dropCommand(words, a), nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if d := restFor(err, now); d > 0 {
			restMu.Lock()
			resting[m.name] = pause{now.Add(d), err}
			restMu.Unlock()
			logs.add(m.name + " istirahat " + d.Round(time.Second).String() + ", " + err.Error())
			if isQuota(err) && (wake.IsZero() || now.Add(d).Before(wake)) {
				wake = now.Add(d)
			}
		}
		// Kunci yang ditolak atau jatah yang habis lebih berguna diceritakan daripada model yang tidak ada.
		if first == nil || missing(first) || !isQuota(first) && isQuota(err) {
			first = err
		}
	}
	if isQuota(first) {
		return "", quotaError(wake)
	}
	return "", first
}

func isQuota(err error) bool {
	var e *apiError
	return errors.As(err, &e) && e.status == http.StatusTooManyRequests
}

func missing(err error) bool {
	var e *apiError
	return errors.As(err, &e) && e.status == http.StatusNotFound
}

func quotaError(wake time.Time) error {
	if left := time.Until(wake); left > 10*time.Minute {
		at := wake.Local()
		return userError(fmt.Sprintf("Jatah AI gratis hari ini lagi habis. Bisa dipakai lagi sekitar jam %s.", at.Format("15.04")))
	}
	return errQuota
}

// strongReady menandai masih ada model besar yang bisa dimintai tolong.
func strongReady() bool {
	if cfg().GeminiKey == "" {
		return false
	}
	for _, m := range []brain{strong, strongOld} {
		if _, yes := pauseOf(m.name, time.Now()); !yes {
			return true
		}
	}
	return false
}

// passWord dijawab model ringan bila soalnya lebih cocok untuk model besar.
const passWord = "SOALSUSAH"

const passGuide = " Sebelum menjawab, nilai dulu soalnya. Bila perlu hitungan beberapa langkah, pembuktian, soal pelajaran atau kuliah yang harus tepat, kode program, mencari kesalahan kode, " +
	"atau analisis dan perbandingan yang mendalam, jangan dijawab. Balas hanya dengan satu kata " + passWord + ", nanti model yang lebih besar yang mengerjakan. " +
	"Selain itu, termasuk obrolan, pengetahuan umum, dan hitungan sederhana, langsung jawab seperti biasa."

func passed(a string) bool {
	a = strings.ToUpper(strings.TrimLeft(a, " *_\"'`\n"))
	return strings.HasPrefix(a, passWord) && len(a) < len(passWord)+40
}

// askAI menjawab satu pertanyaan. Untuk pertanyaan biasa, model ringannya sendiri yang menilai apakah perlu dioper.
func askAI(ctx context.Context, kind job, system string, history []turn, parts []part) (string, error) {
	first, guided := kind, system
	if kind == jobUsual || kind == jobSee {
		if strongReady() {
			guided += passGuide
		}
	}
	a, err := runAI(ctx, first, guided, history, parts)
	if err != nil || !passed(a) {
		return a, err
	}
	logs.add("Dioper ke model besar")
	return runAI(ctx, jobHard, system, history, parts)
}

var (
	reChatter = regexp.MustCompile(`(?i)\b(?:halo+|hallo|hai+|hi|hei|hey|p|pagi|siang|sore|malam|assalamualaikum|makasih+|mksh|terima kasih|thanks|thank you|tq|oke+|ok|okey|sip+|mantap|keren|siap|baik|nice|good|bye|dadah|met|selamat|iya+|ya+|yoi|nggak|gak|ga|enggak|wkwk\w*|haha\w*|hehe\w*|hmm+|lucu|asik|apa kabar|lagi apa)\b`)
	reSerious = regexp.MustCompile(`(?i)\b(?:siapa|kenapa|knp|mengapa|gimana|gmn|bagaimana|kapan|mana|berapa|jelas\w*|cari\w*|buat\w*|bikin\w*|tulis\w*|contoh|arti\w*|terjemah\w*|translate|hitung\w*|cerita\w*|tolong|bantu\w*|sebut\w*|rekomendasi|saran|beda\w*|suruh|kasih|ubah|ganti|lebih)\b|\d`)
)

// weigh mengenali sapaan dan obrolan pendek. Selain itu dinilai sendiri oleh AI.
func weigh(text string) job {
	if n := len(strings.Fields(text)); n > 0 && n <= 6 && reChatter.MatchString(text) && !reSerious.MatchString(text) {
		return jobLight
	}
	return jobUsual
}
