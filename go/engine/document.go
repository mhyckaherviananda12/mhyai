package engine

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/go-pdf/fpdf"
)

// Membuat berkas PDF dari permintaan seperti "buatkan surat izin".

const writerPrompt = "Kamu menyusun dokumen siap cetak untuk dijadikan PDF, seperti asisten AI yang diminta membuat dokumen. " +
	"Jenisnya bebas, misalnya tugas, makalah, surat, proposal, laporan, atau daftar. Ikuti permintaan penanya soal isi, bahasa, " +
	"panjang, dan susunannya. Bila tidak disebutkan, pakai bahasa Indonesia yang baik dan susunan yang lazim untuk jenis itu, " +
	"dan tulis isinya lengkap, bukan kerangka. Tulis hanya isi dokumennya, tanpa sapaan atau penjelasan di luar dokumen dan tanpa emoji. " +
	"Baris pertama adalah judul diawali #. Subjudul diawali ##. Butir diawali tanda hubung. Tabel bila perlu ditulis dengan " +
	"garis tegak seperti Markdown. Data pribadi yang tidak disebutkan seperti nama, nomor, alamat, atau tanggal jangan dikarang, " +
	"tulis dalam kurung siku misalnya [Nama Lengkap]. Bagian identitas seperti nama, NIM, kelas, atau dosen " +
	"hanya ditulis bila diminta atau bila jenisnya memang memerlukannya seperti surat. Jangan mengarang sumber atau daftar pustaka."

const revisePrompt = " Kali ini penanya meminta perubahan pada dokumen yang sudah ada. Terapkan permintaannya, lalu tulis ulang dokumennya " +
	"secara lengkap dari judul sampai akhir. Bagian yang tidak diminta berubah dipertahankan apa adanya. Bagian yang diminta dihapus " +
	"dihilangkan seluruhnya, termasuk judul bagiannya dan tulisan dalam kurung siku."

// docTTL adalah lamanya dokumen terakhir masih bisa diubah lewat obrolan.
const docTTL = 6 * time.Hour

// reviseWord dijawab AI bila pesan penanya ternyata meminta dokumen terakhir diubah.
const reviseWord = "REVISI"

const oldDocMark = "(sudah dikirim sebagai PDF)"

var (
	reRevise = words(`hapus(?:in|kan)?|hilang(?:in|kan)|buang(?:in)?|ganti(?:in|kan)?|ubah(?:in)?|rubah(?:in)?|tambah(?:in|kan|i)?|perbaiki|benerin|betulkan|betulin|` +
		`revisi(?:in)?|edit(?:in)?|perpanjang|panjangin|perpendek|pendekin|singkatin|rapikan|rapiin|isi(?:in|kan)?|lengkapi(?:n)?|kurangi(?:n)?`)
	reRedo   = words(`(?:buat|bikin|tulis|susun)(?:in|kan)?\s+ulang`)
	reAgain  = regexp.MustCompile(`(?i)\b(?:ulang|ulangi|revisi|yang tadi)\b`)
	reResend = regexp.MustCompile(`(?i)^(?:tolong\s+|coba\s+)?kirim(?:in|kan)?\s+(?:(?:ulang|lagi|file|filenya|pdf|pdfnya|berkasnya|dokumennya|dong|ya)[\s.!]*)+$`)
)

// lastDocument mengembalikan dokumen terakhir di obrolan ini. fresh berarti dokumen itu balasan paling akhir.
func (b *bot) lastDocument(key string) (doc, title string, fresh bool) {
	b.memMu.Lock()
	m := b.loadMemory(key)
	b.memMu.Unlock()
	if m.Doc == "" || b.now().Sub(time.Unix(m.DocAt, 0)) > docTTL {
		return "", "", false
	}
	return m.Doc, m.DocTitle, len(m.Turns) == m.DocTurns
}

// revise mengubah dokumen terakhir lalu mengirimnya lagi sebagai PDF.
func (b *bot) revise(ctx context.Context, r *request, doc, ask string) error {
	if reResend.MatchString(ask) {
		return b.deliver(ctx, r, ask, doc)
	}
	text, err := compose(ctx, writerPrompt+revisePrompt+" Hari ini "+dateID(b.now().In(b.loc))+".", nil,
		"Dokumen yang ada\n\n"+doc+"\n\n---\n\nPermintaan perubahan, "+ask)
	if err != nil {
		return err
	}
	return b.deliver(ctx, r, ask, text)
}

