// Package engine adalah mesin bot WhatsApp MhyAi. Dipakai aplikasi Android lewat gomobile.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// Host disediakan sisi Android untuk pekerjaan gambar, suara, dan video.
type Host interface {
	Event(kind string, text string)
	PcmToOgg(pcm []byte, sampleRate int) ([]byte, error)
	Sticker(image []byte, top string, bottom string, round bool) ([]byte, error)
	TextSticker(text string) ([]byte, error)
	RemoveBackground(image []byte) ([]byte, error)
	VideoFrames(path string, maxBytes int) ([]byte, error)
	// VideoSound mengembalikan suara video sebagai WAV 24 kHz mono, atau kosong bila tidak ada.
	VideoSound(path string) ([]byte, error)
	StickerToPng(webp []byte) ([]byte, error)
	// PdfPage memotret satu halaman PDF sebagai JPEG. Halaman pertama bernomor nol.
	PdfPage(path string, page int, width int) ([]byte, error)
	Thumbnail(image []byte) ([]byte, error)
	MenuImage() ([]byte, error)
	// VoicePrint mengembalikan ciri suara dari satu rekaman contoh.
	VoicePrint(sample []byte) ([]byte, error)
	// SpeakAs membacakan teks dengan ciri suara dari VoicePrint, hasilnya PCM 24 kHz.
	SpeakAs(text string, tone []byte) ([]byte, error)
}

type engineState struct {
	mu        sync.Mutex
	running   bool
	dir       string
	host      Host
	container *sqlstore.Container
	client    *whatsmeow.Client
	bot       *bot
	cancel    context.CancelFunc
	qr        chan struct{}
	qrShow    qrView // QR tautan yang sedang ditampilkan
	connected bool
	blocked   string // alasan tidak boleh menyambung ulang
	since     time.Time
}

var (
	st      engineState
	pairing sync.Mutex
)

// Start menyalakan mesin. Aman dipanggil berkali-kali.
func Start(dataDir string, tzOffsetSeconds int, host Host) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.running {
		return nil
	}
	if host == nil {
		return errors.New("host kosong")
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "tmp"), 0o700); err != nil {
		return err
	}
	here := time.FixedZone("lokal", tzOffsetSeconds)
	zone.Store(here)
	logs.open(filepath.Join(dataDir, "log.txt"), host)
	ctx, cancel := context.WithCancel(context.Background())
	dsn := "file:" + filepath.Join(dataDir, "wa.db") + "?_foreign_keys=on&_journal_mode=WAL&_busy_timeout=10000"
	container, err := sqlstore.New(ctx, "sqlite3", dsn, waLogger{"db"})
	if err != nil {
		cancel()
		return fmt.Errorf("basis data gagal dibuka, %w", err)
	}
	st.dir, st.host, st.container, st.cancel = dataDir, host, container, cancel
	st.blocked, st.connected = "", false
	st.qrShow.reset("")
	if err := newClientLocked(ctx); err != nil {
		cancel()
		container.Close()
		return err
	}
	st.running = true
	st.bot.loc = here
	go st.bot.reminderLoop(ctx)
	go watchdog(ctx)
	if st.client.Store.ID != nil {
		go connect(st.client)
		logs.add("Bot dinyalakan")
	} else {
		logs.add("Bot menyala, belum tertaut ke WhatsApp")
	}
	return nil
}

