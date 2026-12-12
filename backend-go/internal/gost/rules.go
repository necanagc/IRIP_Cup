package gost

import (
	"backend-go/internal/docx"
	"backend-go/internal/domain"
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	defaultMaxIssuesPerRuleChapter = 4
	defaultMaxQuoteRunes           = 150
)

// Rule checks one logical section of GOST 7.32 rules against an analyzed document.
type Rule interface {
	Name() string
	Check(ad *AnalyzedDocument, cfg *ProfileConfig, b *issueCollector)
}

func defaultRules() []Rule {
	return []Rule{
		pageRule{},
		bodyRule{},
		structureRule{},
		headingsRule{},
		tocRule{},
		figuresRule{},
		tablesRule{},
		listingsRule{},
		formulasRule{},
		listsRule{},
		bibliographyRule{},
		appendicesRule{},
		xrefsRule{},
	}
}

// issueCollector gathers GOST issues and caps repetitive violations per (rule_code, chapter)
// so large documents produce concise, actionable reports in the UI.
type issueCollector struct {
	maxPerRuleChapter int
	issues            []domain.GostIssue
	counts            map[issueBucketKey]int
	lastIndex         map[issueBucketKey]int
	suppressed        map[issueBucketKey]int
}

type issueBucketKey struct {
	ruleCode string
	chapter  string
}

func newIssueCollector(maxPerRuleChapter int) *issueCollector {
	if maxPerRuleChapter < 0 {
		maxPerRuleChapter = 0
	}
	return &issueCollector{
		maxPerRuleChapter: maxPerRuleChapter,
		issues:            make([]domain.GostIssue, 0),
		counts:            make(map[issueBucketKey]int),
		lastIndex:         make(map[issueBucketKey]int),
		suppressed:        make(map[issueBucketKey]int),
	}
}

// add appends an issue, applying per-(rule_code, chapter) capping when cap is true.
func (c *issueCollector) add(issue domain.GostIssue, capRepetitive bool) {
	if !capRepetitive || c.maxPerRuleChapter == 0 {
		c.issues = append(c.issues, issue)
		return
	}
	chap := ""
	if issue.Chapter != nil {
		chap = *issue.Chapter
	}
	key := issueBucketKey{ruleCode: issue.RuleCode, chapter: chap}
	n := c.counts[key]
	if n < c.maxPerRuleChapter {
		c.counts[key] = n + 1
		c.lastIndex[key] = len(c.issues)
		c.issues = append(c.issues, issue)
		return
	}
	c.suppressed[key]++
}

func (c *issueCollector) finalize() []domain.GostIssue {
	for key, extra := range c.suppressed {
		if extra <= 0 {
			continue
		}
		if idx, ok := c.lastIndex[key]; ok && idx >= 0 && idx < len(c.issues) {
			c.issues[idx].Message = fmt.Sprintf("%s (и ещё %d %s в этом разделе)", c.issues[idx].Message, extra, pluralParagraphs(extra))
		}
	}
	return c.issues
}

func pluralParagraphs(n int) string {
	mod100 := n % 100
	mod10 := n % 10
	if mod100 >= 11 && mod100 <= 14 {
		return "похожих нарушений"
	}
	switch mod10 {
	case 1:
		return "похожее нарушение"
	case 2, 3, 4:
		return "похожих нарушения"
	default:
		return "похожих нарушений"
	}
}

// --- Shared helpers for rules ---

func strPtr(s string) *string { return &s }

func intPtr(i int) *int { return &i }

func paraIndexPtr(p *docx.Paragraph) *int {
	if p == nil || p.Index < 0 {
		return nil
	}
	v := p.Index
	return &v
}

func makeQuote(text string) *string {
	s := strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
	if s == "" {
		return nil
	}
	runes := []rune(s)
	if len(runes) > defaultMaxQuoteRunes {
		s = strings.TrimSpace(string(runes[:defaultMaxQuoteRunes-1])) + "…"
	}
	return &s
}

func withGostRef(msg, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return msg
	}
	return fmt.Sprintf("%s (ГОСТ 7.32, п. %s)", msg, ref)
}

