package engine

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Membuat berkas PDF atau Word dari permintaan seperti "buatkan surat izin".

const writerPrompt = "Kamu penyusun dokumen profesional. Hasil tulisanmu langsung dijadikan berkas PDF atau Word siap cetak, jadi isinya harus lengkap dan tata letaknya rapi. " +
	"Jenisnya bebas, misalnya tugas, makalah, surat, proposal, laporan, CV, notulen, modul, atau daftar. Ikuti permintaan penanya soal isi, bahasa, " +
	"panjang, susunan, dan tata letak. Bila tidak disebutkan, pakai bahasa Indonesia yang baik dan susunan yang lazim untuk jenis itu, " +
	"dan tulis isinya lengkap, bukan kerangka. " +
	"Bila penanya sudah memberi naskahnya, misalnya tulis ini dalam pdf, pertahankan semua isi dan urutannya, cukup rapikan bentuknya, jangan dirangkum. " +
	"Bila permintaannya berupa tugas atau soal, kerjakan sampai selesai dan jawab setiap bagiannya secara lengkap, bukan mengulang soalnya, lalu periksa lagi hitungannya. " +
	"Bagian yang tidak bisa kamu pastikan kebenarannya dikatakan terus terang di dokumennya. Jangan mengarang angka, hasil perhitungan, atau bukti. " +
	"Tulis hanya dokumennya, tanpa sapaan atau penjelasan di luar dokumen dan tanpa emoji.\n\n" +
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
	":::ttd untuk tanda tangan, kolom kiri dan kanan dipisah garis tegak dan satu baris kosong menjadi ruang tanda tangan.\n" +
	"Rumus ditulis LaTeX, $...$ di dalam kalimat dan $$...$$ di baris sendiri dengan \\tag{1} bila perlu nomor. Rumus di bahan yang tanda dolarnya hilang dibetulkan. " +
	"Kode program, keluaran program, dan matriks angka yang panjang ditulis di antara tiga tanda petik balik di baris sendiri.\n" +
	"Gambar ditulis di baris sendiri berbentuk ![keterangan singkat](sumber), tepat sesudah paragraf yang membahasnya atau di tempat yang diminta. " +
	"Sumbernya foto 1 untuk foto kiriman penanya, cari diikuti dua sampai empat kata kunci bahasa Inggris untuk foto asli dari internet, misalnya cari siemens s7-300 plc, " +
	"atau buat diikuti deskripsi bahasa Inggris untuk ilustrasi buatan AI. Dua atau tiga gambar di satu baris akan berdampingan. Ukurannya bisa diatur dengan | kecil atau | besar di akhir sumber. " +
	"Benda, tempat, dan peristiwa nyata pakai cari, bukan buat. Keterangan ilustrasi buatan AI diakhiri kata (ilustrasi AI). Nomor gambar ditambahkan otomatis. " +
	"Logo lembaga ditulis ![Logo Universitas Negeri Yogyakarta](cari logo universitas negeri yogyakarta), dengan nama resmi lembaganya secara lengkap, bukan singkatan, dan selalu pakai cari, bukan buat. " +
	"Logo di sampul ditulis sebagai satu kelompok di dalam :::sampul. Sampul tugas kuliah atau sekolah yang lembaganya disebut selalu memakai logonya. " +
	"Selain logo itu, pakai cari dan buat hanya bila penanya meminta gambar, dan secukupnya.\n\n" +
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
	reResend = regexp.MustCompile(`(?i)^(?:tolong\s+|coba\s+)?kirim(?:in|kan)?\s+(?:(?:ulang|lagi|file|filenya|pdf|pdfnya|word|wordnya|berkasnya|dokumennya|dong|ya)[\s.!]*)+$`)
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

func (b *bot) lastArt(key string) string {
	b.memMu.Lock()
	defer b.memMu.Unlock()
	return b.loadMemory(key).DocArt
}

// ownDocument menandai lampiran yang sebenarnya dokumen buatan bot sendiri.
func ownDocument(r *request, m media, title string) bool {
	if !r.own.empty() || m.doc == nil {
		return false
	}
	name := m.doc.GetFileName()
	return name == fileName(title, asPDF) || name == fileName(title, asWord)
}

