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

var docxRequiredParts = []string{"[Content_Types].xml", "word/document.xml"}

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
	maxXML := uint64(limits.MaxXMLBytes)
	for _, f := range archive.File {
		zipName := normalizeUploadZipPath(f.Name)
		present[strings.ToLower(zipName)] = true
		if ext := strings.ToLower(path.Ext(zipName)); ext == ".xml" || ext == ".rels" {
			if f.UncompressedSize64 > maxXML || xmlBytes > maxXML-f.UncompressedSize64 {
				return "", fmt.Errorf("%w: превышен допустимый объём XML", domain.ErrInvalidDocx)
			}
			xmlBytes += f.UncompressedSize64
		}
	}
	for _, part := range docxRequiredParts {
		if !present[strings.ToLower(part)] {
			return "", domain.ErrInvalidDocx
		}
	}
	return name, nil
}

func normalizeUploadZipPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimPrefix(p, "/")
	return path.Clean(p)
}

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
