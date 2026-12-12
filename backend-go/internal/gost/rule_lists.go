package gost

import (
	"backend-go/internal/domain"
	"fmt"
	"strings"
)

type listsRule struct{}

func (listsRule) Name() string { return "lists" }

func (listsRule) Check(ad *AnalyzedDocument, cfg *ProfileConfig, b *issueCollector) {
	lc := cfg.Lists
	if len(ad.ListGroups) == 0 {
		return
	}

	for _, grp := range ad.ListGroups {
		if len(grp.Items) == 0 {
			continue
		}

		// 10.4 Punctuation before list (intro paragraph must end with ":")
		if lc.Punctuation.Enabled && lc.Punctuation.RequireColonBeforeList && grp.IntroPara != nil {
			introText := strings.TrimSpace(grp.IntroPara.Text)
			if introText != "" && !strings.HasSuffix(introText, ":") {
				b.add(domain.GostIssue{
					RuleCode:       lc.Punctuation.RuleCode,
					Severity:       lc.Punctuation.severity(),
					Message:        withGostRef("Перед перечислением (списком) в вводном абзаце рекомендуется ставить двоеточие", lc.Punctuation.GostRef),
					Chapter:        grp.Chapter,
					Quote:          makeQuote(introText),
					Expected:       strPtr("заканчивается двоеточием «:»"),
					Actual:         strPtr("нет двоеточия перед списком"),
					ParagraphIndex: paraIndexPtr(grp.IntroPara),
				}, true)
			}
		}

		for idx, item := range grp.Items {
			p := item.Paragraph
			q := makeQuote(p.Text)
			pIdx := paraIndexPtr(p)

			// 10.1 Markers
			if lc.Markers.Enabled {
				mr := lc.Markers
				if !item.IsOrdered {
					normMarker, displayMarker := normalizeUnorderedMarker(item.Marker)
					if containsStr(mr.ForbiddenMarkers, normMarker) || (len(mr.AllowedUnordered) > 0 && !containsStr(mr.AllowedUnordered, normMarker)) {
						b.add(domain.GostIssue{
							RuleCode:       mr.RuleCode,
							Severity:       mr.severity(),
							Message:        withGostRef("Недопустимый маркер маркированного списка (используйте дефис или тире)", mr.GostRef),
							Chapter:        grp.Chapter,
							Quote:          q,
							Expected:       strPtr(strings.Join(mr.AllowedUnordered, ", ")),
							Actual:         strPtr(displayMarker),
							ParagraphIndex: pIdx,
						}, true)
					}
				} else {
					if item.OrderedKind == "arabic_dot" && mr.ForbidArabicDotInBodyList {
						b.add(domain.GostIssue{
							RuleCode:       mr.RuleCode,
							Severity:       mr.severity(),
							Message:        withGostRef("Внутри текстовых перечислений используйте скобку «1)» или «а)» вместо точки «1.»", mr.GostRef),
							Chapter:        grp.Chapter,
							Quote:          q,
							Expected:       strPtr("1) или а)"),
							Actual:         strPtr(item.Marker),
							ParagraphIndex: pIdx,
						}, true)
					} else if item.OrderedKind == "cyrillic_letter_paren" && item.OrderedLetter != "" && containsStr(mr.ForbiddenCyrillicLetters, item.OrderedLetter) {
						b.add(domain.GostIssue{
							RuleCode:       mr.RuleCode,
							Severity:       mr.severity(),
							Message:        withGostRef(fmt.Sprintf("Буква «%s» запрещена ГОСТ для буквенной нумерации перечислений", item.OrderedLetter), mr.GostRef),
							Chapter:        grp.Chapter,
							Quote:          q,
							Expected:       strPtr("исключить буквы: " + strings.Join(mr.ForbiddenCyrillicLetters, ", ")),
							Actual:         strPtr(item.Marker),
							ParagraphIndex: pIdx,
						}, true)
					} else if len(mr.AllowedOrderedPatterns) > 0 && !containsStr(mr.AllowedOrderedPatterns, item.OrderedKind) {
						b.add(domain.GostIssue{
							RuleCode:       mr.RuleCode,
							Severity:       mr.severity(),
							Message:        withGostRef("Недопустимый формат нумерации списка", mr.GostRef),
							Chapter:        grp.Chapter,
							Quote:          q,
							Expected:       strPtr("а), б), в) или 1), 2), 3)"),
							Actual:         strPtr(item.Marker),
							ParagraphIndex: pIdx,
						}, true)
					}
				}
			}

			// 10.2 Visual indent of list marker
			// Per GOST 7.32 §6.4.6, top-level items align with the paragraph indent (1.25 cm),
			// while nested sub-items (Level > 0) are shifted further right (>= 1.25 cm).
			if lc.Indent.Enabled && item.HasIndentInfo {
				ir := lc.Indent
				indentBad := false
				expectedDesc := formatCM(ir.FirstLineIndentCM)
				if item.Level > 0 {
					indentBad = item.VisualIndent < ir.FirstLineIndentCM-ir.ToleranceCM-1e-9
					expectedDesc = "не менее " + formatCM(ir.FirstLineIndentCM)
				} else {
					indentBad = !approxEqual(item.VisualIndent, ir.FirstLineIndentCM, ir.ToleranceCM)
				}
				if indentBad {
					b.add(domain.GostIssue{
						RuleCode:       ir.RuleCode,
						Severity:       ir.severity(),
						Message:        withGostRef("Неверный абзацный отступ маркера списка", ir.GostRef),
						Chapter:        grp.Chapter,
						Quote:          q,
						Expected:       strPtr(expectedDesc),
						Actual:         strPtr(formatCM(item.VisualIndent)),
						ParagraphIndex: pIdx,
					}, true)
				}
			}

			// 10.3 Typography
			if lc.Typography.Enabled {
				tr := lc.Typography
				badFont, badSize, hasBadSize, badColor := checkParagraphRunTypography(
					p, tr.AllowedFontFamilies, tr.FontSizeMinPT, tr.FontSizeMaxPT, tr.FontSizeTolerancePT, tr.AllowedColorHex,
				)
				if badFont != "" {
					b.add(domain.GostIssue{
						RuleCode: tr.RuleCode, Severity: tr.severity(),
						Message:  withGostRef("Неверный шрифт элемента списка", tr.GostRef),
						Chapter:  grp.Chapter, Quote: q, Expected: strPtr(strings.Join(tr.AllowedFontFamilies, ", ")), Actual: strPtr(badFont), ParagraphIndex: pIdx,
					}, true)
				}
				if hasBadSize {
					b.add(domain.GostIssue{
						RuleCode: tr.RuleCode, Severity: tr.severity(),
						Message:  withGostRef("Неверный размер шрифта элемента списка", tr.GostRef),
						Chapter:  grp.Chapter, Quote: q, Expected: strPtr(formatPTRange(tr.FontSizeMinPT, tr.FontSizeMaxPT)), Actual: strPtr(formatPT(badSize)), ParagraphIndex: pIdx,
					}, true)
				}
				if badColor != "" {
					b.add(domain.GostIssue{
						RuleCode: tr.RuleCode, Severity: tr.severity(),
						Message:  withGostRef("Неверный цвет шрифта элемента списка", tr.GostRef),
						Chapter:  grp.Chapter, Quote: q, Expected: strPtr("чёрный (#000000)"), Actual: strPtr("#" + badColor), ParagraphIndex: pIdx,
					}, true)
				}
				if !approxEqual(p.Style.LineSpacing, tr.LineSpacingExpected, tr.LineSpacingTolerance) {
					b.add(domain.GostIssue{
						RuleCode: tr.RuleCode, Severity: tr.severity(),
						Message:  withGostRef("Неверный межстрочный интервал в списке", tr.GostRef),
						Chapter:  grp.Chapter, Quote: q, Expected: strPtr(fmt.Sprintf("%.2f", tr.LineSpacingExpected)), Actual: strPtr(fmt.Sprintf("%.2f", p.Style.LineSpacing)), ParagraphIndex: pIdx,
					}, true)
				}
			}

			// 10.4 Item ending punctuation
			if lc.Punctuation.Enabled {
				pr := lc.Punctuation
				trimmed := strings.TrimSpace(p.Text)
				if trimmed == "" {
					continue
				}
				isLast := idx == len(grp.Items)-1
				if isLast {
					if pr.RequirePeriodOnLastItem && !endsWithSentencePeriod(trimmed) {
						b.add(domain.GostIssue{
							RuleCode:       pr.RuleCode,
							Severity:       pr.severity(),
							Message:        withGostRef("В конце последнего пункта списка должна стоять точка", pr.GostRef),
							Chapter:        grp.Chapter,
							Quote:          q,
							Expected:       strPtr("точка «.» в конце"),
							Actual:         strPtr("нет точки в конце пункта"),
							ParagraphIndex: pIdx,
						}, true)
					}
				} else if len(pr.AllowedItemEndings) > 0 {
					matched := false
					for _, suf := range pr.AllowedItemEndings {
						if strings.HasSuffix(trimmed, suf) {
							matched = true
							break
						}
					}
					// Allow ":" when introducing a nested sub-list, and "." for full-sentence capitalized items (GOST 6.4.6).
					if !matched && strings.HasSuffix(trimmed, ":") && grp.Items[idx+1].Level > item.Level {
						matched = true
					}
					if !matched && endsWithSentencePeriod(trimmed) && firstLetterIsUpper(stripListMarker(trimmed, item)) {
						matched = true
					}
					if !matched {
						b.add(domain.GostIssue{
							RuleCode:       pr.RuleCode,
							Severity:       pr.severity(),
							Message:        withGostRef("В конце промежуточных пунктов списка должна стоять точка с запятой или запятая", pr.GostRef),
							Chapter:        grp.Chapter,
							Quote:          q,
							Expected:       strPtr(strings.Join(pr.AllowedItemEndings, " или ")),
							Actual:         strPtr("некорректный знак препинания в конце"),
							ParagraphIndex: pIdx,
						}, true)
					}
				}
			}
		}
	}
}

func stripListMarker(trimmed string, item *ListItemInfo) string {
	if item == nil || item.IsWordList || item.Marker == "" {
		return trimmed
	}
	return strings.TrimSpace(strings.TrimPrefix(trimmed, item.Marker))
}

// normalizeUnorderedMarker maps visually equivalent Unicode dashes and MS Word Symbol/Wingdings
// Private Use Area glyphs to standard characters for both rule matching and readable UI output.
func normalizeUnorderedMarker(marker string) (norm string, display string) {
	switch marker {
	case "−", "\u2010", "\u2011", "\u2012", "\u2015", "\uf02d":
		return "-", "-"
	case "\uf0b7":
		return "•", "•"
	case "\uf0a7":
		return "▪", "▪"
	case "\uf0d8":
		return "➢", "➢"
	case "\uf0fc":
		return "✓", "✓"
	case "\uf06f":
		return "○", "○"
	case "\uf076":
		return "❖", "❖"
	default:
		return marker, marker
	}
}