func approxEqual(actual, expected, tol float64) bool {
	return math.Abs(actual-expected) <= tol+1e-9
}

func inRange(actual, minVal, maxVal, tol float64) bool {
	return actual >= minVal-tol-1e-9 && actual <= maxVal+tol+1e-9
}

func isAllowedFont(font string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	f := strings.TrimSpace(font)
	for _, a := range allowed {
		aa := strings.TrimSpace(a)
		if strings.EqualFold(f, aa) {
			return true
		}
		// Legacy Windows Cyrillic alias "Times New Roman CYR" maps to Times New Roman.
		if strings.EqualFold(aa, "Times New Roman") && strings.EqualFold(f, "Times New Roman CYR") {
			return true
		}
	}
	return false
}

func isAllowedColor(hex string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	c := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(hex), "#"))
	if c == "" {
		c = "auto"
	}
	for _, a := range allowed {
		if strings.EqualFold(c, strings.TrimPrefix(strings.TrimSpace(a), "#")) {
			return true
		}
	}
	return false
}

func containsStr(slice []string, val string) bool {
	for _, s := range slice {
		if strings.EqualFold(strings.TrimSpace(s), strings.TrimSpace(val)) {
			return true
		}
	}
	return false
}

func formatCM(v float64) string { return fmt.Sprintf("%.2f см", v) }
func formatMM(v float64) string { return fmt.Sprintf("%.1f мм", v) }
func formatPT(v float64) string { return fmt.Sprintf("%.1f пт", v) }

func formatPTRange(minPT, maxPT float64) string {
	if approxEqual(minPT, maxPT, 0.01) {
		return formatPT(minPT)
	}
	return fmt.Sprintf("%.1f–%.1f пт", minPT, maxPT)
}

func alignLabel(al string) string {
	switch al {
	case "left":
		return "по левому краю"
	case "center":
		return "по центру"
	case "right":
		return "по правому краю"
	case "justify":
		return "по ширине"
	default:
		return al
	}
}

// nonEmptyRuns returns runs with visible (non-whitespace) text.
func nonEmptyRuns(p *docx.Paragraph) []docx.Run {
	if p == nil {
		return nil
	}
	out := make([]docx.Run, 0, len(p.Runs))
	for _, r := range p.Runs {
		if strings.TrimSpace(r.Text) != "" {
			out = append(out, r)
		}
	}
	return out
}

func isAllUppercaseText(s string) bool {
	hasLetter := false
	for _, r := range s {
		if unicode.IsLetter(r) {
			hasLetter = true
			if unicode.IsLower(r) {
				return false
			}
		}
	}
	return hasLetter
}

func firstLetterIsUpper(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return unicode.IsUpper(r)
		}
	}
	return true
}

func hasLettersOrDigits(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// isAllowedItalicRun reports whether a run contains only Latin/Greek symbols or non-letter punctuation/digits
// (which are allowed to be italicized in GOST body text, e.g. "in vivo,", "α", "(x)").
func hasOnlyLatinLetters(s string) bool {
	hasLetter := false
	for _, r := range s {
		if unicode.IsLetter(r) {
			hasLetter = true
			if !unicode.In(r, unicode.Latin) && !unicode.In(r, unicode.Greek) {
				return false
			}
		}
	}
	if !hasLetter {
		return true
	}
	return true
}

func isMostlyAllCaps(s string) bool {
	upper, letters := 0, 0
	allLatin := true
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
			if unicode.IsUpper(r) {
				upper++
			}
			if !unicode.In(r, unicode.Latin) {
				allLatin = false
			}
		}
	}
	if letters < 4 || upper != letters {
		return false
	}
	// Short Latin acronyms/terms like "REST API", "HTTP/HTTPS", "CRUD", "JSON-RPC" are legitimate in headings.
	if allLatin && letters <= 12 {
		return false
	}
	return true
}

func isParagraphAllCapsStyled(p *docx.Paragraph) bool {
	runs := nonEmptyRuns(p)
	if len(runs) == 0 {
		return false
	}
	for _, r := range runs {
		if !r.Style.AllCaps {
			return false
		}
	}
	return true
}

