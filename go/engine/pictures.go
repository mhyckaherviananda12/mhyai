package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

// Gambar di dalam dokumen. AI menulis ![keterangan](sumber) di tempat gambarnya, dan sumbernya salah satu dari
//
//	foto 1            foto yang dikirim penanya
//	cari solar panel  foto asli dari Wikimedia Commons, atau logo lembaga dari halamannya sendiri
//	buat a robot      ilustrasi buatan AI
//
// Gambarnya disimpan di HP selama dokumennya masih bisa diubah, supaya "jadikan word" tidak mengambilnya lagi.

const (
	photoTTL   = 30 * time.Minute
	photoMost  = 10
	pictureMax = 1600 // piksel sisi terpanjang
	searchMost = 5
	paintMost  = 3
)

var commonsBase = "https://commons.wikimedia.org/w/api.php"

// Wikimedia meminta alamat yang bisa dihubungi di UA.
var commonsHeaders = map[string]string{"User-Agent": "MhyAi/1.0 (https://github.com/mhyckaherviananda12/mhyai)"}

type picture struct {
	data []byte // selalu JPEG
	w, h int
}

type gallery map[string]picture

// docPic adalah satu gambar yang ditulis AI di dokumen.
type docPic struct{ caption, key, size string }

var (
	rePic      = regexp.MustCompile(`!\[([^\]\n]*)\]\(((?:[^()\n]|\([^()\n]*\))*)\)`)
	rePicSize  = regexp.MustCompile(`(?i)\s*\|\s*(kecil|sedang|besar|penuh)?\s*$`)
	rePicPhoto = regexp.MustCompile(`(?i)^(?:foto|photo|gambar|image)[\s_-]*(\d{1,2})$`)
	rePicKind  = regexp.MustCompile(`(?i)^(cari|search|buat|bikin|ilustrasi|generate)\s*[:\s]\s*(.+)$`)
	reFigure   = regexp.MustCompile(`(?i)^(?:gambar|foto|figure)\s*\d+(?:\.\d+)*\s*[.:)–-]*\s*`)
	reBullet   = regexp.MustCompile(`^(?:[-*+•>#]\s*)+$`)
)

func readPic(caption, source string) docPic {
	p := docPic{caption: strings.TrimSpace(caption)}
	if m := rePicSize.FindStringSubmatch(source); m != nil {
		p.size = strings.ToLower(m[1])
		source = source[:len(source)-len(m[0])]
	}
	source = strings.ToLower(strings.Join(strings.Fields(printable(source)), " "))
	if m := rePicPhoto.FindStringSubmatch(source); m != nil {
		n, _ := strconv.Atoi(m[1])
		p.key = "foto " + strconv.Itoa(n)
	} else if m := rePicKind.FindStringSubmatch(source); m != nil {
		p.key = "buat " + m[2]
		if m[1] == "cari" || m[1] == "search" {
			p.key = "cari " + m[2]
		}
	} else if c := strings.ToLower(printable(reFigure.ReplaceAllString(p.caption, ""))); c != "" {
		p.key = "cari " + c // AI menulis tautan karangan, jadi dicari menurut keterangannya
	}
	return p
}

// takePics memisahkan gambar dari tulisan di satu baris.
func takePics(t string) (string, []docPic) {
	if !strings.Contains(t, "![") {
		return t, nil
	}
	var pics []docPic
	rest := rePic.ReplaceAllStringFunc(t, func(s string) string {
		m := rePic.FindStringSubmatch(s)
		if p := readPic(m[1], m[2]); p.key != "" {
			pics = append(pics, p)
		}
		return " "
	})
	rest = strings.TrimRight(rest, " ")
	if reBullet.MatchString(strings.TrimSpace(rest)) {
		rest = ""
	}
	return rest, pics
}

