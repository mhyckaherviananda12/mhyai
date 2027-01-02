package engine

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// waClient adalah bagian klien WhatsApp yang dipakai bot (diganti tiruan saat diuji).
type waClient interface {
	SendMessage(ctx context.Context, to types.JID, message *waE2E.Message, extra ...whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error)
	Upload(ctx context.Context, plaintext []byte, appInfo whatsmeow.MediaType) (whatsmeow.UploadResponse, error)
	Download(ctx context.Context, msg whatsmeow.DownloadableMessage) ([]byte, error)
	BuildReaction(chat, sender types.JID, id types.MessageID, reaction string) *waE2E.Message
	SendChatPresence(ctx context.Context, jid types.JID, state types.ChatPresence, media types.ChatPresenceMedia) error
}

const (
	maxDownload = 25 << 20
	pdfTTL      = 15 * time.Minute
	pdfMaxPages = 40
	maxAge      = 2 * time.Minute
)

var handled atomic.Int64

type pdfSession struct {
	pages [][]byte
	wg    sync.WaitGroup
	at    time.Time
}

type bot struct {
	dir       string
	host      Host
	wa        waClient
	loc       *time.Location
	ownIDs    func() (types.JID, types.JID)
	connected func() bool
	phoneOf   func(types.JID) types.JID // nomor telepon di balik alamat LID
	now       func() time.Time
	spawn     func(func())
	goNow     func(func()) // kerja singkat di luar antrean
	slots     chan struct{}
	queued    atomic.Int32

	mu       sync.Mutex
	sessions map[string]time.Time

	memMu     sync.Mutex
	folding   map[string]bool
	forgotten map[string]int

	limitMu sync.Mutex
	used    tally

	roomMu    sync.Mutex
	rooms     map[string]*room
	roomsGone bool

	beat    time.Duration // satuan waktu reaksi loading
	pdfs    map[string]*pdfSession
	photos  map[string][]photo   // foto yang baru dikirim tiap orang
	albums  map[string]time.Time // permintaan dokumen yang albumnya mungkin masih berdatangan
	pause   time.Duration        // jeda menunggu foto berikutnya dari satu album
	sent    map[types.MessageID]bool
	sentLog []types.MessageID
	remind  reminderStore

	view *inbox // tampilan Chat di aplikasi, kosong bila tidak bisa dibuka
	line *line

	answered atomic.Int32 // jawaban HP utama atas permintaan pesan lama
	filling  atomic.Bool
	faces    faceQueue
	groupsAt time.Time // terakhir kali daftar grup diambil
}

func newBot(dir string, host Host, wa waClient) *bot {
	b := &bot{
		dir: dir, host: host, wa: wa, loc: time.Local,
		ownIDs:    func() (types.JID, types.JID) { return types.EmptyJID, types.EmptyJID },
		connected: func() bool { return true },
		phoneOf:   func(types.JID) types.JID { return types.EmptyJID },
		now:       time.Now,
		slots:     make(chan struct{}, 3),
		sessions:  map[string]time.Time{},
		folding:   map[string]bool{},
		forgotten: map[string]int{},
		pdfs:      map[string]*pdfSession{},
		photos:    map[string][]photo{},
		albums:    map[string]time.Time{},
		pause:     time.Second,
		rooms:     map[string]*room{},
		beat:      time.Second,
		sent:      map[types.MessageID]bool{},
	}
	b.spawn = func(f func()) {
		if b.queued.Add(1) > 40 {
			b.queued.Add(-1)
			logs.add("Antrean penuh, satu permintaan dilewati")
			return
		}
		go func() {
			defer b.queued.Add(-1)
			b.slots <- struct{}{}
			defer func() { <-b.slots }()
			f()
		}()
	}
	b.goNow = func(f func()) { go f() }
	b.remind.path = filepath.Join(dir, "reminders.json")
	b.remind.load()
	if cfg().NoContext {
		b.forgetRooms()
	}
	b.sweepArt("", "")
	return b
}

// media adalah lampiran dari pesan itu sendiri atau dari pesan yang dibalas.
type media struct {
	image   *waE2E.ImageMessage
	audio   *waE2E.AudioMessage
	video   *waE2E.VideoMessage
	doc     *waE2E.DocumentMessage
	sticker *waE2E.StickerMessage
}

func (m media) empty() bool {
	return m.image == nil && m.audio == nil && m.video == nil && m.doc == nil && m.sticker == nil
}

