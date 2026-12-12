package gost

import (
	"backend-go/internal/domain"
	"strings"
)

type figuresRule struct{}

func (figuresRule) Name() string { return "figures" }

func (figuresRule) Check(ad *AnalyzedDocument, cfg *ProfileConfig, b *issueCollector) {
	fc := cfg.Figures
	captions := make([]*ParsedCaption, 0, len(ad.Figures))

	for _, fig := range ad.Figures {
		// 6.1 Object style (the paragraph containing the drawing)
		if fc.ObjectStyle.Enabled && fig.ObjectPara != nil {
			r := fc.ObjectStyle
			p := fig.ObjectPara
			pIdx := paraIndexPtr(p)

			if r.Alignment != "" && p.Style.Alignment != r.Alignment {
				b.add(domain.GostIssue{
					RuleCode:       r.RuleCode,
					Severity:       r.severity(),
					Message:        withGostRef("Иллюстрация (рисунок) должна быть выровнена по центру", r.GostRef),
					Chapter:        fig.Chapter,
					Expected:       strPtr(alignLabel(r.Alignment)),
					Actual:         strPtr(alignLabel(p.Style.Alignment)),
					ParagraphIndex: pIdx,
				}, true)
			}
			if !approxEqual(p.Style.FirstLineIndentCM, r.FirstLineIndentCM, r.FirstLineIndentToleranceCM) {
				b.add(domain.GostIssue{
					RuleCode:       r.RuleCode,
					Severity:       r.severity(),
					Message:        withGostRef("Абзац с иллюстрацией не должен иметь абзацного отступа", r.GostRef),
					Chapter:        fig.Chapter,
					Expected:       strPtr(formatCM(r.FirstLineIndentCM)),
					Actual:         strPtr(formatCM(p.Style.FirstLineIndentCM)),
					ParagraphIndex: pIdx,
				}, true)
			}
			if r.RequireCaption && fig.Caption == nil {
				b.add(domain.GostIssue{
					RuleCode:       r.RuleCode,
					Severity:       r.severity(),
					Message:        withGostRef("Под иллюстрацией отсутствует подпись вида «Рисунок N — Наименование»", r.GostRef),
					Chapter:        fig.Chapter,
					Expected:       strPtr("Рисунок N — Наименование"),
					Actual:         strPtr("подпись не найдена"),
					ParagraphIndex: pIdx,
				}, false)
			}
		}

		// 6.2 Caption style
		if fig.Caption != nil {
			checkCaptionStyle(fc.CaptionStyle, "рисунка", fig.Caption, b)
			captions = append(captions, fig.Caption)
		}
	}

	// 6.3 Numbering consistency & sequence
	checkObjectNumberingSequence(fc.Numbering, "рисунков", captions, b)
}

// Keep unused strings import out if not needed.
var _ = strings.TrimSpace