// shrink mengecilkan gambar dan menjadikannya JPEG berlatar putih.
func shrink(data []byte, most int) (picture, error) {
	bad := userError("Gambarnya tidak bisa dibaca, coba kirim ulang.")
	c, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || c.Width < 1 || c.Height < 1 || c.Width*c.Height > 60_000_000 {
		return picture{}, bad
	}
	if format == "jpeg" && max(c.Width, c.Height) <= most && len(data) < 900_000 && (c.ColorModel == color.YCbCrModel || c.ColorModel == color.GrayModel) {
		return picture{data, c.Width, c.Height}, nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return picture{}, bad
	}
	full := image.NewRGBA(image.Rect(0, 0, c.Width, c.Height))
	draw.Draw(full, full.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(full, full.Bounds(), src, src.Bounds().Min, draw.Over)
	out := full
	if big := max(c.Width, c.Height); big > most {
		w, h := max(1, c.Width*most/big), max(1, c.Height*most/big)
		out = image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			y0, y1 := y*c.Height/h, max(y*c.Height/h+1, (y+1)*c.Height/h)
			for x := range w {
				x0, x1 := x*c.Width/w, max(x*c.Width/w+1, (x+1)*c.Width/w)
				var sum [3]int
				for sy := y0; sy < y1; sy++ {
					row := full.Pix[sy*full.Stride+x0*4 : sy*full.Stride+x1*4]
					for i := 0; i < len(row); i += 4 {
						sum[0] += int(row[i])
						sum[1] += int(row[i+1])
						sum[2] += int(row[i+2])
					}
				}
				n, at := (y1-y0)*(x1-x0), y*out.Stride+x*4
				out.Pix[at], out.Pix[at+1], out.Pix[at+2], out.Pix[at+3] = uint8(sum[0]/n), uint8(sum[1]/n), uint8(sum[2]/n), 255
			}
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, out, &jpeg.Options{Quality: 87}); err != nil {
		return picture{}, bad
	}
	return picture{b.Bytes(), out.Rect.Dx(), out.Rect.Dy()}, nil
}

// fit menghitung ukuran gambar dalam milimeter. Gambar kecil tidak diperbesar sampai pecah.
func (l layout) fit(p picture, room float64, size string, alone bool) (float64, float64) {
	w, tall := room, 0.42
	if alone {
		switch size {
		case "kecil":
			w *= 0.4
		case "besar", "penuh":
			tall = 0.8
		default:
			w *= 0.68
		}
	}
	w = min(w, float64(p.w)*25.4/96)
	h := w * float64(p.h) / float64(p.w)
	if most := (l.h - l.margin[1] - l.margin[3]) * tall; h > most {
		w, h = w*most/h, most
	}
	return w, h
}

// picRow adalah gambar yang berdampingan dengan tinggi yang sama.
type picRow struct {
	pics  []docPic
	art   []picture
	wide  []float64
	high  float64
	room  float64 // lebar tempat tiap gambar
	space float64
}

func (l layout) picRows(pics []docPic, art gallery, width float64) []picRow {
	var have []docPic
	for _, p := range pics {
		if _, ok := art[p.key]; ok {
			have = append(have, p)
		}
	}
	each := 3
	if len(have) == 4 {
		each = 2
	}
	var out []picRow
	for len(have) > 0 {
		n := min(each, len(have))
		row := picRow{pics: have[:n], space: 4}
		row.room = (width - row.space*float64(n-1)) / float64(n)
		for i, p := range row.pics {
			g := art[p.key]
			_, h := l.fit(g, row.room, p.size, n == 1)
			if i == 0 || h < row.high {
				row.high = h
			}
			row.art = append(row.art, g)
		}
		for _, g := range row.art {
			row.wide = append(row.wide, row.high*float64(g.w)/float64(g.h))
		}
		out, have = append(out, row), have[n:]
	}
	return out
}

// coverFit adalah ukuran logo atau gambar di sampul.
func (l layout) coverFit(p picture, size string, width float64) (float64, float64) {
	h := 38.0
	switch size {
	case "kecil":
		h = 26
	case "besar", "penuh":
		h = 60
	}
	w := h * float64(p.w) / float64(p.h)
	if w > width*0.7 {
		w, h = width*0.7, width*0.7*float64(p.h)/float64(p.w)
	}
	return w, h
}

/* ---------- Foto yang baru dikirim ---------- */

// photo adalah foto yang belum tentu dipakai, jadi yang disimpan cuma tautan unduhannya di memori sementara.
type photo struct {
	id    types.MessageID
	image *waE2E.ImageMessage
	data  []byte // terisi untuk gambar buatan bot sendiri
	at    time.Time
}

func (b *bot) keepPhoto(key string, p photo) {
	p.at = b.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	for k, list := range b.photos {
		for len(list) > 0 && p.at.Sub(list[0].at) > photoTTL {
			list = list[1:]
		}
		if len(list) == 0 {
			delete(b.photos, k)
		} else {
			b.photos[k] = list
		}
	}
	list := append(b.photos[key], p)
	b.photos[key] = append([]photo{}, list[max(0, len(list)-photoMost):]...)
}

const (
	photoWords = `(?:foto|photo|gambar|screenshot|screenshoot|ss|tangkapan layar|logo|dokumentasi|ilustrasi)`
	putWords   = `(?:masuk(?:in|kan)|sisip(?:in|kan)|selip(?:in|kan)|tempel(?:in|kan)?|pasang(?:in|kan)?|taruh|taro|lampir(?:in|kan)|sertakan|sertain)`
)

var (
	rePut      = regexp.MustCompile(`(?i)\b` + putWords + `\b`)
	reMaybePut = regexp.MustCompile(`(?i)\b(?:tambah(?:in|kan|i)?|ganti(?:in|kan)?|(?:kasih|pakai|pake)\s+(?:\p{L}+\s+){0,2}` + photoWords + `)\b`)
	rePhoto    = regexp.MustCompile(`(?i)\b` + photoWords + `(?:nya|-\w+)?\b`)
	rePlace    = regexp.MustCompile(`(?i)\b(?:dokumen|laporan|makalah|proposal|surat|tugas|artikel|modul|word|pdf|file|berkas|bab|bagian|halaman|sampul|cover|lampiran|paragraf|sebelum|sesudah|setelah|di bawah|di atas)(?:nya)?\b`)
	reRecent   = regexp.MustCompile(`(?i)\b` + photoWords + `(?:nya|\s?-?\s?` + photoWords + `(?:nya)?)?\s+(?:yang\s+)?(?:tadi|barusan|itu|ini|tersebut|di atas|aku|saya|kukirim|sudah|udah|semua)\b|\bfoto\s?-?\s?foto|\bsemua\s+(?:foto|gambar)|\b(?:foto|screenshot|dokumentasi)nya\b|` +
		`\b` + putWords + `\s+(?:\p{L}+\s+){0,2}(?:foto|photo|ss|screenshot|dokumentasi|logo)\b`)
)

// wantsPicture mengenali permintaan memasang gambar di dokumen yang sudah ada.
func wantsPicture(q string, attached bool) bool {
	if reHowTo.MatchString(q) {
		return false
	}
	if wantsFetched(q) {
		return true
	}
	photo := rePhoto.MatchString(q)
	return rePut.MatchString(q) && (attached || photo) || reMaybePut.MatchString(q) && (attached || photo) && rePlace.MatchString(q)
}

// expecting menandai bahwa foto berikutnya dari orang ini masih satu album dengan permintaannya, jadi tidak dijawab sendiri.
func (b *bot) expecting(key string, start bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if start {
		b.albums[key] = b.now()
		return true
	}
	return b.now().Sub(b.albums[key]) < 20*time.Second
}

// waitAlbum menunggu foto lain dari album yang sama selesai masuk.
func (b *bot) waitAlbum(ctx context.Context, key string) {
	last, quiet := -1, 0
	for i := 0; i < 15 && quiet < 3; i++ {
		b.mu.Lock()
		n := len(b.photos[key])
		b.mu.Unlock()
		if quiet++; n != last {
			last, quiet = n, 0
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(b.pause):
		}
	}
}

// takePhotos mengumpulkan foto yang dimaksud penanya, yaitu lampirannya beserta albumnya, foto yang dibalas, dan foto
// yang tadi dikirim bila disebut.
func (b *bot) takePhotos(ctx context.Context, r *request, ask string) ([]picture, error) {
	key := r.key()
	if r.own.image != nil {
		b.waitAlbum(ctx, key)
	}
	now := b.now()
	b.mu.Lock()
	recent := append([]photo{}, b.photos[key]...)
	b.mu.Unlock()
	var list []photo
	seen := map[string]bool{}
	add := func(p photo) {
		if hash := string(p.image.GetFileSHA256()); hash != "" {
			if seen[hash] {
				return
			}
			seen[hash] = true
		}
		list = append(list, p)
	}
	if r.quoted.image != nil {
		add(photo{image: r.quoted.image})
	}
	tadi := reRecent.MatchString(ask)
	sent := now
	for _, p := range recent {
		if p.id == r.info.ID {
			sent = p.at
		}
	}
	for _, p := range recent {
		album := r.own.image != nil && sent.Sub(p.at).Abs() <= time.Minute && p.data == nil
		if p.id == r.info.ID || album || tadi && now.Sub(p.at) <= photoTTL {
			add(p)
		}
	}
	if len(list) == 0 && r.own.image != nil {
		add(photo{image: r.own.image})
	}
	var out []picture
	var first error
	for _, p := range list[:min(len(list), photoMost)] {
		data, err := p.data, error(nil)
		if data == nil {
			data, err = b.download(ctx, p.image, p.image.GetFileLength())
		}
		var pic picture
		if err == nil {
			pic, err = shrink(data, pictureMax)
		}
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		out = append(out, pic)
	}
	if len(out) == 0 {
		return nil, first
	}
	return out, nil
}

// photoParts menyimpan foto untuk dokumen ini, memberinya nomor sesudah foto yang sudah ada, lalu menyiapkannya untuk AI.
func (b *bot) photoParts(ctx context.Context, r *request, ask string) (parts []part, from, to int, err error) {
	pics, err := b.takePhotos(ctx, r, ask)
	if err != nil || len(pics) == 0 {
		return nil, 0, 0, err
	}
	from = 1
	for b.hasArt(r.art, "foto "+strconv.Itoa(from)) {
		from++
	}
	to = from - 1
	for _, p := range pics {
		to++
		b.saveArt(r.art, "foto "+strconv.Itoa(to), p.data)
		parts = append(parts, part{text: "Foto " + strconv.Itoa(to)}, part{mime: "image/jpeg", data: p.data})
	}
	return parts, from, to, nil
}

func photoNote(from, to int) string {
	if to < from {
		return ""
	}
	which := "foto " + strconv.Itoa(from)
	if to > from {
		which += " sampai foto " + strconv.Itoa(to)
	}
	return "\n\nPenanya mengirim " + which + ". Bila penanya meminta fotonya dimasukkan, atau fotonya dokumentasi untuk isi dokumen, pasang di tempat yang paling cocok dengan isinya, " +
		"misalnya ![keterangan](foto " + strconv.Itoa(from) + "), dengan keterangan menurut yang terlihat di foto. Bila fotonya cuma bahan seperti soal atau catatan, pakai isinya saja dan jangan dipasang."
}

// addUnused memasang foto yang diminta dimasukkan tetapi terlewat oleh AI.
func addUnused(text, ask string, from, to int) string {
	if to < from || !rePut.MatchString(ask) && !(reMaybePut.MatchString(ask) && rePhoto.MatchString(ask)) {
		return text
	}
	used := map[string]bool{}
	for _, m := range rePic.FindAllStringSubmatch(text, -1) {
		used[readPic(m[1], m[2]).key] = true
	}
	var rows []string
	for i := from; i <= to; i++ {
		if used["foto "+strconv.Itoa(i)] {
			continue
		}
		one := fmt.Sprintf("![Dokumentasi](foto %d)", i)
		if n := len(rows); n > 0 && !strings.Contains(rows[n-1], ") ![") {
			rows[n-1] += " " + one
		} else {
			rows = append(rows, one)
		}
	}
	if len(rows) == 0 {
		return text
	}
	return strings.TrimRight(text, "\n ") + "\n\n## Dokumentasi\n\n" + strings.Join(rows, "\n\n") + "\n"
}

/* ---------- Simpanan gambar dokumen ---------- */

func (b *bot) artOwner(key string) string {
	return strings.TrimSuffix(filepath.Base(b.memoryPath(key)), ".json")
}

func (b *bot) newArt(key string) string {
	return b.artOwner(key) + "-" + strconv.FormatInt(b.now().UnixNano(), 36)
}

func (b *bot) artPath(art, key string) string {
	h := sha256.Sum256([]byte(key))
	return filepath.Join(b.dir, "gambar", art, hex.EncodeToString(h[:10])+".jpg")
}

func (b *bot) hasArt(art, key string) bool {
	_, err := os.Stat(b.artPath(art, key))
	return art != "" && err == nil
}

func (b *bot) saveArt(art, key string, data []byte) {
	path := b.artPath(art, key)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err == nil {
		err = os.WriteFile(path, data, 0o600)
		if err != nil {
			logs.add("Gambar dokumen gagal disimpan, " + err.Error())
		}
	}
}

// sweepArt menghapus gambar dokumen yang sudah tidak bisa diubah lagi. owner yang diisi menghapus semua gambar orang itu kecuali keep.
func (b *bot) sweepArt(owner, keep string) {
	root := filepath.Join(b.dir, "gambar")
	list, _ := os.ReadDir(root)
	for _, e := range list {
		if e.Name() == keep {
			continue
		}
		info, err := e.Info()
		if owner != "" && strings.HasPrefix(e.Name(), owner+"-") || err == nil && b.now().Sub(info.ModTime()) > docTTL {
			_ = os.RemoveAll(filepath.Join(root, e.Name()))
		}
	}
}

/* ---------- Menyiapkan gambar yang ditulis AI ---------- */

// illustrate mengambil semua gambar yang disebut di dokumen. Yang tidak didapat dibuang dari dokumennya dan keterangannya dikembalikan.
func (b *bot) illustrate(ctx context.Context, r *request, text string) (string, gallery, []string) {
	art := gallery{}
	if !strings.Contains(text, "![") {
		return text, art, nil
	}
	credits := map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	searches, paints, logos := 0, 0, 0
	seen := map[string]bool{}
	for _, m := range rePic.FindAllStringSubmatch(text, -1) {
		p := readPic(m[1], m[2])
		if p.key == "" || seen[p.key] {
			continue
		}
		seen[p.key] = true
		if data, err := os.ReadFile(b.artPath(r.art, p.key)); err == nil {
			if pic, err := shrink(data, pictureMax); err == nil {
				art[p.key] = pic
				continue
			}
		}
		kind, words, _ := strings.Cut(p.key, " ")
		logo := isLogo(kind, words, p.caption)
		switch {
		case logo:
			logos++
		case kind == "cari":
			searches++
		case kind == "buat":
			paints++
		}
		if kind == "foto" || searches > searchMost && kind == "cari" && !logo || paints > paintMost && kind == "buat" && !logo || logo && logos > logoMost {
			continue
		}
		r.doing("gambar")
		wg.Add(1)
		go func() {
			defer wg.Done()
			var data []byte
			var credit string
			var err error
			if logo {
				data, err = b.findLogo(ctx, words, p.caption)
			} else if kind == "cari" {
				data, credit, err = findPicture(ctx, words, p.caption)
			} else {
				data, err = paint(ctx, words)
			}
			var pic picture
			if err == nil {
				pic, err = shrink(data, pictureMax)
			}
			if err != nil {
				logs.add("Gambar dokumen tidak didapat, " + err.Error())
				return
			}
			b.saveArt(r.art, p.key, pic.data)
			mu.Lock()
			art[p.key], credits[p.key] = pic, credit
			mu.Unlock()
		}()
	}
	wg.Wait()
	var missing []string
	text = rePic.ReplaceAllStringFunc(text, func(s string) string {
		m := rePic.FindStringSubmatch(s)
		p := readPic(m[1], m[2])
		if _, ok := art[p.key]; !ok {
			if name := reFigure.ReplaceAllString(p.caption, ""); name != "" {
				missing = append(missing, name)
			}
			return ""
		}
		if c := credits[p.key]; c != "" {
			p.caption = strings.TrimSpace(strings.TrimRight(p.caption, ". ") + " (" + c + ")")
		}
		if p.size != "" {
			return "![" + p.caption + "](" + p.key + " | " + p.size + ")"
		}
		return "![" + p.caption + "](" + p.key + ")"
	})
	return text, art, missing
}

type commonsFile struct {
	link, credit, name string
	loose              bool // dari artikel yang sekadar membahasnya, jadi cuma dipakai kalau AI menyatakan cocok
}

func searchCommons(ctx context.Context, q string) ([]commonsFile, error) {
	u := commonsBase + "?action=query&format=json&generator=search&gsrnamespace=6&gsrlimit=8&prop=imageinfo&iiprop=url%7Cmime%7Cextmetadata&iiurlwidth=960" +
		"&iiextmetadatafilter=Artist%7CLicenseShortName&gsrsearch=" + url.QueryEscape("filetype:bitmap|drawing "+q)
	data, err := askWiki(ctx, "Wikimedia Commons", u, commonsHeaders)
	if err != nil {
		return nil, err
	}
	var out struct {
		Query struct {
			Pages map[string]struct {
				Index int    `json:"index"`
				Title string `json:"title"`
				Info  []struct {
					Thumb string `json:"thumburl"`
					URL   string `json:"url"`
					Mime  string `json:"mime"`
					Meta  map[string]struct {
						Value any `json:"value"`
					} `json:"extmetadata"`
				} `json:"imageinfo"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	type found struct {
		i int
		f commonsFile
	}
	var list []found
	for _, p := range out.Query.Pages {
		if len(p.Info) == 0 || !strings.HasPrefix(p.Info[0].Mime, "image/") || p.Info[0].Mime == "image/webp" {
			continue
		}
		i := p.Info[0]
		link := i.Thumb
		if link == "" {
			link = i.URL
		}
		credit := "Wikimedia Commons"
		for _, k := range []string{"Artist", "LicenseShortName"} {
			if v, _ := i.Meta[k].Value.(string); v != "" {
				v = strings.Join(strings.Fields(strings.NewReplacer("[", " ", "]", " ", "(", " ", ")", " ", "|", " ", ":", " ", "*", " ", "_", " ").Replace(plain(v))), " ")
				if v != "" {
					credit += ", " + clip(v, 40)
				}
			}
		}
		if link != "" {
			list = append(list, found{p.Index, commonsFile{link: link, credit: credit, name: strings.TrimPrefix(p.Title, "File:")}})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].i < list[j].i })
	var files []commonsFile
	for _, f := range list {
		files = append(files, f.f)
	}
	return files, nil
}

// searchArticles mengambil gambar utama artikel Wikipedia bahasa Inggris yang paling cocok.
func searchArticles(ctx context.Context, q string) ([]commonsFile, error) {
	data, err := askWiki(ctx, "Wikipedia", wikiEnBase+"?action=query&format=json&generator=search&gsrlimit=6&prop=pageimages&piprop=name%7Cthumbnail&pithumbsize=960&gsrsearch="+url.QueryEscape(q), commonsHeaders)
	if err != nil {
		return nil, err
	}
	var out struct {
		Query struct {
			Pages map[string]struct {
				Index int    `json:"index"`
				Title string `json:"title"`
				Thumb struct {
					Source string `json:"source"`
				} `json:"thumbnail"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	var files []commonsFile
	for i := 1; i <= 6; i++ {
		for _, p := range out.Query.Pages {
			if p.Index == i && p.Thumb.Source != "" {
				files = append(files, commonsFile{link: p.Thumb.Source, credit: "Wikipedia", name: p.Title})
			}
		}
	}
	return files, nil
}

// sameFile mengambil nama berkas dari tautannya, karena berkas yang sama bertautan lain di tiap Wikipedia.
func sameFile(link string) string {
	link, _, _ = strings.Cut(link, "?")
	name := link[strings.LastIndex(link, "/")+1:]
	if s, err := url.PathUnescape(name); err == nil {
		name = s
	}
	return strings.ToLower(reThumb.ReplaceAllString(name, ""))
}

var reThumb = regexp.MustCompile(`^\d+px-`)

// gather mengumpulkan calon foto. Gambar utama artikel yang judulnya persis paling dulu, lalu hasil pencarian Commons. Bila
// keduanya kurang dari want, misalnya karena Commons sibuk, ditambah gambar dari artikel yang membahasnya.
func gather(ctx context.Context, titles []string, q string, want int) ([]commonsFile, error) {
	var names []string
	for _, t := range titles {
		if t = strings.Join(strings.Fields(strings.NewReplacer("|", " ", "#", " ", "[", " ", "]", " ", "{", " ", "}", " ").Replace(t)), " "); t != "" && len(t) < 100 {
			names = append(names, t, titled(t))
		}
	}
	var files []commonsFile
	seen := map[string]bool{}
	add := func(f commonsFile) {
		if k := sameFile(f.link); !seen[k] {
			seen[k] = true
			files = append(files, f)
		}
	}
	for _, base := range []string{wikiBase, wikiEnBase} {
		list, err := pageImages(ctx, base, names)
		if err != nil {
			logs.add("Halaman Wikipedia tidak terbuka, " + err.Error())
		}
		for _, p := range list {
			if !reLogoFile.MatchString(p.file) {
				add(commonsFile{link: p.link, credit: "Wikipedia", name: p.title + ", " + p.file})
			}
		}
	}
	// Pencariannya menuntut semua kata ada, jadi kata paling belakang dikurangi bila tidak ada hasil.
	words := strings.Fields(q)
	var list []commonsFile
	var err error
	for n := min(len(words), 8); n > 0 && len(list) == 0; n = min(n-1, (n+1)/2) {
		if list, err = searchCommons(ctx, strings.Join(words[:n], " ")); err != nil {
			break
		}
	}
	for _, f := range list {
		add(f)
	}
	if len(list) == 0 && len(files) < want {
		more, e := searchArticles(ctx, q)
		for _, f := range more {
			f.loose = true
			add(f)
		}
		if err == nil {
			err = e
		}
	}
	if len(files) > 0 {
		err = nil
	}
	return files, err
}

// loadPictures mengunduh paling banyak most calon foto. Yang rusak dilewati.
func loadPictures(ctx context.Context, files []commonsFile, most int) ([]picture, []commonsFile) {
	var got []picture
	var from []commonsFile
	for _, f := range files {
		if len(got) == most {
			break
		}
		data, err := doRequest(ctx, "Wikimedia Commons", "GET", f.link, commonsHeaders, nil)
		if err != nil {
			logs.add("Calon foto tidak terunduh, " + err.Error())
			continue
		}
		if p, err := shrink(data, pictureMax); err == nil {
			got, from = append(got, p), append(from, f)
		}
	}
	return got, from
}

// choose meminta AI memilih paling banyak n foto yang benar benar cocok, urut dari yang terbaik.
func choose(ctx context.Context, pics []picture, files []commonsFile, system, ask string, n int) ([]int, error) {
	parts := []part{}
	for i, p := range pics {
		if small, err := shrink(p.data, 420); err == nil {
			parts = append(parts, part{text: "Gambar " + strconv.Itoa(i+1) + ", berkas " + clip(files[i].name, 120)}, part{mime: "image/jpeg", data: small.data})
		}
	}
	a, err := runAI(ctx, jobSee, system, nil, append(parts, part{text: ask}))
	if err != nil {
		return nil, err
	}
	var out []int
	seen := map[int]bool{}
	for _, s := range reDigits.FindAllString(a, -1) {
		if k, err := strconv.Atoi(s); err == nil && k >= 1 && k <= len(pics) && !seen[k] && len(out) < n {
			seen[k] = true
			out = append(out, k-1)
		}
	}
	return out, nil
}

// findPicture mencari foto asli lalu meminta AI memilih yang benar benar cocok, supaya dokumennya tidak berisi gambar yang salah.
func findPicture(ctx context.Context, q, caption string) ([]byte, string, error) {
	files, err := gather(ctx, []string{reFigure.ReplaceAllString(caption, ""), q}, q, 1)
	pics, files := loadPictures(ctx, files, 5)
	if len(pics) == 0 {
		if err == nil {
			err = userError("Gambar \"" + q + "\" tidak ketemu.")
		}
		return nil, "", err
	}
	chosen, err := choose(ctx, pics, files, "Kamu memilih gambar yang tepat untuk dokumen. Pertimbangkan isi gambar dan nama berkasnya. Jawab satu angka saja.",
		"Mana yang paling tepat menampilkan \""+caption+"\" ("+q+") untuk dipasang di dokumen? Jawab satu angka saja, atau 0 bila tidak ada yang cocok.", 1)
	if err != nil && !files[0].loose {
		chosen = []int{0} // AI sedang tidak bisa memilih, jadi dipakai hasil teratas
	}
	if len(chosen) == 0 {
		return nil, "", userError("Gambar \"" + q + "\" tidak ada yang cocok.")
	}
	return pics[chosen[0]].data, files[chosen[0]].credit, nil
}
