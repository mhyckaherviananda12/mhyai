package engine

import (
	"context"
	"regexp"
	"strconv"
	"strings"
)

// Mencari foto asli langsung dari obrolan, misalnya "cari 3 foto candi borobudur" atau "kirim logo UNY". Sumbernya gambar
// yang bebas dipakai di Wikipedia dan Wikimedia Commons. Yang diminta dibuat atau digambar tetap dikerjakan AI.

const lookMost = 5 // foto paling banyak untuk satu permintaan

var (
	reLook = regexp.MustCompile(`(?is)^(?:(?:tolong(?:in)?|coba|dong|bisa(?:kah)?|boleh|mau|pengen|pingin|aku|saya|kak|bang|min|bro|please|pls|hai|halo)[\s,]+)*` +
		`(cari(?:in|kan)?|carikan|minta|kirim(?:in|kan)?|kasih|(?:per)?lihat(?:in|kan)?|liat(?:in|kan)?|tampilkan|tampilin|tunjuk(?:in|kan)|search)\s+` +
		`(?:(?:dong|aku|saya|gue|gw|ke\s+aku|beberapa|sebuah|di\s+(?:internet|google|web))\s+)*` +
		`(?:(\d{1,2}|satu|dua|tiga|empat|lima)\s+(?:buah\s+|biji\s+)?)?(foto|photo|gambar|image|logo|lambang)(?:\s*-?\s*(?:foto|gambar))?(nya)?\b(.*)$`)
	reLookSkip = words(`dong|donk|deh|ya+|aku|saya|tentang|dari|asli(?:nya)?|yang\s+asli|di\s+(?:internet|google|web)`)
	reLookTail = regexp.MustCompile(`(?i)[\s,]+(?:dong|donk|deh|ya+|yah|plis|please|kak|bang|min|di\s+(?:internet|google|web)|dari\s+(?:internet|google|web)|sekarang)\s*[.!?]*$|[\s.!?,]+$`)
	// Yang dimaksud foto di obrolan atau foto orang biasa, bukan sesuatu yang ada di internet.
	reLookNot = regexp.MustCompile(`(?i)^(?:ini|itu|tadi|barusan|tersebut|yang\s+(?:tadi|ini|itu|barusan|kukirim|aku|saya)|profil|pp|dia|kamu|lu|lo|aku|saya|ku|kita|kami|doi|orang\s+(?:ini|itu)|jadi|ke|lain(?:nya)?|lagi|apa)\b`)
	reLookFor = regexp.MustCompile(`(?i)\b(?:ke|di|untuk|buat|dalam|pada)\s+(?:dalam\s+)?(?:dokumen|laporan|makalah|proposal|word|pdf|sampul|cover|tugas|surat|artikel|modul|berkas|file|bab|halaman|bagian)`)
)

var smallNumbers = map[string]int{"satu": 1, "dua": 2, "tiga": 3, "empat": 4, "lima": 5}

// lookAsk mengenali permintaan mencari foto. n adalah banyaknya foto.
func lookAsk(q string) (what string, n int, logo, ok bool) {
	m := reLook.FindStringSubmatch(strings.TrimSpace(q))
	if m == nil || m[4] != "" || rePut.MatchString(q) || reLookFor.MatchString(q) || reHowTo.MatchString(q) {
		return "", 0, false, false
	}
	verb, noun := strings.ToLower(m[1]), strings.ToLower(m[3])
	logo = noun == "logo" || noun == "lambang"
	// "kirim gambar naga" tetap digambar AI seperti biasa.
	if noun == "gambar" && (strings.HasPrefix(verb, "kirim") || verb == "kasih") {
		return "", 0, false, false
	}
	what = strings.TrimSpace(m[5])
	skip(&what, reLookSkip)
	for reLookTail.MatchString(what) {
		what = reLookTail.ReplaceAllString(what, "")
	}
	if what = strings.TrimSpace(what); what == "" || reLookNot.MatchString(what) || reEndsAsStk.MatchString(" "+what) || len([]rune(what)) > 120 {
		return "", 0, false, false
	}
	n = 1
	if k := smallNumbers[strings.ToLower(m[2])]; k > 0 {
		n = k
	} else if k, err := strconv.Atoi(m[2]); err == nil {
		n = max(1, min(k, lookMost))
	}
	return what, n, logo, true
}