func newClientLocked(ctx context.Context) error {
	device, err := st.container.GetFirstDevice(ctx)
	if err != nil {
		return fmt.Errorf("sesi gagal dibaca, %w", err)
	}
	cli := whatsmeow.NewClient(device, waLogger{"wa"})
	cli.EnableAutoReconnect = true
	cli.InitialAutoReconnect = true
	var loc *time.Location
	if st.bot != nil {
		loc = st.bot.loc
	}
	b := newBot(st.dir, st.host, cli)
	if loc != nil {
		b.loc = loc
	}
	b.ownIDs = func() (types.JID, types.JID) {
		var pn types.JID
		if cli.Store.ID != nil {
			pn = *cli.Store.ID
		}
		return pn, cli.Store.GetLID()
	}
	b.connected = cli.IsConnected
	// Sebelum tertaut, penyimpanan kontak dan pasangan nomornya belum ada sama sekali.
	b.phoneOf = func(lid types.JID) types.JID {
		if cli.Store.LIDs == nil {
			return types.EmptyJID
		}
		pn, err := cli.Store.LIDs.GetPNForLID(context.Background(), lid)
		if err != nil {
			return types.EmptyJID
		}
		return pn
	}
	if x, err := openInbox(st.dir); err == nil {
		b.view, b.line = x, lineOf(cli)
	} else {
		logs.add("Tampilan Chat tidak bisa dibuka, " + err.Error())
	}
	st.client, st.bot = cli, b
	cli.AddEventHandler(func(evt any) { onEvent(cli, b, evt) })
	return nil
}

// lineOf menghubungkan tampilan Chat dengan klien WhatsApp.
func lineOf(cli *whatsmeow.Client) *line {
	bg, dir := context.Background(), st.dir
	return &line{
		contact: func(j types.JID) types.ContactInfo {
			if cli.Store.Contacts == nil {
				return types.ContactInfo{}
			}
			c, _ := cli.Store.Contacts.GetContact(bg, j)
			if savedName(c) == "" && cli.Store.LIDs != nil && j.Server == types.DefaultUserServer { // namanya bisa tercatat di alamat LID orang itu
				if lid, err := cli.Store.LIDs.GetLIDForPN(bg, j); err == nil && lid.User != "" {
					other, _ := cli.Store.Contacts.GetContact(bg, lid)
					c = fuller(c, other)
				}
			}
			return c
		},
		contacts: func() map[types.JID]types.ContactInfo {
			if cli.Store.Contacts == nil {
				return nil
			}
			all, _ := cli.Store.Contacts.GetAllContacts(bg)
			return all
		},
		settings: func(j types.JID) types.LocalChatSettings {
			if cli.Store.ChatSettings == nil {
				return types.LocalChatSettings{}
			}
			s, _ := cli.Store.ChatSettings.GetChatSettings(bg, j)
			return s
		},
		lookup: func(ctx context.Context, digits string) (types.JID, bool, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			list, err := cli.IsOnWhatsApp(ctx, []string{"+" + digits})
			if err != nil || len(list) == 0 {
				return types.EmptyJID, false, err
			}
			if pn := list[0].PhoneNumber; pn.User != "" {
				return pn, list[0].IsIn, nil
			}
			if list[0].JID.Server == types.DefaultUserServer {
				return list[0].JID, list[0].IsIn, nil
			}
			return types.NewJID(digits, types.DefaultUserServer), list[0].IsIn, nil
		},
		create: func(req whatsmeow.ReqCreateGroup) (*types.GroupInfo, error) {
			ctx, cancel := context.WithTimeout(bg, time.Minute)
			defer cancel()
			return cli.CreateGroup(ctx, req)
		},
		groups: func() ([]*types.GroupInfo, error) {
			ctx, cancel := context.WithTimeout(bg, time.Minute)
			defer cancel()
			return cli.GetJoinedGroups(ctx)
		},
		known: func() []knownChat {
			pn, lid := cli.Store.GetJID(), cli.Store.GetLID()
			return sessionChats(dir, pn, lid)
		},
		senderOf: func(chat, id string) string { return sessionSender(dir, chat, id) },
		picture:  pictureOf(cli),
		decrypt: func(v *events.Message) (*waE2E.Message, error) {
			ctx, cancel := context.WithTimeout(bg, 10*time.Second)
			defer cancel()
			return cli.DecryptSecretEncryptedMessage(ctx, v)
		},
		fetch: cli.DownloadToFile,
		retry: func(info *types.MessageInfo, key []byte) (string, error) { return askRetry(cli, info, key) },
		markRead: func(ids []types.MessageID, at time.Time, chat, sender types.JID) error {
			ctx, cancel := context.WithTimeout(bg, 30*time.Second)
			defer cancel()
			return cli.MarkRead(ctx, ids, at, chat, sender)
		},
		older: func(info *types.MessageInfo, count int) error {
			ctx, cancel := context.WithTimeout(bg, 30*time.Second)
			defer cancel()
			_, err := cli.SendPeerMessage(ctx, cli.BuildHistorySyncRequest(info, count))
			return err
		},
		revoke: cli.BuildRevoke,
	}
}

