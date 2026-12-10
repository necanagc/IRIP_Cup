package http

import (
	"backend-go/internal/domain"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
)

const (
	fileFieldName    = "file"
	maxFormParts     = 8
	maxTextFieldSize = 256
)

// uploadForm — разобранная multipart-форма с одним файлом.
type uploadForm struct {
	fileName string
	data     []byte
	fields   map[string]string
}

// readUploadForm читает поле file (не больше maxFileBytes) и перечисленные текстовые поля.
// Остальные части пропускаются; число частей ограничено.
func readUploadForm(body *multipart.Reader, maxFileBytes int64, textFields ...string) (uploadForm, error) {
	form := uploadForm{fields: make(map[string]string, len(textFields))}
	allowed := make(map[string]bool, len(textFields))
	for _, name := range textFields {
		allowed[name] = true
	}

	hasFile := false
	for i := 0; ; i++ {
		part, err := body.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || i >= maxFormParts {
			return uploadForm{}, fmt.Errorf("%w: некорректная multipart-форма", domain.ErrBadRequest)
		}

		name := part.FormName()
		switch {
		case name == fileFieldName && !hasFile:
			form.fileName = part.FileName()
			form.data, err = readLimited(part, maxFileBytes)
			if err != nil {
				return uploadForm{}, err
			}
			hasFile = true
		case allowed[name]:
			value, err := readLimited(part, maxTextFieldSize)
			if err != nil {
				return uploadForm{}, fmt.Errorf("%w: слишком длинное поле %s", domain.ErrValidation, name)
			}
			form.fields[name] = string(value)
		}
		_ = part.Close()
	}

	if !hasFile {
		return uploadForm{}, fmt.Errorf("%w: поле file обязательно", domain.ErrValidation)
	}
	return form, nil
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: не удалось прочитать файл", domain.ErrBadRequest)
	}
	if int64(len(data)) > limit {
		return nil, domain.ErrPayloadTooLarge
	}
	return data, nil
}
