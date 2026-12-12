package gost

import (
	"backend-go/internal/domain"
	"fmt"
	"strconv"
	"strings"
)

type xrefsRule struct{}

func (xrefsRule) Name() string { return "cross_references" }

func (xrefsRule) Check(ad *AnalyzedDocument, cfg *ProfileConfig, b *issueCollector) {
	xrCfg := cfg.CrossReferences

	// Build target maps (target ID -> block index + anchor info)
	type objTarget struct {
		blockIndex int
		chapter    *string
		paraIdx    *int
		quote      *string
	}

	figTargets := make(map[string]objTarget)
	for _, f := range ad.Figures {
		if f.Caption != nil && f.Caption.NumberRaw != "" {
			figTargets[f.Caption.NumberRaw] = objTarget{
				blockIndex: f.BlockIndex,
				chapter:    f.Chapter,
				paraIdx:    paraIndexPtr(f.Caption.Paragraph),
				quote:      makeQuote(f.Caption.Paragraph.Text),
			}
		}
	}

	tblTargets := make(map[string]objTarget)
	for _, t := range ad.Tables {
		if t.Caption != nil && t.Caption.NumberRaw != "" {
			tblTargets[t.Caption.NumberRaw] = objTarget{
				blockIndex: t.BlockIndex,
				chapter:    t.Chapter,
				paraIdx:    paraIndexPtr(t.Caption.Paragraph),
				quote:      makeQuote(t.Caption.Paragraph.Text),
			}
		}
	}

	lstTargets := make(map[string]objTarget)
	for _, l := range ad.Listings {
		if l.Caption != nil && l.Caption.NumberRaw != "" {
			lstTargets[l.Caption.NumberRaw] = objTarget{
				blockIndex: l.BlockIndex,
				chapter:    l.Chapter,
				paraIdx:    paraIndexPtr(l.Caption.Paragraph),
				quote:      makeQuote(l.Caption.Paragraph.Text),
			}
		}
	}

	appTargets := make(map[string]objTarget)
	for _, a := range ad.Appendices {
		appTargets[a.Letter] = objTarget{
			blockIndex: a.FirstBlockID,
			chapter:    a.Chapter,
			paraIdx:    paraIndexPtr(a.Paragraph),
			quote:      makeQuote(a.Paragraph.Text),
		}
	}

	formulaTargets := make(map[string]bool)
	for _, f := range ad.Formulas {
		if f.NumberRaw != "" {
			formulaTargets[f.NumberRaw] = true
		}
	}

	sectionTargets := make(map[string]bool)
	for _, sh := range ad.SectionHeadings {
		sectionTargets[sh.RawNumber] = true
	}

	// Track which objects were referenced, their earliest reference block index, and appearance sequence order.
	type firstRefPos struct {
		blockIndex int
		seqOrder   int
	}
	checkObjectXRefs := func(kind CrossRefKind, label string, rule XRefObjectRule, targets map[string]objTarget) map[string]firstRefPos {
		firstRef := make(map[string]firstRefPos)
		if !rule.Enabled {
			return firstRef
		}
		for seqIdx, xr := range ad.CrossRefs {
			if xr.Kind != kind {
				continue
			}
			pIdx := paraIndexPtr(xr.Paragraph)
			q := makeQuote(xr.Paragraph.Text)

			// Forbidden abbreviations ("рис.", "табл.", "лист.", "прил.")
			if xr.Abbreviation != "" {
				b.add(domain.GostIssue{
					RuleCode:       rule.RuleCode,
					Severity:       rule.severity(),
					Message:        withGostRef(fmt.Sprintf("В ссылке на %s запрещено сокращение «%s» — пишите слово полностью", label, xr.Abbreviation), rule.GostRef),
					Chapter:        xr.Chapter,
					Quote:          q,
					Expected:       strPtr("полное слово без сокращения"),
					Actual:         strPtr(xr.RawText),
					ParagraphIndex: pIdx,
				}, true)
			}

			// Target existence (with homoglyph detection for Cyrillic/Latin appendix letters: "А" vs "A", "А.1" vs "A.1")
			resolvedTarget := xr.Target
			tgt, exists := targets[resolvedTarget]
			if !exists {
				if alt, ok := swapTargetHomoglyph(resolvedTarget); ok {
					if altTgt, altExists := targets[alt]; altExists {
						resolvedTarget = alt
						tgt = altTgt
						exists = true
						b.add(domain.GostIssue{
							RuleCode:       rule.RuleCode,
							Severity:       domain.SeverityWarning,
							Message:        withGostRef(fmt.Sprintf("В ссылке «%s» использована буква другого алфавита (латиница вместо кириллицы или наоборот)", xr.RawText), rule.GostRef),
							Chapter:        xr.Chapter,
							Quote:          q,
							Expected:       strPtr(alt),
							Actual:         strPtr(xr.Target),
							ParagraphIndex: pIdx,
						}, true)
					}
				}
			}
			if rule.RequireExistingTarget && !exists {
				b.add(domain.GostIssue{
					RuleCode:       rule.RuleCode,
					Severity:       rule.severity(),
					Message:        withGostRef(fmt.Sprintf("Ссылка «%s» указывает на несуществующий объект (%s %s)", xr.RawText, label, xr.Target), rule.GostRef),
					Chapter:        xr.Chapter,
					Quote:          q,
					Expected:       strPtr("существующий номер объекта"),
					Actual:         strPtr(xr.RawText),
					ParagraphIndex: pIdx,
				}, false)
				continue
			}

			if prev, ok := firstRef[resolvedTarget]; !ok || xr.BlockIndex < prev.blockIndex || (xr.BlockIndex == prev.blockIndex && seqIdx < prev.seqOrder) {
				firstRef[resolvedTarget] = firstRefPos{blockIndex: xr.BlockIndex, seqOrder: seqIdx}
			}
			_ = tgt
		}

		// Every object must be referenced in text + order check (reference before object).
		for id, tgt := range targets {
			refPos, wasRef := firstRef[id]
			if rule.RequireReferenceToEvery && !wasRef {
				b.add(domain.GostIssue{
					RuleCode:       rule.RuleCode,
					Severity:       rule.severity(),
					Message:        withGostRef(fmt.Sprintf("В тексте работы отсутствует ссылка на %s %s", label, id), rule.GostRef),
					Chapter:        tgt.chapter,
					Quote:          tgt.quote,
					Expected:       strPtr(fmt.Sprintf("ссылка на %s %s в тексте", label, id)),
					Actual:         strPtr("ссылка не найдена"),
					ParagraphIndex: tgt.paraIdx,
				}, false)
			} else if wasRef && rule.OrderCheck.Enabled && refPos.blockIndex > tgt.blockIndex {
				b.add(domain.GostIssue{
					RuleCode:       rule.OrderCheck.RuleCode,
					Severity:       rule.OrderCheck.severity(),
					Message:        withGostRef(fmt.Sprintf("Первая ссылка на %s %s встречается после самого объекта", label, id), rule.OrderCheck.GostRef),
					Chapter:        tgt.chapter,
					Quote:          tgt.quote,
					Expected:       strPtr("упоминание в тексте до объекта"),
					Actual:         strPtr("упоминание только после объекта"),
					ParagraphIndex: tgt.paraIdx,
				}, false)
			}
		}
		return firstRef
	}

	checkObjectXRefs(XRefFigure, "рисунок", xrCfg.Figures, figTargets)
	checkObjectXRefs(XRefTable, "таблицу", xrCfg.Tables, tblTargets)
	checkObjectXRefs(XRefListing, "листинг", xrCfg.Listings, lstTargets)
	appFirstRef := checkObjectXRefs(XRefAppendix, "приложение", xrCfg.Appendices, appTargets)

	// Per GOST 7.32 §6.17.2, appendices must appear in the order of their first references in the text.
	if xrCfg.Appendices.Enabled && xrCfg.Appendices.OrderCheck.Enabled && len(ad.Appendices) > 1 {
		maxSeq := -1
		maxLetter := ""
		for _, app := range ad.Appendices {
			refPos, ok := appFirstRef[app.Letter]
			if !ok {
				continue
			}
			if maxSeq >= 0 && refPos.seqOrder < maxSeq {
				b.add(domain.GostIssue{
					RuleCode:       xrCfg.Appendices.OrderCheck.RuleCode,
					Severity:       xrCfg.Appendices.OrderCheck.severity(),
					Message:        withGostRef(fmt.Sprintf("Нарушен порядок расположения приложений: «ПРИЛОЖЕНИЕ %s» упоминается в тексте раньше «ПРИЛОЖЕНИЕ %s»", app.Letter, maxLetter), xrCfg.Appendices.OrderCheck.GostRef),
					Chapter:        app.Chapter,
					Quote:          makeQuote(app.Paragraph.Text),
					Expected:       strPtr("располагать приложения в порядке ссылок в тексте"),
					Actual:         strPtr(fmt.Sprintf("ПРИЛОЖЕНИЕ %s после ПРИЛОЖЕНИЕ %s", app.Letter, maxLetter)),
					ParagraphIndex: paraIndexPtr(app.Paragraph),
				}, false)
			} else {
				maxSeq = refPos.seqOrder
				maxLetter = app.Letter
			}
		}
	}

	// 13.4 Formula references
	if xrCfg.Formulas.Enabled {
		fr := xrCfg.Formulas
		for _, xr := range ad.CrossRefs {
			if xr.Kind != XRefFormula {
				continue
			}
			pIdx := paraIndexPtr(xr.Paragraph)
			q := makeQuote(xr.Paragraph.Text)
			if fr.RequireParentheses && !xr.RoundBrackets {
				b.add(domain.GostIssue{
					RuleCode:       fr.RuleCode,
					Severity:       fr.severity(),
					Message:        withGostRef("Номер формулы в ссылке должен быть заключён в круглые скобки", fr.GostRef),
					Chapter:        xr.Chapter,
					Quote:          q,
					Expected:       strPtr(fmt.Sprintf("(%s)", xr.Target)),
					Actual:         strPtr(xr.RawText),
					ParagraphIndex: pIdx,
				}, true)
			}
			if fr.RequireExistingTarget && len(formulaTargets) > 0 && !formulaTargets[xr.Target] {
				if alt, ok := swapTargetHomoglyph(xr.Target); ok && formulaTargets[alt] {
					b.add(domain.GostIssue{
						RuleCode:       fr.RuleCode,
						Severity:       domain.SeverityWarning,
						Message:        withGostRef(fmt.Sprintf("В ссылке «%s» использована буква другого алфавита (латиница вместо кириллицы или наоборот)", xr.RawText), fr.GostRef),
						Chapter:        xr.Chapter,
						Quote:          q,
						Expected:       strPtr("(" + alt + ")"),
						Actual:         strPtr("(" + xr.Target + ")"),
						ParagraphIndex: pIdx,
					}, true)
				} else {
					b.add(domain.GostIssue{
						RuleCode:       fr.RuleCode,
						Severity:       fr.severity(),
						Message:        withGostRef(fmt.Sprintf("Ссылка «%s» указывает на несуществующую формулу", xr.RawText), fr.GostRef),
						Chapter:        xr.Chapter,
						Quote:          q,
						Expected:       strPtr("существующий номер формулы"),
						Actual:         strPtr(xr.RawText),
						ParagraphIndex: pIdx,
					}, false)
				}
			}
		}
	}

	// 13.6 Section references
	if xrCfg.Sections.Enabled && xrCfg.Sections.RequireExistingTarget && len(sectionTargets) > 0 {
		sr := xrCfg.Sections
		for _, xr := range ad.CrossRefs {
			if xr.Kind != XRefSection {
				continue
			}
			if !sectionTargets[xr.Target] {
				b.add(domain.GostIssue{
					RuleCode:       sr.RuleCode,
					Severity:       sr.severity(),
					Message:        withGostRef(fmt.Sprintf("Ссылка «%s» указывает на несуществующий раздел/пункт", xr.RawText), sr.GostRef),
					Chapter:        xr.Chapter,
					Quote:          makeQuote(xr.Paragraph.Text),
					Expected:       strPtr("существующий номер раздела"),
					Actual:         strPtr(xr.RawText),
					ParagraphIndex: paraIndexPtr(xr.Paragraph),
				}, false)
			}
		}
	}

	// 13.7 Bibliography citations & uncited sources
	if xrCfg.Citations.Enabled {
		cr := xrCfg.Citations
		bibCount := len(ad.BibEntries)
		bibNums := make(map[int]bool, bibCount)
		for i, entry := range ad.BibEntries {
			num := entry.Number
			if num <= 0 {
				num = i + 1
			}
			bibNums[num] = true
		}
		citedNums := make(map[int]bool)

		for _, xr := range ad.CrossRefs {
			if xr.Kind != XRefCitation {
				continue
			}
			pIdx := paraIndexPtr(xr.Paragraph)
			q := makeQuote(xr.Paragraph.Text)

			if cr.ForbidRoundBrackets && xr.RoundBrackets {
				b.add(domain.GostIssue{
					RuleCode:       cr.RuleCode,
					Severity:       cr.severity(),
					Message:        withGostRef("Ссылки на источники должны быть оформлены в квадратных скобках [N], а не в круглых", cr.GostRef),
					Chapter:        xr.Chapter,
					Quote:          q,
					Expected:       strPtr("[" + xr.Target + "]"),
					Actual:         strPtr(xr.RawText),
					ParagraphIndex: pIdx,
				}, true)
				continue
			}

			for _, t := range xr.Targets {
				n, err := strconv.Atoi(t)
				if err != nil {
					continue
				}
				if cr.RequireExistingSource && bibCount > 0 && !bibNums[n] {
					b.add(domain.GostIssue{
						RuleCode:       cr.RuleCode,
						Severity:       cr.severity(),
						Message:        withGostRef(fmt.Sprintf("Ссылка [%d] указывает на несуществующий источник (всего источников: %d)", n, bibCount), cr.GostRef),
						Chapter:        xr.Chapter,
						Quote:          q,
						Expected:       strPtr(fmt.Sprintf("номер от 1 до %d", bibCount)),
						Actual:         strPtr(fmt.Sprintf("[%d]", n)),
						ParagraphIndex: pIdx,
					}, false)
				} else {
					citedNums[n] = true
				}
			}
		}

		if cr.UncitedSource.Enabled && bibCount > 0 {
			for i, entry := range ad.BibEntries {
				num := entry.Number
				if num <= 0 {
					num = i + 1
				}
				if !citedNums[num] {
					b.add(domain.GostIssue{
						RuleCode:       cr.UncitedSource.RuleCode,
						Severity:       cr.UncitedSource.severity(),
						Message:        withGostRef(fmt.Sprintf("На источник №%d отсутствует ссылка в тексте работы", num), cr.UncitedSource.GostRef),
						Chapter:        entry.Chapter,
						Quote:          makeQuote(entry.Paragraph.Text),
						Expected:       strPtr(fmt.Sprintf("ссылка [%d] в тексте", num)),
						Actual:         strPtr("источник не цитируется"),
						ParagraphIndex: paraIndexPtr(entry.Paragraph),
					}, true)
				}
			}
		}
	}

	// 13.8 Word fields: broken fields, hyperlink style, prefer Word REF fields
	checkWordFields(ad, xrCfg.WordFields, b)
}

