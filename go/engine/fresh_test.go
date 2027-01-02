package engine

import (
	"context"
	"errors"
	"testing"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func TestKontakPakaiNama(t *testing.T) {
	r := newChatRig(t)
	budi, budiLid := types.NewJID("6281234567890", types.DefaultUserServer), types.NewJID("999", types.HiddenUserServer)
	asing, tanpa := types.NewJID("6285711112222", types.DefaultUserServer), types.NewJID("888", types.HiddenUserServer)
	r.phoneOf = func(j types.JID) types.JID {
		if j.User == budiLid.User {
			return budi
		}
		return types.EmptyJID
	}
	// Kontaknya belum datang saat obrolannya didaftarkan, jadi yang tersimpan baru nomornya.
	for _, j := range []types.JID{budi, asing} {
		r.view.rename(j, r.nameOf(j, ""))
	}
	type person struct {
		ID, Name string
		Group    bool
	}
	get := func() (names map[string]string, first string, me string, often []string) {
		t.Helper()
		var out struct {
			People []person
			Often  []string
			Me     string
		}
		if err := r.call("contacts", nil, &out); err != nil {
			t.Fatal(err)
		}
		names = map[string]string{}
		for _, p := range out.People {
			if names[p.ID] != "" {
				t.Fatal("dobel", p)
			}
			names[p.ID] = p.Name
		}
		return names, out.People[0].Name, out.Me, out.Often
	}
	if n, _, me1, _ := get(); n[budi.String()] != "+62 812-3456-7890" || n[sari.String()] != "Sari Dewi" || me1 != me.String() {
		t.Fatal(n, me1)
	}
	all := map[types.JID]types.ContactInfo{sari: {FullName: "Sari Dewi"}, budiLid: {FullName: " Budi  Santoso "}, tanpa: {FirstName: "Lama"}, asing: {PushName: "Orang"}}
	r.line.contacts = func() map[types.JID]types.ContactInfo { return all }
	r.line.contact = func(j types.JID) types.ContactInfo { return all[j] }
	n, _, _, _ := get()
	if n[budi.String()] != "Budi Santoso" || n[budiLid.String()] != "" || n[tanpa.String()] != "Lama" || n[asing.String()] != "+62 857-1111-2222" {
		t.Fatalf("%+v", n)
	}
	// Daftar chat ikut memakai nama kontaknya begitu kontaknya datang.
	r.chatEvent(&events.AppStateSyncComplete{}, nil)
	for id, want := range map[string]string{budi.String(): "Budi Santoso", asing.String(): "Orang"} {
		var name string
		if _ = r.view.db.QueryRow(`SELECT name FROM chats WHERE jid=?`, id).Scan(&name); name != want {
			t.Fatal(id, name)
		}
	}
	all[budiLid] = types.ContactInfo{FullName: "Budi Bengkel"}
	r.chatEvent(&events.Contact{JID: budiLid}, nil)
	var name string
	if _ = r.view.db.QueryRow(`SELECT name FROM chats WHERE jid=?`, budi.String()).Scan(&name); name != "Budi Bengkel" {
		t.Fatal(name)
	}
}

func TestSeringDihubungi(t *testing.T) {
	r := newChatRig(t)
	r.come(group, me, "A1", true, text("satu"))
	r.come(group, me, "A2", true, text("dua"))
	r.come(sari, me, "B1", true, text("tiga"))
	r.come(sari, sari, "B2", false, text("empat"))
	r.learnGroups()
	if o := r.view.often(5); len(o) != 2 || o[0] != group.String() || o[1] != sari.String() {
		t.Fatal(o)
	}
}

func TestCekNomor(t *testing.T) {
	for in, want := range map[string]string{"0812-3456-7890": "6281234567890", "+62 812 3456 7890": "6281234567890", "Budi": "", "0812": "", "08123x456789": ""} {
		if got := phoneDigits(in); got != want {
			t.Error(in, got)
		}
	}
	r := newChatRig(t)
	r.line.lookup = func(context.Context, string) (types.JID, bool, error) {
		return types.EmptyJID, false, errors.New("putus")
	}
	if r.call("lookup", map[string]any{"text": "08222333"}, nil) == nil {
		t.Fatal("galat harus disampaikan")
	}
	r.line.lookup = func(_ context.Context, d string) (types.JID, bool, error) { return sari, d == "628222333", nil }
	var c chatRow
	if err := r.call("lookup", map[string]any{"text": "08222333"}, &c); err != nil || c.ID != sari.String() || c.Name != "Sari Dewi" {
		t.Fatal(err, c)
	}
	if r.call("lookup", map[string]any{"text": "0899999999"}, nil) == nil {
		t.Fatal("yang tidak memakai WhatsApp harusnya ditolak")
	}
}

func TestBuatGrup(t *testing.T) {
	r := newChatRig(t)
	var req whatsmeow.ReqCreateGroup
	r.line.create = func(q whatsmeow.ReqCreateGroup) (*types.GroupInfo, error) {
		req = q
		return &types.GroupInfo{JID: types.NewJID("12099", types.GroupServer), GroupName: types.GroupName{Name: q.Name}}, nil
	}
	var c chatRow
	if err := r.call("createGroup", map[string]any{"name": "  Tim  Robot ", "members": []string{sari.String(), me.String(), group.String(), "x"}}, &c); err != nil {
		t.Fatal(err)
	}
	if req.Name != "Tim Robot" || len(req.Participants) != 1 || req.Participants[0] != sari || c.ID != "12099@g.us" || !c.Group {
		t.Fatalf("%+v %+v", req, c)
	}
	if r.call("createGroup", map[string]any{"name": "Kosong"}, nil) == nil || r.call("createGroup", map[string]any{"members": []string{sari.String()}}, nil) == nil {
		t.Fatal("tanpa nama atau tanpa anggota harusnya ditolak")
	}
}

// Sebelum tertaut, penyimpanan kontak WhatsApp belum ada. Lembar Obrolan baru tetap harus bisa dibuka.
func TestKontakSebelumTertaut(t *testing.T) {
	r := newChatRig(t)
	r.view.rename(sari, "Sari Dewi")
	cli := whatsmeow.NewClient(&store.Device{}, nil)
	r.line = lineOf(cli)
	r.ownIDs = func() (types.JID, types.JID) { return types.EmptyJID, types.EmptyJID }
	var out struct{ People []chatRow }
	if err := r.call("contacts", nil, &out); err != nil || len(out.People) != 1 || out.People[0].Name != "Sari Dewi" {
		t.Fatal(err, out)
	}
	r.learnNames()
	if r.line.contact(sari).Found || r.line.settings(sari).Found {
		t.Fatal("harusnya kosong")
	}
}
