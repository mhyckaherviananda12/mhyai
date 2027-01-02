package engine

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	groqBase    = "https://api.groq.com/openai/v1"
	geminiBase  = "https://generativelanguage.googleapis.com/v1beta"
	cfBase      = "https://api.cloudflare.com/client/v4"
	geoBase     = "https://geocoding-api.open-meteo.com/v1"
	weatherBase = "https://api.open-meteo.com/v1"

	geminiTTS = []string{"gemini-3.1-flash-tts-preview", "gemini-2.5-flash-preview-tts", "gemini-3.8-flash-tts", "gemini-3.8-flash-lite-tts"}

	httpClient = &http.Client{Timeout: 5 * time.Minute}
)

const systemPrompt = "Kamu MhyAi, asisten di WhatsApp. Jawab dalam bahasa yang dipakai penanya, " +
	"biasanya bahasa Indonesia santai dan sopan, tanpa emoji. Jawab paling banyak tiga kalimat yang langsung ke intinya. " +
	"Lebih panjang hanya bila diminta rinci, diminta daftar atau langkah, atau jawabannya memang tidak lengkap tanpa itu. Pakai format WhatsApp, " +
	"yaitu *tebal* dan _miring_, tanpa tabel dan tanpa judul Markdown untuk jawaban pendek. Kalau tidak tahu, katakan terus terang. " +
	"Kamu bisa mengingat obrolan, memahami obrolan orang lain di sini bila ditanya, mencari di internet, membaca foto, menonton video kiriman dan tautan YouTube, mendengar VN, membaca PDF, Word, Excel, dan PowerPoint, serta membuat dokumen PDF dan Word yang bisa berisi foto kiriman, gambar dari internet, atau ilustrasi. " +
	"Tugas dan jawaban panjang otomatis dikirim sebagai PDF atau Word. " +
	"Perintahnya !menu, !ai, !cari, !rangkum, !berkas untuk membuat dokumen PDF, !word untuk dokumen Word, !ubah untuk mengubah Word ke PDF atau sebaliknya, !stop, !lupa untuk menghapus ingatan, " +
	"!vn cewe atau !vn cowo untuk pesan suara, !gambar, !sgambar, !s untuk stiker, !teks, !bulat, !nobg, !sgif, !foto, " +
	"!ingatkan, !qr, !pdf lalu !selesai, dan !cuaca. Jangan bilang fitur itu tidak ada. " +
	"Balasanmu langsung berisi jawaban. Jangan pernah mengawali balasan dengan perintah seperti !vn cowo atau !ai. " +
	"Sebut perintah hanya kalau ditanya cara memakai fiturnya, dan cukup perintah yang ditanyakan. " +
	"Bila ditanya bisa apa, jawab garis besarnya dalam dua kalimat lalu arahkan ke !menu, jangan mendaftar perintah satu per satu."

var (
	reLead         = regexp.MustCompile("(?i)^[\\s*_~`]*!\\s*(?:vn\\d{0,2}\\b(?:[ \\t]+(?:cewek|cowok|cewe|cowo)\\b)?|ai\\b)[*_~`]*")
	reAsksCommands = regexp.MustCompile(`(?i)\b(?:cara|gimana|bagaimana|perintah|menu)\b|!`)
)

// dropCommand membuang perintah yang kadang ditulis AI di awal balasannya, misalnya
// "*!vn cowo*". Perintah sebaris dengan teks dibiarkan bila yang ditanya cara pakainya.
func dropCommand(question, answer string) string {
	for {
		loc := reLead.FindStringIndex(answer)
		if loc == nil {
			return answer
		}
		rest := answer[loc[1]:]
		cut := " \t\r\n:,-"
		if strings.HasPrefix(strings.TrimLeft(rest, " \t\r:,-"), "\n") {
			cut = " \t\r\n"
		} else if reAsksCommands.MatchString(question) {
			return answer
		}
		body := strings.TrimLeft(rest, cut)
		if body == "" {
			return answer
		}
		answer = body
	}
}

// userError adalah galat yang pesannya boleh langsung dikirim ke pengguna.
type userError string

func (e userError) Error() string { return string(e) }

var errSlow = userError("AI-nya kelamaan menjawab. Coba lagi, atau pecah tugasnya jadi beberapa bagian.")

