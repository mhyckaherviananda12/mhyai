package engine

import (
	"bytes"
	"encoding/binary"
	"errors"
)

// Penulis Ogg bawaan Android membuat satu halaman per paket dan tidak menandai
// halaman terakhir. Pemutar pesan suara WhatsApp bisa menolak berkas seperti itu,
// jadi berkasnya disusun ulang di sini mengikuti susunan libopus.

const (
	oggBOS          = 2
	oggEOS          = 4
	oggContinued    = 1
	packetsPerPage  = 50 // sekitar satu detik untuk paket 20 ms
	segmentsPerPage = 255
)

var oggTable = func() (t [256]uint32) {
	for i := range t {
		r := uint32(i) << 24
		for range 8 {
			if r&0x80000000 != 0 {
				r = r<<1 ^ 0x04c11db7
			} else {
				r <<= 1
			}
		}
		t[i] = r
	}
	return
}()

func oggCRC(page []byte) (c uint32) {
	for _, b := range page {
		c = c<<8 ^ oggTable[byte(c>>24)^b]
	}
	return
}

// oggPackets membongkar halaman Ogg satu aliran menjadi paket utuh.
func oggPackets(data []byte) ([][]byte, uint32, error) {
	var packets [][]byte
	var cur []byte
	var serial uint32
	for p := 0; p < len(data); {
		if len(data)-p < 27 || string(data[p:p+4]) != "OggS" {
			return nil, 0, errors.New("halaman Ogg rusak")
		}
		n := int(data[p+26])
		if len(data)-p < 27+n {
			return nil, 0, errors.New("halaman Ogg terpotong")
		}
		serial = binary.LittleEndian.Uint32(data[p+14:])
		q := p + 27 + n
		for _, lace := range data[p+27 : p+27+n] {
			if q+int(lace) > len(data) {
				return nil, 0, errors.New("halaman Ogg terpotong")
			}
			cur = append(cur, data[q:q+int(lace)]...)
			q += int(lace)
			if lace < 255 {
				packets = append(packets, cur)
				cur = nil
			}
		}
		p = q
	}
	return packets, serial, nil
}

// opusSamples menghitung lama satu paket Opus dalam sampel 48 kHz (RFC 6716 bagian 3.1).
func opusSamples(p []byte) int {
	if len(p) == 0 {
		return 0
	}
	config := int(p[0] >> 3)
	var frame int
	switch {
	case config < 12:
		frame = []int{480, 960, 1920, 2880}[config%4]
	case config < 16:
		frame = []int{480, 960}[config%2]
	default:
		frame = []int{120, 240, 480, 960}[config%4]
	}
	switch p[0] & 3 {
	case 0:
		return frame
	case 1, 2:
		return 2 * frame
	default:
		if len(p) < 2 {
			return 0
		}
		return int(p[1]&63) * frame
	}
}

type oggWriter struct {
	out    bytes.Buffer
	serial uint32
	seq    uint32
}

func (w *oggWriter) page(flags byte, granule uint64, packets [][]byte) {
	var lacing, body []byte
	for _, p := range packets {
		n := len(p)
		for ; n >= 255; n -= 255 {
			lacing = append(lacing, 255)
		}
		lacing = append(lacing, byte(n))
		body = append(body, p...)
	}
	le := binary.LittleEndian
	h := append([]byte("OggS\x00"), flags)
	h = le.AppendUint64(h, granule)
	h = le.AppendUint32(h, w.serial)
	h = le.AppendUint32(h, w.seq)
	h = le.AppendUint32(h, 0) // CRC diisi setelah halaman lengkap
	h = append(h, byte(len(lacing)))
	h = append(append(h, lacing...), body...)
	le.PutUint32(h[22:], oggCRC(h))
	w.out.Write(h)
	w.seq++
}

// rebuildOpus menyusun ulang berkas Ogg Opus. samples adalah panjang suara asli dalam
// sampel 48 kHz, dipakai untuk memotong sisa sunyi di ujung.
func rebuildOpus(data []byte, samples int) ([]byte, error) {
	packets, serial, err := oggPackets(data)
	if err != nil {
		return nil, err
	}
	if len(packets) < 3 || !bytes.HasPrefix(packets[0], []byte("OpusHead")) || len(packets[0]) < 19 ||
		!bytes.HasPrefix(packets[1], []byte("OpusTags")) {
		return nil, errors.New("bukan Ogg Opus")
	}
	preskip := int(binary.LittleEndian.Uint16(packets[0][10:]))
	w := &oggWriter{serial: serial}
	w.page(oggBOS, 0, packets[:1])
	w.page(0, 0, packets[1:2])

	audio := packets[2:]
	total := 0
	for len(audio) > 0 {
		count, segments := 0, 0
		for count < len(audio) && count < packetsPerPage {
			need := len(audio[count])/255 + 1
			if segments+need > segmentsPerPage {
				break
			}
			segments += need
			total += opusSamples(audio[count])
			count++
		}
		if count == 0 {
			return nil, errors.New("paket Opus terlalu besar")
		}
		flags, granule := byte(0), total
		if count == len(audio) {
			flags = oggEOS
			if end := preskip + samples; samples > 0 && end < total {
				granule = end
			}
		}
		w.page(flags, uint64(granule), audio[:count])
		audio = audio[count:]
	}
	return w.out.Bytes(), nil
}

// to48k menaikkan PCM 16 bit mono ke 48 kHz, laju asli Opus, dengan interpolasi linier.
func to48k(pcm []byte, rate int) []byte {
	n := len(pcm) / 2
	if rate <= 0 || rate == 48000 || n == 0 {
		return pcm
	}
	le := binary.LittleEndian
	m := int(int64(n) * 48000 / int64(rate))
	out := make([]byte, m*2)
	for i := range m {
		pos := float64(i) * float64(rate) / 48000
		j := int(pos)
		k := min(j+1, n-1)
		a := float64(int16(le.Uint16(pcm[j*2:])))
		b := float64(int16(le.Uint16(pcm[k*2:])))
		le.PutUint16(out[i*2:], uint16(int16(a+(b-a)*(pos-float64(j)))))
	}
	return out
}

// opusVoice membuat berkas pesan suara dari PCM memakai penyandi Opus HP.
func opusVoice(host Host, pcm []byte, rate int) ([]byte, error) {
	up := to48k(pcm, rate)
	data, err := host.PcmToOgg(up, 48000)
	if err != nil || len(data) == 0 {
		return nil, err
	}
	tidy, err := rebuildOpus(data, len(up)/2)
	if err != nil {
		logs.add("Susunan suara dibiarkan apa adanya, " + err.Error())
		return data, nil
	}
	return tidy, nil
}
