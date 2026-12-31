package engine

import (
	"context"
	"regexp"
	"strings"
	"unicode"
)

// Jawaban yang panjang tidak enak dibaca di chat, jadi dikirim sebagai dokumen. Tugas yang panjang langsung dikerjakan
// oleh penyusun dokumen, dan jawaban chat yang ternyata panjang dijadikan dokumen tanpa memanggil AI lagi.

const (
	asChat    = "teks"
	longRunes = 1500
	longLines = 35

	// fileWord dijawab AI bila penanya sebenarnya meminta berkas.
	fileWord   = "BUATBERKAS"
	filePrompt = " Lewat jawaban ini kamu tidak bisa membuat atau mengirim berkas. Bila pesan terakhir penanya meminta hasilnya berupa berkas PDF atau Word, " +
		"atau menagih berkas yang belum kamu kirim, jawab hanya dengan satu kata " + fileWord + ", nanti berkasnya dibuatkan. Jangan pernah bilang berkasnya sedang dibuat atau akan dikirim."
	longPrompt = " Bila jawabannya memang panjang, misalnya tugas, soal bernomor, pembuktian, laporan, atau penjelasan rinci, tulis selengkapnya dengan Markdown, " +
		"yaitu # judul singkat di baris pertama, ## subjudul, **tebal**, daftar, dan tabel, karena jawaban panjang otomatis dikirim sebagai dokumen."
	mathPrompt = " Rumus ditulis LaTeX di antara tanda dolar, misalnya $x^2$, bukan garis bawah atau bintang, nanti otomatis menjadi simbol. Kode program dan matriks angka ditulis di antara tiga tanda petik balik."
)

var (
	reTask = regexp.MustCompile(`(?i)\b(?:tugas|soal|deliverable|kerjakan|jawablah|buktikan|hitung(?:lah)?|tentukan(?:lah)?|konstruksikan|rancang(?:lah)?|analisis(?:lah)?|uraikan(?:lah)?|jelaskan(?:lah)?|` +
		`buatlah|susunlah|sebutkan(?:lah)?|bandingkan(?:lah)?|ketentuan|instruksi|kriteria|wajib|studi kasus|pertanyaan|prove|compute|calculate|solve|assignment|task|design|explain|derive|requirements?|question)\b`)
	reNumbered = regexp.MustCompile(`(?m)^\s*(?:\(?\d{1,2}[.)]|[a-hA-H][.)]|(?:bagian|soal|part|nomor|no\.?)\s*\d+)`)
	reBrief    = regexp.MustCompile(`(?i)\b(?:singkat(?:nya|in|kan)?|ringkas(?:in|kan|nya)?|rangkum(?:in|kan)?|intinya|simpulkan|simpulin|artinya|maksud(?:nya)?|translate|terjemah(?:in|kan)?|tl;?dr)\b`)
	reInChat   = regexp.MustCompile(`(?i)\b(?:di\s?chat|di\s?sini\s+(?:aja|saja)|teks\s+(?:aja|saja)|chat\s+(?:aja|saja)|(?:jangan|ga\s?usah|gak\s?usah|nggak\s+usah|tidak\s+usah|tanpa)\s+(?:pake\s+|pakai\s+|jadi\s+|dalam\s+|di\s?jadiin\s+|dijadikan\s+|kirim\s+|bikin\s+|buat\s+)?(?:pdf|word|file|berkas|dokumen))\b`)
	reTableRow = regexp.MustCompile(`(?m)^\s*\|?\s*:?-{3,}:?\s*\|`)

	reFileVerb = regexp.MustCompile(`(?i)\b(?:tulis|ketik|salin|taruh|taro|masuk|simpan|jawab|kerja|selesai|bahas|jelas|uraikan|buktikan|hitung|terjemah|rangkum|ringkas|susun|rapi|cetak|print|bikin|buat|jadi|ubah|convert|konversi|pindah|export|ekspor|balas|kasih|sajikan)(?:in|kan|kan|i|lah|an)?\b`)
	reFileInto = regexp.MustCompile(`(?i)\b(?:dalam|ke|di|jadi(?:in|kan)?|bentuk|format|berupa|versi|sebagai|pake|pakai|via|lewat)\s+(?:(?:bentuk|format|file|berkas|dokumen|versi|sebuah|satu)\s+){0,3}(?:pdf|` + wordName + `)\b(?:\s+(ini|itu|tadi|tersebut|yang))?`)
	reFileSelf = regexp.MustCompile(`(?i)\b(?:pdf|word)-?(?:in|kan)\b`)
	reFileName = regexp.MustCompile(`(?i)\b(?:pdf|word|docx?|file|berkas|dokumen)(?:-?nya)?\b`)
	reHollow   = regexp.MustCompile(`(?i)\b(?:pdf|word|docx|dokumen|berkas|file)(?:nya)?\b[^\n]{0,160}\b(?:sedang|akan|segera|sudah|telah)\b[^\n]{0,60}\b(?:di|ku|mem|meng|men)?(?:buat|kirim|proses|siap|susun)\w*|` +
		`\b(?:sedang|akan|segera|sudah|telah)\b[^\n]{0,40}\b(?:di|ku|mem|meng|men)?(?:buat|kirim|proses|siap|susun)\w*\b[^\n]{0,60}\b(?:pdf|word|docx|dokumen|berkas|file)\b`)
)

