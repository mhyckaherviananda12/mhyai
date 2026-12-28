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
	for _, p := range []*string{&c.GroqKey, &c.GeminiKey, &c.CFAccount, &c.CFToken, &c.VoiceCewe, &c.VoiceCowo} {
		*p = strings.TrimSpace(*p)
	}
	cfgValue.Store(c)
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
