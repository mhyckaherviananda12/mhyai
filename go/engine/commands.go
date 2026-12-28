package engine

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	qrcode "github.com/skip2/go-qrcode"
	"go.mau.fi/whatsmeow/types"
)

const menuText = "*MhyAi* 🤖\n" +
	"_Online dan siap dipanggil_\n" +
	"\n" +
	"*🧠 AI*\n" +
	"> ```!ai``` tanya apa saja, baca foto dan VN\n" +
	"> ```!rangkum``` ringkas PDF\n" +
	"\n" +
	"*🎙️ Suara*\n" +
	"> ```!vn cewe``` pesan suara cewek\n" +
	"> ```!vn cowo``` pesan suara cowok\n" +
	"\n" +
	"*🎨 Gambar dan stiker*\n" +
	"> ```!gambar``` buat gambar AI\n" +
	"> ```!sgambar``` gambar AI jadi stiker\n" +
	"> ```!s``` foto jadi stiker\n" +
	"> ```!teks``` stiker tulisan\n" +
	"> ```!bulat``` stiker bundar\n" +
	"> ```!nobg``` hapus latar\n" +
	"> ```!sgif``` stiker gerak\n" +
	"> ```!foto``` stiker jadi foto\n" +
	"\n" +
	"*🧰 Alat*\n" +
	"> ```!ingatkan``` pasang pengingat\n" +
	"> ```!qr``` buat QR code\n" +
	"> ```!pdf``` mulai gabung foto\n" +
	"> ```!selesai``` jadikan PDF\n" +
	"> ```!cuaca``` cek cuaca\n" +
	"\n" +
	"*Contoh*\n" +
	"> !ingatkan 19.00 makan malam\n" +
	"> !ai buat stiker ini\n" +
	"> !ai tolong vn selamat pagi\n" +
	"\n" +
	"_MhyAi_"

func (b *bot) command(cmd string) action {
	switch cmd {
	case "menu":
		return b.menu
	case "ai":
		return b.ask
	case "rangkum":
		return b.summarize
	case "vn":
		return b.voice
	case "gambar", "sgambar":
		return b.draw
	case "s", "bulat", "nobg", "sgif":
		return b.sticker
	case "teks":
		return b.textSticker
	case "foto":
		return b.toPhoto
	case "ingatkan":
		return b.addReminder
	case "qr":
		return b.qr
	case "cuaca":
		return b.forecast
	}
	return nil
}

func (b *bot) menu(ctx context.Context, r *request) error {
	img, err := b.host.MenuImage()
	if err != nil || len(img) == 0 {
		return b.reply(ctx, r, menuText)
	}
	if err := b.sendImage(ctx, r, img, menuText); err != nil {
		return b.reply(ctx, r, menuText)
	}
	return nil
}

func (b *bot) past(key string) []turn {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := b.history[key]
	if h == nil || b.now().Sub(h.at) > historyTTL {
		return nil
	}
	return append([]turn{}, h.turns...)
}

func (b *bot) remember(key, q, a string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := b.history[key]
	if h == nil || b.now().Sub(h.at) > historyTTL {
		h = &chatHistory{}
		b.history[key] = h
	}
	h.turns = append(h.turns, turn{"user", clip(q, 1500)}, turn{"assistant", clip(a, 2000)})
	if len(h.turns) > historyLimit {
		h.turns = h.turns[len(h.turns)-historyLimit:]
	}
	h.at = b.now()
}

func (b *bot) answer(ctx context.Context, r *request, question, answer string) error {
	// Ingatan dipisah per orang di tiap obrolan, supaya obrolan orang lain tidak ikut terbawa.
	b.remember(r.info.Chat.String()+"|"+r.info.Sender.ToNonAD().String(), question, answer)
	return b.reply(ctx, r, waText(answer))
}

