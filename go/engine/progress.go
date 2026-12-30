package engine

import (
	"context"
	"sync"
	"time"
)

// Selama satu permintaan dikerjakan, reaksi di pesannya bergantian mengikuti pekerjaannya.
// Membaca PDF misalnya berganti dari jam pasir, mata, jam pasir, lalu buku.

const (
	beatFast  = 2500 * time.Millisecond
	beatSlow  = 7 * time.Second
	fastTurns = 8  // sesudah ini gantinya melambat supaya WhatsApp tidak kebanjiran reaksi
	mostTurns = 24 // sesudah ini berhenti berganti
)

var moods = map[string][]string{
	"pikir":   {"⏳", "🤔", "⌛", "💭"},
	"baca":    {"⏳", "👀", "⌛", "📖"},
	"lihat":   {"⏳", "👀", "⌛", "🖼️"},
	"dengar":  {"⏳", "👂", "⌛", "🎧"},
	"cari":    {"⏳", "🔎", "⌛", "🌐"},
	"tulis":   {"⏳", "✍️", "⌛", "📄"},
	"suara":   {"⏳", "🎙️", "⌛", "🔊"},
	"gambar":  {"⏳", "🎨", "⌛", "🖌️"},
	"stiker":  {"⏳", "✂️", "⌛", "✨"},
	"obrolan": {"⏳", "👀", "⌛", "💬"},
	"cuaca":   {"⏳", "🌤️", "⌛", "🌧️"},
	"foto":    {"⏳", "📎", "⌛", "📄"},
	"biasa":   {"⏳", "⌛"},
}

func moodOf(cmd string) string {
	switch cmd {
	case "ai":
		return "pikir"
	case "rangkum":
		return "baca"
	case "cari":
		return "cari"
	case "berkas", "surat":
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

// loading menyalakan reaksi bergerak. Fungsi yang dikembalikan menghentikannya dan menghapus reaksinya.
func (b *bot) loading(ctx context.Context, r *request) func() {
	r.show = &progress{mood: moodOf(r.cmd)}
	b.react(ctx, r, "⏳")
	quit, gone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(gone)
		if cfg().StillReaction {
			return
		}
		last := "⏳"
		for turn := 0; turn < mostTurns; turn++ {
			wait := b.beat
			if turn >= fastTurns {
				wait = b.beat * time.Duration(beatSlow) / time.Duration(beatFast)
			}
			t := time.NewTimer(wait)
			select {
			case <-quit:
				t.Stop()
				return
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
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
		b.react(ctx, r, "")
	}
}
