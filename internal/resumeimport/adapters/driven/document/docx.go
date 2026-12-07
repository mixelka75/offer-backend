package document

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	docxDocument = "word/document.xml"
	docxAppProps = "docProps/app.xml"
	// maxDocxUnpacked защищает от ZIP-бомб.
	maxDocxUnpacked = 20 * 1024 * 1024
)

func (e *extractor) extractDOCX(ctx context.Context, content []byte) (text string, err error) {
	document, pages, err := e.readDOCX(content)
	if err != nil {
		return "", err
	}

	if pages > e.cfg.Limits.MaxPages || len(document) == 0 {
		return "", invalid(fmt.Sprintf("Нужен DOCX не более %d страниц", e.cfg.Limits.MaxPages))
	}

	text, pageBreaks, err := docxText(document)
	if err != nil {
		return "", err
	}

	if pageBreaks >= e.cfg.Limits.MaxPages {
		return "", invalid(fmt.Sprintf("Документ превышает %d страниц", e.cfg.Limits.MaxPages))
	}

	// Метаданные о страницах могут устареть: настоящее число страниц даёт только рендер.
	if err = e.checkRenderedPages(ctx, content); err != nil {
		return "", err
	}

	return text, nil
}

// readDOCX достаёт word/document.xml и число страниц из docProps/app.xml.
func (e *extractor) readDOCX(content []byte) (document []byte, pages int, err error) {
	z, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, 0, invalid("Не удалось прочитать DOCX")
	}

	pages = 1

	var total uint64

	for _, f := range z.File {
		total += f.UncompressedSize64
		if total > maxDocxUnpacked {
			return nil, 0, invalid("DOCX содержит слишком много данных")
		}

		if f.Name != docxDocument && f.Name != docxAppProps {
			continue
		}

		data, err := e.readZipEntry(f)
		if err != nil {
			return nil, 0, err
		}

		if f.Name == docxDocument {
			document = data

			continue
		}

		var meta struct {
			Pages int `xml:"Pages"`
		}

		if xml.Unmarshal(data, &meta) == nil && meta.Pages > pages {
			pages = meta.Pages
		}
	}

	return document, pages, nil
}

func (e *extractor) readZipEntry(f *zip.File) ([]byte, error) {
	rd, err := f.Open()
	if err != nil {
		return nil, invalid("Не удалось прочитать DOCX")
	}
	defer func() { _ = rd.Close() }()

	data, err := io.ReadAll(io.LimitReader(rd, e.cfg.Limits.MaxFileBytes+1))
	if err != nil || int64(len(data)) > e.cfg.Limits.MaxFileBytes {
		return nil, invalid("DOCX слишком большой")
	}

	return data, nil
}

// docxText собирает текст из <w:t>, переводит <w:tab>, <w:br> и абзацы в пробельные символы
// и считает явные разрывы страниц.
func docxText(document []byte) (text string, pageBreaks int, err error) {
	dec := xml.NewDecoder(bytes.NewReader(document))

	var out strings.Builder

	inText := false

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return "", 0, invalid("Повреждённый XML в DOCX")
		}

		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab":
				out.WriteString("\t")
			case "br":
				out.WriteString("\n")

				if isPageBreak(t) {
					pageBreaks++
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				out.WriteString("\n")
			}
		case xml.CharData:
			if inText {
				out.Write(t)
			}
		}
	}

	return out.String(), pageBreaks, nil
}

func isPageBreak(br xml.StartElement) bool {
	for _, a := range br.Attr {
		if a.Name.Local == "type" && a.Value == "page" {
			return true
		}
	}

	return false
}

// checkRenderedPages конвертирует DOCX в PDF через LibreOffice и считает страницы.
func (e *extractor) checkRenderedPages(ctx context.Context, content []byte) (err error) {
	dir, err := os.MkdirTemp("", "offer-docx-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	path := filepath.Join(dir, "resume.docx")
	if err = os.WriteFile(path, content, 0o600); err != nil {
		return err
	}

	// Отдельный профиль LibreOffice на каждый вызов: параллельные запуски не мешают друг другу.
	convert := exec.CommandContext(ctx, e.cfg.LibreOfficeBin,
		"-env:UserInstallation=file://"+dir+"/profile",
		"--headless", "--convert-to", "pdf", "--outdir", dir, path)
	if err = convert.Run(); err != nil {
		return invalid("Не удалось проверить страницы DOCX. Попробуйте сохранить резюме в PDF или TXT.")
	}

	pages, err := countPages(ctx, filepath.Join(dir, "resume.pdf"))
	if err != nil {
		return invalid("Не удалось определить страницы DOCX")
	}

	if pages > e.cfg.Limits.MaxPages {
		return e.errPages("DOCX")
	}

	return nil
}
