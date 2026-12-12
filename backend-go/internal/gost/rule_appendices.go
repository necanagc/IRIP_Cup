package gost

import (
	"backend-go/internal/domain"
	"fmt"
	"strings"
)

type appendicesRule struct{}

func (appendicesRule) Name() string { return "appendices" }

var (
	validCyrillicAppendixOrder = []string{"А", "Б", "В", "Г", "Д", "Е", "Ж", "И", "К", "Л", "М", "Н", "П", "Р", "С", "Т", "У", "Ф", "Х", "Ц", "Ш", "Щ", "Э", "Ю", "Я"}
	validLatinAppendixOrder    = []string{"A", "B", "C", "D", "E", "F", "G", "H", "J", "K", "L", "M", "N", "P", "Q", "R", "S", "T", "U", "V", "W", "X", "Y", "Z"}
)

func (appendicesRule) Check(ad *AnalyzedDocument, cfg *ProfileConfig, b *issueCollector) {
	r := cfg.Appendices.Format
	if !r.Enabled || len(ad.Appendices) == 0 {
		return
	}

	seqPos := 0
	alphabetSet := false
	useLatinAlphabet := false
	for _, app := range ad.Appendices {
		p := app.Paragraph
		q := makeQuote(p.Text)
		pIdx := paraIndexPtr(p)

		// Numeric designation (e.g. "Приложение 1") instead of Cyrillic letters (А, Б, В...)
		isNumeric := len(app.Letter) > 0 && app.Letter[0] >= '0' && app.Letter[0] <= '9'
		if isNumeric {
			b.add(domain.GostIssue{
				RuleCode:       r.RuleCode,
				Severity:       r.severity(),
				Message:        withGostRef("Приложения должны обозначаться прописными буквами кириллицы (А, Б, В...), а не цифрами", r.GostRef),
				Chapter:        app.Chapter,
				Quote:          q,
				Expected:       strPtr("ПРИЛОЖЕНИЕ А"),
				Actual:         strPtr("ПРИЛОЖЕНИЕ " + app.Letter),
				ParagraphIndex: pIdx,
			}, false)
		} else if containsStr(r.ForbiddenCyrillicLetters, app.Letter) || containsStr(r.ForbiddenLatinLetters, app.Letter) {
			b.add(domain.GostIssue{
				RuleCode:       r.RuleCode,
				Severity:       r.severity(),
				Message:        withGostRef(fmt.Sprintf("Буква «%s» запрещена ГОСТ для обозначения приложений", app.Letter), r.GostRef),
				Chapter:        app.Chapter,
				Quote:          q,
				Expected:       strPtr("исключить Ё, З, Й, О, Ч, Ъ, Ы, Ь (и лат. I, O)"),
				Actual:         strPtr("ПРИЛОЖЕНИЕ " + app.Letter),
				ParagraphIndex: pIdx,
			}, false)
		} else if r.RequireSequential {
			isLatin := app.Letter >= "A" && app.Letter <= "Z"
			if !alphabetSet {
				alphabetSet = true
				useLatinAlphabet = isLatin
			}
			order := validCyrillicAppendixOrder
			if useLatinAlphabet {
				order = validLatinAppendixOrder
			}
			if isLatin != useLatinAlphabet {
				expLetter := ""
				if seqPos < len(order) {
					expLetter = order[seqPos]
				}
				b.add(domain.GostIssue{
					RuleCode:       r.RuleCode,
					Severity:       r.severity(),
					Message:        withGostRef("В обозначениях приложений смешаны кириллица и латиница", r.GostRef),
					Chapter:        app.Chapter,
					Quote:          q,
					Expected:       strPtr("ПРИЛОЖЕНИЕ " + expLetter),
					Actual:         strPtr("ПРИЛОЖЕНИЕ " + app.Letter),
					ParagraphIndex: pIdx,
				}, false)
				seqPos++
			} else {
				if seqPos < len(order) && app.Letter != order[seqPos] {
					b.add(domain.GostIssue{
						RuleCode:       r.RuleCode,
						Severity:       r.severity(),
						Message:        withGostRef("Нарушена алфавитная последовательность обозначений приложений", r.GostRef),
						Chapter:        app.Chapter,
						Quote:          q,
						Expected:       strPtr("ПРИЛОЖЕНИЕ " + order[seqPos]),
						Actual:         strPtr("ПРИЛОЖЕНИЕ " + app.Letter),
						ParagraphIndex: pIdx,
					}, false)
				}
				// Re-synchronize sequence to the actual letter so a single skipped letter does not cascade to every subsequent appendix.
				synced := false
				for idx, l := range order {
					if l == app.Letter {
						seqPos = idx + 1
						synced = true
						break
					}
				}
				if !synced {
					seqPos++
				}
			}
		}

		// Start on new page
		if r.StartNewPage && !startsNewPageOrSection(ad, p) {
			b.add(domain.GostIssue{
				RuleCode:       r.RuleCode,
				Severity:       r.severity(),
				Message:        withGostRef("Каждое приложение должно начинаться с новой страницы", r.GostRef),
				Chapter:        app.Chapter,
				Quote:          q,
				Expected:       strPtr("с новой страницы"),
				Actual:         strPtr("нет разрыва страницы перед приложением"),
				ParagraphIndex: pIdx,
			}, false)
		}

		// Alignment
		if r.Alignment != "" && p.Style.Alignment != r.Alignment {
			b.add(domain.GostIssue{
				RuleCode:       r.RuleCode,
				Severity:       r.severity(),
				Message:        withGostRef("Заголовок приложения должен быть выровнен по центру", r.GostRef),
				Chapter:        app.Chapter,
				Quote:          q,
				Expected:       strPtr(alignLabel(r.Alignment)),
				Actual:         strPtr(alignLabel(p.Style.Alignment)),
				ParagraphIndex: pIdx,
			}, true)
		}

		// Typography
		badFont, badSize, hasBadSize, badColor := checkParagraphRunTypography(
			p, r.AllowedFontFamilies, r.FontSizeMinPT, r.FontSizeMaxPT, r.FontSizeTolerancePT, r.AllowedColorHex,
		)
		if badFont != "" {
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode, Severity: r.severity(),
				Message:  withGostRef("Неверный шрифт заголовка приложения", r.GostRef),
				Chapter:  app.Chapter, Quote: q, Expected: strPtr(strings.Join(r.AllowedFontFamilies, ", ")), Actual: strPtr(badFont), ParagraphIndex: pIdx,
			}, true)
		}
		if hasBadSize {
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode, Severity: r.severity(),
				Message:  withGostRef("Неверный размер шрифта заголовка приложения", r.GostRef),
				Chapter:  app.Chapter, Quote: q, Expected: strPtr(formatPTRange(r.FontSizeMinPT, r.FontSizeMaxPT)), Actual: strPtr(formatPT(badSize)), ParagraphIndex: pIdx,
			}, true)
		}
		if badColor != "" {
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode, Severity: r.severity(),
				Message:  withGostRef("Неверный цвет заголовка приложения", r.GostRef),
				Chapter:  app.Chapter, Quote: q, Expected: strPtr("чёрный (#000000)"), Actual: strPtr("#" + badColor), ParagraphIndex: pIdx,
			}, true)
		}

		// Title checks (either on separate TitlePara or inline on p)
		titlePara := app.TitlePara
		if titlePara == nil {
			titlePara = p
		} else {
			// Also validate typography & alignment of separate appendix title paragraph.
			tq := makeQuote(titlePara.Text)
			tpIdx := paraIndexPtr(titlePara)
			if r.Alignment != "" && titlePara.Style.Alignment != r.Alignment {
				b.add(domain.GostIssue{
					RuleCode: r.RuleCode, Severity: r.severity(),
					Message:  withGostRef("Наименование приложения должно быть выровнено по центру", r.GostRef),
					Chapter:  app.Chapter, Quote: tq, Expected: strPtr(alignLabel(r.Alignment)), Actual: strPtr(alignLabel(titlePara.Style.Alignment)), ParagraphIndex: tpIdx,
				}, true)
			}
			tFont, tSize, tHasBadSize, tColor := checkParagraphRunTypography(
				titlePara, r.AllowedFontFamilies, r.FontSizeMinPT, r.FontSizeMaxPT, r.FontSizeTolerancePT, r.AllowedColorHex,
			)
			if tFont != "" {
				b.add(domain.GostIssue{
					RuleCode: r.RuleCode, Severity: r.severity(),
					Message:  withGostRef("Неверный шрифт наименования приложения", r.GostRef),
					Chapter:  app.Chapter, Quote: tq, Expected: strPtr(strings.Join(r.AllowedFontFamilies, ", ")), Actual: strPtr(tFont), ParagraphIndex: tpIdx,
				}, true)
			}
			if tHasBadSize {
				b.add(domain.GostIssue{
					RuleCode: r.RuleCode, Severity: r.severity(),
					Message:  withGostRef("Неверный размер шрифта наименования приложения", r.GostRef),
					Chapter:  app.Chapter, Quote: tq, Expected: strPtr(formatPTRange(r.FontSizeMinPT, r.FontSizeMaxPT)), Actual: strPtr(formatPT(tSize)), ParagraphIndex: tpIdx,
				}, true)
			}
			if tColor != "" {
				b.add(domain.GostIssue{
					RuleCode: r.RuleCode, Severity: r.severity(),
					Message:  withGostRef("Неверный цвет наименования приложения", r.GostRef),
					Chapter:  app.Chapter, Quote: tq, Expected: strPtr("чёрный (#000000)"), Actual: strPtr("#" + tColor), ParagraphIndex: tpIdx,
				}, true)
			}
		}
		if app.Title != "" {
			if r.TitleFirstCharUppercase && !firstLetterIsUpper(app.Title) {
				b.add(domain.GostIssue{
					RuleCode: r.RuleCode, Severity: r.severity(),
					Message:  withGostRef("Наименование приложения должно начинаться с прописной буквы", r.GostRef),
					Chapter:  app.Chapter, Quote: makeQuote(titlePara.Text), Expected: strPtr("с прописной буквы"), Actual: strPtr(app.Title), ParagraphIndex: paraIndexPtr(titlePara),
				}, true)
			}
			if r.TitleBold && !isParagraphMostlyBold(titlePara) {
				b.add(domain.GostIssue{
					RuleCode: r.RuleCode, Severity: r.severity(),
					Message:  withGostRef("Наименование приложения должно быть выделено полужирным шрифтом", r.GostRef),
					Chapter:  app.Chapter, Quote: makeQuote(titlePara.Text), Expected: strPtr("полужирный"), Actual: strPtr("обычный"), ParagraphIndex: paraIndexPtr(titlePara),
				}, true)
			}
		}

		if r.ForbidTrailingDot && hasTrailingPeriodNotAbbrev(titlePara.Text) {
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode, Severity: r.severity(),
				Message:  withGostRef("Точка в конце заголовка приложения не ставится", r.GostRef),
				Chapter:  app.Chapter, Quote: makeQuote(titlePara.Text), Expected: strPtr("без точки в конце"), Actual: strPtr(strings.TrimSpace(titlePara.Text)), ParagraphIndex: paraIndexPtr(titlePara),
			}, true)
		}
	}
}
