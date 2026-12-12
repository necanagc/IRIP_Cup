package gost

import (
	"backend-go/internal/domain"
	"fmt"
	"strings"
)

type bodyRule struct{}

func (bodyRule) Name() string { return "body_text" }

func (bodyRule) Check(ad *AnalyzedDocument, cfg *ProfileConfig, b *issueCollector) {
	bt := cfg.BodyText
	ignore := make(map[Zone]bool, len(bt.IgnoreZones))
	for _, z := range bt.IgnoreZones {
		ignore[Zone(z)] = true
	}

	consecutiveEmpty := 0
	for _, p := range ad.Doc.Paragraphs {
		zone := ad.ParaZone[p.Index]
		if ignore[zone] {
			consecutiveEmpty = 0
			continue
		}

		chap := ad.ParaChapter[p.Index]
		pIdx := paraIndexPtr(p)

		// Empty paragraphs rule
		if p.IsEmpty() {
			if !p.HasInlinePageBreak && !p.HasPageBreakBefore {
				consecutiveEmpty++
				if bt.EmptyParagraphs.Enabled && consecutiveEmpty == bt.EmptyParagraphs.MaxConsecutive+1 {
					b.add(domain.GostIssue{
						RuleCode:       bt.EmptyParagraphs.RuleCode,
						Severity:       bt.EmptyParagraphs.severity(),
						Message:        withGostRef("Обнаружено несколько пустых абзацев подряд", bt.EmptyParagraphs.GostRef),
						Chapter:        chap,
						Expected:       strPtr(fmt.Sprintf("не более %d пустых абзацев подряд", bt.EmptyParagraphs.MaxConsecutive)),
						Actual:         strPtr(fmt.Sprintf("%d и более подряд", consecutiveEmpty)),
						ParagraphIndex: pIdx,
					}, true)
				}
			} else {
				consecutiveEmpty = 0
			}
			continue
		}
		consecutiveEmpty = 0

		q := makeQuote(p.Text)
		runs := nonEmptyRuns(p)

		// Font family / size / color
		badFont, badSize, hasBadSize, badColor := checkParagraphRunTypography(
			p,
			bt.FontFamily.Allowed,
			bt.FontSize.MinPT, bt.FontSize.MaxPT, bt.FontSize.TolerancePT,
			bt.FontColor.AllowedHex,
		)

		if bt.FontFamily.Enabled && badFont != "" {
			b.add(domain.GostIssue{
				RuleCode:       bt.FontFamily.RuleCode,
				Severity:       bt.FontFamily.severity(),
				Message:        withGostRef("Шрифт основного текста не соответствует стандарту", bt.FontFamily.GostRef),
				Chapter:        chap,
				Quote:          q,
				Expected:       strPtr(strings.Join(bt.FontFamily.Allowed, ", ")),
				Actual:         strPtr(badFont),
				ParagraphIndex: pIdx,
			}, true)
		}

		if bt.FontSize.Enabled && hasBadSize {
			b.add(domain.GostIssue{
				RuleCode:       bt.FontSize.RuleCode,
				Severity:       bt.FontSize.severity(),
				Message:        withGostRef("Размер шрифта основного текста не соответствует стандарту", bt.FontSize.GostRef),
				Chapter:        chap,
				Quote:          q,
				Expected:       strPtr(formatPTRange(bt.FontSize.MinPT, bt.FontSize.MaxPT)),
				Actual:         strPtr(formatPT(badSize)),
				ParagraphIndex: pIdx,
			}, true)
		}

		if bt.FontColor.Enabled && badColor != "" {
			b.add(domain.GostIssue{
				RuleCode:       bt.FontColor.RuleCode,
				Severity:       bt.FontColor.severity(),
				Message:        withGostRef("Цвет шрифта основного текста должен быть чёрным", bt.FontColor.GostRef),
				Chapter:        chap,
				Quote:          q,
				Expected:       strPtr("чёрный (#000000)"),
				Actual:         strPtr("#" + badColor),
				ParagraphIndex: pIdx,
			}, true)
		}

		// Line spacing
		if bt.LineSpacing.Enabled && !approxEqual(p.Style.LineSpacing, bt.LineSpacing.Expected, bt.LineSpacing.Tolerance) {
			b.add(domain.GostIssue{
				RuleCode:       bt.LineSpacing.RuleCode,
				Severity:       bt.LineSpacing.severity(),
				Message:        withGostRef("Неверный межстрочный интервал основного текста", bt.LineSpacing.GostRef),
				Chapter:        chap,
				Quote:          q,
				Expected:       strPtr(fmt.Sprintf("%.2f", bt.LineSpacing.Expected)),
				Actual:         strPtr(fmt.Sprintf("%.2f", p.Style.LineSpacing)),
				ParagraphIndex: pIdx,
			}, true)
		}

		// Alignment
		if bt.Alignment.Enabled && !containsStr(bt.Alignment.Allowed, p.Style.Alignment) {
			expLabels := make([]string, 0, len(bt.Alignment.Allowed))
			for _, a := range bt.Alignment.Allowed {
				expLabels = append(expLabels, alignLabel(a))
			}
			b.add(domain.GostIssue{
				RuleCode:       bt.Alignment.RuleCode,
				Severity:       bt.Alignment.severity(),
				Message:        withGostRef("Неверное выравнивание основного текста", bt.Alignment.GostRef),
				Chapter:        chap,
				Quote:          q,
				Expected:       strPtr(strings.Join(expLabels, ", ")),
				Actual:         strPtr(alignLabel(p.Style.Alignment)),
				ParagraphIndex: pIdx,
			}, true)
		}

		// First-line indent
		if bt.FirstLineIndent.Enabled && !approxEqual(p.Style.FirstLineIndentCM, bt.FirstLineIndent.ExpectedCM, bt.FirstLineIndent.ToleranceCM) {
			b.add(domain.GostIssue{
				RuleCode:       bt.FirstLineIndent.RuleCode,
				Severity:       bt.FirstLineIndent.severity(),
				Message:        withGostRef("Неверный абзацный отступ первой строки", bt.FirstLineIndent.GostRef),
				Chapter:        chap,
				Quote:          q,
				Expected:       strPtr(formatCM(bt.FirstLineIndent.ExpectedCM)),
				Actual:         strPtr(formatCM(p.Style.FirstLineIndentCM)),
				ParagraphIndex: pIdx,
			}, true)
		}

		// Side indents
		if bt.SideIndents.Enabled {
			if !approxEqual(p.Style.LeftIndentCM, bt.SideIndents.LeftCM, bt.SideIndents.ToleranceCM) ||
				!approxEqual(p.Style.RightIndentCM, bt.SideIndents.RightCM, bt.SideIndents.ToleranceCM) {
				b.add(domain.GostIssue{
					RuleCode:       bt.SideIndents.RuleCode,
					Severity:       bt.SideIndents.severity(),
					Message:        withGostRef("Основной текст не должен иметь дополнительных отступов слева или справа", bt.SideIndents.GostRef),
					Chapter:        chap,
					Quote:          q,
					Expected:       strPtr(fmt.Sprintf("слева %s, справа %s", formatCM(bt.SideIndents.LeftCM), formatCM(bt.SideIndents.RightCM))),
					Actual:         strPtr(fmt.Sprintf("слева %s, справа %s", formatCM(p.Style.LeftIndentCM), formatCM(p.Style.RightIndentCM))),
					ParagraphIndex: pIdx,
				}, true)
			}
		}

		// Paragraph spacing before/after
		if bt.ParagraphSpacing.Enabled {
			if !approxEqual(p.Style.SpaceBeforePT, bt.ParagraphSpacing.BeforePT, bt.ParagraphSpacing.TolerancePT) ||
				!approxEqual(p.Style.SpaceAfterPT, bt.ParagraphSpacing.AfterPT, bt.ParagraphSpacing.TolerancePT) {
				b.add(domain.GostIssue{
					RuleCode:       bt.ParagraphSpacing.RuleCode,
					Severity:       bt.ParagraphSpacing.severity(),
					Message:        withGostRef("Интервалы до и после абзаца основного текста должны быть равны 0 пт", bt.ParagraphSpacing.GostRef),
					Chapter:        chap,
					Quote:          q,
					Expected:       strPtr(fmt.Sprintf("до %s, после %s", formatPT(bt.ParagraphSpacing.BeforePT), formatPT(bt.ParagraphSpacing.AfterPT))),
					Actual:         strPtr(fmt.Sprintf("до %s, после %s", formatPT(p.Style.SpaceBeforePT), formatPT(p.Style.SpaceAfterPT))),
					ParagraphIndex: pIdx,
				}, true)
			}
		}

		// Bold / italic / underline checks in body runs (ignore punctuation-only runs created by Word edits).
		var hasBold, hasItalic, hasUnderline bool
		for _, r := range runs {
			if !hasLettersOrDigits(r.Text) {
				continue
			}
			if r.Style.Bold {
				hasBold = true
			}
			if r.Style.Italic && !hasOnlyLatinLetters(r.Text) {
				hasItalic = true
			}
			if r.Style.Underline && !r.IsHyperlink {
				hasUnderline = true
			}
		}

		if bt.BoldInBody.Enabled && hasBold {
			b.add(domain.GostIssue{
				RuleCode:       bt.BoldInBody.RuleCode,
				Severity:       bt.BoldInBody.severity(),
				Message:        withGostRef("Не рекомендуется использовать полужирное начертание в основном тексте", bt.BoldInBody.GostRef),
				Chapter:        chap,
				Quote:          q,
				Expected:       strPtr("обычное начертание"),
				Actual:         strPtr("полужирный фрагмент"),
				ParagraphIndex: pIdx,
			}, true)
		}

		if bt.ItalicInBody.Enabled && hasItalic {
			b.add(domain.GostIssue{
				RuleCode:       bt.ItalicInBody.RuleCode,
				Severity:       bt.ItalicInBody.severity(),
				Message:        withGostRef("Обнаружен курсив в основном тексте (допускается только для латинских терминов и отдельных обозначений)", bt.ItalicInBody.GostRef),
				Chapter:        chap,
				Quote:          q,
				Expected:       strPtr("обычное начертание"),
				Actual:         strPtr("курсивный фрагмент"),
				ParagraphIndex: pIdx,
			}, true)
		}

		if bt.UnderlineInBody.Enabled && hasUnderline {
			b.add(domain.GostIssue{
				RuleCode:       bt.UnderlineInBody.RuleCode,
				Severity:       bt.UnderlineInBody.severity(),
				Message:        withGostRef("Подчёркивание в основном тексте запрещено", bt.UnderlineInBody.GostRef),
				Chapter:        chap,
				Quote:          q,
				Expected:       strPtr("без подчёркивания"),
				Actual:         strPtr("подчёркнутый текст"),
				ParagraphIndex: pIdx,
			}, true)
		}
	}
}
