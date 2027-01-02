package engine

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Isi tampilan Chat di aplikasi. Yang disimpan hanya tulisannya dan keterangan medianya. Foto, video, dan berkas
// baru diunduh saat tombolnya ditekan. Semuanya tinggal di HP ini dan terpisah dari ingatan bot.

const (
	statusRoom   = "status"
	inboxPerChat = 1000 // pesan yang disimpan tiap obrolan
	inboxHistory = 100  // pesan lama tiap obrolan saat baru ditautkan
	inboxTotal   = 60000
	statusTTL    = 24 * time.Hour
	thumbMost    = 30 << 10
)

const inboxSchema = `
CREATE TABLE IF NOT EXISTS chats(
	jid TEXT PRIMARY KEY, raw TEXT NOT NULL DEFAULT '', name TEXT NOT NULL DEFAULT '', at INTEGER NOT NULL DEFAULT 0,
	unread INTEGER NOT NULL DEFAULT 0, seen INTEGER NOT NULL DEFAULT 0, pinned INTEGER NOT NULL DEFAULT 0,
	archived INTEGER NOT NULL DEFAULT 0, muted INTEGER NOT NULL DEFAULT 0, bot INTEGER NOT NULL DEFAULT 0, expiry INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS msgs(
	n INTEGER PRIMARY KEY, chat TEXT NOT NULL, id TEXT NOT NULL, sender TEXT NOT NULL DEFAULT '', who TEXT NOT NULL DEFAULT '',
	mine INTEGER NOT NULL DEFAULT 0, bot INTEGER NOT NULL DEFAULT 0, cmd TEXT NOT NULL DEFAULT '', at INTEGER NOT NULL,
	kind TEXT NOT NULL, text TEXT NOT NULL DEFAULT '', name TEXT NOT NULL DEFAULT '', mime TEXT NOT NULL DEFAULT '',
	size INTEGER NOT NULL DEFAULT 0, secs INTEGER NOT NULL DEFAULT 0, w INTEGER NOT NULL DEFAULT 0, h INTEGER NOT NULL DEFAULT 0,
	bg INTEGER NOT NULL DEFAULT 0, thumb BLOB, raw BLOB, quote TEXT NOT NULL DEFAULT '', quotewho TEXT NOT NULL DEFAULT '',
	quotetext TEXT NOT NULL DEFAULT '', file TEXT NOT NULL DEFAULT '', state INTEGER NOT NULL DEFAULT 0,
	gone INTEGER NOT NULL DEFAULT 0, seen INTEGER NOT NULL DEFAULT 0, del INTEGER NOT NULL DEFAULT 0, edited INTEGER NOT NULL DEFAULT 0,
	UNIQUE(chat, id));
CREATE INDEX IF NOT EXISTS msgs_at ON msgs(chat, at, n);
CREATE TABLE IF NOT EXISTS reacts(chat TEXT NOT NULL, id TEXT NOT NULL, sender TEXT NOT NULL, who TEXT NOT NULL, emoji TEXT NOT NULL, PRIMARY KEY(chat, id, sender));
CREATE TABLE IF NOT EXISTS faces(jid TEXT PRIMARY KEY, file TEXT NOT NULL, at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS meta(k TEXT PRIMARY KEY, v TEXT NOT NULL);
`

// Kolom yang menyusul sesudah versi pertama. Kalau sudah ada, perintahnya gagal dan diabaikan.
var inboxLater = []string{
	`ALTER TABLE chats ADD COLUMN rank INTEGER NOT NULL DEFAULT 0`,  // urutan dari sesi WhatsApp, minus satu berarti dihapus
	`ALTER TABLE chats ADD COLUMN anchors TEXT NOT NULL DEFAULT ''`, // pesan yang dikenal sesi, dipakai untuk meminta riwayat
	`ALTER TABLE msgs ADD COLUMN wave BLOB`,                         // tinggi rendah pesan suara, untuk digambar
}

type inbox struct {
	mu      sync.Mutex // satu penulis pada satu waktu
	db      *sql.DB
	dir     string
	version atomic.Int64 // berubah setiap ada yang baru, supaya halaman tahu kapan menyegarkan
	news    atomic.Int64 // pesan baru sejak dirapikan terakhir

	rooms map[string]int64 // versi terakhir tiap obrolan
	early map[string]int   // tanda terima yang datang sebelum pesannya tercatat
}

var (
	inboxMu sync.Mutex
	inboxes = map[string]*inbox{}
)

