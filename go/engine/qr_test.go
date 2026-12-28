package engine

import (
	"encoding/base64"
	"image/png"
	"strings"
	"testing"
	"time"
)

func setQR(state string) int {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.qrShow.reset(state)
	return st.qrShow.gen
}

func getQR() (string, string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.qrShow.state, st.qrShow.image
}

func TestRotateQR(t *testing.T) {
	gen := setQR(qrLoading)
	done := make(chan struct{})
	go rotateQR(gen, []string{"kode-satu", "kode-dua"}, time.Second, time.Second, func() { close(done) })

	// Ditunggu sampai berubah, karena membuat PNG lambat saat diuji dengan -race.
	waitImage := func(old string) string {
		for i := 0; i < 300; i++ {
			if _, img := getQR(); img != "" && img != old {
				return img
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("kode tidak tampil atau tidak bergantian")
		return ""
	}
	first := waitImage("")
	if state, _ := getQR(); state != qrReady || !strings.HasPrefix(first, "data:image/png;base64,") {
		t.Fatalf("kode pertama belum tampil, %q", state)
	}
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(first, "data:image/png;base64,"))
	img, err := png.Decode(strings.NewReader(string(raw)))
	if err != nil || img.Bounds().Dx() != 640 {
		t.Fatalf("gambar QR rusak, %v", err)
	}
	waitImage(first)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("tidak pernah kedaluwarsa")
	}
	if state, img := getQR(); state != qrExpired || img != "" {
		t.Fatalf("harusnya kedaluwarsa, %q", state)
	}
	setQR("")
}

func TestRotateQRStopsWhenReplaced(t *testing.T) {
	gen := setQR(qrLoading)
	done := make(chan struct{}, 1)
	finished := make(chan struct{})
	go func() {
		rotateQR(gen, []string{"a", "b"}, 80*time.Millisecond, 80*time.Millisecond, func() { done <- struct{}{} })
		close(finished)
	}()
	time.Sleep(30 * time.Millisecond)
	setQR("") // ditutup pengguna atau sudah tertaut
	<-finished
	if state, img := getQR(); state != "" || img != "" {
		t.Fatalf("QR lama masih menulis, %q", state)
	}
	if len(done) != 0 {
		t.Fatal("tidak boleh memanggil selesai")
	}
}

func TestShowQRNeedsRunningBot(t *testing.T) {
	if err := ShowQR(); err == nil {
		t.Fatal("harus menolak saat bot mati")
	}
	HideQR()
}
