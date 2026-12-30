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

// Ekspresi untuk suara tiruan. Teksnya diberi penanda seperti [marah] atau [ketawa] oleh AI, lalu mesin suara di HP
// yang menjalankannya. Penanda tidak pernah ikut dikirim sebagai tulisan.

var moodNames = map[string]string{
	"biasa": "biasa", "netral": "biasa", "datar": "biasa", "serius": "biasa", "tegas": "marah",
	"marah": "marah", "kesal": "marah", "kesel": "marah", "galak": "marah", "emosi": "marah", "teriak": "marah",
	"senang": "senang", "seneng": "senang", "ceria": "senang", "semangat": "senang", "gembira": "senang", "bahagia": "senang", "bangga": "senang", "lucu": "senang",
	"kaget": "kaget", "terkejut": "kaget", "heran": "kaget", "panik": "kaget",
	"sedih": "sedih", "kecewa": "sedih", "nangis": "sedih", "menangis": "sedih", "lelah": "sedih", "capek": "sedih", "lesu": "sedih",
	"lembut": "lembut", "sayang": "lembut", "tenang": "lembut", "pelan": "lembut", "bisik": "lembut", "berbisik": "lembut", "romantis": "lembut",
	"ketawa": "ketawa", "tertawa": "ketawa", "tawa": "ketawa", "terkekeh": "ketawa", "cekikikan": "ketawa",
	"napas": "napas", "nafas": "napas", "hela napas": "napas", "hela nafas": "napas", "menghela napas": "napas", "menghela nafas": "napas", "desah": "napas",
	"terkesiap": "terkesiap", "tersentak": "terkesiap",
}

// moodSounds adalah penanda yang menjadi bunyi, beserta batasnya dalam satu pesan suara.
var moodSounds = map[string]int{"ketawa": 2, "napas": 2, "terkesiap": 1}

var (
	reMoodTag   = regexp.MustCompile(`\[\s*([\p{L} ]{1,24}?)\s*\]`)
	reLaughWord = regexp.MustCompile(`(?i)\b(?:a?(?:ha){2,}h?|(?:he){2,}h?|(?:hi){2,}h?|(?:xi){2,}|w(?:kw)+k?|(?:wk){2,}w?|lol|ngakak)\b`)
	reSighWord  = regexp.MustCompile(`(?i)\b(?:hu+f+t*h?|hhh+)\b`)
	reSighLead  = regexp.MustCompile(`(?i)\b(?:hade+h|haduh)\b`)
	reTagEdge   = regexp.MustCompile(`\s*([,.!?]+)\s*(\[(?:ketawa|napas|terkesiap)\])\s*([,.!?]*)\s*`)

	reAngry  = regexp.MustCompile(`(?i)\b(?:woi|woy|marah|kesel|kesal|bandel|berisik|kurang ajar|dibilangin|jangan pernah|awas|minggir|diem|diam)\b`)
	reHappy  = regexp.MustCompile(`(?i)\b(?:selamat|asik|asyik|hore|yes|keren|mantap|mantul|semangat|ayo|yuk|seneng|senang|bangga)\b`)
	reShock  = regexp.MustCompile(`(?i)\b(?:hah|astaga|ya ampun|kaget|buset|anjir|gila|seriusan|masa sih)\b`)
	reSad    = regexp.MustCompile(`(?i)\b(?:sedih|kangen|kecewa|kehilangan|nangis|turut berduka|berduka|menyesal|nyesel|capek|cape|lelah)\b`)
	reGentle = regexp.MustCompile(`(?i)\b(?:sayang|maaf|maafin|sabar|tenang|istirahat|met tidur|selamat tidur|selamat malam|semoga|makasih|terima kasih|jaga kesehatan)\b`)
	reLine   = regexp.MustCompile(`[^.!?]+[.!?]*`)
)

const moodGuide = " Suara ini bisa berekspresi, jadi naskahnya diberi penanda dalam kurung siku. Tulis penanda emosi di depan kalimat setiap kali emosinya berubah, pilih dari " +
	"[biasa], [marah], [senang], [kaget], [sedih], [lembut]. Untuk bunyi, sisipkan [ketawa], [napas] saat menghela napas, atau [terkesiap] saat kaget sekali, paling banyak dua dalam satu pesan dan hanya bila memang wajar. "

const moodCompose = moodGuide + "Jangan menulis haha, wkwk, atau huft, pakai penandanya. Emosinya boleh berubah di tengah supaya terasa hidup. " +
	"Contoh bentuknya, [marah] Kamu tuh ya, udah dibilangin berkali kali! [napas] [lembut] Ya udah, lain kali jangan diulangi."

