package gost

import (
	"archive/zip"
	"backend-go/internal/docx"
	"backend-go/internal/domain"
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func loadBaseProfileForTest(t *testing.T) (domain.GostProfile, *ProfileConfig) {
	t.Helper()
	dir := filepath.Join("..", "..", "configs", "gost_profiles")
	profiles, parsed, err := LoadProfilesFromDir(dir)
	if err != nil {
		t.Fatalf("LoadProfilesFromDir(%q) failed: %v", dir, err)
	}
	for _, p := range profiles {
		if p.Code == domain.DefaultGostProfileCode {
			return p, parsed[p.Code]
		}
	}
	t.Fatalf("default profile %q not found in %q", domain.DefaultGostProfileCode, dir)
	return domain.GostProfile{}, nil
}

func TestLoadProfilesFromDir_StrictBaseYAML(t *testing.T) {
	p, cfg := loadBaseProfileForTest(t)
	if p.Code != "gost_7_32_base" {
		t.Fatalf("code = %q, want gost_7_32_base", p.Code)
	}
	if cfg.Page.Margins.LeftMM != 30.0 || cfg.BodyText.FontSize.MinPT != 14.0 {
		t.Fatalf("unexpected parsed values: left=%.1f size=%.1f", cfg.Page.Margins.LeftMM, cfg.BodyText.FontSize.MinPT)
	}
	if len(cfg.Structure.Elements) != 11 {
		t.Fatalf("structure elements = %d, want 11", len(cfg.Structure.Elements))
	}
}

func makeSyntheticDocx(t *testing.T, bodyXML string, extraParts map[string]string) []byte {
	t.Helper()
	parts := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults>
    <w:rPrDefault><w:rPr>
      <w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman" w:cs="Times New Roman"/>
      <w:sz w:val="28"/>
      <w:color w:val="000000"/>
    </w:rPr></w:rPrDefault>
    <w:pPrDefault><w:pPr>
      <w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/>
      <w:jc w:val="both"/>
    </w:pPr></w:pPrDefault>
  </w:docDefaults>
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal">
    <w:name w:val="Normal"/>
    <w:pPr><w:ind w:firstLine="709"/></w:pPr>
  </w:style>
</w:styles>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdFooter1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>
</Relationships>`,
		"word/footer1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:p>
    <w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr>
    <w:fldSimple w:instr=" PAGE "><w:r><w:t>2</w:t></w:r></w:fldSimple>
  </w:p>
</w:ftr>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
            xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
            xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math">
  <w:body>` + bodyXML + `</w:body>
</w:document>`,
	}
	for k, v := range extraParts {
		parts[k] = v
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range parts {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestChecker_ValidGoldenDocumentPasses(t *testing.T) {
	profile, cfg := loadBaseProfileForTest(t)

	goldenBody := `
    <!-- Титульный лист -->
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>МИНОБРНАУКИ РОССИИ</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>ОТЧЁТ ПО КУРСОВОЙ РАБОТЕ</w:t></w:r></w:p>

    <!-- РЕФЕРАТ -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>РЕФЕРАТ</w:t></w:r></w:p>
    <w:p><w:pPr><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>НОРМОКОНТРОЛЬ, ГОСТ, АНАЛИЗ, АВТОМАТИЗАЦИЯ, ДОКУМЕНТ</w:t></w:r></w:p>
    <w:p><w:r><w:t>В работе рассматривается система автоматизированной проверки оформления отчётов.</w:t></w:r></w:p>

    <!-- СОДЕРЖАНИЕ (auto TOC SDT) -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СОДЕРЖАНИЕ</w:t></w:r></w:p>
    <w:sdt>
      <w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/></w:docPartObj></w:sdtPr>
      <w:sdtContent>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ВВЕДЕНИЕ</w:t><w:tab/><w:t>4</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>1 Архитектура системы</w:t><w:tab/><w:t>5</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>1.1 Модуль разбора</w:t><w:tab/><w:t>5</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>1.2 Модуль проверки</w:t><w:tab/><w:t>6</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ЗАКЛЮЧЕНИЕ</w:t><w:tab/><w:t>7</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t><w:tab/><w:t>8</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ПРИЛОЖЕНИЕ А Схема данных</w:t><w:tab/><w:t>9</w:t></w:r></w:p>
      </w:sdtContent>
    </w:sdt>

    <!-- ВВЕДЕНИЕ -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ВВЕДЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Актуальность работы подтверждается требованиями стандарта [1]. Подробности приведены в разделе 1.1 и приложении А.</w:t></w:r></w:p>

    <!-- 1 Архитектура системы -->
    <w:p><w:pPr><w:pageBreakBefore/><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1 Архитектура системы</w:t></w:r></w:p>
    <w:p><w:pPr><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1.1 Модуль разбора</w:t></w:r></w:p>
    <w:p><w:r><w:t>Общая схема архитектуры показана на рисунке 1. Основные компоненты приведены ниже:</w:t></w:r></w:p>
    <w:p><w:r><w:t>– модуль распаковки архива;</w:t></w:r></w:p>
    <w:p><w:r><w:t>– модуль разрешения стилей.</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:drawing/></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Рисунок 1 — Архитектура системы</w:t></w:r></w:p>

    <w:p><w:pPr><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1.2 Модуль проверки</w:t></w:r></w:p>
    <w:p><w:r><w:t>Параметры правил сведены в таблице 1. Пример реализации приведён в листинге 1. Расчёт выполняется по формуле (1).</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Таблица 1 — Параметры проверки</w:t></w:r></w:p>
    <w:tbl>
      <w:tblPr>
        <w:tblBorders>
          <w:top w:val="single"/><w:bottom w:val="single"/><w:left w:val="single"/><w:right w:val="single"/><w:insideH w:val="single"/><w:insideV w:val="single"/>
        </w:tblBorders>
      </w:tblPr>
      <w:tr>
        <w:trPr><w:tblHeader/></w:trPr>
        <w:tc><w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Параметр</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Значение</w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Левое поле</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>30 мм</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Листинг 1 — Пример вызова парсера</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Courier New" w:hAnsi="Courier New"/><w:sz w:val="20"/></w:rPr><w:t>doc, err := parser.Parse(ctx, data)</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><m:oMathPara><m:oMath><m:r><m:t>y = a + b</m:t></m:r></m:oMath></m:oMathPara><w:r><w:t> (1)</w:t></w:r></w:p>
    <w:p><w:r><w:t>где a и b — коэффициенты модели.</w:t></w:r></w:p>

    <!-- ЗАКЛЮЧЕНИЕ -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ЗАКЛЮЧЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>В ходе работы разработан и протестирован модуль нормоконтроля.</w:t></w:r></w:p>

    <!-- СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t></w:r></w:p>
    <w:p><w:r><w:t>1. ГОСТ 7.32-2017. Отчёт о научно-исследовательской работе [Электронный ресурс]. — URL: https://docs.cntd.ru/document/1200157208 (дата обращения: 10.12.2026).</w:t></w:r></w:p>

    <!-- ПРИЛОЖЕНИЕ А -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ПРИЛОЖЕНИЕ А Схема данных</w:t></w:r></w:p>
    <w:p><w:r><w:t>Описание структуры базы данных приведено в приложении А.</w:t></w:r></w:p>

    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:titlePg/>
      <w:footerReference w:type="default" r:id="rIdFooter1"/>
    </w:sectPr>`

	data := makeSyntheticDocx(t, goldenBody, nil)
	checker := NewChecker(docx.NewParser(domain.UploadLimits{}), WithPreloadedProfiles(map[string]*ProfileConfig{
		profile.Code: cfg,
	}))

	report, text, err := checker.CheckAndExtractText(context.Background(), profile, data)
	if err != nil {
		t.Fatalf("CheckAndExtractText failed: %v", err)
	}
	if report.Status != domain.GostStatusPassed || report.ErrorsCount != 0 || report.WarningsCount != 0 {
		for _, iss := range report.Issues {
			t.Logf("UNEXPECTED ISSUE [%s/%s] ch=%v p=%v msg=%s exp=%v act=%v",
				iss.Severity, iss.RuleCode, ptrStr(iss.Chapter), ptrInt(iss.ParagraphIndex), iss.Message, ptrStr(iss.Expected), ptrStr(iss.Actual))
		}
		t.Fatalf("expected golden document to pass cleanly, got status=%s errors=%d warnings=%d",
			report.Status, report.ErrorsCount, report.WarningsCount)
	}
	if !strings.Contains(text, "Актуальность работы") {
		t.Fatalf("extracted text missing expected body prose: %q", text)
	}
	for _, forbidden := range []string{"Параметр | Значение", "ТИТУЛЬНЫЙ ЛИСТ", "ГОСТ 7.32-2017", "Описание структуры базы данных"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("extracted ML text should exclude non-body content %q, got: %q", forbidden, text)
		}
	}
}

func TestChecker_DetectsViolationsAcrossAllSections(t *testing.T) {
	profile, cfg := loadBaseProfileForTest(t)

	badBody := `
    <!-- Титульный лист -->
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>ТИТУЛЬНЫЙ ЛИСТ</w:t></w:r></w:p>

    <!-- ВВЕДЕНИЕ с нарушением шрифта/кегля/подчёркивания, битой ссылкой, круглой цитатой и сокращением рис. -->
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Введение.</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:before="120" w:after="120" w:line="240" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial"/><w:sz w:val="24"/><w:color w:val="ff0000"/><w:u w:val="single"/></w:rPr><w:t>См. рис. 1, источник (1) и цитату [99]. Ошибка! Источник ссылки не найден.</w:t></w:r>
    </w:p>
    <w:p/>
    <w:p/>

    <!-- Раздел 1 с точкой после номера и единственным подразделом 1.1 -->
    <w:p><w:pPr><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1. АРХИТЕКТУРА СИСТЕМЫ.</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1.1 единственный подраздел</w:t></w:r></w:p>
    <w:p><w:r><w:t>Список без двоеточия перед ним</w:t></w:r></w:p>
    <w:p><w:pPr><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>• запрещённый маркер</w:t></w:r></w:p>

    <!-- Рисунок с запрещённым "Рис." и без тире -->
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:drawing/></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Рис. 1 схема работы.</w:t></w:r></w:p>

    <!-- Таблица без подписи и с диагональной границей -->
    <w:tbl>
      <w:tblPr><w:tblBorders><w:top w:val="single"/><w:tl2br w:val="single"/></w:tblBorders></w:tblPr>
      <w:tr><w:tc><w:p><w:pPr><w:jc w:val="left"/></w:pPr><w:r><w:t>Заголовок.</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>

    <!-- Формула с двоеточием после "где" -->
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><m:oMathPara><m:oMath><m:r><m:t>x = 1</m:t></m:r></m:oMath></m:oMathPara></w:p>
    <w:p><w:r><w:t>где: x — переменная.</w:t></w:r></w:p>

    <!-- Неверное название списка источников и голый URL -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СПИСОК ЛИТЕРАТУРЫ</w:t></w:r></w:p>
    <w:p><w:r><w:t>1. https://example.com</w:t></w:r></w:p>

    <!-- Приложение с запрещённой буквой Ё -->
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ПРИЛОЖЕНИЕ Ё Пример</w:t></w:r></w:p>

    <w:sectPr>
      <w:pgSz w:w="12240" w:h="15840"/>
      <w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1134"/>
    </w:sectPr>`

	data := makeSyntheticDocx(t, badBody, map[string]string{
		"word/_rels/document.xml.rels": `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"/>`,
	})

	checker := NewChecker(docx.NewParser(domain.UploadLimits{}), WithPreloadedProfiles(map[string]*ProfileConfig{
		profile.Code: cfg,
	}))
	report, err := checker.Check(context.Background(), profile, data)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if report.Status != domain.GostStatusFailed {
		t.Fatalf("status = %s, want failed", report.Status)
	}

	gotCodes := make(map[string]bool)
	for _, iss := range report.Issues {
		gotCodes[iss.RuleCode] = true
	}

	expectedCodes := []string{
		"PAGE_FORMAT",
		"PAGE_MARGINS",
		"PAGE_NUMBERING",
		"BODY_FONT_FAMILY",
		"BODY_FONT_SIZE",
		"BODY_FONT_COLOR",
		"BODY_LINE_SPACING",
		"BODY_FIRST_LINE_INDENT",
		"BODY_PARAGRAPH_SPACING",
		"BODY_UNDERLINE_FORBIDDEN",
		"BODY_EXCESSIVE_EMPTY_PARAGRAPHS",
		"STRUCTURE_MISSING_ABSTRACT",
		"STRUCTURE_MISSING_CONCLUSION",
		"STRUCTURE_MISSING_REFERENCES",
		"HEADING_STRUCTURAL_STYLE",
		"HEADING_STRUCTURAL_NEW_PAGE",
		"HEADING_SECTION_STYLE",
		"HEADING_SINGLE_SUBSECTION",
		"FIGURE_OBJECT_STYLE",
		"FIGURE_CAPTION_STYLE",
		"TABLE_CAPTION_STYLE",
		"TABLE_BORDERS",
		"FORMULA_STYLE",
		"LIST_MARKERS",
		"LIST_PUNCTUATION",
		"BIB_BARE_URL",
		"APPENDIX_FORMAT",
		"XREF_FIGURES",
		"XREF_CITATIONS",
		"XREF_BROKEN_WORD_FIELD",
	}

	for _, code := range expectedCodes {
		if !gotCodes[code] {
			t.Errorf("expected rule_code %q to be triggered, got codes: %v", code, keys(gotCodes))
		}
	}
}

func TestChecker_CapsRepetitiveIssuesPerChapter(t *testing.T) {
	profile, cfg := loadBaseProfileForTest(t)

	var sb strings.Builder
	sb.WriteString(`<w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Титульник</w:t></w:r></w:p>`)
	sb.WriteString(`<w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ВВЕДЕНИЕ</w:t></w:r></w:p>`)
	for i := 0; i < 12; i++ {
		sb.WriteString(`<w:p><w:r><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial"/></w:rPr><w:t>Текст с неверным шрифтом номер абзаца.</w:t></w:r></w:p>`)
	}
	sb.WriteString(`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/></w:sectPr>`)

	data := makeSyntheticDocx(t, sb.String(), nil)
	checker := NewChecker(
		docx.NewParser(domain.UploadLimits{}),
		WithPreloadedProfiles(map[string]*ProfileConfig{profile.Code: cfg}),
		WithMaxIssuesPerRuleChapter(4),
	)

	report, err := checker.Check(context.Background(), profile, data)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}

	var fontIssues []domain.GostIssue
	for _, iss := range report.Issues {
		if iss.RuleCode == "BODY_FONT_FAMILY" {
			fontIssues = append(fontIssues, iss)
		}
	}
	if len(fontIssues) != 4 {
		t.Fatalf("expected 4 capped BODY_FONT_FAMILY issues, got %d", len(fontIssues))
	}
	lastMsg := fontIssues[len(fontIssues)-1].Message
	if !strings.Contains(lastMsg, "и ещё 8") {
		t.Fatalf("expected suppression summary in last message, got %q", lastMsg)
	}
}

func TestChecker_RealWordQuirks_NBSPBookmarksAppendixStatusBibParens(t *testing.T) {
	profile, cfg := loadBaseProfileForTest(t)

	// Tests real-world Word OOXML quirks:
	// - NBSP (\u00a0) in captions ("Рисунок\u00a01", "Таблица\u00a01"), appendix ("ПРИЛОЖЕНИЕ\u00a0А"), and cross-refs
	// - Underscore-prefixed Word bookmarks (_Toc1, _Ref_t1, _Cite_1)
	// - Prose paragraph starting with "Рисунок 1 читается построчно: ..." (not a caption!)
	// - 3-line appendix header: ПРИЛОЖЕНИЕ А -> (рекомендуемое) -> Title
	// - Bibliography entry ending with ".)"
	body := `
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>ТИТУЛЬНЫЙ ЛИСТ</w:t></w:r></w:p>

    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>РЕФЕРАТ</w:t></w:r></w:p>
    <w:p><w:pPr><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>СТАНДАРТ, ГОСТ, НИР, ОКР, СИСТЕМА</w:t></w:r></w:p>
    <w:p><w:r><w:t>Краткое содержание отчёта о научно-исследовательской работе.</w:t></w:r></w:p>

    <w:sdt>
      <w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/></w:docPartObj></w:sdtPr>
      <w:sdtContent>
        <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/><w:caps/></w:rPr><w:t>Содержание</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri"/><w:sz w:val="24"/></w:rPr></w:pPr>
          <w:r><w:t>ВВЕДЕНИЕ</w:t><w:tab/></w:r>
          <w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> PAGEREF _Toc1 \h </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>3</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r>
        </w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>1 Раздел</w:t><w:tab/><w:t>4</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ЗАКЛЮЧЕНИЕ</w:t><w:tab/><w:t>5</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t><w:tab/><w:t>6</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ПРИЛОЖЕНИЕ А</w:t><w:tab/><w:t>7</w:t></w:r></w:p>
      </w:sdtContent>
    </w:sdt>

    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:fldSimple w:instr=" SEQ h "><w:bookmarkStart w:id="1" w:name="_Toc1"/></w:fldSimple><w:r><w:rPr><w:b/></w:rPr><w:t>ВВЕДЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Важная особенность — приложения с дополнительными требованиями [1], см. также приложение` + "\u00a0" + `А.</w:t></w:r></w:p>

    <w:p><w:pPr><w:pageBreakBefore/><w:keepNext/><w:jc w:val="left"/><w:ind w:left="709" w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1 Раздел</w:t></w:r></w:p>
    <w:p><w:r><w:t>Схема показана на рисунке` + "\u00a0" + `1, а сводка дана в таблице` + "\u00a0" + `1.</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:drawing/></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/><w:spacing w:before="120" w:after="240" w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:t>Рисунок` + "\u00a0" + `1 — Схема комплексов</w:t></w:r></w:p>
    <w:p><w:r><w:t>Рисунок 1 читается построчно: слева советский документ, справа российский, а между ними указана дата введения.</w:t></w:r></w:p>

    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:before="240" w:after="120" w:line="240" w:lineRule="auto"/></w:pPr><w:bookmarkStart w:id="2" w:name="_Ref_t1"/><w:r><w:t>Таблица` + "\u00a0" + `1 — Перечень комплексов</w:t></w:r></w:p>
    <w:tbl>
      <w:tblPr><w:tblBorders><w:top w:val="single"/><w:bottom w:val="single"/><w:left w:val="single"/><w:right w:val="single"/></w:tblBorders></w:tblPr>
      <w:tr><w:trPr><w:tblHeader/></w:trPr><w:tc><w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Комплекс</w:t></w:r></w:p></w:tc></w:tr>
      <w:tr><w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>ГОСТ 7</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>

    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ЗАКЛЮЧЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Подробный список стандартов приведён в таблице` + "\u00a0" + `А.1.</w:t></w:r></w:p>

    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t></w:r></w:p>
    <w:p><w:bookmarkStart w:id="3" w:name="_Cite_1"/><w:r><w:t>1. ГОСТ 15.101-98. Система разработки продукции. — М.: Издательство стандартов, 2003. (Не действует с 01.11.2021.)</w:t></w:r></w:p>

    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ПРИЛОЖЕНИЕ` + "\u00a0" + `А</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>(рекомендуемое)</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>Перечень стандартов для дальнейшей работы</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Таблица` + "\u00a0" + `А.1 — Стандарты</w:t></w:r></w:p>
    <w:tbl>
      <w:tblPr><w:tblBorders><w:top w:val="single"/><w:bottom w:val="single"/><w:left w:val="single"/><w:right w:val="single"/></w:tblBorders></w:tblPr>
      <w:tr><w:trPr><w:tblHeader/></w:trPr><w:tc><w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Обозначение</w:t></w:r></w:p></w:tc></w:tr>
      <w:tr><w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>ГОСТ 7.32</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>

    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:titlePg/>
      <w:footerReference w:type="default" r:id="rIdFooter1"/>
    </w:sectPr>`

	data := makeSyntheticDocx(t, body, nil)
	checker := NewChecker(docx.NewParser(domain.UploadLimits{}), WithPreloadedProfiles(map[string]*ProfileConfig{
		profile.Code: cfg,
	}))
	report, err := checker.Check(context.Background(), profile, data)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if report.Status != domain.GostStatusPassed || len(report.Issues) != 0 {
		for _, iss := range report.Issues {
			t.Logf("UNEXPECTED [%s/%s] ch=%v p=%v msg=%s exp=%v act=%v quote=%v",
				iss.Severity, iss.RuleCode, ptrStr(iss.Chapter), ptrInt(iss.ParagraphIndex), iss.Message, ptrStr(iss.Expected), ptrStr(iss.Actual), ptrStr(iss.Quote))
		}
		t.Fatalf("expected passed with 0 issues, got status=%s errors=%d warnings=%d", report.Status, report.ErrorsCount, report.WarningsCount)
	}
}

func TestChecker_ContinuationTablesAndRealWorldQuirks(t *testing.T) {
	profile, cfg := loadBaseProfileForTest(t)

	// Covers:
	// 1) Multi-page front-matter (with a "Литература" line) before СОДЕРЖАНИЕ.
	// 2) TOC using <w:ptab w:alignment="right" w:leader="dot"/> and eastAsia="MS Gothic" (must inherit Times New Roman).
	// 3) Times New Roman CYR font alias.
	// 4) Nominative figure reference ("Рисунок 1 показывает...") + drawing & caption in same paragraph.
	// 5) Table split with "Продолжение таблицы 1" where continuation starts with a data row ending in a period.
	// 6) Listing split with "Продолжение листинга 1" followed by a 1-column code table.
	// 7) Unicode minus (−) bullet marker and legal citation ("пункте 1 настоящей статьи").
	body := `
    <w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:t>ТИТУЛЬНЫЙ ЛИСТ</w:t></w:r></w:p>
    <w:p><w:pPr><w:pageBreakBefore/></w:pPr><w:r><w:t>ИНДИВИДУАЛЬНОЕ ЗАДАНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Литература</w:t></w:r></w:p>

    <w:sdt>
      <w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/></w:docPartObj></w:sdtPr>
      <w:sdtContent>
        <w:p>
          <w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
          <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:b/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>СОДЕРЖАНИЕ</w:t></w:r>
        </w:p>
        <w:p>
          <w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
          <w:r><w:rPr><w:rFonts w:eastAsia="MS Gothic"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>ВВЕДЕНИЕ</w:t></w:r>
          <w:r><w:ptab w:relativeTo="margin" w:alignment="right" w:leader="dot"/></w:r>
          <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>2</w:t></w:r>
        </w:p>
        <w:p>
          <w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
          <w:r><w:rPr><w:rFonts w:eastAsia="MS Gothic"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>1 Основной раздел</w:t></w:r>
          <w:r><w:ptab w:relativeTo="margin" w:alignment="right" w:leader="dot"/></w:r>
          <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>3</w:t></w:r>
        </w:p>
        <w:p>
          <w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
          <w:r><w:rPr><w:rFonts w:eastAsia="MS Gothic"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>ЗАКЛЮЧЕНИЕ</w:t></w:r>
          <w:r><w:ptab w:relativeTo="margin" w:alignment="right" w:leader="dot"/></w:r>
          <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>4</w:t></w:r>
        </w:p>
        <w:p>
          <w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
          <w:r><w:rPr><w:rFonts w:eastAsia="MS Gothic"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t></w:r>
          <w:r><w:ptab w:relativeTo="margin" w:alignment="right" w:leader="dot"/></w:r>
          <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>5</w:t></w:r>
        </w:p>
      </w:sdtContent>
    </w:sdt>

    <w:p>
      <w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman CYR" w:hAnsi="Times New Roman CYR"/><w:b/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>ВВЕДЕНИЕ</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:jc w:val="both"/><w:ind w:firstLine="709"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman CYR" w:hAnsi="Times New Roman CYR"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>Согласно пункту 1 настоящей статьи и данным [1], приведем перечень задач:</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:jc w:val="both"/><w:ind w:firstLine="709"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>− первая задача;</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:jc w:val="both"/><w:ind w:firstLine="709"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>− вторая задача.</w:t></w:r>
    </w:p>

    <w:p>
      <w:pPr><w:pageBreakBefore/><w:keepNext/><w:jc w:val="left"/><w:ind w:firstLine="709"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:b/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>1 Основной раздел</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:jc w:val="both"/><w:ind w:firstLine="709"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>Рисунок 1 показывает общую архитектуру, показатели сведены в таблице 1, а код приведен в листинге 1.</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:drawing/></w:r>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>Рисунок 1 — Общая архитектура</w:t></w:r>
    </w:p>

    <w:p>
      <w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>Таблица 1 — Основные параметры</w:t></w:r>
    </w:p>
    <w:tbl>
      <w:tblPr><w:tblBorders><w:top w:val="single"/><w:left w:val="single"/><w:bottom w:val="single"/><w:right w:val="single"/></w:tblBorders></w:tblPr>
      <w:tr><w:trPr><w:tblHeader/></w:trPr><w:tc><w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="24"/><w:color w:val="000000"/></w:rPr><w:t>Параметр</w:t></w:r></w:p></w:tc><w:tc><w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="24"/><w:color w:val="000000"/></w:rPr><w:t>Значение</w:t></w:r></w:p></w:tc></w:tr>
      <w:tr><w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="24"/><w:color w:val="000000"/></w:rPr><w:t>Строка 1</w:t></w:r></w:p></w:tc><w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="24"/><w:color w:val="000000"/></w:rPr><w:t>100</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>
    <w:p>
      <w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>Продолжение Таблицы 1</w:t></w:r>
    </w:p>
    <w:tbl>
      <w:tblPr><w:tblBorders><w:top w:val="single"/><w:left w:val="single"/><w:bottom w:val="single"/><w:right w:val="single"/></w:tblBorders></w:tblPr>
      <w:tr><w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="24"/><w:color w:val="000000"/></w:rPr><w:t>Строка 2</w:t></w:r></w:p></w:tc><w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="24"/><w:color w:val="000000"/></w:rPr><w:t>Описание второй строки.</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>

    <w:p>
      <w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>Листинг 1 — Пример кода</w:t></w:r>
    </w:p>
    <w:tbl>
      <w:tblPr><w:tblBorders><w:top w:val="single"/><w:left w:val="single"/><w:bottom w:val="single"/><w:right w:val="single"/></w:tblBorders></w:tblPr>
      <w:tr><w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Courier New" w:hAnsi="Courier New"/><w:sz w:val="20"/><w:color w:val="000000"/></w:rPr><w:t>func main() {}</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>
    <w:p>
      <w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>Продолжение Листинга 1</w:t></w:r>
    </w:p>
    <w:tbl>
      <w:tblPr><w:tblBorders><w:top w:val="single"/><w:left w:val="single"/><w:bottom w:val="single"/><w:right w:val="single"/></w:tblBorders></w:tblPr>
      <w:tr><w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Courier New" w:hAnsi="Courier New"/><w:sz w:val="20"/><w:color w:val="000000"/></w:rPr><w:t>return</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>

    <w:p>
      <w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:b/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>ЗАКЛЮЧЕНИЕ</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:jc w:val="both"/><w:ind w:firstLine="709"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>Работа выполнена успешно.</w:t></w:r>
    </w:p>

    <w:p>
      <w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:b/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:jc w:val="both"/><w:ind w:firstLine="709"/><w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>1. ГОСТ 7.32-2017. Отчет о научно-исследовательской работе. — М.: Стандартинформ, 2017.</w:t></w:r>
    </w:p>

    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:titlePg/>
      <w:footerReference w:type="default" r:id="rIdFooter1"/>
    </w:sectPr>`

	data := makeSyntheticDocx(t, body, nil)
	checker := NewChecker(docx.NewParser(domain.UploadLimits{}), WithPreloadedProfiles(map[string]*ProfileConfig{
		profile.Code: cfg,
	}))
	report, err := checker.Check(context.Background(), profile, data)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if report.ErrorsCount != 0 {
		for _, iss := range report.Issues {
			t.Logf("ISSUE [%s/%s] ch=%v p=%v msg=%s exp=%v act=%v quote=%v",
				iss.Severity, iss.RuleCode, ptrStr(iss.Chapter), ptrInt(iss.ParagraphIndex), iss.Message, ptrStr(iss.Expected), ptrStr(iss.Actual), ptrStr(iss.Quote))
		}
		t.Fatalf("expected 0 errors, got status=%s errors=%d warnings=%d", report.Status, report.ErrorsCount, report.WarningsCount)
	}
}

func TestChecker_NoFalsePositives_AuditFixes(t *testing.T) {
	profile, cfg := loadBaseProfileForTest(t)

	stylesXML := `<?xml version="1.0" encoding="UTF-8"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults>
    <w:rPrDefault><w:rPr>
      <w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman" w:cs="Times New Roman"/>
      <w:sz w:val="28"/>
      <w:color w:val="000000"/>
    </w:rPr></w:rPrDefault>
    <w:pPrDefault><w:pPr>
      <w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/>
      <w:jc w:val="both"/>
    </w:pPr></w:pPrDefault>
  </w:docDefaults>
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal">
    <w:name w:val="Normal"/>
    <w:pPr><w:ind w:firstLine="709"/></w:pPr>
  </w:style>
  <w:style w:type="paragraph" w:styleId="TOC1">
    <w:name w:val="toc 1"/>
    <w:basedOn w:val="Normal"/>
    <w:pPr><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr>
  </w:style>
  <w:style w:type="table" w:styleId="TableGrid">
    <w:name w:val="Table Grid"/>
    <w:pPr><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr>
    <w:rPr><w:sz w:val="24"/></w:rPr>
    <w:tblPr>
      <w:tblBorders>
        <w:top w:val="single"/><w:bottom w:val="single"/>
        <w:left w:val="single"/><w:right w:val="single"/>
        <w:insideH w:val="single"/><w:insideV w:val="single"/>
      </w:tblBorders>
    </w:tblPr>
  </w:style>
</w:styles>`

	numberingXML := `<?xml version="1.0" encoding="UTF-8"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="1">
    <w:lvl w:ilvl="0">
      <w:start w:val="1"/>
      <w:numFmt w:val="russianLower"/>
      <w:lvlText w:val="%1)"/>
      <w:pPr><w:ind w:left="1063" w:hanging="354"/></w:pPr>
    </w:lvl>
    <w:lvl w:ilvl="1">
      <w:start w:val="1"/>
      <w:numFmt w:val="decimal"/>
      <w:lvlText w:val="%2)"/>
      <w:pPr><w:ind w:left="1700" w:hanging="354"/></w:pPr>
    </w:lvl>
  </w:abstractNum>
  <w:num w:numId="5"><w:abstractNumId w:val="1"/></w:num>
</w:numbering>`

	body := `
    <!-- Section 0: Cover page with work-type label "РЕФЕРАТ" and custom 20mm left margin -->
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>МИНОБРНАУКИ РОССИИ</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>РЕФЕРАТ</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>по дисциплине «Информационные системы»</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="right"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Выполнил: студент Иванов И.И.</w:t></w:r></w:p>
    <w:p><w:pPr><w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1134"/>
      <w:titlePg/>
    </w:sectPr></w:pPr></w:p>

    <!-- Actual РЕФЕРАТ with mixed-case Latin tech terms in keywords -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>РЕФЕРАТ</w:t></w:r></w:p>
    <w:p><w:pPr><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>СИСТЕМА, АНАЛИЗ, gRPC, PostgreSQL, ГОСТ</w:t></w:r></w:p>
    <w:p><w:r><w:t>В работе рассматриваются механизмы нормоконтроля.</w:t></w:r></w:p>

    <!-- СОДЕРЖАНИЕ inheriting justify from Normal and dot leader from TOC1 style -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СОДЕРЖАНИЕ</w:t></w:r></w:p>
    <w:sdt>
      <w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/></w:docPartObj></w:sdtPr>
      <w:sdtContent>
        <w:p><w:pPr><w:pStyle w:val="TOC1"/></w:pPr><w:r><w:t>ВВЕДЕНИЕ</w:t><w:tab/><w:t>3</w:t></w:r></w:p>
        <w:p><w:pPr><w:pStyle w:val="TOC1"/></w:pPr><w:r><w:t>1 Обзор</w:t><w:tab/><w:t>4</w:t></w:r></w:p>
        <w:p><w:pPr><w:pStyle w:val="TOC1"/></w:pPr><w:r><w:t>1.1 REST API</w:t><w:tab/><w:t>4</w:t></w:r></w:p>
        <w:p><w:pPr><w:pStyle w:val="TOC1"/></w:pPr><w:r><w:t>1.2 Методика расчёта</w:t><w:tab/><w:t>5</w:t></w:r></w:p>
        <w:p><w:pPr><w:pStyle w:val="TOC1"/></w:pPr><w:r><w:t>ЗАКЛЮЧЕНИЕ</w:t><w:tab/><w:t>6</w:t></w:r></w:p>
        <w:p><w:pPr><w:pStyle w:val="TOC1"/></w:pPr><w:r><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t><w:tab/><w:t>7</w:t></w:r></w:p>
        <w:p><w:pPr><w:pStyle w:val="TOC1"/></w:pPr><w:r><w:t>ПРИЛОЖЕНИЕ А Схема данных</w:t><w:tab/><w:t>8</w:t></w:r></w:p>
        <w:p><w:pPr><w:pStyle w:val="TOC1"/></w:pPr><w:r><w:t>ПРИЛОЖЕНИЕ Б Примеры</w:t><w:tab/><w:t>9</w:t></w:r></w:p>
      </w:sdtContent>
    </w:sdt>

    <!-- ВВЕДЕНИЕ -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ВВЕДЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>2025 год стал переломным для отрасли [1, с. 25]. По данным (2024) и согласно ГОСТ 7.32 (п. 6.1.1) требования унифицированы.</w:t></w:r></w:p>
    <w:p><w:r><w:t>3 человека участвовали в тестировании, а новый алгоритм работает в 2.5 раза быстрее. Значение находится в диапазоне [1, 100], элемент arr[1] извлекается за O(1), а Лист 1 книги Excel содержит исходные данные.</w:t></w:r></w:p>
    <w:p><w:r><w:t>Приложение А содержит подробную схему данных. Подробнее см. в приложениях А и Б, а также на с. </w:t></w:r><w:fldSimple w:instr=" PAGEREF sec1 "><w:r><w:t>4</w:t></w:r></w:fldSimple><w:r><w:t>.</w:t></w:r></w:p>

    <!-- 1 Обзор -->
    <w:p><w:pPr><w:pageBreakBefore/><w:keepNext/><w:jc w:val="left"/></w:pPr><w:bookmarkStart w:id="1" w:name="sec1"/><w:r><w:rPr><w:b/></w:rPr><w:t>1 Обзор</w:t></w:r></w:p>
    <w:p><w:pPr><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1.1 REST API</w:t></w:r></w:p>
    <w:p><w:r><w:t>Архитектура показана на рисунках 1 и 2. Сводка приведена в таблицах 1 и 2. Перечислим шесть этапов:</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>первый этап;</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>второй этап;</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>третий этап;</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>четвёртый этап;</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>пятый этап с подпунктами:</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="1"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>подпункт один;</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="1"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>подпункт два;</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>шестой этап с буквой е (завершающий.)</w:t></w:r></w:p>

    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:drawing/></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Рисунок 1 — Первый модуль</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:drawing/></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Рисунок 2 — Второй модуль за 2025 г.</w:t></w:r></w:p>

    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Таблица 1 — Показатели</w:t></w:r></w:p>
    <w:tbl>
      <w:tblPr><w:tblStyle w:val="TableGrid"/><w:tblBorders><w:insideH w:val="single"/></w:tblBorders></w:tblPr>
      <w:tr><w:trPr><w:tblHeader/></w:trPr>
        <w:tc><w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:t>Ед. изм.</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:t>Источник</w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:p><w:pPr><w:jc w:val="left"/></w:pPr><w:r><w:t>мс</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:pPr><w:jc w:val="left"/></w:pPr><w:r><w:t>Работа [2]</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Таблица 2 — Итоги</w:t></w:r></w:p>
    <w:tbl>
      <w:tblPr><w:tblStyle w:val="TableGrid"/></w:tblPr>
      <w:tr><w:trPr><w:tblHeader/></w:trPr><w:tc><w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:t>Метрика</w:t></w:r></w:p></w:tc></w:tr>
      <w:tr><w:tc><w:p><w:pPr><w:jc w:val="left"/></w:pPr><w:r><w:t>OK</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>

    <w:p><w:pPr><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1.2 Методика расчёта</w:t></w:r></w:p>
    <w:p><w:r><w:t>Расчёт выполняется по формулам (1) и (2); подставим x в (1).</w:t></w:r></w:p>
    <!-- m:oMathPara in Normal (inherited justify) with GOST-compliant zero-indent "где ..." explanation -->
    <w:p><m:oMathPara><m:oMath><m:r><m:t>y = x + 1</m:t></m:r></m:oMath></m:oMathPara><w:r><w:t> (1)</w:t></w:r></w:p>
    <w:p><w:pPr><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>где x — входной параметр;</w:t></w:r></w:p>
    <w:p><w:pPr><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>y — выходной параметр.</w:t></w:r></w:p>
    <w:p><m:oMathPara><m:oMath><m:r><m:t>z = y * 2</m:t></m:r></m:oMath></m:oMathPara><w:r><w:t> (2)</w:t></w:r></w:p>

    <!-- ЗАКЛЮЧЕНИЕ -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ЗАКЛЮЧЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Все задачи выполнены в полном объёме.</w:t></w:r></w:p>

    <!-- СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ (with DOI article) -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t></w:r></w:p>
    <w:p><w:r><w:t>1. ГОСТ 7.32-2017. Отчёт о НИР. — М.: Стандартинформ, 2017.</w:t></w:r></w:p>
    <w:p><w:r><w:t>2. Smith J. Automated Document Checking // J. Softw. Eng. 2024. DOI: https://doi.org/10.1000/xyz123.</w:t></w:r></w:p>

    <!-- ПРИЛОЖЕНИЕ А (3-line with blank paragraphs between status and title) -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ПРИЛОЖЕНИЕ А</w:t></w:r></w:p>
    <w:p/>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>(справочное)</w:t></w:r></w:p>
    <w:p/>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>Схема данных</w:t></w:r></w:p>
    <w:p><w:r><w:t>Описание схемы данных.</w:t></w:r></w:p>

    <!-- ПРИЛОЖЕНИЕ Б -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ПРИЛОЖЕНИЕ Б Примеры</w:t></w:r></w:p>
    <w:p><w:r><w:t>Примеры использования системы.</w:t></w:r></w:p>

    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:footerReference w:type="default" r:id="rIdFooter1"/>
    </w:sectPr>`

	data := makeSyntheticDocx(t, body, map[string]string{
		"word/styles.xml":    stylesXML,
		"word/numbering.xml": numberingXML,
	})
	checker := NewChecker(docx.NewParser(domain.UploadLimits{}), WithPreloadedProfiles(map[string]*ProfileConfig{
		profile.Code: cfg,
	}))
	report, err := checker.Check(context.Background(), profile, data)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if report.Status != domain.GostStatusPassed || len(report.Issues) != 0 {
		for _, iss := range report.Issues {
			t.Logf("UNEXPECTED [%s/%s] ch=%v p=%v msg=%s exp=%v act=%v quote=%v",
				iss.Severity, iss.RuleCode, ptrStr(iss.Chapter), ptrInt(iss.ParagraphIndex), iss.Message, ptrStr(iss.Expected), ptrStr(iss.Actual), ptrStr(iss.Quote))
		}
		t.Fatalf("expected 0 issues on audit regression document, got status=%s errors=%d warnings=%d",
			report.Status, report.ErrorsCount, report.WarningsCount)
	}
}

func TestChecker_DetectsAuditFixesViolations(t *testing.T) {
	profile, cfg := loadBaseProfileForTest(t)

	body := `
    <!-- Section 0: Cover -->
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>ТИТУЛЬНЫЙ ЛИСТ</w:t></w:r></w:p>
    <w:p><w:pPr><w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:titlePg/>
    </w:sectPr></w:pPr></w:p>

    <!-- ВВЕДЕНИЕ: blue hyperlink (should trigger XREF_HYPERLINK_STYLE warning, NOT BODY_FONT_COLOR error),
         appendix order reversed (Б before А), and Latin A homoglyph -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ВВЕДЕНИЕ</w:t></w:r></w:p>
    <w:p>
      <w:r><w:t>См. приложение Б, затем приложение A, а также сайт </w:t></w:r>
      <w:hyperlink r:id="rIdExt1"><w:r><w:rPr><w:color w:val="0563c1"/><w:u w:val="single"/></w:rPr><w:t>example.com</w:t></w:r></w:hyperlink>
      <w:r><w:t> [1].</w:t></w:r>
    </w:p>

    <!-- Section 1 with w:caps AllCaps, lowercase "рис. 1" caption placed ABOVE drawing,
         forbidden "ё)" and Latin "a)" list markers, and JetBrains Mono listing -->
    <w:p><w:pPr><w:pageBreakBefore/><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/><w:caps/></w:rPr><w:t>1 Раздел заглавными через стиль</w:t></w:r></w:p>
    <w:p><w:r><w:t>Рассмотрим рисунок 1 и листинг 1:</w:t></w:r></w:p>
    <w:p><w:r><w:t>ё) запрещённая буква ё;</w:t></w:r></w:p>
    <w:p><w:r><w:t>a) латинская буква.</w:t></w:r></w:p>

    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>рис. 1 — Схема над рисунком</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:drawing/></w:r></w:p>

    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Листинг 1 — Код</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr>
      <w:r><w:rPr><w:rFonts w:ascii="JetBrains Mono" w:hAnsi="JetBrains Mono"/><w:sz w:val="20"/></w:rPr><w:t>fmt.Println("hi")</w:t></w:r>
    </w:p>

    <!-- ЗАКЛЮЧЕНИЕ & СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ЗАКЛЮЧЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Выводы.</w:t></w:r></w:p>
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t></w:r></w:p>
    <w:p><w:r><w:t>1. ГОСТ 7.32-2017. Отчёт о НИР. — М.: Стандартинформ, 2017.</w:t></w:r></w:p>

    <!-- ПРИЛОЖЕНИЕ А and ПРИЛОЖЕНИЕ Б -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ПРИЛОЖЕНИЕ А Схема</w:t></w:r></w:p>
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ПРИЛОЖЕНИЕ Б Таблицы</w:t></w:r></w:p>

    <!-- Section 1 restarts page numbering at 1 (violates start_visible_page: 2) -->
    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:pgNumType w:start="1"/>
      <w:footerReference w:type="default" r:id="rIdFooter1"/>
    </w:sectPr>`

	relsXML := `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdFooter1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>
  <Relationship Id="rIdExt1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com" TargetMode="External"/>
</Relationships>`

	data := makeSyntheticDocx(t, body, map[string]string{
		"word/_rels/document.xml.rels": relsXML,
	})
	checker := NewChecker(docx.NewParser(domain.UploadLimits{}), WithPreloadedProfiles(map[string]*ProfileConfig{
		profile.Code: cfg,
	}))
	report, err := checker.Check(context.Background(), profile, data)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}

	gotCodes := make(map[string]int)
	for _, iss := range report.Issues {
		gotCodes[iss.RuleCode]++
	}

	mustHave := []string{
		"PAGE_NUMBERING",
		"HEADING_SECTION_STYLE",
		"LIST_MARKERS",
		"FIGURE_CAPTION_STYLE",
		"LISTING_CODE_STYLE",
		"XREF_HYPERLINK_STYLE",
		"XREF_APPENDIX_ORDER",
		"XREF_APPENDICES",
	}
	for _, code := range mustHave {
		if gotCodes[code] == 0 {
			t.Errorf("expected %s to trigger, got issues: %+v", code, gotCodes)
		}
	}
	// Blue hyperlink must NOT duplicate as BODY_FONT_COLOR error, and JetBrains Mono listing must NOT trigger BODY_FONT_FAMILY.
	if gotCodes["BODY_FONT_COLOR"] > 0 {
		t.Errorf("expected no BODY_FONT_COLOR error for hyperlink, got %d", gotCodes["BODY_FONT_COLOR"])
	}
	if gotCodes["BODY_FONT_FAMILY"] > 0 {
		t.Errorf("expected JetBrains Mono listing to trigger LISTING_CODE_STYLE, not BODY_FONT_FAMILY")
	}
	// Caption above figure should trigger FIGURE_CAPTION_STYLE, NOT FIGURE_OBJECT_STYLE missing caption.
	if gotCodes["FIGURE_OBJECT_STYLE"] > 0 {
		t.Errorf("expected misplaced caption to be paired with figure instead of FIGURE_OBJECT_STYLE missing caption")
	}
}