// convert mengirim dokumen terakhir dalam bentuk lain tanpa memanggil AI, misalnya "jadikan word".
func (b *bot) convert(ctx context.Context, r *request, ask string) (bool, error) {
	doc, title, fresh := b.lastDocument(r.key())
	if doc == "" || !onlyKind(ask) {
		return false, nil
	}
	m := r.source()
	ours := ownDocument(r, m, title)
	if !ours && (!m.empty() || r.quoteText != "" || !fresh && !reItsFile.MatchString(ask)) {
		return false, nil
	}
	r.doing("tulis")
	r.art = b.lastArt(r.key())
	return true, b.deliver(ctx, r, ask, doc)
}

// revise mengubah dokumen terakhir lalu mengirimnya lagi.
func (b *bot) revise(ctx context.Context, r *request, doc, ask string) error {
	b.memMu.Lock()
	m := b.loadMemory(r.key())
	b.memMu.Unlock()
	if r.kind, r.art = m.DocKind, m.DocArt; r.art == "" {
		r.art = b.newArt(r.key())
	}
	if reResend.MatchString(ask) || onlyKind(ask) {
		return b.deliver(ctx, r, ask, doc)
	}
	photos, from, to, err := b.photoParts(ctx, r, ask)
	if err != nil {
		return err
	}
	r.doing("tulis")
	photos = append(photos, part{text: "Dokumen yang ada\n\n" + doc + "\n\n---\n\nPermintaan perubahan, " + ask + photoNote(from, to)})
	text, err := runAI(ctx, jobWrite, writerPrompt+revisePrompt+" Hari ini "+dateID(b.now().In(b.loc))+".", nil, photos)
	if err != nil {
		return err
	}
	text = addUnused(text, ask, from, to)
	// Pilihan tata letak yang lama dipasang lagi bila AI lupa menulisnya.
	old, _ := splitLayout(doc)
	now, body := splitLayout(text)
	if len(now) == 0 {
		text = joinLayout(old, body)
	}
	return b.deliver(ctx, r, ask, obey(text, ask))
}

// deliver mengirim dokumen sebagai PDF, Word, atau keduanya, lalu mengingat isinya secara utuh. Jenis yang tidak disebut
// mengikuti dokumen terakhir bila sedang diubah, selain itu PDF.
func (b *bot) deliver(ctx context.Context, r *request, ask, text string) error {
	key, kind, title := r.key(), fileKind(ask), ""
	if kind == "" {
		kind = r.kind
	}
	if kind == "" {
		kind = asPDF
	}
	if r.art == "" {
		r.art = b.newArt(key)
	}
	text, art, missing := b.illustrate(ctx, r, text)
	if kind != asWord {
		data, pages, name, err := writePDF(text, art)
		if err != nil {
			return err
		}
		if err := b.sendFile(ctx, r, data, pages, fileName(name, asPDF), "application/pdf"); err != nil {
			return err
		}
		title = name
	}
	if kind != asPDF {
		data, name, err := writeWord(text, art)
		if err != nil {
			return err
		}
		if err := b.sendFile(ctx, r, data, 0, fileName(name, asWord), wordMime); err != nil {
			return err
		}
		title = name
	}
	b.remember(key, r.info.PushName, ask, "Dokumen \""+title+"\" sudah kukirim sebagai "+kindName(kind)+".")
	b.memMu.Lock()
	m := b.loadMemory(key)
	m.Doc, m.DocTitle, m.DocAt, m.DocTurns, m.DocKind, m.DocArt = clip(text, 60000), title, b.now().Unix(), len(m.Turns), kind, r.art
	b.saveMemory(key, m)
	b.memMu.Unlock()
	b.sweepArt(b.artOwner(key), r.art)
	var notes []string
	if len(missing) > 0 {
		notes = append(notes, "Gambar yang tidak berhasil didapat dan kulewati, yaitu "+strings.Join(missing, ", ")+". Kamu bisa kirim fotonya sendiri lalu minta dimasukkan.")
	}
	if reBlank.MatchString(rePic.ReplaceAllString(text, "")) {
		notes = append(notes, "Bagian dalam kurung siku belum kuketahui. Sebutkan datanya, atau minta dihapus, nanti berkasnya kukirim lagi.")
	}
	if len(notes) > 0 {
		return b.reply(ctx, r, strings.Join(notes, "\n\n"))
	}
	return nil
}

