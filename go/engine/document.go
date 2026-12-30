package engine

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Membuat berkas PDF dari permintaan seperti "buatkan surat izin".

const writerPrompt = "Kamu penyusun dokumen profesional. Hasil tulisanmu langsung dijadikan PDF siap cetak, jadi isinya harus lengkap dan tata letaknya rapi. " +
	"Jenisnya bebas, misalnya tugas, makalah, surat, proposal, laporan, CV, notulen, modul, atau daftar. Ikuti permintaan penanya soal isi, bahasa, " +
	"panjang, susunan, dan tata letak. Bila tidak disebutkan, pakai bahasa Indonesia yang baik dan susunan yang lazim untuk jenis itu, " +
	"dan tulis isinya lengkap, bukan kerangka. Tulis hanya dokumennya, tanpa sapaan atau penjelasan di luar dokumen dan tanpa emoji.\n\n" +
	"Awali dengan pilihan tata letak di antara dua garis ---, satu pilihan per baris berbentuk nama: nilai. Tulis hanya yang perlu, sisanya otomatis. Pilihannya\n" +
	"gaya: resmi (surat, makalah, tugas kuliah, laporan), modern (proposal acara, brosur, CV, panduan, jadwal), atau minimalis (catatan, ringkasan)\n" +
	"kertas: A4, A5, F4, Letter, atau Legal\narah: tegak atau mendatar (mendatar untuk tabel yang berkolom banyak)\nmargin: kiri atas kanan bawah dalam cm, misalnya 4 4 3 3\n" +
	"huruf: Times New Roman, Arial, atau Calibri\nukuran: angka\nspasi: 1, 1.15, 1.5, atau 2\nrata: kiri atau kiri kanan\nalinea: menjorok (makalah)\nkolom: 1, 2, atau 3\n" +
	"warna: biru, navy, merah, maroon, hijau, ungu, oranye, toska, coklat, abu, atau hitam (untuk gaya modern)\n" +
	"nomor halaman: tidak, bawah tengah, bawah kanan, atau atas kanan\nbentuk nomor: polos, halaman, atau total\nnomor awal: romawi (makalah bersampul dan berbab)\n" +
	"kepala: tulisan kecil di atas tiap halaman\nkaki: tulisan kecil di bawah tiap halaman\ndaftar isi: ya\n\n" +
	"Sesudahnya isi dokumen dengan aturan ini\n" +
	"# untuk judul dokumen di baris pertama. # berikutnya untuk bab, misalnya # BAB I lalu # PENDAHULUAN. ## dan ### untuk subjudul.\n" +
	"**tebal**, *miring*, <u>garis bawah</u>, butir dengan tanda hubung, daftar bernomor 1. dengan anak menjorok tiga spasi, - [ ] untuk centang, > untuk kutipan.\n" +
	"Tabel memakai garis tegak Markdown. Baris pemisah :---: membuat kolom rata tengah dan ---: rata kanan untuk uang.\n" +
	"Data seperti Nama: isi ditulis berurutan satu baris satu data, nanti titik duanya disejajarkan.\n" +
	"\\halaman untuk pindah halaman.\n" +
	"Blok khusus dibuka ::: dan ditutup ::: di baris sendiri. :::sampul berisi baris sampul tanpa judul, kelompoknya dipisah baris kosong, kelompok pertama di bawah judul " +
	"dan kelompok terakhir di kaki sampul. :::tengah dan :::kanan untuk perataan, misalnya tempat dan tanggal surat. :::kotak untuk catatan penting. " +
	":::ttd untuk tanda tangan, kolom kiri dan kanan dipisah garis tegak dan satu baris kosong menjadi ruang tanda tangan.\n\n" +
	"Sampul dan daftar isi hanya dipakai bila diminta atau bila dokumennya memang panjang dan berbab seperti makalah. Surat, daftar, dan dokumen satu dua halaman tidak memakainya. " +
	"Pakai tabel, kotak, dan subjudul seperlunya supaya enak dibaca, jangan berlebihan.\n\n" +
	"Data pribadi yang tidak disebutkan seperti nama, nomor, alamat, atau tanggal jangan dikarang, " +
	"tulis dalam kurung siku misalnya [Nama Lengkap]. Bagian identitas seperti nama, NIM, kelas, atau dosen " +
	"hanya ditulis bila diminta atau bila jenisnya memang memerlukannya seperti surat dan sampul. Jangan mengarang sumber atau daftar pustaka."

