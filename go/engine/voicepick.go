package engine

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Mengenali suara tiruan yang disebut dengan namanya di kalimat biasa, misalnya "coba suara budi",
// "ganti budi dong", atau "ceramahin dia pake budi".

const sampleSpeech = "Halo, ini contoh suaraku. Gimana, sudah pas belum?"

// voiceSwitchWord dijawab AI bila penanya ternyata meminta ucapan terakhir dibawakan suara lain.
const voiceSwitchWord = "GANTISUARA"

var (
	reAskAbout = regexp.MustCompile(`(?i)^(?:siapa|kenapa|knp|mengapa|apa|apakah|mana|gimana|bagaimana|kapan|berapa)\b|\?\s*$`)
	reTalkOf   = regexp.MustCompile(`(?i)\b(?:suka|benci|dengar|denger|mirip|kayak|kaya|seperti|punya|tau|tahu|hapus|tentang|soal|sama|dan|itu)$`)
	reGreet    = regexp.MustCompile(`(?i)\b(?:hai|halo|hei|hey)\b`)
)

func plainNick(s string) string { return myVoice{Name: s}.nick() }

// voiceNamesOf memetakan nama suara ke nomornya, beserta pola untuk mencarinya di kalimat.
func (b *bot) voiceNamesOf() (map[string]int, string) {
	voiceMu.Lock()
	list := loadVoices(b.dir)
	voiceMu.Unlock()
	by := map[string]int{}
	var pats []string
	for _, v := range list {
		n := v.nick()
		if n == "" || by[n] != 0 {
			continue
		}
		by[n] = v.N
		pats = append(pats, n)
		if f := strings.Fields(regexp.QuoteMeta(v.Name)); len(f) > 1 {
			pats = append(pats, strings.Join(f, `\s+`))
		}
	}
	sort.Slice(pats, func(i, j int) bool { return len(pats[i]) > len(pats[j]) })
	return by, strings.Join(pats, "|")
}

// spelled mengganti nama suara di kalimat menjadi nomornya. pick bernilai nomor suara yang disebut, 0 bila tidak ada.
func (b *bot) spelled(q string, bare bool) (out string, pick int) {
	by, names := b.voiceNamesOf()
	if names == "" {
		return q, 0
	}
	name := `(?:si\s+)?((?:vn\s*)?(?:` + names + `))\b`
	try := func(pattern, to string) bool {
		re := regexp.MustCompile(`(?i)` + pattern)
		m := re.FindStringSubmatchIndex(q)
		if m == nil {
			return false
		}
		pick = by[plainNick(q[m[2]:m[3]])]
		if pick == 0 {
			return false
		}
		out = q[:m[0]] + to + " vn" + strconv.Itoa(pick) + q[m[1]:]
		return true
	}
	if try(`\b(?:pake|pakai|pke|gunakan|versi)\s+(?:suara(?:nya)?\s+)?`+name, "pake suara") ||
		try(`\bsuara(?:nya)?\s+`+name, "suara") || bare && try(`\b`+name, "suara") {
		return out, pick
	}
	return q, 0
}

// namedVoice menerjemahkan nama suara bila kalimatnya memang meminta suara itu. Kalimat lain dibiarkan.
func (b *bot) namedVoice(q string) string {
	if out, n := b.spelled(q, false); n > 0 {
		with := strings.Contains(out, "pake suara vn")
		if !with && reAskAbout.MatchString(strings.TrimSpace(q)) {
			return q
		}
		if _, _, ok := switchVoice(out); ok {
			return out
		}
		if rest, _, _, ok := voiceAsk(out); ok && (with || !reTalkOf.MatchString(rest)) {
			return out
		}
		return q
	}
	// "coba budi" atau "budi dong" hanya berarti ganti suara bila tidak ada kata lain.
	if out, n := b.spelled(q, true); n > 0 && !reGreet.MatchString(q) && !reAskAbout.MatchString(strings.TrimSpace(q)) {
		if _, _, ok := switchVoice(out); ok {
			return out
		}
	}
	return q
}

// voiceChoices adalah petunjuk untuk AI tentang suara yang bisa dipilih.
func (b *bot) voiceChoices(r *request) string {
	list := []string{"cewek", "cowok"}
	if b.member(r.info) {
		by, _ := b.voiceNamesOf()
		var own []string
		for n := range by {
			own = append(own, n)
		}
		sort.Strings(own)
		list = append(list, own...)
	}
	return " Bila ia meminta ucapan itu dibawakan suara orang lain, jawab hanya dengan kata " + voiceSwitchWord +
		" diikuti nama suaranya. Suara yang ada, " + strings.Join(list, ", ") + ". Bila yang diminta tidak ada di situ, tetap tulis nama yang ia sebut."
}

// switchTo menjalankan jawaban AI yang meminta ganti suara. ok bernilai false bila jawabannya bukan itu.
func (b *bot) switchTo(ctx context.Context, r *request, s speech, answer string) (bool, error) {
	a := strings.TrimLeft(answer, " *\"'\n")
	if len(a) < len(voiceSwitchWord) || !strings.EqualFold(a[:len(voiceSwitchWord)], voiceSwitchWord) {
		return false, nil
	}
	name := strings.Trim(strings.SplitN(a[len(voiceSwitchWord):], "\n", 2)[0], " .,!?*\"':")
	by, _ := b.voiceNamesOf()
	low := strings.ToLower(name)
	switch {
	case by[plainNick(name)] > 0:
		s.Own = by[plainNick(name)]
	case strings.HasPrefix(low, "cowo") || strings.HasPrefix(low, "pria") || strings.HasPrefix(low, "laki"):
		s.Own, s.Male = 0, true
	case strings.HasPrefix(low, "cewe") || strings.HasPrefix(low, "wanita") || strings.HasPrefix(low, "perempuan"):
		s.Own, s.Male = 0, false
	default:
		return true, b.reply(ctx, r, "Suara itu belum ada. Lihat pilihannya di !menu ya.")
	}
	return true, b.respeak(ctx, r, s)
}
