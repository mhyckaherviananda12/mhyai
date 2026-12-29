package engine

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"math"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

// Stiker bersuara WhatsApp terdiri dari dua berkas, yaitu WebP bergerak dan suara Opus. Pesannya stiker
// biasa yang membawa AudioMessage, lalu dibungkus audioStickerMessage. Suaranya berbunyi saat stiker diketuk.

// sendSoundSticker mengirim stiker bergerak bersama suaranya. Tanpa suara, yang dikirim stiker biasa.
func (b *bot) sendSoundSticker(ctx context.Context, r *request, webp, pcm []byte) error {
	if len(pcm) == 0 {
		return b.sendSticker(ctx, r, webp)
	}
	data, err := opusVoice(b.host, pcm, 24000)
	if err != nil || len(data) == 0 {
		logs.add("Suara stiker tidak bisa dibuat, stikernya dikirim tanpa suara")
		return b.sendSticker(ctx, r, webp)
	}
	m, err := b.stickerMessage(ctx, r, webp)
	if err != nil {
		return err
	}
	up, err := b.upload(ctx, data, whatsmeow.MediaAudio)
	if err != nil {
		return err
	}
	m.Audio = &waE2E.StickerMessage_AudioMessage{AudioMessage: &waE2E.AudioMessage{
		URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
		FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(uint64(len(data))),
		Mimetype: proto.String("audio/ogg; codecs=opus"), StreamingSidecar: audioSidecar(data, up.MediaKey, up.FileEncSHA256),
		Seconds: proto.Uint32(uint32(max(1, math.Ceil(float64(len(pcm))/2/24000)))),
	}}
	return b.send(ctx, r.info.Chat, &waE2E.Message{AudioStickerMessage: &waE2E.FutureProofMessage{
		Message: &waE2E.Message{StickerMessage: m}}})
}

// audioSidecar membuat penanda tiap 64 KiB berkas terenkripsi, supaya suaranya bisa langsung diputar.
// Pustaka WhatsApp hanya membuatnya untuk video. Kosong bila hasilnya tidak cocok dengan berkas yang diunggah.
func audioSidecar(data, mediaKey, encSHA []byte) []byte {
	const size = 64 * 1024
	keys, err := hkdf.Key(sha256.New, mediaKey, nil, string(whatsmeow.MediaAudio), 112)
	if err != nil {
		return nil
	}
	iv, cipherKey, macKey := keys[:16], keys[16:48], keys[48:80]
	block, err := aes.NewCipher(cipherKey)
	if err != nil {
		return nil
	}
	pad := aes.BlockSize - len(data)%aes.BlockSize
	enc := append([]byte{}, data...)
	for i := 0; i < pad; i++ {
		enc = append(enc, byte(pad))
	}
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(enc, enc)
	sign := func(p []byte) []byte {
		h := hmac.New(sha256.New, macKey)
		h.Write(p)
		return h.Sum(nil)[:10]
	}
	file := append(append([]byte{}, iv...), enc...)
	file = append(file, sign(file)...)
	if sum := sha256.Sum256(file[16:]); !hmac.Equal(sum[:], encSHA) {
		return nil
	}
	var out []byte
	for i := 0; i < len(file)-16; i += size {
		out = append(out, sign(file[i:min(len(file), i+size+16)])...)
	}
	return out
}

// movieLength menghitung lama gerak stiker dalam milidetik dari kemasan VideoFrames.
func movieLength(packed []byte) int {
	if len(packed) < 8 {
		return 0
	}
	le, frames := binary.LittleEndian, 0
	for i := 4; i+4 <= len(packed); frames++ {
		i += 4 + int(le.Uint32(packed[i:]))
	}
	return int(le.Uint32(packed)) * frames
}

// trimSound memotong suara sepanjang ms dan melembutkan ujungnya. Kosong bila isinya sunyi.
func trimSound(pcm []byte, rate, ms int) []byte {
	n := min(len(pcm)/2, rate*ms/1000)
	out := append([]byte{}, pcm[:n*2]...)
	top, in, off := 0, rate/50, rate*12/100
	for i := 0; i < n; i++ {
		v := int(int16(binary.LittleEndian.Uint16(out[i*2:])))
		top = max(top, v, -v)
		g := min(1, float64(i)/float64(in), float64(n-1-i)/float64(off))
		binary.LittleEndian.PutUint16(out[i*2:], uint16(int16(float64(v)*g)))
	}
	if top < 100 || n < rate/5 {
		return nil
	}
	return out
}