func connect(cli *whatsmeow.Client) {
	if err := cli.Connect(); err != nil && !errors.Is(err, whatsmeow.ErrAlreadyConnected) {
		logs.add("Gagal menyambung, " + err.Error())
	}
}

func watchdog(ctx context.Context) {
	t := time.NewTicker(45 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		st.mu.Lock()
		cli, blocked, running := st.client, st.blocked, st.running
		st.mu.Unlock()
		if running && blocked == "" && cli != nil && cli.Store.ID != nil && !cli.IsConnected() {
			connect(cli)
		}
	}
}

func setConnected(v bool) {
	st.mu.Lock()
	changed := st.connected != v
	st.connected = v
	if v {
		st.blocked = ""
		st.since = time.Now()
	}
	h := st.host
	st.mu.Unlock()
	if changed && h != nil {
		h.Event("state", "")
	}
}

func block(reason string) {
	st.mu.Lock()
	st.blocked = reason
	st.mu.Unlock()
	logs.add(reason)
	setConnected(false)
}

func onEvent(cli *whatsmeow.Client, b *bot, evt any) {
	switch v := evt.(type) {
	case *events.QR:
		st.mu.Lock()
		ch := st.qr
		if st.qrShow.state == qrLoading && st.client == cli {
			gen := st.qrShow.gen
			codes := append([]string(nil), v.Codes...)
			go rotateQR(gen, codes, qrFirst, qrNext, func() { expireQR(cli, gen) })
		}
		st.mu.Unlock()
		if ch != nil {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	case *events.Connected:
		logs.add("Tersambung ke WhatsApp")
		setConnected(true)
		go b.prime()
	case *events.PairSuccess:
		logs.add("Perangkat berhasil ditautkan")
		st.mu.Lock()
		st.qrShow.reset("")
		st.mu.Unlock()
	case *events.Disconnected:
		logs.add("Sambungan terputus, mencoba lagi")
		setConnected(false)
	case *events.KeepAliveTimeout:
		if v.ErrorCount >= 3 {
			logs.add("Sambungan macet, disambung ulang")
			go func() {
				cli.Disconnect()
				setConnected(false)
				connect(cli)
			}()
		}
	case *events.StreamReplaced:
		block("Sesi dipakai di tempat lain. Tekan Stop lalu Mulai untuk mengambil alih")
	case *events.TemporaryBan:
		block("WhatsApp membatasi nomor ini sementara, " + v.String())
	case *events.ClientOutdated:
		block("Versi aplikasi sudah usang untuk WhatsApp. Perlu pembaruan MhyAi")
	case *events.LoggedOut:
		logs.add("Tautan diputus dari WhatsApp, perlu ditautkan lagi")
		go resetSession(cli)
	case *events.Message:
		b.record(v, true)
		b.handle(v)
	case *events.UndecryptableMessage:
		b.unreadable(v)
	case *events.MediaRetry:
		retryArrived(v)
	default:
		b.chatEvent(evt, cli.ParseWebMessage)
	}
}

// resetSession membuang klien lama setelah keluar supaya bisa ditautkan lagi.
func resetSession(old *whatsmeow.Client) {
	old.Disconnect()
	setConnected(false)
	st.mu.Lock()
	defer st.mu.Unlock()
	if !st.running || st.client != old {
		return
	}
	if old.Store.ID != nil {
		_ = old.Store.Delete(context.Background())
	}
	if st.bot != nil && st.bot.view != nil {
		st.bot.view.wipe() // chat nomor lama tidak boleh tertinggal untuk nomor berikutnya
		st.bot.view.exec(`DELETE FROM meta`)
	}
	if err := newClientLocked(context.Background()); err != nil {
		logs.add(err.Error())
	}
	go st.host.Event("state", "")
}

// Pair meminta kode tautan untuk nomor yang diberikan.
func Pair(phone string) (string, error) {
	pairing.Lock()
	defer pairing.Unlock()
	number, err := normalizePhone(phone)
	if err != nil {
		return "", err
	}
	st.mu.Lock()
	cli, running := st.client, st.running
	ch := make(chan struct{}, 1)
	st.qr = ch
	st.qrShow.reset("")
	st.blocked = ""
	st.mu.Unlock()
	if !running || cli == nil {
		return "", errors.New("Nyalakan bot dulu")
	}
	if cli.Store.ID != nil {
		return "", errors.New("Sudah tertaut. Putuskan dulu kalau mau ganti nomor")
	}
	cli.Disconnect()
	if err := cli.Connect(); err != nil {
		return "", fmt.Errorf("Tidak bisa menyambung, cek internet (%v)", err)
	}
	select {
	case <-ch:
	case <-time.After(30 * time.Second):
		return "", errors.New("WhatsApp tidak menjawab, coba lagi")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	code, err := cli.PairPhone(ctx, number, true, whatsmeow.PairClientChrome, "Chrome (Android)")
	if err != nil {
		return "", fmt.Errorf("Gagal meminta kode (%v)", err)
	}
	logs.add("Kode tautan dibuat")
	return code, nil
}

func normalizePhone(s string) (string, error) {
	var sb strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			sb.WriteRune(r)
		}
	}
	n := sb.String()
	if strings.HasPrefix(n, "0") {
		n = "62" + n[1:]
	}
	if len(n) < 9 || len(n) > 15 {
		return "", errors.New("Nomor tidak valid, contoh 0812xxxxxxxx atau 62812xxxxxxxx")
	}
	return n, nil
}

