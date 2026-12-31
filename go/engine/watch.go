package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
)

// Menonton video lewat Gemini, gambar dan suaranya sekaligus. Video kecil dikirim langsung, yang lebih besar diunggah
// dulu ke penyimpanan sementara Gemini yang terhapus sendiri. Tautan YouTube dibuka Gemini tanpa diunduh.

const (
	videoInline = 14 << 20
	videoMost   = 50 << 20
)

var (
	uploadBase  = "https://generativelanguage.googleapis.com/upload/v1beta/files"
	uploadPause = 3 * time.Second

	reYouTube   = regexp.MustCompile(`(?i)https?://(?:www\.|m\.|music\.)?(?:youtube\.com/(?:watch\?\S*?\bv=|shorts/|live/|embed/)|youtu\.be/)([\w-]{11})`)
	reClipLinks = regexp.MustCompile(`(?i)https?://\S*(?:tiktok\.com/\S*|instagram\.com/(?:reel|p|tv)|facebook\.com/(?:reel|watch|share)|fb\.watch)\S*`)
)

// youTube mengembalikan tautan video yang disebut, atau kosong.
func youTube(texts ...string) string {
	for _, s := range texts {
		if m := reYouTube.FindStringSubmatch(s); m != nil {
			return "https://www.youtube.com/watch?v=" + m[1]
		}
	}
	return ""
}

var reAboutClip = regexp.MustCompile(`(?i)\b(?:video|jelas\w*|isi\w*|rangkum\w*|ringkas\w*|tonton|nonton|liat\w*|lihat\w*|apa|siapa|ini)\b`)

// closedClip mengenali tautan video yang tidak bisa dibuka AI.
func closedClip(q string) bool {
	return reClipLinks.MatchString(q) && (reAboutClip.MatchString(reClipLinks.ReplaceAllString(q, "")) || strings.TrimSpace(reClipLinks.ReplaceAllString(q, "")) == "")
}

// film mengembalikan video dari lampiran, termasuk yang dikirim sebagai berkas.
func (m media) film() (file whatsmeow.DownloadableMessage, size uint64, mime string, seconds uint32) {
	if m.video != nil {
		return m.video, m.video.GetFileLength(), m.video.GetMimetype(), m.video.GetSeconds()
	}
	if m.doc != nil && strings.HasPrefix(m.doc.GetMimetype(), "video/") {
		return m.doc, m.doc.GetFileLength(), m.doc.GetMimetype(), 0
	}
	return nil, 0, "", 0
}

// videoPart menyiapkan video lampiran untuk AI.
func (b *bot) videoPart(ctx context.Context, r *request, m media) (part, error) {
	file, size, mime, seconds := m.film()
	if size > videoMost {
		return part{}, userError("Videonya terlalu besar, batasnya 50 MB. Potong dulu, atau kirim tanpa pilihan HD.")
	}
	r.doing("lihat")
	data, err := b.wa.Download(ctx, file)
	if err != nil {
		logs.add("Unduhan video gagal, " + err.Error())
		return part{}, userError("Videonya tidak bisa diunduh. Kirim ulang ya.")
	}
	mime, _, _ = strings.Cut(mime, ";")
	if mime == "" {
		mime = "video/mp4"
	}
	p := part{mime: mime, coarse: seconds > 60 || seconds == 0 && len(data) > 8<<20}
	if len(data) <= videoInline {
		p.data = data
		return p, nil
	}
	if cfg().GeminiKey == "" {
		return part{}, userError("Kunci Gemini belum diisi di aplikasi MhyAi.")
	}
	if p.uri, err = uploadVideo(ctx, data, mime); err != nil {
		logs.add("Video gagal diunggah, " + err.Error())
		return part{}, userError("Videonya gagal dibuka AI. Coba kirim yang lebih pendek atau lebih kecil.")
	}
	return p, nil
}

// uploadVideo mengunggah video ke Files API lalu menunggu sampai siap ditonton.
func uploadVideo(ctx context.Context, data []byte, mime string) (string, error) {
	key := cfg().GeminiKey
	call := func(method, url string, head map[string]string, body []byte) (*http.Response, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("x-goog-api-key", key)
		for k, v := range head {
			req.Header.Set(k, v)
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, nil, errors.New("sambungan terputus")
		}
		defer resp.Body.Close()
		out, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err == nil && resp.StatusCode/100 != 2 {
			err = &apiError{service: "Gemini", status: resp.StatusCode, body: string(out)}
		}
		return resp, out, err
	}
	resp, _, err := call("POST", uploadBase, map[string]string{"X-Goog-Upload-Protocol": "resumable", "X-Goog-Upload-Command": "start",
		"X-Goog-Upload-Header-Content-Length": strconv.Itoa(len(data)), "X-Goog-Upload-Header-Content-Type": mime, "Content-Type": "application/json"},
		[]byte(`{"file":{"display_name":"video"}}`))
	if err != nil {
		return "", err
	}
	_, out, err := call("POST", resp.Header.Get("X-Goog-Upload-URL"), map[string]string{"X-Goog-Upload-Offset": "0", "X-Goog-Upload-Command": "upload, finalize"}, data)
	if err != nil {
		return "", err
	}
	type fileInfo struct {
		Name  string `json:"name"`
		URI   string `json:"uri"`
		State string `json:"state"`
	}
	var got struct {
		File fileInfo `json:"file"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		return "", err
	}
	file := got.File
	for range 40 {
		switch file.State {
		case "ACTIVE", "":
			if file.URI == "" {
				return "", errors.New("alamat videonya kosong")
			}
			return file.URI, nil
		case "FAILED":
			return "", errors.New("videonya tidak bisa diproses")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(uploadPause):
		}
		if _, out, err = call("GET", geminiBase+"/"+file.Name, nil, nil); err != nil {
			return "", err
		}
		file = fileInfo{}
		if err := json.Unmarshal(out, &file); err != nil {
			return "", err
		}
	}
	return "", errors.New("videonya terlalu lama diproses")
}