// openInbox membuka penyimpanan chat. Bisa dibuka walau botnya sedang mati.
func openInbox(dir string) (*inbox, error) {
	inboxMu.Lock()
	defer inboxMu.Unlock()
	if x := inboxes[dir]; x != nil {
		return x, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", "file:"+filepath.Join(dir, "chat.db")+"?_auto_vacuum=incremental&_journal_mode=WAL&_synchronous=NORMAL&_busy_timeout=8000&_secure_delete=on")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if _, err := db.Exec(inboxSchema); err != nil {
		db.Close()
		return nil, err
	}
	fresh := false // kolom gelombang, yang terakhir di daftar, baru saja dibuat
	for _, q := range inboxLater {
		_, err := db.Exec(q)
		fresh = err == nil
	}
	x := &inbox{db: db, dir: dir, early: map[string]int{}, rooms: map[string]int64{}}
	if fresh {
		x.drawWaves()
	}
	x.version.Store(1)
	_ = os.RemoveAll(filepath.Join(dir, "kirim")) // berkas yang batal dikirim
	inboxes[dir] = x
	return x, nil
}

// changed menandai obrolan yang isinya berubah. Dipanggil dengan mu terkunci.
func (x *inbox) changed(room string) { x.rooms[room] = x.version.Add(1) }

// shrink mengembalikan ruang kosong ke penyimpanan HP.
func (x *inbox) shrink() {
	if rows, err := x.db.Query(`PRAGMA incremental_vacuum`); err == nil {
		for rows.Next() {
		}
		rows.Close()
	}
}

// exec menjalankan satu perubahan dan mencatat bila gagal. Kegagalan di sini tidak boleh mengganggu bot.
func (x *inbox) exec(q string, args ...any) int64 {
	res, err := x.db.Exec(q, args...)
	if err != nil {
		logs.add("Chat gagal disimpan, " + err.Error())
		return 0
	}
	n, _ := res.RowsAffected()
	return n
}

// line adalah kemampuan WhatsApp yang hanya dipakai tampilan Chat.
type line struct {
	contact  func(types.JID) types.ContactInfo
	contacts func() map[types.JID]types.ContactInfo
	settings func(types.JID) types.LocalChatSettings
	lookup   func(ctx context.Context, digits string) (types.JID, bool, error)
	create   func(whatsmeow.ReqCreateGroup) (*types.GroupInfo, error)
	groups   func() ([]*types.GroupInfo, error)
	known    func() []knownChat
	senderOf func(chat, id string) string
	picture  portrait
	decrypt  func(*events.Message) (*waE2E.Message, error)
	fetch    fetcher
	retry    func(*types.MessageInfo, []byte) (string, error)
	markRead func(ids []types.MessageID, at time.Time, chat, sender types.JID) error
	older    func(*types.MessageInfo, int) error
	revoke   func(chat, sender types.JID, id types.MessageID) *waE2E.Message
}

// roomKey menyatukan alamat LID dan nomor telepon supaya satu orang tidak punya dua obrolan.
func (b *bot) roomKey(info types.MessageInfo) string {
	chat := info.Chat.ToNonAD()
	switch chat.Server {
	case types.HiddenUserServer:
		if pn, lid := b.ownIDs(); chat.User == lid.User && pn.User != "" {
			return pn.ToNonAD().String()
		}
		alt := info.SenderAlt
		if info.IsFromMe {
			alt = info.RecipientAlt
		}
		if alt.Server != types.DefaultUserServer {
			alt = b.phoneOf(chat)
		}
		if alt.Server == types.DefaultUserServer && alt.User != "" {
			return alt.ToNonAD().String()
		}
	case types.BroadcastServer:
		if chat == types.StatusBroadcastJID {
			return statusRoom
		}
		if info.IsFromMe {
			return ""
		}
		info.Chat = info.Sender
		return b.roomKey(info)
	case types.NewsletterServer:
		return ""
	}
	return chat.String()
}

func (b *bot) person1(j types.JID) types.JID {
	j = j.ToNonAD()
	if j.Server == types.HiddenUserServer {
		if pn := b.phoneOf(j); pn.Server == types.DefaultUserServer && pn.User != "" {
			return pn.ToNonAD()
		}
	}
	return j
}

func (b *bot) isMe(j types.JID) bool {
	pn, lid := b.ownIDs()
	return j.User != "" && (j.User == pn.User && j.Server == types.DefaultUserServer || j.User == lid.User && j.Server == types.HiddenUserServer)
}

// nameOf memakai nama di kontak HP, lalu nama yang dipasang orangnya, lalu nomornya.
func (b *bot) nameOf(j types.JID, push string) string {
	if b.isMe(j) {
		return "Kamu"
	}
	j = b.person1(j)
	c := types.ContactInfo{}
	if b.line != nil && b.line.contact != nil {
		c = b.line.contact(j)
	}
	for _, s := range []string{c.FullName, c.FirstName, c.BusinessName, push, c.PushName} {
		if s = strings.Join(strings.Fields(s), " "); s != "" {
			return clip(s, 60)
		}
	}
	if j.Server == types.DefaultUserServer {
		return phoneText(j.User)
	}
	return "Tanpa nama"
}

