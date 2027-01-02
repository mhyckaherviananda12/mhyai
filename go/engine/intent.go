package engine

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Permintaan memakai kalimat biasa lewat !ai atau MhyAi, misalnya "buat stiker ini",
// diteruskan ke perintah yang sesuai. Hanya kalimat yang jelas berupa permintaan yang
// dialihkan. Selebihnya tetap dijawab AI.

func words(list string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)^(?:` + list + `)(?:[\s,.!?]+|$)`)
}

var (
	reFiller = words(`tolong(?:in)?|coba(?:in)?|dong|donk|deh|ya+|yah|bisa(?:kah)?|boleh|minta|mohon|please|pls|plis|hai|halo|hei|hey|kak|bang|min|bro|aku|saya|gue|gua|gw|ku|kamu|lu|lo|mau|pengen|pingin|ingin`)
	reMake   = words(`buat(?:in|kan)?|bikin(?:in|kan)?|jadiin|jadikan|ubah(?:in)?|kirim(?:in|kan)?|kasih`)
	reObject = words(`dong|donk|deh|ya+|aku|saya|gue|gw|ku|ini|itu|ni|nih|tu|sebuah|satu|jadi|ke|menjadi|sebagai|foto(?:nya)?|video(?:nya)?|gambar(?:nya)?|yang`)

	reSticker     = words(`stiker(?:in|kan|nya|ku)?|sticker(?:nya|ku)?|setiker(?:nya)?`)
	reStickerWord = regexp.MustCompile(`(?i)\b(?:s?e?tiker|sticker)(?:in|kan|nya|ku)?\b`)
	reRound       = regexp.MustCompile(`(?i)\b(?:bulat|bundar|lingkaran)\b`)
	reMoving      = regexp.MustCompile(`(?i)\b(?:gerak|bergerak|gif)\b`)
	reNoBg        = regexp.MustCompile(`(?i)\b(?:(?:tanpa|hapus|hilangkan|hilangin|buang)\s+(?:background|latar(?:\s+belakang)?|bg)(?:nya)?|no\s?bg)\b`)
	reCaption     = regexp.MustCompile(`(?i)\b(?:tulisan(?:nya)?|teks(?:nya)?|text|bertuliskan)\b\s*(.*)$`)

	reVoiceFirst = words(`vn(?:in|kan|nya)?`)
	reVoice      = words(`voice\s+note|voicenote|voice|pesan\s+suara|suara(?:in|kan)?`)
	reGender     = words(`cewe|cewek|wanita|perempuan|cowo|cowok|pria|laki(?:-laki)?`)
	reVoiceSkip  = words(`note|nya|dong|donk|deh|ya+|kan|gitu|gini|bilang(?:in)?|ngomong(?:in)?|ucapkan|ucapin|katakan|baca(?:in|kan)?|yang|isinya|aku|ini|itu|pake|pakai|suara`)
	reQuestion   = words(`itu|adalah|apa(?:an)?|artinya|kepanjangan(?:nya)?`)

	reDraw      = words(`gambar(?:in|kan)|lukis(?:in|kan)`)
	rePicture   = words(`gambar|foto|ilustrasi|lukisan`)
	reEndsAsStk = regexp.MustCompile(`(?i)\s+(?:(?:jadi|jadiin|jadikan|bentuk|buat)\s+)?(?:stiker|sticker)(?:nya)?(?:\s+(?:dong|ya+|deh))*\s*[.!?]*$`)

	reErase    = words(`hapus(?:in|kan)?|hilang(?:in|kan)|buang`)
	reRemind   = words(`ingatkan|ingatin|ingetin|ingetkan`)
	reWeather  = words(`cek\s+cuaca|info\s+cuaca|cuaca\s+di`)
	reNow      = regexp.MustCompile(`(?i)\s*\b(?:hari ini|sekarang|saat ini|dong|ya+|gimana|bagaimana)\b[\s?.!]*$`)
	reQR       = words(`qr\s*code|qrcode|qr|barcode`)
	reSummary  = words(`rangkum(?:in|kan)?|ringkas(?:in|kan)?`)
	reAsPhoto  = regexp.MustCompile(`(?i)\b(?:jadi|jadiin|jadikan|ke|ubah)\b.*\b(?:foto|gambar)\b|\b(?:foto|gambar)(?:in|kan)\b`)
	reSearch   = words(`cari(?:in|kan)?\s+(?:di\s+)?(?:internet|google|web)|googling(?:in)?`)
	reWrite    = words(`buat(?:in|kan)?|bikin(?:in|kan)?|susun(?:in|kan)?`)
	reDocument = words(`(?:surat|dokumen|makalah|proposal|laporan|artikel|tugas|esai|essay|karya tulis|kliping|modul|rpp|lkpd|notulen|cv|daftar riwayat hidup|berkas|file|pdf|word|docx?)(?:nya)?`)
	reAsPDF    = regexp.MustCompile(`(?i)\b(?:(?:jadi|jadikan|jadiin|dalam bentuk|bentuk|format|berupa)\s+)?(?:file\s+)?pdf\b`)
	reToWord   = regexp.MustCompile(`(?i)\b(?:ubah(?:in)?|convert|konversi|pindah(?:in|kan)|salin|ketik(?:in|kan)?|export|ekspor)\b.*\b(?:ke|jadi)\s+(?:file\s+|format\s+)?` + wordName + `\b`)
	reToPDF    = regexp.MustCompile(`(?i)\b(?:jadi|jadikan|jadiin|dalam bentuk|bentuk|format)\s+(?:(?:itu|ini|aja|saja|ke|file|berkas)\s+){0,3}(?:pdf|` + wordName + `)(?:nya)?\b`)
	reHowTo    = regexp.MustCompile(`(?i)\b(?:cara|gimana|bagaimana|apakah|kenapa|mengapa)\b`)
	reNoObject = regexp.MustCompile(`(?i)^(?:(?:dong|donk|deh|ya+|ini|itu|ni|nih|aja|yang|lucu|bagus)[\s,.!?]*)*$`)
)

// take memotong satu kata di depan s bila cocok dengan re.
func take(s *string, re *regexp.Regexp) (string, bool) {
	m := re.FindString(*s)
	if m == "" {
		return "", false
	}
	*s = (*s)[len(m):]
	return strings.ToLower(strings.TrimRight(m, " \t\r\n,.!?")), true
}

func skip(s *string, re *regexp.Regexp) {
	for {
		if _, ok := take(s, re); !ok {
			return
		}
	}
}

// intent membaca permintaan bebas. ok bernilai false bila kalimatnya sebaiknya dijawab AI.
func intent(q string, m media, now time.Time) (cmd, args string, ok bool) {
	s := strings.TrimSpace(q)
	skip(&s, reFiller)
	if s == "" {
		return "", "", false
	}
	picture := m.image != nil || m.video != nil || m.sticker != nil
	if wantsReshape(s, m) {
		return "ubah", s, true
	}
	if m.empty() && isTask(q) {
		return "berkas", strings.TrimSpace(q), true
	}

	if asksFile(s) && fromMaterial(s, m) {
		return "berkas", s, true
	}
	if _, yes := take(&s, reRemind); yes {
		skip(&s, reFiller)
		if _, text, good := parseReminder(s, now); good && text != "" {
			return "ingatkan", s, true
		}
		return "", "", false
	}
	if _, yes := take(&s, reWeather); yes {
		for reNow.MatchString(s) {
			s = reNow.ReplaceAllString(s, "")
		}
		place := strings.Trim(strings.TrimPrefix(strings.TrimSpace(s), "di "), " ?.!")
		if place == "" || len(strings.Fields(place)) > 4 {
			return "", "", false
		}
		return "cuaca", place, true
	}
	if _, yes := take(&s, reSummary); yes {
		if m.doc == nil {
			return "", "", false
		}
		skip(&s, reObject)
		return "rangkum", s, true
	}
	if _, yes := take(&s, reErase); yes {
		if picture && reNoBg.MatchString("hapus "+strings.TrimPrefix(s, "in ")) {
			return "nobg", "", true
		}
		return "", "", false
	}
	if _, yes := take(&s, reDraw); yes {
		return drawing(s, picture)
	}

	// Dengan lampiran, permintaannya tentang lampiran itu, jadi dibiarkan ke AI.
	if kind, ok := documentRequest(s); ok && fromMaterial(s, m) {
		return "berkas", kind, true
	}
	if _, _, _, yes := lookAsk(q); yes && m.empty() {
		return "cari", strings.TrimSpace(q), true
	}
	if _, yes := take(&s, reSearch); yes {
		skip(&s, reFiller)
		if s == "" {
			return "", "", false
		}
		return "cari", s, true
	}

	_, asked := take(&s, reMake)
	if asked {
		skip(&s, reFiller)
	}

	// Pesan suara
	_, voice := take(&s, reVoiceFirst)
	named := voice
	if !voice && asked {
		_, voice = take(&s, reVoice)
	}
	if voice {
		gender := ""
		for {
			if g, yes := take(&s, reGender); yes {
				gender = "cewe"
				if strings.HasPrefix(g, "cowo") || strings.HasPrefix(g, "pria") || strings.HasPrefix(g, "laki") {
					gender = "cowo"
				}
				continue
			}
			if _, yes := take(&s, reVoiceSkip); !yes {
				break
			}
		}
		if named && !asked && gender == "" && reQuestion.MatchString(s) {
			return "", "", false // "vn itu apa"
		}
		return "vn", strings.TrimSpace(gender + " " + s), true
	}

	// Stiker
	before := s
	skip(&s, reObject)
	if word, yes := take(&s, reSticker); yes {
		// Tanpa kata kerja, hanya "stiker ini" atau "stikerin" yang dianggap permintaan.
		if !asked && !strings.HasSuffix(word, "in") && !strings.HasSuffix(word, "kan") && !(picture && reNoObject.MatchString(s)) {
			return "", "", false
		}
		return stickerKind(s, picture)
	}
	if asked && picture && reStickerWord.MatchString(s) {
		return stickerKind("", picture)
	}

	if asked && m.sticker != nil && reAsPhoto.MatchString(q) {
		return "foto", "", true
	}
	if asked {
		s = before
		skip(&s, words(`dong|donk|deh|ya+|aku|saya|gue|gw|ku|sebuah|satu`))
		if _, yes := take(&s, rePicture); yes {
			return drawing(s, picture)
		}
		if _, yes := take(&s, reQR); yes {
			skip(&s, words(`dari|untuk|buat|isinya|isi|ini|itu|nya|dong|ya+`))
			return "qr", s, true
		}
	}
	return "", "", false
}

var reWork = words(`kerjakan|kerjain|jawab(?:in|kan)?|ketik(?:in|kan)?|salin|tulis(?:in|kan)?|selesaikan|soal`)

// fromMaterial menentukan apakah lampirannya bahan untuk dokumen baru. Foto yang cuma minta dijadikan
// PDF bukan bahan tulisan, jadi dibiarkan.
func fromMaterial(s string, m media) bool {
	if m.sticker != nil {
		return false
	}
	if m.image == nil || fileKind(s) == asWord {
		return true
	}
	rest := s
	if _, yes := take(&rest, reWork); yes {
		return true
	}
	if _, yes := take(&rest, reWrite); !yes {
		return false
	}
	word, _ := take(&rest, reDocument)
	switch strings.TrimSuffix(word, "nya") {
	case "", "pdf", "file", "berkas", "dokumen":
		return false
	}
	return true
}

// documentRequest mengenali permintaan membuat berkas, misalnya "buatkan surat izin".
func documentRequest(s string) (string, bool) {
	whole := s
	if asksFile(whole) {
		return whole, true
	}
	if _, yes := take(&s, reWrite); !yes {
		// "jadikan itu pdf" atau "kerjakan soal ini dalam bentuk pdf"
		if (reToPDF.MatchString(whole) || reToWord.MatchString(whole)) && !reHowTo.MatchString(whole) {
			return whole, true
		}
		return "", false
	}
	skip(&s, words(`dong|donk|deh|ya+|aku|saya|gue|gw|ku|sebuah|satu|contoh`))
	if _, yes := take(&s, words(`stiker|sticker|gambar|foto|vn|voice|suara|qr|barcode`)); yes {
		return "", false
	}
	rest := s
	if k := fileKind(s); k == asWord || k == asBoth {
		// Jenisnya tetap dibawa supaya hasilnya Word.
		skip(&rest, reDocument)
		return s, strings.TrimSpace(rest) != "" && !strings.HasPrefix(strings.ToLower(rest), "dari ")
	}
	if word, yes := take(&rest, reDocument); yes {
		if word == "pdf" || word == "file" || word == "berkas" || word == "dokumen" {
			s = strings.TrimSpace(rest)
		}
		s = strings.TrimSpace(s)
		return s, s != "" && !strings.HasPrefix(strings.ToLower(s), "dari ")
	}
	if reAsPDF.MatchString(s) {
		s = strings.TrimSpace(strings.Join(strings.Fields(reAsPDF.ReplaceAllString(s, " ")), " "))
		return s, s != ""
	}
	return "", false
}

func drawing(s string, attached bool) (string, string, bool) {
	cmd := "gambar"
	if loc := reEndsAsStk.FindStringIndex(s); loc != nil {
		cmd, s = "sgambar", s[:loc[0]]
	}
	skip(&s, words(`dong|donk|deh|ya+|aku|saya|gue|gw|ku|tentang|berupa`))
	s = strings.TrimSpace(s)
	// Dengan lampiran, yang diminta mengolah gambar itu, bukan menggambar baru.
	if attached || s == "" || reNoObject.MatchString(s) {
		return "", "", false
	}
	return cmd, s, true
}

func stickerKind(rest string, picture bool) (string, string, bool) {
	caption := ""
	if m := reCaption.FindStringSubmatch(rest); m != nil {
		caption = strings.TrimSpace(m[1])
	}
	switch {
	case reNoBg.MatchString(rest):
		return "nobg", "", true
	case reRound.MatchString(rest):
		return "bulat", "", true
	case reMoving.MatchString(rest):
		return "sgif", "", true
	case picture:
		return "s", caption, true
	case caption != "":
		return "teks", caption, true
	case reNoObject.MatchString(rest):
		return "s", "", true // akan diminta mengirim fotonya
	}
	skip(&rest, words(`dong|donk|deh|ya+|gambar|foto|tentang|berupa|dari`))
	if rest == "" {
		return "s", "", true
	}
	return "sgambar", rest, true
}

const voiceNames = `cewek?|wanita|perempuan|cowok?|pria|laki(?:-laki)?`

var (
	// "pake suara vn1", "pakai vn cowo", di mana saja dalam kalimat
	reVoiceWith = regexp.MustCompile(`(?i)[\s,]*\b(?:pake|pakai|pke|dengan|dgn|gunakan|lewat|via)\s+(?:(?:suara|vn|voice note|pesan suara)(?:nya)?\s*)+(?:(\d{1,2})|(` + voiceNames + `))\b`)
	// "suara vn1" atau "vn cowo" di akhir kalimat
	reVoiceEnd = regexp.MustCompile(`(?i)[\s,]+(?:(?:suara|vn)\s*)+(?:(\d{1,2})|(` + voiceNames + `))(?:\s+(?:dong|donk|deh|ya+|aja|saja))*[\s.!?]*$`)
	// "pake vn" di akhir kalimat, tanpa menyebut suara siapa
	reVoiceAny = regexp.MustCompile(`(?i)[\s,]+(?:pake|pakai|pke|dengan|dgn|lewat|via)\s+(?:vn|voice note|pesan suara|suara)(?:nya)?(?:\s+(?:dong|donk|deh|ya+|aja|saja))*[\s.!?]*$`)
)

// voiceAsk memisahkan pilihan suara dari permintaan ke AI, misalnya "ceramahin dia pake suara vn1".
// own bernilai 0 bila yang diminta suara cewek atau cowok biasa.
func voiceAsk(q string) (rest string, own int, male, ok bool) {
	for _, re := range []*regexp.Regexp{reVoiceWith, reVoiceEnd, reVoiceAny} {
		m := re.FindStringSubmatchIndex(q)
		if m == nil {
			continue
		}
		rest = strings.TrimSpace(strings.TrimSpace(q[:m[0]]) + " " + strings.TrimSpace(q[m[1]:]))
		if rest == "" {
			return "", 0, false, false
		}
		if len(m) > 2 && m[2] >= 0 {
			own, _ = strconv.Atoi(q[m[2]:m[3]])
		}
		if len(m) > 4 && m[4] >= 0 {
			g := strings.ToLower(q[m[4]:m[5]])
			male = strings.HasPrefix(g, "cowo") || g == "pria" || strings.HasPrefix(g, "laki")
		}
		return rest, own, male, true
	}
	return "", 0, false, false
}