// orders mengembalikan bagian pesan yang berisi permintaannya. Pada pesan panjang itu baris pertama dan terakhir,
// supaya kata di tengah naskahnya, misalnya "tanpa spasi", tidak dikira permintaan tata letak.
func orders(q string) string {
	q = strings.TrimSpace(q)
	if len([]rune(q)) <= 400 {
		return q
	}
	lines := strings.Split(q, "\n")
	first, last := clip(strings.TrimSpace(lines[0]), 300), ""
	if len(lines) > 1 {
		if last = strings.TrimSpace(lines[len(lines)-1]); len([]rune(last)) > 200 {
			last = ""
		}
	}
	return strings.TrimSpace(first + "\n" + last)
}

// asksFile mengenali permintaan yang hasilnya berupa berkas, misalnya "tulis ini dalam pdf".
func asksFile(q string) bool {
	for _, line := range strings.Split(orders(q), "\n") {
		if reHowTo.MatchString(line) || strings.HasSuffix(strings.TrimSpace(line), "?") || reNotKind.MatchString(line) {
			continue
		}
		if reFileSelf.MatchString(line) {
			return true
		}
		// "jelasin di pdf ini" membicarakan berkas yang sudah ada.
		if m := reFileInto.FindStringSubmatch(line); m != nil && m[1] == "" && reFileVerb.MatchString(line) {
			return true
		}
	}
	return false
}

// isTask mengenali tugas atau kumpulan soal yang jawabannya pasti panjang.
func isTask(q string) bool {
	if len([]rune(q)) < 350 || reInChat.MatchString(q) || reBrief.MatchString(orders(q)) || cfg().LongAnswer == asChat {
		return false
	}
	cues := len(reTask.FindAllString(q, -1))
	return cues >= 3 || cues >= 1 && len(reNumbered.FindAllString(q, -1)) >= 2
}

// longKind menentukan jenis berkas untuk jawaban ini, atau kosong bila cukup di chat.
func longKind(ask, a string) string {
	kind := cfg().LongAnswer
	if kind == asChat || reInChat.MatchString(ask) || mostlyCode(a) {
		return ""
	}
	if kind != asWord {
		kind = asPDF
	}
	n := len([]rune(a))
	if n > longRunes || strings.Count(strings.TrimSpace(a), "\n") > longLines {
		return kind
	}
	if n > 600 && (reTableRow.MatchString(a) || strings.Count(a, "$$") >= 6 || strings.Count(a, `\begin{`) >= 2) {
		return kind
	}
	return ""
}

