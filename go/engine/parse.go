package engine

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// reMyVoice mengenali !vn1, !vn2, dan seterusnya, yaitu suara tiruan pemilik bot.
var reMyVoice = regexp.MustCompile(`^vn[1-9][0-9]?$`)

var known = map[string]string{
	"menu": "menu", "help": "menu", "ai": "ai", "rangkum": "rangkum", "vn": "vn",
	"gambar": "gambar", "sgambar": "sgambar", "s": "s", "sticker": "s", "stiker": "s",
	"teks": "teks", "bulat": "bulat", "nobg": "nobg", "sgif": "sgif", "foto": "foto", "toimg": "foto",
	"ingatkan": "ingatkan", "qr": "qr", "pdf": "pdf", "selesai": "selesai", "batal": "batal", "cuaca": "cuaca",
	"stop": "stop", "lupa": "lupa", "cari": "cari", "berkas": "berkas", "dokumen": "berkas", "surat": "surat", "word": "word", "ubah": "ubah", "convert": "ubah", "konversi": "ubah", "docx": "word",
}

func splitWord(s string) (string, string) {
	i := strings.IndexFunc(s, unicode.IsSpace)
	if i < 0 {
		return s, ""
	}
	return s[:i], strings.TrimSpace(s[i:])
}

func bang(t string) (string, string, bool) {
	word, rest := splitWord(strings.TrimSpace(t[1:]))
	low := strings.ToLower(word)
	if reMyVoice.MatchString(low) {
		return low, rest, true
	}
	cmd, ok := known[low]
	return cmd, rest, ok
}

// parseCall menentukan apakah bot dipanggil. Bot hanya dipanggil lewat perintah
// berawalan tanda seru atau pesan berawalan MhyAi. Tag ke nomor bot saja tidak
// memanggil, karena bot bisa berjalan di nomor pribadi pemiliknya.
func parseCall(text string, mentioned bool, own []string) (cmd, args string, called bool) {
	t := strings.TrimSpace(text)
	if mentioned {
		for _, id := range own {
			if id != "" {
				t = strings.ReplaceAll(t, "@"+id, "")
			}
		}
		t = strings.TrimSpace(t)
	}
	if strings.HasPrefix(t, "!") {
		return bang(t)
	}
	byName := false
	if len(t) >= 5 && strings.EqualFold(t[:5], "mhyai") {
		rest := t[5:]
		if rest == "" || !isWordStart(rest) {
			byName = true
			t = strings.TrimSpace(strings.TrimLeft(rest, " \t\r\n,.;:!?-"))
			if strings.HasPrefix(strings.TrimSpace(strings.TrimLeft(rest, " ,.;:-")), "!") {
				t = strings.TrimSpace(strings.TrimLeft(rest, " ,.;:-"))
				return bang(t)
			}
		}
	}
	if !byName {
		return "", "", false
	}
	low := strings.ToLower(strings.Trim(t, " ?.!"))
	if low == "" || low == "menu" || low == "help" {
		return "menu", "", true
	}
	return "ai", t, true
}

func isWordStart(s string) bool {
	for _, r := range s {
		return unicode.IsLetter(r) || unicode.IsDigit(r)
	}
	return false
}

type voiceRequest struct {
	male    bool
	style   string
	text    string
	compose bool // isi VN disusun AI dulu
	own     int  // nomor suara tiruan
}

var voiceStyles = map[string]string{
	"ceria": "cheerfully", "lembut": "softly and gently", "santai": "in a relaxed casual way",
	"serius": "seriously", "sedih": "sadly", "marah": "angrily", "semangat": "with lots of energy",
	"bisik": "in a whisper", "formal": "formally", "lucu": "playfully", "romantis": "warmly",
}

var composeStarts = []string{
	"jelaskan", "jelasin", "terangkan", "ceritakan", "ceritain", "jawab", "buatkan", "buatin",
	"bikinin", "bikinkan", "sebutkan", "sebutin", "kasih tau", "kasih tahu", "terjemahkan",
	"apa itu", "gimana cara", "bagaimana cara", "ceramahin", "ceramahi", "nasihatin", "nasehatin", "nasihati",
	"semangatin", "semangati", "marahin", "marahi", "godain", "hibur", "hiburin", "roasting", "pantunin", "tanggapi", "tanggapin", "ucapan", "ucapin", "ucapkan",
}

