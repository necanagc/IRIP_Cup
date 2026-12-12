package gost

import (
	"backend-go/internal/docx"
	"backend-go/internal/domain"
	"fmt"
	"strings"
)

type headingsRule struct{}

func (headingsRule) Name() string { return "headings" }

func (headingsRule) Check(ad *AnalyzedDocument, cfg *ProfileConfig, b *issueCollector) {
	hc := cfg.Headings

	// 4.1 Structural headings style & new page
	for _, sm := range ad.StructuralOrdered {
		if sm.Paragraph == nil || sm.Key == "title_page" || sm.Key == "main_body" || sm.Key == "appendices" {
			continue
		}
		p := sm.Paragraph
		chap := strPtr(sm.MatchedText)
		q := makeQuote(p.Text)
		pIdx := paraIndexPtr(p)

		if hc.Structural.Style.Enabled {
			checkStructuralHeadingStyle(hc.Structural.Style, p, chap, b)
		}
		if hc.Structural.NewPage.Enabled {
			if !startsNewPageOrSection(ad, p) {
				b.add(domain.GostIssue{
					RuleCode:       hc.Structural.NewPage.RuleCode,
					Severity:       hc.Structural.NewPage.severity(),
					Message:        withGostRef(fmt.Sprintf("Структурный элемент «%s» должен начинаться с новой страницы", sm.MatchedText), hc.Structural.NewPage.GostRef),
					Chapter:        chap,
					Quote:          q,
					Expected:       strPtr("разрыв страницы или «с новой страницы» перед заголовком"),
					Actual:         strPtr("начинается на текущей странице"),
					ParagraphIndex: pIdx,
				}, false)
			}
		}
	}

	// 4.2 Numbered section headings
	if len(ad.SectionHeadings) == 0 {
		return
	}

	// Style, level1 new page, keep_with_next, no_hyphenation
	for _, sh := range ad.SectionHeadings {
		p := sh.Paragraph
		q := makeQuote(p.Text)
		pIdx := paraIndexPtr(p)

		if hc.Sections.Style.Enabled {
			checkSectionHeadingStyle(hc.Sections.Style, sh, b)
		}

		if hc.Sections.Level1NewPage.Enabled && sh.Depth == 1 {
			if !startsNewPageOrSection(ad, p) {
				b.add(domain.GostIssue{
					RuleCode:       hc.Sections.Level1NewPage.RuleCode,
					Severity:       hc.Sections.Level1NewPage.severity(),
					Message:        withGostRef("Каждый раздел 1-го уровня должен начинаться с новой страницы", hc.Sections.Level1NewPage.GostRef),
					Chapter:        sh.Chapter,
					Quote:          q,
					Expected:       strPtr("с новой страницы"),
					Actual:         strPtr("нет явного разрыва страницы перед разделом"),
					ParagraphIndex: pIdx,
				}, false)
			}
		}

		if hc.Sections.KeepWithNext.Enabled && !p.Style.KeepWithNext {
			b.add(domain.GostIssue{
				RuleCode:       hc.Sections.KeepWithNext.RuleCode,
				Severity:       hc.Sections.KeepWithNext.severity(),
				Message:        withGostRef("У заголовка раздела рекомендуется включить свойство «Не отрывать от следующего» (keepWithNext)", hc.Sections.KeepWithNext.GostRef),
				Chapter:        sh.Chapter,
				Quote:          q,
				Expected:       strPtr("keepWithNext = true"),
				Actual:         strPtr("keepWithNext = false"),
				ParagraphIndex: pIdx,
			}, true)
		}

		if hc.Sections.NoHyphenation.Enabled {
			if hasTrailingHyphenWordBreak(p.Text) || (ad.Doc.AutoHyphenation && !p.Style.SuppressHyphens) {
				b.add(domain.GostIssue{
					RuleCode:       hc.Sections.NoHyphenation.RuleCode,
					Severity:       hc.Sections.NoHyphenation.severity(),
					Message:        withGostRef("Переносы слов в заголовках не допускаются", hc.Sections.NoHyphenation.GostRef),
					Chapter:        sh.Chapter,
					Quote:          q,
					Expected:       strPtr("запрет переносов в заголовке"),
					Actual:         strPtr("переносы разрешены или присутствуют"),
					ParagraphIndex: pIdx,
				}, true)
			}
		}
	}

	// 4.3 Numbering depth & sequential order
	if hc.Sections.Numbering.Enabled {
		checkSectionNumbering(hc.Sections.Numbering, ad.SectionHeadings, b)
	}

	// 4.4 Single subsection check (6.4.3): if section 2 has 2.1, it should have 2.2.
	if hc.Sections.SingleSubsection.Enabled {
		checkSingleSubsections(hc.Sections.SingleSubsection, ad.SectionHeadings, b)
	}
}

