package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func (r *rig) chatter(group, name, id string, m *waE2E.Message) {
	r.handle(&events.Message{Message: m, Info: types.MessageInfo{
		MessageSource: types.MessageSource{Chat: types.NewJID(group, types.GroupServer), Sender: types.NewJID("62877"+id, types.DefaultUserServer), IsGroup: true},
		ID:            id, PushName: name, Timestamp: r.now(),
	}})
}

func lastRequest() string {
	if len(requests) == 0 {
		return ""
	}
	return requests[len(requests)-1]
}

func TestObrolanSekitar(t *testing.T) {
	r := newRig(t)
	clock := time.Now()
	r.now = func() time.Time { return clock }
	r.chatter("12036", "Budi", "B1", text("besok kumpul jam tujuh di lab"))
	r.chatter("12036", "Sari", "S1", text("aku maunya jam sembilan"))
	r.chatter("999", "Rahasia", "R1", text("isi grup lain"))
	r.chatter("12036", "Budi", "B2", &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("pesan sementara"), ContextInfo: &waE2E.ContextInfo{Expiration: proto.Uint32(3600)}}})
	r.chatter("12036", "Budi", "B3", text("ini salah kirim"))
	r.chatter("12036", "Budi", "X1", &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Type: waE2E.ProtocolMessage_REVOKE.Enum(), Key: &waCommon.MessageKey{ID: proto.String("B3")}}})
	if len(requests) != 0 || len(r.wa.sent) != 0 {
		t.Fatal("pesan orang lain tidak boleh dijawab atau dikirim ke AI")
	}

	// Pertanyaan biasa tidak membawa obrolan orang lain.
	r.say(text("!ai apa ibu kota Prancis sekarang"), true)
	if strings.Contains(lastRequest(), "Budi") {
		t.Fatal(lastRequest())
	}
	for _, q := range []string{"!ai menurutmu yang tadi gimana", "!ai budi maunya jam berapa sih sebenarnya", "!ai buatkan notulen dari obrolan di atas"} {
		r.say(text(q), true)
		got := lastRequest()
		if !strings.Contains(got, "Budi berkata, besok kumpul jam tujuh") || !strings.Contains(got, "Sari berkata") {
			t.Fatal(q, got)
		}
		if strings.Contains(got, "isi grup lain") || strings.Contains(got, "salah kirim") {
			t.Fatal("obrolan yang salah ikut terkirim", q)
		}
		r.hangUp("12036@g.us|628999@s.whatsapp.net")
	}

	// Yang tertulis di HP tidak memuat pesan sementara maupun grup yang belum memakai bot.
	files, _ := filepath.Glob(filepath.Join(r.dir, "obrolan", "*.json"))
	if len(files) != 1 {
		t.Fatal(files)
	}
	data, _ := os.ReadFile(files[0])
	if !strings.Contains(string(data), "jam tujuh") || strings.Contains(string(data), "sementara") || strings.Contains(string(data), "salah kirim") {
		t.Fatal(string(data))
	}

	// Sesudah aplikasi dibuka ulang masih ingat, lalu !rangkum meringkas obrolannya.
	r.rooms = map[string]*room{}
	r.chatter("12036", "Sari", "S2", text("oke deh jam delapan aja"))
	if got := textOfReply(t, r.say(text("!rangkum"), true)); got != "*Halo* dari Groq" || !strings.Contains(lastRequest(), "jam tujuh") {
		t.Fatal(got, lastRequest())
	}

	// Lewat tiga hari terlupa.
	clock = clock.Add(4 * 24 * time.Hour)
	r.say(text("!ai yang tadi gimana"), true)
	if strings.Contains(lastRequest(), "jam tujuh") {
		t.Fatal("obrolan lama harus terlupa")
	}

	// !lupa dan pilihan di aplikasi menghapus semuanya.
	r.chatter("12036", "Budi", "B9", text("rapat jam lima"))
	r.say(text("!lupa"), true)
	r.say(text("!ai yang tadi gimana"), true)
	if strings.Contains(lastRequest(), "jam lima") {
		t.Fatal("harus terlupa")
	}
	r.chatter("12036", "Budi", "B10", text("rapat jam enam"))
	_ = Configure(`{"groqKey":"g","geminiKey":"m","noContext":true}`)
	r.chatter("12036", "Budi", "B11", text("rapat jam enam lewat"))
	r.say(text("!ai yang tadi gimana"), true)
	if _, err := os.Stat(filepath.Join(r.dir, "obrolan")); err == nil || strings.Contains(lastRequest(), "jam enam") {
		t.Fatal("harus mati dan terhapus")
	}
}

func TestObrolanModePrivat(t *testing.T) {
	r := newRig(t)
	_ = Configure(`{"groqKey":"g","geminiKey":"m","private":true}`)
	r.chatter("628999", "Teman", "T1", text("kamu jadi ikut lomba?"))
	r.wa.sent = nil
	info := r.info(true)
	info.Chat, info.ID, info.Timestamp = types.NewJID("628999", types.GroupServer), "OWNX", r.now()
	r.handle(&events.Message{Message: text("!ai balasin chat dia dong"), Info: info})
	if len(r.wa.sent) != 1 || !strings.Contains(lastRequest(), "jadi ikut lomba") {
		t.Fatal(r.wa.sent, lastRequest())
	}
}

func TestReaksi(t *testing.T) {
	r := newRig(t)
	run := func(beat, work time.Duration, stages ...string) string {
		r.beat, r.wa.reactions = beat, nil
		req := &request{info: r.info(false), cmd: "ai", msg: text("x")}
		stop := r.loading(t.Context(), req)
		for _, s := range stages {
			req.doing(s)
			time.Sleep(work)
		}
		stop()
		return strings.Join(r.wa.reactions, "|")
	}
	const beat = 2 * time.Millisecond
	// Bawaannya satu reaksi yang sesuai pekerjaannya, dan tidak ada sama sekali untuk yang cepat selesai.
	if got := run(beat, 60*time.Millisecond, "baca", "pikir"); got != "📖|" {
		t.Fatal(got)
	}
	if got := run(time.Hour, 0, "baca"); got != "" {
		t.Fatal(got)
	}
	// Mode bergerak tetap berganti, tapi berhenti sesudah empat kali selama apa pun pekerjaannya.
	_ = Configure(`{"groqKey":"g","reaction":"gerak"}`)
	if got := run(beat, 300*time.Millisecond, "baca"); got != "📖|👀|📖|👀|" {
		t.Fatal(got)
	}
	if got := run(10*time.Millisecond, 75*time.Millisecond, "dengar", "suara"); got != "🎧|🎙️|" {
		t.Fatal(got)
	}
	if got := run(time.Hour, 0, "baca"); got != "" {
		t.Fatal(got)
	}
	_ = Configure(`{"groqKey":"g","reaction":"mati"}`)
	if got := run(beat, 60*time.Millisecond, "baca"); got != "" {
		t.Fatal(got)
	}
	for cmd := range map[string]bool{"ai": true, "vn": true, "vn3": true, "berkas": true, "s": true, "qr": true} {
		if moods[moodOf(cmd)][0] == "" {
			t.Fatal(cmd)
		}
	}
}
