package engine

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	waLog "go.mau.fi/whatsmeow/util/log"
)

// Catatan singkat untuk ditampilkan di aplikasi. Isi pesan orang tidak pernah dicatat.
type logBuffer struct {
	mu   sync.Mutex
	path string
	host Host
	list []string
}

var logs logBuffer

// zone adalah zona waktu HP. Di Android, Go sendiri selalu menganggapnya UTC.
var zone atomic.Pointer[time.Location]

func clock(t time.Time) time.Time {
	if z := zone.Load(); z != nil {
		return t.In(z)
	}
	return t.Local()
}

func (l *logBuffer) open(path string, h Host) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.path, l.host = path, h
	l.list = nil
	if b, err := os.ReadFile(path); err == nil {
		for _, s := range strings.Split(string(b), "\n") {
			if s != "" {
				l.list = append(l.list, s)
			}
		}
		l.trim()
	}
}

func (l *logBuffer) trim() {
	if len(l.list) > 150 {
		l.list = l.list[len(l.list)-150:]
	}
}

func (l *logBuffer) add(msg string) {
	msg = strings.ReplaceAll(msg, "\n", " ")
	if r := []rune(msg); len(r) > 300 {
		msg = string(r[:300])
	}
	l.mu.Lock()
	l.list = append(l.list, clock(time.Now()).Format("02/01 15.04")+"  "+msg)
	l.trim()
	if l.path != "" {
		_ = os.WriteFile(l.path, []byte(strings.Join(l.list, "\n")+"\n"), 0o600)
	}
	h := l.host
	l.mu.Unlock()
	if h != nil {
		go h.Event("log", msg)
	}
}

func (l *logBuffer) lines() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string{}, l.list...)
}

// waLogger hanya meneruskan galat penting dari pustaka WhatsApp.
type waLogger struct{ module string }

func (w waLogger) Errorf(msg string, args ...any) {
	logs.add("Galat " + w.module + ", " + fmt.Sprintf(msg, args...))
}
func (w waLogger) Warnf(string, ...any)      {}
func (w waLogger) Infof(string, ...any)      {}
func (w waLogger) Debugf(string, ...any)     {}
func (w waLogger) Sub(m string) waLog.Logger { return waLogger{w.module + " " + m} }
