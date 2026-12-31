package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

// Foto profil untuk tampilan Chat. Yang diambil versi kecilnya, beberapa kilobita, hanya untuk nama yang sedang
// terlihat di layar, lalu disimpan supaya tidak diambil lagi.

const (
	faceFresh = 7 * 24 * time.Hour
	faceNone  = 2 * 24 * time.Hour // yang tidak memasang foto dicek lagi lebih cepat
	faceMost  = 4 << 20
)

// portrait menanyakan foto profil. Alamat kosong berarti tidak ada, atau disembunyikan pemiliknya.
type portrait func(ctx context.Context, who types.JID, small bool) (id, address string, err error)

func pictureOf(cli *whatsmeow.Client) portrait {
	return func(ctx context.Context, who types.JID, small bool) (string, string, error) {
		p, err := cli.GetProfilePictureInfo(ctx, who, &whatsmeow.GetProfilePictureParams{Preview: small})
		if errors.Is(err, whatsmeow.ErrProfilePictureNotSet) || errors.Is(err, whatsmeow.ErrProfilePictureUnauthorized) || err == nil && p == nil {
			return "", "", nil
		}
		if err != nil {
			return "", "", err
		}
		return p.ID, p.URL, nil
	}
}

// loadFace mengunduh satu foto dari server WhatsApp.
var loadFace = func(ctx context.Context, address string) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || !strings.HasSuffix(u.Hostname(), ".whatsapp.net") {
		return nil, errors.New("alamat fotonya tidak dikenal")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server foto menjawab %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, faceMost))
}

type faceQueue struct {
	mu    sync.Mutex // satu per satu, supaya server tidak merasa dibanjiri
	until time.Time  // jeda sesudah ditolak
}

// face mengembalikan nama berkas foto profil, atau kosong bila tidak ada.
func (b *bot) face(ctx context.Context, id string) (any, error) {
	x := b.view
	j, err := b.faceJID(id)
	if err != nil {
		return nil, err
	}
	b.faces.mu.Lock()
	defer b.faces.mu.Unlock()
	file, fresh := x.savedFace(id, b.now())
	if fresh || b.now().Before(b.faces.until) || b.line == nil || b.line.picture == nil {
		return map[string]any{"file": file}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	pic, address, err := b.line.picture(ctx, b.person1(j), true)
	if err != nil {
		// Biasanya karena terlalu sering bertanya. Berhenti sebentar, inisialnya tetap tampil.
		b.faces.until = b.now().Add(2 * time.Minute)
		return map[string]any{"file": file}, nil
	}
	name := ""
	if address != "" {
		name = faceName(b.person1(j).String() + pic)
		if name != file || !x.hasFace(name) {
			data, err := loadFace(ctx, address)
			if err != nil || !isPicture(data) {
				return map[string]any{"file": file}, nil
			}
			if err := x.writeFace(name, data); err != nil {
				return nil, err
			}
		}
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.exec(`INSERT OR REPLACE INTO faces(jid,file,at) VALUES(?,?,?)`, id, name, b.now().Unix())
	if file != "" && file != name {
		x.dropFace(file)
	}
	x.version.Add(1)
	return map[string]any{"file": name}, nil
}

// faceJID mengenali alamat orang atau grup. "aku" berarti pemilik nomornya.
func (b *bot) faceJID(id string) (types.JID, error) {
	if id == "aku" {
		pn, _ := b.ownIDs()
		return pn.ToNonAD(), nil
	}
	j, err := types.ParseJID(id)
	if err != nil || j.User == "" || j.Server != types.DefaultUserServer && j.Server != types.GroupServer && j.Server != types.HiddenUserServer {
		return j, userError("Fotonya tidak ditemukan.")
	}
	return j, nil
}

// photo mengunduh foto profil ukuran penuh, hanya saat fotonya diketuk.
func (b *bot) photo(ctx context.Context, id string) (any, error) {
	j, err := b.faceJID(id)
	if err != nil {
		return nil, err
	}
	if b.line == nil || b.line.picture == nil {
		return nil, errOffline
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	pic, address, err := b.line.picture(ctx, b.person1(j), false)
	if err != nil {
		return nil, userError("Fotonya gagal diambil. Coba lagi sebentar.")
	}
	if address == "" {
		return nil, userError("Tidak ada foto profil, atau disembunyikan pemiliknya.")
	}
	name := faceName("penuh" + b.person1(j).String() + pic)
	path := filepath.Join(b.view.dir, "media", name)
	if _, err := os.Stat(path); err != nil {
		data, err := loadFace(ctx, address)
		if err != nil || !isPicture(data) {
			return nil, userError("Fotonya gagal diunduh. Coba lagi ya.")
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return nil, err
		}
	}
	return map[string]any{"file": name}, nil
}

func faceName(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:16]) + ".jpg"
}

func isPicture(data []byte) bool {
	return bytes.HasPrefix(data, []byte("\xFF\xD8")) || bytes.HasPrefix(data, []byte("\x89PNG")) || bytes.HasPrefix(data, []byte("RIFF"))
}

func (x *inbox) savedFace(id string, now time.Time) (file string, fresh bool) {
	var at int64
	if x.db.QueryRow(`SELECT file,at FROM faces WHERE jid=?`, id).Scan(&file, &at) != nil {
		return "", false
	}
	if file == "" {
		return "", now.Sub(time.Unix(at, 0)) < faceNone
	}
	return file, now.Sub(time.Unix(at, 0)) < faceFresh && x.hasFace(file)
}

func (x *inbox) hasFace(file string) bool {
	_, err := os.Stat(filepath.Join(x.dir, "foto", file))
	return err == nil
}

func (x *inbox) writeFace(name string, data []byte) error {
	folder := filepath.Join(x.dir, "foto")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(folder, name+".part"), data, 0o600); err != nil {
		return err
	}
	return os.Rename(filepath.Join(folder, name+".part"), filepath.Join(folder, name))
}

// dropFace membuang foto lama bila tidak dipakai baris lain. Dipanggil dengan mu terkunci.
func (x *inbox) dropFace(file string) {
	var used int
	if x.db.QueryRow(`SELECT COUNT(*) FROM faces WHERE file=?`, file).Scan(&used) == nil && used == 0 {
		_ = os.Remove(filepath.Join(x.dir, "foto", filepath.Base(file)))
	}
}

// knownFaces adalah foto yang sudah tersimpan dan belum perlu dicek lagi.
func (x *inbox) knownFaces() map[string]string {
	out := map[string]string{}
	now := time.Now()
	rows, err := x.db.Query(`SELECT jid,file FROM faces WHERE at>CASE WHEN file='' THEN ? ELSE ? END`, now.Add(-faceNone).Unix(), now.Add(-faceFresh).Unix())
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id, file string
		if rows.Scan(&id, &file) == nil {
			out[id] = file
		}
	}
	return out
}

// faceChanged membuat fotonya diambil ulang saat berikutnya terlihat.
func (b *bot) faceChanged(j types.JID) {
	x := b.view
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.exec(`UPDATE faces SET at=0 WHERE jid=? OR jid=?`, j.ToNonAD().String(), b.person1(j).String()) > 0 {
		x.version.Add(1)
	}
}