func checkStructuralHeadingStyle(r StructuralHeadingStyleRule, p *docx.Paragraph, chap *string, b *issueCollector) {
	q := makeQuote(p.Text)
	pIdx := paraIndexPtr(p)
	trimmed := strings.TrimSpace(p.Text)

	badFont, badSize, hasBadSize, badColor := checkParagraphRunTypography(
		p, r.AllowedFontFamilies, r.FontSizeMinPT, r.FontSizeMaxPT, r.FontSizeTolerancePT, r.AllowedColorHex,
	)
	if badFont != "" {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Неверный шрифт заголовка структурного элемента", r.GostRef),
			Chapter:  chap, Quote: q, Expected: strPtr(strings.Join(r.AllowedFontFamilies, ", ")), Actual: strPtr(badFont), ParagraphIndex: pIdx,
		}, true)
	}
	if hasBadSize {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Неверный размер шрифта заголовка структурного элемента", r.GostRef),
			Chapter:  chap, Quote: q, Expected: strPtr(formatPTRange(r.FontSizeMinPT, r.FontSizeMaxPT)), Actual: strPtr(formatPT(badSize)), ParagraphIndex: pIdx,
		}, true)
	}
	if badColor != "" {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Неверный цвет заголовка структурного элемента", r.GostRef),
			Chapter:  chap, Quote: q, Expected: strPtr("чёрный (#000000)"), Actual: strPtr("#" + badColor), ParagraphIndex: pIdx,
		}, true)
	}

	runs := nonEmptyRuns(p)
	if r.Bold && len(runs) > 0 && !isParagraphMostlyBold(p) {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Заголовок структурного элемента должен быть выделен полужирным шрифтом", r.GostRef),
			Chapter:  chap, Quote: q, Expected: strPtr("полужирный"), Actual: strPtr("обычный"), ParagraphIndex: pIdx,
		}, true)
	}
	for _, run := range runs {
		if !r.Italic && run.Style.Italic {
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode, Severity: r.severity(),
				Message:  withGostRef("Заголовок структурного элемента не должен быть курсивным", r.GostRef),
				Chapter:  chap, Quote: q, Expected: strPtr("без курсива"), Actual: strPtr("курсив"), ParagraphIndex: pIdx,
			}, true)
			break
		}
		if r.ForbidUnderline && run.Style.Underline {
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode, Severity: r.severity(),
				Message:  withGostRef("Подчёркивание заголовка структурного элемента запрещено", r.GostRef),
				Chapter:  chap, Quote: q, Expected: strPtr("без подчёркивания"), Actual: strPtr("подчёркнутый"), ParagraphIndex: pIdx,
			}, true)
			break
		}
	}

	allCapsStyled := len(runs) > 0
	for _, run := range runs {
		if !run.Style.AllCaps {
			allCapsStyled = false
			break
		}
	}
	if r.Uppercase && !isAllUppercaseText(trimmed) && !allCapsStyled {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Заголовок структурного элемента должен быть набран ПРОПИСНЫМИ буквами", r.GostRef),
			Chapter:  chap, Quote: q, Expected: strPtr(strings.ToUpper(trimmed)), Actual: strPtr(trimmed), ParagraphIndex: pIdx,
		}, true)
	}

	if r.Alignment != "" && p.Style.Alignment != r.Alignment {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Заголовок структурного элемента должен быть выровнен по центру", r.GostRef),
			Chapter:  chap, Quote: q, Expected: strPtr(alignLabel(r.Alignment)), Actual: strPtr(alignLabel(p.Style.Alignment)), ParagraphIndex: pIdx,
		}, true)
	}

	if !approxEqual(p.Style.FirstLineIndentCM, r.FirstLineIndentCM, r.FirstLineIndentToleranceCM) {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Заголовок структурного элемента не должен иметь абзацного отступа", r.GostRef),
			Chapter:  chap, Quote: q, Expected: strPtr(formatCM(r.FirstLineIndentCM)), Actual: strPtr(formatCM(p.Style.FirstLineIndentCM)), ParagraphIndex: pIdx,
		}, true)
	}

	if r.ForbidTrailingDot && hasTrailingPeriodNotAbbrev(trimmed) {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Точка в конце заголовка структурного элемента не ставится", r.GostRef),
			Chapter:  chap, Quote: q, Expected: strPtr("без точки в конце"), Actual: strPtr(trimmed), ParagraphIndex: pIdx,
		}, true)
	}
}