type request struct {
	info      types.MessageInfo
	msg       *waE2E.Message
	cmd       string
	args      string
	own       media
	quoted    media
	quoteText string
	compose   bool   // isi pesan suaranya disusun AI
	ready     bool   // teksnya sudah siap dibacakan apa adanya
	quotesUs  bool   // membalas pesan buatan bot
	kind      string // jenis berkas yang diminta, kosong bila tidak disebut
	art       string // simpanan gambar untuk dokumennya
	expiry    uint32
	show      *progress
}

// key menandai satu orang di satu obrolan.
func (r *request) key() string {
	return r.info.Chat.String() + "|" + r.info.Sender.ToNonAD().String()
}

// source memilih lampiran sendiri, kalau tidak ada lampiran pesan yang dibalas.
func (r *request) source() media {
	if !r.own.empty() {
		return r.own
	}
	return r.quoted
}

func mediaOf(m *waE2E.Message) media {
	return media{m.GetImageMessage(), m.GetAudioMessage(), m.GetVideoMessage(), m.GetDocumentMessage(), m.GetStickerMessage()}
}

func textOf(m *waE2E.Message) string {
	for _, s := range []string{
		m.GetConversation(), m.GetExtendedTextMessage().GetText(), m.GetImageMessage().GetCaption(),
		m.GetVideoMessage().GetCaption(), m.GetDocumentMessage().GetCaption(),
	} {
		if s != "" {
			return s
		}
	}
	return ""
}

func contextOf(m *waE2E.Message) *waE2E.ContextInfo {
	for _, c := range []*waE2E.ContextInfo{
		m.GetExtendedTextMessage().GetContextInfo(), m.GetImageMessage().GetContextInfo(),
		m.GetVideoMessage().GetContextInfo(), m.GetDocumentMessage().GetContextInfo(),
		m.GetAudioMessage().GetContextInfo(), m.GetStickerMessage().GetContextInfo(),
	} {
		if c != nil {
			return c
		}
	}
	return nil
}

// unwrap membuka bungkus pesan sementara dan dokumen berketerangan.
// Media sekali lihat sengaja tidak dibuka.
func unwrap(m *waE2E.Message) *waE2E.Message {
	for i := 0; i < 4 && m != nil; i++ {
		switch {
		case m.GetEphemeralMessage().GetMessage() != nil:
			m = m.GetEphemeralMessage().GetMessage()
		case m.GetDocumentWithCaptionMessage().GetMessage() != nil:
			m = m.GetDocumentWithCaptionMessage().GetMessage()
		default:
			return m
		}
	}
	return m
}

func viewOnce(m *waE2E.Message) bool {
	return m.GetViewOnceMessage() != nil || m.GetViewOnceMessageV2() != nil || m.GetViewOnceMessageV2Extension() != nil ||
		m.GetImageMessage().GetViewOnce() || m.GetVideoMessage().GetViewOnce() || m.GetAudioMessage().GetViewOnce()
}

// allowed memutuskan apakah pengirim dilayani. Di mode privat hanya akun yang ditautkan
// sendiri dan nomor yang didaftarkan di aplikasi, berapa pun jumlahnya.
func (b *bot) allowed(info types.MessageInfo) bool {
	return !cfg().Private || b.member(info)
}

// member menandai akun bot sendiri dan nomor yang didaftarkan di aplikasi, di mode apa pun.
// Hanya mereka yang boleh memakai suara tiruan.
func (b *bot) member(info types.MessageInfo) bool {
	if info.IsFromMe {
		return true
	}
	listed := map[string]bool{}
	for _, s := range strings.FieldsFunc(cfg().Owner, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		if n, err := normalizePhone(s); err == nil {
			listed[n] = true
		}
	}
	if len(listed) == 0 {
		return false
	}
	for _, j := range []types.JID{info.Sender, info.SenderAlt} {
		if j.Server == types.HiddenUserServer {
			j = b.phoneOf(j.ToNonAD())
		}
		if j.Server == types.DefaultUserServer && listed[j.User] {
			return true
		}
	}
	return false
}

