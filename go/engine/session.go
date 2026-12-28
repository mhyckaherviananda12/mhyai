package engine

import (
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

// Sesi ngobrol. Sesudah !ai, orang yang sama di obrolan yang sama bisa lanjut tanpa !ai
// selama pesannya tidak berjeda lebih dari sessionTTL.

const sessionTTL = 3 * time.Minute

func (b *bot) touch(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	for k, at := range b.sessions {
		if now.Sub(at) > sessionTTL {
			delete(b.sessions, k)
		}
	}
	b.sessions[key] = now
}

// extend memperpanjang sesi yang masih ada, tanpa menghidupkan yang sudah ditutup.
func (b *bot) extend(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.sessions[key]; ok {
		b.sessions[key] = b.now()
	}
}

func (b *bot) talking(key string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	at, ok := b.sessions[key]
	return ok && b.now().Sub(at) <= sessionTTL
}

func (b *bot) hangUp(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.sessions, key)
}

// followUp menentukan apakah pesan tanpa perintah termasuk lanjutan obrolan. Di grup, pesan
// yang membalas atau menandai orang lain dianggap bukan untuk bot.
func followUp(info types.MessageInfo, msg *waE2E.Message, text string, own media, pn, lid types.JID) bool {
	if text == "" && own.image == nil && own.audio == nil && own.doc == nil {
		return false
	}
	if !info.IsGroup {
		return true
	}
	mine := func(s string) bool {
		j, err := types.ParseJID(s)
		return err == nil && j.User != "" && (j.User == pn.User || j.User == lid.User)
	}
	ci := contextOf(msg)
	if p := ci.GetParticipant(); p != "" && !mine(p) {
		return false
	}
	for _, s := range ci.GetMentionedJID() {
		if !mine(s) {
			return false
		}
	}
	return true
}