func checkSectionHeadingStyle(r SectionHeadingStyleRule, sh *SectionHeadingInfo, b *issueCollector) {
	p := sh.Paragraph
	q := makeQuote(p.Text)
	pIdx := paraIndexPtr(p)
	trimmed := strings.TrimSpace(p.Text)

	badFont, badSize, hasBadSize, badColor := checkParagraphRunTypography(
		p, r.AllowedFontFamilies, r.FontSizeMinPT, r.FontSizeMaxPT, r.FontSizeTolerancePT, r.AllowedColorHex,
	)
	if badFont != "" {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Неверный шрифт заголовка раздела", r.GostRef),
			Chapter:  sh.Chapter, Quote: q, Expected: strPtr(strings.Join(r.AllowedFontFamilies, ", ")), Actual: strPtr(badFont), ParagraphIndex: pIdx,
		}, true)
	}
	if hasBadSize {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Неверный размер шрифта заголовка раздела", r.GostRef),
			Chapter:  sh.Chapter, Quote: q, Expected: strPtr(formatPTRange(r.FontSizeMinPT, r.FontSizeMaxPT)), Actual: strPtr(formatPT(badSize)), ParagraphIndex: pIdx,
		}, true)
	}
	if badColor != "" {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Неверный цвет заголовка раздела", r.GostRef),
			Chapter:  sh.Chapter, Quote: q, Expected: strPtr("чёрный (#000000)"), Actual: strPtr("#" + badColor), ParagraphIndex: pIdx,
		}, true)
	}

	runs := nonEmptyRuns(p)
	if r.Bold && len(runs) > 0 && !isParagraphMostlyBold(p) {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Заголовок раздела должен быть выделен полужирным шрифтом", r.GostRef),
			Chapter:  sh.Chapter, Quote: q, Expected: strPtr("полужирный"), Actual: strPtr("обычный"), ParagraphIndex: pIdx,
		}, true)
	}
	for _, run := range runs {
		if !r.Italic && run.Style.Italic {
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode, Severity: r.severity(),
				Message:  withGostRef("Заголовок раздела не должен быть курсивным", r.GostRef),
				Chapter:  sh.Chapter, Quote: q, Expected: strPtr("без курсива"), Actual: strPtr("курсив"), ParagraphIndex: pIdx,
			}, true)
			break
		}
		if r.ForbidUnderline && run.Style.Underline {
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode, Severity: r.severity(),
				Message:  withGostRef("Подчёркивание заголовков запрещено", r.GostRef),
				Chapter:  sh.Chapter, Quote: q, Expected: strPtr("без подчёркивания"), Actual: strPtr("подчёркнутый"), ParagraphIndex: pIdx,
			}, true)
			break
		}
	}

	if r.RequireFirstCharUppercase && !firstLetterIsUpper(sh.Title) {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Заголовок раздела должен начинаться с прописной буквы", r.GostRef),
			Chapter:  sh.Chapter, Quote: q, Expected: strPtr("с прописной буквы"), Actual: strPtr(sh.Title), ParagraphIndex: pIdx,
		}, true)
	}

	if r.ForbidAllCaps && (isMostlyAllCaps(sh.Title) || isParagraphAllCapsStyled(p)) {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Заголовок раздела не должен быть набран целиком прописными буквами", r.GostRef),
			Chapter:  sh.Chapter, Quote: q, Expected: strPtr("с прописной буквы (не ВСЕ ПРОПИСНЫЕ)"), Actual: strPtr(sh.Title), ParagraphIndex: pIdx,
		}, true)
	}

	if len(r.AllowedAlignments) > 0 && !containsStr(r.AllowedAlignments, p.Style.Alignment) {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Неверное выравнивание заголовка раздела", r.GostRef),
			Chapter:  sh.Chapter, Quote: q, Expected: strPtr("по левому краю или по ширине"), Actual: strPtr(alignLabel(p.Style.Alignment)), ParagraphIndex: pIdx,
		}, true)
	}

	visualIndent := p.Style.LeftIndentCM - p.Style.HangingIndentCM + p.Style.FirstLineIndentCM
	if !approxEqual(visualIndent, r.FirstLineIndentCM, r.FirstLineIndentToleranceCM) {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Неверный абзацный отступ заголовка раздела", r.GostRef),
			Chapter:  sh.Chapter, Quote: q, Expected: strPtr(formatCM(r.FirstLineIndentCM)), Actual: strPtr(formatCM(visualIndent)), ParagraphIndex: pIdx,
		}, true)
	}

	if sh.HasWordPrefix {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Заголовки разделов нумеруются без слов «Глава» / «Раздел»", r.GostRef),
			Chapter:  sh.Chapter, Quote: q, Expected: strPtr(sh.RawNumber + " " + sh.Title), Actual: strPtr(trimmed), ParagraphIndex: pIdx,
		}, true)
	}

	if r.ForbidDotAfterNumber && sh.HasDotAfterNumber {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("После номера раздела/подраздела точка не ставится", r.GostRef),
			Chapter:  sh.Chapter, Quote: q, Expected: strPtr(sh.RawNumber + " " + sh.Title), Actual: strPtr(trimmed), ParagraphIndex: pIdx,
		}, true)
	}

	if r.ForbidTrailingDot && hasTrailingPeriodNotAbbrev(trimmed) {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode, Severity: r.severity(),
			Message:  withGostRef("Точка в конце заголовка раздела не ставится", r.GostRef),
			Chapter:  sh.Chapter, Quote: q, Expected: strPtr("без точки в конце"), Actual: strPtr(trimmed), ParagraphIndex: pIdx,
		}, true)
	}
}

