package engine

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"
)

// speech adalah pesan suara terakhir di satu obrolan.
type speech struct {
	Text  string `json:"text"`
	Own   int    `json:"own,omitempty"` // nomor suara tiruan, 0 untuk suara biasa
	Male  bool   `json:"male,omitempty"`
	Style string `json:"style,omitempty"`
	At    int64  `json:"at"`
	Turns int    `json:"turns"`
}

var (
	reTweak = words(`lebih|agak|kurang(?:in|i|an)?|terlalu|kepanjangan|kependekan|(?:buat|bikin|tulis)(?:in|kan)?\s+(?:ulang|lebih)|` +
		`hapus(?:in|kan)?|hilang(?:in|kan)|buang(?:in)?|ganti(?:in|kan)?|ubah(?:in)?|tambah(?:in|kan|i)?|perbaiki|benerin|betulin|` +
		`panjangin|pendekin|singkatin|galakin|lucuin|alusin|halusin|revisi(?:in)?`)
	reRepeat = regexp.MustCompile(`(?i)^(?:tolong\s+|coba\s+)?(?:ulang(?:i|in)?|sekali lagi|lagi|kirim(?:in|kan)?\s+(?:ulang|lagi))(?:[\s,]+(?:lagi|dong|ya+|deh|vn|vnnya|suaranya|yang tadi|itu|tadi))*[\s.!]*$`)
	reSwitch = words(`ganti(?:in|kan)?|ubah(?:in)?|coba|sekarang|jadi|jadiin|ke|ulang(?:i|in)?|lagi|sekali|yang|tadi|itu|ini|sama|tapi|suara(?:nya)?|vn(?:nya)?|dong|donk|deh|ya+|aja|saja|kirim(?:in|kan)?`)
)

// switchVoice mengenali permintaan yang hanya mengganti suara, misalnya "ganti suara cowok" atau "ulangi pake vn2".
func switchVoice(q string) (own int, male, ok bool) {
	for _, re := range []*regexp.Regexp{reVoiceWith, reVoiceEnd} {
		s := " " + strings.TrimSpace(q)
		at := re.FindStringSubmatchIndex(s)
		if at == nil {
			continue
		}
		if at[2] >= 0 {
			own, _ = strconv.Atoi(s[at[2]:at[3]])
		} else if g := strings.ToLower(s[at[4]:at[5]]); strings.HasPrefix(g, "cowo") || g == "pria" || strings.HasPrefix(g, "laki") {
			male = true
		}
		rest := strings.TrimSpace(s[:at[0]] + " " + s[at[1]:])
		for {
			before := rest
			skip(&rest, reFiller)
			skip(&rest, reSwitch)
			if rest == before {
				break
			}
		}
		return own, male, strings.Trim(rest, " .,!?") == ""
	}
	return 0, false, false
}

// keepSpeech mengingat pesan suara yang baru terkirim.
func (b *bot) keepSpeech(key string, s speech) {
	b.memMu.Lock()
	defer b.memMu.Unlock()
	m := b.loadMemory(key)
	s.At, s.Turns = b.now().Unix(), len(m.Turns)
	m.Say = &s
	b.saveMemory(key, m)
}

// lastSpeech mengembalikan pesan suara terakhir. fresh berarti belum ada obrolan lain sesudahnya.
func (b *bot) lastSpeech(key string) (s speech, fresh, ok bool) {
	b.memMu.Lock()
	m := b.loadMemory(key)
	b.memMu.Unlock()
	if m.Say == nil || b.now().Sub(time.Unix(m.Say.At, 0)) > docTTL {
		return s, false, false
	}
	return *m.Say, m.Say.Turns == len(m.Turns) && m.Say.At >= m.DocAt, true
}

// respeak mengirim ulang ucapan dengan suara yang diminta.
func (b *bot) respeak(ctx context.Context, r *request, s speech) error {
	again := *r
	again.args, again.ready, again.compose = s.Text, true, false
	if s.Own > 0 {
		return b.ownVoice(ctx, &again, s.Own)
	}
	return b.plainVoice(ctx, &again, voiceRequest{male: s.Male, style: s.Style, text: s.Text})
}

// retell menulis ulang ucapan terakhir sesuai permintaan, lalu mengirimnya sebagai pesan suara lagi.
func (b *bot) retell(ctx context.Context, r *request, s speech, ask string) error {
	_ = b.wa.SendChatPresence(ctx, r.info.Chat, types.ChatPresenceComposing, types.ChatPresenceMediaAudio)
	if _, n := b.spelled(ask, false); n > 0 {
		s.Own = n // suara yang disebut di permintaannya didahulukan
	}
	past, _ := b.past(r.key())
	a, err := chatAI(ctx, jobVoice, b.speechGuide(s.Own)+" Kali ini penanya meminta perubahan pada ucapan yang sudah ada. Tulis ulang ucapannya secara lengkap sesuai permintaan itu.",
		past, "Ucapan sebelumnya, \""+s.Text+"\"\n\nPermintaan perubahan, "+ask)
	if err != nil {
		return err
	}
	s.Text = calmSpeech(plainSpeech(a), ask)
	b.remember(r.key(), r.info.PushName, ask, untag(s.Text))
	return b.respeak(ctx, r, s)
}

func plainSpeech(a string) string {
	return strings.TrimSpace(strings.NewReplacer("*", "", "_", " ", "#", "", "`", "").Replace(a))
}

// changeSpeech menjalankan permintaan yang jelas tentang pesan suara terakhir.
func (b *bot) changeSpeech(ctx context.Context, r *request, s speech, fresh bool, q string) (bool, error) {
	if own, male, ok := switchVoice(q); ok {
		s.Own, s.Male = own, male
		return true, b.respeak(ctx, r, s)
	}
	if !fresh {
		return false, nil
	}
	if reRepeat.MatchString(q) {
		return true, b.respeak(ctx, r, s)
	}
	rest := q
	skip(&rest, reFiller)
	if _, yes := take(&rest, reTweak); yes && !strings.Contains(q, "?") {
		return true, b.retell(ctx, r, s, q)
	}
	return false, nil
}
