package gost

import (
	"backend-go/internal/docx"
	"backend-go/internal/domain"
	"fmt"
	"strings"
)

type listingsRule struct{}

func (listingsRule) Name() string { return "listings" }

func (listingsRule) Check(ad *AnalyzedDocument, cfg *ProfileConfig, b *issueCollector) {
	lc := cfg.Listings
	captions := make([]*ParsedCaption, 0, len(ad.Listings))

	for _, lst := range ad.Listings {
		// 8.1 Caption style (skip for continuation listings like "Продолжение Листинга А.1")
		if lst.Caption != nil && !lst.IsContinuation {
			checkCaptionStyle(lc.CaptionStyle, "листинга", lst.Caption, b)
			captions = append(captions, lst.Caption)
		}

		// 8.3 Code style
		if lc.CodeStyle.Enabled {
			var codeParas []*docx.Paragraph
			if len(lst.CodeParas) > 0 {
				codeParas = lst.CodeParas
			} else if lst.CodeTable != nil {
				startCol := 0
				if isTwoColumnLineNumberTable(lst.CodeTable) {
					startCol = 1
				}
				for _, row := range lst.CodeTable.Rows {
					for ci := startCol; ci < len(row.Cells); ci++ {
						codeParas = append(codeParas, row.Cells[ci].Paragraphs...)
					}
				}
			}
			checkListingCodeStyle(lc.CodeStyle, lst, codeParas, b)
		}
	}

	// 8.2 Numbering
	checkObjectNumberingSequence(lc.Numbering, "листингов", captions, b)
}

func isTwoColumnLineNumberTable(tbl *docx.Table) bool {
	if tbl == nil || len(tbl.Rows) == 0 {
		return false
	}
	hasAnyDigit := false
	for _, r := range tbl.Rows {
		if len(r.Cells) != 2 {
			return false
		}
		for _, tok := range strings.Fields(r.Cells[0].Text) {
			if !reDigitsOnly.MatchString(tok) {
				return false
			}
			hasAnyDigit = true
		}
	}
	return hasAnyDigit
}

func checkListingCodeStyle(r ListingCodeRule, lst *ListingInfo, paras []*docx.Paragraph, b *issueCollector) {
	if len(paras) == 0 {
		return
	}
	var anchorIdx *int
	if lst.Caption != nil && lst.Caption.Paragraph != nil {
		anchorIdx = paraIndexPtr(lst.Caption.Paragraph)
	} else if lst.ContinuationPara != nil {
		anchorIdx = paraIndexPtr(lst.ContinuationPara)
	}

	reportedFont := false
	reportedSize := false
	reportedColor := false
	reportedSpacing := false
	reportedAlign := false
	reportedIndent := false

	for _, p := range paras {
		if p.IsEmpty() {
			continue
		}
		pIdx := paraIndexPtr(p)
		if pIdx == nil {
			pIdx = anchorIdx
		}
		q := makeQuote(p.Text)

		badFont, badSize, hasBadSize, badColor := checkParagraphRunTypography(
			p, r.AllowedFontFamilies, r.FontSizeMinPT, r.FontSizeMaxPT, r.FontSizeTolerancePT, r.AllowedColorHex,
		)
		if !reportedFont && badFont != "" {
			reportedFont = true
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode, Severity: r.severity(),
				Message:  withGostRef("Код в листинге должен быть оформлен моноширинным шрифтом", r.GostRef),
				Chapter:  lst.Chapter, Quote: q, Expected: strPtr(strings.Join(r.AllowedFontFamilies, ", ")), Actual: strPtr(badFont), ParagraphIndex: pIdx,
			}, true)
		}
		if !reportedSize && hasBadSize {
			reportedSize = true
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode, Severity: r.severity(),
				Message:  withGostRef("Неверный размер шрифта кода в листинге", r.GostRef),
				Chapter:  lst.Chapter, Quote: q, Expected: strPtr(formatPTRange(r.FontSizeMinPT, r.FontSizeMaxPT)), Actual: strPtr(formatPT(badSize)), ParagraphIndex: pIdx,
			}, true)
		}
		if !reportedColor && badColor != "" {
			reportedColor = true
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode, Severity: r.severity(),
				Message:  withGostRef("Код в листинге должен быть чёрного цвета (удалите цветную подсветку синтаксиса из IDE)", r.GostRef),
				Chapter:  lst.Chapter, Quote: q, Expected: strPtr("чёрный (#000000)"), Actual: strPtr("#" + badColor), ParagraphIndex: pIdx,
			}, true)
		}
		if !reportedSpacing && !approxEqual(p.Style.LineSpacing, r.LineSpacingExpected, r.LineSpacingTolerance) {
			reportedSpacing = true
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode, Severity: r.severity(),
				Message:  withGostRef("Межстрочный интервал в листинге должен быть одинарным", r.GostRef),
				Chapter:  lst.Chapter, Quote: q, Expected: strPtr(fmt.Sprintf("%.1f", r.LineSpacingExpected)), Actual: strPtr(fmt.Sprintf("%.2f", p.Style.LineSpacing)), ParagraphIndex: pIdx,
			}, true)
		}
		if !reportedAlign && r.Alignment != "" && p.Style.Alignment != r.Alignment {
			reportedAlign = true
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode, Severity: r.severity(),
				Message:  withGostRef("Текст кода в листинге должен быть выровнен по левому краю", r.GostRef),
				Chapter:  lst.Chapter, Quote: q, Expected: strPtr(alignLabel(r.Alignment)), Actual: strPtr(alignLabel(p.Style.Alignment)), ParagraphIndex: pIdx,
			}, true)
		}
		if !reportedIndent && !approxEqual(p.Style.FirstLineIndentCM, r.FirstLineIndentCM, r.FirstLineIndentToleranceCM) {
			reportedIndent = true
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode, Severity: r.severity(),
				Message:  withGostRef("Строки листинга не должны иметь абзацного отступа первой строки", r.GostRef),
				Chapter:  lst.Chapter, Quote: q, Expected: strPtr(formatCM(r.FirstLineIndentCM)), Actual: strPtr(formatCM(p.Style.FirstLineIndentCM)), ParagraphIndex: pIdx,
			}, true)
		}
	}
}