func checkSectionNumbering(r SectionHeadingNumberingRule, headings []*SectionHeadingInfo, b *issueCollector) {
	// Track last seen child number for each parent prefix ("" for top-level), seen prefixes,
	// and currently open ancestor prefixes so subsections of an earlier section (e.g. "1.2" after "2") are caught.
	lastChild := make(map[string]int)
	seenPrefix := make(map[string]bool)
	var activeChain []string
	for _, sh := range headings {
		q := makeQuote(sh.Paragraph.Text)
		pIdx := paraIndexPtr(sh.Paragraph)

		if r.MaxDepth > 0 && sh.Depth > r.MaxDepth {
			b.add(domain.GostIssue{
				RuleCode:       r.RuleCode,
				Severity:       r.severity(),
				Message:        withGostRef("Превышена допустимая глубина нумерации разделов", r.GostRef),
				Chapter:        sh.Chapter,
				Quote:          q,
				Expected:       strPtr(fmt.Sprintf("не более %d уровней", r.MaxDepth)),
				Actual:         strPtr(fmt.Sprintf("%d уровней (%s)", sh.Depth, sh.RawNumber)),
				ParagraphIndex: pIdx,
			}, false)
		}

		if r.RequireSequential && len(sh.Numbers) > 0 {
			parentKey := ""
			if len(sh.Numbers) > 1 {
				parentParts := make([]string, len(sh.Numbers)-1)
				for i := 0; i < len(sh.Numbers)-1; i++ {
					parentParts[i] = fmt.Sprintf("%d", sh.Numbers[i])
				}
				parentKey = strings.Join(parentParts, ".")
			}
			inActiveChain := parentKey == ""
			if parentKey != "" {
				for _, anc := range activeChain {
					if anc == parentKey {
						inActiveChain = true
						break
					}
				}
			}
			// Check that a subsection belongs to the currently active parent section.
			if parentKey != "" && !seenPrefix[parentKey] && lastChild[parentKey] == 0 {
				b.add(domain.GostIssue{
					RuleCode:       r.RuleCode,
					Severity:       r.severity(),
					Message:        withGostRef(fmt.Sprintf("Нарушена иерархия нумерации: подраздел %s указан без предшествующего раздела %s", sh.RawNumber, parentKey), r.GostRef),
					Chapter:        sh.Chapter,
					Quote:          q,
					Expected:       strPtr(parentKey),
					Actual:         strPtr(sh.RawNumber),
					ParagraphIndex: pIdx,
				}, false)
			} else if parentKey != "" && seenPrefix[parentKey] && !inActiveChain {
				b.add(domain.GostIssue{
					RuleCode:       r.RuleCode,
					Severity:       r.severity(),
					Message:        withGostRef(fmt.Sprintf("Нарушена иерархия нумерации: подраздел %s расположен вне раздела %s", sh.RawNumber, parentKey), r.GostRef),
					Chapter:        sh.Chapter,
					Quote:          q,
					Expected:       strPtr("подраздел текущего раздела"),
					Actual:         strPtr(sh.RawNumber),
					ParagraphIndex: pIdx,
				}, false)
			}
			expected := lastChild[parentKey] + 1
			actual := sh.Numbers[len(sh.Numbers)-1]
			if actual != expected {
				expStr := fmt.Sprintf("%d", expected)
				if parentKey != "" {
					expStr = parentKey + "." + expStr
				}
				b.add(domain.GostIssue{
					RuleCode:       r.RuleCode,
					Severity:       r.severity(),
					Message:        withGostRef("Нарушена последовательность нумерации разделов", r.GostRef),
					Chapter:        sh.Chapter,
					Quote:          q,
					Expected:       strPtr(expStr),
					Actual:         strPtr(sh.RawNumber),
					ParagraphIndex: pIdx,
				}, false)
			}
			lastChild[parentKey] = actual
			seenPrefix[sh.RawNumber] = true
			// Update active ancestor chain to current heading's path.
			depth := len(sh.Numbers)
			if depth-1 <= len(activeChain) {
				activeChain = append(activeChain[:depth-1], sh.RawNumber)
			} else {
				activeChain = append(activeChain, sh.RawNumber)
			}
		}
	}
}