var errQuota = userError("Kuota gratisnya lagi habis. Coba lagi beberapa saat ya.")

type apiError struct {
	service string
	status  int
	body    string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("%s menjawab %d, %s", e.service, e.status, clip(e.body, 200))
}

func (e *apiError) user() error {
	low := strings.ToLower(e.body)
	switch {
	case e.status == 429:
		return errQuota
	case e.status == 401 || e.status == 403 || strings.Contains(low, "api key not valid") || strings.Contains(low, "invalid api key"):
		return userError("Kunci " + e.service + " ditolak. Cek lagi kuncinya di aplikasi MhyAi.")
	default:
		return userError(fmt.Sprintf("%s sedang bermasalah (kode %d), coba lagi sebentar.", e.service, e.status))
	}
}

func explain(err error) string {
	var u userError
	if errors.As(err, &u) {
		return string(u)
	}
	var a *apiError
	if errors.As(err, &a) {
		return a.user().Error()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errSlow.Error()
	}
	return "Gagal diproses, coba lagi ya."
}

func doRequest(ctx context.Context, service, method, address string, headers map[string]string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := httpClient.Do(req)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, errSlow
	}
	if err != nil {
		return nil, userError("Tidak bisa menghubungi " + service + ", cek internet HP bot.")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 40<<20))
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, errSlow
	}
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		return nil, &apiError{service, res.StatusCode, string(data)}
	}
	return data, nil
}

type turn struct {
	role string // user atau assistant
	text string
}

func groqOne(ctx context.Context, m brain, system string, turns []turn, most int) (string, error) {
	msgs := []map[string]string{{"role": "system", "content": system}}
	for _, t := range turns {
		msgs = append(msgs, map[string]string{"role": t.role, "content": t.text})
	}
	body, _ := json.Marshal(map[string]any{"model": m.name, "messages": msgs, "max_completion_tokens": most, "reasoning_effort": m.think})
	data, err := doRequest(ctx, "Groq", "POST", groqBase+"/chat/completions",
		map[string]string{"Authorization": "Bearer " + cfg().GroqKey, "Content-Type": "application/json"}, body)
	if err != nil {
		return "", err
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			Finish string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &out); err != nil || len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", userError("Jawaban AI kosong, coba tanya ulang.")
	}
	if out.Choices[0].Finish == "length" {
		logs.add("Jawaban " + m.name + " terpotong karena terlalu panjang")
	}
	return out.Choices[0].Message.Content, nil
}