func checkWordFields(ad *AnalyzedDocument, wf XRefWordFieldsConf, b *issueCollector) {
	// Broken Word fields & error phrases
	if wf.BrokenFields.Enabled {
		br := wf.BrokenFields
		for _, p := range ad.Doc.Paragraphs {
			chap := ad.ParaChapter[p.Index]
			pIdx := paraIndexPtr(p)
			q := makeQuote(p.Text)

			// 1. Check standard Word error phrases in visible text
			lowText := strings.ToLower(p.Text)
			for _, phrase := range br.ErrorPhrases {
				if phrase != "" && strings.Contains(lowText, strings.ToLower(phrase)) {
					b.add(domain.GostIssue{
						RuleCode:       br.RuleCode,
						Severity:       br.severity(),
						Message:        withGostRef("Обнаружена битая перекрёстная ссылка Word («"+phrase+"»)", br.GostRef),
						Chapter:        chap,
						Quote:          q,
						Expected:       strPtr("корректно обновлённая ссылка"),
						Actual:         strPtr(phrase),
						ParagraphIndex: pIdx,
					}, false)
					break
				}
			}

			// 2. Check REF/PAGEREF fields referencing non-existent bookmarks (case-insensitive per Word specification).
			if br.CheckMissingBookmarks {
				for _, f := range p.Fields {
					if (f.Kind == "REF" || f.Kind == "PAGEREF") && f.Target != "" {
						if !hasBookmarkCaseInsensitive(ad.Doc.Bookmarks, f.Target) {
							b.add(domain.GostIssue{
								RuleCode:       br.RuleCode,
								Severity:       br.severity(),
								Message:        withGostRef(fmt.Sprintf("Поле %s ссылается на отсутствующую закладку «%s»", f.Kind, f.Target), br.GostRef),
								Chapter:        chap,
								Quote:          q,
								Expected:       strPtr("существующая закладка"),
								Actual:         strPtr(f.Target),
								ParagraphIndex: pIdx,
							}, false)
						}
					}
				}
			}
		}
	}

	// Hyperlink styling (skip TOC where Word uses blue/underlined hyperlinks only if visibly styled badly)
	if wf.HyperlinkStyle.Enabled {
		hr := wf.HyperlinkStyle
		for _, p := range ad.Doc.Paragraphs {
			z := ad.ParaZone[p.Index]
			if z == ZoneTitlePage || z == ZoneTOC {
				continue
			}
			chap := ad.ParaChapter[p.Index]
			pIdx := paraIndexPtr(p)
			q := makeQuote(p.Text)

			for _, hl := range p.Hyperlinks {
				badColor := ""
				hasUnderline := false
				for _, r := range hl.Runs {
					if strings.TrimSpace(r.Text) == "" {
						continue
					}
					if badColor == "" && !isAllowedColor(r.Style.ColorHex, hr.AllowedColorHex) {
						badColor = r.Style.ColorHex
					}
					if hr.ForbidUnderline && r.Style.Underline {
						hasUnderline = true
					}
				}
				if badColor != "" || hasUnderline {
					actual := "синяя/подчёркнутая гиперссылка"
					if badColor != "" && !hasUnderline {
						actual = "цвет #" + badColor
					} else if badColor == "" && hasUnderline {
						actual = "подчёркнутый текст"
					}
					b.add(domain.GostIssue{
						RuleCode:       hr.RuleCode,
						Severity:       hr.severity(),
						Message:        withGostRef("Гиперссылки в тексте должны быть оформлены чёрным цветом без подчёркивания", hr.GostRef),
						Chapter:        chap,
						Quote:          q,
						Expected:       strPtr("чёрный цвет (#000000), без подчёркивания"),
						Actual:         strPtr(actual),
						ParagraphIndex: pIdx,
					}, true)
					break
				}
			}
		}
	}

	// Optional strict rule: prefer Word REF fields over plain text cross-references
	if wf.PreferWordRef.Enabled {
		pr := wf.PreferWordRef
		for _, xr := range ad.CrossRefs {
			if xr.Kind == XRefCitation || xr.HasWordRef {
				continue
			}
			b.add(domain.GostIssue{
				RuleCode:       pr.RuleCode,
				Severity:       pr.severity(),
				Message:        withGostRef(fmt.Sprintf("Рекомендуется оформить ссылку «%s» как автообновляемое поле перекрёстной ссылки Word", xr.RawText), pr.GostRef),
				Chapter:        xr.Chapter,
				Quote:          makeQuote(xr.Paragraph.Text),
				ParagraphIndex: paraIndexPtr(xr.Paragraph),
			}, true)
		}
	}
}