// Logout memutus tautan WhatsApp.
func Logout() error {
	st.mu.Lock()
	cli, running := st.client, st.running
	st.mu.Unlock()
	if !running || cli == nil {
		return errors.New("Nyalakan bot dulu")
	}
	if cli.Store.ID == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := cli.Logout(ctx); err != nil {
		return fmt.Errorf("Gagal memutus, pastikan internet tersambung (%v)", err)
	}
	logs.add("Tautan diputus")
	resetSession(cli)
	return nil
}

// Stop mematikan mesin.
func Stop() {
	st.mu.Lock()
	if !st.running {
		st.mu.Unlock()
		return
	}
	st.running = false
	st.qrShow.reset("")
	cli, container, cancel, h := st.client, st.container, st.cancel, st.host
	st.client, st.container, st.bot = nil, nil, nil
	st.connected = false
	st.mu.Unlock()
	cancel()
	cli.Disconnect()
	_ = container.Close()
	logs.add("Bot dimatikan")
	h.Event("state", "")
}

// Status mengembalikan keadaan mesin sebagai JSON.
func Status() string {
	st.mu.Lock()
	out := map[string]any{
		"qr":        st.qrShow.image,
		"qrState":   st.qrShow.state,
		"running":   st.running,
		"connected": st.connected,
		"paired":    false,
		"number":    "",
		"problem":   st.blocked,
		"handled":   handled.Load(),
		"since":     int64(0),
	}
	if st.client != nil && st.client.Store.ID != nil {
		out["paired"] = true
		out["number"] = st.client.Store.ID.User
	}
	if st.connected {
		out["since"] = st.since.UnixMilli()
	}
	st.mu.Unlock()
	out["logs"] = logs.lines()
	b, _ := json.Marshal(out)
	return string(b)
}
