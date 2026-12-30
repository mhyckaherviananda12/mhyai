package engine

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func wavOf(seconds int) []byte {
	pcm := make([]byte, seconds*48000)
	head := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x00\x00\x00\x00\x00\x00\x00\x00\x02\x00\x10\x00data\x00\x00\x00\x00")
	binary.LittleEndian.PutUint32(head[4:], uint32(36+len(pcm)))
	binary.LittleEndian.PutUint32(head[24:], 24000)
	binary.LittleEndian.PutUint32(head[28:], 48000)
	binary.LittleEndian.PutUint32(head[40:], uint32(len(pcm)))
	return append(head, pcm...)
}

// Suara boleh ditambah sebelum bot pernah dinyalakan, saat folder mesinnya belum ada.
func TestSuaraSebelumBotMenyala(t *testing.T) {
	r := newRig(t)
	dir := filepath.Join(t.TempDir(), "engine")
	n, err := AddVoice(dir, "Aku", wavOf(12), r.host)
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if _, ok := findVoice(dir, 1); !ok {
		t.Fatal("suaranya tidak tersimpan")
	}
	if tone, err := os.ReadFile(toneFile(dir, 1)); err != nil || len(tone) == 0 {
		t.Fatal("ciri suaranya tidak tersimpan", err)
	}
}

func TestSuaraTiruan(t *testing.T) {
	r := newRig(t)
	h := r.host
	add := func(name string, seconds int) (int, error) {
		return AddVoice(r.dir, name, wavOf(seconds), h)
	}
	if _, err := add("Aku", 5); err == nil || !strings.Contains(err.Error(), "10 detik") {
		t.Fatal("contoh pendek harus ditolak", err)
	}
	n, err := add("  Aku  *keren* sekali banget ", 12)
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if RemoveVoice(r.dir, 1) != nil {
		t.Fatal("gagal menghapus")
	}
	if n, err = add("Aku keren", 12); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if n, err = add("", 12); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if list := Voices(r.dir); strings.Contains(list, "tone") || !strings.Contains(list, `"name":"suara 2"`) {
		t.Fatal(list)
	}

	// Nomor yang didaftarkan boleh memakai di mode publik maupun privat, tetapi tidak boleh mengganti namanya.
	friend := r.info(false)
	friend.Sender = types.NewJID("6281299990000", types.DefaultUserServer)
	friend.Chat = friend.Sender
	asFriend := func(s string) []*waE2E.Message {
		r.seq++
		r.wa.sent = nil
		info := friend
		info.ID, info.Timestamp = fmt.Sprintf("FRIEND%d", r.seq), r.now()
		r.handle(&events.Message{Message: text(s), Info: info})
		return r.wa.sent
	}
	for _, mode := range []string{"false", "true"} {
		_ = Configure(`{"groqKey":"g","geminiKey":"m","private":` + mode + `,"owner":"0811 1111 1111,0812 9999 0000"}`)
		h.calls = nil
		out := asFriend("!vn1 halo semua")
		if len(out) != 1 || out[0].AudioMessage == nil || len(h.calls) != 1 {
			t.Fatal(mode, out, h.calls)
		}
		if got := textOfReply(t, asFriend("!vn1 kasih nama vnbajakan")); !strings.Contains(got, "pemilik") {
			t.Fatal(got)
		}
		if menu := r.menuFor(&request{info: friend}); !strings.Contains(menu, "!akukeren") {
			t.Fatal(menu)
		}
	}
	_ = Configure(`{"groqKey":"g","geminiKey":"m","owner":"0811 1111 1111"}`)
	if menu := r.menuFor(&request{info: friend}); strings.Contains(menu, "!akukeren") {
		t.Fatal(menu)
	}
	if got := textOfReply(t, asFriend("!vn1 halo")); !strings.Contains(got, "pemilik") {
		t.Fatal(got)
	}

	// Pemilik bisa memakai, orang lain tidak.
	h.calls = nil
	out := r.sayFrom(text("!vn1 sedih, sisa 2 hari"), true)
	if len(out) != 1 || out[0].AudioMessage == nil || len(h.calls) != 1 || h.calls[0] != "ciri [sedih] sedih, sisa dua hari" {
		t.Fatal(out, h.calls)
	}
	if len(requests) > 0 && strings.Contains(requests[len(requests)-1], "tts") {
		t.Fatal("suara tiruan tidak boleh memakai jatah Gemini")
	}
	requests = nil
	if got := textOfReply(t, r.sayFrom(text("!vn1 halo"), false)); !strings.Contains(got, "pemilik") || len(requests) != 0 {
		t.Fatal(got, requests)
	}
	if got := textOfReply(t, r.sayFrom(text("!vn7 halo"), true)); !strings.Contains(got, "nomor 7") {
		t.Fatal(got)
	}

	// AI menyusun isinya, lalu dibacakan suara yang diminta.
	h.calls = nil
	chatText = "Woi, jangan begadang terus."
	defer func() { chatText = "**Halo** dari Groq" }()
	out = r.sayFrom(text("!ai ceramahin dia pake suara vn1"), true)
	if len(out) != 1 || out[0].AudioMessage == nil || len(h.calls) != 1 || h.calls[0] != "ciri Woi, jangan begadang terus." {
		t.Fatal(out, h.calls)
	}
	if got := textOfReply(t, r.sayFrom(text("!ai ceramahin dia pake suara vn1"), false)); !strings.Contains(got, "pemilik") {
		t.Fatal(got)
	}
	h.calls = nil
	out = r.sayFrom(text("!ai ceramahin dia pake vn cowo"), true)
	if len(out) != 1 || out[0].AudioMessage == nil || len(h.calls) != 0 {
		t.Fatal(out, h.calls)
	}

	// Pesan suara terakhir bisa diulang, diganti suaranya, atau diubah, tanpa menyebut suaranya lagi.
	vn := func(q, want string) {
		t.Helper()
		h.calls = nil
		out := r.sayFrom(text(q), true)
		if len(out) != 1 || out[0].AudioMessage == nil || strings.Join(h.calls, "|") != want {
			t.Fatalf("%q, %v %q", q, out, h.calls)
		}
	}
	vn("!ai ceramahin dia pake suara vn1", "ciri Woi, jangan begadang terus.")
	vn("ulangi dong", "ciri Woi, jangan begadang terus.")
	chatText = "Woi, tidur sekarang."
	vn("lebih galak", "ciri Woi, tidur sekarang.")
	vn("ganti suara cowok", "")
	vn("pake vn1 aja", "ciri Woi, tidur sekarang.")
	chatText = "REVISI"
	vn("yg galaaak dkit napa", "ciri REVISI")
	chatText = "Jam sembilan."
	if got := textOfReply(t, r.sayFrom(text("sekarang jam berapa"), true)); got != chatText {
		t.Fatal(got)
	}
	if got := textOfReply(t, r.sayFrom(text("lebih enak kopi apa teh"), true)); got != chatText {
		t.Fatal(got)
	}

	// Nama suara menjadi perintahnya.
	h.calls = nil
	if got := textOfReply(t, r.sayFrom(text("!vn1 kasih nama vnspesial"), true)); !strings.Contains(got, "dipanggil !spesial.") || len(h.calls) != 0 {
		t.Fatal(got, h.calls)
	}
	chatText = "Tidur sana."
	vn("!vnspesial sedih, sisa 2 hari", "ciri [sedih] sedih, sisa dua hari")
	vn("!spesial sedih, sisa 2 hari", "ciri [sedih] sedih, sisa dua hari")
	vn("! Spesial sedih, sisa 2 hari", "ciri [sedih] sedih, sisa dua hari")
	vn("!ai ceramahin dia pake suara vnspesial", "ciri Tidur sana.")
	vn("!ai ceramahin dia pake suara spesial", "ciri Tidur sana.")
	if got := textOfReply(t, r.sayFrom(text("!vnspesial halo"), false)); !strings.Contains(got, "pemilik") {
		t.Fatal(got)
	}
	if out := r.sayFrom(text("!vnngawur halo"), true); len(out) != 0 {
		t.Fatal(out)
	}
	if got := textOfReply(t, r.sayFrom(text("!vn2 kasih nama spesial"), true)); !strings.Contains(got, "sudah dipakai") {
		t.Fatal(got)
	}
	if got := textOfReply(t, r.sayFrom(text("!ai vnspesial kasih nama vnbaru"), true)); !strings.Contains(got, "dipanggil !baru.") {
		t.Fatal(got)
	}
	if got := textOfReply(t, r.sayFrom(text("!ai ganti nama vnbaru jadi aku keren"), true)); !strings.Contains(got, "dipanggil !akukeren.") {
		t.Fatal(got)
	}

	// Menu pemilik memuat suaranya, satu baris pendek. Menu orang lain tidak.
	mine := r.menuFor(&request{info: r.info(true)})
	if !strings.Contains(mine, "```!akukeren``` suara 1") || !strings.Contains(mine, "```!vn2``` suara 2") {
		t.Fatal(mine)
	}
	for _, line := range strings.Split(mine, "\n") {
		if visible := strings.NewReplacer("> ", "", "```", "").Replace(line); strings.HasPrefix(line, "> ") && len([]rune(visible)) > 24 {
			t.Error("baris menu kepanjangan", visible)
		}
	}
	if other := r.menuFor(&request{info: r.info(false)}); other != menuText {
		t.Fatal(other)
	}

	if err := RemoveVoice(r.dir, 1); err != nil {
		t.Fatal(err)
	}
	if n, err = add("Baru", 12); err != nil || n != 1 {
		t.Fatal("nomor kosong dipakai lagi", n, err)
	}
}