var appendixHomoglyphs = map[string]string{
	"A": "А", "А": "A",
	"B": "В", "В": "B",
	"C": "С", "С": "C",
	"E": "Е", "Е": "E",
	"H": "Н", "Н": "H",
	"K": "К", "К": "K",
	"M": "М", "М": "M",
	"O": "О", "О": "O",
	"P": "Р", "Р": "P",
	"T": "Т", "Т": "T",
	"X": "Х", "Х": "X",
}

func swapAppendixHomoglyph(letter string) (string, bool) {
	alt, ok := appendixHomoglyphs[strings.ToUpper(strings.TrimSpace(letter))]
	return alt, ok
}

// swapTargetHomoglyph swaps Cyrillic/Latin lookalike appendix letters both for standalone
// appendix IDs ("А" <-> "A") and appendix-prefixed object numbers ("А.1" <-> "A.1").
func swapTargetHomoglyph(target string) (string, bool) {
	t := strings.ToUpper(strings.TrimSpace(target))
	if alt, ok := appendixHomoglyphs[t]; ok {
		return alt, true
	}
	if parts := strings.SplitN(t, ".", 2); len(parts) == 2 {
		if alt, ok := appendixHomoglyphs[parts[0]]; ok {
			return alt + "." + parts[1], true
		}
	}
	return "", false
}

func hasBookmarkCaseInsensitive(bookmarks map[string]int, target string) bool {
	if _, ok := bookmarks[target]; ok {
		return true
	}
	for name := range bookmarks {
		if strings.EqualFold(name, target) {
			return true
		}
	}
	return false
}
