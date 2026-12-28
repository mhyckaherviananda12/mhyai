package engine

import "testing"

func TestDropCommand(t *testing.T) {
	for _, c := range []struct{ q, in, want string }{
		{"apa njir", "*!vn cowo*\n\nSaya minta maaf.", "Saya minta maaf."},
		{"apa njir", "!vn cewe halo juga", "halo juga"},
		{"apa njir", "```!vn cowok```\nSiap.", "Siap."},
		{"apa njir", "!ai\n- satu\n- dua", "- satu\n- dua"},
		{"gimana cara vn cowok", "!vn cowo lalu teksnya.", "!vn cowo lalu teksnya."},
		{"halo", "Pakai !vn cowo untuk suara cowok.", "Pakai !vn cowo untuk suara cowok."},
		{"halo", "!vn cowo", "!vn cowo"},
		{"halo", "!aing lapar", "!aing lapar"},
	} {
		if got := dropCommand(c.q, c.in); got != c.want {
			t.Errorf("dropCommand(%q, %q) = %q, mau %q", c.q, c.in, got, c.want)
		}
	}
}
