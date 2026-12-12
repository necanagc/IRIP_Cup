package gost

import (
	"backend-go/internal/domain"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type bibliographyRule struct{}

func (bibliographyRule) Name() string { return "bibliography" }

var (
	reHasHTTPURL    = regexp.MustCompile(`(?i)https?://\S+`)
	reDOIURL        = regexp.MustCompile(`(?i)^https?://(?:dx\.)?doi\.org/\S+$`)
	reOnlyBareURL   = regexp.MustCompile(`(?i)^(?:\d+[.)]\s*)?(?:URL:\s*)?https?://\S+\.?$`)
	reHasURLPrefix  = regexp.MustCompile(`(?i)\bURL\s*:`)
	reHasAccessDate = regexp.MustCompile(`(?i)дата\s+обращения`)
)

func (bibliographyRule) Check(ad *AnalyzedDocument, cfg *ProfileConfig, b *issueCollector) {
	refMatch, hasRefs := ad.StructuralFound["references"]
	if !hasRefs && len(ad.BibEntries) == 0 {
		return
	}

	bc := cfg.Bibliography
	chap := strPtr("СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ")
	if refMatch != nil {
		chap = strPtr(refMatch.MatchedText)
	}

	// 11.1 Minimum count & numbering
	if bc.Numbering.Enabled {
		nr := bc.Numbering
		if len(ad.BibEntries) < nr.MinCount {
			var pIdx *int
			if refMatch != nil {
				pIdx = paraIndexPtr(refMatch.Paragraph)
			}
			b.add(domain.GostIssue{
				RuleCode:       nr.RuleCode,
				Severity:       nr.severity(),
				Message:        withGostRef("Список использованных источников пуст", nr.GostRef),
				Chapter:        chap,
				Expected:       strPtr(fmt.Sprintf("минимум %d источник(ов)", nr.MinCount)),
				Actual:         strPtr(fmt.Sprintf("%d", len(ad.BibEntries))),
				ParagraphIndex: pIdx,
			}, false)
			return
		}

		expectedNum := 1
		for _, entry := range ad.BibEntries {
			p := entry.Paragraph
			q := makeQuote(p.Text)
			pIdx := paraIndexPtr(p)

			if !entry.HasNumber || (nr.Style != "" && entry.Style != nr.Style) {
				b.add(domain.GostIssue{
					RuleCode:       nr.RuleCode,
					Severity:       nr.severity(),
					Message:        withGostRef("Источники в списке должны нумероваться арабскими цифрами с точкой (1. ...)", nr.GostRef),
					Chapter:        chap,
					Quote:          q,
					Expected:       strPtr(fmt.Sprintf("%d. ...", expectedNum)),
					Actual:         strPtr(strings.TrimSpace(p.Text)),
					ParagraphIndex: pIdx,
				}, true)
			} else if nr.RequireSequential && entry.Number != expectedNum {
				b.add(domain.GostIssue{
					RuleCode:       nr.RuleCode,
					Severity:       nr.severity(),
					Message:        withGostRef("Нарушена сквозная нумерация в списке источников", nr.GostRef),
					Chapter:        chap,
					Quote:          q,
					Expected:       strPtr(fmt.Sprintf("%d.", expectedNum)),
					Actual:         strPtr(fmt.Sprintf("%d.", entry.Number)),
					ParagraphIndex: pIdx,
				}, true)
			}
			if entry.HasNumber && entry.Number > 0 {
				expectedNum = entry.Number + 1
			} else {
				expectedNum++
			}

			// First-line indent check (taking into account Word numbered list visual indent and manual hanging indents)
			actualIndent := p.Style.LeftIndentCM - p.Style.HangingIndentCM + p.Style.FirstLineIndentCM
			if p.List != nil {
				actualIndent = p.List.VisualIndentCM
			}
			if !approxEqual(actualIndent, nr.FirstLineIndentCM, nr.FirstLineIndentToleranceCM) {
				b.add(domain.GostIssue{
					RuleCode:       nr.RuleCode,
					Severity:       nr.severity(),
					Message:        withGostRef("Неверный абзацный отступ в записи библиографического списка", nr.GostRef),
					Chapter:        chap,
					Quote:          q,
					Expected:       strPtr(formatCM(nr.FirstLineIndentCM)),
					Actual:         strPtr(formatCM(actualIndent)),
					ParagraphIndex: pIdx,
				}, true)
			}
		}
	}

	// 11.2 Typography, 11.3 Bare URL, 11.4 Entry format
	for _, entry := range ad.BibEntries {
		p := entry.Paragraph
		trimmed := strings.TrimSpace(p.Text)
		q := makeQuote(trimmed)
		pIdx := paraIndexPtr(p)

		if bc.Typography.Enabled {
			tr := bc.Typography
			badFont, badSize, hasBadSize, badColor := checkParagraphRunTypography(
				p, tr.AllowedFontFamilies, tr.FontSizeMinPT, tr.FontSizeMaxPT, tr.FontSizeTolerancePT, tr.AllowedColorHex,
			)
			if badFont != "" {
				b.add(domain.GostIssue{
					RuleCode: tr.RuleCode, Severity: tr.severity(),
					Message:  withGostRef("Неверный шрифт в списке источников", tr.GostRef),
					Chapter:  chap, Quote: q, Expected: strPtr(strings.Join(tr.AllowedFontFamilies, ", ")), Actual: strPtr(badFont), ParagraphIndex: pIdx,
				}, true)
			}
			if hasBadSize {
				b.add(domain.GostIssue{
					RuleCode: tr.RuleCode, Severity: tr.severity(),
					Message:  withGostRef("Неверный размер шрифта в списке источников", tr.GostRef),
					Chapter:  chap, Quote: q, Expected: strPtr(formatPTRange(tr.FontSizeMinPT, tr.FontSizeMaxPT)), Actual: strPtr(formatPT(badSize)), ParagraphIndex: pIdx,
				}, true)
			}
			if badColor != "" {
				b.add(domain.GostIssue{
					RuleCode: tr.RuleCode, Severity: tr.severity(),
					Message:  withGostRef("Неверный цвет шрифта в списке источников", tr.GostRef),
					Chapter:  chap, Quote: q, Expected: strPtr("чёрный (#000000)"), Actual: strPtr("#" + badColor), ParagraphIndex: pIdx,
				}, true)
			}
			if !approxEqual(p.Style.LineSpacing, tr.LineSpacingExpected, tr.LineSpacingTolerance) {
				b.add(domain.GostIssue{
					RuleCode: tr.RuleCode, Severity: tr.severity(),
					Message:  withGostRef("Неверный межстрочный интервал в списке источников", tr.GostRef),
					Chapter:  chap, Quote: q, Expected: strPtr(fmt.Sprintf("%.2f", tr.LineSpacingExpected)), Actual: strPtr(fmt.Sprintf("%.2f", p.Style.LineSpacing)), ParagraphIndex: pIdx,
				}, true)
			}
		}

		isBare := reOnlyBareURL.MatchString(entry.BodyText) || reOnlyBareURL.MatchString(trimmed)
		if bc.BareURL.Enabled && isBare {
			b.add(domain.GostIssue{
				RuleCode:       bc.BareURL.RuleCode,
				Severity:       bc.BareURL.severity(),
				Message:        withGostRef("Источник не может состоять только из «голой» ссылки — оформите библиографическое описание", bc.BareURL.GostRef),
				Chapter:        chap,
				Quote:          q,
				Expected:       strPtr("Название [Электронный ресурс]. — URL: https://... (дата обращения: ДД.ММ.ГГГГ)."),
				Actual:         strPtr(trimmed),
				ParagraphIndex: pIdx,
			}, false)
			continue
		}

		if bc.EntryFormat.Enabled {
			ef := bc.EntryFormat
			if ef.RequireTrailingDot && !endsWithSentencePeriod(trimmed) {
				b.add(domain.GostIssue{
					RuleCode:       ef.RuleCode,
					Severity:       ef.severity(),
					Message:        withGostRef("Библиографическая запись должна заканчиваться точкой", ef.GostRef),
					Chapter:        chap,
					Quote:          q,
					Expected:       strPtr("точка в конце записи"),
					Actual:         strPtr("нет точки в конце"),
					ParagraphIndex: pIdx,
				}, true)
			}

			if urls := reHasHTTPURL.FindAllString(trimmed, -1); hasNonDOIURL(urls) {
				if ef.ElectronicRequireURLPrefix && !reHasURLPrefix.MatchString(trimmed) {
					b.add(domain.GostIssue{
						RuleCode:       ef.RuleCode,
						Severity:       ef.severity(),
						Message:        withGostRef("Перед адресом электронного ресурса должно быть указано «URL:»", ef.GostRef),
						Chapter:        chap,
						Quote:          q,
						Expected:       strPtr("URL: https://..."),
						Actual:         strPtr("отсутствует префикс URL:"),
						ParagraphIndex: pIdx,
					}, true)
				}
				if ef.ElectronicRequireAccessDate && !reHasAccessDate.MatchString(trimmed) {
					b.add(domain.GostIssue{
						RuleCode:       ef.RuleCode,
						Severity:       ef.severity(),
						Message:        withGostRef("Для электронного ресурса необходимо указать дату обращения", ef.GostRef),
						Chapter:        chap,
						Quote:          q,
						Expected:       strPtr("(дата обращения: ДД.ММ.ГГГГ)"),
						Actual:         strPtr("дата обращения не указана"),
						ParagraphIndex: pIdx,
					}, true)
				}
			}
		}
	}

	// 11.5 Ordering (appearance order in text OR alphabetical order)
	if bc.Ordering.Enabled && len(ad.BibEntries) > 1 {
		switch bc.Ordering.Mode {
		case "appearance":
			seen := make(map[int]bool)
			maxSeen := 0
			for _, xr := range ad.CrossRefs {
				if xr.Kind != XRefCitation || xr.RoundBrackets {
					continue
				}
				for _, t := range xr.Targets {
					n, err := strconv.Atoi(t)
					if err != nil || n <= 0 || n > len(ad.BibEntries) {
						continue
					}
					if seen[n] {
						continue
					}
					seen[n] = true
					if n < maxSeen {
						b.add(domain.GostIssue{
							RuleCode:       bc.Ordering.RuleCode,
							Severity:       bc.Ordering.severity(),
							Message:        withGostRef(fmt.Sprintf("Нарушен порядок упоминания источников в тексте: ссылка [%d] впервые встречается после [%d]", n, maxSeen), bc.Ordering.GostRef),
							Chapter:        xr.Chapter,
							Quote:          makeQuote(xr.Paragraph.Text),
							Expected:       strPtr("нумерация источников в порядке первого упоминания в тексте"),
							Actual:         strPtr(fmt.Sprintf("[%d] после [%d]", n, maxSeen)),
							ParagraphIndex: paraIndexPtr(xr.Paragraph),
						}, true)
					} else {
						maxSeen = n
					}
				}
			}
		case "alphabetical":
			var prevKey string
			var prevCyr bool
			for i, entry := range ad.BibEntries {
				key, isCyr := bibAlphaKey(entry.BodyText)
				if key == "" {
					continue
				}
				if i > 0 && prevKey != "" {
					outOfOrder := false
					// Per GOST, Cyrillic entries precede Latin entries.
					if !prevCyr && isCyr {
						outOfOrder = true
					} else if prevCyr == isCyr && key < prevKey {
						outOfOrder = true
					}
					if outOfOrder {
						b.add(domain.GostIssue{
							RuleCode:       bc.Ordering.RuleCode,
							Severity:       bc.Ordering.severity(),
							Message:        withGostRef("Нарушен алфавитный порядок записей в списке использованных источников", bc.Ordering.GostRef),
							Chapter:        chap,
							Quote:          makeQuote(entry.Paragraph.Text),
							Expected:       strPtr("алфавитный порядок (кириллица, затем латиница)"),
							Actual:         strPtr(entry.BodyText),
							ParagraphIndex: paraIndexPtr(entry.Paragraph),
						}, true)
					}
				}
				prevKey = key
				prevCyr = isCyr
			}
		}
	}
}

func hasNonDOIURL(urls []string) bool {
	for _, u := range urls {
		if !reDOIURL.MatchString(strings.TrimRight(u, ".,;)]")) {
			return true
		}
	}
	return false
}

func bibAlphaKey(body string) (string, bool) {
	s := strings.TrimLeft(strings.TrimSpace(body), "«\"'([ ")
	if s == "" {
		return "", false
	}
	r, _ := utf8.DecodeRuneInString(s)
	return strings.ToLower(s), unicode.In(r, unicode.Cyrillic)
}
