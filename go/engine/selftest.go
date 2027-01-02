package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types/events"
)

// SelfTest menjalankan semua pekerjaan sisi Android sekali lalu menyimpan hasilnya.
// Dipakai uji emulator, tidak mengirim apa pun ke WhatsApp.
func SelfTest(outDir string, host Host, photo []byte, videoPath string) string {
	out := map[string]string{}
	_ = os.MkdirAll(outDir, 0o700)
	check := func(name, file string, f func() ([]byte, error)) {
		defer func() {
			if p := recover(); p != nil {
				out[name] = fmt.Sprint("panik ", p)
			}
		}()
		data, err := f()
		switch {
		case err != nil:
			out[name] = "galat " + err.Error()
		case len(data) == 0:
			out[name] = "galat kosong"
		default:
			_ = os.WriteFile(filepath.Join(outDir, file), data, 0o600)
			out[name] = fmt.Sprintf("ok %d", len(data))
		}
	}
	tagged := func(f func() ([]byte, error)) func() ([]byte, error) {
		return func() ([]byte, error) {
			w, err := f()
			if err != nil {
				return nil, err
			}
			data, _, err := tagSticker(w)
			return data, err
		}
	}
	pcm := make([]byte, 24000*4)
	for i := 0; i < len(pcm)/2; i++ {
		v := int16(8000 * math.Sin(float64(i)*2*math.Pi*440/24000))
		pcm[i*2], pcm[i*2+1] = byte(v), byte(uint16(v)>>8)
	}
	check("opus", "suara.ogg", func() ([]byte, error) { return opusVoice(host, pcm, 24000) })
	check("stiker", "stiker.webp", tagged(func() ([]byte, error) { return host.Sticker(photo, "halo dari", "MhyAi", false) }))
	check("bulat", "bulat.webp", tagged(func() ([]byte, error) { return host.Sticker(photo, "", "", true) }))
	check("teks", "teks.webp", tagged(func() ([]byte, error) { return host.TextSticker("semangat kerjakan laporan ya") }))
	check("gerak", "gerak.webp", func() ([]byte, error) {
		packed, err := host.VideoFrames(videoPath, 900_000)
		if err != nil {
			return nil, err
		}
		w, err := animate(packed)
		if err != nil {
			return nil, err
		}
		data, _, err := tagSticker(w)
		return data, err
	})
	check("foto", "foto.png", func() ([]byte, error) {
		w, err := host.Sticker(photo, "", "", false)
		if err != nil {
			return nil, err
		}
		return host.StickerToPng(w)
	})
	check("kecil", "kecil.jpg", func() ([]byte, error) { return host.Thumbnail(photo) })
	check("menu", "menu.jpg", host.MenuImage)
	check("pdf", "dokumen.pdf", func() ([]byte, error) {
		data, _, err := buildPDF([][]byte{photo})
		return data, err
	})
	art := gallery{}
	if p, err := shrink(photo, pictureMax); err == nil {
		art["foto 1"] = p
	}
	const sample = "---\ngaya: modern\nwarna: biru\ndaftar isi: ya\n---\n# Uji Dokumen\n\n:::sampul\nContoh\n\nMhyAi\n:::\n\n## Isi\n\nTulisan **tebal** dan *miring*.\n\n![Foto uji](foto 1 | kecil)\n\n| A | B |\n|---|---:|\n| satu | Rp 1.000 |\n\nRumus $x_1^2$ dalam kalimat.\n\n$$x = \\frac{-b \\pm \\sqrt{b^2 - 4ac}}{2a}$$\n\n```\nprint(1)\n```\n"
	check("dokumen", "rapi.pdf", func() ([]byte, error) {
		if len(art) == 0 {
			return nil, errors.New("fotonya tidak terbaca")
		}
		data, pages, _, err := writePDF(sample, art)
		if err == nil && pages != 3 {
			err = fmt.Errorf("halamannya %d", pages)
		}
		return data, err
	})
	check("word", "rapi.docx", func() ([]byte, error) {
		data, _, err := writeWord(sample, art)
		if err == nil {
			var text string
			if text, err = officeContent("docx", data); err == nil && !strings.Contains(text, "Tulisan tebal dan miring") {
				err = errors.New("isinya hilang")
			}
		}
		return data, err
	})
	check("ubahpdf", "ubah.pdf", func() ([]byte, error) {
		doc, _, err := writeWord(sample, art)
		if err != nil {
			return nil, err
		}
		data, pages, lost, err := docxToPDF(doc)
		if err == nil && (pages != 3 || len(lost) > 0) {
			err = fmt.Errorf("halamannya %d, yang hilang %v", pages, lost)
		}
		return data, err
	})
	check("ubahword", "ubah.docx", func() ([]byte, error) {
		doc, _, _, err := writePDF(sample, art)
		if err != nil {
			return nil, err
		}
		file := filepath.Join(outDir, "ubah-uji.pdf")
		if err := os.WriteFile(file, doc, 0o600); err != nil {
			return nil, err
		}
		defer os.Remove(file)
		shots := 0
		data, _, lost, err := pdfToWord(doc, func(page int) (image.Image, error) {
			shot, err := host.PdfPage(file, page, 1700)
			if err != nil {
				return nil, err
			}
			shots++
			img, _, err := image.Decode(bytes.NewReader(shot))
			return img, err
		})
		if err != nil {
			return nil, err
		}
		text, err := officeContent("docx", data)
		if err == nil && (!strings.Contains(text, "Tulisan tebal dan miring") || shots == 0 || len(lost) > 0) {
			err = fmt.Errorf("isinya kurang, %d potret, yang hilang %v", shots, lost)
		}
		return data, err
	})
	check("latar", "latar.webp", tagged(func() ([]byte, error) { return host.RemoveBackground(photo) }))
	b, _ := json.Marshal(out)
	return string(b)
}

// Probe memeriksa apakah server WhatsApp bisa dicapai, tanpa nomor dan tanpa menautkan apa pun.
func Probe(dir string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	path := filepath.Join(dir, "probe.db")
	defer func() {
		for _, s := range []string{"", "-wal", "-shm"} {
			removeFile(path + s)
		}
	}()
	container, err := sqlstore.New(ctx, "sqlite3", "file:"+path+"?_foreign_keys=on", nil)
	if err != nil {
		return "galat basis data " + err.Error()
	}
	defer container.Close()
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		return "galat sesi " + err.Error()
	}
	cli := whatsmeow.NewClient(device, nil)
	cli.EnableAutoReconnect = false
	result := make(chan string, 4)
	cli.AddEventHandler(func(evt any) {
		switch v := evt.(type) {
		case *events.QR:
			result <- "ok server menjawab"
		case *events.ClientOutdated:
			result <- "galat pustaka WhatsApp usang"
		case *events.ConnectFailure:
			result <- "galat " + v.Reason.String()
		}
	})
	if err := cli.Connect(); err != nil {
		return "galat " + err.Error()
	}
	defer cli.Disconnect()
	select {
	case r := <-result:
		return r
	case <-ctx.Done():
		return "galat tidak ada jawaban"
	}
}