const revisePrompt = "\n\nKali ini penanya meminta perubahan pada dokumen yang sudah ada. Terapkan permintaannya, lalu tulis ulang dokumennya " +
	"secara lengkap dari pilihan tata letak dan judul sampai akhir. Bagian dan tata letak yang tidak diminta berubah dipertahankan apa adanya. Bagian yang diminta dihapus " +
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
	r.doing("tulis")
	text, err := compose(ctx, writerPrompt+revisePrompt+" Hari ini "+dateID(b.now().In(b.loc))+".", nil,
		"Dokumen yang ada\n\n"+doc+"\n\n---\n\nPermintaan perubahan, "+ask)
	if err != nil {
		return err
	}
	// Pilihan tata letak yang lama dipasang lagi bila AI lupa menulisnya.
	old, _ := splitLayout(doc)
	now, body := splitLayout(text)
	if len(now) == 0 {
		text = joinLayout(old, body)
	}
	return b.deliver(ctx, r, ask, obey(text, ask))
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

func (b *bot) makeDocument(ctx context.Context, r *request) error {
	ask, wish := r.args, r.args
	m := r.source()
	if r.quoteText != "" && r.quoteText != r.args {
		ask = strings.TrimSpace(ask + "\n\nBahan dari pesan yang dibalas, \"" + clip(r.quoteText, 6000) + "\"")
	}
	if ask == "" && m.doc == nil && m.image == nil && m.audio == nil {
		return b.reply(ctx, r, "Tulis dokumen yang diminta, contoh\n!berkas makalah energi surya, spasi 1,5, pakai daftar isi\n!berkas proposal lomba gaya modern warna biru")
	}
	if doc, _, _ := b.lastDocument(r.key()); doc != "" && m.empty() && reAgain.MatchString(r.args) {
		return b.revise(ctx, r, doc, r.args)
	}
	if doc, title, _ := b.lastDocument(r.key()); doc != "" && r.own.empty() && m.doc != nil && m.doc.GetFileName() == fileName(title) {
		return b.revise(ctx, r, doc, r.args)
	}
	system := writerPrompt + " Hari ini " + dateID(b.now().In(b.loc)) + "."
	if ask == "" {
		ask = "Rapikan isi lampiran ini menjadi dokumen yang rapi."
	}
	var parts []part
	switch {
	case m.doc != nil:
		p, name, err := b.docPart(ctx, r, m)
		if err != nil {
			return err
		}
		parts = []part{p, {text: "Buatkan dokumen sesuai permintaan ini dengan bahan dari berkas " + name + ". " + ask}}
	case m.image != nil:
		data, err := b.download(ctx, m.image, m.image.GetFileLength())
		if err != nil {
			return err
		}
		parts = []part{{mime: m.image.GetMimetype(), data: data}, {text: "Buatkan dokumen sesuai permintaan ini dengan bahan dari gambar. " + ask}}
	}
	if m.audio != nil && parts == nil {
		r.doing("dengar")
		data, err := b.download(ctx, m.audio, m.audio.GetFileLength())
		if err != nil {
			return err
		}
		said, err := transcribe(ctx, data)
		if err != nil {
			return err
		}
		ask += "\n\nIsi pesan suaranya, \"" + said + "\""
		if wish == "" {
			wish = said
		}
	}
	near := b.around(r, r.args)
	r.doing("tulis")
	var text string
	var err error
	if parts != nil {
		text, err = gemini(ctx, geminiVision, system, b.lately(r.key()), parts)
	} else {
		text, err = compose(ctx, system, b.lately(r.key()), "Buatkan dokumen sesuai permintaan ini. "+ask+near)
	}
	if err != nil {
		return err
	}
	return b.deliver(ctx, r, "Buatkan berkas, "+ask, obey(text, wish))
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
