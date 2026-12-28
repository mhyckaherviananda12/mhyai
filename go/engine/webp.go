package engine

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
)

type chunk struct {
	id   string
	data []byte
}

var errWebP = errors.New("stiker bukan WebP yang sah")

func readChunks(webp []byte) ([]chunk, error) {
	if len(webp) < 20 || string(webp[:4]) != "RIFF" || string(webp[8:12]) != "WEBP" {
		return nil, errWebP
	}
	var out []chunk
	for i := 12; i+8 <= len(webp); {
		n := int(binary.LittleEndian.Uint32(webp[i+4 : i+8]))
		if n < 0 || i+8+n > len(webp) {
			return nil, errWebP
		}
		out = append(out, chunk{string(webp[i : i+4]), webp[i+8 : i+8+n]})
		i += 8 + n + n%2
	}
	if len(out) == 0 {
		return nil, errWebP
	}
	return out, nil
}

func writeChunk(w *bytes.Buffer, id string, data []byte) {
	w.WriteString(id)
	_ = binary.Write(w, binary.LittleEndian, uint32(len(data)))
	w.Write(data)
	if len(data)%2 == 1 {
		w.WriteByte(0)
	}
}

func riff(body []byte) []byte {
	var w bytes.Buffer
	w.WriteString("RIFF")
	_ = binary.Write(&w, binary.LittleEndian, uint32(len(body)+4))
	w.WriteString("WEBP")
	w.Write(body)
	return w.Bytes()
}

func put24(b []byte, v int) { b[0], b[1], b[2] = byte(v), byte(v>>8), byte(v>>16) }

const (
	flagAnim  = 0x02
	flagExif  = 0x08
	flagAlpha = 0x10
	side      = 512
)

func vp8x(flags byte) []byte {
	d := make([]byte, 10)
	d[0] = flags
	put24(d[4:], side-1)
	put24(d[7:], side-1)
	return d
}

func stickerExif() []byte {
	js, _ := json.Marshal(map[string]any{
		"sticker-pack-id": "app.mhyai", "sticker-pack-name": "MhyAi", "sticker-pack-publisher": "Mhycka", "emojis": []string{"🤖"},
	})
	head := []byte{0x49, 0x49, 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00, 0x01, 0x00, 0x41, 0x57, 0x07, 0x00, 0, 0, 0, 0, 0x16, 0x00, 0x00, 0x00}
	binary.LittleEndian.PutUint32(head[14:], uint32(len(js)))
	return append(head, js...)
}

// tagSticker menempelkan nama paket stiker pada berkas WebP 512 kali 512.
func tagSticker(webp []byte) ([]byte, bool, error) {
	chunks, err := readChunks(webp)
	if err != nil {
		return nil, false, err
	}
	flags := byte(flagExif)
	animated := false
	for _, c := range chunks {
		switch c.id {
		case "VP8X":
			if len(c.data) > 0 {
				flags |= c.data[0]
			}
		case "ALPH":
			flags |= flagAlpha
		case "ANIM", "ANMF":
			flags |= flagAnim
			animated = true
		case "VP8L":
			if len(c.data) > 4 && c.data[4]&0x10 != 0 {
				flags |= flagAlpha
			}
		}
	}
	var body bytes.Buffer
	writeChunk(&body, "VP8X", vp8x(flags))
	for _, c := range chunks {
		if c.id != "VP8X" && c.id != "EXIF" {
			writeChunk(&body, c.id, c.data)
		}
	}
	writeChunk(&body, "EXIF", stickerExif())
	return riff(body.Bytes()), animated, nil
}

// animate menyusun bingkai WebP menjadi stiker bergerak.
// Format masukan adalah lama bingkai dalam milidetik (4 byte), lalu panjang dan isi tiap bingkai.
func animate(packed []byte) ([]byte, error) {
	if len(packed) < 8 {
		return nil, errors.New("video tidak punya bingkai")
	}
	le := binary.LittleEndian
	duration := int(le.Uint32(packed))
	var frames [][]byte
	for i := 4; i+4 <= len(packed); {
		n := int(le.Uint32(packed[i:]))
		if n <= 0 || i+4+n > len(packed) {
			return nil, errWebP
		}
		frames = append(frames, packed[i+4:i+4+n])
		i += 4 + n
	}
	if len(frames) == 0 {
		return nil, errWebP
	}
	var body bytes.Buffer
	writeChunk(&body, "VP8X", vp8x(flagAnim|flagAlpha))
	writeChunk(&body, "ANIM", []byte{0, 0, 0, 0, 0, 0})
	for _, f := range frames {
		chunks, err := readChunks(f)
		if err != nil {
			return nil, err
		}
		head := make([]byte, 16)
		put24(head[6:], side-1)
		put24(head[9:], side-1)
		put24(head[12:], duration)
		head[15] = 0x02 // jangan dicampur dengan bingkai sebelumnya
		var frame bytes.Buffer
		frame.Write(head)
		for _, c := range chunks {
			if c.id == "ALPH" || c.id == "VP8 " || c.id == "VP8L" {
				writeChunk(&frame, c.id, c.data)
			}
		}
		writeChunk(&body, "ANMF", frame.Bytes())
	}
	return riff(body.Bytes()), nil
}
