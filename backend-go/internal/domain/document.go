package domain

import "context"

// GostChecker проверяет оформление .docx по профилю ГОСТ (правила — profile.YAMLRules).
// Реализуется модулями internal/docx и internal/gost. Ошибки разбора файла
// реализация должна возвращать как ErrInvalidDocx.
type GostChecker interface {
	Check(ctx context.Context, profile GostProfile, data []byte) (GostReport, error)
}

// TextExtractor извлекает текст из .docx для ИИ-анализа черновиков.
// Ошибки разбора файла реализация должна возвращать как ErrInvalidDocx.
type TextExtractor interface {
	ExtractText(ctx context.Context, data []byte) (string, error)
}

// UploadLimits — ограничения на загружаемый .docx (защита от zip-бомб и перегрузки).
type UploadLimits struct {
	MaxFileBytes int64 // размер самого файла
	MaxXMLBytes  int64 // суммарный распакованный размер XML-частей
	MaxZipFiles  int   // количество записей в архиве
}
