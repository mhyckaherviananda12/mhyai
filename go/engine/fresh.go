package engine

import (
	"context"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

// Lembar Obrolan baru, yaitu daftar kontak, chat dengan nomor yang belum disimpan, dan grup baru.

const (
	groupLongest = 100
	oftenDays    = 60
)

// phoneText menulis nomor seperti WhatsApp, misalnya +62 812-3456-7890.
func phoneText(user string) string {
	if rest, ok := strings.CutPrefix(user, "62"); ok && len(rest) >= 9 {
		return "+62 " + rest[:3] + "-" + rest[3:7] + "-" + rest[7:]
	}
	return "+" + user
}

// phoneDigits menyeragamkan nomor yang diketik, misalnya 0812 menjadi 62812. Kosong bila bukan nomor telepon.
func phoneDigits(text string) string {
	var d strings.Builder
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
			d.WriteRune(r)
		case !strings.ContainsRune(" +-().", r):
			return ""
		}
	}
	n := d.String()
	if strings.HasPrefix(n, "0") {
		n = "62" + n[1:]
	}
	if len(n) < 8 || len(n) > 15 {
		return ""
	}
	return n
}

// fuller melengkapi satu kontak dengan catatan dari alamatnya yang lain.
func fuller(a, b types.ContactInfo) types.ContactInfo {
	for _, p := range [][2]*string{{&a.FullName, &b.FullName}, {&a.FirstName, &b.FirstName}, {&a.BusinessName, &b.BusinessName}, {&a.PushName, &b.PushName}} {
		if *p[0] == "" {
			*p[0] = *p[1]
		}
	}
	a.Found = a.Found || b.Found
	return a
}

// savedName adalah nama yang disimpan di kontak HP, kosong bila tidak disimpan.
func savedName(c types.ContactInfo) string {
	for _, s := range []string{c.FullName, c.FirstName} {
		if s = strings.Join(strings.Fields(s), " "); s != "" {
			return clip(s, 60)
		}
	}
	return ""
}

// savedNames adalah semua kontak yang disimpan di HP, menurut alamat obrolannya. Sebagian kontak dicatat WhatsApp dengan
// alamat LID, jadi alamatnya disamakan dulu ke nomor telepon.
func (b *bot) savedNames() map[string]string {
	out := map[string]string{}
	if b == nil || b.line == nil || b.line.contacts == nil {
		return out
	}
	for j, c := range b.line.contacts() {
		name := savedName(c)
		if name == "" || j.Server != types.DefaultUserServer && j.Server != types.HiddenUserServer || b.isMe(j) {
			continue
		}
		if id := b.person1(j).String(); out[id] == "" || j.Server == types.DefaultUserServer {
			out[id] = name
		}
	}
	return out
}

// learnNames memperbaiki nama obrolan yang tersimpan sebagai nomor sebelum kontaknya datang, atau yang namanya diganti.
func (b *bot) learnNames() {
	if b.view == nil || b.line == nil || b.line.contact == nil {
		return
	}
	rows, err := b.view.db.Query(`SELECT jid,name FROM chats WHERE name<>'' AND (jid LIKE '%@s.whatsapp.net' OR jid LIKE '%@lid')`)
	if err != nil {
		return
	}
	old := map[string]string{}
	for rows.Next() {
		var id, name string
		if rows.Scan(&id, &name) == nil {
			old[id] = name
		}
	}
	rows.Close()
	saved := b.savedNames()
	for id, name := range old {
		j, err := types.ParseJID(id)
		if err != nil || b.isMe(j) {
			continue
		}
		now := saved[id]
		if now == "" && strings.HasPrefix(name, "+") {
			now = b.nameOf(j, "")
		}
		if now != "" && now != name && now != "Tanpa nama" {
			b.view.rename(j, now)
		}
	}
}

// often adalah chat yang paling sering kamu kirimi pesan belakangan ini. Balasan bot tidak dihitung.
func (x *inbox) often(limit int) []string {
	out := []string{}
	rows, err := x.db.Query(`SELECT m.chat FROM msgs m JOIN chats c ON c.jid=m.chat WHERE m.mine=1 AND m.bot=0 AND m.at>? AND m.chat<>? AND c.name<>''
		GROUP BY m.chat ORDER BY COUNT(*) DESC, MAX(m.at) DESC LIMIT ?`, time.Now().AddDate(0, 0, -oftenDays).Unix(), statusRoom, limit)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out
}

// lookup memeriksa satu nomor yang diketik. Cuma dikerjakan saat diketuk, bukan selama mengetik.
func (b *bot) lookup(ctx context.Context, text string) (any, error) {
	n := phoneDigits(text)
	if n == "" {
		return nil, userError("Nomornya belum lengkap.")
	}
	if b.line == nil || b.line.lookup == nil {
		return nil, errOffline
	}
	j, in, err := b.line.lookup(ctx, n)
	if err != nil {
		logs.add("Nomor gagal dicek, " + err.Error())
		return nil, userError("Nomornya gagal dicek, coba lagi.")
	}
	if !in {
		return nil, userError("Nomor itu belum memakai WhatsApp.")
	}
	return chatRow{ID: j.ToNonAD().String(), Name: b.nameOf(j, "")}, nil
}

// createGroup membuat grup dengan anggota yang dipilih di lembar Obrolan baru.
func (b *bot) createGroup(a chatArgs) (any, error) {
	name := strings.Join(strings.Fields(a.Name), " ")
	if name == "" {
		return nil, userError("Namanya masih kosong.")
	}
	if len([]rune(name)) > groupLongest {
		return nil, userError("Namanya terlalu panjang, batasnya 100 huruf.")
	}
	req := whatsmeow.ReqCreateGroup{Name: name}
	for _, id := range a.Members {
		j, err := types.ParseJID(id)
		if err != nil || j.User == "" || j.Server != types.DefaultUserServer && j.Server != types.HiddenUserServer || b.isMe(j) {
			continue
		}
		req.Participants = append(req.Participants, j.ToNonAD())
	}
	if len(req.Participants) == 0 {
		return nil, userError("Pilih dulu anggotanya.")
	}
	if b.line == nil || b.line.create == nil {
		return nil, errOffline
	}
	g, err := b.line.create(req)
	if err != nil {
		logs.add("Grup gagal dibuat, " + err.Error())
		return nil, userError("Gagal dibuat. Cek sambungannya, lalu coba lagi.")
	}
	if g.Name == "" {
		g.Name = name
	}
	b.view.rename(g.JID, g.Name)
	return chatRow{ID: g.JID.ToNonAD().String(), Name: g.Name, Group: true}, nil
}
