package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

type reminder struct {
	Chat   string    `json:"chat"`
	Sender string    `json:"sender"`
	At     time.Time `json:"at"`
	Text   string    `json:"text"`
}

type reminderStore struct {
	mu   sync.Mutex
	path string
	list []reminder
}

func (s *reminderStore) load() {
	if data, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(data, &s.list)
	}
}

// saveLocked menulis lewat berkas sementara supaya daftar tidak rusak bila HP mati mendadak.
func (s *reminderStore) saveLocked() error {
	data, err := json.Marshal(s.list)
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.path+".tmp", data, 0o600); err != nil {
		return err
	}
	return os.Rename(s.path+".tmp", s.path)
}

func removeFile(path string) { _ = os.Remove(path) }

func (b *bot) when(t time.Time) string {
	days := []string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
	l := t.In(b.loc)
	return fmt.Sprintf("%s %s pukul %s", days[l.Weekday()], l.Format("02/01"), l.Format("15.04"))
}

func (b *bot) addReminder(ctx context.Context, r *request) error {
	chat, sender := r.info.Chat.String(), r.info.Sender.ToNonAD().String()
	at, text, ok := parseReminder(r.args, b.now().In(b.loc))
	if !ok {
		out := "Contoh\n!ingatkan 19.00 kerjakan laporan\n!ingatkan besok 07.00 kuliah\n!ingatkan 10 menit angkat jemuran\n!ingatkan 25/12 08.00 rapat"
		b.remind.mu.Lock()
		var mine []string
		for _, m := range b.remind.list {
			if m.Chat == chat && m.Sender == sender {
				mine = append(mine, "• "+b.when(m.At)+"  "+m.Text)
			}
		}
		b.remind.mu.Unlock()
		if len(mine) > 0 {
			out += "\n\n*Pengingatmu*\n" + strings.Join(mine, "\n")
		}
		return b.reply(ctx, r, out)
	}
	if text == "" {
		text = r.quoteText
	}
	if text == "" {
		text = "Waktunya!"
	}
	b.remind.mu.Lock()
	n := 0
	for _, m := range b.remind.list {
		if m.Sender == sender {
			n++
		}
	}
	if n >= 30 {
		b.remind.mu.Unlock()
		return b.reply(ctx, r, "Pengingatmu sudah 30, tunggu sebagian lewat dulu.")
	}
	b.remind.list = append(b.remind.list, reminder{chat, sender, at, clip(text, 1000)})
	sort.Slice(b.remind.list, func(i, j int) bool { return b.remind.list[i].At.Before(b.remind.list[j].At) })
	err := b.remind.saveLocked()
	b.remind.mu.Unlock()
	if err != nil {
		return err
	}
	return b.reply(ctx, r, "⏰ Siap, aku ingatkan "+b.when(at)+".")
}

// fireDue mengirim pengingat yang sudah waktunya. Yang gagal dicoba lagi sampai sehari.
func (b *bot) fireDue(ctx context.Context) {
	if !b.connected() {
		return
	}
	now := b.now()
	b.remind.mu.Lock()
	var due, later []reminder
	for _, m := range b.remind.list {
		if m.At.After(now) {
			later = append(later, m)
		} else {
			due = append(due, m)
		}
	}
	b.remind.mu.Unlock()
	if len(due) == 0 {
		return
	}
	done := map[reminder]bool{}
	for _, m := range due {
		chat, err := types.ParseJID(m.Chat)
		if err != nil || now.Sub(m.At) > 24*time.Hour {
			done[m] = true
			continue
		}
		user, _, _ := strings.Cut(m.Sender, "@")
		text := "⏰ *Pengingat* @" + user + "\n" + m.Text
		if now.Sub(m.At) > 5*time.Minute {
			text += "\n\n_Terlambat terkirim, seharusnya " + b.when(m.At) + "._"
		}
		sendCtx, cancel := context.WithTimeout(ctx, time.Minute)
		err = b.send(sendCtx, chat, &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text: proto.String(text), ContextInfo: &waE2E.ContextInfo{MentionedJID: []string{m.Sender}},
		}})
		cancel()
		if err == nil {
			done[m] = true
		} else {
			logs.add("Pengingat belum terkirim, " + err.Error())
		}
	}
	b.remind.mu.Lock()
	keep := b.remind.list[:0]
	for _, m := range b.remind.list {
		if !done[m] {
			keep = append(keep, m)
		}
	}
	b.remind.list = keep
	_ = b.remind.saveLocked()
	b.remind.mu.Unlock()
}

func (b *bot) reminderLoop(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			b.fireDue(ctx)
		}
	}
}
