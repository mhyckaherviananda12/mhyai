package engine

import (
	"regexp"
	"strings"
)

// Orang yang hanya bertanya bot ini bisa apa dijawab langsung dari sini, supaya tidak memakai jatah AI.

const helpText = "Aku bisa bantu tanya jawab, cari info, baca foto dan berkas, bikin PDF dan Word, gambar, stiker, pesan suara, dan pengingat.\n\n" +
	"Tulis saja maunya apa. Daftar perintahnya ada di *!menu*"

var (
	reHelpEdge = regexp.MustCompile(`^(?:(?:halo|hallo|hai|hi|hei|hey|eh|min|kak|bang|bro|mhyai)\s+)+|(?:\s+(?:dong|donk|ya|yah|sih|nih|kak|bang|min|bro|gan|mhyai|emang|emangnya))+$`)
	reHelpWord = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	// Pertanyaan tanpa "kamu" seperti "fiturnya apa aja" tidak masuk, karena bisa jadi tentang hal yang sedang dibahas.
	reHelp = regexp.MustCompile(`^(?:help(?: me)?|bantuan|bantu(?:in)?(?: aku| saya| dong)?|` +
		`(?:bisa|bs) bantu (?:apa|ngapain)(?: aja| saja)?|` +
		`(?:kamu|lu|lo|bot|botnya|bot ini|ini bot) (?:ini )?(?:bisa|bs) (?:bantu )?(?:apa|ngapain)(?: aja| saja)?|` +
		`(?:bisa|bs) (?:apa|ngapain)(?: aja| saja)? (?:kamu|lu|lo|bot|botnya|bot ini)|` +
		`apa(?: aja| saja)? yang (?:bisa dibantu|(?:bisa kamu|kamu bisa)(?: bantu| lakukan| lakuin)?)|` +
		`fitur(?: (?:kamu|bot|botnya|bot ini))?(?: apa)?(?: aja| saja)?|apa(?: aja| saja)? fitur (?:kamu|bot|botnya|bot ini)|` +
		`(?:cara|gimana cara|bagaimana cara) (?:pakai|pake|make) bot(?:nya| ini)?|perintah(?:nya)? apa(?: aja| saja))$`)
)

// asksHelp mengenali pesan yang isinya hanya menanyakan kemampuan bot.
func asksHelp(q string) bool {
	s := strings.TrimSpace(reHelpWord.ReplaceAllString(strings.ToLower(q), " "))
	if len(s) > 60 {
		return false
	}
	return reHelp.MatchString(strings.TrimSpace(reHelpEdge.ReplaceAllString(s, "")))
}