// wantsFetched mengenali "cari gambar PLC buat makalahnya", yang berarti dokumen terakhir diberi gambar.
func wantsFetched(q string) bool {
	return reLook.MatchString(strings.TrimSpace(q)) && reLookFor.MatchString(q)
}

const (
	lookWords = "Ubah permintaan gambar dari penanya menjadi kata kunci untuk mencari foto di Wikimedia Commons, dua sampai empat kata bahasa Inggris. " +
		"Nama orang, tempat, dan merek ditulis apa adanya. Tulis kata kuncinya saja tanpa penjelasan. " +
		"Bila yang diminta gambar telanjang, porno, atau luka dan kekerasan yang sadis, tulis TIDAK."
	lookPick = "Kamu memilih foto yang cocok dengan permintaan. Pertimbangkan isi fotonya dan nama berkasnya. Jawab nomornya saja dipisah koma, yang paling cocok lebih dulu, " +
		"atau 0 bila tidak ada yang cocok. Jangan pilih yang berisi ketelanjangan atau luka sadis."
)

var reNoLook = regexp.MustCompile(`(?i)^\W*TIDAK\b`)

func (b *bot) sendLookup(ctx context.Context, r *request, what string, n int, logo bool) error {
	r.doing("cari")
	if logo {
		data, err := b.findLogo(ctx, strings.ToLower("logo "+what), "Logo "+what)
		var p picture
		if err == nil {
			p, err = shrink(data, pictureMax)
		}
		if err != nil {
			logs.add("Logo tidak didapat, " + err.Error())
			return b.reply(ctx, r, "Logo "+what+" tidak ketemu. Coba tulis nama lengkap lembaganya.")
		}
		return b.sendFound(ctx, r, "logo "+what, []picture{p}, []string{"🔎 Logo " + what})
	}
	en, err := chatAI(ctx, jobLight, lookWords, nil, what)
	if err != nil {
		return err
	}
	if reNoLook.MatchString(en) {
		return b.reply(ctx, r, "Gambar seperti itu tidak bisa kucarikan.")
	}
	en, _, _ = strings.Cut(strings.Trim(strings.TrimSpace(printable(en)), "\"'.` "), "\n")
	if en = clip(en, 80); en == "" {
		en = what
	}
	files, err := gather(ctx, []string{what, en}, en, n+3)
	pics, files := loadPictures(ctx, files, min(n+3, 7))
	if len(pics) == 0 {
		if err != nil {
			logs.add("Foto tidak didapat, " + err.Error())
		}
		return b.reply(ctx, r, notFound(what))
	}
	chosen, err := choose(ctx, pics, files, lookPick, "Permintaannya \""+what+"\" ("+en+"). Pilih paling banyak "+strconv.Itoa(n)+" nomor.", n)
	if err != nil {
		return err
	}
	if len(chosen) == 0 {
		return b.reply(ctx, r, notFound(what))
	}
	var out []picture
	var notes []string
	for i, k := range chosen {
		note := "Sumber " + files[k].credit
		if i == 0 {
			note = "🔎 " + what + "\n" + note
		}
		out, notes = append(out, pics[k]), append(notes, note)
	}
	return b.sendFound(ctx, r, "foto "+what, out, notes)
}

func notFound(what string) string {
	return "Foto " + what + " tidak ketemu di sumber gambar bebas yang kupakai. Coba kata lain, atau mau kugambarkan pakai AI, tulis\n!gambar " + what
}

// sendFound mengirim fotonya dan menyimpannya sebentar, supaya "masukin gambar tadi ke makalah" bisa.
func (b *bot) sendFound(ctx context.Context, r *request, what string, pics []picture, notes []string) error {
	for i, p := range pics {
		if err := b.sendImage(ctx, r, p.data, notes[i]); err != nil {
			return err
		}
		b.keepPhoto(r.key(), photo{data: p.data})
	}
	b.remember(r.key(), r.info.PushName, "Carikan "+what, "Sudah kukirim "+strconv.Itoa(len(pics))+" "+what+".")
	return nil
}
