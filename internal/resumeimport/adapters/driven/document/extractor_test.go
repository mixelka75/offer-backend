package document

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"offer-backend/internal/resumeimport/core/domain"
)

const testMaxFile = 5 * 1024 * 1024

func newTestExtractor() *extractor {
	bin := os.Getenv("LIBREOFFICE_BIN")
	if bin == "" {
		bin = "libreoffice"
	}

	return &extractor{cfg: Config{
		Limits:         domain.Limits{MaxFileBytes: testMaxFile, MaxPages: 20, MaxTextBytes: 100_000, Timeout: time.Minute},
		LibreOfficeBin: bin,
	}}
}

// skipWithoutTool пропускает тест локально, но в CI (CI=true) отсутствие инструмента — ошибка:
// иначе проверка DOCX тихо перестала бы выполняться.
func skipWithoutTool(t *testing.T, format string, args ...any) {
	t.Helper()

	if os.Getenv("CI") != "" {
		t.Fatalf(format, args...)
	}

	t.Skipf(format, args...)
}

func docx(text string, pages int) []byte {
	var b bytes.Buffer

	z := zip.NewWriter(&b)
	write := func(name, content string) {
		f, _ := z.Create(name)
		_, _ = fmt.Fprint(f, content)
	}

	write("[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`+
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`+
		`<Default Extension="xml" ContentType="application/xml"/>`+
		`<Override PartName="/word/document.xml" `+
		`ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`)
	write("_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
		`<Relationship Id="rId1" `+
		`Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" `+
		`Target="word/document.xml"/></Relationships>`)
	write("word/document.xml", `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">`+
		`<w:body><w:p><w:r><w:t>`+text+`</w:t></w:r></w:p></w:body></w:document>`)
	write("docProps/app.xml", fmt.Sprintf("<Properties><Pages>%d</Pages></Properties>", pages))
	_ = z.Close()

	return b.Bytes()
}

func TestImportLimitsAndCyrillic(t *testing.T) {
	t.Parallel()

	e := newTestExtractor()

	cases := []struct {
		name string
		file string
		body []byte
		ok   bool
	}{
		{"cyrillic txt", "r.txt", []byte("Мой опыт"), true},
		{"too many pages in metadata", "r.docx", docx("Много страниц", 21), false},
		{"too large", "r.txt", bytes.Repeat([]byte("a"), testMaxFile+1), false},
		{"broken pdf", "r.pdf", []byte("broken"), false},
		{"empty", "r.txt", []byte{}, false},
		{"not utf-8", "r.txt", []byte{0xff, 0xfe}, false},
		{"unsupported", "r.exe", []byte("hello"), false},
	}

	for _, tc := range cases {
		if _, err := e.Extract(context.Background(), tc.file, tc.body); (err == nil) != tc.ok {
			t.Errorf("%s: err = %v", tc.name, err)
		}
	}
}

// TestDOCXRendered требует LibreOffice и Poppler (в Docker-образе они есть).
// На macOS: LIBREOFFICE_BIN=/Applications/LibreOffice.app/Contents/MacOS/soffice и brew install poppler.
func TestDOCXRendered(t *testing.T) {
	t.Parallel()

	e := newTestExtractor()
	if _, err := exec.LookPath(e.cfg.LibreOfficeBin); err != nil {
		skipWithoutTool(t, "LibreOffice not found (%s)", e.cfg.LibreOfficeBin)
	}

	if _, err := exec.LookPath("pdfinfo"); err != nil {
		skipWithoutTool(t, "pdfinfo not found")
	}

	text, err := e.Extract(context.Background(), "r.docx", docx("Я помогал покупателям", 2))
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains([]byte(text), []byte("Я помогал покупателям")) {
		t.Fatalf("unexpected text %q", text)
	}
}
