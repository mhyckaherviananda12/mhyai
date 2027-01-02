package engine

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unicode"
)

// Suara tiruan milik pemilik bot, dipanggil dengan !vn1, !vn2, dan seterusnya. Yang
// disimpan di HP hanya nomor, nama, catatan gaya bicara, dan ciri suaranya. Rekamannya tidak disimpan.
type myVoice struct {
	N    int    `json:"n"`
	Name string `json:"name"`

	Style string `json:"style,omitempty"` // catatan gaya bicara untuk AI
}

const maxVoices = 20

var (
	voiceMu     sync.Mutex
	errNoVoice  = userError("Suara itu sudah tidak ada.")
	errTooShort = userError("Contoh suaranya kurang dari 10 detik.")
)

func toneFile(dir string, n int) string {
	return filepath.Join(dir, "suara-"+strconv.Itoa(n)+".bin")
}

func voiceFile(dir string) string { return filepath.Join(dir, "suara.json") }

func loadVoices(dir string) []myVoice {
	var list []myVoice
	if data, err := os.ReadFile(voiceFile(dir)); err == nil {
		_ = json.Unmarshal(data, &list)
	}
	return list
}

func saveVoices(dir string, list []myVoice) error {
	sort.Slice(list, func(i, j int) bool { return list[i].N < list[j].N })
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(voiceFile(dir)+".tmp", data, 0o600); err != nil {
		return err
	}
	return os.Rename(voiceFile(dir)+".tmp", voiceFile(dir))
}

func findVoice(dir string, n int) (myVoice, bool) {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	for _, v := range loadVoices(dir) {
		if v.N == n {
			return v, true
		}
	}
	return myVoice{}, false
}

// Voices mengembalikan daftar suara tiruan sebagai JSON.
func Voices(dir string) string {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	dropSounds(dir)
	type row struct {
		N    int    `json:"n"`
		Name string `json:"name"`
		Nick string `json:"nick,omitempty"`

		Call  string `json:"call"`
		Style string `json:"style,omitempty"`

		Extra []string `json:"extra,omitempty"` // contoh nada yang sudah ditambahkan
		Twin  string   `json:"twin"`            // bisa tidaknya dibuat sangat mirip, lihat twinState
	}
	list := []row{}
	saved := loadVoices(dir)
	calls := voiceCalls(saved)
	for _, v := range saved {
		list = append(list, row{v.N, v.Name, v.nick(), calls[v.N], v.Style, extrasOf(dir, v.N), twinState(dir, v.N)})
	}
	data, _ := json.Marshal(list)
	return string(data)
}

// wavSeconds menghitung panjang rekaman WAV 16 bit mono.
func wavSeconds(data []byte) float64 {
	pcm, rate, err := parseAudio("", data)
	if err != nil || rate <= 0 || len(data) < 12 || string(data[:4]) != "RIFF" {
		return 0
	}
	return float64(len(pcm)) / 2 / float64(rate)
}

var numberWords = strings.NewReplacer("3", "tiga", "4", "empat", "5", "lima", "7", "tujuh", "8", "delapan", "9", "sembilan")

func plainWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(numberWords.Replace(s)), func(r rune) bool { return !unicode.IsLetter(r) })
}

// heardShare menghitung bagian kata naskah yang terdengar berurutan.
func heardShare(want, heard string) float64 {
	a, b := plainWords(want), plainWords(heard)
	row := make([]int, len(b)+1)
	for _, w := range a {
		diag := 0
		for j, h := range b {
			up := row[j+1]
			if w == h {
				row[j+1] = diag + 1
			} else {
				row[j+1] = max(up, row[j])
			}
			diag = up
		}
	}
	if len(a) == 0 {
		return 0
	}
	return float64(row[len(b)]) / float64(len(a))
}

// AddVoice membentuk dan menyimpan ciri suaranya di HP dari satu rekaman WAV 24 kHz mono.
// Rekamannya sendiri tidak disimpan.
func AddVoice(dir, name string, sample []byte, host Host) (int, error) {
	if wavSeconds(sample) < 9.5 {
		return 0, errTooShort
	}
	tone, err := host.VoicePrint(sample)
	if err != nil {
		return 0, hostError(err)
	}

	voiceMu.Lock()
	defer voiceMu.Unlock()
	list := loadVoices(dir)
	if len(list) >= maxVoices {
		return 0, userError("Sudah " + strconv.Itoa(maxVoices) + " suara. Hapus salah satu dulu.")
	}
	used := map[int]bool{}
	for _, v := range list {
		used[v.N] = true
	}
	n := 1
	for used[n] {
		n++
	}
	name = voiceName(name, n)
	// Foldernya baru dibuat saat bot pertama kali menyala, padahal suara boleh ditambah sebelum itu.
	err = os.MkdirAll(dir, 0o700)
	if err == nil {
		err = os.WriteFile(toneFile(dir, n), tone, 0o600)
	}
	if err == nil {
		err = saveVoices(dir, append(list, myVoice{N: n, Name: name}))
	}
	if err != nil {
		if errors.Is(err, syscall.ENOSPC) {
			return 0, userError("Penyimpanan HP penuh. Kosongkan sedikit lalu coba lagi.")
		}
		logs.add("Suara gagal disimpan, " + err.Error())
		return 0, userError("Suaranya gagal disimpan di HP.")
	}
	logs.add("Suara tiruan " + strconv.Itoa(n) + " ditambahkan")
	return n, nil
}

// hostError membuang nama kelas Java dari pesan galat.
func hostError(err error) error {
	msg := err.Error()
	if i := strings.LastIndex(msg, "Exception: "); i >= 0 {
		msg = msg[i+len("Exception: "):]
	}
	return userError(msg)
}

// speakAs membacakan teks dengan suara tiruan, seluruhnya di HP.
func speakAs(host Host, dir string, n int, text string) ([]byte, int, error) {
	tone, err := os.ReadFile(toneFile(dir, n))
	if err != nil {
		return nil, 0, userError("Suara ini dari versi lama. Hapus di aplikasi MhyAi lalu tambahkan lagi.")
	}
	pcm, err := host.SpeakAs(stretchAll(text), packVoice(dir, n, tone))
	if err != nil {
		return nil, 0, hostError(err)
	}
	return pcm, 24000, nil
}

// RemoveVoice menghapus suara dari HP.
func RemoveVoice(dir string, n int) error {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	list := loadVoices(dir)
	for i, v := range list {
		if v.N == n {
			_ = os.Remove(toneFile(dir, n))
			for _, k := range extraKinds {
				_ = os.Remove(extraFile(dir, n, k))
			}
			return saveVoices(dir, append(list[:i], list[i+1:]...))
		}
	}
	return errNoVoice
}
