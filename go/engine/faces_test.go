package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/proto"

	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func TestFotoProfil(t *testing.T) {
	r := newChatRig(t)
	r.come(sari, sari, "A1", false, text("halo"))
	pic, asked, loaded := "satu", 0, 0
	var fail error
	r.line.picture = func(_ context.Context, who types.JID, small bool) (string, string, error) {
		asked++
		if who == group {
			return "", "", fail
		}
		return pic, "https://pps.whatsapp.net/" + pic, fail
	}
	old := loadFace
	defer func() { loadFace = old }()
	loadFace = func(context.Context, string) ([]byte, error) { loaded++; return jpg(8, 8), nil }
	get := func(id string) string {
		var out struct{ File string }
		if err := r.call("face", map[string]any{"chat": id}, &out); err != nil {
			t.Fatal(err)
		}
		return out.File
	}
	first := get(sari.String())
	if first == "" || get(sari.String()) != first || asked != 1 || loaded != 1 {
		t.Fatal(first, asked, loaded)
	}
	if get(group.String()) != "" || get(group.String()) != "" || asked != 2 {
		t.Fatal("yang tidak punya foto tidak ditanya terus", asked)
	}
	var list struct{ Faces map[string]string }
	_ = r.call("list", nil, &list)
	if none, ok := list.Faces[group.String()]; list.Faces[sari.String()] != first || !ok || none != "" {
		t.Fatal(list)
	}
	// Foto diganti, berkas lamanya tidak menumpuk.
	pic = "dua"
	r.chatEvent(&events.Picture{JID: sari}, nil)
	second := get(sari.String())
	left, _ := os.ReadDir(filepath.Join(r.dir, "foto"))
	if second == first || len(left) != 1 || left[0].Name() != second {
		t.Fatal(second, left)
	}
	// Ditolak server berarti berhenti dulu, foto lama tetap dipakai.
	r.chatEvent(&events.Picture{JID: sari}, nil)
	fail = errors.New("429")
	n := asked
	if get(sari.String()) != second || get(sari.String()) != second || asked != n+1 {
		t.Fatal(asked - n)
	}
	fail = nil
	var full struct{ File string }
	if err := r.call("photo", map[string]any{"chat": sari.String()}, &full); err != nil || full.File == second {
		t.Fatal(err, full)
	}
	if _, err := os.Stat(filepath.Join(r.dir, "media", full.File)); err != nil {
		t.Fatal(err)
	}
	if err := r.call("photo", map[string]any{"chat": group.String()}, nil); err == nil {
		t.Fatal("grup itu tidak punya foto")
	}
	for _, bad := range []string{"", "abc", "1@newsletter", "../wa.db"} {
		if r.call("face", map[string]any{"chat": bad}, nil) == nil {
			t.Error("harusnya ditolak", bad)
		}
	}
	for _, bad := range []string{"http://pps.whatsapp.net/a", "https://contoh.com/a", "https://whatsapp.net.contoh.com/a", "file:///etc/passwd"} {
		if _, err := old(context.Background(), bad); err == nil {
			t.Error("alamat foto harusnya ditolak", bad)
		}
	}
}

// Tidak ada pesan yang hilang diam diam. Yang isinya tidak dikirim tetap ada tandanya.
func TestPesanTanpaIsiTetapTampil(t *testing.T) {
	r := newChatRig(t)
	lost := func(id string, own bool, kind events.UnavailableType, media string, mode events.DecryptFailMode) {
		s := sari
		if own {
			s = me
		}
		r.unreadable(&events.UndecryptableMessage{IsUnavailable: true, UnavailableType: kind, DecryptFailMode: mode,
			Info: types.MessageInfo{ID: id, MediaType: media, Timestamp: r.now(), MessageSource: types.MessageSource{Chat: sari, Sender: s, IsFromMe: own}}})
	}
	lost("V1", true, events.UnavailableTypeViewOnce, "image", "")
	lost("V2", false, events.UnavailableTypeViewOnce, "", "")
	lost("V3", false, "", "", "")
	lost("V4", false, "", "", events.DecryptFailHide)
	list := r.msgs(sari)
	if len(list) != 3 || list[0].Kind != "sekali" || list[0].Name != "Foto" || !list[0].Mine || list[1].Name != "Media" || list[2].Kind != "tunggu" {
		t.Fatalf("%+v", list)
	}
	if c := r.chats()[0]; c.Unread != 2 || c.Last != "Pesan belum bisa dibuka" {
		t.Fatalf("%+v", c)
	}
	// Isinya menyusul, catatannya diganti dan tidak dihitung dua kali.
	r.come(sari, sari, "V3", false, text("ini isinya"))
	if list = r.msgs(sari); len(list) != 3 || list[2].Text != "ini isinya" || r.chats()[0].Unread != 2 {
		t.Fatalf("%+v", list)
	}
	r.come(sari, sari, "V5", false, &waE2E.Message{ProductMessage: &waE2E.ProductMessage{}})
	r.come(sari, sari, "V6", false, &waE2E.Message{CommentMessage: &waE2E.CommentMessage{}})
	r.come(sari, sari, "V7", false, &waE2E.Message{AlbumMessage: &waE2E.AlbumMessage{}, MessageContextInfo: &waE2E.MessageContextInfo{}})
	if list = r.msgs(sari); len(list) != 5 || list[3].Kind != "lain" || list[4].Kind != "lain" {
		t.Fatalf("%+v", list)
	}
	r.chatEvent(&events.CallOffer{BasicCallMeta: types.BasicCallMeta{From: sari, CallCreator: sari, CallID: "C", Timestamp: r.now()}}, nil)
	r.chatEvent(&events.GroupInfo{JID: group, Timestamp: r.now(), Name: &types.GroupName{Name: "Kelas Baru"}, Join: []types.JID{sari}}, nil)
	if list = r.msgs(sari); list[5].Kind != "panggilan" || list[5].Text != "Panggilan suara" {
		t.Fatalf("%+v", list[5])
	}
	if g := r.msgs(group); len(g) != 1 || g[0].Kind != "info" || g[0].Text != "Sari Dewi bergabung\nNama grup diganti menjadi Kelas Baru" {
		t.Fatalf("%+v", g)
	}
}

func TestSuntinganTerkunci(t *testing.T) {
	r := newChatRig(t)
	id := "E1"
	r.come(sari, sari, id, false, text("salah"))
	r.line.decrypt = func(*events.Message) (*waE2E.Message, error) {
		return &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{EditedMessage: text("betul")}}, nil
	}
	r.come(sari, sari, "E2", false, &waE2E.Message{SecretEncryptedMessage: &waE2E.SecretEncryptedMessage{TargetMessageKey: &waCommon.MessageKey{ID: proto.String(id)}, SecretEncType: waE2E.SecretEncryptedMessage_MESSAGE_EDIT.Enum()}})
	if list := r.msgs(sari); len(list) != 1 || list[0].Text != "betul" || !list[0].Edited {
		t.Fatalf("%+v", list)
	}
}