func (b *bot) ask(ctx context.Context, r *request) error {
	m := r.source()
	q := r.args
	past := b.past(r.info.Chat.String() + "|" + r.info.Sender.ToNonAD().String())
	switch {
	case m.image != nil || m.sticker != nil:
		var data []byte
		var err error
		mime := "image/webp"
		if m.image != nil {
			mime = m.image.GetMimetype()
			data, err = b.download(ctx, m.image, m.image.GetFileLength())
		} else {
			data, err = b.download(ctx, m.sticker, m.sticker.GetFileLength())
		}
		if err != nil {
			return err
		}
		if q == "" {
			q = "Jelaskan isi gambar ini."
		}
		a, err := gemini(ctx, geminiVision, systemPrompt, past, []part{{mime: mime, data: data}, {text: q}})
		if err != nil {
			return err
		}
		return b.answer(ctx, r, "(mengirim gambar) "+q, a)
	case m.audio != nil:
		data, err := b.download(ctx, m.audio, m.audio.GetFileLength())
		if err != nil {
			return err
		}
		heard, err := transcribe(ctx, data)
		if err != nil {
			return err
		}
		prompt := "Isi pesan suara, \"" + heard + "\""
		if q != "" {
			prompt += "\n\n" + q
		} else {
			prompt += "\n\nTanggapi isi pesan suara itu."
		}
		a, err := chatAI(ctx, systemPrompt, past, prompt)
		if err != nil {
			return err
		}
		return b.answer(ctx, r, prompt, a)
	case m.doc != nil:
		return b.readDocument(ctx, r, m, q)
	}
	if r.quoteText != "" {
		if q == "" {
			q = "Tanggapi pesan yang kubalas."
		}
		q = "Pesan yang dibalas, \"" + clip(r.quoteText, 6000) + "\"\n\n" + q
	}
	if q == "" {
		return b.reply(ctx, r, "Halo! 👋 Aku MhyAi. Mau tanya atau dibantu apa?")
	}
	a, err := chatAI(ctx, systemPrompt, past, q)
	if err != nil {
		return err
	}
	return b.answer(ctx, r, q, a)
}

func (b *bot) readDocument(ctx context.Context, r *request, m media, q string) error {
	mime := m.doc.GetMimetype()
	isPDF := strings.HasPrefix(mime, "application/pdf")
	if !isPDF && !strings.HasPrefix(mime, "text/") {
		return b.reply(ctx, r, "Baru bisa baca PDF dan berkas teks. Kalau Word, simpan jadi PDF dulu ya.")
	}
	data, err := b.download(ctx, m.doc, m.doc.GetFileLength())
	if err != nil {
		return err
	}
	if len(data) > 14<<20 {
		return b.reply(ctx, r, "PDF-nya terlalu besar, batasnya 14 MB.")
	}
	if q == "" {
		q = "Ringkas dokumen ini. Mulai dengan inti dalam dua kalimat, lalu poin penting."
	}
	p := part{mime: "application/pdf", data: data}
	if !isPDF {
		p = part{text: clip(string(data), 100000)}
	}
	a, err := gemini(ctx, geminiVision, systemPrompt, nil, []part{p, {text: q}})
	if err != nil {
		return err
	}
	return b.answer(ctx, r, "(mengirim dokumen) "+q, a)
}

func (b *bot) summarize(ctx context.Context, r *request) error {
	m := r.source()
	extra := ""
	if r.args != "" {
		extra = " " + r.args
	}
	const ask = "Ringkas isinya. Mulai dengan inti dalam dua kalimat, lalu poin penting."
	if m.doc != nil {
		return b.readDocument(ctx, r, m, ask+extra)
	}
	if m.image != nil || m.audio != nil {
		r.args = ask + extra
		return b.ask(ctx, r)
	}
	text := r.quoteText
	if text == "" {
		text = r.args
	}
	if len([]rune(text)) < 80 {
		return b.reply(ctx, r, "Balas PDF atau pesan panjang dengan !rangkum, atau kirim PDF dengan keterangan !rangkum.")
	}
	a, err := chatAI(ctx, systemPrompt, nil, ask+"\n\n"+clip(text, 20000))
	if err != nil {
		return err
	}
	return b.reply(ctx, r, waText(a))
}

func (b *bot) voice(ctx context.Context, r *request) error {
	v := parseVoice(r.args)
	if v.text == "" {
		v.text = r.quoteText
	}
	if v.text == "" {
		return b.reply(ctx, r, "Contoh\n!vn cewe halo, lagi apa?\n!vn cowo ceria selamat ulang tahun ya\n!vn cewe jelaskan apa itu pelangi")
	}
	_ = b.wa.SendChatPresence(ctx, r.info.Chat, types.ChatPresenceComposing, types.ChatPresenceMediaAudio)
	defer func() {
		_ = b.wa.SendChatPresence(context.Background(), r.info.Chat, types.ChatPresencePaused, types.ChatPresenceMediaAudio)
	}()
	text := v.text
	if v.compose {
		a, err := chatAI(ctx, "Kamu menyusun naskah pesan suara berbahasa Indonesia santai. Maksimal 70 kata, "+
			"kalimat lisan yang wajar, tanpa format, tanpa emoji, tanpa daftar.", nil, v.text)
		if err != nil {
			return err
		}
		text = strings.NewReplacer("*", "", "_", " ", "#", "").Replace(a)
	}
	text = clip(text, 900)
	pcm, rate, err := speak(ctx, text, v.male, v.style)
	if err != nil {
		logs.add("VN gagal, " + err.Error())
		return b.reply(ctx, r, explain(err)+"\n\nIni versi teksnya.\n"+text)
	}
	return b.sendVoice(ctx, r, pcm, rate)
}