// drawWaves mengisi gelombang pesan suara yang sudah tersimpan sebelum kolomnya ada.
func (x *inbox) drawWaves() {
	rows, err := x.db.Query(`SELECT n, raw FROM msgs WHERE kind IN('suara','audio') AND raw IS NOT NULL`)
	if err != nil {
		return
	}
	found := map[int64][]byte{}
	for rows.Next() {
		var n int64
		var raw []byte
		m := &waE2E.Message{}
		if rows.Scan(&n, &raw) == nil && proto.Unmarshal(raw, m) == nil {
			if w := m.GetAudioMessage().GetWaveform(); len(w) > 0 && len(w) <= 256 {
				found[n] = w
			}
		}
	}
	rows.Close()
	for n, w := range found {
		x.exec(`UPDATE msgs SET wave=? WHERE n=?`, w, n)
	}
}

// slip adalah satu pesan yang siap disimpan.
type slip struct {
	kind, text, name, mime string
	size                   uint64
	secs, w, h, bg         uint32
	thumb, raw, wave       []byte
}

var kindNames = map[string]string{"foto": "Foto", "video": "Video", "gif": "GIF", "suara": "Pesan suara", "audio": "Audio", "berkas": "Berkas", "stiker": "Stiker",
	"lokasi": "Lokasi", "kontak": "Kontak", "polling": "Polling", "sekali": "Sekali lihat", "lain": "Pesan lain", "tunggu": "Pesan belum bisa dibuka"}

// openLayers membuka bungkus yang tidak dibuka pustakanya saat pesannya dibuat sendiri atau dikutip.
func openLayers(m *waE2E.Message) *waE2E.Message {
	m = unwrap(m)
	for _, f := range []*waE2E.FutureProofMessage{m.GetLottieStickerMessage(), m.GetGroupMentionedMessage(), m.GetBotInvokeMessage(), m.GetPollCreationMessageV4(), m.GetAssociatedChildMessage()} {
		if f.GetMessage() != nil {
			return unwrap(f.GetMessage())
		}
	}
	return m
}

// describe menguraikan satu pesan. Jenis kosong berarti bukan pesan yang perlu ditampilkan.
func describe(m *waE2E.Message, once bool) slip {
	if once || viewOnce(m) {
		return slip{kind: "sekali", name: onceName(m)}
	}
	m = openLayers(m)
	e := slip{text: textOf(m)}
	keep := func(kind string, only *waE2E.Message, mime string, size uint64, thumb []byte) {
		e.kind, e.mime, e.size = kind, mime, size
		if len(thumb) <= thumbMost {
			e.thumb = thumb
		}
		e.raw, _ = proto.Marshal(only)
	}
	video := m.GetVideoMessage()
	if video == nil {
		video = m.GetPtvMessage()
	}
	poll := m.GetPollCreationMessage()
	for _, p := range []*waE2E.PollCreationMessage{m.GetPollCreationMessageV2(), m.GetPollCreationMessageV3(), m.GetPollCreationMessageV5(), m.GetPollCreationMessageV6()} {
		if poll == nil {
			poll = p
		}
	}
	switch {
	case m == nil:
	case m.ImageMessage != nil:
		v := proto.Clone(m.ImageMessage).(*waE2E.ImageMessage)
		thumb := v.JPEGThumbnail
		v.JPEGThumbnail, v.ContextInfo, v.Caption = nil, nil, nil
		keep("foto", &waE2E.Message{ImageMessage: v}, v.GetMimetype(), v.GetFileLength(), thumb)
		e.w, e.h = v.GetWidth(), v.GetHeight()
	case video != nil:
		v := proto.Clone(video).(*waE2E.VideoMessage)
		thumb, kind := v.JPEGThumbnail, "video"
		if v.GetGifPlayback() {
			kind = "gif"
		}
		v.JPEGThumbnail, v.ContextInfo, v.Caption = nil, nil, nil
		keep(kind, &waE2E.Message{VideoMessage: v}, v.GetMimetype(), v.GetFileLength(), thumb)
		e.w, e.h, e.secs = v.GetWidth(), v.GetHeight(), v.GetSeconds()
	case m.AudioMessage != nil:
		v := proto.Clone(m.AudioMessage).(*waE2E.AudioMessage)
		kind := "audio"
		if v.GetPTT() {
			kind = "suara"
		}
		v.ContextInfo = nil
		keep(kind, &waE2E.Message{AudioMessage: v}, v.GetMimetype(), v.GetFileLength(), nil)
		e.secs = v.GetSeconds()
		if w := v.GetWaveform(); len(w) <= 256 {
			e.wave = w
		}
	case m.DocumentMessage != nil:
		v := proto.Clone(m.DocumentMessage).(*waE2E.DocumentMessage)
		thumb := v.JPEGThumbnail
		v.JPEGThumbnail, v.ContextInfo, v.Caption = nil, nil, nil
		keep("berkas", &waE2E.Message{DocumentMessage: v}, v.GetMimetype(), v.GetFileLength(), thumb)
		if e.name = clip(strings.TrimSpace(v.GetFileName()), 120); e.name == "" {
			e.name = "Berkas"
		}
		if e.text == v.GetFileName() {
			e.text = ""
		}
	case m.StickerMessage != nil:
		v := proto.Clone(m.StickerMessage).(*waE2E.StickerMessage)
		v.PngThumbnail, v.ContextInfo = nil, nil
		keep("stiker", &waE2E.Message{StickerMessage: v}, v.GetMimetype(), v.GetFileLength(), nil)
	case m.LocationMessage != nil:
		v := m.LocationMessage
		e.kind, e.name = "lokasi", clip(strings.TrimSpace(v.GetName()+"\n"+v.GetAddress()), 300)
		e.text = mapLink(v.GetDegreesLatitude(), v.GetDegreesLongitude())
	case m.LiveLocationMessage != nil:
		v := m.LiveLocationMessage
		e.kind, e.name, e.text = "lokasi", "Lokasi terkini", mapLink(v.GetDegreesLatitude(), v.GetDegreesLongitude())
	case m.ContactMessage != nil:
		e.kind, e.text = "kontak", cardText(m.ContactMessage)
	case m.ContactsArrayMessage != nil:
		var all []string
		for _, c := range m.ContactsArrayMessage.GetContacts() {
			all = append(all, cardText(c))
		}
		e.kind, e.text = "kontak", strings.Join(all, "\n")
	case poll != nil:
		e.kind, e.text = "polling", poll.GetName()
		for _, o := range poll.GetOptions() {
			e.text += "\n• " + o.GetOptionName()
		}
	case e.text != "":
		e.kind, e.bg = "teks", m.GetExtendedTextMessage().GetBackgroundArgb()
	case buttonText(m) != "":
		e.kind, e.text = "teks", buttonText(m)
	case m.EventMessage != nil:
		e.kind, e.text = "teks", "Acara "+strings.TrimSpace(m.EventMessage.GetName()+"\n"+m.EventMessage.GetDescription())
	case m.GroupInviteMessage != nil:
		e.kind, e.text = "teks", "Undangan grup "+m.GroupInviteMessage.GetGroupName()
	case m.ProductMessage != nil || m.OrderMessage != nil || m.StickerPackMessage != nil || m.InvoiceMessage != nil || m.SendPaymentMessage != nil || m.RequestPaymentMessage != nil:
		e.kind = "lain"
	}
	if e.kind == "" && unusual(m) {
		e.kind = "lain"
	}
	e.text = clip(e.text, 20000)
	return e
}

