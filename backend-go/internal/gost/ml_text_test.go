package gost

import (
	"backend-go/internal/docx"
	"backend-go/internal/domain"
	"context"
	"strings"
	"testing"
)

func TestChecker_ExtractText_FiltersCodeTablesFrontAndBackMatter(t *testing.T) {
	profile, cfg := loadBaseProfileForTest(t)

	body := `
    <!-- Титульный лист -->
    <w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:t>МИНОБРНАУКИ РОССИИ</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:t>КУРСОВАЯ РАБОТА</w:t></w:r></w:p>

    <!-- СОДЕРЖАНИЕ -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/></w:pPr><w:r><w:t>СОДЕРЖАНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>ВВЕДЕНИЕ 3</w:t></w:r></w:p>
    <w:p><w:r><w:t>1 АРХИТЕКТУРА СИСТЕМЫ 4</w:t></w:r></w:p>

    <!-- ВВЕДЕНИЕ -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/></w:pPr><w:r><w:t>ВВЕДЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>В данной работе рассматривается разработка веб-сервиса с использованием PostgreSQL, gRPC и React для автоматизации учебного процесса.</w:t></w:r></w:p>

    <!-- Раздел 1 -->
    <w:p><w:pPr><w:pageBreakBefore/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1 АРХИТЕКТУРА СИСТЕМЫ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Основной текст раздела объясняет взаимодействие модулей и обработку запросов пользователей в реальном времени.</w:t></w:r></w:p>

    <!-- Листинг с подписью и моноширинным шрифтом -->
    <w:p><w:r><w:t>Листинг 1 — Пример обработчика HTTP</w:t></w:r></w:p>
    <w:p><w:r><w:rPr><w:rFonts w:ascii="Courier New" w:hAnsi="Courier New"/></w:rPr><w:t>func handleRequest(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }</w:t></w:r></w:p>

    <!-- Код без подписи и без моноширинного шрифта -->
    <w:p><w:r><w:t>import json; def predict(x): return {"score": float(x)}</w:t></w:r></w:p>
    <w:p><w:r><w:t>SELECT id, name FROM submissions WHERE status = 'done' ORDER BY created_at DESC;</w:t></w:r></w:p>

    <!-- Таблица данных -->
    <w:p><w:r><w:t>Таблица 1 — Сравнение СУБД</w:t></w:r></w:p>
    <w:tbl>
      <w:tr>
        <w:tc><w:p><w:r><w:t>СУБД</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>Скорость</w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:p><w:r><w:t>PostgreSQL</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>Высокая</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>

    <!-- Список литературы -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/></w:pPr><w:r><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t></w:r></w:p>
    <w:p><w:r><w:t>1. Иванов И. И. Проектирование систем. — М.: Наука, 2024. — 320 с.</w:t></w:r></w:p>

    <!-- Приложение -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/></w:pPr><w:r><w:t>ПРИЛОЖЕНИЕ А Исходный код</w:t></w:r></w:p>
    <w:p><w:r><w:t>Дополнительный текст внутри приложения не должен попадать в анализ.</w:t></w:r></w:p>
`

	data := makeSyntheticDocx(t, body, nil)
	checker := NewChecker(docx.NewParser(domain.UploadLimits{}), WithPreloadedProfiles(map[string]*ProfileConfig{
		profile.Code: cfg,
	}))

	extracted, err := checker.ExtractText(context.Background(), data)
	if err != nil {
		t.Fatalf("ExtractText failed: %v", err)
	}

	mustInclude := []string{
		"В данной работе рассматривается разработка веб-сервиса с использованием PostgreSQL, gRPC и React",
		"Основной текст раздела объясняет взаимодействие модулей",
	}
	for _, want := range mustInclude {
		if !strings.Contains(extracted, want) {
			t.Errorf("expected ML text to contain %q, got:\n%s", want, extracted)
		}
	}

	mustExclude := []string{
		"МИНОБРНАУКИ РОССИИ",
		"ВВЕДЕНИЕ 3",
		"Листинг 1",
		"handleRequest",
		"import json",
		"SELECT id, name FROM submissions",
		"Таблица 1",
		"Сравнение СУБД",
		"Иванов И. И.",
		"Дополнительный текст внутри приложения",
	}
	for _, bad := range mustExclude {
		if strings.Contains(extracted, bad) {
			t.Errorf("expected ML text to exclude %q, got:\n%s", bad, extracted)
		}
	}
}

func TestChecker_ExtractText_PlainNonGostDocumentPreservesProse(t *testing.T) {
	profile, cfg := loadBaseProfileForTest(t)

	body := `
    <w:p><w:r><w:t>Первый абзац обычного эссе без титульного листа и заголовков по ГОСТ, в котором подробно раскрывается идея исследования.</w:t></w:r></w:p>
    <w:p><w:r><w:t>Второй абзац продолжает рассуждение о методах анализа текстов и статистических особенностях академического стиля.</w:t></w:r></w:p>
`
	data := makeSyntheticDocx(t, body, nil)
	checker := NewChecker(docx.NewParser(domain.UploadLimits{}), WithPreloadedProfiles(map[string]*ProfileConfig{
		profile.Code: cfg,
	}))

	extracted, err := checker.ExtractText(context.Background(), data)
	if err != nil {
		t.Fatalf("ExtractText failed: %v", err)
	}
	if !strings.Contains(extracted, "Первый абзац обычного эссе") || !strings.Contains(extracted, "Второй абзац продолжает") {
		t.Fatalf("plain document prose was unexpectedly dropped: %q", extracted)
	}
}