func checkSingleSubsections(r RuleMeta, headings []*SectionHeadingInfo, b *issueCollector) {
	children := make(map[string][]*SectionHeadingInfo)
	for _, sh := range headings {
		if len(sh.Numbers) < 2 {
			continue
		}
		parentParts := make([]string, len(sh.Numbers)-1)
		for i := 0; i < len(sh.Numbers)-1; i++ {
			parentParts[i] = fmt.Sprintf("%d", sh.Numbers[i])
		}
		parentKey := strings.Join(parentParts, ".")
		children[parentKey] = append(children[parentKey], sh)
	}
	for parent, list := range children {
		if len(list) == 1 {
			only := list[0]
			b.add(domain.GostIssue{
				RuleCode:       r.RuleCode,
				Severity:       r.severity(),
				Message:        withGostRef(fmt.Sprintf("В разделе %s выделен единственный подраздел %s (раздел должен делиться минимум на два подраздела)", parent, only.RawNumber), r.GostRef),
				Chapter:        only.Chapter,
				Quote:          makeQuote(only.Paragraph.Text),
				Expected:       strPtr("минимум 2 подраздела или отсутствие дробления"),
				Actual:         strPtr(only.RawNumber),
				ParagraphIndex: paraIndexPtr(only.Paragraph),
			}, false)
		}
	}
}

// startsNewPageOrSection checks whether paragraph p begins on a new page either via its own
// break property, a preceding inline page break (walking past any consecutive blank lines), or a Word section change.
func startsNewPageOrSection(ad *AnalyzedDocument, p *docx.Paragraph) bool {
	if p == nil {
		return true
	}
	if p.StartsNewPage() {
		return true
	}
	if p.BlockIndex == 0 {
		return true
	}
	for idx := p.BlockIndex - 1; idx >= 0; idx-- {
		prev := ad.Doc.Blocks[idx]
		if prev.Kind == docx.BlockParagraph && prev.Paragraph != nil {
			if prev.Paragraph.SectionIndex < p.SectionIndex || prev.Paragraph.HasInlinePageBreak {
				return true
			}
			if prev.Paragraph.IsEmpty() {
				if prev.Paragraph.HasRenderedPageBreak {
					return true
				}
				continue
			}
			return false
		}
		if prev.Kind == docx.BlockTable && prev.Table != nil {
			return prev.Table.SectionIndex < p.SectionIndex
		}
		return false
	}
	return false
}
