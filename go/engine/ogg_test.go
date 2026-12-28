package engine

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
)

// data uji dibuat oleh penyandi dan penulis Ogg bawaan Android (emulator CI).
func TestRebuildOpus(t *testing.T) {
	in, err := os.ReadFile("testdata/android.ogg")
	if err != nil {
		t.Fatal(err)
	}
	before, _, err := oggPackets(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := rebuildOpus(in, 96000)
	if err != nil {
		t.Fatal(err)
	}
	after, _, err := oggPackets(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != len(after) {
		t.Fatalf("jumlah paket berubah, %d jadi %d", len(before), len(after))
	}
	for i := range before {
		if !bytes.Equal(before[i], after[i]) {
			t.Fatalf("paket %d berubah", i)
		}
	}
	last, pages := 0, 0
	for p := 0; p < len(out); pages++ {
		n := int(out[p+26])
		size := 27 + n
		for _, l := range out[p+27 : p+27+n] {
			size += int(l)
		}
		page := bytes.Clone(out[p : p+size])
		want := binary.LittleEndian.Uint32(page[22:])
		binary.LittleEndian.PutUint32(page[22:], 0)
		if oggCRC(page) != want {
			t.Fatalf("CRC halaman %d salah", pages)
		}
		last, p = p, p+size
	}
	if out[last+5]&oggEOS == 0 {
		t.Fatal("halaman terakhir tidak ditandai selesai")
	}
	if g := binary.LittleEndian.Uint64(out[last+6:]); g != 96000+156 {
		t.Fatalf("granule terakhir %d", g)
	}
	if pages != 5 {
		t.Fatalf("halaman %d", pages)
	}
	if path := os.Getenv("MHYAI_OGG_OUT"); path != "" {
		_ = os.WriteFile(path, out, 0o600)
	}
}

func TestRebuildOpusRejectsOtherData(t *testing.T) {
	for _, in := range [][]byte{nil, []byte("RIFF....WAVE"), []byte("OggS\x00")} {
		if _, err := rebuildOpus(in, 0); err == nil {
			t.Fatalf("harus gagal untuk %q", in)
		}
	}
}

func TestTo48k(t *testing.T) {
	in := []byte{0, 0, 100, 0}
	got := to48k(in, 24000)
	want := []byte{0, 0, 50, 0, 100, 0, 100, 0}
	if !bytes.Equal(got, want) {
		t.Fatalf("hasil %v", got)
	}
	if !bytes.Equal(to48k(in, 48000), in) {
		t.Fatal("48 kHz tidak boleh diubah")
	}
}