func onceName(m *waE2E.Message) string {
	m = openLayers(m)
	switch {
	case m.GetImageMessage() != nil:
		return "Foto"
	case m.GetVideoMessage() != nil:
		return "Video"
	case m.GetAudioMessage() != nil:
		return "Pesan suara"
	}
	return "Media"
}

// Bagian pesan yang memang bukan obrolan, misalnya kunci grup, suara polling, dan sematan.
var quietFields = map[string]bool{"senderKeyDistributionMessage": true, "fastRatchetKeySenderKeyDistributionMessage": true, "messageContextInfo": true, "protocolMessage": true,
	"reactionMessage": true, "encReactionMessage": true, "pollUpdateMessage": true, "keepInChatMessage": true, "pinInChatMessage": true, "albumMessage": true, "messageHistoryBundle": true,
	"messageHistoryNotice": true, "encEventResponseMessage": true, "encCommentMessage": true, "secretEncryptedMessage": true, "placeholderMessage": true, "stickerSyncRmrMessage": true,
	"deviceSentMessage": true, "conversation": true, "extendedTextMessage": true}

// unusual menandai jenis pesan yang belum dikenal, supaya tetap ada tandanya di obrolan dan tidak hilang begitu saja.
func unusual(m *waE2E.Message) (yes bool) {
	if m == nil {
		return false
	}
	m.ProtoReflect().Range(func(f protoreflect.FieldDescriptor, _ protoreflect.Value) bool {
		yes = yes || !quietFields[f.JSONName()]
		return !yes
	})
	return yes
}

// unreadable mencatat pesan yang isinya tidak dikirim ke perangkat ini. Media sekali lihat selalu begitu, sengaja dari
// WhatsApp. Yang lain biasanya menyusul, lalu catatannya diganti isinya.
func (b *bot) unreadable(v *events.UndecryptableMessage) {
	if b.view == nil || v.DecryptFailMode == events.DecryptFailHide {
		return
	}
	room := b.roomKey(v.Info)
	if room == "" || room == statusRoom {
		return
	}
	e := slip{kind: "tunggu"}
	if v.UnavailableType == events.UnavailableTypeViewOnce {
		e = slip{kind: "sekali", name: map[string]string{"image": "Foto", "video": "Video", "ptt": "Pesan suara", "audio": "Pesan suara"}[v.Info.MediaType]}
		if e.name == "" {
			e.name = "Media"
		}
	}
	b.put(room, v.Info, &waE2E.Message{}, e, true, 0)
}