var reBlank = regexp.MustCompile(`\[\p{Lu}[^\]\n]{1,60}\]`)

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
	if done, err := b.convert(ctx, r, r.args); done {
		return err
	}
	if m.doc != nil && wantsReshape(r.args, m) && r.kind == "" {
		return b.reshape(ctx, r)
	}
	if r.quoteText != "" && r.quoteText != r.args {
		ask = strings.TrimSpace(ask + "\n\nBahan dari pesan yang dibalas, \"" + clip(r.quoteText, 6000) + "\"")
	}
	if ask == "" && m.doc == nil && m.image == nil && m.audio == nil && m.video == nil {
		return b.reply(ctx, r, "Tulis dokumen yang diminta, contoh\n!berkas makalah energi surya, spasi 1,5, pakai daftar isi\n!berkas proposal lomba gaya modern warna biru\n!word surat izin tidak masuk kuliah\n!word laporan praktikum, masukin foto tadi di bagian hasil")
	}
	if doc, _, _ := b.lastDocument(r.key()); doc != "" && m.empty() && reAgain.MatchString(r.args) {
		return b.revise(ctx, r, doc, r.args)
	}
	if doc, title, _ := b.lastDocument(r.key()); doc != "" && ownDocument(r, m, title) {
		return b.revise(ctx, r, doc, r.args)
	}
	system := writerPrompt + " Hari ini " + dateID(b.now().In(b.loc)) + "."
	if ask == "" {
		ask = "Rapikan isi lampiran ini menjadi dokumen yang rapi."
	} else if !m.empty() && onlyKind(r.args) {
		ask = "Salin seluruh isi lampiran ini apa adanya menjadi dokumen yang rapi, tanpa meringkas."
	}
	var parts []part
	r.art = b.newArt(r.key())
	photos, from, to, err := b.photoParts(ctx, r, r.args)
	if err != nil {
		return err
	}
	film, _, _, _ := m.film()
	link := ""
	if m.empty() {
		link = youTube(r.args, r.quoteText)
	}
	switch {
	case film != nil || link != "":
		p := part{uri: link, coarse: true}
		if film != nil {
			if p, err = b.videoPart(ctx, r, m); err != nil {
				return err
			}
		}
		parts = append(photos, p, part{text: "Buatkan dokumen sesuai permintaan ini dengan bahan dari video itu. " + ask + photoNote(from, to)})
	case m.doc != nil:
		p, name, err := b.docPart(ctx, r, m)
		if err != nil {
			return err
		}
		parts = append(photos, p, part{text: "Buatkan dokumen sesuai permintaan ini dengan bahan dari berkas " + name + ". " + ask + photoNote(from, to)})
	case len(photos) > 0:
		parts = append(photos, part{text: "Buatkan dokumen sesuai permintaan ini. " + ask + photoNote(from, to)})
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
	if parts != nil {
		text, err = runAI(ctx, jobWrite, system, b.lately(r.key()), parts)
	} else {
		text, err = chatAI(ctx, jobWrite, system, b.lately(r.key()), "Buatkan dokumen sesuai permintaan ini. "+ask+near)
	}
	if err != nil {
		return err
	}
	if k := fileKind(wish); k != "" {
		r.kind = k
	} else if r.kind == "" && cfg().LongAnswer == asWord && isTask(r.args) {
		r.kind = asWord
	}
	wish = orders(wish)
	return b.deliver(ctx, r, "Buatkan berkas, "+ask, addUnused(obey(text, wish), r.args, from, to))
}

// makeLetter menjalankan !surat, yaitu !berkas yang permintaannya selalu surat.
func (b *bot) makeLetter(ctx context.Context, r *request) error {
	if r.args != "" && !strings.HasPrefix(strings.ToLower(r.args), "surat") {
		r.args = "surat " + r.args
	}
	return b.makeDocument(ctx, r)
}

// makeWord menjalankan !word, yaitu !berkas yang hasilnya Word.
func (b *bot) makeWord(ctx context.Context, r *request) error {
	if r.kind = asWord; r.args == "" {
		if doc, title, _ := b.lastDocument(r.key()); doc != "" && (r.source().empty() || ownDocument(r, r.source(), title)) {
			r.art = b.lastArt(r.key())
			return b.deliver(ctx, r, "Jadikan Word", doc)
		}
		if r.source().doc != nil {
			r.args = "jadikan word"
			return b.reshape(ctx, r)
		}
	}
	return b.makeDocument(ctx, r)
}

func fileName(title, kind string) string {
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
	if kind == asWord {
		return s + ".docx"
	}
	return s + ".pdf"
}
