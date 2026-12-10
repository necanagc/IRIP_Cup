package service

import (
	"archive/zip"
	"backend-go/internal/domain"
	"bytes"
	"fmt"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxFileNameLen = 255

// docxRequiredParts — части, без которых .docx не является документом Word.
var docxRequiredParts = []string{"[Content_Types].xml", "word/document.xml"}

// validateUpload — граничная проверка загружаемого файла до передачи в модули docx/gost:
// расширение, размер, корректность zip-контейнера и лимиты против zip-бомб
// (по заявленным в архиве размерам). Возвращает очищенное имя файла.
func validateUpload(fileName string, data []byte, limits domain.UploadLimits) (string, error) {
	name, err := cleanFileName(fileName)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(path.Ext(name), ".docx") {
		return "", domain.ErrInvalidFileFormat
	}
	if int64(len(data)) > limits.MaxFileBytes {
		return "", domain.ErrPayloadTooLarge
	}

	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", domain.ErrInvalidDocx
	}
	if len(archive.File) > limits.MaxZipFiles {
		return "", fmt.Errorf("%w: слишком много частей в архиве", domain.ErrInvalidDocx)
	}

	present := make(map[string]bool, len(archive.File))
	var xmlBytes uint64
	for _, f := range archive.File {
		present[f.Name] = true
		if ext := strings.ToLower(path.Ext(f.Name)); ext == ".xml" || ext == ".rels" {
			xmlBytes += f.UncompressedSize64
		}
	}
	if xmlBytes > uint64(limits.MaxXMLBytes) {
		return "", fmt.Errorf("%w: превышен допустимый объём XML", domain.ErrInvalidDocx)
	}
	for _, part := range docxRequiredParts {
		if !present[part] {
			return "", domain.ErrInvalidDocx
		}
	}
	return name, nil
}

// cleanFileName оставляет только базовое имя (без пути клиента) и отбрасывает управляющие символы.
func cleanFileName(raw string) (string, error) {
	name := raw
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name))

	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxFileNameLen {
		return "", fmt.Errorf("%w: некорректное имя файла", domain.ErrValidation)
	}
	return name, nil
}
