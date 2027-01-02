package engine

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waMmsRetry"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

const attachMost = 64 << 20

type webMessage = waWeb.WebMessageInfo

const historyOnDemand = waHistorySync.HistorySync_ON_DEMAND

type fetcher func(context.Context, whatsmeow.DownloadableMessage, whatsmeow.File) error

type chatRow struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	At       int64  `json:"at"`
	Unread   int    `json:"unread,omitempty"`
	Group    bool   `json:"group,omitempty"`
	Pinned   bool   `json:"pinned,omitempty"`
	Archived bool   `json:"archived,omitempty"`
	Muted    bool   `json:"muted,omitempty"`
	Bot      int64  `json:"bot,omitempty"` // terakhir memakai bot
	Last     string `json:"last"`
	Kind     string `json:"kind,omitempty"`
	Who      string `json:"who,omitempty"`
	Mine     bool   `json:"mine,omitempty"`
	ByBot    bool   `json:"byBot,omitempty"`
	State    int    `json:"state,omitempty"`
	Del      int    `json:"del,omitempty"`
}

type reactRow struct {
	Emoji string `json:"e"`
	Who   string `json:"who"`
}

type msgRow struct {
	N         int64      `json:"n"`
	ID        string     `json:"id"`
	Sender    string     `json:"sender"`
	Who       string     `json:"who"`
	Mine      bool       `json:"mine,omitempty"`
	ByBot     bool       `json:"byBot,omitempty"`
	Cmd       string     `json:"cmd,omitempty"`
	At        int64      `json:"at"`
	Kind      string     `json:"kind"`
	Text      string     `json:"text,omitempty"`
	Name      string     `json:"name,omitempty"`
	Mime      string     `json:"mime,omitempty"`
	Size      int64      `json:"size,omitempty"`
	Secs      int        `json:"secs,omitempty"`
	W         int        `json:"w,omitempty"`
	H         int        `json:"h,omitempty"`
	Bg        int64      `json:"bg,omitempty"`
	Thumb     string     `json:"thumb,omitempty"`
	Wave      string     `json:"wave,omitempty"`
	Quote     string     `json:"quote,omitempty"`
	QuoteWho  string     `json:"quoteWho,omitempty"`
	QuoteText string     `json:"quoteText,omitempty"`
	File      string     `json:"file,omitempty"`
	State     int        `json:"state,omitempty"`
	Del       int        `json:"del,omitempty"`
	Edited    bool       `json:"edited,omitempty"`
	Seen      bool       `json:"seen,omitempty"`
	Reacts    []reactRow `json:"reacts,omitempty"`
}

// ChatVersion berubah setiap kali isi tampilan Chat berubah. Nol berarti penyimpanannya belum pernah dibuat.
func ChatVersion(dataDir string) int64 {
	if _, err := os.Stat(filepath.Join(dataDir, "chat.db")); err != nil {
		return 0
	}
	x, err := openInbox(dataDir)
	if err != nil {
		return 0
	}
	return x.version.Load()
}

type chatArgs struct {
	Chat    string   `json:"chat"`
	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Quote   string   `json:"quote"`
	QuoteIn string   `json:"quoteIn"` // obrolan asal kutipannya, dipakai saat membalas status
	Emoji   string   `json:"emoji"`
	File    string   `json:"file"`
	Name    string   `json:"name"`
	Mime    string   `json:"mime"`
	Members []string `json:"members"`
	Limit   int      `json:"limit"`
	Version int64    `json:"version"`
}

// Chat melayani semua kebutuhan tampilan Chat. Argumen dan hasilnya berbentuk JSON.
func Chat(dataDir, method, args string) (result string, failed error) {
	defer func() { // kesalahan di tampilan tidak boleh ikut mematikan bot
		if p := recover(); p != nil {
			logs.add(fmt.Sprintf("Tampilan chat, %s bermasalah, %v", method, p))
			result, failed = "", errors.New("Gagal memuat, coba lagi")
		}
	}()
	x, err := openInbox(dataDir)
	if err != nil {
		return "", errors.New("Penyimpanan chat tidak bisa dibuka")
	}
	var a chatArgs
	if args != "" {
		if err := json.Unmarshal([]byte(args), &a); err != nil {
			return "", errors.New("Permintaannya tidak dikenal")
		}
	}
	st.mu.Lock()
	b, online := st.bot, st.running && st.connected
	st.mu.Unlock()
	if b != nil && b.view != x {
		b = nil
	}
	out, err := chatDo(x, b, online, method, a)
	if err != nil {
		var u userError
		var e *apiError
		if !errors.As(err, &u) && !errors.As(err, &e) {
			logs.add("Tampilan chat, " + method + " gagal, " + err.Error())
		}
		return "", errors.New(explain(err))
	}
	data, err := json.Marshal(out)
	return string(data), err
}

var errOffline = userError("Bot belum tersambung ke WhatsApp. Nyalakan dulu di beranda.")

