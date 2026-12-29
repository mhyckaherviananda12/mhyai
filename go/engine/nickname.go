package engine

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Nama suara tiruan sekaligus menjadi perintahnya, misalnya suara bernama spesial dipanggil !vnspesial.

func voiceName(name string, n int) string {
	name = strings.Join(strings.Fields(strings.NewReplacer("*", "", "_", " ", "`", "", "~", "").Replace(name)), " ")
	if name == "" {
		name = "suara " + strconv.Itoa(n)
	}
	return strings.TrimSpace(clip(name, 30))
}

var reTakenNick = regexp.MustCompile(`^(?:suara\d*|cewek?|cowok?|wanita|perempuan|pria|laki.*|nya|in|kan|note|.)$`)

// nick mengembalikan bagian perintah sesudah !vn, atau kosong bila namanya tidak bisa dipakai.
func (v myVoice) nick() string {
	s := strings.Map(func(r rune) rune {
		if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return unicode.ToLower(r)
		}
		return -1
	}, v.Name)
	s = strings.TrimPrefix(s, "vn")
	if s == "" || len(s) > 16 || unicode.IsDigit(rune(s[0])) || reTakenNick.MatchString(s) {
		return ""
	}
	return s
}

// RenameVoice mengganti nama suara nomor n.
func RenameVoice(dir string, n int, name string) error {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	list := loadVoices(dir)
	name = voiceName(name, n)
	nick := myVoice{Name: name}.nick()
	at := -1
	for i, v := range list {
		if v.N == n {
			at = i
		} else if nick != "" && v.nick() == nick {
			return userError("Nama itu sudah dipakai !vn" + strconv.Itoa(v.N) + ".")
		}
	}
	if at < 0 {
		return errNoVoice
	}
	list[at].Name = name
	return saveVoices(dir, list)
}

var (
	reNickCall = regexp.MustCompile(`(?i)^(\s*!\s*)vn([a-z][a-z0-9]*)`)
	reNickWord = regexp.MustCompile(`(?i)\bvn ?([a-z][a-z0-9]*)\b`)
	reNickSaid = regexp.MustCompile(`(?i)\b((?:pake|pakai|pke|ganti|jadi|ke)\s+suara\s+)([a-z][a-z0-9]*)\b`)
	reRename   = regexp.MustCompile(`(?i)^(?:kasih|kasi|beri|ganti|ubah)\s+nama(?:nya)?\s+(?:jadi\s+|ke\s+)?([a-z][a-z0-9]*)[\s.!]*$`)
	reRenameAI = regexp.MustCompile(`(?i)^(?:tolong\s+)?(?:suara\s+)?vn(\d{1,2})\s+((?:di)?(?:kasih|kasi|beri|ganti|ubah)\s+nama.*)$`)
	reRenameOf = regexp.MustCompile(`(?i)^(?:tolong\s+)?(?:kasih|kasi|beri|ganti|ubah)\s+nama\s+(?:suara\s+)?vn(\d{1,2})\s+(?:jadi\s+|ke\s+)?([a-z][a-z0-9]*(?: [a-z0-9]+){0,2})[\s.!]*$`)
)

// numbered mengganti nama suara di pesan menjadi nomornya, sehingga !vnspesial dibaca sebagai !vn1.
func (b *bot) numbered(text string) string {
	voiceMu.Lock()
	list := loadVoices(b.dir)
	voiceMu.Unlock()
	nicks := map[string]string{}
	for _, v := range list {
		if n := v.nick(); n != "" && nicks[n] == "" {
			nicks[n] = "vn" + strconv.Itoa(v.N)
		}
	}
	if len(nicks) == 0 {
		return text
	}
	swap := func(re *regexp.Regexp, s string, prefix, name int) string {
		return re.ReplaceAllStringFunc(s, func(w string) string {
			m := re.FindStringSubmatch(w)
			if to := nicks[strings.ToLower(m[name])]; to != "" {
				if prefix > 0 {
					return m[prefix] + to
				}
				return to
			}
			return w
		})
	}
	// Isi pesan suaranya sendiri tidak disentuh.
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(text)), "!vn") {
		return swap(reNickCall, text, 1, 2)
	}
	return swap(reNickSaid, swap(reNickWord, text, 0, 1), 1, 2)
}

// renameAsk mengenali "vn1 kasih nama vnspesial" dan "ganti nama vn1 jadi spesial".
func renameAsk(q string) (cmd, args string, ok bool) {
	q = strings.TrimSpace(q)
	if m := reRenameAI.FindStringSubmatch(q); m != nil && reRename.MatchString(strings.TrimPrefix(strings.ToLower(m[2]), "di")) {
		return "vn" + m[1], strings.TrimPrefix(strings.ToLower(m[2]), "di"), true
	}
	if m := reRenameOf.FindStringSubmatch(q); m != nil {
		return "vn" + m[1], "ganti nama " + strings.ReplaceAll(m[2], " ", ""), true
	}
	return "", "", false
}
