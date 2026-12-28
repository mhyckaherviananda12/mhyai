package engine

import (
	"os"
	"strings"
	"testing"
)

func TestCobaUmpan(t *testing.T) {
	if os.Getenv("MHYAI_LIVE") == "" {
		t.Skip("tanpa internet")
	}
	const q = "teknologi+robot"
	urls := map[string]string{
		"bingA": "https://www.bing.com/news/search?format=rss&setlang=id&cc=ID&q=" + q,
		"bingB": "https://www.bing.com/news/search?q=" + q + "&format=rss",
		"google": "https://news.google.com/rss/search?hl=id&gl=ID&ceid=ID:id&q=" + q,
	}
	for name, u := range urls {
		for ua, h := range map[string]map[string]string{"sendiri": {"User-Agent": "MhyAi/1.0"}, "bawaan": nil, "android": searchHeaders} {
			data, err := doRequest(t.Context(), "coba", "GET", u, h, nil)
			head := clip(strings.Join(strings.Fields(string(data)), " "), 60)
			t.Logf("COBA %s %s len=%d err=%v %s", name, ua, len(data), err, head)
			if i := strings.Index(string(data), "<item>"); i >= 0 {
				t.Logf("COBA %s %s item %s", name, ua, clip(string(data)[i:], 700))
			}
		}
	}
}
