package engine

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

// Mengisi tampilan Chat dengan yang sudah ada sebelum fiturnya dipasang. Semua grup didaftar, obrolan lain diambil dari
// catatan sesi WhatsApp, lalu pesan lamanya diminta ke HP utama.

const (
	fillChats = 20 // obrolan yang pesan lamanya diminta sendiri, sisanya saat dibuka
	fillTries = 3
)

var (
	fillGap  = 5 * time.Second
	fillWait = 30 * time.Second
)

// anchor adalah satu pesan yang dikenal. HP utama mengirim pesan yang lebih lama daripada pesan itu.
type anchor struct {
	ID   string `json:"id"`
	Mine bool   `json:"mine"`
}

type knownChat struct {
	chat    types.JID
	rank    int64
	anchors []anchor
}

func sessionDB(dir string) (*sql.DB, error) {
	path := filepath.Join(dir, "wa.db")
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	return sql.Open("sqlite3", "file:"+path+"?mode=ro&_busy_timeout=5000")
}

// sessionChats membaca obrolan yang pernah lewat sejak ditautkan. Sesi hanya menyimpan nomor pesannya, bukan isinya.
func sessionChats(dir string, own ...types.JID) []knownChat {
	db, err := sessionDB(dir)
	if err != nil {
		return nil
	}
	defer db.Close()
	rows, err := db.Query(`SELECT s.chat_jid, s.sender_jid, s.message_id, g.last FROM
		(SELECT chat_jid AS c, MIN(rowid) AS first, MAX(rowid) AS last FROM whatsmeow_message_secrets GROUP BY chat_jid) g
		JOIN whatsmeow_message_secrets s ON s.rowid=g.last OR (s.rowid=g.first AND g.first<>g.last) ORDER BY g.last DESC, s.rowid DESC`)
	if err != nil {
		logs.add("Daftar chat lama tidak bisa dibaca, " + err.Error())
		return nil
	}
	defer rows.Close()
	var out []knownChat
	for rows.Next() {
		var chat, sender, id string
		var rank int64
		if rows.Scan(&chat, &sender, &id, &rank) != nil || id == "" {
			continue
		}
		j, err := types.ParseJID(chat)
		if err != nil || j.User == "" || j.Server != types.GroupServer && j.Server != types.DefaultUserServer && j.Server != types.HiddenUserServer {
			continue
		}
		mine := false
		if s, err := types.ParseJID(sender); err == nil {
			for _, o := range own {
				mine = mine || o.User != "" && o.User == s.User && o.Server == s.Server
			}
		}
		if n := len(out); n > 0 && out[n-1].chat == j {
			out[n-1].anchors = append(out[n-1].anchors, anchor{id, mine})
			continue
		}
		out = append(out, knownChat{j, rank, []anchor{{id, mine}}})
	}
	return out
}

// sessionSender mencari pengirim satu pesan lama.
func sessionSender(dir, chat, id string) string {
	db, err := sessionDB(dir)
	if err != nil {
		return ""
	}
	defer db.Close()
	sender := ""
	_ = db.QueryRow(`SELECT sender_jid FROM whatsmeow_message_secrets WHERE chat_jid=? AND message_id=? LIMIT 1`, chat, id).Scan(&sender)
	return sender
}

func (x *inbox) meta(key string) (v string) {
	_ = x.db.QueryRow(`SELECT v FROM meta WHERE k=?`, key).Scan(&v)
	return v
}

func (x *inbox) setMeta(key, v string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.exec(`INSERT OR REPLACE INTO meta(k,v) VALUES(?,?)`, key, v)
}

// prime dijalankan setiap kali tersambung. Yang berat hanya dikerjakan sekali.
func (b *bot) prime() {
	if b.view == nil || !b.filling.CompareAndSwap(false, true) {
		return
	}
	defer b.filling.Store(false)
	if time.Since(b.groupsAt) > time.Hour { // sambungan yang putus nyambung tidak perlu mengambilnya terus
		b.learnGroups()
		b.groupsAt = time.Now()
	}
	if b.view.meta("primed") == "" {
		b.learnKnown()
		b.view.setMeta("primed", "1")
	}
	b.learnNames()
	b.fill()
}

