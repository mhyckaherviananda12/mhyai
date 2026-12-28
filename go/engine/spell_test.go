package engine

import (
	"context"
	"testing"
)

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

func TestRapikanTeksSuara(t *testing.T) {
	newRig(t)
	old := chatText
	defer func() { chatText = old }()
	const in = "halo yg lain udh makan blm aku punya 2 roti nih"
	const plain = "halo yang lain udah makan belum aku punya dua roti nih"
	for answer, want := range map[string]string{
		"\"Halo, yang lain udah makan belum? Aku punya 2 roti nih.\"": "Halo, yang lain udah makan belum? Aku punya dua roti nih.",
		"Belum, aku belum makan. Boleh minta rotinya?":                plain,
		"Halo.": plain,
	} {
		chatText = answer
		if got := punctuate(context.Background(), in); got != want {
			t.Errorf("%q menjadi %q", answer, got)
		}
	}
	chatText = "Halo, Imam. Kamu di mana?"
	if got := stretchAll(punctuate(context.Background(), "halooo imammm km dmn")); got != "halooooo, imam~~. Kamu di mana?" {
		t.Error(got)
	}
	if got := punctuate(context.Background(), "gmn kabar"); got != "gimana kabar" {
		t.Error(got)
	}
}

func TestKataPanjang(t *testing.T) {
	for in, want := range map[string]string{
		"halooo": "halooooo", "Imammmmm": "imam~~~", "capeeek": "capek~~", "bangettt": "banget~~", "yaaampun": "yaaaampun",
		"maaaaf": "maaf~~", "saat": "saat", "maaf": "maaf", "hmmm": "hem~~", "gillla": "gila", "iyaaaaaaaaaaa": "iyaaaaaaaa", "Budi": "Budi",
	} {
		if got := stretchWord(in); got != want {
			t.Errorf("%q menjadi %q, harusnya %q", in, got, want)
		}
	}
}
