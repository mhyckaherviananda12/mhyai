package engine

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Nada bicara untuk suara tiruan. Teksnya diberi penanda seperti [marah] atau [lembut] oleh AI, lalu mesin suara di HP
// yang menjalankannya. Penanda tidak pernah ikut dikirim sebagai tulisan.

var moodNames = map[string]string{
	"biasa": "biasa", "netral": "biasa", "datar": "biasa", "serius": "biasa", "tegas": "marah",
	"marah": "marah", "kesal": "marah", "kesel": "marah", "galak": "marah", "emosi": "marah", "teriak": "marah",
	"senang": "senang", "seneng": "senang", "ceria": "senang", "semangat": "senang", "gembira": "senang", "bahagia": "senang", "bangga": "senang", "lucu": "senang",
	"kaget": "kaget", "terkejut": "kaget", "heran": "kaget", "panik": "kaget",
	"sedih": "sedih", "kecewa": "sedih", "nangis": "sedih", "menangis": "sedih", "lelah": "sedih", "capek": "sedih", "lesu": "sedih",
	"lembut": "lembut", "sayang": "lembut", "tenang": "lembut", "pelan": "lembut", "bisik": "lembut", "berbisik": "lembut", "romantis": "lembut",
}

var (
	reMoodTag   = regexp.MustCompile(`\[\s*([\p{L} ]{1,24}?)\s*\]`)
	reLaughWord = regexp.MustCompile(`(?i)\b(?:a?(?:ha){2,}h?|(?:he){2,}h?|(?:hi){2,}h?|(?:xi){2,}|w(?:kw)+k?|(?:wk){2,}w?|lol)\b`)
	reSighWord  = regexp.MustCompile(`(?i)\b(?:hu+f+t*h?|hhh+)\b`)
	reLeadMark  = regexp.MustCompile(`(^|\])\s*[,.!?]+`)
	reDots      = regexp.MustCompile(`…+|\.{2,}`)

	reAngry  = regexp.MustCompile(`(?i)\b(?:woi|woy|marah|kesel|kesal|bandel|berisik|kurang ajar|dibilangin|jangan pernah|awas|minggir|diem|diam)\b`)
	reHappy  = regexp.MustCompile(`(?i)\b(?:selamat|asik|asyik|hore|yes|keren|mantap|mantul|semangat|ayo|yuk|seneng|senang|bangga)\b`)
	reShock  = regexp.MustCompile(`(?i)\b(?:hah|astaga|ya ampun|kaget|buset|anjir|gila|seriusan|masa sih)\b`)
	reSad    = regexp.MustCompile(`(?i)\b(?:sedih|kangen|kecewa|kehilangan|nangis|turut berduka|berduka|menyesal|nyesel|capek|cape|lelah)\b`)
	reGentle = regexp.MustCompile(`(?i)\b(?:sayang|maaf|maafin|sabar|tenang|istirahat|met tidur|selamat tidur|selamat malam|semoga|makasih|terima kasih|jaga kesehatan)\b`)
	reLine   = regexp.MustCompile(`(?:\.\.\.|[^.!?])+[.!?]*`)
)

const moodGuide = " Suara ini bisa berubah nada, jadi naskahnya diberi penanda dalam kurung siku. Tulis penanda di depan kalimat setiap kali emosinya berubah, pilih dari " +
	"[biasa], [marah], [senang], [kaget], [sedih], [lembut]. "

const moodCompose = moodGuide + "Jangan menulis tawa atau helaan napas seperti haha, wkwk, atau huft. Emosinya boleh berubah di tengah supaya terasa hidup. " +
	"Contoh bentuknya, [marah] Kamu tuh ya, udah dibilangin berkali kali, masih aja diulangin! [lembut] Ya udah... lain kali jangan gitu lagi ya."

const moodRead = moodGuide + "Pilih emosi dari isi teksnya, jangan dilebih lebihkan."

// tidyMood merapikan penanda. Penanda yang tidak dikenal dibuang. Tulisan tawa dan keluhan seperti wkwk atau huft
// ikut dibuang, karena mesin suaranya hanya bisa mengejanya sebagai kata.
func tidyMood(s string) string {
	clean := reSighWord.ReplaceAllString(reLaughWord.ReplaceAllString(s, " "), " ")
	if len(plainWords(untag(clean))) > 0 {
		s = clean
	}
	last := "biasa" // awalnya memang biasa, jadi tidak perlu ditulis
	s = reMoodTag.ReplaceAllStringFunc(s, func(m string) string {
		name := moodNames[strings.Join(strings.Fields(strings.ToLower(strings.Trim(m, "[]"))), " ")]
		if name == "" || name == last {
			return " "
		}
		last = name
		return " [" + name + "] "
	})
	s = strings.Join(strings.Fields(reDots.ReplaceAllString(s, "... ")), " ")
	return strings.TrimSpace(reLeadMark.ReplaceAllString(closeMarks.Replace(s), "$1"))
}

// closeMarks merapatkan tanda baca yang tertinggal sesudah ada kata yang dibuang.
var closeMarks = strings.NewReplacer(" ,", ",", " .", ".", " !", "!", " ?", "?")

func hasMood(s string) bool { return reMoodTag.MatchString(s) }

