package engine

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Suara tiruan milik pemilik bot, dipanggil dengan !vn1, !vn2, dan seterusnya. Yang
// disimpan di HP hanya nomor, nama, dan ID dari Google. Rekamannya tidak disimpan.
// Google mewajibkan rekaman persetujuan dari orang yang suaranya ditiru.
type myVoice struct {
	N    int    `json:"n"`
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

const (
	voiceModel = "gemini-3.8-flash-tts"
	maxVoices  = 20
)

var (
	voiceMu     sync.Mutex
	customTTS   = []string{voiceModel, "gemini-3.8-flash-lite-tts"}
	errNoKeyVN  = userError("Isi dulu kunci Gemini, lalu simpan.")
	errNoVoice  = userError("Suara itu sudah tidak ada.")
	errTooShort = userError("Contoh suaranya kurang dari 10 detik.")
)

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

// Voices mengembalikan daftar suara tiruan sebagai JSON, tanpa ID Google.
func Voices(dir string) string {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	list := []myVoice{}
	for _, v := range loadVoices(dir) {
		v.ID = ""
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

// AddVoice mendaftarkan suara baru ke Google dan mengembalikan nomornya. Kedua rekaman
// berupa WAV 24 kHz mono.
func AddVoice(dir, name string, sample, consent []byte) (int, error) {
	if cfg().GeminiKey == "" {
		return 0, errNoKeyVN
	}
	if wavSeconds(sample) < 9.5 {
		return 0, errTooShort
	}
	if wavSeconds(consent) < 2 {
		return 0, userError("Rekaman persetujuannya terlalu pendek. Bacakan kalimatnya sampai habis.")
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

	audio := func(data []byte) map[string]string {
		return map[string]string{"mime_type": "audio/wav", "data": base64.StdEncoding.EncodeToString(data)}
	}
	body, err := json.Marshal(map[string]any{"store": true, "voice": map[string]any{
		"model": voiceModel, "type": "replicated", "display_name": "MhyAi " + name,
		"replicated": map[string]any{"source_audio": audio(sample), "consent_audio": audio(consent)},
	}})
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	data, err := doRequest(ctx, "Gemini", "POST", geminiBase+"/voices",
		map[string]string{"x-goog-api-key": cfg().GeminiKey, "Content-Type": "application/json"}, body)
	if err != nil {
		return 0, voiceError(err)
	}
	var out struct {
		ID    string `json:"id"`
		Voice struct {
			ID string `json:"id"`
		} `json:"voice"`
	}
	_ = json.Unmarshal(data, &out)
	id := out.ID
	if id == "" {
		id = out.Voice.ID
	}
	if id == "" {
		return 0, userError("Google tidak mengembalikan ID suara, coba lagi.")
	}
	if err := saveVoices(dir, append(list, myVoice{N: n, ID: id, Name: name})); err != nil {
		return 0, userError("Suara jadi di Google tetapi gagal disimpan di HP.")
	}
	logs.add("Suara tiruan " + strconv.Itoa(n) + " ditambahkan")
	return n, nil
}

// voiceError menerjemahkan penolakan Google, dan menyertakan alasan aslinya.
func voiceError(err error) error {
	var api *apiError
	if !errors.As(err, &api) {
		return err
	}
	var out struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal([]byte(api.body), &out)
	why := clip(strings.TrimSpace(out.Error.Message), 300)
	msg := "Google menolak (" + strconv.Itoa(api.status) + ")."
	switch api.status {
	case 403:
		msg = "Google menolak kunci ini. Tiru suara kemungkinan butuh billing aktif di akun Google-mu."
	case 429:
		msg = "Jatah Gemini untuk tiru suara habis atau belum ada di akun ini."
	case 400:
		msg = "Google menolak rekamannya. Pastikan dua rekaman dari orang yang sama dan kalimat persetujuannya lengkap."
	}
	if why != "" {
		msg += " Kata Google, " + why
	}
	return userError(msg)
}

// RemoveVoice menghapus suara di Google lalu di HP.
func RemoveVoice(dir string, n int) error {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	list := loadVoices(dir)
	for i, v := range list {
		if v.N != n {
			continue
		}
		if cfg().GeminiKey == "" {
			return errNoKeyVN
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_, err := doRequest(ctx, "Gemini", "DELETE", geminiBase+"/voices/"+url.PathEscape(v.ID),
			map[string]string{"x-goog-api-key": cfg().GeminiKey}, nil)
		var api *apiError
		if err != nil && !(errors.As(err, &api) && api.status == 404) {
			return userError("Belum terhapus di Google, coba lagi. " + voiceError(err).Error())
		}
		return saveVoices(dir, append(list[:i], list[i+1:]...))
	}
	return errNoVoice
}
