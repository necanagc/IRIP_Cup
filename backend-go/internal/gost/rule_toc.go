package gost

import (
	"backend-go/internal/domain"
	"fmt"
	"strings"
)

type tocRule struct{}

func (tocRule) Name() string { return "toc" }

func (tocRule) Check(ad *AnalyzedDocument, cfg *ProfileConfig, b *issueCollector) {
	tocMatch, hasTOC := ad.StructuralFound["toc"]
	if !hasTOC && len(ad.TOCEntries) == 0 {
		return
	}

	tc := cfg.TOC
	var chap *string
	if tocMatch != nil {
		chap = strPtr(tocMatch.MatchedText)
	} else {
		chap = strPtr("СОДЕРЖАНИЕ")
	}

	// 5.1 Auto TOC field
	if tc.AutoField.Enabled && tc.AutoField.PreferWordTOCField && len(ad.TOCEntries) > 0 {
		hasAuto := ad.HasTOCField
		if !hasAuto {
			for _, e := range ad.TOCEntries {
				if e.IsAutoField {
					hasAuto = true
					break
				}
			}
		}
		if !hasAuto {
			var pIdx *int
			if tocMatch != nil {
				pIdx = paraIndexPtr(tocMatch.Paragraph)
			}
			b.add(domain.GostIssue{
				RuleCode:       tc.AutoField.RuleCode,
				Severity:       tc.AutoField.severity(),
				Message:        withGostRef("Содержание оформлено вручную — рекомендуется использовать автособираемое оглавление Word (поле TOC)", tc.AutoField.GostRef),
				Chapter:        chap,
				Expected:       strPtr("автособираемое оглавление Word"),
				Actual:         strPtr("ручной текст"),
				ParagraphIndex: pIdx,
			}, false)
		}
	}

	// 5.2 TOC entries formatting
	if tc.Formatting.Enabled {
		fr := tc.Formatting
		for _, entry := range ad.TOCEntries {
			p := entry.Paragraph
			q := makeQuote(entry.RawText)
			pIdx := paraIndexPtr(p)

			// In MS Word, TOC1/TOC2/TOC3 inherit "justify" from Normal; single-line TOC entries with a right tab render identically to "left".
			alignOK := fr.Alignment == "" || p.Style.Alignment == fr.Alignment ||
				(fr.Alignment == "left" && p.Style.Alignment == "justify" && (p.HasTab || entry.HasPageNumber))
			if !alignOK {
				b.add(domain.GostIssue{
					RuleCode: fr.RuleCode, Severity: fr.severity(),
					Message:  withGostRef("Неверное выравнивание строки содержания", fr.GostRef),
					Chapter:  chap, Quote: q, Expected: strPtr(alignLabel(fr.Alignment)), Actual: strPtr(alignLabel(p.Style.Alignment)), ParagraphIndex: pIdx,
				}, true)
			}
			if fr.RequirePageNumber && !entry.HasPageNumber {
				b.add(domain.GostIssue{
					RuleCode: fr.RuleCode, Severity: fr.severity(),
					Message:  withGostRef("В строке содержания отсутствует номер страницы", fr.GostRef),
					Chapter:  chap, Quote: q, Expected: strPtr("заголовок и номер страницы справа"), Actual: strPtr(entry.RawText), ParagraphIndex: pIdx,
				}, true)
			}
			if fr.RequireRightTabDotLeader && entry.HasPageNumber && !entry.HasDotLeader {
				b.add(domain.GostIssue{
					RuleCode: fr.RuleCode, Severity: fr.severity(),
					Message:  withGostRef("В строке содержания отсутствует отточие (табуляция с заполнителем точками) до номера страницы", fr.GostRef),
					Chapter:  chap, Quote: q, Expected: strPtr("табуляция по правому краю с отточием"), Actual: strPtr("нет отточия"), ParagraphIndex: pIdx,
				}, true)
			}

			badFont, badSize, hasBadSize, _ := checkParagraphRunTypography(
				p, fr.AllowedFontFamilies, fr.FontSizeMinPT, fr.FontSizeMaxPT, fr.FontSizeTolerancePT, nil,
			)
			// MS Word visually renders TOC hyperlinks in black even when the Hyperlink character style is blue (#0563c1).
			badColor := ""
			for _, r := range nonEmptyRuns(p) {
				if r.IsHyperlink || r.IsField {
					continue
				}
				if !isAllowedColor(r.Style.ColorHex, fr.AllowedColorHex) {
					badColor = r.Style.ColorHex
					break
				}
			}
			if badFont != "" {
				b.add(domain.GostIssue{
					RuleCode: fr.RuleCode, Severity: fr.severity(),
					Message:  withGostRef("Неверный шрифт в содержании", fr.GostRef),
					Chapter:  chap, Quote: q, Expected: strPtr(strings.Join(fr.AllowedFontFamilies, ", ")), Actual: strPtr(badFont), ParagraphIndex: pIdx,
				}, true)
			}
			if hasBadSize {
				b.add(domain.GostIssue{
					RuleCode: fr.RuleCode, Severity: fr.severity(),
					Message:  withGostRef("Неверный размер шрифта в содержании", fr.GostRef),
					Chapter:  chap, Quote: q, Expected: strPtr(formatPTRange(fr.FontSizeMinPT, fr.FontSizeMaxPT)), Actual: strPtr(formatPT(badSize)), ParagraphIndex: pIdx,
				}, true)
			}
			if badColor != "" {
				b.add(domain.GostIssue{
					RuleCode: fr.RuleCode, Severity: fr.severity(),
					Message:  withGostRef("Неверный цвет текста в содержании", fr.GostRef),
					Chapter:  chap, Quote: q, Expected: strPtr("чёрный (#000000)"), Actual: strPtr("#" + badColor), ParagraphIndex: pIdx,
				}, true)
			}

			if !inRange(p.Style.LineSpacing, fr.LineSpacingMin, fr.LineSpacingMax, fr.LineSpacingTolerance) {
				b.add(domain.GostIssue{
					RuleCode: fr.RuleCode, Severity: fr.severity(),
					Message:  withGostRef("Неверный межстрочный интервал в содержании", fr.GostRef),
					Chapter:  chap, Quote: q,
					Expected: strPtr(fmt.Sprintf("%.1f–%.1f", fr.LineSpacingMin, fr.LineSpacingMax)),
					Actual:   strPtr(fmt.Sprintf("%.2f", p.Style.LineSpacing)), ParagraphIndex: pIdx,
				}, true)
			}

			for _, r := range nonEmptyRuns(p) {
				if !fr.Bold && r.Style.Bold {
					b.add(domain.GostIssue{
						RuleCode: fr.RuleCode, Severity: fr.severity(),
						Message:  withGostRef("Строки содержания не должны быть полужирными", fr.GostRef),
						Chapter:  chap, Quote: q, Expected: strPtr("обычное начертание"), Actual: strPtr("полужирный"), ParagraphIndex: pIdx,
					}, true)
					break
				}
				if fr.ForbidUnderline && r.Style.Underline && !r.IsHyperlink {
					b.add(domain.GostIssue{
						RuleCode: fr.RuleCode, Severity: fr.severity(),
						Message:  withGostRef("Подчёркивание в содержании запрещено", fr.GostRef),
						Chapter:  chap, Quote: q, Expected: strPtr("без подчёркивания"), Actual: strPtr("подчёркнутый"), ParagraphIndex: pIdx,
					}, true)
					break
				}
			}
		}
	}

	// 5.3 TOC completeness
	if tc.Completeness.Enabled && len(ad.TOCEntries) > 0 {
		cr := tc.Completeness
		normTOCTitle := func(s string) string {
			t := normTitle(strings.TrimSuffix(strings.TrimSpace(s), "."))
			t = strings.NewReplacer("—", "-", "–", "-", "−", "-", "«", "\"", "»", "\"", "„", "\"", "“", "\"", "”", "\"").Replace(t)
			return strings.Join(strings.Fields(t), " ")
		}
		tocNorms := make([]string, 0, len(ad.TOCEntries))
		for _, e := range ad.TOCEntries {
			if nt := normTOCTitle(e.TitleText); nt != "" {
				tocNorms = append(tocNorms, nt)
			}
		}
		inTOCStructural := func(title string) bool {
			target := normTOCTitle(title)
			if target == "" {
				return false
			}
			for _, tn := range tocNorms {
				if tn == target || strings.HasPrefix(tn, target+" ") {
					return true
				}
			}
			return false
		}
		inTOCSection := func(sh *SectionHeadingInfo) bool {
			numNorm := normTOCTitle(sh.RawNumber)
			titleNorm := normTOCTitle(sh.Title)
			fullNorm := normTOCTitle(sh.RawNumber + " " + sh.Title)
			rawParaNorm := ""
			if sh.HasWordPrefix && sh.Paragraph != nil {
				rawParaNorm = normTOCTitle(sh.Paragraph.Text)
			}
			for _, tn := range tocNorms {
				if tn == fullNorm || tn == titleNorm || (rawParaNorm != "" && tn == rawParaNorm) {
					return true
				}
				if numNorm != "" && (strings.HasPrefix(tn, numNorm+" ") || strings.HasPrefix(tn, numNorm+". ")) {
					rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(tn, numNorm+"."), numNorm))
					if rest == titleNorm || (titleNorm != "" && strings.Contains(rest, titleNorm)) {
						return true
					}
				}
			}
			return false
		}
		inTOCAppendix := func(letter string) bool {
			candidates := []string{normTOCTitle("ПРИЛОЖЕНИЕ " + letter)}
			if alt, ok := swapAppendixHomoglyph(letter); ok {
				candidates = append(candidates, normTOCTitle("ПРИЛОЖЕНИЕ "+alt))
			}
			for _, tn := range tocNorms {
				for _, label := range candidates {
					if tn == label || strings.HasPrefix(tn, label+" ") || strings.HasPrefix(tn, label+".") || strings.HasPrefix(tn, label+"(") {
						return true
					}
				}
			}
			return false
		}

		// Forbid self ("СОДЕРЖАНИЕ") and title page in TOC
		if cr.ForbidSelfAndTitle {
			for _, e := range ad.TOCEntries {
				tn := normTitle(e.TitleText)
				if tn == "СОДЕРЖАНИЕ" || tn == "ОГЛАВЛЕНИЕ" || tn == "ТИТУЛЬНЫЙ ЛИСТ" {
					b.add(domain.GostIssue{
						RuleCode:       cr.RuleCode,
						Severity:       cr.severity(),
						Message:        withGostRef(fmt.Sprintf("Заголовок «%s» не должен включаться в содержание", e.TitleText), cr.GostRef),
						Chapter:        chap,
						Quote:          makeQuote(e.RawText),
						ParagraphIndex: paraIndexPtr(e.Paragraph),
					}, false)
				}
			}
		}

		// Structural elements appearing after TOC must be listed
		if cr.MustIncludeStructuralAfterTOC && tocMatch != nil && tocMatch.Paragraph != nil {
			tocBlock := tocMatch.Paragraph.BlockIndex
			for _, sm := range ad.StructuralOrdered {
				if sm.Paragraph == nil || sm.Key == "title_page" || sm.Key == "toc" || sm.Key == "main_body" || sm.Key == "appendices" {
					continue
				}
				if sm.Paragraph.BlockIndex > tocBlock && !inTOCStructural(sm.MatchedText) {
					b.add(domain.GostIssue{
						RuleCode:       cr.RuleCode,
						Severity:       cr.severity(),
						Message:        withGostRef(fmt.Sprintf("В содержании отсутствует структурный элемент «%s»", sm.MatchedText), cr.GostRef),
						Chapter:        chap,
						Expected:       strPtr(sm.MatchedText),
						Actual:         strPtr("отсутствует в содержании"),
						ParagraphIndex: paraIndexPtr(tocMatch.Paragraph),
					}, false)
				}
			}
		}

		// Numbered sections must be listed (respecting Word TOC \o "1-N" depth or default 3-level TOC depth).
		if cr.MustIncludeSections {
			maxTOCDepth := ad.TOCMaxDepth
			if maxTOCDepth <= 0 {
				maxTOCDepth = 3
			}
			for _, sh := range ad.SectionHeadings {
				if sh.Depth > maxTOCDepth {
					continue
				}
				full := strings.TrimSpace(sh.RawNumber + " " + sh.Title)
				if !inTOCSection(sh) {
					var pIdx *int
					if tocMatch != nil {
						pIdx = paraIndexPtr(tocMatch.Paragraph)
					}
					b.add(domain.GostIssue{
						RuleCode:       cr.RuleCode,
						Severity:       cr.severity(),
						Message:        withGostRef(fmt.Sprintf("В содержании отсутствует раздел «%s»", full), cr.GostRef),
						Chapter:        chap,
						Expected:       strPtr(full),
						Actual:         strPtr("отсутствует в содержании"),
						ParagraphIndex: pIdx,
					}, true)
				}
			}
		}

		// Appendices must be listed
		if cr.MustIncludeAppendices {
			for _, app := range ad.Appendices {
				label := "ПРИЛОЖЕНИЕ " + app.Letter
				if !inTOCAppendix(app.Letter) {
					var pIdx *int
					if tocMatch != nil {
						pIdx = paraIndexPtr(tocMatch.Paragraph)
					}
					b.add(domain.GostIssue{
						RuleCode:       cr.RuleCode,
						Severity:       cr.severity(),
						Message:        withGostRef(fmt.Sprintf("В содержании отсутствует «%s»", label), cr.GostRef),
						Chapter:        chap,
						Expected:       strPtr(label),
						Actual:         strPtr("отсутствует в содержании"),
						ParagraphIndex: pIdx,
					}, false)
				}
			}
		}
	}
}