const moodRead = moodGuide + "Pilih emosi dari isi teksnya, jangan dilebih lebihkan. Bunyi hanya boleh menggantikan tulisan tawa atau keluhan yang memang ada di teksnya, seperti wkwk, haha, atau huft."

// tidyMood merapikan penanda. Penanda yang tidak dikenal dibuang, dan bunyi yang terlalu banyak dikurangi.
func tidyMood(s string) string {
	s = reLaughWord.ReplaceAllString(s, "[ketawa]")
	s = reSighWord.ReplaceAllString(s, "[napas]")
	left, last := map[string]int{}, "biasa" // awalnya memang biasa, jadi tidak perlu ditulis
	for k, n := range moodSounds {
		left[k] = n
	}
	s = reMoodTag.ReplaceAllStringFunc(s, func(m string) string {
		name := moodNames[strings.Join(strings.Fields(strings.ToLower(strings.Trim(m, "[]"))), " ")]
		if _, sound := moodSounds[name]; sound {
			if left[name]--; left[name] < 0 {
				return " "
			}
			return " [" + name + "] "
		}
		if name == "" || name == last {
			return " "
		}
		last = name
		return " [" + name + "] "
	})
	s = strings.NewReplacer("( ", "(", " )", ")").Replace(strings.Join(strings.Fields(s), " "))
	return strings.TrimSpace(reTagEdge.ReplaceAllString(s, "$1 $2 "))
}

func hasMood(s string) bool { return reMoodTag.MatchString(s) }

// untag mengembalikan ucapannya sebagai tulisan biasa.
func untag(s string) string {
	s = reMoodTag.ReplaceAllStringFunc(s, func(m string) string {
		if moodNames[strings.ToLower(strings.Trim(m, "[] "))] == "ketawa" {
			return " haha "
		}
		return " "
	})
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimSpace(strings.NewReplacer(" ,", ",", " .", ".", " !", "!", " ?", "?").Replace(s))
}

// guessMood memberi penanda dari kata dan tanda bacanya, dipakai saat AI tidak menuliskannya.
func guessMood(s string) string {
	s = reSighLead.ReplaceAllString(s, "[napas] $0")
	if s = tidyMood(s); regexp.MustCompile(`\[(?:biasa|marah|senang|kaget|sedih|lembut)\]`).MatchString(s) {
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

// Contoh ekspresi tambahan milik tiap suara. Emosi disimpan sebagai ciri suara, sedangkan ketawa dan helaan napas
// disimpan sebagai rekaman pendeknya karena bunyi itu dipakai utuh.

func extraFile(dir string, n int, kind string) string {
	return filepath.Join(dir, "suara-"+strconv.Itoa(n)+"-"+kind+".bin")
}

var extraKinds = []string{"marah", "senang", "sedih", "lembut", "ketawa", "napas"}

func extrasOf(dir string, n int) []string {
	var out []string
	for _, k := range extraKinds {
		if st, err := os.Stat(extraFile(dir, n, k)); err == nil && st.Size() > 0 {
			out = append(out, k)
		}
	}
	return out
}

// AddVoiceSample menambah contoh ekspresi dari satu rekaman WAV 24 kHz mono.
func AddVoiceSample(dir string, n int, kind string, sample []byte, host Host) error {
	ok := false
	for _, k := range extraKinds {
		ok = ok || k == kind
	}
	if !ok {
		return userError("Ekspresi itu belum ada.")
	}
	if _, found := findVoice(dir, n); !found {
		return errNoVoice
	}
	seconds, data := wavSeconds(sample), sample
	if _, sound := moodSounds[kind]; sound {
		if seconds < 0.3 {
			return userError("Rekamannya terlalu pendek.")
		}
		if seconds > 6 {
			return userError("Rekaman " + kind + " paling lama 6 detik. Potong dulu, sisakan bunyinya saja.")
		}
	} else {
		if seconds < 4 {
			return userError("Rekamannya kurang dari 4 detik.")
		}
		var err error
		if data, err = host.VoicePrint(sample); err != nil {
			return hostError(err)
		}
	}
	voiceMu.Lock()
	defer voiceMu.Unlock()
	if err := os.WriteFile(extraFile(dir, n, kind), data, 0o600); err != nil {
		logs.add("Contoh ekspresi gagal disimpan, " + err.Error())
		return userError("Contohnya gagal disimpan di HP.")
	}
	return nil
}

// RemoveVoiceSample menghapus satu contoh ekspresi.
func RemoveVoiceSample(dir string, n int, kind string) {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	for _, k := range extraKinds {
		if k == kind || kind == "" {
			_ = os.Remove(extraFile(dir, n, k))
		}
	}
}

// packVoice menggabungkan ciri suara dan contoh ekspresinya, bentuknya sama dengan VoiceBox di Android.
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