// untag mengembalikan ucapannya sebagai tulisan biasa.
func untag(s string) string {
	return strings.TrimSpace(closeMarks.Replace(strings.Join(strings.Fields(reMoodTag.ReplaceAllString(s, " ")), " ")))
}

// guessMood memberi penanda dari kata dan tanda bacanya, dipakai saat AI tidak menuliskannya.
func guessMood(s string) string {
	if s = tidyMood(s); hasMood(s) {
		return s
	}
	return tidyMood(reLine.ReplaceAllStringFunc(s, func(line string) string {
		words, loud, name := untag(line), strings.Contains(line, "!"), "biasa"
		switch {
		case words == "":
			return line
		case loud && reAngry.MatchString(words):
			name = "marah"
		case reShock.MatchString(words) && (loud || strings.Contains(line, "?")):
			name = "kaget"
		case reSad.MatchString(words) && !loud:
			name = "sedih"
		case reGentle.MatchString(words) && !loud:
			name = "lembut"
		case loud || reHappy.MatchString(words):
			name = "senang"
		}
		return " [" + name + "] " + strings.TrimSpace(line)
	}))
}

// joiners adalah kata sambung yang biasanya didahului jeda saat orang bicara.
var joiners = map[string]bool{"tapi": true, "tetapi": true, "karena": true, "soalnya": true, "makanya": true, "padahal": true, "sedangkan": true,
	"meskipun": true, "walaupun": true, "supaya": true, "biar": true, "kalau": true, "kalo": true, "sebelum": true, "setelah": true, "sambil": true, "habis": true}

// breathe memberi koma di kalimat panjang yang ditulis tanpa jeda, supaya tidak dibacakan dalam satu tarikan napas.
func breathe(s string) string {
	words := strings.Fields(s)
	run := 0
	for i, w := range words {
		if strings.HasPrefix(w, "[") {
			run = 0
			continue
		}
		left := 0
		for _, next := range words[i:] {
			left++
			if strings.HasPrefix(next, "[") || strings.ContainsAny(next[len(next)-1:], ",.!?") {
				break
			}
		}
		if run >= 5 && left >= 3 && joiners[strings.ToLower(w)] {
			words[i-1] += ","
			run = 0
		}
		run++
		if strings.ContainsAny(w[len(w)-1:], ",.!?") {
			run = 0
		}
	}
	return strings.Join(words, " ")
}

// Contoh nada tambahan milik tiap suara, disimpan sebagai ciri suara. Rekamannya sendiri tidak disimpan.

func extraFile(dir string, n int, kind string) string {
	return filepath.Join(dir, "suara-"+strconv.Itoa(n)+"-"+kind+".bin")
}

var extraKinds = []string{"marah", "senang", "sedih", "lembut"}

func extrasOf(dir string, n int) []string {
	var out []string
	for _, k := range extraKinds {
		if st, err := os.Stat(extraFile(dir, n, k)); err == nil && st.Size() > 0 {
			out = append(out, k)
		}
	}
	return out
}

// AddVoiceSample menambah contoh nada dari satu rekaman WAV 24 kHz mono.
func AddVoiceSample(dir string, n int, kind string, sample []byte, host Host) error {
	ok := false
	for _, k := range extraKinds {
		ok = ok || k == kind
	}
	if !ok {
		return userError("Nada itu belum ada.")
	}
	if _, found := findVoice(dir, n); !found {
		return errNoVoice
	}
	if wavSeconds(sample) < 4 {
		return userError("Rekamannya kurang dari 4 detik.")
	}
	data, err := host.VoicePrint(sample)
	if err != nil {
		return hostError(err)
	}
	voiceMu.Lock()
	defer voiceMu.Unlock()
	if err := os.WriteFile(extraFile(dir, n, kind), data, 0o600); err != nil {
		logs.add("Contoh nada gagal disimpan, " + err.Error())
		return userError("Contohnya gagal disimpan di HP.")
	}
	return nil
}

// RemoveVoiceSample menghapus satu contoh nada.
func RemoveVoiceSample(dir string, n int, kind string) {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	for _, k := range extraKinds {
		if k == kind || kind == "" {
			_ = os.Remove(extraFile(dir, n, k))
		}
	}
}

// packVoice menggabungkan ciri suara dan contoh nadanya, bentuknya sama dengan VoiceBox di Android.
func packVoice(dir string, n int, tone []byte) []byte {
	extras := extrasOf(dir, n)
	if len(extras) == 0 {
		return tone
	}
	var b bytes.Buffer
	b.WriteString("MHYS")
	put := func(name string, data []byte) {
		b.WriteByte(byte(len(name)))
		b.WriteString(name)
		_ = binary.Write(&b, binary.LittleEndian, uint32(len(data)))
		b.Write(data)
	}
	put("", tone)
	for _, k := range extras {
		if data, err := os.ReadFile(extraFile(dir, n, k)); err == nil {
			put(k, data)
		}
	}
	return b.Bytes()
}

// dropSounds menghapus rekaman ketawa dan napas dari versi 1.0.63, yang sudah tidak dipakai lagi.
func dropSounds(dir string) {
	for _, kind := range []string{"ketawa", "napas"} {
		old, _ := filepath.Glob(filepath.Join(dir, "suara-*-"+kind+".bin"))
		for _, f := range old {
			_ = os.Remove(f)
		}
	}
}