// handle memilah satu pesan masuk. Keputusan dibuat berurutan, kerja berat dijalankan terpisah.
func (b *bot) handle(evt *events.Message) {
	info := evt.Info
	msg := evt.Message
	if p := msg.GetProtocolMessage(); p != nil && p.GetType() == waE2E.ProtocolMessage_REVOKE {
		b.unhear(info, p.GetKey().GetID())
		return
	}
	if msg == nil || info.Chat == types.StatusBroadcastJID || info.Chat.Server == types.NewsletterServer ||
		info.Chat.Server == types.BroadcastServer || info.Edit != "" || evt.IsViewOnce || viewOnce(msg) {
		return
	}
	if !info.Timestamp.IsZero() && b.now().Sub(info.Timestamp) > maxAge {
		return
	}
	b.mu.Lock()
	mine := b.sent[info.ID]
	b.mu.Unlock()
	if mine {
		return
	}
	b.hear(info, msg)
	if !b.allowed(info) {
		return
	}
	ci := contextOf(msg)
	pn, lid := b.ownIDs()
	mentioned := false
	for _, s := range ci.GetMentionedJID() {
		j, err := types.ParseJID(s)
		if err == nil && j.User != "" && (j.User == pn.User || j.User == lid.User) {
			mentioned = true
		}
	}
	req := &request{info: info, msg: msg, own: mediaOf(msg), expiry: ci.GetExpiration()}
	if q := unwrap(ci.GetQuotedMessage()); q != nil && !viewOnce(q) {
		req.quoted = mediaOf(q)
		req.quoteText = textOf(q)
		b.mu.Lock()
		req.quotesUs = b.sent[ci.GetStanzaID()]
		b.mu.Unlock()
	}
	cmd, args, called := parseCall(b.numbered(textOf(msg)), mentioned, []string{pn.User, lid.User})
	key := req.key()
	if req.own.image != nil {
		b.keepPhoto(key, photo{id: info.ID, image: req.own.image})
	}

	if !called {
		// Foto yang dikirim selama sesi !pdf milik pengirimnya dikumpulkan.
		if req.own.image != nil && b.collecting(key) {
			b.collect(key, req)
			return
		}
		text := strings.TrimSpace(textOf(msg))
		if req.own.image != nil && text == "" && b.expecting(key, false) {
			return
		}
		if strings.HasPrefix(text, "!") || !b.talking(key) || !followUp(info, msg, text, req.own, pn, lid) {
			return
		}
		cmd, args = "ai", b.numbered(text)
	}
	if cmd == "ai" {
		if c, a, ok := renameAsk(args); ok {
			cmd, args = c, a
		}
	}
	// Disebut namanya sambil mengirim lampiran tanpa pertanyaan berarti minta dibacakan AI.
	if cmd == "menu" && !req.own.empty() && !strings.HasPrefix(strings.TrimSpace(textOf(msg)), "!") {
		cmd = "ai"
	}
	// !ai membuka sesi, pesan lain dari orang yang sama memperpanjangnya.
	if cmd == "ai" {
		b.touch(key)
	} else {
		b.extend(key)
	}
	// Kalimat biasa seperti "buat stiker ini" diteruskan ke perintahnya.
	if cmd == "ai" && asksHelp(args) && req.source().empty() && (req.quoteText == "" || req.quotesUs) {
		cmd, args = "bantuan", ""
	}
	ask, own, male, spoken := "", 0, false, false
	again := false // "ganti suara cowok" tentang pesan suara terakhir, diurus di ask
	if cmd == "ai" {
		args = b.namedVoice(args)
		n := 0
		if n, _, again = switchVoice(args); again {
			_, _, again = b.lastSpeech(key)
			if !again && n > 0 && req.source().empty() {
				// Belum ada ucapan yang bisa diganti suaranya, jadi bacakan pesan yang dibalas atau contoh pendek.
				cmd, args = "vn"+strconv.Itoa(n), ""
				if req.quoteText == "" {
					args = sampleSpeech
				}
			}
		}
	}
	if cmd == "ai" && !again {
		ask, own, male, spoken = voiceAsk(args)
	}
	if spoken {
		c, a, ok := intent(ask, req.source(), b.now())
		switch {
		case ok && c == "vn": // "vn halo semua pake suara vn1", isinya dibacakan apa adanya
			cmd, args = c, parseVoice(a).text
		case ok:
			cmd, args, spoken = c, a, false
		default:
			cmd, args, req.compose = "vn", ask, true
		}
		if spoken && own > 0 {
			cmd = "vn" + strconv.Itoa(own)
		} else if spoken && male {
			args = "cowo " + args
		} else if spoken {
			args = "cewe " + args
		}
	} else if cmd == "ai" && !again {
		if c, a, ok := intent(args, req.source(), b.now()); ok {
			cmd, args = c, a
		}
	}
	req.cmd, req.args = cmd, args
	if req.own.image != nil && (cmd == "berkas" || cmd == "word" || cmd == "surat" || cmd == "ai" && wantsPicture(args, true)) {
		b.expecting(key, true)
	}
	if over, tell := b.overLimit(req); over {
		if tell {
			b.spawn(func() { b.run(req, b.say(limitText())) })
		}
		return
	}
	handled.Add(1)
	logs.add("Perintah " + cmd)
	b.flag(info, cmd)

	switch cmd {
	case "stop":
		b.hangUp(key)
		b.spawn(func() { b.run(req, b.say("Oke, obrolannya kututup. Panggil lagi pakai !ai.")) })
	case "lupa":
		b.hangUp(key)
		b.forget(key)
		b.forgetRoom(info.Chat)
		b.spawn(func() { b.run(req, b.say("Sudah. Ingatanku tentang obrolan kita di sini sudah kuhapus.")) })
	case "pdf":
		if req.source().doc != nil {
			// Berkas yang dibalas langsung dijadikan PDF, bukan memulai kumpulan foto.
			req.args = "jadikan pdf"
			b.spawn(func() { b.run(req, b.reshape) })
			return
		}
		b.startPDF(key, req)
	case "batal":
		b.mu.Lock()
		_, ok := b.pdfs[key]
		delete(b.pdfs, key)
		b.mu.Unlock()
		if ok {
			b.spawn(func() { b.run(req, b.say("Kumpulan foto PDF dibatalkan.")) })
		}
	case "selesai":
		b.mu.Lock()
		s := b.pdfs[key]
		delete(b.pdfs, key)
		b.mu.Unlock()
		b.spawn(func() { b.run(req, func(ctx context.Context, r *request) error { return b.finishPDF(ctx, r, s) }) })
	default:
		if f := b.command(cmd); f != nil {
			b.spawn(func() { b.run(req, f) })
		}
	}
}

