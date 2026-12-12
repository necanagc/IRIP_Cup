package gost

import (
	"backend-go/internal/docx"
	"backend-go/internal/domain"
	"fmt"
	"strings"
)

type pageRule struct{}

func (pageRule) Name() string { return "page" }

func (pageRule) Check(ad *AnalyzedDocument, cfg *ProfileConfig, b *issueCollector) {
	pCfg := cfg.Page
	sections := ad.Doc.Sections
	if len(sections) == 0 {
		return
	}

	// Track which sections contain wide elements (tables/figures/listings) for landscape/A3 allowance.
	sectionHasWide := make(map[int]bool)
	for _, tbl := range ad.Doc.Tables {
		if !tbl.IsBorderlessLayout {
			sectionHasWide[tbl.SectionIndex] = true
		}
	}
	for _, fig := range ad.Figures {
		if fig.ObjectPara != nil {
			sectionHasWide[fig.ObjectPara.SectionIndex] = true
		}
	}
	for _, lst := range ad.Listings {
		if lst.CodeTable != nil {
			sectionHasWide[lst.CodeTable.SectionIndex] = true
		} else if len(lst.CodeParas) > 0 && lst.CodeParas[0] != nil {
			sectionHasWide[lst.CodeParas[0].SectionIndex] = true
		}
	}

	// 1.1 Page format
	if pCfg.Format.Enabled {
		r := pCfg.Format
		for _, sec := range sections {
			w, h := sec.WidthMM, sec.HeightMM
			isA4Portrait := approxEqual(w, r.WidthMM, r.ToleranceMM) && approxEqual(h, r.HeightMM, r.ToleranceMM)
			isA4Landscape := approxEqual(w, r.HeightMM, r.ToleranceMM) && approxEqual(h, r.WidthMM, r.ToleranceMM)
			isA3 := (approxEqual(w, 297.0, r.ToleranceMM) && approxEqual(h, 420.0, r.ToleranceMM)) ||
				(approxEqual(w, 420.0, r.ToleranceMM) && approxEqual(h, 297.0, r.ToleranceMM))

			ok := isA4Portrait
			if !ok && isA4Landscape && r.AllowLandscapeForWideElements && sectionHasWide[sec.Index] {
				ok = true
			}
			if !ok && isA3 && r.AllowA3ForLargeElements && sectionHasWide[sec.Index] {
				ok = true
			}
			if !ok {
				b.add(domain.GostIssue{
					RuleCode: r.RuleCode,
					Severity: r.severity(),
					Message:  withGostRef(fmt.Sprintf("Формат страницы (раздел %d) не соответствует %s", sec.Index+1, r.Expected), r.GostRef),
					Expected: strPtr(fmt.Sprintf("%s (%.0f×%.0f мм)", r.Expected, r.WidthMM, r.HeightMM)),
					Actual:   strPtr(fmt.Sprintf("%.1f×%.1f мм", w, h)),
				}, false)
			}
		}
	}

	// 1.2 Page margins (check all sections, skipping a dedicated title-page-only section 0 if multiple sections exist,
	// and deduplicating identical margin mismatches across sections).
	if pCfg.Margins.Enabled {
		r := pCfg.Margins
		titleOnlySec0 := false
		if len(sections) > 1 && ad.HasTitlePage {
			titleOnlySec0 = true
			for i, blk := range ad.Doc.Blocks {
				secIdx := 0
				if blk.Kind == docx.BlockParagraph && blk.Paragraph != nil {
					secIdx = blk.Paragraph.SectionIndex
				} else if blk.Kind == docx.BlockTable && blk.Table != nil {
					secIdx = blk.Table.SectionIndex
				}
				if secIdx == 0 && ad.BlockZone[i] != ZoneTitlePage {
					titleOnlySec0 = false
					break
				}
			}
		}

		reportedMargin := make(map[string]bool)
		for _, sec := range sections {
			if sec.Index == 0 && titleOnlySec0 {
				continue
			}
			m := sec.Margins
			// On landscape sections with wide elements (allowed by GOST), rotated binding margins
			// (top=30, bottom=15, left=20, right=20 or bottom=30, top=15, left=20, right=20) are also valid.
			if sec.Orientation == "landscape" && pCfg.Format.AllowLandscapeForWideElements && sectionHasWide[sec.Index] {
				rotTopBind := approxEqual(m.TopMM, r.LeftMM, r.ToleranceMM) &&
					approxEqual(m.BottomMM, r.RightMM, r.ToleranceMM) &&
					approxEqual(m.LeftMM, r.TopMM, r.ToleranceMM) &&
					approxEqual(m.RightMM, r.BottomMM, r.ToleranceMM)
				rotBottomBind := approxEqual(m.BottomMM, r.LeftMM, r.ToleranceMM) &&
					approxEqual(m.TopMM, r.RightMM, r.ToleranceMM) &&
					approxEqual(m.LeftMM, r.TopMM, r.ToleranceMM) &&
					approxEqual(m.RightMM, r.BottomMM, r.ToleranceMM)
				if rotTopBind || rotBottomBind {
					continue
				}
			}
			checkMargin := func(side string, actual, expected float64) {
				if !approxEqual(actual, expected, r.ToleranceMM) {
					key := fmt.Sprintf("%s:%.1f", side, actual)
					if reportedMargin[key] {
						return
					}
					reportedMargin[key] = true
					b.add(domain.GostIssue{
						RuleCode: r.RuleCode,
						Severity: r.severity(),
						Message:  withGostRef(fmt.Sprintf("%s поле страницы не соответствует стандарту", side), r.GostRef),
						Expected: strPtr(formatMM(expected)),
						Actual:   strPtr(formatMM(actual)),
					}, false)
				}
			}
			checkMargin("Левое", m.LeftMM, r.LeftMM)
			checkMargin("Правое", m.RightMM, r.RightMM)
			checkMargin("Верхнее", m.TopMM, r.TopMM)
			checkMargin("Нижнее", m.BottomMM, r.BottomMM)
		}
	}

	// 1.3 Page numbering & typography
	if pCfg.Numbering.Enabled {
		checkPageNumbering(ad, pCfg.Numbering, b)
	}
}