type part struct {
	text   string
	mime   string
	data   []byte
	uri    string // video di YouTube atau yang sudah diunggah
	coarse bool   // cukup resolusi rendah, untuk video panjang
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text       string `json:"text"`
				Thought    bool   `json:"thought"`
				Ran        any    `json:"codeExecutionResult"`
				InlineData struct {
					MimeType string `json:"mimeType"`
					Data     string `json:"data"`
				} `json:"inlineData"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
}

func geminiCall(ctx context.Context, model string, payload any) (*geminiResponse, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	data, err := doRequest(ctx, "Gemini", "POST", geminiBase+"/models/"+model+":generateContent",
		map[string]string{"x-goog-api-key": cfg().GeminiKey, "Content-Type": "application/json"}, body)
	if err != nil {
		return nil, err
	}
	out := &geminiResponse{}
	if err := json.Unmarshal(data, out); err != nil {
		return nil, err
	}
	return out, nil
}

func geminiOne(ctx context.Context, m brain, system string, history []turn, parts []part) (string, error) {
	contents := []map[string]any{}
	for _, t := range history {
		role := "user"
		if t.role == "assistant" {
			role = "model"
		}
		contents = append(contents, map[string]any{"role": role, "parts": []map[string]any{{"text": t.text}}})
	}
	var ps []map[string]any
	for _, p := range parts {
		if p.uri != "" {
			at := map[string]string{"fileUri": p.uri}
			if p.mime != "" {
				at["mimeType"] = p.mime
			}
			ps = append(ps, map[string]any{"fileData": at})
		} else if p.data != nil {
			ps = append(ps, map[string]any{"inlineData": map[string]string{"mimeType": p.mime, "data": base64.StdEncoding.EncodeToString(p.data)}})
		} else {
			ps = append(ps, map[string]any{"text": p.text})
		}
	}
	contents = append(contents, map[string]any{"role": "user", "parts": ps})
	payload := map[string]any{
		"systemInstruction": map[string]any{"parts": []map[string]any{{"text": system}}},
		"contents":          contents,
	}
	restMu.Lock()
	plain := noThink[m.name]
	restMu.Unlock()
	if m.code {
		payload["tools"] = []map[string]any{{"code_execution": map[string]any{}}}
	}
	config := map[string]any{}
	if m.think != "" && !plain {
		config["thinkingConfig"] = map[string]any{"thinkingLevel": m.think}
	}
	for _, p := range parts {
		if p.coarse {
			config["mediaResolution"] = "MEDIA_RESOLUTION_LOW"
		}
	}
	if len(config) > 0 {
		payload["generationConfig"] = config
	}
	out, err := geminiCall(ctx, m.name, payload)
	var e *apiError
	if errors.As(err, &e) && e.status == http.StatusBadRequest && config["thinkingConfig"] != nil && strings.Contains(strings.ToLower(e.body), "think") {
		// Pengaturan berpikirnya tidak dikenal model ini, jadi dipakai bawaannya.
		restMu.Lock()
		noThink[m.name] = true
		restMu.Unlock()
		if delete(config, "thinkingConfig"); len(config) == 0 {
			delete(payload, "generationConfig")
		}
		out, err = geminiCall(ctx, m.name, payload)
	}
	if errors.As(err, &e) && e.status == http.StatusBadRequest && m.code {
		// Model ini tidak bisa menjalankan kode, jadi dihitung sendiri.
		delete(payload, "tools")
		out, err = geminiCall(ctx, m.name, payload)
	}
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	whole := ""
	if len(out.Candidates) > 0 {
		for _, p := range out.Candidates[0].Content.Parts {
			if p.Ran != nil { // tulisan sebelum hasil kodenya biasanya cuma rencana
				whole += sb.String()
				sb.Reset()
			}
			if !p.Thought {
				sb.WriteString(p.Text)
			}
		}
	}
	a := sb.String()
	if len(strings.TrimSpace(a))*2 < len(strings.TrimSpace(whole)) {
		a = whole + a
	}
	if strings.TrimSpace(a) == "" {
		return "", userError("AI tidak bisa menjawab yang itu.")
	}
	return a, nil
}

// chatAI menjalankan satu pekerjaan teks.
func chatAI(ctx context.Context, kind job, system string, history []turn, question string) (string, error) {
	return runAI(ctx, kind, system, history, []part{{text: question}})
}

func transcribe(ctx context.Context, audio []byte) (string, error) {
	c := cfg()
	if c.GroqKey != "" {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		name := "vn.ogg"
		if bytes.HasPrefix(audio, []byte("RIFF")) {
			name = "vn.wav"
		}
		f, _ := w.CreateFormFile("file", name)
		_, _ = f.Write(audio)
		_ = w.WriteField("model", "whisper-large-v3-turbo")
		_ = w.Close()
		data, err := doRequest(ctx, "Groq", "POST", groqBase+"/audio/transcriptions",
			map[string]string{"Authorization": "Bearer " + c.GroqKey, "Content-Type": w.FormDataContentType()}, buf.Bytes())
		if err == nil {
			var out struct {
				Text string `json:"text"`
			}
			if json.Unmarshal(data, &out) == nil && strings.TrimSpace(out.Text) != "" {
				return strings.TrimSpace(out.Text), nil
			}
		} else if c.GeminiKey == "" {
			return "", err
		}
	}
	mime := "audio/ogg"
	if bytes.HasPrefix(audio, []byte("RIFF")) {
		mime = "audio/wav"
	}
	return runAI(ctx, jobSee, "Tulis ulang ucapan di rekaman ini apa adanya. Keluarkan teksnya saja.", nil,
		[]part{{mime: mime, data: audio}})
}

var reRate = regexp.MustCompile(`rate=(\d+)`)

// parseAudio menerima WAV atau PCM mentah dan mengembalikan PCM 16 bit mono.
func parseAudio(mime string, data []byte) ([]byte, int, error) {
	rate := 24000
	if m := reRate.FindStringSubmatch(mime); m != nil {
		rate, _ = strconv.Atoi(m[1])
	}
	if len(data) > 44 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WAVE" {
		for i := 12; i+8 <= len(data); {
			id := string(data[i : i+4])
			n := int(binary.LittleEndian.Uint32(data[i+4 : i+8]))
			if id == "fmt " && i+16 <= len(data) {
				rate = int(binary.LittleEndian.Uint32(data[i+12 : i+16]))
			}
			if id == "data" {
				end := i + 8 + n
				if end > len(data) || n <= 0 {
					end = len(data)
				}
				return data[i+8 : end], rate, nil
			}
			i += 8 + n + n%2
		}
		return nil, 0, errors.New("WAV tanpa data")
	}
	if len(data) < 2 {
		return nil, 0, errors.New("audio kosong")
	}
	return data, rate, nil
}

func speak(ctx context.Context, text string, male bool, style string) ([]byte, int, error) {
	c := cfg()
	if c.GeminiKey == "" {
		return nil, 0, userError("Kunci Gemini belum diisi, jadi belum bisa VN.")
	}
	voice := c.VoiceCewe
	if male {
		voice = c.VoiceCowo
	}
	if style == "" {
		style = "naturally, like a friend talking"
	}
	config := func(voiceConfig any) map[string]any {
		return map[string]any{"responseModalities": []string{"AUDIO"}, "speechConfig": map[string]any{"voiceConfig": voiceConfig}}
	}
	old := map[string]any{
		"contents":         []map[string]any{{"parts": []map[string]any{{"text": "Say " + style + ": " + text}}}},
		"generationConfig": config(map[string]any{"prebuiltVoiceConfig": map[string]string{"voiceName": voice}}),
	}
	// Model 3.8 membaca isi text apa adanya, jadi gaya bicara ditaruh terpisah.
	current := map[string]any{
		"contents": []map[string]any{{"role": "user", "parts": []map[string]any{{
			"text": text, "speech_metadata": map[string]string{"style": style}}}}},
		"generationConfig": config(map[string]string{"voice": voice}),
	}
	return ttsRun(ctx, geminiTTS, func(model string) any {
		if strings.HasPrefix(model, "gemini-3.8") {
			return current
		}
		return old
	})
}

// ttsRun mencoba tiap model sampai ada yang mengembalikan suara.
func ttsRun(ctx context.Context, models []string, payload func(string) any) ([]byte, int, error) {
	var last error
	for _, model := range models {
		out, err := geminiCall(ctx, model, payload(model))
		if err != nil {
			last = err
			continue
		}
		if len(out.Candidates) > 0 {
			for _, p := range out.Candidates[0].Content.Parts {
				if p.InlineData.Data != "" {
					raw, err := base64.StdEncoding.DecodeString(p.InlineData.Data)
					if err != nil {
						return nil, 0, err
					}
					return parseAudio(p.InlineData.MimeType, raw)
				}
			}
		}
		last = userError("Suara tidak bisa dibuat.")
	}
	return nil, 0, last
}

func makeImage(ctx context.Context, prompt string) ([]byte, error) {
	c := cfg()
	if c.CFAccount == "" || c.CFToken == "" {
		return nil, userError("Account ID dan API Token Cloudflare belum diisi di aplikasi MhyAi.")
	}
	if c.GroqKey != "" || c.GeminiKey != "" {
		en, err := chatAI(ctx, jobLight, "Translate the request into one concise English prompt for an image generator. Reply with the prompt only.", nil, prompt)
		if err == nil && strings.TrimSpace(en) != "" {
			prompt = strings.Trim(strings.TrimSpace(en), `"`)
		}
	}
	return paint(ctx, prompt)
}

