package engine

import (
	"context"
	"sync"
	"time"

	"go.mau.fi/whatsmeow/types"
)

// Setiap reaksi memunculkan notifikasi di HP penerimanya. Karena itu bawaannya paling banyak satu reaksi untuk satu
// permintaan, dan hanya bila pengerjaannya agak lama. Emojinya mengikuti pekerjaannya, misalnya buku saat membaca PDF.
// Reaksi yang bergantian terus hanya muncul bila dipilih di aplikasi.

const (
	reactMoving = "gerak"
	reactNone   = "mati"

	calmWait  = 3 * time.Second // yang selesai sebelum ini tidak diberi reaksi
	beatFast  = 2500 * time.Millisecond
	beatSlow  = 7 * time.Second
	fastTurns = 8  // sesudah ini gantinya melambat supaya WhatsApp tidak kebanjiran reaksi
	mostTurns = 24 // sesudah ini berhenti berganti
)

// Emoji kedua adalah yang dipakai bila reaksinya cuma sekali.
var moods = map[string][]string{
	"pikir":   {"⏳", "🤔", "⌛", "💭"},
	"baca":    {"⏳", "📖", "⌛", "👀"},
	"lihat":   {"⏳", "👀", "⌛", "🖼️"},
	"dengar":  {"⏳", "🎧", "⌛", "👂"},
	"cari":    {"⏳", "🔎", "⌛", "🌐"},
	"tulis":   {"⏳", "✍️", "⌛", "📄"},
	"suara":   {"⏳", "🎙️", "⌛", "🔊"},
	"gambar":  {"⏳", "🎨", "⌛", "🖌️"},
	"stiker":  {"⏳", "✂️", "⌛", "✨"},
	"obrolan": {"⏳", "💬", "⌛", "👀"},
	"cuaca":   {"⏳", "🌤️", "⌛", "🌧️"},
	"foto":    {"⏳", "📎", "⌛", "📄"},
	"biasa":   {"⌛", "⏳"},
}

func moodOf(cmd string) string {
	switch cmd {
	case "ai":
		return "pikir"
	case "rangkum":
		return "baca"
	case "cari":
		return "cari"
	case "berkas", "surat", "word":
		return "tulis"
	case "gambar", "sgambar":
		return "gambar"
	case "s", "sgif", "bulat", "nobg", "teks", "foto":
		return "stiker"
	case "cuaca":
		return "cuaca"
	case "selesai":
		return "foto"
	}
	if cmd == "vn" || reMyVoice.MatchString(cmd) {
		return "suara"
	}
	return "biasa"
}

type progress struct {
	mu   sync.Mutex
	mood string
	step int
}

// doing mengganti jenis pekerjaan yang ditunjukkan reaksinya.
func (r *request) doing(mood string) {
	if r.show == nil {
		return
	}
	r.show.mu.Lock()
	defer r.show.mu.Unlock()
	if r.show.mood != mood {
		r.show.mood, r.show.step = mood, 0
	}
}

func (p *progress) next() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	frames := moods[p.mood]
	if len(frames) == 0 {
		frames = moods["biasa"]
	}
	p.step++
	return frames[p.step%len(frames)]
}

// loading memberi tanda bahwa permintaannya sedang dikerjakan. Fungsi yang dikembalikan menghapus tandanya.
func (b *bot) loading(ctx context.Context, r *request) func() {
	r.show = &progress{mood: moodOf(r.cmd)}
	if r.show.mood != "suara" {
		// Tulisan "sedang mengetik" tidak memunculkan notifikasi.
		_ = b.wa.SendChatPresence(ctx, r.info.Chat, types.ChatPresenceComposing, types.ChatPresenceMediaText)
	}
	style := cfg().Reaction
	if style == reactNone {
		return func() {}
	}
	last := ""
	if style == reactMoving {
		last = "⏳"
		b.react(ctx, r, last)
	}
	quit, gone := make(chan struct{}), make(chan struct{})
	pause := func(d time.Duration) bool {
		t := time.NewTimer(time.Duration(float64(b.beat) * float64(d) / float64(beatFast)))
		defer t.Stop()
		select {
		case <-quit:
		case <-ctx.Done():
		case <-t.C:
			return true
		}
		return false
	}
	go func() {
		defer close(gone)
		if style != reactMoving {
			if pause(calmWait) {
				last = r.show.next()
				b.react(ctx, r, last)
			}
			return
		}
		for turn := 0; turn < mostTurns; turn++ {
			wait := beatFast
			if turn >= fastTurns {
				wait = beatSlow
			}
			if !pause(wait) {
				return
			}
			if now := r.show.next(); now != last {
				b.react(ctx, r, now)
				last = now
			}
		}
	}()
	return func() {
		close(quit)
		<-gone
		if last != "" {
			b.react(ctx, r, "")
		}
	}
}
