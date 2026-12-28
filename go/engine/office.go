package engine

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Membaca teks Word, Excel, dan PowerPoint modern, yang sebenarnya berkas zip berisi XML.

const (
	officeEntry = 8 << 20
	officeText  = 100000
)

var errOffice = userError("Berkasnya tidak bisa dibaca. Coba simpan ulang atau jadikan PDF.")

func officeKind(name, mime string) string {
	switch ext := strings.ToLower(path.Ext(name)); {
	case ext == ".docx" || strings.Contains(mime, "wordprocessingml"):
		return "docx"
	case ext == ".xlsx" || strings.Contains(mime, "spreadsheetml"):
		return "xlsx"
	case ext == ".pptx" || strings.Contains(mime, "presentationml"):
		return "pptx"
	case ext == ".doc" || ext == ".xls" || ext == ".ppt":
		return "lama"
	}
	return ""
}

var textExts = map[string]bool{".txt": true, ".csv": true, ".md": true, ".json": true, ".py": true, ".ino": true,
	".c": true, ".cpp": true, ".h": true, ".java": true, ".go": true, ".js": true, ".html": true, ".css": true, ".r": true, ".log": true}

func zipEntry(f *zip.File) []byte {
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	data, _ := io.ReadAll(io.LimitReader(rc, officeEntry))
	return data
}

// xmlText mengambil isi elemen t, dengan pemisah untuk paragraf, sel tabel, dan tab.
func xmlText(data []byte, out *strings.Builder) {
	d := xml.NewDecoder(bytes.NewReader(data))
	inText := false
	for out.Len() < 4*officeText {
		tok, err := d.Token()
		if err != nil {
			return
		}
		switch v := tok.(type) {
		case xml.StartElement:
			switch v.Name.Local {
			case "t":
				inText = true
			case "tab":
				out.WriteByte('\t')
			case "br":
				out.WriteByte('\n')
			}
		case xml.EndElement:
			switch v.Name.Local {
			case "t":
				inText = false
			case "p":
				out.WriteByte('\n')
			case "tc":
				out.WriteString("| ")
			}
		case xml.CharData:
			if inText {
				out.Write(v)
			}
		}
	}
}

func numberIn(name string) int {
	n, _ := strconv.Atoi(reDigits.FindString(path.Base(name)))
	return n
}

func officeContent(kind string, data []byte) (string, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", errOffice
	}
	files := map[string]*zip.File{}
	var parts []string
	for _, f := range z.File {
		files[f.Name] = f
		if (kind == "pptx" && strings.HasPrefix(f.Name, "ppt/slides/slide") || kind == "xlsx" && strings.HasPrefix(f.Name, "xl/worksheets/sheet")) &&
			strings.HasSuffix(f.Name, ".xml") {
			parts = append(parts, f.Name)
		}
	}
	sort.Slice(parts, func(i, j int) bool { return numberIn(parts[i]) < numberIn(parts[j]) })
	var out strings.Builder
	switch kind {
	case "docx":
		if f := files["word/document.xml"]; f != nil {
			xmlText(zipEntry(f), &out)
		}
	case "pptx":
		for i, name := range parts {
			if out.Len() >= officeText || i >= 200 {
				break
			}
			out.WriteString("\nSlide " + strconv.Itoa(i+1) + "\n")
			xmlText(zipEntry(files[name]), &out)
		}
	case "xlsx":
		var shared []string
		if f := files["xl/sharedStrings.xml"]; f != nil {
			var sst struct {
				Items []struct {
					T    string   `xml:"t"`
					Runs []string `xml:"r>t"`
				} `xml:"si"`
			}
			_ = xml.Unmarshal(zipEntry(f), &sst)
			for _, it := range sst.Items {
				shared = append(shared, it.T+strings.Join(it.Runs, ""))
			}
		}
		for i, name := range parts {
			if out.Len() >= officeText || i >= 30 {
				break
			}
			out.WriteString("\nLembar " + strconv.Itoa(i+1) + "\n")
			sheetText(zipEntry(files[name]), shared, &out)
		}
	}
	text := strings.TrimSpace(out.String())
	if text == "" {
		return "", userError("Tidak ada teks yang bisa dibaca di berkas itu.")
	}
	return clip(text, officeText), nil
}

func sheetText(data []byte, shared []string, out *strings.Builder) {
	d := xml.NewDecoder(bytes.NewReader(data))
	for out.Len() < officeText {
		tok, err := d.Token()
		if err != nil {
			return
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "row" {
			continue
		}
		var row struct {
			Cells []struct {
				Ref    string `xml:"r,attr"`
				Type   string `xml:"t,attr"`
				Value  string `xml:"v"`
				Inline string `xml:"is>t"`
			} `xml:"c"`
		}
		if d.DecodeElement(&row, &start) != nil {
			return
		}
		var cells []string
		for _, c := range row.Cells {
			// Kolom kosong diisi supaya isi tetap sejajar.
			col := 0
			for _, ch := range c.Ref {
				if ch < 'A' || ch > 'Z' || col > 100 {
					break
				}
				col = col*26 + int(ch-'A') + 1
			}
			for col > 0 && col <= 100 && len(cells) < col-1 {
				cells = append(cells, "")
			}
			v := c.Value
			switch c.Type {
			case "s":
				if n, err := strconv.Atoi(v); err == nil && n >= 0 && n < len(shared) {
					v = shared[n]
				}
			case "inlineStr":
				v = c.Inline
			}
			cells = append(cells, v)
		}
		if line := strings.Join(cells, " | "); strings.Trim(line, " |") != "" {
			out.WriteString(line + "\n")
		}
	}
}
