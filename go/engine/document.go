package engine

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"unicode"

	"github.com/go-pdf/fpdf"
)

// Membuat berkas PDF dari permintaan seperti "buatkan surat izin".

const writerPrompt = "Kamu menyusun dokumen siap cetak dalam bahasa Indonesia yang baik, kecuali diminta bahasa lain. " +
	"Tulis hanya isi dokumennya, tanpa sapaan atau penjelasan di luar dokumen. Baris pertama adalah judul diawali #. " +
	"Subjudul diawali ##. Butir diawali tanda hubung. Jangan memakai tabel. Nama, nomor, alamat, atau tanggal yang tidak " +
	"disebutkan jangan dikarang, tulis dalam kurung siku misalnya [Nama Lengkap]."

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
		return b.reply(ctx, r, "Tulis dokumen yang diminta, contoh  !berkas surat izin tidak masuk kuliah")
	}
	now := b.now().In(b.loc)
	text, err := chatAI(ctx, writerPrompt+" Hari ini "+dateID(now)+".", nil, "Buatkan "+ask)
	if err != nil {
		return err
	}
	data, pages, title, err := writePDF(text)
	if err != nil {
		return err
	}
	if err := b.sendPDF(ctx, r, data, pages, fileName(title)); err != nil {
		return err
	}
	key := r.key()
	b.remember(key, r.info.PushName, "Buatkan berkas, "+ask, "(sudah dikirim sebagai PDF)\n"+clip(text, 1500))
	if strings.Contains(text, "[") {
		return b.reply(ctx, r, "Bagian dalam kurung siku belum kuketahui. Sebutkan datanya kalau mau kubuatkan ulang.")
	}
	return nil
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
	for _, raw := range strings.Split(clip(text, 30000), "\n") {
		s := strings.TrimRight(printable(raw), " \t\r")
		t := strings.TrimSpace(s)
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
	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, 0, "", err
	}
	return out.Bytes(), pdf.PageCount(), title, nil
}
