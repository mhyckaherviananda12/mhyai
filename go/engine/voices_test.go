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
	if _, err := AddVoice(r.dir, "Aku", wavOf(5), wavOf(5)); err == nil || !strings.Contains(err.Error(), "10 detik") {
		t.Fatal("contoh pendek harus ditolak", err)
	}
	n, err := AddVoice(r.dir, "  Aku  *keren* sekali banget ", wavOf(12), wavOf(5))
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	sent := requests[len(requests)-1]
	for _, want := range []string{"/voices ", `"type":"replicated"`, `"source_audio"`, `"consent_audio"`, `"store":true`} {
		if !strings.Contains(sent, want) {
			t.Error("permintaan tambah suara tanpa", want)
		}
	}
	if n, err = AddVoice(r.dir, "", wavOf(12), wavOf(5)); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if list := Voices(r.dir); strings.Contains(list, "voice_") || !strings.Contains(list, `"name":"suara 2"`) {
		t.Fatal(list)
	}

	// Pemilik bisa memakai, orang lain tidak.
	out := r.sayFrom(text("!vn1 halo teman"), true)
	if len(out) != 1 || out[0].AudioMessage == nil {
		t.Fatal(out)
	}
	if last := requests[len(requests)-1]; !strings.Contains(last, `"voice":"voice_uji"`) || !strings.Contains(last, "gemini-3.8-flash-tts") {
		t.Fatal(clip(last, 600))
	}
	requests = nil
	if got := textOfReply(t, r.sayFrom(text("!vn1 halo"), false)); !strings.Contains(got, "pemilik") || len(requests) != 0 {
		t.Fatal(got, requests)
	}
	if got := textOfReply(t, r.sayFrom(text("!vn7 halo"), true)); !strings.Contains(got, "nomor 7") {
		t.Fatal(got)
	}

	// Menu pemilik memuat suaranya, satu baris pendek. Menu orang lain tidak.
	mine := r.menuFor(&request{info: r.info(true)})
	if !strings.Contains(mine, "```!vn1``` Aku keren") || !strings.Contains(mine, "```!vn2``` suara 2") {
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
	if last := requests[len(requests)-1]; !strings.Contains(last, "/voices/voice_uji") {
		t.Fatal(last)
	}
	if n, err = AddVoice(r.dir, "Baru", wavOf(12), wavOf(5)); err != nil || n != 1 {
		t.Fatal("nomor kosong dipakai lagi", n, err)
	}
}
