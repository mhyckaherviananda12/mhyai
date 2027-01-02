package engine

import (
	"bytes"
	"context"
	"encoding/binary"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"time"
)

// Mesin suara yang sangat mirip hanya dipakai untuk suara yang pemiliknya membaca satu kalimat acak langsung di HP ini.
// Kalimatnya selalu baru, jadi tidak bisa dipenuhi dengan rekaman yang sudah ada.

// Nama isian di berkas suara, sama dengan VoiceLab di Android.
const (
	twinKey    = "kembar"
	consentKey = "izin"
)

var (
	readWho   = []string{"Aku", "Kakakku", "Temanku", "Adikku", "Tetanggaku", "Pamanku"}
	readDo    = []string{"membeli", "membawa", "mencari", "menyimpan", "menjual", "mencuci"}
	readCount = []string{"tiga", "empat", "lima", "tujuh", "delapan", "sembilan"}
	readThing = []string{"payung", "sepatu", "mangga", "lampu", "ember", "bantal", "jendela", "kelapa", "gelas", "sepeda"}
	readColor = []string{"merah", "kuning", "hijau", "biru", "ungu", "cokelat"}
	readPlace = []string{"pasar", "stasiun", "pantai", "sekolah", "bengkel", "gunung", "terminal"}
	readDay   = []string{"Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
)

func pick(list []string) string { return list[rand.IntN(len(list))] }

// VoiceSentence menyusun kalimat acak yang dibaca pemilik suara.
func VoiceSentence() string {
	return "Aku setuju suaraku ditiru. " + pick(readWho) + " " + pick(readDo) + " " + pick(readCount) + " " + pick(readThing) + " " +
		pick(readColor) + " di " + pick(readPlace) + " hari " + pick(readDay) + "."
}

// ProveVoice memastikan kalimatnya benar dibaca dan yang membaca adalah pemilik suaranya, lalu mencatat izinnya.
func ProveVoice(dir string, n int, sentence string, live []byte, host Host) error {
	if _, ok := findVoice(dir, n); !ok {
		return errNoVoice
	}
	if wavSeconds(live) < 3 {
		return userError("Rekamannya terlalu pendek. Baca kalimatnya sampai selesai.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	heard, err := transcribe(ctx, live)
	if err != nil {
		return userError("Bacaannya belum bisa diperiksa. " + explain(err))
	}
	if heardShare(sentence, heard) < 0.7 {
		return userError("Yang terdengar \"" + clip(heard, 90) + "\". Baca persis kalimat yang tertulis, pelan saja.")
	}
	tone, err := os.ReadFile(toneFile(dir, n))
	if err != nil {
		return errNoVoice
	}
	tone, err = host.VoiceConsent(tone, live)
	if err != nil {
		return hostError(err)
	}
	voiceMu.Lock()
	defer voiceMu.Unlock()
	if err := os.WriteFile(toneFile(dir, n), tone, 0o600); err != nil {
		logs.add("Izin suara gagal disimpan, " + err.Error())
		return userError("Izinnya gagal disimpan di HP.")
	}
	logs.add("Suara tiruan " + strconv.Itoa(n) + " diizinkan pemiliknya")
	return nil
}

// twinState menjawab apakah suara ini bisa dibuat sangat mirip. "lama" berarti rekamannya perlu ditambahkan lagi,
// "kunci" berarti menunggu pemiliknya membaca kalimat izin, dan "izin" berarti sudah.
func twinState(dir string, n int) string {
	data, err := os.ReadFile(toneFile(dir, n))
	if err != nil || !bytes.HasPrefix(data, []byte("MHYS")) {
		return "lama"
	}
	found := map[string]bool{}
	for data = data[4:]; len(data) > 5; {
		name := int(data[0])
		if len(data) < name+5 {
			break
		}
		size := int(binary.LittleEndian.Uint32(data[1+name:]))
		found[string(data[1:1+name])] = true
		if size < 0 || size > len(data)-name-5 {
			break
		}
		data = data[name+5+size:]
	}
	switch {
	case !found[twinKey]:
		return "lama"
	case found[consentKey]:
		return "izin"
	}
	return "kunci"
}

// Note menambah satu baris ke Catatan dari sisi Android.
func Note(text string) { logs.add(strings.TrimSpace(text)) }
