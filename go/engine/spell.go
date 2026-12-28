package engine

import (
	"regexp"
	"strconv"
	"strings"
)

var digitNames = []string{"nol", "satu", "dua", "tiga", "empat", "lima", "enam", "tujuh", "delapan", "sembilan"}

// numberName menyebut bilangan bulat dalam bahasa Indonesia.
func numberName(n int64) string {
	join := func(head string, rest int64) string {
		if rest == 0 {
			return head
		}
		return head + " " + numberName(rest)
	}
	switch {
	case n < 10:
		return digitNames[n]
	case n == 10:
		return "sepuluh"
	case n == 11:
		return "sebelas"
	case n < 20:
		return digitNames[n-10] + " belas"
	case n < 100:
		return join(digitNames[n/10]+" puluh", n%10)
	case n < 200:
		return join("seratus", n%100)
	case n < 1000:
		return join(digitNames[n/100]+" ratus", n%100)
	case n < 2000:
		return join("seribu", n%1000)
	}
	unit, name := int64(1000), "ribu"
	for _, u := range []struct {
		size int64
		name string
	}{{1e6, "juta"}, {1e9, "miliar"}, {1e12, "triliun"}} {
		if n >= u.size {
			unit, name = u.size, u.name
		}
	}
	return join(numberName(n/unit)+" "+name, n%unit)
}

func digitByDigit(s string) string {
	var out []string
	for _, r := range s {
		if r >= '0' && r <= '9' {
			out = append(out, digitNames[r-'0'])
		}
	}
	return strings.Join(out, " ")
}

var (
	reSayLink   = regexp.MustCompile(`https?://\S+`)
	reSayMoney  = regexp.MustCompile(`(?i)\brp\.?\s*(\d[\d.]*(?:,\d+)?)(\s*(?:ribu|juta|miliar|triliun))?`)
	reSayClock  = regexp.MustCompile(`\b([01]?\d|2[0-3])[:.]([0-5]\d)\b`)
	reSayNumber = regexp.MustCompile(`\d{1,3}(?:\.\d{3})+(?:,\d+)?|\d+(?:,\d+)?`)
	saySymbols  = strings.NewReplacer("%", " persen ", "&", " dan ", "+", " tambah ", "=", " sama dengan ", "@", " at ", "*", " ", "_", " ")
)

// spellOut menulis angka dan simbol sebagai kata, karena model suaranya tidak mengenal angka.
func spellOut(s string) string {
	s = reSayLink.ReplaceAllString(s, "tautan")
	s = reSayMoney.ReplaceAllString(s, "$1$2 rupiah")
	s = reSayClock.ReplaceAllStringFunc(s, func(m string) string {
		p := reSayClock.FindStringSubmatch(m)
		hour, _ := strconv.ParseInt(p[1], 10, 64)
		minute, _ := strconv.ParseInt(p[2], 10, 64)
		if minute == 0 {
			return numberName(hour)
		}
		return numberName(hour) + " lewat " + numberName(minute)
	})
	s = reSayNumber.ReplaceAllStringFunc(s, func(m string) string {
		whole, decimal, _ := strings.Cut(strings.ReplaceAll(m, ".", ""), ",")
		out := digitByDigit(whole)
		if n, err := strconv.ParseInt(whole, 10, 64); err == nil && len(whole) < 13 && (whole[0] != '0' || whole == "0") {
			out = numberName(n)
		}
		if decimal != "" {
			out += " koma " + digitByDigit(decimal)
		}
		return " " + out + " "
	})
	return strings.Join(strings.Fields(saySymbols.Replace(s)), " ")
}