// deliver mengirim dokumen sebagai PDF dan mengingat isinya secara utuh.
func (b *bot) deliver(ctx context.Context, r *request, ask, text string) error {
	data, pages, title, err := writePDF(text)
	if err != nil {
		return err
	}
	if err := b.sendPDF(ctx, r, data, pages, fileName(title)); err != nil {
		return err
	}
	key := r.key()
	b.remember(key, r.info.PushName, ask, "Dokumen \""+title+"\" sudah kukirim sebagai PDF.")
	b.memMu.Lock()
	m := b.loadMemory(key)
	m.Doc, m.DocTitle, m.DocAt, m.DocTurns = clip(text, 60000), title, b.now().Unix(), len(m.Turns)
	b.saveMemory(key, m)
	b.memMu.Unlock()
	if reBlank.MatchString(text) {
		return b.reply(ctx, r, "Bagian dalam kurung siku belum kuketahui. Sebutkan datanya, atau minta dihapus, nanti PDF-nya kukirim lagi.")
	}
	return nil
}

var reBlank = regexp.MustCompile(`\[\p{Lu}[^\]\n]{1,60}\]`)

// compose menulis isi dokumen. Gemini didahulukan karena sanggup menulis lebih panjang,
// lalu Groq bila Gemini gagal atau kuncinya kosong.
func compose(ctx context.Context, system string, past []turn, ask string) (string, error) {
	if cfg().GeminiKey != "" {
		text, err := gemini(ctx, geminiVision, system, past, []part{{text: ask}})
		if err == nil || cfg().GroqKey == "" {
			return text, err
		}
		logs.add("Dokumen ditulis Groq karena Gemini gagal, " + err.Error())
	}
	return chatAI(ctx, system, past, ask)
}

// lately mengambil obrolan terakhir secara utuh, supaya "jadikan itu pdf" tahu isinya.
func (b *bot) lately(key string) []turn {
	b.memMu.Lock()
	m := b.loadMemory(key)
	b.memMu.Unlock()
	list := m.Turns
	if len(list) > 6 {
		list = list[len(list)-6:]
	}
	var out []turn
	for _, t := range list {
		out = append(out, turn{t.R, clip(t.T, 2000)})
	}
	return out
}

var (
	reBullet = regexp.MustCompile(`^\s*(?:[-*•]\s+)`)
	reMarks  = strings.NewReplacer("**", "", "__", "", "`", "", "\u2014", "-", "\u2013", "-", "\u2192", "->", "\u2264", "<=", "\u2265", ">=", "\u202f", " ", "\u00a0", " ", "\u2011", "-")
)

func (b *bot) makeDocument(ctx context.Context, r *request) error {
	ask := r.args
	if r.quoteText != "" {
		ask = strings.TrimSpace(ask + "\n\nBahan dari pesan yang dibalas, \"" + clip(r.quoteText, 6000) + "\"")
	}
	if ask == "" {
		return b.reply(ctx, r, "Tulis dokumen yang diminta, contoh  !berkas makalah tentang energi surya")
	}
	if doc, _, _ := b.lastDocument(r.key()); doc != "" && reAgain.MatchString(r.args) {
		return b.revise(ctx, r, doc, r.args)
	}
	now := b.now().In(b.loc)
	text, err := compose(ctx, writerPrompt+" Hari ini "+dateID(now)+".", b.lately(r.key()), "Buatkan dokumen sesuai permintaan ini. "+ask)
	if err != nil {
		return err
	}
	return b.deliver(ctx, r, "Buatkan berkas, "+ask, text)
}

// makeLetter menjalankan !surat, yaitu !berkas yang permintaannya selalu surat.
func (b *bot) makeLetter(ctx context.Context, r *request) error {
	if r.args != "" && !strings.HasPrefix(strings.ToLower(r.args), "surat") {
		r.args = "surat " + r.args
	}
	return b.makeDocument(ctx, r)
}

func fileName(title string) string {
	s := strings.Map(func(c rune) rune {
		if unicode.IsLetter(c) || unicode.IsDigit(c) || c == ' ' || c == '-' {
			return c
		}
		return ' '
	}, title)
	s = strings.TrimSpace(clip(strings.Join(strings.Fields(s), " "), 60))
	if s == "" {
		s = "Dokumen MhyAi"
	}
	return s + ".pdf"
}

