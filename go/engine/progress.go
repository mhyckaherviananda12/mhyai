package engine

import (
	"context"
	"sync"
	"time"

	"go.mau.fi/whatsmeow/types"
)

// Setiap reaksi memunculkan notifikasi di HP penerimanya. Karena itu bawaannya paling banyak satu reaksi untuk satu
// permintaan, dan hanya bila pengerjaannya agak lama. Mode bergerak tetap berganti, tapi pelan, makin lama makin jarang,
// lalu berhenti.

const (
	reactMoving = "gerak"
	reactNone   = "mati"
)

// Jeda sebelum tiap reaksi dalam detik. Yang selesai sebelum jeda pertama tidak diberi reaksi.
var (
	calmBeats   = []int{3}
	movingBeats = []int{3, 9, 15, 20}
)

// Emoji pertama menunjukkan pekerjaannya, yang kedua gantinya bila pekerjaan yang sama masih berjalan.
var moods = map[string][2]string{
	"pikir": {"🤔", "💭"}, "baca": {"📖", "👀"}, "ubah": {"🔄", "📄"}, "lihat": {"👀", "🖼️"}, "dengar": {"🎧", "👂"}, "cari": {"🔎", "🌐"}, "tulis": {"✍️", "📄"},
	"suara": {"🎙️", "🔊"}, "gambar": {"🎨", "🖌️"}, "stiker": {"✂️", "✨"}, "obrolan": {"💬", "👀"}, "cuaca": {"🌤️", "🌧️"}, "foto": {"📎", "📄"}, "biasa": {"⏳", "⌛"},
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
	case "ubah":
		return "ubah"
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
}

// doing mengganti jenis pekerjaan yang ditunjukkan reaksinya.
func (r *request) doing(mood string) {
	if r.show == nil {
		return
	}
	r.show.mu.Lock()
	defer r.show.mu.Unlock()
	r.show.mood = mood
}

// after memilih emoji sesudah last.
func (p *progress) after(last string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if m := moods[p.mood]; m[0] == last {
		return m[1]
	} else {
		return m[0]
	}
}

// loading memberi tanda bahwa permintaannya sedang dikerjakan. Fungsi yang dikembalikan menghapus tandanya.
func (b *bot) loading(ctx context.Context, r *request) func() {
	r.show = &progress{mood: moodOf(r.cmd)}
	if r.show.mood != "suara" {
		// Tulisan "sedang mengetik" tidak memunculkan notifikasi.
		_ = b.wa.SendChatPresence(ctx, r.info.Chat, types.ChatPresenceComposing, types.ChatPresenceMediaText)
	}
	waits := calmBeats
	switch cfg().Reaction {
	case reactNone:
		return func() {}
	case reactMoving:
		waits = movingBeats
	}
	last := ""
	quit, gone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(gone)
		for _, n := range waits {
			t := time.NewTimer(time.Duration(n) * b.beat)
			select {
			case <-quit:
				t.Stop()
				return
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
			last = r.show.after(last)
			b.react(ctx, r, last)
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