// learnKnown mendaftar obrolan dari catatan sesi, dan menyalin ingatan bot beberapa hari terakhir.
func (b *bot) learnKnown() {
	x := b.view
	if b.line == nil || b.line.known == nil {
		return
	}
	list := b.line.known()
	for _, k := range list {
		room := b.roomKey(types.MessageInfo{MessageSource: types.MessageSource{Chat: k.chat}})
		if room == "" {
			continue
		}
		name := ""
		if k.chat.Server != types.GroupServer {
			if j, err := types.ParseJID(room); err == nil {
				name = b.nameOf(j, "")
			}
			if name == "Kamu" {
				name = "Kamu (pesan ke diri sendiri)"
			} else if name == "Tanpa nama" {
				continue
			}
		}
		data, _ := json.Marshal(k.anchors)
		x.mu.Lock()
		b.ensure(room, k.chat)
		x.exec(`UPDATE chats SET rank=?, anchors=?, name=CASE WHEN name='' THEN ? ELSE name END WHERE jid=? AND rank<?`, k.rank, string(data), name, room, k.rank)
		x.version.Add(1)
		x.mu.Unlock()
		b.recall(k.chat, room)
	}
}

// recall menyalin ingatan bot tentang satu obrolan ke tampilan Chat.
func (b *bot) recall(chat types.JID, room string) {
	if _, err := os.Stat(b.roomPath(chat.String())); err != nil || cfg().NoContext {
		return
	}
	b.roomMu.Lock()
	msgs := append([]heard{}, b.openRoom(chat.String()).Msgs...)
	b.roomMu.Unlock()
	for _, m := range msgs {
		if m.ID == "" || m.Gone > 0 {
			continue
		}
		who, mine := strings.CutSuffix(m.Who, " (pemilik akun bot)")
		info := types.MessageInfo{ID: m.ID, PushName: who, Timestamp: time.Unix(m.At, 0), MessageSource: types.MessageSource{Chat: chat, IsFromMe: mine, IsGroup: chat.Server == types.GroupServer}}
		if b.line.senderOf != nil {
			info.Sender, _ = types.ParseJID(b.line.senderOf(chat.String(), m.ID))
		}
		b.put(room, info, &waE2E.Message{}, slip{kind: "teks", text: m.Text}, false, 0)
	}
}

// fill meminta pesan lama untuk obrolan yang paling baru dipakai, pelan pelan. Kalau HP utama tidak menjawab, berhenti
// dan dicoba lagi saat tersambung berikutnya.
func (b *bot) fill() {
	x := b.view
	tries := x.meta("filled")
	if tries == "done" || len(tries) >= fillTries || b.line == nil || b.line.older == nil {
		return
	}
	rows, err := x.db.Query(`SELECT jid FROM chats WHERE jid<>? AND name<>'' AND (rank>0 OR at>0) AND (SELECT COUNT(*) FROM msgs WHERE chat=chats.jid)<20
		ORDER BY at DESC, rank DESC LIMIT ?`, statusRoom, fillChats)
	if err != nil {
		return
	}
	var rooms []string
	for rows.Next() {
		var r string
		if rows.Scan(&r) == nil {
			rooms = append(rooms, r)
		}
	}
	rows.Close()
	if len(rooms) == 0 {
		return
	}
	x.setMeta("filled", tries+"x")
	before := b.answered.Load()
	for i, r := range rooms {
		if !b.connected() || b.chatOlder(r) != nil {
			continue
		}
		time.Sleep(fillGap)
		if i == 2 && b.answered.Load() == before {
			time.Sleep(fillWait)
			if b.answered.Load() == before {
				logs.add("HP utama belum mengirim pesan lama. Buka WhatsApp di HP itu supaya terkirim")
				return
			}
		}
	}
	if b.answered.Load() > before {
		x.setMeta("filled", "done")
	}
}
