package document

import "unicode/utf8"

func extractTXT(content []byte) (string, error) {
	if !utf8.Valid(content) {
		return "", invalid("Текстовый файл должен быть в UTF-8")
	}

	return string(content), nil
}