func (b *bot) draw(ctx context.Context, r *request) error {
	prompt := r.args
	if prompt == "" {
		prompt = r.quoteText
	}
	if prompt == "" {
		return b.reply(ctx, r, "Tulis gambarnya, contoh  !"+r.cmd+" kucing astronot naik sepeda")
	}
	img, err := makeImage(ctx, prompt)
	if err != nil {
		return err
	}
	if r.cmd == "gambar" {
		return b.sendImage(ctx, r, img, "🎨 "+clip(prompt, 500))
	}
	webp, err := b.host.Sticker(img, "", "", false)
	if err != nil {
		return err
	}
	return b.sendSticker(ctx, r, webp)
}

func memeText(args string) (string, string) {
	if args == "" {
		return "", ""
	}
	top, bottom, both := strings.Cut(args, "|")
	if !both {
		return "", strings.TrimSpace(top)
	}
	return strings.TrimSpace(top), strings.TrimSpace(bottom)
}

func (b *bot) sticker(ctx context.Context, r *request) error {
	m := r.source()
	video := m.video
	switch {
	case video != nil && (r.cmd == "s" || r.cmd == "sgif"):
		if video.GetSeconds() > 30 {
			return b.reply(ctx, r, "Videonya kepanjangan. Pakai yang di bawah 30 detik, yang diambil 6 detik pertama.")
		}
		data, err := b.download(ctx, video, video.GetFileLength())
		if err != nil {
			return err
		}
		path, err := b.tempFile(data, ".mp4")
		if err != nil {
			return err
		}
		defer removeFile(path)
		packed, err := b.host.VideoFrames(path, 900_000)
		if err != nil {
			return err
		}
		webp, err := animate(packed)
		if err != nil {
			return err
		}
		return b.sendSticker(ctx, r, webp)
	case r.cmd == "sgif":
		return b.reply(ctx, r, "Kirim video atau GIF dengan keterangan !sgif, atau balas videonya.")
	}
	var data []byte
	var err error
	switch {
	case m.image != nil:
		data, err = b.download(ctx, m.image, m.image.GetFileLength())
	case m.sticker != nil:
		data, err = b.download(ctx, m.sticker, m.sticker.GetFileLength())
	case m.doc != nil && strings.HasPrefix(m.doc.GetMimetype(), "image/"):
		data, err = b.download(ctx, m.doc, m.doc.GetFileLength())
	default:
		return b.reply(ctx, r, "Kirim foto dengan keterangan !"+r.cmd+", atau balas fotonya.")
	}
	if err != nil {
		return err
	}
	var webp []byte
	switch r.cmd {
	case "nobg":
		webp, err = b.host.RemoveBackground(data)
		if err != nil {
			logs.add("Hapus latar gagal, " + err.Error())
			return userError("Latarnya belum bisa dihapus. Kalau baru pertama kali, tunggu semenit lalu coba lagi (HP sedang mengunduh modulnya).")
		}
	case "bulat":
		webp, err = b.host.Sticker(data, "", "", true)
	default:
		top, bottom := memeText(r.args)
		webp, err = b.host.Sticker(data, top, bottom, false)
	}
	if err != nil {
		return err
	}
	return b.sendSticker(ctx, r, webp)
}

func (b *bot) textSticker(ctx context.Context, r *request) error {
	text := r.args
	if text == "" {
		text = r.quoteText
	}
	if text == "" {
		return b.reply(ctx, r, "Tulis teksnya, contoh  !teks halo")
	}
	webp, err := b.host.TextSticker(clip(text, 200))
	if err != nil {
		return err
	}
	return b.sendSticker(ctx, r, webp)
}

func (b *bot) toPhoto(ctx context.Context, r *request) error {
	m := r.source()
	if m.sticker == nil {
		return b.reply(ctx, r, "Balas stikernya dengan !foto")
	}
	data, err := b.download(ctx, m.sticker, m.sticker.GetFileLength())
	if err != nil {
		return err
	}
	png, err := b.host.StickerToPng(data)
	if err != nil {
		return userError("Stiker ini tidak bisa diubah jadi foto.")
	}
	return b.sendImage(ctx, r, png, "")
}

