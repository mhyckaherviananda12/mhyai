package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.mau.fi/whatsmeow/types"
)

// Batas permintaan AI tiap orang dalam sehari, supaya satu orang tidak menghabiskan jatah gratis semuanya.
// Akun bot sendiri tidak dibatasi.

const usualLimit = 20

type tally struct {
	Day  string          `json:"day"`
	Used map[string]int  `json:"used"`
	Told map[string]bool `json:"told"`
}

func dailyLimit() int {
	if n := cfg().DailyLimit; n != nil {
		return max(0, *n)
	}
	return usualLimit
}

// costsAI menandai perintah yang memakai jatah AI.
func costsAI(r *request) bool {
	switch r.cmd {
	case "ai":
		return r.args != "" || r.quoteText != "" || !r.source().empty()
	case "cari", "rangkum", "berkas", "surat", "word", "gambar", "sgambar":
		return true
	}
	return strings.HasPrefix(r.cmd, "vn") && (r.args != "" || r.quoteText != "")
}

// person mengenali orangnya di obrolan mana pun, tanpa menyimpan nomornya.
func (b *bot) person(info types.MessageInfo) string {
	id := info.Sender.ToNonAD()
	if id.Server == types.HiddenUserServer {
		if p := b.phoneOf(id); !p.IsEmpty() {
			id = p.ToNonAD()
		} else if info.SenderAlt.Server == types.DefaultUserServer {
			id = info.SenderAlt.ToNonAD()
		}
	}
	h := sha256.Sum256([]byte(id.String()))
	return hex.EncodeToString(h[:12])
}

// overLimit mencatat satu permintaan. over berarti jatahnya sudah habis, tell berarti orangnya belum diberi tahu hari ini.
func (b *bot) overLimit(r *request) (over, tell bool) {
	limit := dailyLimit()
	if limit == 0 || r.info.IsFromMe || !costsAI(r) {
		return false, false
	}
	who, day, path := b.person(r.info), b.now().In(b.loc).Format("2006-01-02"), filepath.Join(b.dir, "jatah.json")
	b.limitMu.Lock()
	defer b.limitMu.Unlock()
	if b.used.Day == "" {
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &b.used)
		}
	}
	if b.used.Day != day || b.used.Used == nil || b.used.Told == nil {
		b.used = tally{day, map[string]int{}, map[string]bool{}}
	}
	if b.used.Used[who] >= limit {
		over, tell = true, !b.used.Told[who]
		b.used.Told[who] = true
	} else {
		b.used.Used[who]++
	}
	if data, err := json.Marshal(b.used); err == nil {
		_ = os.WriteFile(path, data, 0o600)
	}
	return over, tell
}

func limitText() string {
	return fmt.Sprintf("Jatahmu hari ini sudah habis, batasnya %d permintaan sehari. Besok bisa lagi ya.", dailyLimit())
}