var commonTrailingAbbrevs = []string{
	"т. д.", "т.д.", "т. п.", "т.п.", "и др.", "и пр.", "н. э.", "н.э.",
	"ед. изм.", "тыс. руб.", "млн. руб.", "млрд. руб.",
	"г.", "гг.", "в.", "вв.", "см.", "ср.", "тыс.", "млн.", "млрд.",
	"руб.", "шт.", "изм.", "экз.", "чел.", "кв.", "куб.",
	"ст.", "гл.", "разд.", "стр.", "обл.", "им.", "ул.", "корп.", "оф.", "тел.",
	"мин.", "макс.", "сек.", "сут.", "мес.", "вкл.", "искл.", "прим.", "доп.",
}

// hasTrailingPeriodNotAbbrev reports whether s ends with a period that is NOT a standard Russian abbreviation.
func hasTrailingPeriodNotAbbrev(s string) bool {
	trimmed := strings.TrimSpace(s)
	if !strings.HasSuffix(trimmed, ".") {
		return false
	}
	low := strings.ToLower(trimmed)
	for _, abbr := range commonTrailingAbbrevs {
		if low == abbr {
			return false
		}
		if strings.HasSuffix(low, abbr) {
			prefix := low[:len(low)-len(abbr)]
			lastRune, _ := utf8.DecodeLastRuneInString(prefix)
			if !unicode.IsLetter(lastRune) {
				return false
			}
		}
	}
	return true
}

func hasTrailingHyphenWordBreak(s string) bool {
	// Checks for manual line breaks ending with a hyphen ("сло-\nво").
	lines := strings.Split(s, "\n")
	if len(lines) < 2 {
		return false
	}
	for i := 0; i < len(lines)-1; i++ {
		if strings.HasSuffix(strings.TrimSpace(lines[i]), "-") {
			return true
		}
	}
	return false
}

// checkParagraphRunTypography validates font family, size range, and color across non-empty runs.
// When a paragraph contains normal non-field text runs alongside Word field runs (e.g. PAGEREF
// page numbers in TOC), field runs are skipped so unstyled field placeholders do not trigger false alarms.
// Hyperlink run colors are checked by XREF_HYPERLINK_STYLE (warning) rather than duplicating body/bib color errors.
func checkParagraphRunTypography(
	p *docx.Paragraph,
	allowedFonts []string,
	minPT, maxPT, tolPT float64,
	allowedColors []string,
) (badFont string, badSize float64, hasBadSize bool, badColor string) {
	runs := nonEmptyRuns(p)
	hasNonField := false
	for _, r := range runs {
		if !r.IsField {
			hasNonField = true
			break
		}
	}
	for _, r := range runs {
		if hasNonField && r.IsField {
			continue
		}
		if badFont == "" && !isAllowedFont(r.Style.FontFamily, allowedFonts) {
			badFont = r.Style.FontFamily
		}
		if !hasBadSize && maxPT > 0 && !inRange(r.Style.FontSizePT, minPT, maxPT, tolPT) {
			badSize = r.Style.FontSizePT
			hasBadSize = true
		}
		if badColor == "" && !r.IsHyperlink && !isAllowedColor(r.Style.ColorHex, allowedColors) {
			badColor = r.Style.ColorHex
		}
	}
	return
}

func endsWithSentencePeriod(s string) bool {
	return strings.HasSuffix(s, ".") ||
		strings.HasSuffix(s, ".)") ||
		strings.HasSuffix(s, ".»") ||
		strings.HasSuffix(s, ".\"")
}