func TestPanggilanSuara(t *testing.T) {
	calls := voiceCalls([]myVoice{{N: 1, Name: "Windi"}, {N: 2, Name: "foto"}, {N: 3, Name: "windi"}, {N: 4, Name: "suara 4"}, {N: 5, Name: "vnBudi Santoso"}})
	for n, want := range map[int]string{1: "windi", 2: "vnfoto", 3: "vn3", 4: "vn4", 5: "budisantoso"} {
		if calls[n] != want {
			t.Errorf("suara %d dipanggil %q, harusnya %q", n, calls[n], want)
		}
	}
	r := newRig(t)
	_ = saveVoices(r.dir, []myVoice{{N: 1, Name: "Windi"}, {N: 2, Name: "foto"}})
	for in, want := range map[string]string{
		"!windi halo windi": "!vn1 halo windi", "!WINDI": "!vn1", "!vnwindi halo": "!vn1 halo", "MhyAi, !windi halo": "MhyAi, !vn1 halo",
		"!foto": "!foto", "!vnfoto halo": "!vn2 halo", "!windia halo": "!windia halo", "windi halo": "windi halo", "!ai halo pake suara windi": "!ai halo pake suara vn1",
	} {
		if got := r.numbered(in); got != want {
			t.Errorf("%q menjadi %q", in, got)
		}
	}
}
