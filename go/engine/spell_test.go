package engine

import "testing"

func TestSebutAngka(t *testing.T) {
	for in, want := range map[string]string{
		"harganya Rp15.500 ya":    "harganya lima belas ribu lima ratus rupiah ya",
		"Rp 2 juta":               "dua juta rupiah",
		"jam 21.30 kumpul":        "jam dua puluh satu lewat tiga puluh kumpul",
		"diskon 50%":              "diskon lima puluh persen",
		"nilai 3,75":              "nilai tiga koma tujuh lima",
		"telepon 081234":          "telepon nol delapan satu dua tiga empat",
		"tahun 2026, bulan 12":    "tahun dua ribu dua puluh enam , bulan dua belas",
		"111 dan 1.000.011":       "seratus sebelas dan satu juta sebelas",
		"cek https://a.id/x?y=1 ": "cek tautan",
	} {
		if got := spellOut(in); got != want {
			t.Errorf("%q menjadi %q, harusnya %q", in, got, want)
		}
	}
}
