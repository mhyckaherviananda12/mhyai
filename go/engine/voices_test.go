package engine

import (
	"encoding/binary"
	"strings"
	"testing"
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

func TestSuaraTiruan(t *testing.T) {
	r := newRig(t)
	h := r.host
	old := heardText
	defer func() { heardText = old }()
	add := func(name string, seconds int) (int, error) {
		return AddVoice(r.dir, name, wavOf(seconds), wavOf(9), h)
	}
	refuse := func(why, want string, seconds int) {
		t.Helper()
		if _, err := add("Aku", seconds); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatal(why, err)
		}
	}
	refuse("contoh pendek", "10 detik", 5)
	script := Script(r.dir, false)
	if script != Script(r.dir, false) || script == Script(r.dir, true) {
		t.Fatal("naskah harus tetap sampai diganti")
	}
	script = Script(r.dir, false)
	refuse("rekaman lain", "persetujuan", 12)
	heardText = consentText
	refuse("tanpa kalimat acak", "acak", 12)
	heardText = consentText + " Kakek dia melihat dua burung biru di langit."
	refuse("kalimat acak lain", "acak", 12)
	heardText = strings.NewReplacer("tiga", "3", "empat", "4", "lima", "5", "tujuh", "7", "delapan", "8", "sembilan", "9", ".", "").Replace(script)
	h.stranger = true
	refuse("orang berbeda", "Suara di dua rekaman itu berbeda", 12)
	if _, err := add("Aku", 12); strings.Contains(err.Error(), "java") {
		t.Fatal(err)
	}
	h.stranger = false
	n, err := add("  Aku  *keren* sekali banget ", 12)
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if RemoveVoice(r.dir, 1) != nil {
		t.Fatal("gagal menghapus")
	}
	for _, old := range []string{heardText, firstScript} { // naskah yang sudah direkam tetap berlaku
		heardText = old
		if n, err = add("Aku keren", 12); err != nil || n != 1 {
			t.Fatal(n, err)
		}
		if old != firstScript {
			_ = RemoveVoice(r.dir, 1)
		}
	}
	heardText = Script(r.dir, false)
	if n, err = add("", 12); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if list := Voices(r.dir); strings.Contains(list, "tone") || !strings.Contains(list, `"name":"suara 2"`) {
		t.Fatal(list)
	}

	// Pemilik bisa memakai, orang lain tidak.
	h.calls = nil
	out := r.sayFrom(text("!vn1 sedih, sisa 2 hari"), true)
	if len(out) != 1 || out[0].AudioMessage == nil || len(h.calls) != 1 || h.calls[0] != "ciri sedih, sisa dua hari" {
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
	if got := textOfReply(t, r.sayFrom(text("!vn1 kasih nama vnspesial"), true)); !strings.Contains(got, "!vnspesial") || len(h.calls) != 0 {
		t.Fatal(got, h.calls)
	}
	chatText = "Tidur sana."
	vn("!vnspesial sedih, sisa 2 hari", "ciri sedih, sisa dua hari")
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
	if got := textOfReply(t, r.sayFrom(text("!ai vnspesial kasih nama vnbaru"), true)); !strings.Contains(got, "!vnbaru") {
		t.Fatal(got)
	}
	if got := textOfReply(t, r.sayFrom(text("!ai ganti nama vnbaru jadi aku keren"), true)); !strings.Contains(got, "!vnakukeren") {
		t.Fatal(got)
	}

	// Menu pemilik memuat suaranya, satu baris pendek. Menu orang lain tidak.
	mine := r.menuFor(&request{info: r.info(true)})
	if !strings.Contains(mine, "```!vnakukeren``` vn1") || !strings.Contains(mine, "```!vn2``` suara 2") {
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
	heardText = Script(r.dir, false)
	if n, err = add("Baru", 12); err != nil || n != 1 {
		t.Fatal("nomor kosong dipakai lagi", n, err)
	}
}