func TestChecker_FreshAuditFixes_NoFalsePositives(t *testing.T) {
	profile, cfg := loadBaseProfileForTest(t)

	// Covers every false-positive scenario identified in the fresh audit:
	// 1) Cover page with "РЕФЕРАТ" + 15 blank paragraphs before "Выполнил" + continuous section break (pgNumType start=1).
	// 2) Two-line abstract keywords ("КЛЮЧЕВЫЕ СЛОВА:" followed by actual keywords line).
	// 3) Auto TOC with \o "1-3" (level-4 heading 1.1.1.1 not required in TOC), quote/dash normalization, Latin homoglyph in TOC appendix.
	// 4) Multiple blank paragraphs between inline page break and structural/level-1 heading.
	// 5) Headings & appendices ending in abbreviations ("гг.", "и др."), prose "2 HTTP-запроса..." not treated as section 2.
	// 6) Italic Greek symbols (α, β) and italic punctuation runs alongside Latin terms.
	// 7) Single-line table caption inheriting justify from Normal; open-sided GOST table (top & bottom only).
	// 8) Figure caption with inline m:oMath ("λ"), figure with legend lines before caption, inline icon in prose, MathType OLE equation.
	// 9) 2-column listing table (line numbers + Courier New code) on a landscape section.
	// 10) Manual nested list (indented sub-items after ":").
	// 11) Tricky xrefs: "веб-приложение C#", "приложение A/B-тестирования", "На рисунке 1 — 3 компонента",
	//     "в уравнении 2-го порядка", "ГОСТ 7.32-2017 к оформлению таблиц (п. 6.6.3)", "вектор признаков [1, 0, 1]",
	//     "HTTP-код [200]", semicolon citations "[1; 2]", case-insensitive bookmark in <w:tr>, and "Введение" inside an appendix.
	var blanks strings.Builder
	for i := 0; i < 15; i++ {
		blanks.WriteString(`<w:p/>`)
	}

	body := `
    <!-- Cover page with work-type "РЕФЕРАТ", 15 blank lines, and continuous section break -->
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>РЕФЕРАТ</w:t></w:r></w:p>` +
		blanks.String() + `
    <w:p><w:pPr><w:jc w:val="right"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Выполнил: студент Петров П.П.</w:t></w:r></w:p>
    <w:p><w:pPr><w:sectPr>
      <w:type w:val="continuous"/>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:titlePg/>
    </w:sectPr></w:pPr></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Москва 2026</w:t></w:r></w:p>
    <w:p><w:r><w:br w:type="page"/></w:r></w:p>
    <w:p/>
    <w:p/>

    <!-- РЕФЕРАТ with two-line keywords -->
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>РЕФЕРАТ</w:t></w:r></w:p>
    <w:p><w:pPr><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>КЛЮЧЕВЫЕ СЛОВА:</w:t></w:r></w:p>
    <w:p><w:pPr><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>НОРМОКОНТРОЛЬ, ГОСТ, ПАРСЕР, ДОКУМЕНТ, АНАЛИЗ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Краткий текст реферата о системе автоматизированной проверки.</w:t></w:r></w:p>

    <!-- СОДЕРЖАНИЕ with \o "1-3" (level-4 1.1.1.1 omitted) and Latin A in appendix TOC entry -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СОДЕРЖАНИЕ</w:t></w:r></w:p>
    <w:sdt>
      <w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/></w:docPartObj></w:sdtPr>
      <w:sdtContent>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr>
          <w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText> TOC \o "1-3" \h \z \u </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r>
          <w:r><w:t>ВВЕДЕНИЕ</w:t><w:tab/><w:t>3</w:t></w:r>
        </w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>1 Анализ рынка ИИ в 2024-2026 гг</w:t><w:tab/><w:t>4</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>1.1 Архитектура</w:t><w:tab/><w:t>4</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>1.1.1 Подсистема</w:t><w:tab/><w:t>4</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>1.1.2 Обработчик</w:t><w:tab/><w:t>5</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>1.2 Тестирование</w:t><w:tab/><w:t>5</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ЗАКЛЮЧЕНИЕ</w:t><w:tab/><w:t>6</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t><w:tab/><w:t>7</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>Приложение A Материалы</w:t><w:tab/><w:t>8</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>
      </w:sdtContent>
    </w:sdt>

    <!-- ВВЕДЕНИЕ -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ВВЕДЕНИЕ</w:t></w:r></w:p>
    <w:p>
      <w:r><w:t>Разработано веб-приложение C# и приложение A/B-тестирования. В соответствии с требованиями ГОСТ 7.32-2017 к оформлению таблиц (п. 6.6.3) и пунктом 2 алгоритма, используется вектор признаков [1, 0, 1], HTTP-код [200] и источники [1, с. 15; 2, с. 20]. Параметр </w:t></w:r>
      <w:r><w:rPr><w:i/></w:rPr><w:t>α</w:t></w:r><w:r><w:rPr><w:i/></w:rPr><w:t>,</w:t></w:r>
      <w:r><w:t> исследуется </w:t></w:r><w:r><w:rPr><w:i/></w:rPr><w:t>in vivo</w:t></w:r><w:r><w:rPr><w:i/></w:rPr><w:t>.</w:t></w:r>
      <w:r><w:t> Нажмите кнопку </w:t></w:r><w:r><w:drawing/></w:r><w:r><w:t> для запуска проверки (см. приложение А).</w:t></w:r>
    </w:p>
    <w:p><w:r><w:t>2 HTTP-запроса выполняются параллельно в фоновом пуле воркеров</w:t></w:r></w:p>

    <!-- 1 Анализ рынка ИИ в 2024–2026 гг. -->
    <w:p><w:pPr><w:pageBreakBefore/><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1 Анализ рынка ИИ в 2024–2026 гг.</w:t></w:r></w:p>
    <w:p><w:pPr><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1.1 Архитектура</w:t></w:r></w:p>
    <w:p><w:pPr><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1.1.1 Подсистема</w:t></w:r></w:p>
    <w:p><w:pPr><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1.1.1.1 Детали реализации</w:t></w:r></w:p>
    <w:p><w:pPr><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1.1.1.2 Обработка ошибок</w:t></w:r></w:p>
    <w:p><w:pPr><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1.1.2 Обработчик</w:t></w:r></w:p>

    <w:p>
      <w:r><w:t>На рисунке 1 — 3 основных компонента, а на рисунке 2 показана схема с пояснениями. См. таблицу 1 (</w:t></w:r>
      <w:fldSimple w:instr=" REF My_Table \h "><w:r><w:t>таблица 1</w:t></w:r></w:fldSimple>
      <w:r><w:t>) и листинг 1. В уравнении 2-го порядка и формуле 1/N используется (1).</w:t></w:r>
    </w:p>
    <!-- Manual nested list -->
    <w:p><w:r><w:t>Этапы обработки:</w:t></w:r></w:p>
    <w:p><w:r><w:t>а) подготовка:</w:t></w:r></w:p>
    <w:p><w:pPr><w:ind w:left="709" w:firstLine="709"/></w:pPr><w:r><w:t>– распаковка;</w:t></w:r></w:p>
    <w:p><w:pPr><w:ind w:left="709" w:firstLine="709"/></w:pPr><w:r><w:t>– валидация;</w:t></w:r></w:p>
    <w:p><w:r><w:t>б) проверка правил.</w:t></w:r></w:p>

    <!-- Figure 1 with inline m:oMath in caption -->
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:drawing/></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Рисунок 1 — Зависимость ошибки от параметра </w:t></w:r><m:oMath><m:r><m:t>λ</m:t></m:r></m:oMath></w:p>

    <!-- Figure 2 with legend line before caption -->
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:drawing/></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>1 — датчик; 2 — контроллер</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Рисунок 2 — Структурная схема</w:t></w:r></w:p>

    <!-- Table 1 with inherited justify caption, open left/right borders, and bookmark inside <w:tr> -->
    <w:p><w:pPr><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Таблица 1 — Основные метрики</w:t></w:r></w:p>
    <w:tbl>
      <w:tblPr><w:tblBorders><w:top w:val="single"/><w:bottom w:val="single"/><w:insideH w:val="single"/></w:tblBorders></w:tblPr>
      <w:tr>
        <w:bookmarkStart w:id="10" w:name="my_table"/>
        <w:trPr><w:tblHeader/></w:trPr>
        <w:tc><w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Метрика</w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Точность</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>

    <!-- MathType OLE formula (not a figure) -->
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:object><o:OLEObject xmlns:o="urn:schemas-microsoft-com:office:office" Type="Embed" ProgID="Equation.DSMT4"/></w:object></w:r><w:r><w:t> (1)</w:t></w:r></w:p>

    <w:p><w:pPr><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1.2 Тестирование</w:t></w:r></w:p>
    <w:p><w:r><w:t>Тестирование подтвердило стабильность работы.</w:t></w:r></w:p>
    <w:p><w:pPr><w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:footerReference w:type="default" r:id="rIdFooter1"/>
    </w:sectPr></w:pPr></w:p>

    <!-- Landscape section with 2-column listing table (line numbers + Courier New code) -->
    <w:p><w:pPr><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Листинг 1 — Широкий фрагмент кода</w:t></w:r></w:p>
    <w:tbl>
      <w:tblPr><w:tblBorders><w:top w:val="single"/><w:bottom w:val="single"/><w:left w:val="single"/><w:right w:val="single"/></w:tblBorders></w:tblPr>
      <w:tr>
        <w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Courier New" w:hAnsi="Courier New"/><w:sz w:val="20"/></w:rPr><w:t>1</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Courier New" w:hAnsi="Courier New"/><w:sz w:val="20"/></w:rPr><w:t>func check() error { return nil }</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
    <w:p><w:pPr><w:sectPr>
      <w:pgSz w:w="16838" w:h="11906" w:orient="landscape"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
    </w:sectPr></w:pPr></w:p>

    <!-- ЗАКЛЮЧЕНИЕ -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ЗАКЛЮЧЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Все поставленные задачи решены.</w:t></w:r></w:p>

    <!-- СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t></w:r></w:p>
    <w:p><w:r><w:t>1. ГОСТ 7.32-2017. Отчёт о НИР. — М.: Стандартинформ, 2017.</w:t></w:r></w:p>
    <w:p><w:r><w:t>2. ГОСТ Р 7.0.100-2018. Библиографическая запись. — М.: Стандартинформ, 2018.</w:t></w:r></w:p>

    <!-- ПРИЛОЖЕНИЕ А with abbreviation ending and an example line "Введение" inside -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ПРИЛОЖЕНИЕ А</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>Материалы и др.</w:t></w:r></w:p>
    <w:p><w:r><w:t>Введение</w:t></w:r></w:p>
    <w:p><w:r><w:t>1.1 Внутренний пример внутри приложения не должен считаться разделом основной части.</w:t></w:r></w:p>

    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
    </w:sectPr>`

	data := makeSyntheticDocx(t, body, nil)
	checker := NewChecker(docx.NewParser(domain.UploadLimits{}), WithPreloadedProfiles(map[string]*ProfileConfig{
		profile.Code: cfg,
	}))
	report, err := checker.Check(context.Background(), profile, data)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if report.Status != domain.GostStatusPassed || len(report.Issues) != 0 {
		for _, iss := range report.Issues {
			t.Logf("UNEXPECTED [%s/%s] ch=%v p=%v msg=%s exp=%v act=%v quote=%v",
				iss.Severity, iss.RuleCode, ptrStr(iss.Chapter), ptrInt(iss.ParagraphIndex), iss.Message, ptrStr(iss.Expected), ptrStr(iss.Actual), ptrStr(iss.Quote))
		}
		t.Fatalf("expected 0 issues on fresh-audit regression document, got status=%s errors=%d warnings=%d",
			report.Status, report.ErrorsCount, report.WarningsCount)
	}
}

