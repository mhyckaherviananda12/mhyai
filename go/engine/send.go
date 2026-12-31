package engine

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func quoteInfo(r *request) *waE2E.ContextInfo {
	ci := &waE2E.ContextInfo{
		StanzaID:      proto.String(r.info.ID),
		Participant:   proto.String(r.info.Sender.ToNonAD().String()),
		QuotedMessage: r.msg,
	}
	if r.expiry > 0 {
		ci.Expiration = proto.Uint32(r.expiry)
	}
	return ci
}

// send mengirim pesan dan mengingat ID-nya supaya bot tidak menanggapi dirinya sendiri.
func (b *bot) send(ctx context.Context, to types.JID, m *waE2E.Message) error {
	res, err := b.wa.SendMessage(ctx, to, m)
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.sent[res.ID] = true
	b.sentLog = append(b.sentLog, res.ID)
	if len(b.sentLog) > 500 {
		delete(b.sent, b.sentLog[0])
		b.sentLog = b.sentLog[1:]
	}
	b.mu.Unlock()
	b.recordSent(to, res.ID, m, 1)
	return nil
}

func (b *bot) react(ctx context.Context, r *request, emoji string) {
	_ = b.send(ctx, r.info.Chat, b.wa.BuildReaction(r.info.Chat, r.info.Sender, r.info.ID, emoji))
}

func (b *bot) reply(ctx context.Context, r *request, text string) error {
	return b.send(ctx, r.info.Chat, &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: proto.String(text), ContextInfo: quoteInfo(r),
	}})
}

func (b *bot) upload(ctx context.Context, data []byte, t whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
	up, err := b.wa.Upload(ctx, data, t)
	if err != nil {
		logs.add("Unggahan gagal, " + err.Error())
		return up, userError("Gagal mengirim berkasnya, coba lagi ya.")
	}
	return up, nil
}

func (b *bot) sendImage(ctx context.Context, r *request, data []byte, caption string) error {
	up, err := b.upload(ctx, data, whatsmeow.MediaImage)
	if err != nil {
		return err
	}
	mime := "image/jpeg"
	if bytes.HasPrefix(data, []byte("\x89PNG")) {
		mime = "image/png"
	}
	m := &waE2E.ImageMessage{
		URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
		FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(uint64(len(data))),
		Mimetype: proto.String(mime), ContextInfo: quoteInfo(r),
	}
	if caption != "" {
		m.Caption = proto.String(caption)
	}
	if c, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		m.Width, m.Height = proto.Uint32(uint32(c.Width)), proto.Uint32(uint32(c.Height))
	}
	if thumb, err := b.host.Thumbnail(data); err == nil && len(thumb) > 0 {
		m.JPEGThumbnail = thumb
	}
	return b.send(ctx, r.info.Chat, &waE2E.Message{ImageMessage: m})
}

// waveform membuat 64 batang gelombang untuk pesan suara.
func waveform(pcm []byte) []byte {
	n := len(pcm) / 2
	out := make([]byte, 64)
	if n < 64 {
		return out
	}
	vals := make([]float64, 64)
	top := 1.0
	for i := range vals {
		from, to := i*n/64, (i+1)*n/64
		sum := 0.0
		for j := from; j < to; j++ {
			sum += math.Abs(float64(int16(binary.LittleEndian.Uint16(pcm[j*2:]))))
		}
		vals[i] = sum / float64(to-from)
		top = math.Max(top, vals[i])
	}
	for i := range out {
		out[i] = byte(vals[i] / top * 100)
	}
	return out
}

func wavFile(pcm []byte, rate int) []byte {
	var w bytes.Buffer
	le := binary.LittleEndian
	w.WriteString("RIFF")
	_ = binary.Write(&w, le, uint32(36+len(pcm)))
	w.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
		_ = binary.Write(&w, le, v)
	}
	w.WriteString("data")
	_ = binary.Write(&w, le, uint32(len(pcm)))
	w.Write(pcm)
	return w.Bytes()
}

// sendVoice mengirim PCM sebagai pesan suara Opus, atau berkas WAV bila HP tidak bisa membuat Opus.
func (b *bot) sendVoice(ctx context.Context, r *request, pcm []byte, rate int) error {
	mime, ptt := "audio/ogg; codecs=opus", true
	data, err := opusVoice(b.host, pcm, rate)
	if err != nil || len(data) == 0 {
		if err != nil {
			logs.add("Opus tidak tersedia, " + err.Error())
		}
		data, mime, ptt = wavFile(pcm, rate), "audio/wav", false
	}
	up, err := b.upload(ctx, data, whatsmeow.MediaAudio)
	if err != nil {
		return err
	}
	m := &waE2E.AudioMessage{
		URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
		FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(uint64(len(data))),
		Mimetype: proto.String(mime), PTT: proto.Bool(ptt), ContextInfo: quoteInfo(r),
		Seconds: proto.Uint32(uint32(math.Ceil(float64(len(pcm)) / 2 / float64(rate)))),
	}
	if ptt {
		m.Waveform = waveform(pcm)
	}
	return b.send(ctx, r.info.Chat, &waE2E.Message{AudioMessage: m})
}

func (b *bot) sendSticker(ctx context.Context, r *request, webp []byte) error {
	m, err := b.stickerMessage(ctx, r, webp)
	if err != nil {
		return err
	}
	return b.send(ctx, r.info.Chat, &waE2E.Message{StickerMessage: m})
}

func (b *bot) stickerMessage(ctx context.Context, r *request, webp []byte) (*waE2E.StickerMessage, error) {
	data, animated, err := tagSticker(webp)
	if err != nil {
		return nil, err
	}
	up, err := b.upload(ctx, data, whatsmeow.MediaImage)
	if err != nil {
		return nil, err
	}
	return &waE2E.StickerMessage{
		URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
		FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(uint64(len(data))),
		Mimetype: proto.String("image/webp"), Width: proto.Uint32(512), Height: proto.Uint32(512),
		IsAnimated: proto.Bool(animated), ContextInfo: quoteInfo(r),
	}, nil
}

func (b *bot) sendPDF(ctx context.Context, r *request, data []byte, pages int) error {
	return b.sendFile(ctx, r, data, pages, "MhyAi "+b.now().In(b.loc).Format("02-01 15.04")+".pdf", "application/pdf")
}

func (b *bot) sendFile(ctx context.Context, r *request, data []byte, pages int, name, mime string) error {
	up, err := b.upload(ctx, data, whatsmeow.MediaDocument)
	if err != nil {
		return err
	}
	m := &waE2E.DocumentMessage{
		URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
		FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(uint64(len(data))),
		Mimetype: proto.String(mime), FileName: proto.String(name), Title: proto.String(name),
		ContextInfo: quoteInfo(r),
	}
	if pages > 0 {
		m.PageCount = proto.Uint32(uint32(pages))
	}
	return b.send(ctx, r.info.Chat, &waE2E.Message{DocumentMessage: m})
}
