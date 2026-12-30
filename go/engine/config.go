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

	NoContext     bool `json:"noContext"`     // jangan ingat obrolan sekitar
	StillReaction bool `json:"stillReaction"` // reaksi loading tidak bergerak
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
