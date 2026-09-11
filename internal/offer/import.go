package offer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func Extract(ctx context.Context, name string, b []byte) (string, error) {
	if len(b) == 0 || len(b) > 5*1024*1024 {
		return "", apiError(400, "Файл должен быть не больше 5 МБ")
	}
	var text string
	switch strings.ToLower(filepath.Ext(name)) {
	case ".txt":
		if !utf8.Valid(b) {
			return "", apiError(400, "Текстовый файл должен быть в UTF-8")
		}
		text = string(b)
	case ".docx":
		z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if e != nil {
			return "", apiError(400, "Не удалось прочитать DOCX")
		}
		var total uint64
		var document []byte
		pages := 1
		for _, f := range z.File {
			total += f.UncompressedSize64
			if total > 20*1024*1024 {
				return "", apiError(400, "DOCX содержит слишком много данных")
			}
			if f.Name != "word/document.xml" && f.Name != "docProps/app.xml" {
				continue
			}
			rd, e := f.Open()
			if e != nil {
				return "", e
			}
			data, e := io.ReadAll(io.LimitReader(rd, 5*1024*1024+1))
			rd.Close()
			if e != nil || len(data) > 5*1024*1024 {
				return "", apiError(400, "DOCX слишком большой")
			}
			if f.Name == "word/document.xml" {
				document = data
			} else {
				var meta struct {
					Pages int `xml:"Pages"`
				}
				xml.Unmarshal(data, &meta)
				if meta.Pages > pages {
					pages = meta.Pages
				}
			}
		}
		if pages > 20 || len(document) == 0 {
			return "", apiError(400, "Нужен DOCX не более 20 страниц")
		}
		dec := xml.NewDecoder(bytes.NewReader(document))
		var out strings.Builder
		inText := false
		breaks := 0
		for {
			tok, e := dec.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				return "", apiError(400, "Повреждённый XML в DOCX")
			}
			switch t := tok.(type) {
			case xml.StartElement:
				if t.Name.Local == "t" {
					inText = true
				}
				if t.Name.Local == "tab" {
					out.WriteString("\t")
				}
				if t.Name.Local == "br" {
					out.WriteString("\n")
					for _, a := range t.Attr {
						if a.Name.Local == "type" && a.Value == "page" {
							breaks++
						}
					}
				}
			case xml.EndElement:
				if t.Name.Local == "t" {
					inText = false
				}
				if t.Name.Local == "p" {
					out.WriteString("\n")
				}
			case xml.CharData:
				if inText {
					out.Write(t)
				}
			}
		}
		if breaks >= 20 {
			return "", apiError(400, "Документ превышает 20 страниц")
		}
		text = out.String()
		// DOCX page metadata can be stale. Render locally to enforce the actual page limit.
		dir, e := os.MkdirTemp("", "offer-docx-")
		if e != nil {
			return "", e
		}
		defer os.RemoveAll(dir)
		path := filepath.Join(dir, "resume.docx")
		if e = os.WriteFile(path, b, 0600); e != nil {
			return "", e
		}
		if e = exec.CommandContext(ctx, "libreoffice", "-env:UserInstallation=file://"+dir+"/profile", "--headless", "--convert-to", "pdf", "--outdir", dir, path).Run(); e != nil {
			return "", apiError(400, "Не удалось проверить страницы DOCX. Попробуйте сохранить резюме в PDF или TXT.")
		}
		info, e := exec.CommandContext(ctx, "pdfinfo", filepath.Join(dir, "resume.pdf")).Output()
		if e != nil {
			return "", apiError(400, "Не удалось прочитать структуру DOCX")
		}
		count := regexp.MustCompile(`(?m)^Pages:\s+(\d+)`).FindSubmatch(info)
		if len(count) != 2 {
			return "", apiError(400, "Не удалось определить страницы DOCX")
		}
		renderedPages, _ := strconv.Atoi(string(count[1]))
		if renderedPages > 20 {
			return "", apiError(400, "DOCX должен быть не более 20 страниц")
		}

	case ".pdf":
		dir, e := os.MkdirTemp("", "offer-import-")
		if e != nil {
			return "", e
		}
		defer os.RemoveAll(dir)
		path := filepath.Join(dir, "resume.pdf")
		if e = os.WriteFile(path, b, 0600); e != nil {
			return "", e
		}
		info, e := exec.CommandContext(ctx, "pdfinfo", path).Output()
		if e != nil {
			return "", apiError(400, "Не удалось открыть PDF: проверьте формат и защиту паролем")
		}
		match := regexp.MustCompile(`(?m)^Pages:\s+(\d+)`).FindSubmatch(info)
		if len(match) != 2 {
			return "", apiError(400, "Не удалось определить страницы PDF")
		}
		pages, _ := strconv.Atoi(string(match[1]))
		if pages > 20 {
			return "", apiError(400, "PDF должен быть не более 20 страниц")
		}
		outPath := filepath.Join(dir, "resume.txt")
		if e = exec.CommandContext(ctx, "pdftotext", "-enc", "UTF-8", "-layout", path, outPath).Run(); e != nil {
			return "", apiError(400, "Не удалось извлечь текст PDF")
		}
		f, e := os.Open(outPath)
		if e != nil {
			return "", e
		}
		defer f.Close()
		data, _ := io.ReadAll(io.LimitReader(f, 100001))
		text = string(data)
	default:
		return "", apiError(400, "Поддерживаются PDF, DOCX и TXT")
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", apiError(400, "В документе нет текста. Для скана вставьте текст вручную — распознавание изображений пока недоступно.")
	}
	if len(text) > 100000 {
		return "", apiError(400, "В резюме слишком много текста. Оставьте релевантную часть.")
	}
	return text, nil
}
func (s *Server) importResume(w http.ResponseWriter, r *http.Request, uid string) {
	if !s.DB.AuthLimit(r.Context(), "import:"+uid, 30) {
		fail(w, apiError(429, "Слишком много импортов. Повторите позже."))
		return
	}
	select {
	case s.importSlots <- struct{}{}:
		defer func() { <-s.importSlots }()
	default:
		fail(w, apiError(429, "Импорт занят. Повторите чуть позже."))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 5*1024*1024+64*1024)
	if e := r.ParseMultipartForm(5 * 1024 * 1024); e != nil {
		fail(w, apiError(400, "Не удалось загрузить файл до 5 МБ"))
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, h, e := r.FormFile("file")
	if e != nil {
		fail(w, apiError(400, "Выберите файл"))
		return
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 5*1024*1024+1))
	if e != nil {
		fail(w, e)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	text, e := Extract(ctx, h.Filename, b)
	if e != nil {
		fail(w, e)
		return
	}
	send(w, 200, map[string]any{"text": text, "resume": DraftFromText(strings.TrimSuffix(filepath.Base(h.Filename), filepath.Ext(h.Filename)), text), "needsConfirmation": true})
}

// Preserve all extracted text while recognizing common Russian section headings.
func DraftFromText(title, text string) Resume {
	r := Resume{Title: title}
	section := "experience"
	for _, line := range strings.Split(text, "\n") {
		label := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(line, ":")))
		switch label {
		case "навыки", "ключевые навыки":
			section = "skills"
			continue
		case "о себе", "обо мне":
			section = "summary"
			continue
		case "опыт", "опыт работы", "проекты":
			section = "experience"
			continue
		case "образование", "образование и курсы":
			section = "education"
			continue
		case "контакты", "контактная информация":
			section = "contacts"
			continue
		}
		value := strings.TrimSpace(line)
		if value == "" {
			continue
		}
		switch section {
		case "skills":
			r.Skills += value + "\n"
		case "summary":
			r.Summary += value + "\n"
		case "education":
			r.Education += value + "\n"
		case "contacts":
			r.Contacts += value + "\n"
		default:
			r.Experience += value + "\n"
		}
	}
	r.Skills = strings.TrimSpace(r.Skills)
	r.Summary = strings.TrimSpace(r.Summary)
	r.Experience = strings.TrimSpace(r.Experience)
	r.Education = strings.TrimSpace(r.Education)
	r.Contacts = strings.TrimSpace(r.Contacts)
	return r
}