func chatDo(x *inbox, b *bot, online bool, method string, a chatArgs) (any, error) {
	switch method {
	case "list":
		return x.list()
	case "messages":
		return x.messages(a.Chat, a.Limit, a.Version)
	case "statuses":
		return x.statuses(b)
	case "usage":
		return x.usage(), nil
	case "clearMedia":
		x.clearMedia()
		return x.usage(), nil
	case "wipe":
		x.wipe()
		return x.usage(), nil
	case "removeFile":
		return true, x.removeFile(a.Chat, a.ID)
	case "contacts":
		return x.people(b), nil
	}
	if b == nil || !online {
		if method == "open" || method == "seen" {
			x.open(a.Chat, a.ID, nil)
			return true, nil
		}
		return nil, errOffline
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	switch method {
	case "open", "seen":
		x.open(a.Chat, a.ID, b)
		return true, nil
	case "send":
		return b.chatSend(ctx, a)
	case "sendFile":
		return b.chatSendFile(ctx, a)
	case "download":
		return b.chatDownload(ctx, a.Chat, a.ID)
	case "react":
		return true, b.chatReact(ctx, a)
	case "revoke":
		return true, b.chatRevoke(ctx, a)
	case "older":
		return true, b.chatOlder(a.Chat)
	case "face":
		return b.face(ctx, a.Chat)
	case "photo":
		return b.photo(ctx, a.Chat)
	case "lookup":
		return b.lookup(ctx, a.Text)
	case "createGroup":
		return b.createGroup(a)
	}
	return nil, errors.New("perintah tidak dikenal")
}

func (x *inbox) list() (any, error) {
	rows, err := x.db.Query(`SELECT c.jid,c.name,c.at,c.unread,c.pinned,c.archived,c.muted,c.bot,
		IFNULL(m.kind,''),IFNULL(SUBSTR(m.text,1,200),''),IFNULL(m.name,''),IFNULL(m.who,''),IFNULL(m.mine,0),IFNULL(m.bot,0),IFNULL(m.state,0),IFNULL(m.del,0)
		FROM chats c LEFT JOIN msgs m ON m.n=(SELECT n FROM msgs WHERE chat=c.jid ORDER BY at DESC, n DESC LIMIT 1)
		WHERE c.jid<>? AND (c.at>0 OR c.name<>'' AND c.rank>=0 AND (c.rank>0 OR c.jid LIKE '%@g.us'))
		ORDER BY c.pinned DESC, c.at DESC, c.name COLLATE NOCASE LIMIT 800`, statusRoom)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	version, now := x.version.Load(), time.Now().Unix()
	chats := []chatRow{}
	for rows.Next() {
		var c chatRow
		var muted int64
		var e slip
		if err := rows.Scan(&c.ID, &c.Name, &c.At, &c.Unread, &c.Pinned, &c.Archived, &muted, &c.Bot, &e.kind, &e.text, &e.name, &c.Who, &c.Mine, &c.ByBot, &c.State, &c.Del); err != nil {
			return nil, err
		}
		c.Group = strings.HasSuffix(c.ID, "@"+types.GroupServer)
		c.Muted = muted > now
		c.Kind, c.Last = e.kind, short(e, 120)
		if c.Name == "" {
			c.Name = roomName(c.ID)
		}
		chats = append(chats, c)
	}
	var fresh int
	_ = x.db.QueryRow(`SELECT COUNT(*) FROM msgs WHERE chat=? AND mine=0 AND seen=0 AND at>?`, statusRoom, now-int64(statusTTL.Seconds())).Scan(&fresh)
	return map[string]any{"version": version, "chats": chats, "status": fresh, "faces": x.knownFaces()}, rows.Err()
}

func roomName(id string) string {
	user, server, _ := strings.Cut(id, "@")
	switch server {
	case types.GroupServer:
		return "Grup"
	case types.DefaultUserServer:
		return "+" + user
	}
	return "Tanpa nama"
}

const msgColumns = `n,id,sender,who,mine,bot,cmd,at,kind,text,name,mime,size,secs,w,h,bg,thumb,quote,quotewho,quotetext,file,state,del,edited,seen,wave`

func scanMsg(rows interface{ Scan(...any) error }) (msgRow, error) {
	var m msgRow
	var thumb, wave []byte
	err := rows.Scan(&m.N, &m.ID, &m.Sender, &m.Who, &m.Mine, &m.ByBot, &m.Cmd, &m.At, &m.Kind, &m.Text, &m.Name, &m.Mime, &m.Size, &m.Secs, &m.W, &m.H, &m.Bg, &thumb,
		&m.Quote, &m.QuoteWho, &m.QuoteText, &m.File, &m.State, &m.Del, &m.Edited, &m.Seen, &wave)
	if len(thumb) > 0 {
		m.Thumb = base64.StdEncoding.EncodeToString(thumb)
	}
	if len(wave) > 0 {
		m.Wave = base64.StdEncoding.EncodeToString(wave)
	}
	return m, err
}

func (x *inbox) messages(room string, limit int, known int64) (any, error) {
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, inboxPerChat+100)
	x.mu.Lock()
	version := x.rooms[room]
	x.mu.Unlock()
	if known > 0 && known == version {
		return map[string]any{"same": true, "version": version}, nil
	}
	rows, err := x.db.Query(`SELECT `+msgColumns+` FROM msgs WHERE chat=? AND (gone=0 OR gone>?) ORDER BY at DESC, n DESC LIMIT ?`, room, time.Now().Unix(), limit+1)
	if err != nil {
		return nil, err
	}
	msgs, at := []msgRow{}, map[string]int{}
	for rows.Next() {
		m, err := scanMsg(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		msgs = append(msgs, m)
	}
	rows.Close()
	more := len(msgs) > limit
	if more {
		msgs = msgs[:limit]
	}
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
	for i, m := range msgs {
		at[m.ID] = i
	}
	if rows, err := x.db.Query(`SELECT id,emoji,who FROM reacts WHERE chat=?`, room); err == nil {
		for rows.Next() {
			var id string
			var r reactRow
			if rows.Scan(&id, &r.Emoji, &r.Who) == nil {
				if i, ok := at[id]; ok {
					msgs[i].Reacts = append(msgs[i].Reacts, r)
				}
			}
		}
		rows.Close()
	}
	return map[string]any{"version": version, "msgs": msgs, "more": more}, nil
}

type statusRow struct {
	Who    string   `json:"who"`
	Mine   bool     `json:"mine,omitempty"`
	At     int64    `json:"at"`
	Fresh  int      `json:"fresh"`
	Chat   string   `json:"chat"` // obrolan untuk membalasnya
	Status []msgRow `json:"items"`
}

func (x *inbox) statuses(b *bot) (any, error) {
	rows, err := x.db.Query(`SELECT `+msgColumns+` FROM msgs WHERE chat=? AND at>? ORDER BY at, n`, statusRoom, time.Now().Add(-statusTTL).Unix())
	if err != nil {
		return nil, err
	}
	var msgs []msgRow
	for rows.Next() {
		m, err := scanMsg(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		msgs = append(msgs, m)
	}
	rows.Close()
	people, at := []*statusRow{}, map[string]*statusRow{}
	for _, m := range msgs {
		key := m.Sender
		if j, err := types.ParseJID(m.Sender); err == nil && b != nil {
			key = b.person1(j).String()
		}
		if m.Mine {
			key = "aku"
		}
		s := at[key]
		if s == nil {
			s = &statusRow{Mine: m.Mine, Chat: key}
			at[key] = s
			people = append(people, s)
		}
		s.Who, s.At = m.Who, m.At
		if !m.Seen && !m.Mine {
			s.Fresh++
		}
		s.Status = append(s.Status, m)
	}
	sort.SliceStable(people, func(i, j int) bool {
		a, b := people[i], people[j]
		if a.Mine != b.Mine {
			return a.Mine
		}
		if (a.Fresh > 0) != (b.Fresh > 0) {
			return a.Fresh > 0
		}
		return a.At > b.At
	})
	return map[string]any{"people": people}, nil
}

// open menandai obrolan atau status sudah dilihat di sini. Tanda dibaca baru dikirim ke orangnya bila dinyalakan.
func (x *inbox) open(room, id string, b *bot) {
	type sender struct{ jid string }
	unread := map[sender][]types.MessageID{}
	last := time.Now()
	x.mu.Lock()
	if room == statusRoom {
		var who string
		if x.db.QueryRow(`SELECT sender FROM msgs WHERE chat=? AND id=? AND mine=0 AND seen=0`, room, id).Scan(&who) == nil {
			unread[sender{who}] = []types.MessageID{id}
			x.exec(`UPDATE msgs SET seen=1 WHERE chat=? AND id=?`, room, id)
			x.changed(room)
		}
	} else {
		var count int
		var seen int64
		if x.db.QueryRow(`SELECT unread, seen FROM chats WHERE jid=?`, room).Scan(&count, &seen) == nil && count > 0 {
			rows, err := x.db.Query(`SELECT id, sender FROM msgs WHERE chat=? AND mine=0 AND at>=? ORDER BY at DESC, n DESC LIMIT ?`, room, seen, min(count, 100))
			if err == nil {
				for rows.Next() {
					var id, who string
					if rows.Scan(&id, &who) == nil {
						unread[sender{who}] = append(unread[sender{who}], id)
					}
				}
				rows.Close()
			}
			x.exec(`UPDATE chats SET unread=0, seen=? WHERE jid=?`, last.Unix(), room)
			x.version.Add(1)
		}
	}
	x.mu.Unlock()
	if b == nil || !cfg().ChatRead || b.line == nil || b.line.markRead == nil {
		return
	}
	chat, err := x.address(room)
	if err != nil {
		return
	}
	for s, ids := range unread {
		who, err := types.ParseJID(s.jid)
		if err == nil {
			err = b.line.markRead(ids, last, chat, who)
		}
		if err != nil {
			logs.add("Tanda dibaca gagal dikirim, " + err.Error())
		}
	}
}

// address mengembalikan alamat asli obrolannya untuk mengirim.
func (x *inbox) address(room string) (types.JID, error) {
	if room == statusRoom {
		return types.StatusBroadcastJID, nil
	}
	raw := ""
	_ = x.db.QueryRow(`SELECT raw FROM chats WHERE jid=?`, room).Scan(&raw)
	if raw == "" {
		raw = room
	}
	j, err := types.ParseJID(raw)
	if err == nil && (j.User == "" || j.Server != types.DefaultUserServer && j.Server != types.GroupServer && j.Server != types.HiddenUserServer) {
		err = errors.New("alamat obrolan tidak dikenal")
	}
	return j, err
}

type stored struct {
	msgRow
	raw []byte
}

func (x *inbox) find(room, id string) (stored, error) {
	var s stored
	m, err := scanMsg(x.db.QueryRow(`SELECT `+msgColumns+` FROM msgs WHERE chat=? AND id=?`, room, id))
	if err != nil {
		return s, userError("Pesannya sudah tidak ada.")
	}
	s.msgRow = m
	err = x.db.QueryRow(`SELECT raw FROM msgs WHERE chat=? AND id=?`, room, id).Scan(&s.raw)
	return s, err
}

func (s stored) message() *waE2E.Message {
	m := &waE2E.Message{}
	if len(s.raw) == 0 || proto.Unmarshal(s.raw, m) != nil {
		return &waE2E.Message{Conversation: proto.String(s.Text)}
	}
	return m
}

// quoting menyusun keterangan kutipan dan pesan sementara.
func (b *bot) quoting(a chatArgs) (*waE2E.ContextInfo, error) {
	x := b.view
	var expiry uint32
	_ = x.db.QueryRow(`SELECT expiry FROM chats WHERE jid=?`, a.Chat).Scan(&expiry)
	ci := &waE2E.ContextInfo{}
	if expiry > 0 {
		ci.Expiration = proto.Uint32(expiry)
	}
	if a.Quote != "" {
		from := a.Chat
		if a.QuoteIn == statusRoom {
			from = statusRoom
			ci.RemoteJID = proto.String(types.StatusBroadcastJID.String())
		}
		q, err := x.find(from, a.Quote)
		if err != nil {
			return nil, err
		}
		ci.StanzaID, ci.Participant, ci.QuotedMessage = proto.String(q.ID), proto.String(q.Sender), q.message()
	}
	if ci.Expiration == nil && ci.StanzaID == nil {
		return nil, nil
	}
	return ci, nil
}

// deliverChat mengirim pesan yang ditulis pemilik dari aplikasi. Pesan ini diperlakukan sama seperti yang diketik di
// WhatsApp, jadi !ai dan perintah lain juga jalan dari sini.
func (b *bot) deliverChat(ctx context.Context, room string, m *waE2E.Message) (any, error) {
	to, err := b.view.address(room)
	if err != nil {
		return nil, err
	}
	res, err := b.wa.SendMessage(ctx, to, m)
	if err != nil {
		logs.add("Pesan dari tampilan Chat gagal terkirim, " + err.Error())
		return nil, userError("Pesannya gagal terkirim. Cek sambungan internetnya, lalu coba lagi.")
	}
	info := b.recordSent(to, res.ID, m, 0)
	b.handle(&events.Message{Info: info, Message: m})
	return map[string]any{"id": res.ID}, nil
}

func (b *bot) chatSend(ctx context.Context, a chatArgs) (any, error) {
	text := strings.TrimSpace(a.Text)
	if text == "" {
		return nil, userError("Pesannya masih kosong.")
	}
	ci, err := b.quoting(a)
	if err != nil {
		return nil, err
	}
	m := &waE2E.Message{Conversation: proto.String(text)}
	if ci != nil {
		m = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String(text), ContextInfo: ci}}
	}
	return b.deliverChat(ctx, a.Chat, m)
}

