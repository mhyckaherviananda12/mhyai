package engine

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

var me = types.NewJID("628111000111", types.DefaultUserServer)
var myLID = types.NewJID("990011223344", types.HiddenUserServer)

type fakeWA struct {
	mu      sync.Mutex
	sent    []*waE2E.Message
	uploads [][]byte
	files   map[string][]byte
	n       int

	reactions []string
}

func (f *fakeWA) SendMessage(ctx context.Context, _ types.JID, m *waE2E.Message, _ ...whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
	if ctx.Err() != nil {
		return whatsmeow.SendResponse{}, ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	if m.ReactionMessage == nil {
		f.sent = append(f.sent, m)
	} else {
		f.reactions = append(f.reactions, m.ReactionMessage.GetText())
	}
	return whatsmeow.SendResponse{ID: fmt.Sprintf("OUT%d", f.n)}, nil
}
func (f *fakeWA) Upload(_ context.Context, p []byte, _ whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uploads = append(f.uploads, p)
	return whatsmeow.UploadResponse{URL: "u", DirectPath: "/d"}, nil
}
func (f *fakeWA) Download(_ context.Context, m whatsmeow.DownloadableMessage) ([]byte, error) {
	if d, ok := f.files[m.GetDirectPath()]; ok {
		return d, nil
	}
	return nil, errors.New("tidak ada")
}
func (f *fakeWA) BuildReaction(_, _ types.JID, _ types.MessageID, r string) *waE2E.Message {
	return &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{Text: &r}}
}
func (f *fakeWA) SendChatPresence(context.Context, types.JID, types.ChatPresence, types.ChatPresenceMedia) error {
	return nil
}

type fakeHost struct {
	webp   []byte
	calls  []string
	frames []byte
	menu   []byte
	sound  []byte

	stranger bool // yang membaca kalimat izin orang lain
}

func (h *fakeHost) Event(string, string)                 {}
func (h *fakeHost) PcmToOgg([]byte, int) ([]byte, error) { return []byte("OggS-tiruan"), nil }
func (h *fakeHost) Sticker(_ []byte, top, bottom string, round bool) ([]byte, error) {
	h.calls = append(h.calls, fmt.Sprintf("sticker %q %q %v", top, bottom, round))
	return h.webp, nil
}
func (h *fakeHost) TextSticker(t string) ([]byte, error) {
	h.calls = append(h.calls, "text "+t)
	return h.webp, nil
}
func (h *fakeHost) RemoveBackground([]byte) ([]byte, error) {
	return nil, errors.New("modul belum siap")
}
func (h *fakeHost) VideoFrames(p string, _ int) ([]byte, error) {
	if _, err := os.Stat(p); err != nil {
		return nil, err
	}
	return h.frames, nil
}
func (h *fakeHost) VideoSound(string) ([]byte, error)   { return h.sound, nil }
func (h *fakeHost) StickerToPng([]byte) ([]byte, error) { return []byte("\x89PNG...."), nil }
func (h *fakeHost) PdfPage(path string, page, width int) ([]byte, error) {
	h.calls = append(h.calls, fmt.Sprintf("halaman %d", page))
	return jpg(595, 842), nil
}
func (h *fakeHost) Thumbnail([]byte) ([]byte, error)         { return []byte{0xff, 0xd8}, nil }
func (h *fakeHost) MenuImage() ([]byte, error)               { return h.menu, nil }
func (h *fakeHost) VoicePrint(sample []byte) ([]byte, error) { return []byte("ciri"), nil }
func (h *fakeHost) VoiceConsent(tone, live []byte) ([]byte, error) {
	if h.stranger {
		return nil, errors.New("java.io.IOException: Suara yang membaca tidak cocok dengan rekamannya")
	}
	return append(tone, "\x04izin\x01\x00\x00\x00\x01"...), nil
}
func (h *fakeHost) SpeakAs(text string, tone []byte) ([]byte, error) {
	h.calls = append(h.calls, string(tone)+" "+text)
	return make([]byte, 48000), nil
}

