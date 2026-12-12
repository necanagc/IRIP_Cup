package gost

import (
	"backend-go/internal/domain"
	"fmt"
	"strings"
)

type tablesRule struct{}

func (tablesRule) Name() string { return "tables" }

func (tablesRule) Check(ad *AnalyzedDocument, cfg *ProfileConfig, b *issueCollector) {
	tc := cfg.Tables
	captions := make([]*ParsedCaption, 0, len(ad.Tables))

	for tblIdx, ti := range ad.Tables {
		tbl := ti.Table
		if tbl == nil {
			continue
		}
		hasNextContinuation := tblIdx+1 < len(ad.Tables) && ad.Tables[tblIdx+1].IsContinuation

		var anchorIdx *int
		var anchorQuote *string
		if ti.Caption != nil && ti.Caption.Paragraph != nil {
			anchorIdx = paraIndexPtr(ti.Caption.Paragraph)
			anchorQuote = makeQuote(ti.Caption.Paragraph.Text)
		} else if ti.ContinuationPara != nil {
			anchorIdx = paraIndexPtr(ti.ContinuationPara)
			anchorQuote = makeQuote(ti.ContinuationPara.Text)
		} else if len(tbl.Rows) > 0 && len(tbl.Rows[0].Cells) > 0 {
			anchorQuote = makeQuote(tbl.Rows[0].Cells[0].Text)
		}

		// 7.1 Caption presence & style (skip for continuation tables preceded by "Продолжение/Окончание таблицы N")
		if tc.CaptionStyle.Enabled && !ti.IsContinuation {
			if tc.CaptionStyle.RequireCaption && ti.Caption == nil {
				b.add(domain.GostIssue{
					RuleCode:       tc.CaptionStyle.RuleCode,
					Severity:       tc.CaptionStyle.severity(),
					Message:        withGostRef("Над таблицей отсутствует подпись вида «Таблица N — Наименование»", tc.CaptionStyle.GostRef),
					Chapter:        ti.Chapter,
					Quote:          anchorQuote,
					Expected:       strPtr("Таблица N — Наименование"),
					Actual:         strPtr("подпись не найдена"),
					ParagraphIndex: anchorIdx,
				}, false)
			} else if ti.Caption != nil {
				checkCaptionStyle(tc.CaptionStyle, "таблицы", ti.Caption, b)
			}
		}

		if ti.Caption != nil && !ti.IsContinuation {
			captions = append(captions, ti.Caption)
		}

		// 7.3 Borders
		if tc.Borders.Enabled {
			br := tc.Borders
			// Per GOST 7.32-2017 §6.6.6:
			// - Top and bottom borders frame the table (bottom may be omitted on split first part,
			//   top may be omitted on headerless continuation).
			// - Left and right outer borders are explicitly optional ("Допускается не ограничивать таблицы слева и справа линиями").
			outerOK := (tbl.Borders.Top || ti.IsContinuation) &&
				(tbl.Borders.Bottom || hasNextContinuation)
			if br.RequireOuterBorders && !outerOK {
				b.add(domain.GostIssue{
					RuleCode:       br.RuleCode,
					Severity:       br.severity(),
					Message:        withGostRef("Таблица должна быть ограничена внешними горизонтальными линиями сверху и снизу", br.GostRef),
					Chapter:        ti.Chapter,
					Quote:          anchorQuote,
					Expected:       strPtr("внешние границы сверху и снизу (левая и правая допускаются без линий)"),
					Actual:         strPtr("отсутствуют внешние границы"),
					ParagraphIndex: anchorIdx,
				}, false)
			}
			if br.ForbidDiagonalBorders && tbl.Borders.HasDiagonal() {
				b.add(domain.GostIssue{
					RuleCode:       br.RuleCode,
					Severity:       br.severity(),
					Message:        withGostRef("Разделять заголовки и подзаголовки боковика и граф диагональными линиями не допускается", br.GostRef),
					Chapter:        ti.Chapter,
					Quote:          anchorQuote,
					Expected:       strPtr("без диагональных границ"),
					Actual:         strPtr("обнаружена диагональная линия в ячейке"),
					ParagraphIndex: anchorIdx,
				}, false)
			}
		}

		// 7.4 Cell typography
		if tc.CellTypography.Enabled {
			checkTableCells(tc.CellTypography, ti, anchorIdx, b)
		}

		// 7.5 Repeat header for long tables
		if tc.RepeatHeader.Enabled && len(tbl.Rows) >= tc.RepeatHeader.MinRowsToCheck && !tbl.HasRepeatHeader {
			b.add(domain.GostIssue{
				RuleCode:       tc.RepeatHeader.RuleCode,
				Severity:       tc.RepeatHeader.severity(),
				Message:        withGostRef(fmt.Sprintf("В длинной таблице (%d строк) рекомендуется включить повторение строки заголовков на каждой странице", len(tbl.Rows)), tc.RepeatHeader.GostRef),
				Chapter:        ti.Chapter,
				Quote:          anchorQuote,
				Expected:       strPtr("повторять строку заголовков (w:tblHeader)"),
				Actual:         strPtr("повтор заголовков не включён"),
				ParagraphIndex: anchorIdx,
			}, false)
		}
	}

	// 7.2 Numbering
	checkObjectNumberingSequence(tc.Numbering, "таблиц", captions, b)
}

