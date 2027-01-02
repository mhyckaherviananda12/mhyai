package engine

import (
	"regexp"
	"strings"
)

// Mengenali jenis berkas yang diminta, yaitu PDF, Word, atau keduanya. Kata word yang menjadi bahan tulisan, misalnya
// "makalah tentang microsoft word", tidak dianggap meminta berkas Word.

const (
	asPDF  = "pdf"
	asWord = "word"
	asBoth = "pdf dan word"
)

const (
	wordName  = `(?:(?:ms\.?|microsoft)\s+)?\.?(?:word|docx?)`
	kindGlue  = `(?:(?:itu|ini|aja|saja|yang|tadi|file|filenya|berkas|berkasnya|dokumen|dokumennya|format|bentuk|versi|di|ke|dalam|jadi|juga|pdf|pdfnya|dan|sama)\s+){0,4}`
	kindFirm  = `(?:dalam|bentuk|format(?:nya)?|versi(?:nya)?|jadi(?:kan|in)?|berupa)`
	kindLoose = `(?:file(?:nya)?|berkas(?:nya)?|dokumen(?:nya)?|ke|convert(?:in|kan)?|konver(?:t|si)(?:in|kan)?|ekspor|export|simpan|kirim(?:in|kan)?|minta|mau|sama|dan|plus|atau|juga|kasih|pakai|pake|buat(?:in|kan)?|bikin(?:in|kan)?)`
)

var (
	reWordName  = regexp.MustCompile(`(?i)(?:^|[\s(,+&/])(` + wordName + `)(?:-?nya)?\b`)
	rePDFName   = regexp.MustCompile(`(?i)\bpdf(?:-?nya)?\b`)
	reFirmCue   = regexp.MustCompile(`(?i)\b` + kindFirm + `\s+` + kindGlue + `$`)
	reLooseCue  = regexp.MustCompile(`(?i)(?:^|\b)` + kindLoose + `\s+` + kindGlue + `$`)
	reKindTopic = regexp.MustCompile(`(?i)\b(?:tentang|mengenai|perihal|berjudul|judul(?:nya)?|materi|soal|cara|belajar|tutorial)\b[^,.;\n]*$`)
	reKindTail  = regexp.MustCompile(`(?i)^\s*(?:(?:ya+|yah|dong|donk|deh|aja|saja|kak|min|bang|bro|please|pls)\b\s*)*(?:[.,!?;\n)]|$)`)
	reAppWord   = regexp.MustCompile(`(?i)\b(?:microsoft|ms|aplikasi|program|software|office|fitur|rumus|belajar|pakai|pake|menggunakan|memakai|dengan|di)\s*$`)
	reNotKind   = regexp.MustCompile(`(?i)\b(?:jangan|bukan|tanpa|selain|ga\s?usah|gak\s?usah|nggak usah|tidak usah)\s+(?:yang\s+|pakai\s+|pake\s+|jadi\s+|dalam\s+|bentuk\s+|format\s+)*(?:pdf|` + wordName + `)(?:nya)?\b`)
	reBothKinds = regexp.MustCompile(`(?i)\b(?:pdf|` + wordName + `)(?:nya)?\s*(?:dan juga|dan|sama|plus|juga|serta|[+&,/])\s*(?:juga\s+|versi\s+|file\s+|format\s+|yang\s+)*(pdf|` + wordName + `)(?:nya)?\b`)
	reKindAim   = regexp.MustCompile(`(?i)\b(?:` + kindFirm + `|ke)\s+(?:(?:itu|ini|aja|saja|file|berkas|dokumen|format|bentuk|versi)\s+){0,3}(pdf|` + wordName + `)(?:nya)?\b`)
	reIsPDF     = regexp.MustCompile(`(?i)pdf`)

	reItsFile  = regexp.MustCompile(`(?i)\b(?:(?:pdf|word|docx?|file|berkas|dokumen)-?nya|versi|tadi|dokumen|berkas|file)\b`)
	reOnlyKind = regexp.MustCompile(`(?i)\b(?:pdf|` + wordName + `)(?:-?nya)?\b|` +
		`\b(?:tolong(?:in)?|coba(?:in)?|dong|donk|deh|ya+|yah|kak|min|bang|bro|gan|aku|saya|gue|gw|ku|mau|minta|pengen|pingin|ingin|bisa|boleh|ga|gak|nggak|kah|` +
		`jadi(?:kan|in)?|ubah(?:in|kan)?|ganti(?:in)?|buat(?:in|kan)?|bikin(?:in|kan)?|kirim(?:in|kan)?|kasih|salin|ke|dalam|bentuk|format(?:nya)?|versi(?:nya)?|convert(?:in|kan)?|konver(?:t|si)(?:in|kan)?|export|ekspor|` +
		`yang|tadi|barusan|itu|ini|aja|saja|lagi|ulang|juga|dan|sama|plus|di|pakai|pake|ada|mana|sekalian|please|pls|plis|oke|ok|hai|halo|mhyai|untuk|buatku|satu|` +
		`(?:file|berkas|dokumen|surat|makalah|proposal|laporan|artikel|tugas|esai|modul|rpp|lkpd|notulen|cv)(?:nya)?)\b`)
	reNoise = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

func wantsWord(ask string) bool {
	for _, loc := range reWordName.FindAllStringSubmatchIndex(ask, -1) {
		before, after, name := ask[:loc[2]], ask[loc[1]:], strings.ToLower(ask[loc[2]:loc[3]])
		if reFirmCue.MatchString(before) {
			return true
		}
		tail := reKindTail.MatchString(after)
		app := reAppWord.MatchString(before) || strings.HasPrefix(name, "m")
		if reKindTopic.MatchString(before) {
			if tail && !app {
				return true
			}
			continue
		}
		if strings.TrimSpace(before) == "" || reLooseCue.MatchString(before) || tail && !reAppWord.MatchString(before) {
			return true
		}
	}
	return false
}

// fileKind mengembalikan jenis berkas yang disebut, atau kosong bila tidak disebut.
func fileKind(ask string) string {
	ask = orders(ask)
	s := reNotKind.ReplaceAllString(ask, " ")
	pdf, word := rePDFName.MatchString(s), wantsWord(s)
	if pdf && reWordName.MatchString(s) {
		if m := reBothKinds.FindStringSubmatch(s); m != nil {
			first := reIsPDF.MatchString(m[0][:3])
			if first != reIsPDF.MatchString(m[1]) {
				return asBoth
			}
		}
		if all := reKindAim.FindAllStringSubmatch(s, -1); len(all) > 0 {
			word = !reIsPDF.MatchString(all[len(all)-1][1])
		}
		pdf = !word
	}
	switch {
	case word:
		return asWord
	case pdf:
		return asPDF
	}
	return ""
}

// onlyKind bernilai benar bila pesannya cuma meminta jenis berkas, misalnya "jadikan word dong".
func onlyKind(ask string) bool {
	return len(ask) < 120 && fileKind(ask) != "" && strings.TrimSpace(reNoise.ReplaceAllString(reOnlyKind.ReplaceAllString(ask, " "), " ")) == ""
}

func kindName(kind string) string {
	switch kind {
	case asWord:
		return "Word"
	case asBoth:
		return "PDF dan Word"
	}
	return "PDF"
}
