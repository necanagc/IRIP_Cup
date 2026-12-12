package docx

import (
	"archive/zip"
	"backend-go/internal/domain"
	"bytes"
	"context"
	"fmt"
	"io"
	"path"
	"strings"
)

const (
	defaultMaxFileBytes = 25 << 20 // 25 MB
	defaultMaxXMLBytes  = 50 << 20 // 50 MB
	defaultMaxZipFiles  = 1000
)

type docxArchive struct {
	files      map[string]*zip.File
	filesLower map[string]*zip.File
	remaining  int64
}

func normalizeLimits(l domain.UploadLimits) domain.UploadLimits {
	if l.MaxFileBytes <= 0 {
		l.MaxFileBytes = defaultMaxFileBytes
	}
	if l.MaxXMLBytes <= 0 {
		l.MaxXMLBytes = defaultMaxXMLBytes
	}
	if l.MaxZipFiles <= 0 {
		l.MaxZipFiles = defaultMaxZipFiles
	}
	return l
}

func openArchive(ctx context.Context, data []byte, limits domain.UploadLimits) (*docxArchive, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	limits = normalizeLimits(limits)

	if len(data) == 0 {
		return nil, fmt.Errorf("%w: пустой файл", domain.ErrInvalidDocx)
	}
	if int64(len(data)) > limits.MaxFileBytes {
		return nil, domain.ErrPayloadTooLarge
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: не удалось открыть zip-архив", domain.ErrInvalidDocx)
	}
	if len(zr.File) > limits.MaxZipFiles {
		return nil, fmt.Errorf("%w: слишком много частей в архиве", domain.ErrInvalidDocx)
	}

	files := make(map[string]*zip.File, len(zr.File))
	filesLower := make(map[string]*zip.File, len(zr.File))
	var declaredXML uint64
	maxXML := uint64(limits.MaxXMLBytes)
	for _, f := range zr.File {
		name := normalizeZipPath(f.Name)
		files[name] = f
		low := strings.ToLower(name)
		if _, exists := filesLower[low]; !exists {
			filesLower[low] = f
		}
		if ext := strings.ToLower(path.Ext(name)); ext == ".xml" || ext == ".rels" {
			if f.UncompressedSize64 > maxXML || declaredXML > maxXML-f.UncompressedSize64 {
				return nil, fmt.Errorf("%w: превышен допустимый объём XML", domain.ErrInvalidDocx)
			}
			declaredXML += f.UncompressedSize64
		}
	}
	arch := &docxArchive{
		files:      files,
		filesLower: filesLower,
		remaining:  limits.MaxXMLBytes,
	}
	if !arch.has("[Content_Types].xml") {
		return nil, fmt.Errorf("%w: отсутствует [Content_Types].xml", domain.ErrInvalidDocx)
	}
	if !arch.has("word/document.xml") {
		return nil, fmt.Errorf("%w: отсутствует word/document.xml", domain.ErrInvalidDocx)
	}

	return arch, nil
}

func (a *docxArchive) lookup(name string) (*zip.File, bool) {
	norm := normalizeZipPath(name)
	if f, ok := a.files[norm]; ok {
		return f, true
	}
	f, ok := a.filesLower[strings.ToLower(norm)]
	return f, ok
}

func (a *docxArchive) has(name string) bool {
	_, ok := a.lookup(name)
	return ok
}

// readPart reads a single archive entry while enforcing the remaining total XML budget.
// This protects against zip bombs with forged UncompressedSize64 headers.
func (a *docxArchive) readPart(ctx context.Context, name string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, ok := a.lookup(name)
	if !ok {
		return nil, nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: не удалось прочитать %s", domain.ErrInvalidDocx, name)
	}
	defer rc.Close()

	// Read up to remaining+1 bytes to detect overflow reliably.
	lr := io.LimitReader(rc, a.remaining+1)
	buf, err := io.ReadAll(lr)
	if err != nil {
		return nil, fmt.Errorf("%w: ошибка чтения %s", domain.ErrInvalidDocx, name)
	}
	if int64(len(buf)) > a.remaining {
		return nil, fmt.Errorf("%w: превышен допустимый объём XML", domain.ErrInvalidDocx)
	}
	a.remaining -= int64(len(buf))
	return buf, nil
}

func normalizeZipPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimPrefix(p, "/")
	return path.Clean(p)
}