// called mencatat panggilan masuk.
func (b *bot) called(c types.BasicCallMeta, video bool) {
	from := c.CallCreator
	if from.User == "" {
		from = c.From
	}
	info := types.MessageInfo{ID: "panggilan-" + c.CallID, Timestamp: c.Timestamp, MessageSource: types.MessageSource{Chat: c.From.ToNonAD(), Sender: from.ToNonAD(), SenderAlt: c.CallCreatorAlt.ToNonAD()}}
	if c.GroupJID.User != "" {
		info.Chat, info.IsGroup = c.GroupJID, true
	}
	if b.view == nil || info.Chat.User == "" || b.isMe(from) {
		return
	}
	e := slip{kind: "panggilan", text: "Panggilan suara"}
	if video {
		e.text = "Panggilan video"
	}
	if room := b.roomKey(info); room != "" {
		b.put(room, info, &waE2E.Message{}, e, true, 0)
	}
}

// groupNews menulis perubahan anggota dan nama grup sebagai keterangan kecil.
func (b *bot) groupNews(v *events.GroupInfo) {
	names := func(list []types.JID) string {
		var out []string
		for i, j := range list {
			if i == 3 {
				out = append(out, fmt.Sprintf("%d lainnya", len(list)-3))
				break
			}
			n := b.nameOf(j, "")
			if n == "Tanpa nama" {
				n = "Seseorang"
			}
			out = append(out, n)
		}
		return strings.Join(out, ", ")
	}
	var lines []string
	if len(v.Join) > 0 {
		lines = append(lines, names(v.Join)+" bergabung")
	}
	if len(v.Leave) > 0 {
		lines = append(lines, names(v.Leave)+" keluar")
	}
	if len(v.Promote) > 0 {
		lines = append(lines, names(v.Promote)+" jadi admin")
	}
	if v.Name != nil && v.Name.Name != "" {
		lines = append(lines, "Nama grup diganti menjadi "+v.Name.Name)
	}
	if len(lines) == 0 {
		return
	}
	text := strings.Join(lines, "\n")
	info := types.MessageInfo{ID: fmt.Sprintf("info-%d-%x", v.Timestamp.UnixNano(), len(text)), Timestamp: v.Timestamp, MessageSource: types.MessageSource{Chat: v.JID, IsGroup: true}}
	b.put(v.JID.ToNonAD().String(), info, &waE2E.Message{}, slip{kind: "info", text: text}, false, 0)
}

