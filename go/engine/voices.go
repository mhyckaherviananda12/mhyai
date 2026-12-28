package engine

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Suara tiruan milik pemilik bot, dipanggil dengan !vn1, !vn2, dan seterusnya. Yang
// disimpan di HP hanya nomor, nama, dan ciri suaranya. Rekamannya tidak disimpan. Pemilik
// suara harus membaca naskah persetujuan, dan suaranya dicocokkan dengan rekaman contoh.
type myVoice struct {
	N    int    `json:"n"`
	Name string `json:"name"`
}

const (
	maxVoices   = 20
	consentText = "Saya pemilik suara ini dan saya setuju suara saya ditiru di aplikasi MhyAi."
)

var (
	voiceMu     sync.Mutex
	errNoKeyVN  = userError("Isi dulu kunci Groq atau Gemini, untuk mengecek rekaman persetujuan.")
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
	list := []myVoice{}
	for _, v := range loadVoices(dir) {
		list = append(list, v)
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

// firstScript berlaku sejak sebelum naskah lama disimpan, dan sudah dibacakan pemilik suaranya.
const firstScript = consentText + " Guru saya membawa delapan piring hitam di dapur. Paman saya membawa delapan piring hijau di sekolah."

func oldScripts(dir string) []string {
	data, _ := os.ReadFile(filepath.Join(dir, "naskah-lama.txt"))
	return append(strings.Split(strings.TrimSpace(string(data)), "\n"), firstScript)
}

// keepScript menyimpan naskah lama, supaya orang yang sudah merekam tidak perlu merekam ulang.
func keepScript(dir, script string) {
	list := []string{script}
	for _, s := range oldScripts(dir) {
		if s != "" && s != script && s != firstScript && len(list) < 50 {
			list = append(list, s)
		}
	}
	_ = os.WriteFile(filepath.Join(dir, "naskah-lama.txt"), []byte(strings.Join(list, "\n")), 0o600)
}

// Script mengembalikan naskah persetujuan yang sedang berlaku. Kalimat acaknya membuktikan
// rekaman persetujuan memang dibuat untuk suara ini, bukan potongan dari tempat lain.
func Script(dir string, fresh bool) string {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	path := filepath.Join(dir, "naskah.txt")
	if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
		if !fresh {
			return string(data)
		}
		keepScript(dir, string(data))
	}
	pick := func(list string) string {
		words := strings.Split(list, "|")
		return words[rand.IntN(len(words))]
	}
	text := consentText
	for range 2 {
		text += " " + pick("Kakak|Paman|Tetangga|Guru|Adik|Sepupu") + " saya " + pick("membawa|membeli|menyimpan|mencari|mencuci|menjual") + " " +
			pick("tiga|empat|lima|tujuh|delapan|sembilan") + " " + pick("payung|sepatu|mangga|kursi|topi|piring|semangka|bantal") + " " +
			pick("merah|kuning|hijau|putih|hitam|cokelat") + " di " + pick("pasar|sekolah|stasiun|dapur|lapangan|terminal|kebun") + "."
	}
	_ = os.MkdirAll(dir, 0o700)
	_ = os.WriteFile(path, []byte(text), 0o600)
	return text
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

// checkScript memastikan persetujuan dan kalimat acaknya sama-sama dibaca.
func checkScript(script, heard string) error {
	random := strings.TrimPrefix(script, consentText)
	if heardShare(consentText, heard) < 0.75 {
		return userError("Kalimat persetujuannya tidak terdengar lengkap. Yang terdengar, " + clip(heard, 200))
	}
	if heardShare(random, heard) < 0.75 {
		return userError("Kalimat acaknya tidak cocok dengan naskah yang tampil. Yang terdengar, " + clip(heard, 200))
	}
	return nil
}

// AddVoice memeriksa persetujuan lalu menyimpan ciri suaranya di HP. Kedua rekaman berupa WAV
// 24 kHz mono dan tidak disimpan. Host menolak bila pembicara keduanya berbeda.
func AddVoice(dir, name string, sample, consent []byte, host Host) (int, error) {
	if c := cfg(); c.GroqKey == "" && c.GeminiKey == "" {
		return 0, errNoKeyVN
	}
	if wavSeconds(sample) < 9.5 {
		return 0, errTooShort
	}
	if wavSeconds(consent) < 5 {
		return 0, userError("Rekaman persetujuannya terlalu pendek. Naskahnya harus dibaca sampai habis.")
	}
	script := Script(dir, false)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	heard, err := transcribe(ctx, consent)
	if err != nil {
		return 0, err
	}
	if err := checkScript(script, heard); err != nil {
		known := false
		for _, old := range oldScripts(dir) {
			known = known || (old != "" && checkScript(old, heard) == nil)
		}
		if !known {
			return 0, err
		}
	}
	tone, err := host.VoicePrint(sample, consent)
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
	name = strings.Join(strings.Fields(strings.NewReplacer("*", "", "_", " ", "`", "", "~", "").Replace(name)), " ")
	if name == "" {
		name = "suara " + strconv.Itoa(n)
	}
	name = strings.TrimSpace(clip(name, 30))
	err = os.WriteFile(toneFile(dir, n), tone, 0o600)
	if err == nil {
		err = saveVoices(dir, append(list, myVoice{N: n, Name: name}))
	}
	if err != nil {
		return 0, userError("Suaranya gagal disimpan di HP.")
	}
	// Suara berikutnya mendapat naskah baru.
	keepScript(dir, script)
	_ = os.Remove(filepath.Join(dir, "naskah.txt"))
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
	pcm, err := host.SpeakAs(stretchAll(text), tone)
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
			return saveVoices(dir, append(list[:i], list[i+1:]...))
		}
	}
	return errNoVoice
}
