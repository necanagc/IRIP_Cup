package gost

import (
	"backend-go/internal/domain"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type structureRule struct{}

func (structureRule) Name() string { return "structure" }

func (structureRule) Check(ad *AnalyzedDocument, cfg *ProfileConfig, b *issueCollector) {
	sc := cfg.Structure

	// Build expected order map for structure elements.
	expectedIdx := make(map[string]int, len(sc.Elements))
	specByKey := make(map[string]StructureElementSpec, len(sc.Elements))
	for i, el := range sc.Elements {
		expectedIdx[el.Key] = i
		specByKey[el.Key] = el
	}

	// 3.1 Presence & wrong titles
	for _, el := range sc.Elements {
		match, found := ad.StructuralFound[el.Key]
		if !found {
			if el.Presence == "optional" || el.MissingSeverity == "none" {
				continue
			}
			// TOC is optional if document is short (<= ~10 pages / optional_if_chars_under).
			if el.OptionalIfCharsUnder > 0 && ad.TotalChars < el.OptionalIfCharsUnder {
				continue
			}
			sev := domain.SeverityError
			if el.MissingSeverity == string(domain.SeverityWarning) {
				sev = domain.SeverityWarning
			}
			b.add(domain.GostIssue{
				RuleCode: el.RuleCode,
				Severity: sev,
				Message:  withGostRef(fmt.Sprintf("Отсутствует структурный элемент «%s»", el.Title), el.GostRef),
				Expected: strPtr(el.Title),
				Actual:   strPtr("раздел не найден"),
			}, false)
			continue
		}

		// If found via a common wrong title (e.g. "СПИСОК ЛИТЕРАТУРЫ" instead of "СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ").
		if match.WrongTitle {
			b.add(domain.GostIssue{
				RuleCode:       el.RuleCode,
				Severity:       domain.SeverityError,
				Message:        withGostRef(fmt.Sprintf("Неверное наименование структурного элемента: должно быть «%s»", el.Title), el.GostRef),
				Chapter:        strPtr(match.MatchedText),
				Quote:          makeQuote(match.MatchedText),
				Expected:       strPtr(el.Title),
				Actual:         strPtr(match.MatchedText),
				ParagraphIndex: paraIndexPtr(match.Paragraph),
			}, false)
		}
	}

	// 3.2 Order of structural elements
	if sc.Order.Enabled && len(ad.StructuralOrdered) > 1 {
		maxOrder := -1
		var maxTitle string
		for _, m := range ad.StructuralOrdered {
			ord, ok := expectedIdx[m.Key]
			if !ok {
				continue
			}
			if ord < maxOrder {
				spec := specByKey[m.Key]
				b.add(domain.GostIssue{
					RuleCode:       sc.Order.RuleCode,
					Severity:       sc.Order.severity(),
					Message:        withGostRef(fmt.Sprintf("Нарушен порядок структурных элементов: «%s» расположен после «%s»", spec.Title, maxTitle), sc.Order.GostRef),
					Chapter:        strPtr(m.MatchedText),
					Quote:          makeQuote(m.MatchedText),
					Expected:       strPtr(fmt.Sprintf("«%s» перед «%s»", spec.Title, maxTitle)),
					Actual:         strPtr(fmt.Sprintf("«%s» после «%s»", spec.Title, maxTitle)),
					ParagraphIndex: paraIndexPtr(m.Paragraph),
				}, false)
			} else {
				maxOrder = ord
				maxTitle = specByKey[m.Key].Title
			}
		}
	}

	// 3.3 Abstract content (only checked if РЕФЕРАТ exists)
	if absMatch, hasAbs := ad.StructuralFound["abstract"]; hasAbs {
		absChap := strPtr(absMatch.MatchedText)

		if sc.AbstractContent.Keywords.Enabled && ad.AbstractKeywords != nil {
			kw := sc.AbstractContent.Keywords
			p := ad.AbstractKeywords
			raw := strings.TrimSpace(p.Text)
			// Strip optional prefix "КЛЮЧЕВЫЕ СЛОВА:" if present.
			cleaned := raw
			if idx := strings.Index(cleaned, ":"); idx >= 0 && strings.Contains(strings.ToUpper(cleaned[:idx]), "КЛЮЧЕВ") {
				cleaned = strings.TrimSpace(cleaned[idx+1:])
			}
			q := makeQuote(raw)
			pIdx := paraIndexPtr(p)

			if kw.ForbidTrailingDot && strings.HasSuffix(raw, ".") {
				b.add(domain.GostIssue{
					RuleCode:       kw.RuleCode,
					Severity:       kw.severity(),
					Message:        withGostRef("После перечня ключевых слов в реферате точка не ставится", kw.GostRef),
					Chapter:        absChap,
					Quote:          q,
					Expected:       strPtr("без точки в конце"),
					Actual:         strPtr("заканчивается точкой"),
					ParagraphIndex: pIdx,
				}, false)
			}

			sep := kw.Separator
			if sep == "" {
				sep = ","
			}
			parts := strings.Split(strings.TrimSuffix(cleaned, "."), sep)
			validCount := 0
			for _, pt := range parts {
				if strings.TrimSpace(pt) != "" {
					validCount++
				}
			}
			if (kw.MinCount > 0 && validCount < kw.MinCount) || (kw.MaxCount > 0 && validCount > kw.MaxCount) {
				b.add(domain.GostIssue{
					RuleCode:       kw.RuleCode,
					Severity:       kw.severity(),
					Message:        withGostRef("Количество ключевых слов в реферате выходит за рекомендуемые пределы", kw.GostRef),
					Chapter:        absChap,
					Quote:          q,
					Expected:       strPtr(fmt.Sprintf("от %d до %d слов/словосочетаний", kw.MinCount, kw.MaxCount)),
					Actual:         strPtr(fmt.Sprintf("%d", validCount)),
					ParagraphIndex: pIdx,
				}, false)
			}

			if kw.Uppercase && !isKeywordsUppercase(cleaned) && !isParagraphAllCapsStyled(p) {
				b.add(domain.GostIssue{
					RuleCode:       kw.RuleCode,
					Severity:       kw.severity(),
					Message:        withGostRef("Ключевые слова в реферате должны быть написаны прописными (ЗАГЛАВНЫМИ) буквами", kw.GostRef),
					Chapter:        absChap,
					Quote:          q,
					Expected:       strPtr("ПРОПИСНЫМИ БУКВАМИ"),
					Actual:         strPtr(cleaned),
					ParagraphIndex: pIdx,
				}, false)
			}

			if !approxEqual(p.Style.FirstLineIndentCM, kw.FirstLineIndentCM, kw.FirstLineIndentToleranceCM) {
				b.add(domain.GostIssue{
					RuleCode:       kw.RuleCode,
					Severity:       kw.severity(),
					Message:        withGostRef("Перечень ключевых слов в реферате печатается без абзацного отступа", kw.GostRef),
					Chapter:        absChap,
					Quote:          q,
					Expected:       strPtr(formatCM(kw.FirstLineIndentCM)),
					Actual:         strPtr(formatCM(p.Style.FirstLineIndentCM)),
					ParagraphIndex: pIdx,
				}, false)
			}
		}

		if sc.AbstractContent.TextLength.Enabled && len(ad.AbstractParagraphs) > 0 {
			tl := sc.AbstractContent.TextLength
			total := 0
			for _, p := range ad.AbstractParagraphs {
				total += utf8.RuneCountInString(strings.TrimSpace(p.Text))
			}
			if tl.MaxChars > 0 && total > tl.MaxChars {
				b.add(domain.GostIssue{
					RuleCode:       tl.RuleCode,
					Severity:       tl.severity(),
					Message:        withGostRef("Объём текста реферата превышает рекомендуемый максимум", tl.GostRef),
					Chapter:        absChap,
					Expected:       strPtr(fmt.Sprintf("до %d знаков (оптимально ~%d)", tl.MaxChars, tl.OptimalChars)),
					Actual:         strPtr(fmt.Sprintf("%d знаков", total)),
					ParagraphIndex: paraIndexPtr(absMatch.Paragraph),
				}, false)
			}
		}
	}

	// 3.4 Optional intro_phrase check for terms / abbreviations when present in the document.
	for _, el := range sc.Elements {
		if strings.TrimSpace(el.IntroPhrase) == "" {
			continue
		}
		match, found := ad.StructuralFound[el.Key]
		if !found || match.Paragraph == nil {
			continue
		}
		// Look at the first three blocks right after the structural heading.
		hasIntro := false
		keySubs := []string{"следующие термины"}
		if el.Key == "abbreviations" {
			// Accept both word orders ("следующие сокращения и обозначения" and "следующие обозначения и сокращения",
			// as well as combined "следующие термины, обозначения и сокращения").
			keySubs = []string{"следующие сокращения", "следующие обозначения", "следующие термины"}
		}
		for offset := 1; offset <= 3; offset++ {
			idx := match.Paragraph.BlockIndex + offset
			if idx >= len(ad.Doc.Blocks) {
				break
			}
			blk := ad.Doc.Blocks[idx]
			if blk.Kind != "paragraph" || blk.Paragraph == nil {
				break
			}
			if ad.BlockZone[idx] != ZoneTermsAndAbbrev {
				break
			}
			low := strings.ToLower(normSpaces(blk.Paragraph.Text))
			if strings.Contains(low, strings.ToLower(el.IntroPhrase)) {
				hasIntro = true
				break
			}
			for _, sub := range keySubs {
				if strings.Contains(low, sub) {
					hasIntro = true
					break
				}
			}
			if hasIntro {
				break
			}
		}
		if !hasIntro {
			b.add(domain.GostIssue{
				RuleCode:       el.RuleCode,
				Severity:       domain.SeverityWarning,
				Message:        withGostRef(fmt.Sprintf("В разделе «%s» рекомендуется начинать перечень со стандартной вводной фразы", el.Title), el.GostRef),
				Chapter:        strPtr(match.MatchedText),
				Expected:       strPtr(el.IntroPhrase),
				Actual:         strPtr("вводная фраза не обнаружена"),
				ParagraphIndex: paraIndexPtr(match.Paragraph),
			}, false)
		}
	}
}

// isKeywordsUppercase checks that Cyrillic letters in abstract keywords are uppercase
// while allowing mixed-case Latin technical/brand terms (e.g. "gRPC", "PostgreSQL", "iOS").
func isKeywordsUppercase(s string) bool {
	hasLetter := false
	hasCyrillic := false
	for _, r := range s {
		if unicode.IsLetter(r) {
			hasLetter = true
			if unicode.In(r, unicode.Cyrillic) {
				hasCyrillic = true
				if unicode.IsLower(r) {
					return false
				}
			}
		}
	}
	if !hasLetter {
		return false
	}
	if !hasCyrillic {
		return isAllUppercaseText(s)
	}
	return true
}