func buttonText(m *waE2E.Message) string {
	for _, s := range []string{
		m.GetButtonsMessage().GetContentText(), m.GetListMessage().GetDescription(), m.GetTemplateMessage().GetHydratedTemplate().GetHydratedContentText(),
		m.GetInteractiveMessage().GetBody().GetText(), m.GetButtonsResponseMessage().GetSelectedDisplayText(), m.GetListResponseMessage().GetTitle(),
		m.GetTemplateButtonReplyMessage().GetSelectedDisplayText(), m.GetInteractiveResponseMessage().GetBody().GetText(),
	} {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

var reCardPhone = regexp.MustCompile(`(?m)^(?:item\d+\.)?TEL[^:\n]*:([+\d][\d \-()]{4,24})`)

func cardText(c *waE2E.ContactMessage) string {
	s := strings.TrimSpace(c.GetDisplayName())
	if m := reCardPhone.FindStringSubmatch(c.GetVcard()); m != nil {
		s = strings.TrimSpace(s + "\n" + strings.TrimSpace(m[1]))
	}
	return s
}

// record mencatat satu pesan yang lewat. live berarti pesan baru, bukan dari riwayat.
func (b *bot) record(v *events.Message, live bool) {
	x := b.view
	if x == nil || v == nil || v.Message == nil {
		return
	}
	info, m := v.Info, v.Message
	room := b.roomKey(info)
	if room == "" {
		return
	}
	switch {
	case m.ProtocolMessage != nil:
		p := m.ProtocolMessage
		switch p.GetType() {
		case waE2E.ProtocolMessage_REVOKE:
			x.revoked(room, p.GetKey().GetID(), b.sameSender(info, p.GetKey().GetFromMe(), p.GetKey().GetParticipant()))
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			x.edit(room, p.GetKey().GetID(), info, textOf(openLayers(p.GetEditedMessage())))
		}
		return
	case m.ReactionMessage != nil:
		b.reacted(room, m.ReactionMessage.GetKey().GetID(), info, m.ReactionMessage.GetText())
		return
	case m.SecretEncryptedMessage != nil:
		// Bentuk baru untuk menyunting pesan, isinya terkunci dengan kunci pesan aslinya.
		s := m.SecretEncryptedMessage
		if s.GetSecretEncType() != waE2E.SecretEncryptedMessage_MESSAGE_EDIT || b.line == nil || b.line.decrypt == nil {
			return
		}
		if out, err := b.line.decrypt(v); err == nil {
			if p := out.GetProtocolMessage().GetEditedMessage(); p != nil {
				out = p
			}
			x.edit(room, s.GetTargetMessageKey().GetID(), info, textOf(openLayers(out)))
		}
		return
	}
	if v.IsEdit {
		return
	}
	b.put(room, info, m, describe(m, v.IsViewOnce), live, 0)
}

// sameSender menandai penarikan oleh pengirim pesannya sendiri. Selain itu berarti dihapus admin grup.
func (b *bot) sameSender(info types.MessageInfo, fromMe bool, participant string) string {
	if info.IsFromMe && fromMe {
		return ""
	}
	if j, err := types.ParseJID(participant); err == nil && j.User != "" && b.person1(j) != b.person1(info.Sender) {
		return "admin"
	}
	return ""
}

// put menyimpan satu pesan. byBot bernilai satu untuk pesan yang dikirim bot.
func (b *bot) put(room string, info types.MessageInfo, m *waE2E.Message, e slip, live bool, byBot int) {
	x := b.view
	if e.kind == "" || info.ID == "" {
		return
	}
	at := info.Timestamp
	if at.IsZero() {
		at = b.now()
	}
	if room == statusRoom && b.now().Sub(at) > statusTTL {
		return
	}
	sender := info.Sender.ToNonAD()
	who := b.nameOf(sender, info.PushName)
	mine, state := 0, 0
	if info.IsFromMe {
		mine, state, who = 1, 1, "Kamu"
	}
	ci := contextOf(openLayers(m))
	var gone int64
	if n := ci.GetExpiration(); n > 0 {
		gone = at.Unix() + int64(n)
	}
	for _, s := range ci.GetMentionedJID() {
		if j, err := types.ParseJID(s); err == nil && j.User != "" {
			e.text = strings.ReplaceAll(e.text, "@"+j.User, "@"+b.nameOf(j, ""))
		}
	}
	quote, quoteWho, quoteText := "", "", ""
	if q := ci.GetQuotedMessage(); q != nil && ci.GetStanzaID() != "" {
		quote = ci.GetStanzaID()
		if j, err := types.ParseJID(ci.GetParticipant()); err == nil && j.User != "" {
			quoteWho = b.nameOf(j, "")
		}
		quoteText = short(describe(q, false), 160)
	}
	name := ""
	if room != statusRoom && !strings.HasSuffix(room, "@"+types.GroupServer) {
		if j, err := types.ParseJID(room); err == nil {
			push := info.PushName
			if mine == 1 {
				push = ""
			}
			if name = b.nameOf(j, push); b.isMe(j) {
				name = "Kamu (pesan ke diri sendiri)"
			}
		}
	}

	x.mu.Lock()
	defer x.mu.Unlock()
	if s := x.early[room+info.ID]; s > state {
		state = s
		delete(x.early, room+info.ID)
	}
	waited := x.exec(`DELETE FROM msgs WHERE chat=? AND id=? AND kind='tunggu' AND ?<>'tunggu'`, room, info.ID, e.kind) > 0
	added := x.exec(`INSERT OR IGNORE INTO msgs(chat,id,sender,who,mine,bot,at,kind,text,name,mime,size,secs,w,h,bg,thumb,raw,wave,quote,quotewho,quotetext,state,gone)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		room, info.ID, sender.String(), who, mine, byBot, at.Unix(), e.kind, e.text, e.name, e.mime, int64(e.size), e.secs, e.w, e.h, e.bg, e.thumb, e.raw, e.wave,
		quote, quoteWho, quoteText, state, gone)
	if added == 0 {
		return
	}
	b.ensure(room, info.Chat)
	x.exec(`UPDATE chats SET at=MAX(at,?), raw=?, name=CASE WHEN ?='' THEN name ELSE ? END WHERE jid=?`, at.Unix(), info.Chat.ToNonAD().String(), name, name, room)
	if live && !waited {
		x.exec(`UPDATE chats SET expiry=?, unread=CASE WHEN ?=1 AND ?=0 THEN 0 WHEN ?=1 THEN unread ELSE unread+1 END WHERE jid=?`,
			ci.GetExpiration(), mine, byBot, mine, room)
	}
	if x.news.Add(1)%200 == 0 {
		x.tidy(b.now())
	}
	x.changed(room)
}

// ensure membuat baris obrolannya bila belum ada, lengkap dengan sematan dan arsipnya. Dipanggil dengan mu terkunci.
func (b *bot) ensure(room string, chat types.JID) {
	x := b.view
	if x.exec(`INSERT OR IGNORE INTO chats(jid,raw) VALUES(?,?)`, room, chat.ToNonAD().String()) == 0 || b.line == nil || b.line.settings == nil {
		return
	}
	if s := b.line.settings(chat); s.Found {
		x.exec(`UPDATE chats SET pinned=?, archived=?, muted=? WHERE jid=?`, flagInt(s.Pinned), flagInt(s.Archived), s.MutedUntil.Unix(), room)
	}
}

func flagInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// short adalah satu baris ringkas untuk daftar chat dan kutipan.
func short(e slip, most int) string {
	s := strings.Join(strings.Fields(e.text), " ")
	switch label := kindNames[e.kind]; {
	case e.kind == "berkas":
		s = strings.TrimSpace(e.name + " " + s)
	case e.kind == "sekali" && e.name != "":
		s = e.name + " sekali lihat"
	case e.kind == "lokasi":
		s = strings.TrimSpace(label + " " + strings.Join(strings.Fields(e.name), " "))
	case label != "" && s == "":
		s = label
	case label != "":
		s = label + ", " + s
	}
	return clip(s, most)
}

// revoked menandai pesan yang ditarik. Isinya tetap tampil di aplikasi dengan tanda merah, sedangkan ingatan bot
// sudah melupakannya lewat unhear. Status yang dihapus benar benar hilang.
func (x *inbox) revoked(room, id, by string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if room == statusRoom {
		x.remove(`chat=? AND id=?`, room, id)
	} else {
		del := 1
		if by != "" {
			del = 2
		}
		x.exec(`UPDATE msgs SET del=? WHERE chat=? AND id=? AND del=0`, del, room, id)
	}
	x.changed(room)
}

func (x *inbox) edit(room, id string, info types.MessageInfo, text string) {
	if id == "" || text == "" {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	mine := flagInt(info.IsFromMe)
	x.exec(`UPDATE msgs SET text=?, edited=1 WHERE chat=? AND id=? AND del=0 AND mine=? AND (mine=1 OR sender=?)`, clip(text, 20000), room, id, mine, info.Sender.ToNonAD().String())
	x.changed(room)
}

func (b *bot) reacted(room, id string, info types.MessageInfo, emoji string) {
	x := b.view
	if x == nil || id == "" || room == "" {
		return
	}
	sender, who := b.person1(info.Sender).String(), b.nameOf(info.Sender, info.PushName)
	if info.IsFromMe {
		sender, who = "aku", "Kamu"
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if emoji == "" {
		x.exec(`DELETE FROM reacts WHERE chat=? AND id=? AND sender=?`, room, id, sender)
	} else {
		x.exec(`INSERT OR REPLACE INTO reacts(chat,id,sender,who,emoji) VALUES(?,?,?,?,?)`, room, id, sender, who, clip(emoji, 16))
	}
	x.changed(room)
}

// flag menandai pesan yang memanggil bot.
func (b *bot) flag(info types.MessageInfo, cmd string) {
	x := b.view
	if x == nil {
		return
	}
	if strings.HasPrefix(cmd, "vn") {
		cmd = "suara"
	}
	room := b.roomKey(info)
	x.mu.Lock()
	defer x.mu.Unlock()
	x.exec(`UPDATE msgs SET cmd=? WHERE chat=? AND id=?`, cmd, room, info.ID)
	x.exec(`UPDATE chats SET bot=? WHERE jid=?`, b.now().Unix(), room)
	x.changed(room)
}

// lidGroup menandai grup yang anggotanya memakai alamat LID. Kutipan pesan sendiri di sana harus memakai LID juga.
func (b *bot) lidGroup(to types.JID) bool {
	if b.view == nil {
		return false
	}
	last := ""
	_ = b.view.db.QueryRow(`SELECT sender FROM msgs WHERE chat=? ORDER BY at DESC, n DESC LIMIT 1`, to.ToNonAD().String()).Scan(&last)
	return strings.HasSuffix(last, "@"+types.HiddenUserServer)
}

// recordSent mencatat pesan yang dikirim dari HP ini, oleh bot atau dari tampilan Chat.
func (b *bot) recordSent(to types.JID, id types.MessageID, m *waE2E.Message, byBot int) types.MessageInfo {
	pn, lid := b.ownIDs()
	me := pn.ToNonAD()
	if lid.User != "" && (to.Server == types.HiddenUserServer || to.Server == types.GroupServer && b.lidGroup(to)) {
		me = lid.ToNonAD()
	}
	info := types.MessageInfo{ID: id, Timestamp: b.now(), MessageSource: types.MessageSource{Chat: to.ToNonAD(), Sender: me, IsFromMe: true, IsGroup: to.Server == types.GroupServer}}
	if b.view == nil {
		return info
	}
	room := b.roomKey(info)
	if room == "" {
		return info
	}
	switch {
	case m.ReactionMessage != nil:
		b.reacted(room, m.ReactionMessage.GetKey().GetID(), info, m.ReactionMessage.GetText())
	case m.ProtocolMessage != nil:
		if m.ProtocolMessage.GetType() == waE2E.ProtocolMessage_REVOKE {
			b.view.revoked(room, m.ProtocolMessage.GetKey().GetID(), "")
		}
	default:
		b.put(room, info, m, describe(m, false), true, byBot)
	}
	return info
}

// receipt memperbarui tanda centang, dan jumlah belum dibaca bila chatnya dibuka di HP lain.
func (b *bot) receipt(v *events.Receipt) {
	x := b.view
	if x == nil {
		return
	}
	state := 0
	switch v.Type {
	case types.ReceiptTypeDelivered:
		state = 2
	case types.ReceiptTypeRead, types.ReceiptTypeReadSelf, types.ReceiptTypePlayed:
		state = 3
	default:
		return
	}
	src := v.MessageSource
	info := types.MessageInfo{MessageSource: src}
	room := b.roomKey(info)
	if room == "" {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if v.IsFromMe {
		if state == 3 {
			if room == statusRoom {
				for _, id := range v.MessageIDs {
					x.exec(`UPDATE msgs SET seen=1 WHERE chat=? AND id=?`, room, id)
				}
			} else {
				x.exec(`UPDATE chats SET unread=0, seen=MAX(seen,?) WHERE jid=?`, v.Timestamp.Unix(), room)
			}
			x.changed(room)
		}
		return
	}
	if v.IsGroup {
		state = 2 // di grup belum tentu semuanya sudah membaca
	}
	for _, id := range v.MessageIDs {
		if x.exec(`UPDATE msgs SET state=? WHERE chat=? AND id=? AND mine=1 AND state<?`, state, room, id, state) > 0 {
			x.changed(room)
			continue
		}
		var known int
		if x.db.QueryRow(`SELECT 1 FROM msgs WHERE chat=? AND id=?`, room, id).Scan(&known) == sql.ErrNoRows {
			if len(x.early) > 500 {
				x.early = map[string]int{}
			}
			x.early[room+id] = max(state, x.early[room+id])
		}
	}
}

// drop menghapus satu berkas unduhan.
func (x *inbox) drop(file string) {
	if file != "" {
		_ = os.Remove(filepath.Join(x.dir, "media", filepath.Base(file)))
	}
}

// remove membuang pesan yang cocok beserta unduhannya. Dipanggil dengan mu terkunci.
func (x *inbox) remove(where string, args ...any) int64 {
	rows, err := x.db.Query(`SELECT file FROM msgs WHERE file<>'' AND `+where, args...)
	if err == nil {
		var files []string
		for rows.Next() {
			var f string
			if rows.Scan(&f) == nil {
				files = append(files, f)
			}
		}
		rows.Close()
		for _, f := range files {
			x.drop(f)
		}
	}
	return x.exec(`DELETE FROM msgs WHERE `+where, args...)
}

// tidy membuang status yang lewat sehari, pesan sementara yang habis waktunya, dan pesan paling lama.
func (x *inbox) tidy(now time.Time) {
	n := x.remove(`chat=? AND at<?`, statusRoom, now.Add(-statusTTL).Unix())
	n += x.remove(`gone>0 AND gone<?`, now.Unix())
	rows, err := x.db.Query(`SELECT chat FROM msgs GROUP BY chat HAVING COUNT(*)>?`, inboxPerChat+100)
	if err == nil {
		var full []string
		for rows.Next() {
			var c string
			if rows.Scan(&c) == nil {
				full = append(full, c)
			}
		}
		rows.Close()
		for _, c := range full {
			n += x.remove(`chat=? AND n NOT IN (SELECT n FROM msgs WHERE chat=? ORDER BY at DESC, n DESC LIMIT ?)`, c, c, inboxPerChat)
		}
	}
	var total int64
	if x.db.QueryRow(`SELECT COUNT(*) FROM msgs`).Scan(&total) == nil && total > inboxTotal {
		n += x.remove(`n IN (SELECT n FROM msgs ORDER BY at LIMIT ?)`, total-inboxTotal)
	}
	if n > 0 {
		x.exec(`DELETE FROM reacts WHERE NOT EXISTS (SELECT 1 FROM msgs WHERE msgs.chat=reacts.chat AND msgs.id=reacts.id)`)
		x.shrink()
		x.changed(statusRoom)
	}
}

// wipe mengosongkan semuanya, dipakai saat tautan WhatsApp diputus atau diminta dari aplikasi.
func (x *inbox) wipe() {
	x.mu.Lock()
	defer x.mu.Unlock()
	for _, t := range []string{"msgs", "chats", "reacts", "faces"} {
		x.exec(`DELETE FROM ` + t)
	}
	x.exec(`VACUUM`)
	x.early, x.rooms = map[string]int{}, map[string]int64{}
	for _, d := range []string{"media", "kirim", "foto"} {
		_ = os.RemoveAll(filepath.Join(x.dir, d))
	}
	x.changed("")
}

func mapLink(lat, lon float64) string {
	return fmt.Sprintf("https://maps.google.com/?q=%.6f,%.6f", lat, lon)
}