func TestChecker_FreshAuditFixes_ManualTOCGuardHierarchyAndMultiSectionPageNum(t *testing.T) {
	profile, cfg := loadBaseProfileForTest(t)

	body := `
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>ТИТУЛЬНЫЙ ЛИСТ</w:t></w:r></w:p>

    <!-- Manual TOC where "ЗАКЛЮЧЕНИЕ" is missing its page number (must NOT prematurely exit TOC!) -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СОДЕРЖАНИЕ</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ВВЕДЕНИЕ</w:t><w:tab/><w:t>2</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>ЗАКЛЮЧЕНИЕ</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t><w:tab/><w:t>5</w:t></w:r></w:p>

    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ВВЕДЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Текст введения [1].</w:t></w:r></w:p>

    <!-- Section 1 followed directly by 3.1 (missing parent section 3!) -->
    <w:p><w:pPr><w:pageBreakBefore/><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1 Первый раздел</w:t></w:r></w:p>
    <w:p><w:pPr><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>3.1 Подраздел без родителя</w:t></w:r></w:p>
    <w:p><w:pPr><w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:titlePg/>
      <w:footerReference w:type="default" r:id="rIdFooter1"/>
    </w:sectPr></w:pPr></w:p>

    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ЗАКЛЮЧЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Итоги.</w:t></w:r></w:p>
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t></w:r></w:p>
    <w:p><w:r><w:t>1. Источник.</w:t></w:r></w:p>

    <!-- Section 1 switches footer to right-aligned page number -->
    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:footerReference w:type="default" r:id="rIdFooterRight"/>
    </w:sectPr>`

	extra := map[string]string{
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdFooter1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>
  <Relationship Id="rIdFooterRight" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer_right.xml"/>
</Relationships>`,
		"word/footer_right.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:p><w:pPr><w:jc w:val="right"/><w:ind w:firstLine="0"/></w:pPr><w:fldSimple w:instr=" PAGE "><w:r><w:t>4</w:t></w:r></w:fldSimple></w:p>
</w:ftr>`,
	}

	data := makeSyntheticDocx(t, body, extra)
	checker := NewChecker(docx.NewParser(domain.UploadLimits{}), WithPreloadedProfiles(map[string]*ProfileConfig{
		profile.Code: cfg,
	}))
	report, err := checker.Check(context.Background(), profile, data)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}

	gotCodes := make(map[string]int)
	for _, iss := range report.Issues {
		gotCodes[iss.RuleCode]++
	}
	if gotCodes["TOC_FORMAT"] == 0 {
		t.Errorf("expected TOC_FORMAT for missing page number in manual TOC, got %+v", gotCodes)
	}
	if gotCodes["STRUCTURE_ORDER"] > 0 {
		t.Errorf("manual TOC line missing page number must NOT break STRUCTURE_ORDER, got %+v", gotCodes)
	}
	if gotCodes["HEADING_SECTION_NUMBERING"] == 0 {
		t.Errorf("expected HEADING_SECTION_NUMBERING for orphan subsection 3.1, got %+v", gotCodes)
	}
	if gotCodes["PAGE_NUMBERING"] == 0 {
		t.Errorf("expected PAGE_NUMBERING for right-aligned footer in section 2, got %+v", gotCodes)
	}
}

