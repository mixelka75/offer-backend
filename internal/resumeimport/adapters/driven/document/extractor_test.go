package document

import (
	"bytes"
	"context"
	"testing"
	"time"

	"offer-backend/internal/resumeimport/core/domain"
)

const testMaxFile = 5 * 1024 * 1024

func TestImportLimitsAndCyrillic(t *testing.T) {
	t.Parallel()

	e := &extractor{cfg: Config{Limits: domain.Limits{
		MaxFileBytes: testMaxFile, MaxPages: 20, MaxTextBytes: 100_000, Timeout: time.Minute,
	}}}

	cases := []struct {
		name string
		file string
		body []byte
		ok   bool
	}{
		{"cyrillic txt", "r.txt", []byte("Мой опыт"), true},
		{"too large", "r.txt", bytes.Repeat([]byte("a"), testMaxFile+1), false},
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