func (b *bot) chatSendFile(ctx context.Context, a chatArgs) (any, error) {
	// Hanya berkas yang baru dipilih di aplikasi yang boleh dikirim.
	path := filepath.Join(b.view.dir, "kirim", filepath.Base(a.File))
	defer os.Remove(path)
	stat, err := os.Stat(path)
	if err != nil || stat.IsDir() {
		return nil, userError("Berkasnya tidak ditemukan. Pilih lagi ya.")
	}
	if stat.Size() > attachMost {
		return nil, userError("Berkasnya terlalu besar, batasnya 64 MB.")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ci, err := b.quoting(a)
	if err != nil {
		return nil, err
	}
	mime, _, _ := strings.Cut(a.Mime, ";")
	kind, m := whatsmeow.MediaDocument, &waE2E.Message{}
	switch {
	case mime == "image/jpeg" || mime == "image/png":
		kind = whatsmeow.MediaImage
	case mime == "video/mp4":
		kind = whatsmeow.MediaVideo
	case strings.HasPrefix(mime, "audio/"):
		kind = whatsmeow.MediaAudio
	}
	up, err := b.upload(ctx, data, kind)
	if err != nil {
		return nil, err
	}
	var caption *string
	if s := strings.TrimSpace(a.Text); s != "" {
		caption = proto.String(s)
	}
	size := proto.Uint64(uint64(len(data)))
	switch kind {
	case whatsmeow.MediaImage:
		v := &waE2E.ImageMessage{URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256,
			FileLength: size, Mimetype: proto.String(mime), Caption: caption, ContextInfo: ci}
		if f, err := os.Open(path); err == nil {
			if c, _, err := image.DecodeConfig(f); err == nil {
				v.Width, v.Height = proto.Uint32(uint32(c.Width)), proto.Uint32(uint32(c.Height))
			}
			f.Close()
		}
		if thumb, err := b.host.Thumbnail(data); err == nil && len(thumb) > 0 {
			v.JPEGThumbnail = thumb
		}
		m.ImageMessage = v
	case whatsmeow.MediaVideo:
		m.VideoMessage = &waE2E.VideoMessage{URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256,
			FileLength: size, Mimetype: proto.String(mime), Caption: caption, ContextInfo: ci}
	case whatsmeow.MediaAudio:
		m.AudioMessage = &waE2E.AudioMessage{URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256,
			FileLength: size, Mimetype: proto.String(mime), ContextInfo: ci}
	default:
		if mime == "" {
			mime = "application/octet-stream"
		}
		name := clip(strings.TrimSpace(a.Name), 120)
		if name == "" {
			name = "berkas"
		}
		m.DocumentMessage = &waE2E.DocumentMessage{URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256,
			FileLength: size, Mimetype: proto.String(mime), FileName: proto.String(name), Title: proto.String(name), Caption: caption, ContextInfo: ci}
	}
	return b.deliverChat(ctx, a.Chat, m)
}

func (b *bot) chatReact(ctx context.Context, a chatArgs) error {
	s, err := b.view.find(a.Chat, a.ID)
	if err != nil {
		return err
	}
	to, err := b.view.address(a.Chat)
	if err != nil {
		return err
	}
	who, err := types.ParseJID(s.Sender)
	if err != nil {
		return err
	}
	m := b.wa.BuildReaction(to, who, s.ID, a.Emoji)
	if _, err := b.wa.SendMessage(ctx, to, m); err != nil {
		return userError("Reaksinya gagal terkirim, coba lagi.")
	}
	b.recordSent(to, "", m, 0)
	return nil
}

// chatRevoke menarik pesan bot atau pesan sendiri untuk semua orang.
func (b *bot) chatRevoke(ctx context.Context, a chatArgs) error {
	s, err := b.view.find(a.Chat, a.ID)
	if err != nil {
		return err
	}
	if s.Del > 0 {
		return userError("Pesan ini memang sudah dihapus.")
	}
	if !s.Mine {
		return userError("Cuma pesan bot atau pesanmu sendiri yang bisa ditarik.")
	}
	to, err := b.view.address(a.Chat)
	if err != nil {
		return err
	}
	m := b.line.revoke(to, types.EmptyJID, s.ID)
	if _, err := b.wa.SendMessage(ctx, to, m); err != nil {
		return userError("Pesannya gagal ditarik, coba lagi.")
	}
	b.view.revoked(a.Chat, s.ID, "")
	return nil
}

// chatOlder meminta pesan yang lebih lama ke HP utama. Jawabannya datang belakangan.
func (b *bot) chatOlder(room string) error {
	x := b.view
	to, err := x.address(room)
	if err != nil {
		return err
	}
	var a anchor
	var at int64
	from := []anchor{}
	if x.db.QueryRow(`SELECT id,mine,at FROM msgs WHERE chat=? ORDER BY at, n LIMIT 1`, room).Scan(&a.ID, &a.Mine, &at) == nil {
		from = append(from, a)
	} else {
		var saved string
		_ = x.db.QueryRow(`SELECT anchors FROM chats WHERE jid=?`, room).Scan(&saved)
		_ = json.Unmarshal([]byte(saved), &from)
		at = b.now().Unix()
	}
	if len(from) == 0 {
		return userError("Belum ada pesan yang dikenal dari chat ini, jadi pesan lamanya belum bisa diminta.")
	}
	for _, a := range from {
		info := &types.MessageInfo{ID: a.ID, Timestamp: time.Unix(at, 0), MessageSource: types.MessageSource{Chat: to, IsFromMe: a.Mine}}
		if err := b.line.older(info, 50); err != nil {
			logs.add("Pesan lama gagal diminta, " + err.Error())
			return userError("Pesan lama gagal diminta. Coba lagi sebentar.")
		}
	}
	return nil
}

var fetching sync.Map

// chatDownload mengunduh satu media, hanya saat diminta.
func (b *bot) chatDownload(ctx context.Context, room, id string) (any, error) {
	x := b.view
	key := room + "|" + id
	lock, _ := fetching.LoadOrStore(key, &sync.Mutex{})
	lock.(*sync.Mutex).Lock()
	defer func() { lock.(*sync.Mutex).Unlock(); fetching.Delete(key) }()
	s, err := x.find(room, id)
	if err != nil {
		return nil, err
	}
	folder := filepath.Join(x.dir, "media")
	if s.File != "" {
		if _, err := os.Stat(filepath.Join(folder, s.File)); err == nil {
			return map[string]any{"file": s.File}, nil
		}
	}
	m := s.message()
	file := downloadable(m)
	if file == nil {
		return nil, userError("Pesan ini tidak punya media.")
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(key))
	name := hex.EncodeToString(sum[:16]) + "." + extFor(s.Mime, s.Name)
	path := filepath.Join(folder, name)
	defer os.Remove(path + ".part")
	err = b.fetchTo(ctx, file, path+".part")
	var gone whatsmeow.DownloadHTTPError
	if errors.As(err, &gone) && b.line.retry != nil {
		// Berkasnya sudah dibuang server. HP yang masih menyimpannya diminta mengunggah lagi.
		who, _ := types.ParseJID(s.Sender)
		chat, e := x.address(room)
		if e == nil {
			var fresh string
			fresh, e = b.line.retry(&types.MessageInfo{ID: id, MessageSource: types.MessageSource{Chat: chat, Sender: who, IsFromMe: s.Mine, IsGroup: chat.Server == types.GroupServer || room == statusRoom}}, file.GetMediaKey())
			if e == nil {
				setPath(m, fresh)
				err = b.fetchTo(ctx, file, path+".part")
			}
		}
		if e != nil {
			return nil, userError("Medianya sudah dihapus dari server WhatsApp. Buka lewat HP utama kalau masih ada di sana.")
		}
	}
	if err != nil {
		logs.add("Media gagal diunduh, " + err.Error())
		return nil, userError("Medianya gagal diunduh. Coba lagi ya.")
	}
	if err := os.Rename(path+".part", path); err != nil {
		return nil, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.exec(`UPDATE msgs SET file=? WHERE chat=? AND id=?`, name, room, id) == 0 {
		x.drop(name) // keburu hilang saat sedang diunduh, misalnya status yang dihapus
		return nil, userError("Pesannya sudah tidak ada.")
	}
	x.changed(room)
	return map[string]any{"file": name}, nil
}

func (b *bot) fetchTo(ctx context.Context, m whatsmeow.DownloadableMessage, path string) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	return b.line.fetch(ctx, m, f)
}

func downloadable(m *waE2E.Message) whatsmeow.DownloadableMessage {
	switch {
	case m.ImageMessage != nil:
		return m.ImageMessage
	case m.VideoMessage != nil:
		return m.VideoMessage
	case m.AudioMessage != nil:
		return m.AudioMessage
	case m.DocumentMessage != nil:
		return m.DocumentMessage
	case m.StickerMessage != nil:
		return m.StickerMessage
	}
	return nil
}

func setPath(m *waE2E.Message, path string) {
	switch {
	case m.ImageMessage != nil:
		m.ImageMessage.DirectPath = &path
	case m.VideoMessage != nil:
		m.VideoMessage.DirectPath = &path
	case m.AudioMessage != nil:
		m.AudioMessage.DirectPath = &path
	case m.DocumentMessage != nil:
		m.DocumentMessage.DirectPath = &path
	case m.StickerMessage != nil:
		m.StickerMessage.DirectPath = &path
	}
}

var mediaExt = map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp", "image/gif": "gif", "video/mp4": "mp4", "video/3gpp": "3gp", "video/quicktime": "mov", "video/webm": "webm",
	"audio/ogg": "ogg", "audio/mpeg": "mp3", "audio/mp4": "m4a", "audio/aac": "aac", "audio/wav": "wav", "audio/x-wav": "wav", "application/pdf": "pdf"}