func parseVoice(args string) voiceRequest {
	v := voiceRequest{}
	word, rest := splitWord(strings.TrimSpace(args))
	switch strings.ToLower(word) {
	case "cewe", "cewek", "wanita", "perempuan":
	case "cowo", "cowok", "pria", "laki":
		v.male = true
	default:
		rest = strings.TrimSpace(args)
	}
	w, r := splitWord(rest)
	if s, ok := voiceStyles[strings.ToLower(w)]; ok && r != "" {
		v.style, rest = s, r
	}
	v.text, v.compose = rest, wantsCompose(rest)
	return v
}

// wantsCompose bernilai benar bila isinya permintaan menyusun naskah, bukan teks untuk dibaca.
func wantsCompose(text string) bool {
	low := strings.ToLower(strings.TrimSpace(text))
	for _, p := range composeStarts {
		if strings.HasPrefix(low, p+" ") {
			return true
		}
	}
	return false
}

var (
	reRelative = regexp.MustCompile(`(?i)^(?:dalam\s+)?(\d{1,4})\s*(detik|menit|mnt|jam|hari)(?:\s+lagi)?(?:\s+|$)`)
	reDay      = regexp.MustCompile(`(?i)^(hari ini|besok|lusa|nanti)(?:\s+|$)`)
	reDate     = regexp.MustCompile(`^(\d{1,2})[/-](\d{1,2})(?:\s+|$)`)
	reClock    = regexp.MustCompile(`(?i)^(?:(?:jam|pukul)\s+)?(\d{1,2})[.:](\d{2})(?:\s+|$)`)
	reHour     = regexp.MustCompile(`(?i)^(?:jam|pukul)\s+(\d{1,2})(?:\s+|$)`)
)

// parseReminder membaca waktu pengingat. ok bernilai false bila waktunya tidak dikenali.
func parseReminder(args string, now time.Time) (at time.Time, text string, ok bool) {
	s := strings.TrimSpace(args)
	if m := reRelative.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		unit := map[string]time.Duration{"detik": time.Second, "menit": time.Minute, "mnt": time.Minute, "jam": time.Hour, "hari": 24 * time.Hour}[strings.ToLower(m[2])]
		if n <= 0 || time.Duration(n)*unit > 366*24*time.Hour {
			return at, "", false
		}
		return now.Add(time.Duration(n) * unit), strings.TrimSpace(s[len(m[0]):]), true
	}
	day := -1
	var date []int
	takeDay := func() {
		if m := reDay.FindStringSubmatch(s); m != nil {
			day = map[string]int{"hari ini": 0, "nanti": -1, "besok": 1, "lusa": 2}[strings.ToLower(m[1])]
			s = s[len(m[0]):]
		}
	}
	takeDay()
	if m := reDate.FindStringSubmatch(s); m != nil {
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		date = []int{d, mo}
		s = s[len(m[0]):]
	}
	hour, minute := 0, 0
	if m := reClock.FindStringSubmatch(s); m != nil {
		hour, _ = strconv.Atoi(m[1])
		minute, _ = strconv.Atoi(m[2])
		s = s[len(m[0]):]
	} else if m := reHour.FindStringSubmatch(s); m != nil {
		hour, _ = strconv.Atoi(m[1])
		s = s[len(m[0]):]
	} else {
		return at, "", false
	}
	if hour > 23 || minute > 59 {
		return at, "", false
	}
	takeDay()
	y, mo, d := now.Date()
	at = time.Date(y, mo, d, hour, minute, 0, 0, now.Location())
	switch {
	case date != nil:
		at = time.Date(y, time.Month(date[1]), date[0], hour, minute, 0, 0, now.Location())
		if at.Day() != date[0] || int(at.Month()) != date[1] {
			return time.Time{}, "", false
		}
		if !at.After(now) {
			at = at.AddDate(1, 0, 0)
		}
	case day > 0:
		at = at.AddDate(0, 0, day)
	case !at.After(now):
		if day == 0 {
			return time.Time{}, "", false
		}
		at = at.AddDate(0, 0, 1)
	}
	return at, strings.TrimSpace(s), true
}

var (
	reBold   = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	reHeader = regexp.MustCompile(`(?m)^#{1,6}\s+(.+)$`)
)

// waText mengubah format Markdown dari AI menjadi format WhatsApp.
func waText(s string) string {
	s = mathWords(s)
	s = reBold.ReplaceAllString(s, "*$1*")
	s = reHeader.ReplaceAllString(s, "*$1*")
	s = strings.ReplaceAll(s, "**", "*")
	return strings.TrimSpace(s)
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