func TestChecker_DeepAuditFixes_NoFalsePositives(t *testing.T) {
	profile, cfg := loadBaseProfileForTest(t)

	// Covers:
	// 1) Title-only section 0 with titlePg and unstyled invisible FooterDefault (Calibri 11pt)
	// 2) РЕФЕРАТ keywords styled with <w:caps/> on lowercase text (0 cm indent)
	// 3) ПЕРЕЧЕНЬ СОКРАЩЕНИЙ И ОБОЗНАЧЕНИЙ with "следующие обозначения и сокращения"
	// 4) Floating <wp:anchor> image anchored to a short prose lead-in ("Ниже показана схема:")
	// 5) Figure caption with italic Latin term ("in vivo") and bibliography citation [2]
	// 6) 2-column code table (right-aligned gray line numbers | left-aligned Courier New code)
	// 7) Unicode hyphen bullet (\u2010)
	// 8) IT prose xrefs: "мобильное приложение А. С. Иванова", "п. 4.2.1 стандарта ГОСТ Р 7.0.97",
	//    "(см. п. 6.1.1, ГОСТ 7.32)", "п. 3 инструкции", "[1, p. 42]"
	// 9) Landscape section with wide table and rotated binding margins (top=30, bottom=15, left=20, right=20)
	// 10) ПРИЛОЖЕНИЕ А without title immediately followed by Таблица А.1, and then ПРИЛОЖЕНИЕ Б
	body := `
    <!-- Section 0: Cover page with titlePg and invisible unstyled FooterDefault -->
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>ТИТУЛЬНЫЙ ЛИСТ</w:t></w:r></w:p>
    <w:p><w:pPr><w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:titlePg/>
      <w:footerReference w:type="default" r:id="rIdBadCoverFtr"/>
    </w:sectPr></w:pPr></w:p>

    <!-- РЕФЕРАТ with <w:caps/> keywords -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>РЕФЕРАТ</w:t></w:r></w:p>
    <w:p><w:pPr><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:caps/></w:rPr><w:t>нормоконтроль, парсинг, автоматизация, стандарт, документ</w:t></w:r></w:p>
    <w:p><w:r><w:t>В работе описана система автоматической проверки оформления отчётов.</w:t></w:r></w:p>

    <!-- СОДЕРЖАНИЕ -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СОДЕРЖАНИЕ</w:t></w:r></w:p>
    <w:sdt>
      <w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/></w:docPartObj></w:sdtPr>
      <w:sdtContent>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ПЕРЕЧЕНЬ СОКРАЩЕНИЙ И ОБОЗНАЧЕНИЙ</w:t><w:tab/><w:t>3</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ВВЕДЕНИЕ</w:t><w:tab/><w:t>4</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>1 Реализация</w:t><w:tab/><w:t>5</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ЗАКЛЮЧЕНИЕ</w:t><w:tab/><w:t>6</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t><w:tab/><w:t>7</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ПРИЛОЖЕНИЕ А</w:t><w:tab/><w:t>8</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ПРИЛОЖЕНИЕ Б Дополнение</w:t><w:tab/><w:t>9</w:t></w:r></w:p>
      </w:sdtContent>
    </w:sdt>

    <!-- ПЕРЕЧЕНЬ СОКРАЩЕНИЙ И ОБОЗНАЧЕНИЙ with swapped word order intro phrase -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ПЕРЕЧЕНЬ СОКРАЩЕНИЙ И ОБОЗНАЧЕНИЙ</w:t></w:r></w:p>
    <w:p><w:r><w:t>В настоящем отчёте применяют следующие обозначения и сокращения:</w:t></w:r></w:p>
    <w:p><w:r><w:t>API — программный интерфейс приложения.</w:t></w:r></w:p>

    <!-- ВВЕДЕНИЕ with tricky xrefs & English page citation -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ВВЕДЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Рассмотрено мобильное приложение А. С. Иванова [1, p. 42]. Требования заданы согласно п. 4.2.1 стандарта ГОСТ Р 7.0.97 (см. п. 6.1.1, ГОСТ 7.32) и п. 3 инструкции. См. таблицу 1, рисунок 1, листинг 1, таблицу А.1 в приложении А и приложение Б.</w:t></w:r></w:p>

    <!-- Section 1 -->
    <w:p><w:pPr><w:pageBreakBefore/><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1 Реализация</w:t></w:r></w:p>
    <w:p><w:r><w:t>Этапы работы:</w:t></w:r></w:p>
    <w:p><w:r><w:t>` + "\u2010" + ` первый этап;</w:t></w:r></w:p>
    <w:p><w:r><w:t>` + "\u2010" + ` второй этап.</w:t></w:r></w:p>

    <!-- Floating image anchored to short prose paragraph + caption with italic Latin term and citation [2] -->
    <w:p><w:r><w:t>Ниже показана схема:</w:t></w:r><w:r><w:drawing><wp:anchor/></w:drawing></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Рисунок 1 — Распределение </w:t></w:r><w:r><w:rPr><w:i/></w:rPr><w:t>in vivo</w:t></w:r><w:r><w:t> [2]</w:t></w:r></w:p>

    <!-- 2-column listing code table (line numbers right-aligned gray | Courier New code) -->
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Листинг 1 — Исходный код</w:t></w:r></w:p>
    <w:tbl>
      <w:tblPr><w:tblBorders><w:top w:val="single"/><w:bottom w:val="single"/></w:tblBorders></w:tblPr>
      <w:tr>
        <w:tc><w:p><w:pPr><w:jc w:val="right"/><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Courier New" w:hAnsi="Courier New"/><w:sz w:val="20"/><w:color w:val="888888"/></w:rPr><w:t>1</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Courier New" w:hAnsi="Courier New"/><w:sz w:val="20"/></w:rPr><w:t>func main() {}</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
    <w:p><w:pPr><w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:footerReference w:type="default" r:id="rIdFooter1"/>
    </w:sectPr></w:pPr></w:p>

    <!-- Section 2: Landscape page with wide table and rotated binding margins (top=30mm, bottom=15mm, left=20mm, right=20mm) -->
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Таблица 1 — Широкая сводная таблица</w:t></w:r></w:p>
    <w:tbl>
      <w:tblPr><w:tblBorders><w:top w:val="single"/><w:bottom w:val="single"/></w:tblBorders></w:tblPr>
      <w:tr><w:trPr><w:tblHeader/></w:trPr><w:tc><w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Показатель</w:t></w:r></w:p></w:tc></w:tr>
      <w:tr><w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Значение</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>
    <w:p><w:pPr><w:sectPr>
      <w:pgSz w:w="16838" w:h="11906" w:orient="landscape"/>
      <w:pgMar w:top="1701" w:right="1134" w:bottom="850" w:left="1134"/>
      <w:footerReference w:type="default" r:id="rIdFooter1"/>
    </w:sectPr></w:pPr></w:p>

    <!-- ЗАКЛЮЧЕНИЕ & СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ЗАКЛЮЧЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Работа завершена.</w:t></w:r></w:p>
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t></w:r></w:p>
    <w:p><w:r><w:t>1. Smith J. Software Engineering. — London, 2024.</w:t></w:r></w:p>
    <w:p><w:r><w:t>2. Иванов И. И. Методы анализа. — М.: Наука, 2025.</w:t></w:r></w:p>

    <!-- ПРИЛОЖЕНИЕ А (no separate title, immediately followed by Таблица А.1) and ПРИЛОЖЕНИЕ Б -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ПРИЛОЖЕНИЕ А</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Таблица А.1 — Справочные данные</w:t></w:r></w:p>
    <w:tbl>
      <w:tblPr><w:tblBorders><w:top w:val="single"/><w:bottom w:val="single"/></w:tblBorders></w:tblPr>
      <w:tr><w:trPr><w:tblHeader/></w:trPr><w:tc><w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Код</w:t></w:r></w:p></w:tc></w:tr>
      <w:tr><w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>01</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>

    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ПРИЛОЖЕНИЕ Б Дополнение</w:t></w:r></w:p>
    <w:p><w:r><w:t>Дополнительные сведения.</w:t></w:r></w:p>

    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:footerReference w:type="default" r:id="rIdFooter1"/>
    </w:sectPr>`

	extra := map[string]string{
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdFooter1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>
  <Relationship Id="rIdBadCoverFtr" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer_cover_bad.xml"/>
</Relationships>`,
		"word/footer_cover_bad.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:p><w:pPr><w:jc w:val="right"/></w:pPr><w:fldSimple w:instr=" PAGE "><w:r><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri"/><w:sz w:val="22"/></w:rPr><w:t>1</w:t></w:r></w:fldSimple></w:p>
</w:ftr>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
            xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
            xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">
  <w:body>` + body + `</w:body>
</w:document>`,
	}

	data := makeSyntheticDocx(t, "", extra)
	checker := NewChecker(docx.NewParser(domain.UploadLimits{}), WithPreloadedProfiles(map[string]*ProfileConfig{
		profile.Code: cfg,
	}))
	report, err := checker.Check(context.Background(), profile, data)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if report.Status != domain.GostStatusPassed || len(report.Issues) != 0 {
		for _, iss := range report.Issues {
			t.Logf("UNEXPECTED [%s/%s] ch=%v p=%v msg=%s exp=%v act=%v quote=%v",
				iss.Severity, iss.RuleCode, ptrStr(iss.Chapter), ptrInt(iss.ParagraphIndex), iss.Message, ptrStr(iss.Expected), ptrStr(iss.Actual), ptrStr(iss.Quote))
		}
		t.Fatalf("expected 0 issues on deep-audit no-false-positives doc, got status=%s errors=%d warnings=%d",
			report.Status, report.ErrorsCount, report.WarningsCount)
	}
}