// printable membuang karakter yang tidak dikenal huruf bawaan PDF, misalnya emoji.
func printable(s string) string {
	return strings.Map(func(c rune) rune {
		if c < 0x100 || strings.ContainsRune("\u2018\u2019\u201a\u201c\u201d\u201e\u2022\u2026\u20ac\u2122", c) {
			return c
		}
		return -1
	}, reMarks.Replace(s))
}

func writePDF(text string) ([]byte, int, string, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	pdf.SetMargins(25, 22, 25)
	pdf.SetAutoPageBreak(true, 22)
	pdf.AddPage()
	title := ""
	const line = 6.0
	var rows [][]string
	flush := func() {
		drawTable(pdf, tr, rows)
		rows = nil
	}
	for _, raw := range strings.Split(clip(text, 60000), "\n") {
		s := strings.TrimRight(printable(raw), " \t\r")
		t := strings.TrimSpace(s)
		if strings.HasPrefix(t, "|") {
			if strings.Trim(t, "|-: ") != "" {
				cells := strings.Split(strings.Trim(t, "|"), "|")
				for i := range cells {
					cells[i] = strings.TrimSpace(cells[i])
				}
				rows = append(rows, cells)
			}
			continue
		}
		flush()
		switch {
		case t == "":
			pdf.Ln(line / 2)
		case strings.Trim(t, "-=_* ") == "":
			pdf.Ln(line / 2)
		case strings.HasPrefix(t, "#"):
			head := strings.TrimSpace(strings.TrimLeft(t, "#"))
			if title == "" {
				title = head
				pdf.SetFont("Times", "B", 14)
				pdf.MultiCell(0, 7, tr(head), "", "C", false)
				pdf.Ln(3)
			} else {
				pdf.Ln(2)
				pdf.SetFont("Times", "B", 12)
				pdf.MultiCell(0, line, tr(head), "", "L", false)
			}
		case reBullet.MatchString(s):
			pdf.SetFont("Times", "", 12)
			pdf.CellFormat(6, line, tr("•"), "", 0, "L", false, 0, "")
			pdf.MultiCell(0, line, tr(reBullet.ReplaceAllString(s, "")), "", "L", false)
		default:
			pdf.SetFont("Times", "", 12)
			align := "L"
			if len([]rune(t)) > 100 {
				align = "J"
			}
			pdf.MultiCell(0, line, tr(t), "", align, false)
		}
		if title == "" && t != "" {
			title = strings.Trim(t, "* ")
		}
	}
	flush()
	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, 0, "", err
	}
	return out.Bytes(), pdf.PageCount(), title, nil
}

// drawTable menggambar tabel bergaris. Lebar kolom mengikuti panjang isinya.
func drawTable(pdf *fpdf.Fpdf, tr func(string) string, rows [][]string) {
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return
	}
	cols = min(cols, 8)
	const usable, line = 160.0, 5.0
	weight := make([]float64, cols)
	total := 0.0
	for i := range weight {
		weight[i] = 4
		for _, r := range rows {
			if i < len(r) {
				weight[i] = max(weight[i], float64(min(len([]rune(r[i])), 40))+2)
			}
		}
		total += weight[i]
	}
	pdf.Ln(2)
	for n, r := range rows {
		style := ""
		if n == 0 {
			style = "B"
		}
		pdf.SetFont("Times", style, 11)
		cells := make([]string, cols)
		height := 1
		for i := range cells {
			if i < len(r) {
				cells[i] = tr(r[i])
			}
			height = max(height, len(pdf.SplitLines([]byte(cells[i]), usable*weight[i]/total)))
		}
		h := float64(min(height, 40)) * line
		_, page := pdf.GetPageSize()
		if pdf.GetY()+h > page-22 {
			pdf.AddPage()
		}
		x, y := 25.0, pdf.GetY()
		for i, c := range cells {
			w := usable * weight[i] / total
			pdf.Rect(x, y, w, h, "D")
			pdf.SetXY(x, y)
			pdf.MultiCell(w, line, c, "", "L", false)
			x += w
		}
		pdf.SetXY(25, y+h)
	}
	pdf.Ln(3)
}