func checkPageNumbering(ad *AnalyzedDocument, r PageNumberingRule, b *issueCollector) {
	var firstSec *docx.Section
	if len(ad.Doc.Sections) > 0 {
		firstSec = &ad.Doc.Sections[0]
	}

	// Track which sections contain non-title-page content.
	sectionHasNonTitle := make(map[int]bool)
	for i, blk := range ad.Doc.Blocks {
		if ad.BlockZone[i] == ZoneTitlePage {
			continue
		}
		if blk.Kind == docx.BlockParagraph && blk.Paragraph != nil {
			sectionHasNonTitle[blk.Paragraph.SectionIndex] = true
		} else if blk.Kind == docx.BlockTable && blk.Table != nil {
			sectionHasNonTitle[blk.Table.SectionIndex] = true
		}
	}

	// Collect page numbering across all non-title sections (skipping title-only section 0 so an invisible
	// FooterDefault on a 1-page titlePg section does not trigger false alarms).
	var foundList []*docx.PageNumberInfo
	var missingNonTitleSec int
	for i := range ad.Doc.Sections {
		sec := &ad.Doc.Sections[i]
		if len(ad.Doc.Sections) > 1 && ad.HasTitlePage && !sectionHasNonTitle[sec.Index] {
			continue
		}
		var pn *docx.PageNumberInfo
		if sec.FooterDefault != nil && sec.FooterDefault.PageNumber != nil {
			pn = sec.FooterDefault.PageNumber
		} else if sec.HeaderDefault != nil && sec.HeaderDefault.PageNumber != nil {
			pn = sec.HeaderDefault.PageNumber
		}
		if pn != nil {
			foundList = append(foundList, pn)
		} else if sectionHasNonTitle[sec.Index] && sec.BreakType != "continuous" && missingNonTitleSec == 0 {
			missingNonTitleSec = sec.Index + 1
		}
	}

	if len(foundList) == 0 {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode,
			Severity: r.severity(),
			Message:  withGostRef("В колонтитулах документа отсутствует сквозная нумерация страниц", r.GostRef),
			Expected: strPtr("нумерация страниц внизу по центру"),
			Actual:   strPtr("нумерация не обнаружена"),
		}, false)
		return
	}

	if missingNonTitleSec > 0 {
		b.add(domain.GostIssue{
			RuleCode: r.RuleCode,
			Severity: r.severity(),
			Message:  withGostRef(fmt.Sprintf("В разделе %d документа отсутствует сквозная нумерация страниц (проверьте «Как в предыдущем разделе»)", missingNonTitleSec), r.GostRef),
			Expected: strPtr("сквозная нумерация во всех разделах после титульного листа"),
			Actual:   strPtr(fmt.Sprintf("в разделе %d нумерация не обнаружена", missingNonTitleSec)),
		}, false)
	}

	reportedPos := make(map[string]bool)
	reportedStyle := make(map[string]bool)
	reportedDot := false
	reportedFont := make(map[string]bool)
	reportedSize := make(map[string]bool)
	reportedColor := make(map[string]bool)

	for _, found := range foundList {
		if r.Position != "" && found.Position != r.Position && !reportedPos[found.Position] {
			reportedPos[found.Position] = true
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode,
				Severity: r.severity(),
				Message:  withGostRef("Неверное расположение номера страницы", r.GostRef),
				Expected: strPtr(pagePosLabel(r.Position)),
				Actual:   strPtr(pagePosLabel(found.Position)),
			}, false)
		}

		if r.Style != "" && found.Style != r.Style && !reportedStyle[found.Style] {
			reportedStyle[found.Style] = true
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode,
				Severity: r.severity(),
				Message:  withGostRef("Номера страниц должны быть оформлены арабскими цифрами", r.GostRef),
				Expected: strPtr("арабские цифры"),
				Actual:   strPtr(found.Style),
			}, false)
		}

		if r.ForbidTrailingDot && found.HasTrailingDot && !reportedDot {
			reportedDot = true
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode,
				Severity: r.severity(),
				Message:  withGostRef("После номера страницы точка не ставится", r.GostRef),
				Expected: strPtr("без точки"),
				Actual:   strPtr(found.ParagraphText),
			}, false)
		}

		// Typography of page number
		if r.Typography.Enabled {
			tr := r.Typography
			if !isAllowedFont(found.FontFamily, tr.AllowedFontFamilies) && !reportedFont[found.FontFamily] {
				reportedFont[found.FontFamily] = true
				b.add(domain.GostIssue{
					RuleCode: tr.RuleCode,
					Severity: tr.severity(),
					Message:  withGostRef("Неверный шрифт номера страницы", tr.GostRef),
					Expected: strPtr(strings.Join(tr.AllowedFontFamilies, ", ")),
					Actual:   strPtr(found.FontFamily),
				}, false)
			}
			sizeKey := formatPT(found.FontSizePT)
			if !inRange(found.FontSizePT, tr.FontSizeMinPT, tr.FontSizeMaxPT, tr.FontSizeTolerancePT) && !reportedSize[sizeKey] {
				reportedSize[sizeKey] = true
				b.add(domain.GostIssue{
					RuleCode: tr.RuleCode,
					Severity: tr.severity(),
					Message:  withGostRef("Неверный кегль номера страницы", tr.GostRef),
					Expected: strPtr(formatPTRange(tr.FontSizeMinPT, tr.FontSizeMaxPT)),
					Actual:   strPtr(sizeKey),
				}, false)
			}
			if !isAllowedColor(found.ColorHex, tr.AllowedColorHex) && !reportedColor[found.ColorHex] {
				reportedColor[found.ColorHex] = true
				b.add(domain.GostIssue{
					RuleCode: tr.RuleCode,
					Severity: tr.severity(),
					Message:  withGostRef("Неверный цвет номера страницы", tr.GostRef),
					Expected: strPtr("чёрный (#000000)"),
					Actual:   strPtr("#" + found.ColorHex),
				}, false)
			}
		}
	}

	if r.SuppressOnTitlePage && ad.HasTitlePage && firstSec != nil {
		titleHasNumber := false
		if !firstSec.DifferentFirstPage {
			// If section 0 holds the title page and has numbering without titlePg (and there is only 1 section or section 0 has default numbering).
			if (firstSec.FooterDefault != nil && firstSec.FooterDefault.PageNumber != nil) ||
				(firstSec.HeaderDefault != nil && firstSec.HeaderDefault.PageNumber != nil) {
				titleHasNumber = true
			}
		} else {
			if (firstSec.FooterFirst != nil && firstSec.FooterFirst.PageNumber != nil) ||
				(firstSec.HeaderFirst != nil && firstSec.HeaderFirst.PageNumber != nil) {
				titleHasNumber = true
			}
		}
		if titleHasNumber {
			b.add(domain.GostIssue{
				RuleCode: r.RuleCode,
				Severity: r.severity(),
				Message:  withGostRef("На титульном листе номер страницы не должен отображаться (включите «Особый колонтитул для первой страницы»)", r.GostRef),
				Expected: strPtr("номер на титульном листе скрыт"),
				Actual:   strPtr("номер отображается на первой странице"),
			}, false)
		}
	}

	// Check explicit page number restart after title page across all non-title page-breaking sections
	// (skips continuous section breaks inside a title page such as 2-column approval blocks).
	if r.StartVisiblePage > 1 && ad.HasTitlePage && len(ad.Doc.Sections) > 1 {
		for i := 1; i < len(ad.Doc.Sections); i++ {
			sec := &ad.Doc.Sections[i]
			if sec.BreakType == "continuous" || !sectionHasNonTitle[sec.Index] {
				continue
			}
			if sec.PageNumStart != nil && *sec.PageNumStart < r.StartVisiblePage {
				b.add(domain.GostIssue{
					RuleCode: r.RuleCode,
					Severity: r.severity(),
					Message:  withGostRef("Нумерация страниц после титульного листа должна быть сквозной (титульный лист включается в общую нумерацию)", r.GostRef),
					Expected: strPtr(fmt.Sprintf("начинать не менее чем со стр. %d", r.StartVisiblePage)),
					Actual:   strPtr(fmt.Sprintf("сброс нумерации на стр. %d", *sec.PageNumStart)),
				}, false)
				break
			}
		}
	}
}

func pagePosLabel(pos string) string {
	switch pos {
	case "bottom_center":
		return "внизу по центру"
	case "bottom_right":
		return "внизу справа"
	case "bottom_left":
		return "внизу слева"
	case "top_center":
		return "вверху по центру"
	case "top_right":
		return "вверху справа"
	case "top_left":
		return "вверху слева"
	default:
		return pos
	}
}