// paint menggambar dari deskripsi berbahasa Inggris.
func paint(ctx context.Context, prompt string) ([]byte, error) {
	c := cfg()
	if c.CFAccount == "" || c.CFToken == "" {
		return nil, userError("Account ID dan API Token Cloudflare belum diisi di aplikasi MhyAi.")
	}
	body, _ := json.Marshal(map[string]any{"prompt": clip(prompt, 2000), "steps": 4})
	data, err := doRequest(ctx, "Cloudflare", "POST",
		cfBase+"/accounts/"+url.PathEscape(c.CFAccount)+"/ai/run/@cf/black-forest-labs/flux-1-schnell",
		map[string]string{"Authorization": "Bearer " + c.CFToken, "Content-Type": "application/json"}, body)
	if err != nil {
		return nil, err
	}
	var out struct {
		Result struct {
			Image string `json:"image"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &out); err != nil || out.Result.Image == "" {
		return nil, userError("Gambar gagal dibuat, coba deskripsi lain.")
	}
	return base64.StdEncoding.DecodeString(out.Result.Image)
}

var weatherNames = map[int]string{
	0: "Cerah", 1: "Cerah berawan", 2: "Berawan sebagian", 3: "Mendung", 45: "Berkabut", 48: "Kabut tebal",
	51: "Gerimis ringan", 53: "Gerimis", 55: "Gerimis lebat", 56: "Gerimis beku", 57: "Gerimis beku lebat",
	61: "Hujan ringan", 63: "Hujan sedang", 65: "Hujan lebat", 66: "Hujan beku", 67: "Hujan beku lebat",
	71: "Salju ringan", 73: "Salju", 75: "Salju lebat", 77: "Butiran salju",
	80: "Hujan lokal ringan", 81: "Hujan lokal", 82: "Hujan lokal sangat lebat", 85: "Salju lokal", 86: "Salju lokal lebat",
	95: "Hujan petir", 96: "Hujan petir dan es", 99: "Badai petir dan es",
}

func weather(ctx context.Context, place string) (string, error) {
	data, err := doRequest(ctx, "Open-Meteo", "GET", geoBase+"/search?count=5&language=id&format=json&name="+url.QueryEscape(place), nil, nil)
	if err != nil {
		return "", err
	}
	type loc struct {
		Name    string  `json:"name"`
		Admin1  string  `json:"admin1"`
		Country string  `json:"country"`
		Code    string  `json:"country_code"`
		Lat     float64 `json:"latitude"`
		Lon     float64 `json:"longitude"`
	}
	var geo struct {
		Results []loc `json:"results"`
	}
	if err := json.Unmarshal(data, &geo); err != nil || len(geo.Results) == 0 {
		return "", userError("Tempat itu tidak ketemu. Coba nama kota atau kabupatennya.")
	}
	at := geo.Results[0]
	for _, r := range geo.Results {
		if r.Code == "ID" {
			at = r
			break
		}
	}
	data, err = doRequest(ctx, "Open-Meteo", "GET", fmt.Sprintf("%s/forecast?latitude=%.4f&longitude=%.4f&timezone=auto&forecast_days=3"+
		"&current=temperature_2m,relative_humidity_2m,apparent_temperature,weather_code,wind_speed_10m"+
		"&daily=weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max", weatherBase, at.Lat, at.Lon), nil, nil)
	if err != nil {
		return "", err
	}
	var w struct {
		Current struct {
			T    float64 `json:"temperature_2m"`
			RH   float64 `json:"relative_humidity_2m"`
			Feel float64 `json:"apparent_temperature"`
			Code int     `json:"weather_code"`
			Wind float64 `json:"wind_speed_10m"`
		} `json:"current"`
		Daily struct {
			Code []int     `json:"weather_code"`
			Max  []float64 `json:"temperature_2m_max"`
			Min  []float64 `json:"temperature_2m_min"`
			Rain []float64 `json:"precipitation_probability_max"`
		} `json:"daily"`
	}
	if err := json.Unmarshal(data, &w); err != nil {
		return "", err
	}
	var sb strings.Builder
	title := at.Name
	if at.Admin1 != "" && at.Admin1 != at.Name {
		title += ", " + at.Admin1
	}
	fmt.Fprintf(&sb, "*Cuaca %s*\n\nSekarang %s, %.0f°C (terasa %.0f°C)\nKelembapan %.0f%%\nAngin %.0f km/jam\n",
		title, weatherNames[w.Current.Code], w.Current.T, w.Current.Feel, w.Current.RH, w.Current.Wind)
	for i, name := range []string{"Hari ini", "Besok", "Lusa"} {
		if i < len(w.Daily.Code) && i < len(w.Daily.Max) && i < len(w.Daily.Min) && i < len(w.Daily.Rain) {
			fmt.Fprintf(&sb, "\n*%s*  %s, %.0f sampai %.0f°C, peluang hujan %.0f%%", name,
				weatherNames[w.Daily.Code[i]], w.Daily.Min[i], w.Daily.Max[i], w.Daily.Rain[i])
		}
	}
	return sb.String(), nil
}
