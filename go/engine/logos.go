package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Logo kampus, sekolah, dan perusahaan. Berkasnya di Wikimedia sering tidak bernama "logo" dan pencariannya kadang sibuk,
// jadi logonya diambil dari halaman lembaganya sendiri, yaitu Wikipedia bahasa Indonesia, Wikidata, lalu Wikipedia bahasa
// Inggris. Sekali didapat, logonya disimpan di HP dan seterusnya tidak diunduh lagi.

const logoMost = 4 // logo yang diambil untuk satu dokumen

var (
	wikiEnBase   = "https://en.wikipedia.org/w/api.php"
	wikidataBase = "https://www.wikidata.org/w/api.php"

	reLogo     = regexp.MustCompile(`(?i)\b(?:logo|lambang|emblem|crest|seal)(?:nya)?\b`)
	reLogoFile = regexp.MustCompile(`(?i)logo|lambang|emblem|seal|crest|coat[ _-]of[ _-]arms|wordmark`)
	reOrg      = regexp.MustCompile(`(?i)\b(?:universitas|universiti|university|institut|institute|politeknik|sekolah|akademi|kementerian|sma|smk|smp|sman|smkn|smpn)\b`)
	reOrgTail  = regexp.MustCompile(`(?i)\b(?:universitas|universiti|institut|politeknik|sekolah tinggi|akademi|kementerian)\b.*$`)
	reAside    = regexp.MustCompile(`\([^()]*\)`)
)

var logoFiller = map[string]bool{"of": true, "the": true, "dari": true, "untuk": true, "resmi": true, "official": true, "terbaru": true, "png": true, "hd": true,
	"svg": true, "transparan": true, "transparent": true, "gambar": true, "image": true, "kampus": true}

// isLogo mengenali gambar yang dimaksud sebagai logo lembaga. Logo yang diminta dibuat AI tetap dicari bila lembaganya nyata.
func isLogo(kind, words, caption string) bool {
	return reLogo.MatchString(caption+" "+words) && (kind == "cari" || kind == "buat" && reOrg.MatchString(caption+" "+words))
}

