package service

import (
	"archive/zip"
	"backend-go/internal/domain"
	"bytes"
	"errors"
	"strings"
	"testing"
)

var testLimits = domain.UploadLimits{
	MaxFileBytes: 1 << 20,
	MaxXMLBytes:  1 << 20,
	MaxZipFiles:  10,
}

func buildZip(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range parts {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func minimalDocx(t *testing.T) []byte {
	return buildZip(t, map[string]string{
		"[Content_Types].xml": "<Types/>",
		"word/document.xml":   "<w:document/>",
	})
}

func TestValidateUpload(t *testing.T) {
	docx := minimalDocx(t)
	manyParts := map[string]string{"[Content_Types].xml": "x", "word/document.xml": "x"}
	for i := 0; i < 10; i++ {
		manyParts["word/media/"+string(rune('a'+i))+".png"] = "x"
	}
	bigXML := buildZip(t, map[string]string{
		"[Content_Types].xml": "x",
		"word/document.xml":   strings.Repeat("a", int(testLimits.MaxXMLBytes)+1),
	})
	mixedCaseParts := buildZip(t, map[string]string{
		"[content_types].xml": "<Types/>",
		"Word/Document.xml":   "<w:document/>",
	})

	tests := []struct {
		name     string
		fileName string
		data     []byte
		wantErr  error
		wantName string
	}{
		{"ok", "Отчёт.DOCX", docx, nil, "Отчёт.DOCX"},
		{"case insensitive parts", "work.docx", mixedCaseParts, nil, "work.docx"},
		{"strips client path", `C:\Users\student\work.docx`, docx, nil, "work.docx"},
		{"wrong extension", "work.pdf", docx, domain.ErrInvalidFileFormat, ""},
		{"empty name", "  ", docx, domain.ErrValidation, ""},
		{"not a zip", "work.docx", []byte("plain text"), domain.ErrInvalidDocx, ""},
		{"zip without document", "work.docx", buildZip(t, map[string]string{"a.xml": "x"}), domain.ErrInvalidDocx, ""},
		{"too many parts", "work.docx", buildZip(t, manyParts), domain.ErrInvalidDocx, ""},
		{"zip bomb by xml size", "work.docx", bigXML, domain.ErrInvalidDocx, ""},
		{"too large", "work.docx", make([]byte, testLimits.MaxFileBytes+1), domain.ErrPayloadTooLarge, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, err := validateUpload(tt.fileName, tt.data, testLimits)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if name != tt.wantName {
				t.Fatalf("name = %q, want %q", name, tt.wantName)
			}
		})
	}
}
