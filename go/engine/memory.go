package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Ingatan disimpan di HP, satu berkas untuk tiap orang di tiap obrolan, supaya obrolan pribadi
// tidak pernah terbawa ke grup atau ke orang lain.

const (
	memoryKeep  = 12 // giliran terbaru yang disimpan utuh
	memoryFold  = 24 // lewat dari ini, yang lama dipadatkan
	contextClip = 800
)

type storedTurn struct {
	R string `json:"r"`
	T string `json:"t"`
}

type memory struct {
	Name    string       `json:"name,omitempty"`
	Summary string       `json:"summary,omitempty"`
	Turns   []storedTurn `json:"turns,omitempty"`

	// Dokumen terakhir disimpan utuh supaya bisa diubah lewat obrolan.
	Doc      string `json:"doc,omitempty"`
	DocTitle string `json:"docTitle,omitempty"`
	DocAt    int64  `json:"docAt,omitempty"`
	DocTurns int    `json:"docTurns,omitempty"`
	DocKind  string `json:"docKind,omitempty"` // pdf, word, atau keduanya
	DocArt   string `json:"docArt,omitempty"`  // simpanan gambarnya

	// Pesan suara terakhir, supaya bisa diulang atau diubah lewat obrolan.
	Say *speech `json:"say,omitempty"`
}

func (b *bot) memoryPath(key string) string {
	h := sha256.Sum256([]byte(key))
	return filepath.Join(b.dir, "ingatan", hex.EncodeToString(h[:12])+".json")
}

// loadMemory dan saveMemory dipanggil dengan memMu terkunci.
func (b *bot) loadMemory(key string) memory {
	var m memory
	if data, err := os.ReadFile(b.memoryPath(key)); err == nil {
		_ = json.Unmarshal(data, &m)
	}
	return m
}

func (b *bot) saveMemory(key string, m memory) {
	data, err := json.Marshal(m)
	if err != nil {
		return
	}
	path := b.memoryPath(key)
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		logs.add("Ingatan tidak tersimpan, " + err.Error())
		return
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		logs.add("Ingatan tidak tersimpan, " + err.Error())
	}
}

// past mengembalikan giliran terbaru untuk dikirim ke AI, dan catatan tentang penanya.
func (b *bot) past(key string) ([]turn, string) {
	b.memMu.Lock()
	m := b.loadMemory(key)
	b.memMu.Unlock()
	list := m.Turns
	if len(list) > memoryKeep {
		list = list[len(list)-memoryKeep:]
	}
	var out []turn
	for _, t := range list {
		text := t.T
		if t.R == "assistant" {
			// Balasan lama yang berawalan perintah jangan sampai ditiru lagi.
			text = dropCommand("", text)
			if strings.HasPrefix(text, oldDocMark) {
				text = "Dokumennya sudah kukirim."
			}
		}
		out = append(out, turn{t.R, clip(text, contextClip)})
	}
	return out, m.Summary
}

func (b *bot) remember(key, name, q, a string) {
	b.memMu.Lock()
	m := b.loadMemory(key)
	if name != "" {
		m.Name = name
	}
	m.Turns = append(m.Turns, storedTurn{"user", clip(q, 1500)}, storedTurn{"assistant", clip(a, 2000)})
	full := len(m.Turns) > memoryFold && !b.folding[key]
	if full {
		b.folding[key] = true
	}
	// Batas keras bila pemadatan terus gagal.
	if len(m.Turns) > 2*memoryFold {
		m.Turns = m.Turns[len(m.Turns)-2*memoryFold:]
	}
	b.saveMemory(key, m)
	b.memMu.Unlock()
	if full {
		b.goNow(func() { b.fold(key) })
	}
}

// fold memadatkan giliran lama menjadi catatan pendek.
func (b *bot) fold(key string) {
	b.memMu.Lock()
	m := b.loadMemory(key)
	gen := b.forgotten[key]
	b.memMu.Unlock()
	defer func() {
		b.memMu.Lock()
		delete(b.folding, key)
		b.memMu.Unlock()
	}()
	old := len(m.Turns) - memoryKeep
	if old <= 0 {
		return
	}
	var s strings.Builder
	if m.Summary != "" {
		s.WriteString("Catatan sebelumnya\n" + m.Summary + "\n\n")
	}
	s.WriteString("Obrolan\n")
	for _, t := range m.Turns[:old] {
		who := "Penanya"
		if t.R == "assistant" {
			who = "MhyAi"
		}
		s.WriteString(who + ". " + clip(t.T, 400) + "\n")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	sum, err := chatAI(ctx, jobUsual, "Padatkan menjadi catatan ingatan berbahasa Indonesia, maksimal 120 kata. Pertahankan nama, "+
		"fakta tentang penanya, hal yang diminta diingat, dan topik yang masih berjalan. Tulis catatannya saja.", nil, s.String())
	if err != nil {
		logs.add("Ingatan belum bisa dipadatkan, " + err.Error())
		return
	}
	b.memMu.Lock()
	defer b.memMu.Unlock()
	// Kalau sementara itu sudah !lupa, catatan lama tidak boleh hidup lagi.
	if b.forgotten[key] != gen {
		return
	}
	now := b.loadMemory(key)
	if len(now.Turns) < old {
		return
	}
	now.Turns = now.Turns[old:]
	now.Summary = clip(strings.TrimSpace(sum), 1200)
	b.saveMemory(key, now)
}

func (b *bot) forget(key string) {
	b.memMu.Lock()
	defer b.memMu.Unlock()
	b.forgotten[key]++
	_ = os.Remove(b.memoryPath(key))
	b.sweepArt(b.artOwner(key), "")
	b.mu.Lock()
	delete(b.photos, key)
	b.mu.Unlock()
}

// persona menambahkan tanggal, nama penanya, dan catatan ingatan ke petunjuk AI.
func (b *bot) persona(r *request, summary string) string {
	now := b.now().In(b.loc)
	s := systemPrompt + " Hari ini " + dayNames[now.Weekday()] + " " + dateID(now) + " pukul " + now.Format("15.04") + "."
	if name := clip(strings.Join(strings.Fields(r.info.PushName), " "), 40); name != "" {
		s += " Nama WhatsApp penanya adalah \"" + name + "\", pakai seperlunya saja."
	}
	s += mathPrompt
	if cfg().LongAnswer != asChat {
		s += longPrompt
	}
	if summary != "" {
		s += " Catatan dari obrolan sebelumnya dengan penanya ini. " + summary
	}
	return s
}