func checkTableCells(r TableCellTypographyRule, ti *TableInfo, anchorIdx *int, b *issueCollector) {
	reportedFont := false
	reportedSize := false
	reportedColor := false
	reportedSpacing := false
	reportedIndent := false
	reportedHeaderAlign := false
	reportedHeaderDot := false

	for rowIdx, row := range ti.Table.Rows {
		isHeaderRow := row.IsHeader || (!ti.IsContinuation && rowIdx == 0)
		for _, cell := range row.Cells {
			for _, p := range cell.Paragraphs {
				if p.IsEmpty() {
					continue
				}
				q := makeQuote(p.Text)

				badFont, badSize, hasBadSize, badColor := checkParagraphRunTypography(
					p, r.AllowedFontFamilies, r.FontSizeMinPT, r.FontSizeMaxPT, r.FontSizeTolerancePT, r.AllowedColorHex,
				)
				if !reportedFont && badFont != "" {
					reportedFont = true
					b.add(domain.GostIssue{
						RuleCode: r.RuleCode, Severity: r.severity(),
						Message:  withGostRef("Неверный шрифт внутри ячеек таблицы", r.GostRef),
						Chapter:  ti.Chapter, Quote: q, Expected: strPtr(strings.Join(r.AllowedFontFamilies, ", ")), Actual: strPtr(badFont), ParagraphIndex: anchorIdx,
					}, true)
				}
				if !reportedSize && hasBadSize {
					reportedSize = true
					b.add(domain.GostIssue{
						RuleCode: r.RuleCode, Severity: r.severity(),
						Message:  withGostRef("Размер шрифта в ячейках таблицы выходит за допустимые пределы", r.GostRef),
						Chapter:  ti.Chapter, Quote: q, Expected: strPtr(formatPTRange(r.FontSizeMinPT, r.FontSizeMaxPT)), Actual: strPtr(formatPT(badSize)), ParagraphIndex: anchorIdx,
					}, true)
				}
				if !reportedColor && badColor != "" {
					reportedColor = true
					b.add(domain.GostIssue{
						RuleCode: r.RuleCode, Severity: r.severity(),
						Message:  withGostRef("Неверный цвет шрифта в ячейках таблицы", r.GostRef),
						Chapter:  ti.Chapter, Quote: q, Expected: strPtr("чёрный (#000000)"), Actual: strPtr("#" + badColor), ParagraphIndex: anchorIdx,
					}, true)
				}
				if !reportedSpacing && !inRange(p.Style.LineSpacing, r.LineSpacingMin, r.LineSpacingMax, r.LineSpacingTolerance) {
					reportedSpacing = true
					b.add(domain.GostIssue{
						RuleCode: r.RuleCode, Severity: r.severity(),
						Message:  withGostRef("Неверный межстрочный интервал в ячейках таблицы", r.GostRef),
						Chapter:  ti.Chapter, Quote: q,
						Expected: strPtr(fmt.Sprintf("%.1f–%.1f", r.LineSpacingMin, r.LineSpacingMax)),
						Actual:   strPtr(fmt.Sprintf("%.2f", p.Style.LineSpacing)), ParagraphIndex: anchorIdx,
					}, true)
				}
				if !reportedIndent && !approxEqual(p.Style.FirstLineIndentCM, r.FirstLineIndentCM, r.FirstLineIndentToleranceCM) {
					reportedIndent = true
					b.add(domain.GostIssue{
						RuleCode: r.RuleCode, Severity: r.severity(),
						Message:  withGostRef("В ячейках таблицы абзацный отступ должен быть равен 0 см", r.GostRef),
						Chapter:  ti.Chapter, Quote: q, Expected: strPtr(formatCM(r.FirstLineIndentCM)), Actual: strPtr(formatCM(p.Style.FirstLineIndentCM)), ParagraphIndex: anchorIdx,
					}, true)
				}
				if isHeaderRow {
					if !reportedHeaderAlign && r.HeaderAlignment != "" && p.Style.Alignment != r.HeaderAlignment {
						reportedHeaderAlign = true
						b.add(domain.GostIssue{
							RuleCode: r.RuleCode, Severity: r.severity(),
							Message:  withGostRef("Заголовки граф таблицы рекомендуется выравнивать по центру", r.GostRef),
							Chapter:  ti.Chapter, Quote: q, Expected: strPtr(alignLabel(r.HeaderAlignment)), Actual: strPtr(alignLabel(p.Style.Alignment)), ParagraphIndex: anchorIdx,
						}, true)
					}
					if !reportedHeaderDot && r.ForbidTrailingDotInHeaders && hasTrailingPeriodNotAbbrev(p.Text) {
						reportedHeaderDot = true
						b.add(domain.GostIssue{
							RuleCode: r.RuleCode, Severity: r.severity(),
							Message:  withGostRef("В конце заголовков граф таблицы точка не ставится", r.GostRef),
							Chapter:  ti.Chapter, Quote: q, Expected: strPtr("без точки в конце"), Actual: strPtr(strings.TrimSpace(p.Text)), ParagraphIndex: anchorIdx,
						}, true)
					}
				}
			}
		}
	}
}
