package engine

import (
	"encoding/json"
	"strings"
	"sync/atomic"
)

type config struct {
	GroqKey   string `json:"groqKey"`
	GeminiKey string `json:"geminiKey"`
	CFAccount string `json:"cfAccount"`
	CFToken   string `json:"cfToken"`
	VoiceCewe string `json:"voiceCewe"`
	VoiceCowo string `json:"voiceCowo"`
	Private   bool   `json:"private"` // hanya pemilik yang dilayani
	Owner     string `json:"owner"`   // nomor lain yang boleh pakai, dipisah koma

	NoContext  bool   `json:"noContext"`  // jangan ingat obrolan sekitar
	Reaction   string `json:"reaction"`   // reaksi loading, kosong berarti sekali saja, gerak, atau mati
	LongAnswer string `json:"longAnswer"` // jawaban panjang, kosong berarti PDF, word, atau teks
	ChatRead   bool   `json:"chatRead"`   // kirim tanda dibaca saat chat dibuka di aplikasi
	DailyLimit *int   `json:"dailyLimit"` // permintaan AI tiap orang dalam sehari, 0 berarti bebas
}

var cfgValue atomic.Pointer[config]

// Configure memasang kunci dan pilihan dari aplikasi, berbentuk JSON.
func Configure(jsonText string) error {
	c := &config{}
	if strings.TrimSpace(jsonText) != "" {
		if err := json.Unmarshal([]byte(jsonText), c); err != nil {
			return err
		}
	}
	for _, p := range []*string{&c.GroqKey, &c.GeminiKey, &c.CFAccount, &c.CFToken, &c.VoiceCewe, &c.VoiceCowo, &c.Owner} {
		*p = strings.TrimSpace(*p)
	}
	cfgValue.Store(c)
	wakeAll() // kuncinya mungkin baru diganti
	if c.NoContext {
		go func() {
			st.mu.Lock()
			b := st.bot
			st.mu.Unlock()
			if b != nil {
				b.forgetRooms()
			}
		}()
	}
	return nil
}

func cfg() config {
	c := config{}
	if p := cfgValue.Load(); p != nil {
		c = *p
	}
	if c.VoiceCewe == "" {
		c.VoiceCewe = "Kore"
	}
	if c.VoiceCowo == "" {
		c.VoiceCowo = "Puck"
	}
	return c
}