// mostlyCode berarti jawabannya kode program, yang lebih berguna bila bisa disalin dari chat.
func mostlyCode(a string) bool {
	code := 0
	for _, m := range reAnyFence.FindAllString(a, -1) {
		code += len(m)
	}
	return code*10 > len(a)*6
}

var (
	reChatBold  = regexp.MustCompile(`(^|[\s(])\*([^\s*](?:[^*\n]*[^\s*])?)\*([\s.,;:)!?]|$)`)
	reBoldLine  = regexp.MustCompile(`(?m)^\s*\*{1,2}([^*\n]{2,80})\*{1,2}:?\s*$`)
	reTaskWord  = regexp.MustCompile(`(?i)^(?:tugas|soal|task|assignment|pertanyaan)\b[\s\d.:)-]*`)
	reAnyHeader = regexp.MustCompile(`(?m)^#\s+\S`)
)

// asDocument merapikan jawaban chat menjadi isi dokumen.
func asDocument(a, ask string) string {
	a = strings.TrimSpace(a)
	a = besideCode(a, func(s string) string {
		s = reBoldLine.ReplaceAllString(s, "\n## $1\n")
		if !strings.Contains(s, "**") { // format WhatsApp memakai satu bintang untuk tebal
			for range 2 {
				s = reChatBold.ReplaceAllString(s, "$1**$2**$3")
			}
		}
		return s
	})
	if !reAnyHeader.MatchString(a) {
		a = "# " + titleFor(ask) + "\n\n" + a
	}
	return a
}

// titleFor membuat judul dari baris pertama permintaannya.
func titleFor(ask string) string {
	s := strings.TrimSpace(strings.SplitN(strings.TrimSpace(ask), "\n", 2)[0])
	skip(&s, reFiller)
	s = strings.TrimSpace(reTaskWord.ReplaceAllString(s, ""))
	if take(&s, words(`jelas(?:in|kan)?|terangin|terangkan|bahas|uraikan|kerjakan|kerjain|jawab|buktikan|tulis(?:kan|in)?|buat(?:kan|in)?|apa\s+itu|apa|tentang|soal`)); s == "" {
		return "Jawaban"
	}
	s = strings.Trim(mathWords(s), " .,:;?!*_#\"")
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
		if i := strings.LastIndex(s, " "); i > 30 {
			s = s[:i]
		}
	}
	if r := []rune(s); len(r) > 2 {
		return string(unicode.ToUpper(r[0])) + string(r[1:])
	}
	return "Jawaban"
}

// finish mengirim jawaban sebagai chat, atau sebagai dokumen bila panjang.
func (b *bot) finish(ctx context.Context, r *request, question, a, sources string) error {
	if kind := longKind(orders(r.args), a); kind != "" {
		text := asDocument(a, r.args)
		if sources != "" {
			text += "\n\n## Sumber\n\n" + strings.TrimSpace(sources[strings.Index(sources, "\n")+1:])
		}
		r.kind, r.art = kind, b.newArt(r.key())
		r.doing("tulis")
		if err := b.deliver(ctx, r, orders(question), text); err == nil {
			return nil
		} else {
			logs.add("Jawaban panjang gagal dijadikan berkas, " + err.Error())
		}
	}
	b.remember(r.key(), r.info.PushName, question, a)
	return b.reply(ctx, r, strings.TrimSpace(waText(a)+"\n\n"+sources))
}

// owesFile menilai apakah AI menyerahkan atau hanya menjanjikan berkas yang diminta.
func owesFile(ask, a string) bool {
	if strings.Contains(strings.ToUpper(clip(a, 60)), fileWord) {
		return true
	}
	return len([]rune(a)) < 600 && reFileName.MatchString(orders(ask)) && !reHowTo.MatchString(orders(ask)) && reHollow.MatchString(a)
}

// makeFile membuat berkas yang diminta lewat obrolan.
func (b *bot) makeFile(ctx context.Context, r *request, ask string) error {
	logs.add("Obrolan dialihkan ke pembuat dokumen")
	again := *r
	again.cmd, again.args = "berkas", ask
	return b.makeDocument(ctx, &again)
}