func checkObjectNumberingSequence(
	rule ObjectNumberingRule,
	kindLabel string,
	captions []*ParsedCaption,
	b *issueCollector,
) {
	if !rule.Enabled || len(captions) == 0 {
		return
	}

	var firstNonAppMode string
	continuousExpected := 1
	perSectionExpected := make(map[int]int)
	appendixExpected := make(map[string]int)

	for _, cp := range captions {
		if cp == nil {
			continue
		}
		if cp.Mode == "appendix" {
			if !rule.AppendixPrefixLetter {
				b.add(domain.GostIssue{
					RuleCode:       rule.RuleCode,
					Severity:       rule.severity(),
					Message:        withGostRef(fmt.Sprintf("Недопустимый формат номера приложения в подписи (%s %s)", kindLabel, cp.NumberRaw), rule.GostRef),
					Chapter:        cp.Chapter,
					Quote:          makeQuote(cp.Paragraph.Text),
					Actual:         strPtr(cp.NumberRaw),
					ParagraphIndex: paraIndexPtr(cp.Paragraph),
				}, false)
				continue
			}
			if cp.CurrentAppendixLet != "" && cp.AppendixLet != cp.CurrentAppendixLet {
				alt, hasAlt := swapAppendixHomoglyph(cp.AppendixLet)
				if !hasAlt || alt != cp.CurrentAppendixLet {
					b.add(domain.GostIssue{
						RuleCode:       rule.RuleCode,
						Severity:       rule.severity(),
						Message:        withGostRef(fmt.Sprintf("Буква приложения в подписи (%s %s) не соответствует текущему приложению %s", kindLabel, cp.NumberRaw, cp.CurrentAppendixLet), rule.GostRef),
						Chapter:        cp.Chapter,
						Quote:          makeQuote(cp.Paragraph.Text),
						Expected:       strPtr(fmt.Sprintf("%s.%d", cp.CurrentAppendixLet, appendixExpected[cp.CurrentAppendixLet]+1)),
						Actual:         strPtr(cp.NumberRaw),
						ParagraphIndex: paraIndexPtr(cp.Paragraph),
					}, false)
				}
			}
			exp := appendixExpected[cp.AppendixLet] + 1
			if rule.RequireSequential && cp.SeqNum != exp {
				b.add(domain.GostIssue{
					RuleCode:       rule.RuleCode,
					Severity:       rule.severity(),
					Message:        withGostRef(fmt.Sprintf("Нарушена последовательность нумерации (%s) в приложении %s", kindLabel, cp.AppendixLet), rule.GostRef),
					Chapter:        cp.Chapter,
					Quote:          makeQuote(cp.Paragraph.Text),
					Expected:       strPtr(fmt.Sprintf("%s.%d", cp.AppendixLet, exp)),
					Actual:         strPtr(cp.NumberRaw),
					ParagraphIndex: paraIndexPtr(cp.Paragraph),
				}, false)
			}
			appendixExpected[cp.AppendixLet] = cp.SeqNum
			continue
		}

		if len(rule.AllowedModes) > 0 && !containsStr(rule.AllowedModes, cp.Mode) {
			b.add(domain.GostIssue{
				RuleCode:       rule.RuleCode,
				Severity:       rule.severity(),
				Message:        withGostRef(fmt.Sprintf("Недопустимый режим нумерации (%s %s)", kindLabel, cp.NumberRaw), rule.GostRef),
				Chapter:        cp.Chapter,
				Quote:          makeQuote(cp.Paragraph.Text),
				Expected:       strPtr(strings.Join(rule.AllowedModes, " или ")),
				Actual:         strPtr(cp.NumberRaw),
				ParagraphIndex: paraIndexPtr(cp.Paragraph),
			}, false)
			continue
		}

		if rule.RequireConsistent {
			if firstNonAppMode == "" {
				firstNonAppMode = cp.Mode
			} else if cp.Mode != firstNonAppMode {
				b.add(domain.GostIssue{
					RuleCode:       rule.RuleCode,
					Severity:       rule.severity(),
					Message:        withGostRef(fmt.Sprintf("Смешанный способ нумерации (%s): используйте единый стиль (сквозной или по разделам)", kindLabel), rule.GostRef),
					Chapter:        cp.Chapter,
					Quote:          makeQuote(cp.Paragraph.Text),
					Expected:       strPtr(firstNonAppMode),
					Actual:         strPtr(cp.Mode),
					ParagraphIndex: paraIndexPtr(cp.Paragraph),
				}, false)
			}
		}

		if rule.RequireSequential {
			switch cp.Mode {
			case "continuous":
				if cp.SeqNum != continuousExpected {
					b.add(domain.GostIssue{
						RuleCode:       rule.RuleCode,
						Severity:       rule.severity(),
						Message:        withGostRef(fmt.Sprintf("Нарушена сквозная нумерация (%s)", kindLabel), rule.GostRef),
						Chapter:        cp.Chapter,
						Quote:          makeQuote(cp.Paragraph.Text),
						Expected:       strPtr(fmt.Sprintf("%d", continuousExpected)),
						Actual:         strPtr(cp.NumberRaw),
						ParagraphIndex: paraIndexPtr(cp.Paragraph),
					}, false)
				}
				continuousExpected = cp.SeqNum + 1
			case "per_section":
				if cp.CurrentSectionNum > 0 && cp.SectionNum != cp.CurrentSectionNum {
					b.add(domain.GostIssue{
						RuleCode:       rule.RuleCode,
						Severity:       rule.severity(),
						Message:        withGostRef(fmt.Sprintf("Номер раздела в подписи (%s %s) не соответствует текущему разделу %d", kindLabel, cp.NumberRaw, cp.CurrentSectionNum), rule.GostRef),
						Chapter:        cp.Chapter,
						Quote:          makeQuote(cp.Paragraph.Text),
						Expected:       strPtr(fmt.Sprintf("%d.%d", cp.CurrentSectionNum, perSectionExpected[cp.CurrentSectionNum]+1)),
						Actual:         strPtr(cp.NumberRaw),
						ParagraphIndex: paraIndexPtr(cp.Paragraph),
					}, false)
				}
				exp := perSectionExpected[cp.SectionNum] + 1
				if cp.SeqNum != exp {
					b.add(domain.GostIssue{
						RuleCode:       rule.RuleCode,
						Severity:       rule.severity(),
						Message:        withGostRef(fmt.Sprintf("Нарушена нумерация (%s) в разделе %d", kindLabel, cp.SectionNum), rule.GostRef),
						Chapter:        cp.Chapter,
						Quote:          makeQuote(cp.Paragraph.Text),
						Expected:       strPtr(fmt.Sprintf("%d.%d", cp.SectionNum, exp)),
						Actual:         strPtr(cp.NumberRaw),
						ParagraphIndex: paraIndexPtr(cp.Paragraph),
					}, false)
				}
				perSectionExpected[cp.SectionNum] = cp.SeqNum
			}
		}
	}
}

