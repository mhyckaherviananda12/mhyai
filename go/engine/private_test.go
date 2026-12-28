package engine

import (
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func TestPrivateMode(t *testing.T) {
	r := newRig(t)
	owner := types.NewJID("6281234567890", types.DefaultUserServer)
	other := types.NewJID("628999", types.DefaultUserServer)
	ownerLID := types.NewJID("111222", types.HiddenUserServer)
	r.phoneOf = func(j types.JID) types.JID {
		if j.User == ownerLID.User {
			return owner
		}
		return types.EmptyJID
	}
	answered := func(source types.MessageSource) bool {
		r.seq++
		r.wa.sent = nil
		source.Chat = types.NewJID("12036", types.GroupServer)
		source.IsGroup = true
		r.handle(&events.Message{Message: text("!menu"), Info: types.MessageInfo{MessageSource: source, ID: "P" + time.Now().String(), Timestamp: time.Now()}})
		return len(r.wa.sent) > 0
	}
	cases := []struct {
		name   string
		config string
		source types.MessageSource
		want   bool
	}{
		{"publik, orang lain", `{}`, types.MessageSource{Sender: other}, true},
		{"privat, orang lain", `{"private":true,"owner":"0812-3456-7890"}`, types.MessageSource{Sender: other}, false},
		{"privat, nomor pemilik", `{"private":true,"owner":"0812-3456-7890"}`, types.MessageSource{Sender: owner}, true},
		{"privat, pemilik lewat LID dengan nomor cadangan", `{"private":true,"owner":"+62 812 3456 7890"}`, types.MessageSource{Sender: ownerLID}, true},
		{"privat, pemilik di SenderAlt", `{"private":true,"owner":"6281234567890"}`, types.MessageSource{Sender: types.NewJID("555", types.HiddenUserServer), SenderAlt: owner}, true},
		{"privat, akun bot sendiri", `{"private":true}`, types.MessageSource{Sender: other, IsFromMe: true}, true},
		{"privat, nomor kedua di daftar", `{"private":true,"owner":"0811 1111 1111,0812-3456-7890,0813 3333 3333"}`, types.MessageSource{Sender: owner}, true},
		{"privat, nomor ketujuh di daftar", `{"private":true,"owner":"08110000001,08110000002,08110000003,08110000004,08110000005,08110000006,081234567890"}`, types.MessageSource{Sender: owner}, true},
		{"privat, tidak ada di daftar", `{"private":true,"owner":"081111111111,081333333333"}`, types.MessageSource{Sender: owner}, false},
		{"privat tanpa nomor pemilik", `{"private":true}`, types.MessageSource{Sender: owner}, false},
	}
	for _, c := range cases {
		if err := Configure(c.config); err != nil {
			t.Fatal(err)
		}
		if got := answered(c.source); got != c.want {
			t.Errorf("%s, dijawab %v, seharusnya %v", c.name, got, c.want)
		}
	}
}
