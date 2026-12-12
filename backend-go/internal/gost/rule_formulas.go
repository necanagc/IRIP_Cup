package gost

import (
	"backend-go/internal/domain"
	"fmt"
	"strconv"
	"strings"
)

type formulasRule struct{}

func (formulasRule) Name() string { return "formulas" }

func (formulasRule) Check(ad *AnalyzedDocument, cfg *ProfileConfig, b *issueCollector) {
	r := cfg.Formulas.Style
	if !r.Enabled || len(ad.Formulas) == 0 {
		return
	}

	var firstNonAppMode string
	continuousExpected := 1
	perSectionExpected := make(map[int]int)
	appendixExpected := make(map[string]int)

	for _, f := range ad.Formulas {
		var pIdx *int
		var q *string
		if f.Paragraph != nil {
			pIdx = paraIndexPtr(f.Paragraph)
			q = makeQuote(f.Paragraph.Text)
		}

		// Alignment check (only for top-level math paragraphs; layout tables position math in center cell)
		if r.Alignment != "" && f.Paragraph != nil && f.Alignment != "" && f.Alignment != r.Alignment {
			b.add(domain.GostIssue{
				RuleCode:       r.RuleCode,
				Severity:       r.severity(),
				Message:        withGostRef("Формула должна быть выровнена по центру строки", r.GostRef),
				Chapter:        f.Chapter,
				Quote:          q,
				Expected:       strPtr(alignLabel(r.Alignment)),
				Actual:         strPtr(alignLabel(f.Alignment)),
				ParagraphIndex: pIdx,
			}, true)
		}

		// Numbering mode, consistency & sequential check for numbered formulas
		if f.NumberRaw != "" && f.Mode != "" {
			if f.Mode == "appendix" {
				if !r.AppendixPrefixLetter {
					b.add(domain.GostIssue{
						RuleCode:       r.RuleCode,
						Severity:       r.severity(),
						Message:        withGostRef(fmt.Sprintf("Недопустимый формат нумерации формулы (%s)", f.NumberRaw), r.GostRef),
						Chapter:        f.Chapter,
						Quote:          q,
						Actual:         strPtr("(" + f.NumberRaw + ")"),
						ParagraphIndex: pIdx,
					}, false)
				} else if parts := strings.SplitN(f.NumberRaw, ".", 2); len(parts) == 2 {
					if seq, err := strconv.Atoi(parts[1]); err == nil {
						exp := appendixExpected[parts[0]] + 1
						if seq != exp {
							b.add(domain.GostIssue{
								RuleCode:       r.RuleCode,
								Severity:       r.severity(),
								Message:        withGostRef(fmt.Sprintf("Нарушена последовательность нумерации формул в приложении %s", parts[0]), r.GostRef),
								Chapter:        f.Chapter,
								Quote:          q,
								Expected:       strPtr(fmt.Sprintf("(%s.%d)", parts[0], exp)),
								Actual:         strPtr("(" + f.NumberRaw + ")"),
								ParagraphIndex: pIdx,
							}, false)
						}
						appendixExpected[parts[0]] = seq
					}
				}
			} else {
				if len(r.AllowedModes) > 0 && !containsStr(r.AllowedModes, f.Mode) {
					b.add(domain.GostIssue{
						RuleCode:       r.RuleCode,
						Severity:       r.severity(),
						Message:        withGostRef(fmt.Sprintf("Недопустимый режим нумерации формулы (%s)", f.NumberRaw), r.GostRef),
						Chapter:        f.Chapter,
						Quote:          q,
						Expected:       strPtr(strings.Join(r.AllowedModes, " или ")),
						Actual:         strPtr(f.Mode),
						ParagraphIndex: pIdx,
					}, false)
				} else {
					if firstNonAppMode == "" {
						firstNonAppMode = f.Mode
					} else if f.Mode != firstNonAppMode {
						b.add(domain.GostIssue{
							RuleCode:       r.RuleCode,
							Severity:       r.severity(),
							Message:        withGostRef("Смешанный способ нумерации формул: используйте единый стиль (сквозной или по разделам)", r.GostRef),
							Chapter:        f.Chapter,
							Quote:          q,
							Expected:       strPtr(firstNonAppMode),
							Actual:         strPtr(f.Mode),
							ParagraphIndex: pIdx,
						}, false)
					}
					switch f.Mode {
					case "continuous":
						if seq, err := strconv.Atoi(f.NumberRaw); err == nil {
							if seq != continuousExpected {
								b.add(domain.GostIssue{
									RuleCode:       r.RuleCode,
									Severity:       r.severity(),
									Message:        withGostRef("Нарушена сквозная нумерация формул", r.GostRef),
									Chapter:        f.Chapter,
									Quote:          q,
									Expected:       strPtr(fmt.Sprintf("(%d)", continuousExpected)),
									Actual:         strPtr("(" + f.NumberRaw + ")"),
									ParagraphIndex: pIdx,
								}, false)
							}
							continuousExpected = seq + 1
						}
					case "per_section":
						if parts := strings.SplitN(f.NumberRaw, ".", 2); len(parts) == 2 {
							secN, err1 := strconv.Atoi(parts[0])
							seq, err2 := strconv.Atoi(parts[1])
							if err1 == nil && err2 == nil {
								exp := perSectionExpected[secN] + 1
								if seq != exp {
									b.add(domain.GostIssue{
										RuleCode:       r.RuleCode,
										Severity:       r.severity(),
										Message:        withGostRef(fmt.Sprintf("Нарушена нумерация формул в разделе %d", secN), r.GostRef),
										Chapter:        f.Chapter,
										Quote:          q,
										Expected:       strPtr(fmt.Sprintf("(%d.%d)", secN, exp)),
										Actual:         strPtr("(" + f.NumberRaw + ")"),
										ParagraphIndex: pIdx,
									}, false)
								}
								perSectionExpected[secN] = seq
							}
						}
					}
				}
			}
		}

		// Check explanation keyword "где" (must not have colon after "где")
		if r.ForbidColonAfterWhere && f.ExplanationPara != nil {
			trimmed := strings.TrimSpace(f.ExplanationPara.Text)
			kw := strings.ToLower(r.ExplanationKeyword)
			if kw == "" {
				kw = "где"
			}
			low := strings.ToLower(trimmed)
			if strings.HasPrefix(low, kw+":") || strings.HasPrefix(low, kw+" :") {
				b.add(domain.GostIssue{
					RuleCode:       r.RuleCode,
					Severity:       r.severity(),
					Message:        withGostRef("После слова «где» в пояснении к формуле двоеточие не ставится", r.GostRef),
					Chapter:        f.Chapter,
					Quote:          makeQuote(trimmed),
					Expected:       strPtr("где ... (без двоеточия)"),
					Actual:         strPtr("где: ..."),
					ParagraphIndex: paraIndexPtr(f.ExplanationPara),
				}, false)
			}
		}
	}
}