// extFor memilih akhiran berkas, hanya huruf dan angka.
func extFor(mime, name string) string {
	mime, _, _ = strings.Cut(strings.ToLower(mime), ";")
	if e := mediaExt[strings.TrimSpace(mime)]; e != "" {
		return e
	}
	e := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	for _, c := range e {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return "bin"
		}
	}
	if e == "" || len(e) > 5 {
		return "bin"
	}
	return e
}

func (x *inbox) removeFile(room, id string) error {
	s, err := x.find(room, id)
	if err != nil {
		return err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.drop(s.File)
	x.exec(`UPDATE msgs SET file='' WHERE chat=? AND id=?`, room, id)
	x.changed(room)
	return nil
}

func (x *inbox) clearMedia() {
	x.mu.Lock()
	defer x.mu.Unlock()
	_ = os.RemoveAll(filepath.Join(x.dir, "media"))
	_ = os.RemoveAll(filepath.Join(x.dir, "kirim"))
	x.exec(`UPDATE msgs SET file='' WHERE file<>''`)
	v := x.version.Add(1)
	for room := range x.rooms {
		x.rooms[room] = v
	}
}

func folderSize(path string) (size int64, files int) {
	list, _ := os.ReadDir(path)
	for _, e := range list {
		if i, err := e.Info(); err == nil && !e.IsDir() {
			size += i.Size()
			files++
		}
	}
	return
}

func (x *inbox) usage() any {
	media, files := folderSize(filepath.Join(x.dir, "media"))
	var text int64
	for _, s := range []string{"chat.db", "chat.db-wal"} {
		if i, err := os.Stat(filepath.Join(x.dir, s)); err == nil {
			text += i.Size()
		}
	}
	var count int64
	_ = x.db.QueryRow(`SELECT COUNT(*) FROM msgs`).Scan(&count)
	faces, _ := folderSize(filepath.Join(x.dir, "foto"))
	return map[string]any{"media": media, "files": files, "text": text + faces, "messages": count}
}

// people adalah kontak dan grup untuk memulai chat baru. Nama di kontak HP selalu didahulukan.
func (x *inbox) people(b *bot) any {
	out, saved, me := []chatRow{}, b.savedNames(), ""
	if b != nil {
		if pn, _ := b.ownIDs(); pn.User != "" {
			me = pn.ToNonAD().String()
		}
	}
	if rows, err := x.db.Query(`SELECT jid,name FROM chats WHERE jid<>?`, statusRoom); err == nil {
		for rows.Next() {
			var c chatRow
			if rows.Scan(&c.ID, &c.Name) != nil {
				continue
			}
			if name := saved[c.ID]; name != "" {
				c.Name = name
				delete(saved, c.ID)
			}
			if c.Name != "" {
				c.Group = strings.HasSuffix(c.ID, "@"+types.GroupServer)
				out = append(out, c)
			}
		}
		rows.Close()
	}
	for id, name := range saved {
		out = append(out, chatRow{ID: id, Name: name})
	}
	sort.Slice(out, func(i, j int) bool {
		a, z := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		return a < z || a == z && out[i].ID < out[j].ID
	})
	return map[string]any{"people": out, "often": x.often(5), "me": me}
}

// learnGroups mengambil nama semua grup sekali saat tersambung.
func (b *bot) learnGroups() {
	if b.view == nil || b.line == nil || b.line.groups == nil {
		return
	}
	list, err := b.line.groups()
	if err != nil {
		logs.add("Nama grup gagal diambil, " + err.Error())
		return
	}
	for _, g := range list {
		b.view.mu.Lock()
		b.ensure(g.JID.ToNonAD().String(), g.JID)
		b.view.mu.Unlock()
		b.view.rename(g.JID, g.Name)
	}
}

func (x *inbox) rename(j types.JID, name string) {
	if name = strings.Join(strings.Fields(name), " "); name == "" || j.User == "" {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.exec(`INSERT OR IGNORE INTO chats(jid,raw) VALUES(?,?)`, j.ToNonAD().String(), j.ToNonAD().String())
	if x.exec(`UPDATE chats SET name=? WHERE jid=? AND name<>?`, clip(name, 100), j.ToNonAD().String(), clip(name, 100)) > 0 {
		x.version.Add(1)
	}
}

// chatEvent menerima kabar lain yang dipakai tampilan Chat.
func (b *bot) chatEvent(evt any, parse func(types.JID, *webMessage) (*events.Message, error)) {
	x := b.view
	if x == nil {
		return
	}
	set := func(j types.JID, column string, value int64) {
		room := b.roomKey(types.MessageInfo{MessageSource: types.MessageSource{Chat: j}})
		x.mu.Lock()
		defer x.mu.Unlock()
		if x.exec(`UPDATE chats SET `+column+`=? WHERE jid=?`, value, room) > 0 {
			x.version.Add(1)
		}
	}
	switch v := evt.(type) {
	case *events.Receipt:
		b.receipt(v)
	case *events.GroupInfo:
		if v.Name != nil {
			x.rename(v.JID, v.Name.Name)
		}
		b.groupNews(v)
	case *events.Picture:
		b.faceChanged(v.JID)
	case *events.CallOffer:
		video := false
		if v.Data != nil {
			_, video = v.Data.GetOptionalChildByTag("video")
		}
		b.called(v.BasicCallMeta, video)
	case *events.CallOfferNotice:
		b.called(v.BasicCallMeta, v.Media == "video")
	case *events.JoinedGroup:
		x.rename(v.JID, v.Name)
	case *events.Contact:
		if !v.FromFullSync {
			b.learnNames()
		}
	case *events.AppStateSyncComplete:
		b.learnNames()
	case *events.Pin:
		set(v.JID, "pinned", int64(flagInt(v.Action.GetPinned())))
	case *events.Archive:
		set(v.JID, "archived", int64(flagInt(v.Action.GetArchived())))
	case *events.Mute:
		until := int64(0)
		if v.Action.GetMuted() {
			if until = v.Action.GetMuteEndTimestamp() / 1000; until <= 0 {
				until = 1 << 40
			}
		}
		set(v.JID, "muted", until)
	case *events.MarkChatAsRead:
		if v.Action.GetRead() {
			set(v.JID, "unread", 0)
		}
	case *events.DeleteForMe:
		room := b.roomKey(types.MessageInfo{MessageSource: types.MessageSource{Chat: v.ChatJID}})
		x.mu.Lock()
		x.remove(`chat=? AND id=?`, room, v.MessageID)
		x.changed(room)
		x.mu.Unlock()
	case *events.ClearChat, *events.DeleteChat:
		j := types.EmptyJID
		if c, ok := v.(*events.ClearChat); ok {
			j = c.JID
		} else if c, ok := v.(*events.DeleteChat); ok {
			j = c.JID
		}
		room := b.roomKey(types.MessageInfo{MessageSource: types.MessageSource{Chat: j}})
		x.mu.Lock()
		x.remove(`chat=?`, room)
		x.exec(`UPDATE chats SET unread=0 WHERE jid=?`, room)
		if _, ok := v.(*events.DeleteChat); ok {
			x.exec(`UPDATE chats SET at=0, rank=-1 WHERE jid=?`, room)
		}
		x.changed(room)
		x.mu.Unlock()
	case *events.HistorySync:
		b.history(v, parse)
	}
}

// history mengisi chat dari riwayat yang dikirim HP utama, saat baru ditautkan atau saat pesan lama diminta.
func (b *bot) history(v *events.HistorySync, parse func(types.JID, *webMessage) (*events.Message, error)) {
	x := b.view
	asked := v.Data.GetSyncType() == historyOnDemand
	if asked {
		b.answered.Add(1)
	}
	total := 0
	for _, c := range v.Data.GetConversations() {
		j, err := types.ParseJID(c.GetID())
		if err != nil {
			continue
		}
		msgs := append([]*waHistorySync.HistorySyncMsg{}, c.GetMessages()...)
		sort.SliceStable(msgs, func(i, k int) bool {
			return msgs[i].GetMessage().GetMessageTimestamp() > msgs[k].GetMessage().GetMessageTimestamp()
		})
		if !asked && len(msgs) > inboxHistory {
			msgs = msgs[:inboxHistory] // yang terbaru saja
		}
		// Pasangan LID dan nomornya mungkin belum sempat tersimpan saat riwayatnya datang.
		pn, _ := types.ParseJID(c.GetPnJID())
		for _, m := range msgs {
			if e, err := parse(j, m.GetMessage()); err == nil {
				if j.Server == types.HiddenUserServer && pn.User != "" {
					e.Info.SenderAlt, e.Info.RecipientAlt = pn, pn
				}
				b.record(e, false)
				total++
			}
		}
		if asked {
			continue
		}
		if j.Server == types.GroupServer {
			x.rename(j, c.GetName())
		}
		room := b.roomKey(types.MessageInfo{MessageSource: types.MessageSource{Chat: j, SenderAlt: pn}})
		x.mu.Lock()
		x.exec(`UPDATE chats SET unread=?, archived=?, pinned=?, expiry=? WHERE jid=?`, c.GetUnreadCount(), flagInt(c.GetArchived()), flagInt(c.GetPinned() > 0), c.GetEphemeralExpiration(), room)
		x.mu.Unlock()
	}
	for _, m := range v.Data.GetStatusV3Messages() {
		if e, err := parse(types.StatusBroadcastJID, m); err == nil {
			b.record(e, false)
		}
	}
	x.mu.Lock()
	x.tidy(b.now())
	x.version.Add(1)
	x.mu.Unlock()
	if total > 0 {
		logs.add("Riwayat chat masuk ke tampilan Chat")
	}
}

var (
	retryMu   sync.Mutex
	retryWait = map[types.MessageID]chan *events.MediaRetry{}
)

// retryArrived meneruskan jawaban unggah ulang ke yang menunggunya.
func retryArrived(v *events.MediaRetry) {
	retryMu.Lock()
	ch := retryWait[v.MessageID]
	retryMu.Unlock()
	if ch != nil {
		select {
		case ch <- v:
		default:
		}
	}
}

// askRetry meminta HP pengirim mengunggah medianya lagi, lalu mengembalikan alamat barunya.
func askRetry(cli *whatsmeow.Client, info *types.MessageInfo, key []byte) (string, error) {
	ch := make(chan *events.MediaRetry, 1)
	retryMu.Lock()
	retryWait[info.ID] = ch
	retryMu.Unlock()
	defer func() {
		retryMu.Lock()
		delete(retryWait, info.ID)
		retryMu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if err := cli.SendMediaRetryReceipt(ctx, info, key); err != nil {
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case v := <-ch:
		out, err := whatsmeow.DecryptMediaRetryNotification(v, key)
		if err != nil {
			return "", err
		}
		if out.GetResult() != waMmsRetry.MediaRetryNotification_SUCCESS || out.GetDirectPath() == "" {
			return "", errors.New("medianya tidak diunggah lagi")
		}
		return out.GetDirectPath(), nil
	}
}
