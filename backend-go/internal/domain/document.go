package domain

import "context"

// Ошибки разбора .docx возвращаются как ErrInvalidDocx.
type GostChecker interface {
	Check(ctx context.Context, profile GostProfile, data []byte) (GostReport, error)
}

// Ошибки разбора .docx возвращаются как ErrInvalidDocx.
type TextExtractor interface {
	ExtractText(ctx context.Context, data []byte) (string, error)
}

type UploadLimits struct {
	MaxFileBytes int64
	MaxXMLBytes  int64
	MaxZipFiles  int
}