func checkCaptionStyle(rule CaptionStyleRule, kindLabel string, cp *ParsedCaption, b *issueCollector) {
	if !rule.Enabled || cp == nil || cp.Paragraph == nil {
		return
	}
	p := cp.Paragraph
	q := makeQuote(p.Text)
	pIdx := paraIndexPtr(p)

	if cp.MisplacedPosition {
		posDesc := "под объектом"
		if strings.EqualFold(rule.Position, "above") {
			posDesc = "над объектом"
		}
		b.add(domain.GostIssue{
			RuleCode:       rule.RuleCode,
			Severity:       rule.severity(),
			Message:        withGostRef(fmt.Sprintf("Неверное расположение подписи (%s): подпись должна находиться %s", kindLabel, posDesc), rule.GostRef),
			Chapter:        cp.Chapter,
			Quote:          q,
			Expected:       strPtr(posDesc),
			Actual:         strPtr("неверная сторона объекта"),
			ParagraphIndex: pIdx,
		}, false)
	}

	if cp.IsForbidden {
		b.add(domain.GostIssue{
			RuleCode:       rule.RuleCode,
			Severity:       rule.severity(),
			Message:        withGostRef(fmt.Sprintf("Запрещённое сокращение в подписи (%s): пишите слово «%s» полностью", kindLabel, rule.Prefix), rule.GostRef),
			Chapter:        cp.Chapter,
			Quote:          q,
			Expected:       strPtr(rule.Prefix),
			Actual:         strPtr(cp.Prefix),
			ParagraphIndex: pIdx,
		}, true)
	}

	// In MS Word, single-line table/listing captions inherit "justify" from Normal and render identically to "left".
	captionAlignOK := rule.Alignment == "" || p.Style.Alignment == rule.Alignment ||
		(rule.Alignment == "left" && p.Style.Alignment == "justify" && !strings.Contains(p.Text, "\n") && utf8.RuneCountInString(strings.TrimSpace(p.Text)) <= 90)
	if !captionAlignOK {
		b.add(domain.GostIssue{
			RuleCode:       rule.RuleCode,
			Severity:       rule.severity(),
			Message:        withGostRef(fmt.Sprintf("Неверное выравнивание подписи (%s)", kindLabel), rule.GostRef),
			Chapter:        cp.Chapter,
			Quote:          q,
			Expected:       strPtr(alignLabel(rule.Alignment)),
			Actual:         strPtr(alignLabel(p.Style.Alignment)),
			ParagraphIndex: pIdx,
		}, true)
	}

	if !approxEqual(p.Style.FirstLineIndentCM, rule.FirstLineIndentCM, rule.FirstLineIndentToleranceCM) {
		b.add(domain.GostIssue{
			RuleCode:       rule.RuleCode,
			Severity:       rule.severity(),
			Message:        withGostRef(fmt.Sprintf("Неверный абзацный отступ подписи (%s)", kindLabel), rule.GostRef),
			Chapter:        cp.Chapter,
			Quote:          q,
			Expected:       strPtr(formatCM(rule.FirstLineIndentCM)),
			Actual:         strPtr(formatCM(p.Style.FirstLineIndentCM)),
			ParagraphIndex: pIdx,
		}, true)
	}

	badFont, badSize, hasBadSize, badColor := checkParagraphRunTypography(
		p, rule.AllowedFontFamilies, rule.FontSizeMinPT, rule.FontSizeMaxPT, rule.FontSizeTolerancePT, rule.AllowedColorHex,
	)
	if badFont != "" {
		b.add(domain.GostIssue{
			RuleCode:       rule.RuleCode,
			Severity:       rule.severity(),
			Message:        withGostRef(fmt.Sprintf("Неверный шрифт подписи (%s)", kindLabel), rule.GostRef),
			Chapter:        cp.Chapter,
			Quote:          q,
			Expected:       strPtr(strings.Join(rule.AllowedFontFamilies, ", ")),
			Actual:         strPtr(badFont),
			ParagraphIndex: pIdx,
		}, true)
	}
	if hasBadSize {
		b.add(domain.GostIssue{
			RuleCode:       rule.RuleCode,
			Severity:       rule.severity(),
			Message:        withGostRef(fmt.Sprintf("Неверный размер шрифта подписи (%s)", kindLabel), rule.GostRef),
			Chapter:        cp.Chapter,
			Quote:          q,
			Expected:       strPtr(formatPTRange(rule.FontSizeMinPT, rule.FontSizeMaxPT)),
			Actual:         strPtr(formatPT(badSize)),
			ParagraphIndex: pIdx,
		}, true)
	}
	if badColor != "" {
		b.add(domain.GostIssue{
			RuleCode:       rule.RuleCode,
			Severity:       rule.severity(),
			Message:        withGostRef(fmt.Sprintf("Неверный цвет шрифта подписи (%s)", kindLabel), rule.GostRef),
			Chapter:        cp.Chapter,
			Quote:          q,
			Expected:       strPtr("чёрный (#000000)"),
			Actual:         strPtr("#" + badColor),
			ParagraphIndex: pIdx,
		}, true)
	}

	var reportedBold, reportedItalic, reportedUnderline bool
	for _, r := range nonEmptyRuns(p) {
		if !hasLettersOrDigits(r.Text) {
			continue
		}
		if !reportedBold && !rule.Bold && r.Style.Bold {
			reportedBold = true
			b.add(domain.GostIssue{
				RuleCode:       rule.RuleCode,
				Severity:       rule.severity(),
				Message:        withGostRef(fmt.Sprintf("Подпись (%s) не должна быть полужирной", kindLabel), rule.GostRef),
				Chapter:        cp.Chapter,
				Quote:          q,
				Expected:       strPtr("обычное начертание"),
				Actual:         strPtr("полужирное"),
				ParagraphIndex: pIdx,
			}, true)
		}
		if !reportedItalic && !rule.Italic && r.Style.Italic && !hasOnlyLatinLetters(r.Text) {
			reportedItalic = true
			b.add(domain.GostIssue{
				RuleCode:       rule.RuleCode,
				Severity:       rule.severity(),
				Message:        withGostRef(fmt.Sprintf("Подпись (%s) не должна быть выделена курсивом", kindLabel), rule.GostRef),
				Chapter:        cp.Chapter,
				Quote:          q,
				Expected:       strPtr("обычное начертание"),
				Actual:         strPtr("курсив"),
				ParagraphIndex: pIdx,
			}, true)
		}
		if !reportedUnderline && rule.ForbidUnderline && r.Style.Underline {
			reportedUnderline = true
			b.add(domain.GostIssue{
				RuleCode:       rule.RuleCode,
				Severity:       rule.severity(),
				Message:        withGostRef(fmt.Sprintf("Подчёркивание в подписи (%s) запрещено", kindLabel), rule.GostRef),
				Chapter:        cp.Chapter,
				Quote:          q,
				Expected:       strPtr("без подчёркивания"),
				Actual:         strPtr("подчёркнутый текст"),
				ParagraphIndex: pIdx,
			}, true)
		}
	}

	if rule.RequireTitle && !cp.HasTitle {
		b.add(domain.GostIssue{
			RuleCode:       rule.RuleCode,
			Severity:       rule.severity(),
			Message:        withGostRef(fmt.Sprintf("В подписи (%s) отсутствует наименование после номера", kindLabel), rule.GostRef),
			Chapter:        cp.Chapter,
			Quote:          q,
			Expected:       strPtr(fmt.Sprintf("%s %s — Наименование", rule.Prefix, cp.NumberRaw)),
			Actual:         strPtr(strings.TrimSpace(p.Text)),
			ParagraphIndex: pIdx,
		}, true)
	} else if cp.HasTitle {
		if len(rule.AllowedDashes) > 0 && (!cp.HasDash || !containsStr(rule.AllowedDashes, cp.Dash)) {
			b.add(domain.GostIssue{
				RuleCode:       rule.RuleCode,
				Severity:       rule.severity(),
				Message:        withGostRef(fmt.Sprintf("После номера в подписи (%s) должно стоять тире перед наименованием", kindLabel), rule.GostRef),
				Chapter:        cp.Chapter,
				Quote:          q,
				Expected:       strPtr(fmt.Sprintf("%s %s — ...", rule.Prefix, cp.NumberRaw)),
				Actual:         strPtr(strings.TrimSpace(p.Text)),
				ParagraphIndex: pIdx,
			}, true)
		}
		if rule.RequireTitleCapitalized && !firstLetterIsUpper(cp.Title) {
			b.add(domain.GostIssue{
				RuleCode:       rule.RuleCode,
				Severity:       rule.severity(),
				Message:        withGostRef(fmt.Sprintf("Наименование в подписи (%s) должно начинаться с прописной буквы", kindLabel), rule.GostRef),
				Chapter:        cp.Chapter,
				Quote:          q,
				Expected:       strPtr("с прописной буквы"),
				Actual:         strPtr(cp.Title),
				ParagraphIndex: pIdx,
			}, true)
		}
	}

	if rule.ForbidTrailingDot && hasTrailingPeriodNotAbbrev(p.Text) {
		b.add(domain.GostIssue{
			RuleCode:       rule.RuleCode,
			Severity:       rule.severity(),
			Message:        withGostRef(fmt.Sprintf("Точка в конце подписи (%s) не ставится", kindLabel), rule.GostRef),
			Chapter:        cp.Chapter,
			Quote:          q,
			Expected:       strPtr("без точки в конце"),
			Actual:         strPtr("заканчивается точкой"),
			ParagraphIndex: pIdx,
		}, true)
	}

	if rule.ForbidHyphenation && hasTrailingHyphenWordBreak(p.Text) {
		b.add(domain.GostIssue{
			RuleCode:       rule.RuleCode,
			Severity:       rule.severity(),
			Message:        withGostRef(fmt.Sprintf("Перенос слов в подписи (%s) не допускается", kindLabel), rule.GostRef),
			Chapter:        cp.Chapter,
			Quote:          q,
			ParagraphIndex: pIdx,
		}, true)
	}
}