func TestChecker_DeepAuditFixes_DetectsViolations(t *testing.T) {
	profile, cfg := loadBaseProfileForTest(t)

	numberingXML := `<?xml version="1.0" encoding="UTF-8"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="9">
    <w:lvl w:ilvl="0">
      <w:start w:val="1"/>
      <w:numFmt w:val="bullet"/>
      <w:lvlText w:val="` + "\uf0b7" + `"/>
      <w:pPr><w:ind w:left="1063" w:hanging="354"/></w:pPr>
    </w:lvl>
  </w:abstractNum>
  <w:num w:numId="9"><w:abstractNumId w:val="9"/></w:num>
</w:numbering>`

	body := `
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>ТИТУЛЬНЫЙ ЛИСТ</w:t></w:r></w:p>

    <!-- СОДЕРЖАНИЕ includes "Глава 1 Анализ" -> should NOT cause false TOC_COMPLETENESS -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СОДЕРЖАНИЕ</w:t></w:r></w:p>
    <w:sdt>
      <w:sdtPr><w:docPartObj><w:docPartGallery w:val="Table of Contents"/></w:docPartObj></w:sdtPr>
      <w:sdtContent>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ВВЕДЕНИЕ</w:t><w:tab/><w:t>2</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>Глава 1 Анализ</w:t><w:tab/><w:t>3</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>1.1 Подглава</w:t><w:tab/><w:t>3</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>2 Проектирование</w:t><w:tab/><w:t>4</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>1.2 Подраздел не на месте</w:t><w:tab/><w:t>4</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ЗАКЛЮЧЕНИЕ</w:t><w:tab/><w:t>5</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t><w:tab/><w:t>6</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ПРИЛОЖЕНИЕ А Таблицы</w:t><w:tab/><w:t>7</w:t></w:r></w:p>
        <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr><w:r><w:t>ПРИЛОЖЕНИЕ B Латиница</w:t><w:tab/><w:t>8</w:t></w:r></w:p>
      </w:sdtContent>
    </w:sdt>

    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ВВЕДЕНИЕ</w:t></w:r></w:p>
    <!-- Latin A.1 homoglyph reference to Cyrillic Таблица А.1 -->
    <w:p><w:r><w:t>См. рисунок 1.1, формулы (1) и (3), таблицу A.1 в приложении А и приложение B [1].</w:t></w:r></w:p>

    <w:p><w:pPr><w:pageBreakBefore/><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>Глава 1 Анализ</w:t></w:r></w:p>
    <w:p><w:pPr><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1.1 Подглава</w:t></w:r></w:p>
    <w:p><w:r><w:t>Список с PUA буллитом:</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="9"/></w:numPr></w:pPr><w:r><w:t>элемент с символом Symbol.</w:t></w:r></w:p>
    <w:p><m:oMathPara><m:oMath><m:r><m:t>a = 1</m:t></m:r></m:oMath></m:oMathPara><w:r><w:t> (1)</w:t></w:r></w:p>
    <w:p><m:oMathPara><m:oMath><m:r><m:t>b = 2</m:t></m:r></m:oMath></m:oMathPara><w:r><w:t> (3)</w:t></w:r></w:p>

    <w:p><w:pPr><w:pageBreakBefore/><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>2 Проектирование</w:t></w:r></w:p>
    <!-- Out-of-scope subsection 1.2 appearing after section 2 -->
    <w:p><w:pPr><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1.2 Подраздел не на месте</w:t></w:r></w:p>
    <!-- Figure 1.1 inside section 2 (wrong section number prefix) -->
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:drawing/></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Рисунок 1.1 — Неверный номер раздела</w:t></w:r></w:p>
    <w:p><w:pPr><w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:titlePg/>
      <w:footerReference w:type="default" r:id="rIdFooter1"/>
    </w:sectPr></w:pPr></w:p>

    <!-- Section 1 (unlinked empty footer -> missing page number in section 2!) -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ЗАКЛЮЧЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Выводы.</w:t></w:r></w:p>
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t></w:r></w:p>
    <w:p><w:r><w:t>1. Источник.</w:t></w:r></w:p>

    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ПРИЛОЖЕНИЕ А Таблицы</w:t></w:r></w:p>
    <w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Таблица А.1 — Данные</w:t></w:r></w:p>
    <w:tbl>
      <w:tblPr><w:tblBorders><w:top w:val="single"/><w:bottom w:val="single"/></w:tblBorders></w:tblPr>
      <w:tr><w:trPr><w:tblHeader/></w:trPr><w:tc><w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>Имя</w:t></w:r></w:p></w:tc></w:tr>
      <w:tr><w:tc><w:p><w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>1</w:t></w:r></w:p></w:tc></w:tr>
    </w:tbl>
    <!-- Mixed Cyrillic А -> Latin B -->
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ПРИЛОЖЕНИЕ B Латиница</w:t></w:r></w:p>

    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:footerReference w:type="default" r:id="rIdEmptyFtr"/>
    </w:sectPr>`

	extra := map[string]string{
		"word/numbering.xml": numberingXML,
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdFooter1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>
  <Relationship Id="rIdEmptyFtr" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer_empty.xml"/>
</Relationships>`,
		"word/footer_empty.xml": `<?xml version="1.0" encoding="UTF-8"?><w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:p/></w:ftr>`,
	}

	data := makeSyntheticDocx(t, body, extra)
	checker := NewChecker(docx.NewParser(domain.UploadLimits{}), WithPreloadedProfiles(map[string]*ProfileConfig{
		profile.Code: cfg,
	}))
	report, err := checker.Check(context.Background(), profile, data)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}

	gotCodes := make(map[string]int)
	var listMarkerActual string
	var xrefTableErrors, xrefTableWarnings int
	for _, iss := range report.Issues {
		gotCodes[iss.RuleCode]++
		if iss.RuleCode == "LIST_MARKERS" && iss.Actual != nil {
			listMarkerActual = *iss.Actual
		}
		if iss.RuleCode == "XREF_TABLES" {
			if iss.Severity == domain.SeverityError {
				xrefTableErrors++
			} else {
				xrefTableWarnings++
			}
		}
	}

	for _, want := range []string{
		"APPENDIX_FORMAT",
		"HEADING_SECTION_NUMBERING",
		"FIGURE_NUMBERING",
		"FORMULA_STYLE",
		"LIST_MARKERS",
		"PAGE_NUMBERING",
	} {
		if gotCodes[want] == 0 {
			t.Errorf("expected %s to trigger, got %+v", want, gotCodes)
		}
	}
	if gotCodes["TOC_COMPLETENESS"] > 0 {
		t.Errorf("Глава 1 in TOC should NOT trigger TOC_COMPLETENESS, got %+v", report.Issues)
	}
	if listMarkerActual != "•" {
		t.Errorf("expected Symbol PUA bullet normalized to '•', got %q", listMarkerActual)
	}
	if xrefTableErrors != 0 || xrefTableWarnings != 1 {
		t.Errorf("expected homoglyph table ref A.1->А.1 to emit 1 warning and 0 errors, got err=%d warn=%d", xrefTableErrors, xrefTableWarnings)
	}
}

func TestChecker_GroupedDrawingTextBoxCaptionsAndMenuItems(t *testing.T) {
	profile, cfg := loadBaseProfileForTest(t)

	// Covers Apple Pages / Word for Mac grouped drawing figures (<mc:AlternateContent><mc:Choice><w:drawing>...<w:txbxContent>)
	// and console/UI menu references ("при вводе пункта 6 выведена ошибка меню").
	body := `
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:t>ТИТУЛЬНЫЙ ЛИСТ</w:t></w:r></w:p>

    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ВВЕДЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>При вводе пункта 6 выведена ошибка меню, а при выборе пункта 3 программа завершила работу [1].</w:t></w:r></w:p>

    <w:p><w:pPr><w:pageBreakBefore/><w:keepNext/><w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>1 Алгоритм</w:t></w:r></w:p>
    <w:p><w:r><w:t>Схема главного меню показана на блок-схеме (рисунок 1), а схема расчёта — на схеме (рисунок 2).</w:t></w:r></w:p>

    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr>
      <w:r>
        <mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006">
          <mc:Choice Requires="wpg">
            <w:drawing>
              <wp:anchor xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">
                <a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
                  <a:graphicData>
                    <wpg:wgp xmlns:wpg="http://schemas.microsoft.com/office/word/2010/wordprocessingGroup">
                      <wps:wsp xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape">
                        <wps:txbx>
                          <w:txbxContent>
                            <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>Рисунок 1 — Блок-схема главного меню</w:t></w:r></w:p>
                          </w:txbxContent>
                        </wps:txbx>
                      </wps:wsp>
                    </wpg:wgp>
                  </a:graphicData>
                </a:graphic>
              </wp:anchor>
            </w:drawing>
          </mc:Choice>
          <mc:Fallback>
            <w:pict><w:txbxContent><w:p><w:r><w:t>Рисунок 1 — Блок-схема главного меню</w:t></w:r></w:p></w:txbxContent></w:pict>
          </mc:Fallback>
        </mc:AlternateContent>
      </w:r>
    </w:p>
    <w:p/>
    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr>
      <w:r>
        <mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006">
          <mc:Choice Requires="wpg">
            <w:drawing>
              <wp:anchor xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">
                <wps:txbx xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape">
                  <w:txbxContent>
                    <w:p><w:pPr><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="28"/><w:color w:val="000000"/></w:rPr><w:t>Рисунок 2 — Блок-схема расчёта</w:t></w:r></w:p>
                  </w:txbxContent>
                </wps:txbx>
              </wp:anchor>
            </w:drawing>
          </mc:Choice>
          <mc:Fallback>
            <w:pict><w:txbxContent><w:p><w:r><w:t>Рисунок 2 — Блок-схема расчёта</w:t></w:r></w:p></w:txbxContent></w:pict>
          </mc:Fallback>
        </mc:AlternateContent>
      </w:r>
    </w:p>

    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>ЗАКЛЮЧЕНИЕ</w:t></w:r></w:p>
    <w:p><w:r><w:t>Выводы.</w:t></w:r></w:p>
    <w:p><w:pPr><w:pageBreakBefore/><w:jc w:val="center"/><w:ind w:firstLine="0"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ</w:t></w:r></w:p>
    <w:p><w:r><w:t>1. ГОСТ 7.32-2017. Отчёт о НИР. — М.: Стандартинформ, 2017.</w:t></w:r></w:p>

    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:titlePg/>
      <w:footerReference w:type="default" r:id="rIdFooter1"/>
    </w:sectPr>`

	data := makeSyntheticDocx(t, body, nil)
	checker := NewChecker(docx.NewParser(domain.UploadLimits{}), WithPreloadedProfiles(map[string]*ProfileConfig{
		profile.Code: cfg,
	}))
	report, err := checker.Check(context.Background(), profile, data)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	for _, iss := range report.Issues {
		if iss.RuleCode == "XREF_FIGURES" || iss.RuleCode == "FIGURE_OBJECT_STYLE" || iss.RuleCode == "FIGURE_CAPTION_STYLE" || iss.RuleCode == "XREF_SECTIONS" {
			t.Errorf("unexpected issue [%s/%s] p=%v msg=%s act=%v",
				iss.Severity, iss.RuleCode, ptrInt(iss.ParagraphIndex), iss.Message, ptrStr(iss.Actual))
		}
	}
}

func ptrStr(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func ptrInt(p *int) int {
	if p == nil {
		return -1
	}
	return *p
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
