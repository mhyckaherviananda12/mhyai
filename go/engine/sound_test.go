package engine

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

// packedFrames meniru kemasan VideoFrames, 125 milidetik per bingkai.
func packedFrames(n int) []byte {
	out := binary.LittleEndian.AppendUint32(nil, 125)
	for i := 0; i < n; i++ {
		out = append(binary.LittleEndian.AppendUint32(out, uint32(len(tinyWebP))), tinyWebP...)
	}
	return out
}

func loudWav(seconds int) []byte {
	w := wavOf(seconds)
	for i := 44; i+1 < len(w); i += 2 {
		binary.LittleEndian.PutUint16(w[i:], 5000)
	}
	return w
}

func TestStikerBersuara(t *testing.T) {
	r := newRig(t)
	r.wa.files["/v"] = []byte("mp4")
	r.host.frames = packedFrames(16) // 2 detik
	video := func(caption string, gif bool) *waE2E.Message {
		return &waE2E.Message{VideoMessage: &waE2E.VideoMessage{DirectPath: proto.String("/v"), Caption: proto.String(caption), Seconds: proto.Uint32(4), GifPlayback: proto.Bool(gif)}}
	}
	for _, c := range []struct {
		name  string
		msg   *waE2E.Message
		sound []byte
		want  bool
	}{
		{"video bersuara", video("!s", false), loudWav(4), true},
		{"perintah stiker gerak", video("!sgif", false), loudWav(4), true},
		{"diminta bisu", video("!s bisu", false), loudWav(4), false},
		{"diminta tanpa suara", video("!sgif tanpa suara", false), loudWav(4), false},
		{"gif", video("!s", true), loudWav(4), false},
		{"video tanpa suara", video("!s", false), nil, false},
		{"video sunyi", video("!s", false), wavOf(4), false},
	} {
		r.host.sound = c.sound
		out := r.say(c.msg, false)
		if len(out) != 1 {
			t.Fatal(c.name, out)
		}
		s := out[0].StickerMessage
		if c.want {
			s = out[0].GetAudioStickerMessage().GetMessage().GetStickerMessage()
		}
		if s == nil || !s.GetIsAnimated() || (s.GetAudioMessage() != nil) != c.want {
			t.Fatal(c.name, out)
		}
		if a := s.GetAudioMessage(); c.want && (a.GetSeconds() != 2 || a.GetMimetype() != "audio/ogg; codecs=opus" || a.GetPTT()) {
			t.Fatal(c.name, a)
		}
	}
}

func TestPotongSuara(t *testing.T) {
	pcm := loudWav(4)[44:]
	out := trimSound(pcm, 24000, movieLength(packedFrames(16)))
	at := func(i int) int16 { return int16(binary.LittleEndian.Uint16(out[i*2:])) }
	if len(out) != 2*48000 || at(0) != 0 || at(24000) != 5000 || at(47999) != 0 {
		t.Fatal(len(out), at(0), at(24000), at(47999))
	}
	if trimSound(pcm[:200], 24000, 2000) != nil || trimSound(nil, 24000, 2000) != nil || movieLength(nil) != 0 {
		t.Fatal("suara yang terlalu pendek harus diabaikan")
	}
}

func TestPenandaSuara(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	keys, _ := hkdf.Key(sha256.New, key, nil, "WhatsApp Audio Keys", 112)
	sign := func(p ...[]byte) []byte {
		h := hmac.New(sha256.New, keys[48:80])
		h.Write(bytes.Join(p, nil))
		return h.Sum(nil)[:10]
	}
	for size, parts := range map[int]int{100: 1, 65510: 1, 65536: 2, 200000: 4} {
		data := bytes.Repeat([]byte{3}, size)
		pad := 16 - size%16
		enc := append(append([]byte{}, data...), bytes.Repeat([]byte{byte(pad)}, pad)...)
		block, _ := aes.NewCipher(keys[16:48])
		cipher.NewCBCEncrypter(block, keys[:16]).CryptBlocks(enc, enc)
		enc = append(enc, sign(keys[:16], enc)...)
		sum := sha256.Sum256(enc)
		got := audioSidecar(data, key, sum[:])
		if len(got) != parts*10 {
			t.Fatal(size, len(got))
		}
		file := append(append([]byte{}, keys[:16]...), enc...)
		if !bytes.Equal(got[:10], sign(file[:min(len(file), 65536+16)])) {
			t.Fatal(size, "penanda pertama salah")
		}
	}
	if audioSidecar([]byte("a"), key, []byte("beda")) != nil {
		t.Fatal("harus kosong bila berkasnya tidak cocok")
	}
}