func jpg(w, h int) []byte {
	var b bytes.Buffer
	_ = jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)), nil)
	return b.Bytes()
}

// webp 1 kali 1 piksel lossless yang sah
var tinyWebP, _ = base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")

var requests []string
var requestMu sync.Mutex

// apiHook membelokkan jawaban API di satu uji. Status 0 berarti jawaban biasa.
var apiHook func(path, body string) (int, string)
var ttsStatus = 200

// commons meniru pencarian Wikimedia Commons.
var commons func(q string) string
var chatText = "**Halo** dari Groq"
var heardText = "besok kuliah jam berapa"

// ttsGone meniru model suara lama yang sudah dicabut.
var ttsGone bool

func fakeAPIs(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requestMu.Lock()
		requests = append(requests, r.URL.Path+" "+string(body))
		requestMu.Unlock()
		p := r.URL.Path
		w.Header().Set("X-Goog-Upload-URL", "http://"+r.Host+"/unggah")
		if apiHook != nil {
			if status, answer := apiHook(p, string(body)); status != 0 {
				w.WriteHeader(status)
				fmt.Fprint(w, answer)
				return
			}
		}
		switch {
		case strings.HasSuffix(p, "/chat/completions"):
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": chatText}}}})
		case strings.HasSuffix(p, "/audio/transcriptions"):
			_ = json.NewEncoder(w).Encode(map[string]string{"text": heardText})
		case ttsGone && strings.Contains(p, "tts") && !strings.Contains(p, "gemini-3.8"):
			w.WriteHeader(404)
			fmt.Fprint(w, `{"error":{"message":"model not found"}}`)
		case strings.Contains(p, "tts") && ttsStatus != 200:
			w.WriteHeader(ttsStatus)
			fmt.Fprint(w, `{"error":{"message":"quota"}}`)
		case strings.Contains(p, "tts"):
			pcm := base64.StdEncoding.EncodeToString(make([]byte, 48000))
			fmt.Fprintf(w, `{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"audio/L16;codec=pcm;rate=24000","data":"%s"}}]}}]}`, pcm)
		case strings.Contains(p, "generateContent"):
			// Teks dijawab dengan chatText seperti Groq, sedangkan foto dan berkas dengan "Jawaban Gemini".
			answer := chatText
			if strings.Contains(string(body), "inlineData") {
				answer = "Jawaban Gemini"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]string{"text": answer}}}}}})
		case strings.HasSuffix(p, "/commons") && commons != nil:
			fmt.Fprint(w, commons(r.URL.Query().Get("gsrsearch")))
		case strings.Contains(p, "flux"):
			fmt.Fprintf(w, `{"result":{"image":"%s"},"success":true}`, base64.StdEncoding.EncodeToString(jpg(64, 64)))
		case strings.HasSuffix(p, "/search"):
			fmt.Fprint(w, `{"results":[{"name":"Sleman","admin1":"Yogyakarta","country_code":"ID","latitude":-7.7,"longitude":110.3}]}`)
		case strings.HasSuffix(p, "/forecast"):
			fmt.Fprint(w, `{"current":{"temperature_2m":27,"relative_humidity_2m":80,"apparent_temperature":31,"weather_code":61,"wind_speed_10m":5},"daily":{"weather_code":[61,3,0],"temperature_2m_max":[30,31,32],"temperature_2m_min":[23,23,24],"precipitation_probability_max":[80,40,10]}}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(s.Close)
	groqBase, geminiBase, cfBase, geoBase, weatherBase, commonsBase = s.URL, s.URL, s.URL, s.URL, s.URL, s.URL+"/commons"
	wikiBase, wikiEnBase, wikidataBase = s.URL+"/wiki", s.URL+"/wiki-en", s.URL+"/wikidata"
	requests, ttsStatus, ttsGone, apiHook = nil, 200, false, nil
	_ = Configure(`{"groqKey":"g","geminiKey":"m","cfAccount":"a","cfToken":"t"}`)
}

type rig struct {
	*bot
	wa   *fakeWA
	host *fakeHost
	seq  int
}

func newRig(t *testing.T) *rig {
	fakeAPIs(t)
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "tmp"), 0o700)
	wa := &fakeWA{files: map[string][]byte{}}
	h := &fakeHost{webp: tinyWebP, menu: jpg(736, 414)}
	b := newBot(dir, h, wa)
	b.ownIDs = func() (types.JID, types.JID) { return me, myLID }
	b.pause, wikiWait, busyPause = time.Millisecond, time.Millisecond, time.Millisecond
	b.spawn = func(f func()) { f() }
	b.goNow = func(f func()) { f() }
	b.loc = time.FixedZone("WIB", 7*3600)
	return &rig{bot: b, wa: wa, host: h}
}

func (r *rig) say(m *waE2E.Message, group bool) []*waE2E.Message {
	r.seq++
	r.wa.sent = nil
	sender := types.NewJID("628999", types.DefaultUserServer)
	chat := sender
	if group {
		chat = types.NewJID("12036", types.GroupServer)
	}
	r.handle(&events.Message{Message: m, Info: types.MessageInfo{
		MessageSource: types.MessageSource{Chat: chat, Sender: sender, IsGroup: group},
		ID:            fmt.Sprintf("IN%d", r.seq), Timestamp: r.now(),
	}})
	return r.wa.sent
}

func (r *rig) info(own bool) types.MessageInfo {
	sender := types.NewJID("628999", types.DefaultUserServer)
	return types.MessageInfo{MessageSource: types.MessageSource{Chat: sender, Sender: sender, IsFromMe: own}}
}

// sayFrom seperti say, tetapi bisa dikirim dari akun bot sendiri.
func (r *rig) sayFrom(m *waE2E.Message, own bool) []*waE2E.Message {
	r.seq++
	r.wa.sent = nil
	info := r.info(own)
	info.ID, info.Timestamp = fmt.Sprintf("OWN%d", r.seq), r.now()
	r.handle(&events.Message{Message: m, Info: info})
	return r.wa.sent
}

func text(s string) *waE2E.Message { return &waE2E.Message{Conversation: proto.String(s)} }

func replying(s string, quoted *waE2E.Message, mentions ...string) *waE2E.Message {
	return &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String(s),
		ContextInfo: &waE2E.ContextInfo{QuotedMessage: quoted, MentionedJID: mentions}}}
}

func img(path, caption string) *waE2E.Message {
	return &waE2E.Message{ImageMessage: &waE2E.ImageMessage{DirectPath: proto.String(path), Caption: proto.String(caption), Mimetype: proto.String("image/jpeg")}}
}

func textOfReply(t *testing.T, out []*waE2E.Message) string {
	t.Helper()
	if len(out) != 1 || out[0].ExtendedTextMessage == nil {
		t.Fatalf("diharapkan satu balasan teks, dapat %v", out)
	}
	return out[0].ExtendedTextMessage.GetText()
}

func TestParseCall(t *testing.T) {
	own := []string{me.User, myLID.User}
	cases := []struct {
		in        string
		mentioned bool
		cmd, args string
		called    bool
	}{
		{"halo semua", false, "", "", false},
		{"aku pakai mhyai kemarin", false, "", "", false},
		{"mhyaiku bagus", false, "", "", false},
		{"!menu", false, "menu", "", true},
		{"!AI apa itu PLC", false, "ai", "apa itu PLC", true},
		{"!abc", false, "", "", false},
		{"!!!", false, "", "", false},
		{"MhyAi", false, "menu", "", true},
		{"MhyAi menu", false, "menu", "", true},
		{"mhyai, apa itu sensor?", false, "ai", "apa itu sensor?", true},
		{"MhyAi !cuaca Sleman", false, "cuaca", "Sleman", true},
		{"@990011223344 jam berapa", true, "", "", false},
		{"@628111000111", true, "", "", false},
		{"posisimu dimana @628111000111 ?", true, "", "", false},
		{"@628111000111 MhyAi halo", true, "ai", "halo", true},
		{"@628111000111 !qr abc", true, "qr", "abc", true},
		{"!vn cowo halo\nbaris dua", false, "vn", "cowo halo\nbaris dua", true},
	}
	for _, c := range cases {
		cmd, args, called := parseCall(c.in, c.mentioned, own)
		if cmd != c.cmd || args != c.args || called != c.called {
			t.Errorf("%q: dapat %q %q %v", c.in, cmd, args, called)
		}
	}
}

func TestParseReminder(t *testing.T) {
	loc := time.FixedZone("WIB", 7*3600)
	now := time.Date(2026, 12, 28, 14, 0, 0, 0, loc) // Senin
	cases := []struct{ in, want, text string }{
		{"19.00 kerjakan laporan", "2026-12-28 19:00", "kerjakan laporan"},
		{"07:30 kuliah", "2026-12-29 07:30", "kuliah"},
		{"besok 07.00 kuliah", "2026-12-29 07:00", "kuliah"},
		{"07.00 besok kuliah", "2026-12-29 07:00", "kuliah"},
		{"lusa jam 8 rapat", "2026-12-30 08:00", "rapat"},
		{"nanti jam 20 mandi", "2026-12-28 20:00", "mandi"},
		{"10 menit angkat jemuran", "2026-12-28 14:10", "angkat jemuran"},
		{"dalam 2 jam lagi makan", "2026-12-28 16:00", "makan"},
		{"3 hari bayar kas", "2026-12-31 14:00", "bayar kas"},
		{"25/12 08.00 natal", "2027-12-25 08:00", "natal"},
		{"30-12 08.00 kumpul", "2026-12-30 08:00", "kumpul"},
		{"19.00", "2026-12-28 19:00", ""},
	}
	for _, c := range cases {
		at, txt, ok := parseReminder(c.in, now)
		if !ok || at.Format("2006-01-02 15:04") != c.want || txt != c.text {
			t.Errorf("%q: dapat %v %q %v", c.in, at, txt, ok)
		}
	}
	for _, bad := range []string{"", "kerjakan laporan", "25.00 x", "31/02 08.00 x", "hari ini 07.00 x", "0 menit x", "5 buku"} {
		if at, _, ok := parseReminder(bad, now); ok {
			t.Errorf("%q seharusnya ditolak, dapat %v", bad, at)
		}
	}
}

func TestParseVoice(t *testing.T) {
	v := parseVoice("cowo ceria selamat ulang tahun ya")
	if !v.male || v.style != "cheerfully" || v.text != "selamat ulang tahun ya" || v.compose {
		t.Error(v)
	}
	v = parseVoice("cewe lembut jelaskan apa itu sensor")
	if v.male || v.style == "" || !v.compose || v.text != "jelaskan apa itu sensor" {
		t.Error(v)
	}
	v = parseVoice("cewe halo, lagi apa?")
	if v.compose || v.text != "halo, lagi apa?" {
		t.Error(v)
	}
	if v = parseVoice("halo ceria"); v.text != "halo ceria" || v.male {
		t.Error(v)
	}
}

func TestOnlyWhenCalled(t *testing.T) {
	r := newRig(t)
	for _, group := range []bool{false, true} {
		for _, m := range []*waE2E.Message{
			text("halo"), img("/x", "lihat ini"), {AudioMessage: &waE2E.AudioMessage{PTT: proto.Bool(true)}},
			replying("oke siap", text("!menu")), replying("@628777 halo", nil, "628777@s.whatsapp.net"),
		} {
			if out := r.say(m, group); len(out) != 0 {
				t.Fatalf("bot bicara tanpa dipanggil (grup %v): %v", group, out)
			}
		}
	}
	if len(requests) != 0 {
		t.Fatal("ada permintaan API tanpa dipanggil", requests)
	}
}

func TestIgnoresOldViewOnceAndOwnEcho(t *testing.T) {
	r := newRig(t)
	r.wa.sent = nil
	chat := types.NewJID("628999", types.DefaultUserServer)
	r.handle(&events.Message{Message: text("!menu"), Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: chat, Sender: chat}, ID: "A", Timestamp: time.Now().Add(-time.Hour)}})
	r.handle(&events.Message{Message: text("!menu"), IsViewOnce: true, Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: chat, Sender: chat}, ID: "B", Timestamp: time.Now()}})
	r.sent["ECHO"] = true
	r.handle(&events.Message{Message: text("!menu"), Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: chat, Sender: chat, IsFromMe: true}, ID: "ECHO", Timestamp: time.Now()}})
	if len(r.wa.sent) != 0 {
		t.Fatal(r.wa.sent)
	}
	once := img("/v", "")
	once.ImageMessage.ViewOnce = proto.Bool(true)
	r.wa.files["/v"] = jpg(10, 10)
	out := r.say(replying("!s", once), false)
	if !strings.Contains(textOfReply(t, out), "Kirim foto") {
		t.Fatal(out)
	}
}

func TestMenuAndMention(t *testing.T) {
	r := newRig(t)
	out := r.say(text("!menu"), true)
	if len(out) != 1 || out[0].ImageMessage == nil || !strings.Contains(out[0].ImageMessage.GetCaption(), "!sgambar") || out[0].ImageMessage.GetWidth() != 736 {
		t.Fatal(out)
	}
	if out = r.say(replying("posisimu dimana @990011223344 ?", nil, myLID.String()), true); len(out) != 0 {
		t.Fatal(out)
	}
	r.host.menu = nil
	if !strings.Contains(textOfReply(t, r.say(text("MhyAi"), false)), "!ingatkan") {
		t.Fatal("menu teks")
	}
}

func TestAI(t *testing.T) {
	r := newRig(t)
	if got := textOfReply(t, r.say(text("!ai apa itu PLC"), false)); got != "*Halo* dari Groq" {
		t.Fatal(got)
	}
	textOfReply(t, r.say(text("MhyAi lanjutkan"), false))
	if !strings.Contains(requests[len(requests)-1], "apa itu PLC") {
		t.Fatal("riwayat tidak ikut", requests[len(requests)-1])
	}
	textOfReply(t, r.say(text("!ai halo"), true))
	if strings.Contains(requests[len(requests)-1], "apa itu PLC") {
		t.Fatal("riwayat bocor ke grup")
	}
	r.wa.files["/p"] = jpg(10, 10)
	if got := textOfReply(t, r.say(replying("!ai ini apa", img("/p", "")), false)); got != "Jawaban Gemini" {
		t.Fatal(got)
	}
	if got := textOfReply(t, r.say(img("/p", "!ai ini apa"), false)); got != "Jawaban Gemini" {
		t.Fatal(got)
	}
	r.wa.files["/a"] = []byte("OggS")
	if out := r.say(replying("!ai", &waE2E.Message{AudioMessage: &waE2E.AudioMessage{DirectPath: proto.String("/a")}}), false); len(out) != 1 || out[0].AudioMessage == nil {
		t.Fatalf("VN harus dibalas VN, %v", out)
	}
	if !strings.Contains(strings.Join(requests, " "), "besok kuliah jam berapa") {
		t.Fatal(requests)
	}
	r.wa.files["/d"] = []byte("%PDF-1.4")
	doc := &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{DirectPath: proto.String("/d"), Mimetype: proto.String("application/pdf")}}
	if got := textOfReply(t, r.say(replying("!rangkum", doc), false)); got != "Jawaban Gemini" || !strings.Contains(requests[len(requests)-1], "application/pdf") {
		t.Fatal(got)
	}
	_ = Configure(`{}`)
	if got := textOfReply(t, r.say(text("!ai halo"), false)); !strings.Contains(got, "belum diisi") {
		t.Fatal(got)
	}
}

func TestVoice(t *testing.T) {
	r := newRig(t)
	out := r.say(text("!vn cowo ceria halo teman"), false)
	if len(out) != 1 || out[0].AudioMessage == nil || !out[0].AudioMessage.GetPTT() || out[0].AudioMessage.GetSeconds() != 1 {
		t.Fatal(out)
	}
	last := requests[len(requests)-1]
	if !strings.Contains(last, `"voiceName":"Puck"`) || !strings.Contains(last, "Say cheerfully: halo teman") {
		t.Fatal(last)
	}
	ttsStatus = 429
	got := textOfReply(t, r.say(text("!vn cewe halo teman"), false))
	if !strings.Contains(got, "Kuota") || !strings.Contains(got, "halo teman") {
		t.Fatal(got)
	}
}

func TestImageAndStickers(t *testing.T) {
	r := newRig(t)
	out := r.say(text("!gambar kucing astronot"), false)
	if len(out) != 1 || out[0].ImageMessage == nil {
		t.Fatal(out)
	}
	out = r.say(text("!sgambar kucing"), false)
	if len(out) != 1 || out[0].StickerMessage == nil {
		t.Fatal(out)
	}
	r.wa.files["/p"] = jpg(10, 10)
	out = r.say(img("/p", "!s atas | bawah"), true)
	if len(out) != 1 || out[0].StickerMessage == nil || r.host.calls[len(r.host.calls)-1] != `sticker "atas" "bawah" false` {
		t.Fatal(out, r.host.calls)
	}
	r.say(replying("!bulat", img("/p", "")), false)
	if r.host.calls[len(r.host.calls)-1] != `sticker "" "" true` {
		t.Fatal(r.host.calls)
	}
	r.say(text("!teks halo"), false)
	if r.host.calls[len(r.host.calls)-1] != "text halo" {
		t.Fatal(r.host.calls)
	}
	if got := textOfReply(t, r.say(img("/p", "!nobg"), false)); !strings.Contains(got, "Latarnya") {
		t.Fatal(got)
	}
	r.wa.files["/s"] = tinyWebP
	st := &waE2E.Message{StickerMessage: &waE2E.StickerMessage{DirectPath: proto.String("/s")}}
	if out = r.say(replying("!foto", st), false); len(out) != 1 || out[0].ImageMessage.GetMimetype() != "image/png" {
		t.Fatal(out)
	}
	if out = r.say(text("!qr https://uny.ac.id"), false); len(out) != 1 || out[0].ImageMessage.GetWidth() != 768 {
		t.Fatal(out)
	}
}

// Bingkai dibuat oleh Pillow (lihat ci), hasilnya diperiksa Pillow lagi.
func TestAnimatedSticker(t *testing.T) {
	in, out := os.Getenv("FRAMES_IN"), os.Getenv("STICKER_OUT")
	if in == "" {
		t.Skip("tanpa bingkai uji")
	}
	r := newRig(t)
	r.host.frames, _ = os.ReadFile(in)
	r.wa.files["/v"] = []byte("mp4")
	res := r.say(&waE2E.Message{VideoMessage: &waE2E.VideoMessage{DirectPath: proto.String("/v"), Caption: proto.String("!sgif"), Seconds: proto.Uint32(4)}}, false)
	if len(res) != 1 || !res[0].StickerMessage.GetIsAnimated() {
		t.Fatal(res)
	}
	_ = os.WriteFile(out, r.wa.uploads[0], 0o600)
}

func TestPDF(t *testing.T) {
	r := newRig(t)
	if got := textOfReply(t, r.say(text("!selesai"), false)); !strings.Contains(got, "!pdf") {
		t.Fatal(got)
	}
	textOfReply(t, r.say(text("!pdf"), true))
	r.wa.files["/1"], r.wa.files["/2"] = jpg(300, 400), jpg(400, 300)
	if out := r.say(img("/1", ""), true); len(out) != 0 {
		t.Fatal(out)
	}
	r.say(img("/2", "yang kedua"), true)
	r.say(img("/1", ""), false) // obrolan lain tidak ikut
	out := r.say(text("!selesai"), true)
	if len(out) != 1 || out[0].DocumentMessage == nil || out[0].DocumentMessage.GetPageCount() != 2 {
		t.Fatal(out)
	}
	pdf := r.wa.uploads[len(r.wa.uploads)-1]
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatal("bukan PDF")
	}
	if p := os.Getenv("PDF_OUT"); p != "" {
		_ = os.WriteFile(p, pdf, 0o600)
	}
}

func TestWeatherAndReminder(t *testing.T) {
	r := newRig(t)
	got := textOfReply(t, r.say(text("!cuaca Sleman"), false))
	if !strings.Contains(got, "Hujan ringan") || !strings.Contains(got, "Lusa") {
		t.Fatal(got)
	}
	got = textOfReply(t, r.say(text("!ingatkan 10 menit angkat jemuran"), true))
	if !strings.Contains(got, "Siap") {
		t.Fatal(got)
	}
	var saved []reminder
	data, _ := os.ReadFile(r.remind.path)
	if json.Unmarshal(data, &saved) != nil || len(saved) != 1 {
		t.Fatal(string(data))
	}
	// dibaca ulang setelah aplikasi dibuka lagi
	b2 := newBot(r.dir, r.host, r.wa)
	if len(b2.remind.list) != 1 {
		t.Fatal("pengingat hilang")
	}
	r.wa.sent = nil
	r.fireDue(context.Background())
	if len(r.wa.sent) != 0 {
		t.Fatal("terlalu cepat")
	}
	r.now = func() time.Time { return time.Now().Add(11 * time.Minute) }
	r.fireDue(context.Background())
	if len(r.wa.sent) != 1 || !strings.Contains(r.wa.sent[0].ExtendedTextMessage.GetText(), "angkat jemuran") || len(r.remind.list) != 0 {
		t.Fatal(r.wa.sent)
	}
}

func TestStickerMetadata(t *testing.T) {
	out, animated, err := tagSticker(tinyWebP)
	if err != nil || animated {
		t.Fatal(err)
	}
	if int(binary.LittleEndian.Uint32(out[4:]))+8 != len(out) || !bytes.Contains(out, []byte("sticker-pack-publisher")) {
		t.Fatal("RIFF rusak")
	}
	if _, _, err := tagSticker([]byte("bukan")); err == nil {
		t.Fatal("harus gagal")
	}
}

func TestPhone(t *testing.T) {
	if n, err := normalizePhone("0812-3456 7890"); err != nil || n != "6281234567890" {
		t.Fatal(n, err)
	}
	if _, err := normalizePhone("123"); err == nil {
		t.Fatal("harus ditolak")
	}
}

func TestStartStop(t *testing.T) {
	dir := t.TempDir()
	h := &fakeHost{}
	if err := Start(dir, 25200, h); err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	_ = json.Unmarshal([]byte(Status()), &s)
	if s["running"] != true || s["paired"] != false {
		t.Fatal(Status())
	}
	Stop()
	_ = json.Unmarshal([]byte(Status()), &s)
	if s["running"] != false {
		t.Fatal(Status())
	}
	if err := Start(dir, 25200, h); err != nil {
		t.Fatal(err)
	}
	Stop()
}