func (b *bot) qr(ctx context.Context, r *request) error {
	text := r.args
	if text == "" {
		text = r.quoteText
	}
	if text == "" {
		return b.reply(ctx, r, "Tulis isinya, contoh  !qr https://google.com")
	}
	png, err := qrcode.Encode(text, qrcode.Medium, 768)
	if err != nil {
		return userError("Teksnya kepanjangan untuk QR.")
	}
	return b.sendImage(ctx, r, png, "")
}

func (b *bot) forecast(ctx context.Context, r *request) error {
	if r.args == "" {
		return b.reply(ctx, r, "Tulis tempatnya, contoh  !cuaca Jakarta")
	}
	out, err := weather(ctx, clip(r.args, 80))
	if err != nil {
		return err
	}
	return b.reply(ctx, r, out)
}

/* ---------- Gabung foto jadi PDF ---------- */

func (b *bot) startPDF(key string, r *request) {
	b.mu.Lock()
	b.pdfs[key] = &pdfSession{at: b.now()}
	b.mu.Unlock()
	if r.own.image != nil {
		b.collect(key, r)
	}
	b.spawn(func() {
		b.run(r, b.say("Kirim fotonya satu per satu atau sekaligus. Kalau sudah, ketik *!selesai*. Batal dengan !batal."))
	})
}

func (b *bot) collect(key string, r *request) {
	b.mu.Lock()
	s := b.pdfs[key]
	if s != nil && b.now().Sub(s.at) > pdfTTL {
		delete(b.pdfs, key)
		s = nil
	}
	if s == nil || len(s.pages) >= pdfMaxPages {
		b.mu.Unlock()
		return
	}
	s.at = b.now()
	i := len(s.pages)
	s.pages = append(s.pages, nil)
	s.wg.Add(1)
	b.mu.Unlock()
	img := r.own.image
	// Diunduh di luar antrean perintah supaya !selesai tidak saling menunggu.
	work := func() {
		defer s.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		data, err := b.download(ctx, img, img.GetFileLength())
		if err != nil {
			return
		}
		b.mu.Lock()
		s.pages[i] = data
		b.mu.Unlock()
	}
	b.goNow(work)
}

func buildPDF(pages [][]byte) ([]byte, int, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetAutoPageBreak(false, 0)
	count := 0
	for i, data := range pages {
		if len(data) == 0 {
			continue
		}
		c, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || c.Width == 0 || c.Height == 0 {
			continue
		}
		pw, ph, orient := 210.0, 297.0, "P"
		if c.Width > c.Height {
			pw, ph, orient = 297.0, 210.0, "L"
		}
		pdf.AddPageFormat(orient, fpdf.SizeType{Wd: 210, Ht: 297})
		const margin = 8.0
		scale := min((pw-2*margin)/float64(c.Width), (ph-2*margin)/float64(c.Height))
		w, h := float64(c.Width)*scale, float64(c.Height)*scale
		name := fmt.Sprintf("p%d", i)
		kind := map[string]string{"jpeg": "JPG", "png": "PNG"}[format]
		opt := fpdf.ImageOptions{ImageType: kind}
		pdf.RegisterImageOptionsReader(name, opt, bytes.NewReader(data))
		pdf.ImageOptions(name, (pw-w)/2, (ph-h)/2, w, h, false, opt, 0, "")
		count++
	}
	if count == 0 {
		return nil, 0, userError("Fotonya tidak bisa dibaca, coba kirim ulang.")
	}
	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, 0, err
	}
	return out.Bytes(), count, nil
}

func (b *bot) finishPDF(ctx context.Context, r *request, s *pdfSession) error {
	if s == nil {
		return b.reply(ctx, r, "Belum ada sesi PDF. Mulai dengan !pdf dulu.")
	}
	s.wg.Wait()
	b.mu.Lock()
	pages := append([][]byte{}, s.pages...)
	b.mu.Unlock()
	if len(pages) == 0 {
		return b.reply(ctx, r, "Belum ada fotonya. Ketik !pdf lagi, lalu kirim fotonya.")
	}
	data, n, err := buildPDF(pages)
	if err != nil {
		return err
	}
	if err := b.sendPDF(ctx, r, data, n); err != nil {
		return err
	}
	if n < len(pages) {
		return b.reply(ctx, r, fmt.Sprintf("%d foto gagal dibaca dan tidak masuk PDF.", len(pages)-n))
	}
	return nil
}
