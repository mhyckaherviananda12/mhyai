package engine

// Tautan lewat QR. WhatsApp mengirim beberapa kode sekaligus yang harus ditampilkan bergantian.

import (
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"go.mau.fi/whatsmeow"

	qrcode "github.com/skip2/go-qrcode"
)

const (
	qrLoading = "loading" // menunggu kode dari WhatsApp
	qrReady   = "show"    // gambar QR siap dipindai
	qrExpired = "expired" // semua kode habis

	qrFirst = 60 * time.Second
	qrNext  = 20 * time.Second
)

// qrView dijaga oleh st.mu.
type qrView struct {
	state string
	image string // data URI PNG
	gen   int    // naik setiap kali diganti, supaya pergantian kode lama berhenti
}

func (q *qrView) reset(state string) {
	q.gen++
	q.state, q.image = state, ""
}

func qrDataURI(code string) (string, error) {
	png, err := qrcode.Encode(code, qrcode.Low, 640)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}

// rotateQR memajang kode satu per satu sampai habis atau sampai tampilan diganti.
func rotateQR(gen int, codes []string, first, next time.Duration, done func()) {
	wait := first
	for _, code := range codes {
		img, err := qrDataURI(code)
		if err != nil {
			logs.add("Gambar QR gagal dibuat, " + err.Error())
			break
		}
		st.mu.Lock()
		if st.qrShow.gen != gen {
			st.mu.Unlock()
			return
		}
		st.qrShow.state, st.qrShow.image = qrReady, img
		st.mu.Unlock()
		time.Sleep(wait)
		wait = next
	}
	st.mu.Lock()
	if st.qrShow.gen != gen {
		st.mu.Unlock()
		return
	}
	st.qrShow.state, st.qrShow.image = qrExpired, ""
	st.mu.Unlock()
	done()
}

func expireQR(cli *whatsmeow.Client, gen int) {
	st.mu.Lock()
	stale := st.qrShow.gen != gen || st.client != cli
	st.mu.Unlock()
	if !stale && cli.Store.ID == nil {
		cli.Disconnect()
		logs.add("QR kedaluwarsa")
	}
}

// ShowQR menyambung ke WhatsApp untuk mengambil kode QR. Gambarnya muncul di Status.
func ShowQR() error {
	pairing.Lock()
	defer pairing.Unlock()
	st.mu.Lock()
	cli, running := st.client, st.running
	if !running || cli == nil {
		st.mu.Unlock()
		return errors.New("Nyalakan bot dulu")
	}
	if cli.Store.ID != nil {
		st.mu.Unlock()
		return errors.New("Sudah tertaut. Putuskan dulu kalau mau ganti nomor")
	}
	st.qr = nil
	st.blocked = ""
	st.qrShow.reset("")
	st.mu.Unlock()

	cli.Disconnect()
	st.mu.Lock()
	st.qrShow.reset(qrLoading)
	gen := st.qrShow.gen
	st.mu.Unlock()
	if err := cli.Connect(); err != nil {
		st.mu.Lock()
		if st.qrShow.gen == gen {
			st.qrShow.reset("")
		}
		st.mu.Unlock()
		return fmt.Errorf("Tidak bisa menyambung, cek internet (%v)", err)
	}
	// Kalau WhatsApp diam saja, jangan biarkan layar memuat selamanya.
	go func() {
		time.Sleep(30 * time.Second)
		st.mu.Lock()
		defer st.mu.Unlock()
		if st.qrShow.gen == gen && st.qrShow.state == qrLoading {
			st.qrShow.reset(qrExpired)
			logs.add("WhatsApp tidak mengirim QR, coba lagi")
		}
	}()
	logs.add("Menyiapkan QR tautan")
	return nil
}

// HideQR menutup QR dan memutus sambungan penautan.
func HideQR() {
	st.mu.Lock()
	cli := st.client
	active := st.qrShow.state != ""
	st.qrShow.reset("")
	st.mu.Unlock()
	if active && cli != nil && cli.Store.ID == nil {
		cli.Disconnect()
	}
}