type action func(context.Context, *request) error

func (b *bot) say(text string) action {
	return func(ctx context.Context, r *request) error { return b.reply(ctx, r, text) }
}

// patience adalah batas waktu satu perintah. Tugas panjang bisa dihitung lama oleh model besar, dan masih perlu
// waktu untuk model cadangannya.
var patience = func(cmd string) time.Duration {
	switch cmd {
	case "ai", "berkas", "word", "surat", "ubah":
		return 9 * time.Minute
	}
	return 4 * time.Minute
}

// sorry memberi tahu kegagalan dengan waktunya sendiri, karena waktu perintahnya mungkin sudah habis.
func (b *bot) sorry(r *request, text string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return b.reply(ctx, r, text)
}

// run menjalankan satu perintah dengan batas waktu dan menangkap semua kegagalan.
func (b *bot) run(r *request, f action) {
	ctx, cancel := context.WithTimeout(context.Background(), patience(r.cmd))
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			logs.add("Perintah " + r.cmd + " berhenti mendadak")
			_ = b.sorry(r, "Gagal diproses, coba lagi ya.")
		}
	}()
	if r.cmd != "menu" && r.cmd != "bantuan" && r.cmd != "stop" && r.cmd != "lupa" {
		stop := b.loading(ctx, r)
		defer stop()
	}
	err := f(ctx, r)
	b.extend(r.key()) // tiga menit dihitung sejak balasan terkirim
	if err != nil {
		logs.add("Perintah " + r.cmd + " gagal, " + reason(err))
		if e := b.sorry(r, explain(err)); e != nil {
			logs.add("Balasan tidak terkirim, " + e.Error())
		}
	}
}

func (b *bot) download(ctx context.Context, m whatsmeow.DownloadableMessage, size uint64) ([]byte, error) {
	if size > maxDownload {
		return nil, userError("Berkasnya terlalu besar, batasnya 25 MB.")
	}
	data, err := b.wa.Download(ctx, m)
	if err != nil {
		logs.add("Unduhan gagal, " + err.Error())
		return nil, userError("Lampirannya tidak bisa diunduh. Kirim ulang ya.")
	}
	return data, nil
}

func (b *bot) tempFile(data []byte, ext string) (string, error) {
	f, err := os.CreateTemp(filepath.Join(b.dir, "tmp"), "m*"+ext)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