// logoNames menyusun nama lembaga yang mungkin dari keterangan dan kata carinya, dari yang paling lengkap.
func logoNames(words, caption string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		if s = strings.TrimSpace(strings.NewReplacer("|", " ", "#", " ", "[", " ", "]", " ", "{", " ", "}", " ", "<", " ", ">", " ").Replace(s)); s != "" && !seen[s] && len(out) < 10 {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, s := range []string{caption, words} {
		s = reLogo.ReplaceAllString(reAside.ReplaceAllString(reFigure.ReplaceAllString(s, ""), " "), " ")
		f := strings.Fields(strings.Trim(s, " .,"))
		for len(f) > 0 && logoFiller[strings.ToLower(f[0])] {
			f = f[1:]
		}
		for len(f) > 0 && logoFiller[strings.ToLower(f[len(f)-1])] {
			f = f[:len(f)-1]
		}
		if len(f) == 0 {
			continue
		}
		s = strings.Join(f, " ")
		for _, v := range []string{s, reOrgTail.FindString(s)} {
			add(v)
			add(titled(v))
		}
		if len(f) == 1 && utf8.RuneCountInString(s) <= 7 {
			add(strings.ToUpper(s))
		}
	}
	return out
}

// titled menulis nama dengan huruf besar di awal tiap kata, karena judul Wikipedia membedakannya.
func titled(s string) string {
	f := strings.Fields(s)
	for i, w := range f {
		if i > 0 && (w == "dan" || w == "di" || w == "of" || w == "and" || w == "the") {
			continue
		}
		r, n := utf8.DecodeRuneInString(w)
		f[i] = string(unicode.ToUpper(r)) + w[n:]
	}
	return strings.Join(f, " ")
}

type pageImage struct{ title, file, link string }

// pageImages mengambil gambar utama halaman Wikipedia menurut judulnya, urut sesuai nama yang diberikan.
func pageImages(ctx context.Context, base string, names []string) ([]pageImage, error) {
	if len(names) == 0 {
		return nil, nil
	}
	data, err := askWiki(ctx, "Wikipedia", base+"?action=query&format=json&redirects=1&prop=pageimages&piprop=name%7Cthumbnail&pithumbsize=960&pilicense=any&titles="+
		url.QueryEscape(strings.Join(names, "|")), commonsHeaders)
	if err != nil {
		return nil, err
	}
	type move struct{ From, To string }
	var out struct {
		Query struct {
			Normalized []move `json:"normalized"`
			Redirects  []move `json:"redirects"`
			Pages      map[string]struct {
				Title string `json:"title"`
				Image string `json:"pageimage"`
				Thumb struct {
					Source string `json:"source"`
				} `json:"thumbnail"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	var list []pageImage
	seen := map[string]bool{}
	for _, name := range names {
		for _, m := range append(out.Query.Normalized, out.Query.Redirects...) {
			if m.From == name {
				name = m.To
			}
		}
		for _, p := range out.Query.Pages {
			if p.Title == name && p.Thumb.Source != "" && !seen[p.Image] {
				seen[p.Image] = true
				list = append(list, pageImage{p.Title, p.Image, p.Thumb.Source})
			}
		}
	}
	return list, nil
}

// pageLogo mengambil logo dari halaman lembaga itu, asalkan nama berkasnya memang logo dan bukan foto gedung.
func pageLogo(ctx context.Context, base string, names []string) (string, error) {
	list, err := pageImages(ctx, base, names)
	for _, p := range list {
		if reLogoFile.MatchString(p.file) {
			return p.link, nil
		}
	}
	return "", err
}

// dataLogo mengambil logo yang tercatat di Wikidata, yang juga mengenal singkatan seperti UNY.
func dataLogo(ctx context.Context, names []string) (string, error) {
	tried := map[string]bool{}
	for _, name := range names {
		if low := strings.ToLower(name); tried[low] || len(tried) == 3 {
			continue
		} else {
			tried[low] = true
		}
		data, err := askWiki(ctx, "Wikidata", wikidataBase+"?action=wbsearchentities&format=json&language=id&uselang=id&type=item&limit=3&search="+url.QueryEscape(name), commonsHeaders)
		if err != nil {
			return "", err
		}
		var hits struct {
			Search []struct {
				ID    string `json:"id"`
				Match struct {
					Text string `json:"text"`
				} `json:"match"`
			} `json:"search"`
		}
		if err := json.Unmarshal(data, &hits); err != nil {
			return "", err
		}
		for _, h := range hits.Search {
			if !strings.EqualFold(h.Match.Text, name) {
				continue
			}
			file, err := entityLogo(ctx, h.ID)
			if err != nil {
				return "", err
			}
			if file == "" {
				continue
			}
			if link, err := commonsLink(ctx, file); link != "" || err != nil {
				return link, err
			}
		}
	}
	return "", nil
}

// entityLogo membaca nama berkas logo satu lembaga, lalu segel dan lambangnya bila logonya tidak tercatat.
func entityLogo(ctx context.Context, id string) (string, error) {
	data, err := askWiki(ctx, "Wikidata", wikidataBase+"?action=wbgetclaims&format=json&entity="+url.QueryEscape(id), commonsHeaders)
	if err != nil {
		return "", err
	}
	var out struct {
		Claims map[string][]struct {
			Rank string `json:"rank"`
			Snak struct {
				Value struct {
					Value json.RawMessage `json:"value"`
				} `json:"datavalue"`
			} `json:"mainsnak"`
			Qualifiers map[string]json.RawMessage `json:"qualifiers"`
		} `json:"claims"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", err
	}
	for _, property := range []string{"P154", "P158", "P94"} {
		best := ""
		for _, c := range out.Claims[property] {
			var file string
			_, ended := c.Qualifiers["P582"] // logo lama yang sudah diganti
			if json.Unmarshal(c.Snak.Value.Value, &file) != nil || file == "" || ended || c.Rank == "deprecated" {
				continue
			}
			if c.Rank == "preferred" {
				return file, nil
			}
			if best == "" {
				best = file
			}
		}
		if best != "" {
			return best, nil
		}
	}
	return "", nil
}

func commonsLink(ctx context.Context, file string) (string, error) {
	data, err := askWiki(ctx, "Wikimedia Commons", commonsBase+"?action=query&format=json&prop=imageinfo&iiprop=url&iiurlwidth=960&titles="+url.QueryEscape("File:"+file), commonsHeaders)
	if err != nil {
		return "", err
	}
	var out struct {
		Query struct {
			Pages map[string]struct {
				Info []struct {
					Thumb string `json:"thumburl"`
				} `json:"imageinfo"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", err
	}
	for _, p := range out.Query.Pages {
		if len(p.Info) > 0 {
			return p.Info[0].Thumb, nil
		}
	}
	return "", nil
}

func fetchLogo(ctx context.Context, names []string) ([]byte, error) {
	var last error
	for _, look := range []func() (string, error){
		func() (string, error) { return pageLogo(ctx, wikiBase, names) },
		func() (string, error) { return dataLogo(ctx, names) },
		func() (string, error) { return pageLogo(ctx, wikiEnBase, names) },
	} {
		link, err := look()
		if err == nil && link != "" {
			var data []byte
			if data, err = doRequest(ctx, "Wikimedia", "GET", link, commonsHeaders, nil); err == nil {
				if _, err = shrink(data, pictureMax); err == nil {
					return data, nil
				}
			}
		}
		if err != nil {
			last = err
		}
	}
	return nil, last
}

func (b *bot) logoPath(name string) string {
	h := sha256.Sum256([]byte(strings.ToLower(name)))
	return filepath.Join(b.dir, "logo", hex.EncodeToString(h[:10])+".jpg")
}

// findLogo mengambil logo dari simpanan HP atau internet. Kalau tidak ada di halaman lembaganya, dicari seperti gambar biasa.
func (b *bot) findLogo(ctx context.Context, words, caption string) ([]byte, error) {
	names := logoNames(words, caption)
	for _, n := range names {
		if data, err := os.ReadFile(b.logoPath(n)); err == nil && len(data) > 0 {
			return data, nil
		}
	}
	if len(names) > 0 {
		data, err := fetchLogo(ctx, names)
		if err != nil {
			logs.add("Logo " + names[0] + " bermasalah, " + err.Error())
		}
		if data != nil {
			if p, err := shrink(data, pictureMax); err == nil {
				_ = os.MkdirAll(filepath.Join(b.dir, "logo"), 0o700)
				for _, n := range names {
					_ = os.WriteFile(b.logoPath(n), p.data, 0o600)
				}
			}
			return data, nil
		}
	}
	data, _, err := findPicture(ctx, words, caption)
	return data, err
}
