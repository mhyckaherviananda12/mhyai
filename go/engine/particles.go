package engine

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Imbuhan lisan seperti nah, sih, atau dong membuat ucapan terasa wajar bila jarang. AI sering kebablasan, jadi
// kelebihannya dibuang di sini. Teks yang diminta dibacakan apa adanya tidak lewat sini.

var (
	reAskParticle = regexp.MustCompile(`(?i)\b(?:imbuhan|selipan)(?:nya|2)?\b`)
	reNoParticle  = regexp.MustCompile(`(?i)\b(?:kurang(?:in|i|an)?|hapus(?:in|kan)?|hilang(?:in|kan)|buang(?:in)?|jangan|tanpa|ga usah|gak usah|kebanyakan|terlalu banyak)\b`)
)

const particleMarks = ",.!?…"

// isParticle menilai satu kata. first berarti kata pertama di kalimatnya, ends berarti diikuti tanda baca atau akhir teks.
func isParticle(word string, first, ends, comma bool) bool {
	switch word {
	case "nah", "eh", "hmm", "hm", "sih", "deh", "dong", "donk", "nih", "tuh", "lho", "loh":
		return true
	case "ya", "yah":
		return !first && ends // "ya udah" dan jawaban "ya, bisa" bukan imbuhan
	case "kan":
		return !first
	case "gitu":
		return !first && ends && comma // "jangan gitu" punya arti sendiri
	}
	return false
}

// thinParticles menyisakan paling banyak most imbuhan, tidak di dua kalimat berurutan, dan tidak kata yang sama dua kali.
func thinParticles(s string, most int) string {
	var out []string
	words, line, lastLine, start := strings.Fields(s), 0, -9, 0
	used := map[string]bool{}
	raise := false
	inTag := false
	for i, w := range words {
		if inTag || strings.HasPrefix(w, "[") {
			inTag = !strings.Contains(w, "]")
			out = append(out, w)
			if start == len(out)-1 {
				start++ // penanda nada bukan kata pertama
			}
			continue
		}
		core := strings.TrimRight(w, particleMarks)
		mark := w[len(core):]
		first := len(out) == start
		comma := !first && strings.HasSuffix(out[len(out)-1], ",")
		stop := strings.ContainsAny(mark, "!?") || mark == "."
		name := strings.ToLower(core)
		if isParticle(name, first, mark != "" || i == len(words)-1, comma) {
			if len(used) < most && !used[name] && line-lastLine > 1 {
				used[name], lastLine = true, line
			} else if !(first && stop) { // kalimat yang isinya cuma satu kata dibiarkan
				if first {
					raise = raise || unicode.IsUpper([]rune(core)[0])
				} else if mark != "" {
					prev := strings.TrimRight(out[len(out)-1], ",")
					if strings.TrimRight(prev, particleMarks) == prev {
						out[len(out)-1] = prev + mark
					}
				}
				if stop {
					line, start = line+1, len(out)
				}
				continue
			}
		}
		if raise {
			r, n := utf8.DecodeRuneInString(w)
			w, raise = string(unicode.ToUpper(r))+w[n:], false
		}
		out = append(out, w)
		if stop {
			line, start = line+1, len(out)
		}
	}
	return strings.Join(out, " ")
}

// calmSpeech membatasi imbuhan di ucapan buatan AI, kecuali penanya sendiri yang membicarakan imbuhannya.
func calmSpeech(s, ask string) string {
	most := 1
	if len(strings.Fields(s)) > 35 {
		most = 2
	}
	if reAskParticle.MatchString(ask) {
		if !reNoParticle.MatchString(ask) {
			return s
		}
		most = 0
	}
	return thinParticles(s, most)
}
