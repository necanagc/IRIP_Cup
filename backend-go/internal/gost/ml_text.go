package gost

import (
	"backend-go/internal/docx"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

var (
	reMLOnlyPageNum = regexp.MustCompile(`^\d{1,4}$`)
	reMLMultiSpace  = regexp.MustCompile(`[ \t\f\v\p{Zs}]+`)
	reMLURLOrPath   = regexp.MustCompile(`(?i)^(?:https?://|www\.|ftp://|[a-z]:\\|/(?:usr|etc|var|opt|home|app|src|api)/)`)
	reMLCodePrefix  = regexp.MustCompile(`(?i)^(?:import\s|from\s+\S+\s+import\s|package\s+\w|func\s+|def\s+\w|class\s+\w|public\s+|private\s+|protected\s+|const\s+|let\s+|var\s+|return\b|select\s+.+\s+from\b|insert\s+into\b|update\s+\w+\s+set\b|create\s+table\b|alter\s+table\b|drop\s+table\b|#include\b|using\s+namespace\b|namespace\s+\w|#!/|//|/\*|\*/|<\?xml|<!doctype|</?[a-z][\w:-]*[\s>]|docker\s+|git\s+|npm\s+|pip\s+|python3?\s+|curl\s+)`)
	reMLFormulaLine = regexp.MustCompile(`^[A-Za-zА-Яа-яЁё0-9_\s()\[\]{}+\-−–—*/=<>≤≥≈≠±×·÷^.,:;∑∏∫√∞α-ωΑ-Ω]+$`)
)

// ExtractMLText returns clean main-body prose from an analyzed .docx document,
// excluding non-prose sections (title page, TOC, tables, figures, formulas,
// code listings, captions, headings, bibliography, and appendices) so the AI
// detector evaluates only the student's actual prose.
func (ad *AnalyzedDocument) ExtractMLText(cfg *ProfileConfig) string {
	if ad == nil || ad.Doc == nil {
		return ""
	}
	var allowedCodeFonts []string
	if cfg != nil {
		allowedCodeFonts = cfg.Listings.CodeStyle.AllowedFontFamilies
	}
	monoFonts := buildCodeFontSet(allowedCodeFonts)

	parts, totalRunes := ad.collectMLParagraphs(monoFonts, false)
	if totalRunes < 200 && ad.HasTitlePage && hasOnlyInferredTitlePage(ad) {
		// Non-GOST document without structural headings where a page break caused
		// Pass 2 of findTitlePageEnd to mark page 1 as ZoneTitlePage.
		fallbackParts, fallbackRunes := ad.collectMLParagraphs(monoFonts, true)
		if fallbackRunes > totalRunes {
			parts = fallbackParts
		}
	}
	return strings.Join(parts, "\n\n")
}

func (ad *AnalyzedDocument) collectMLParagraphs(monoFonts map[string]bool, includeTitlePage bool) ([]string, int) {
	var parts []string
	totalRunes := 0

	for i, blk := range ad.Doc.Blocks {
		if blk.Kind != docx.BlockParagraph || blk.Paragraph == nil {
			// Skip tables (data tables, code tables, layout/formula tables).
			continue
		}
		if ad.BlockAppendixLet[i] != "" || isAppendixChapter(ad.BlockChap[i]) {
			continue
		}

		zone := ad.BlockZone[i]
		allowedZone := zone == ZoneBodyText || zone == ZoneLists || (includeTitlePage && zone == ZoneTitlePage)
		if !allowedZone {
			continue
		}

		p := blk.Paragraph
		if p.IsEmpty() || p.IsMathBlock || (p.HasMath && isFormulaOnlyParagraph(p)) {
			continue
		}
		if isLikelyCodeParagraph(p, monoFonts) {
			continue
		}

		text := normalizeMLParagraph(p.Text)
		if text == "" || looksLikeCodeOrNoise(text) {
			continue
		}

		parts = append(parts, text)
		totalRunes += utf8.RuneCountInString(text)
	}

	return parts, totalRunes
}

func hasOnlyInferredTitlePage(ad *AnalyzedDocument) bool {
	if len(ad.StructuralFound) == 0 {
		return true
	}
	if len(ad.StructuralFound) == 1 {
		_, hasTitle := ad.StructuralFound["title_page"]
		return hasTitle
	}
	return false
}

func isAppendixChapter(ch *string) bool {
	if ch == nil {
		return false
	}
	upper := strings.ToUpper(strings.TrimSpace(*ch))
	return strings.HasPrefix(upper, "ПРИЛОЖЕНИ")
}

func normalizeMLParagraph(raw string) string {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "")
	s = norm.NFC.String(s)
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = reMLMultiSpace.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	if s == "" || reMLOnlyPageNum.MatchString(s) {
		return ""
	}
	return s
}

func looksLikeCodeOrNoise(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return true
	}
	// Pipe-delimited table rows flattened into plain text.
	if strings.Count(trimmed, " | ") >= 2 {
		return true
	}

	var (
		cyrillicLetters int
		latinLetters    int
		digits          int
		codeSymbols     int
		nonSpaceRunes   int
	)
	for _, r := range trimmed {
		if unicode.IsSpace(r) {
			continue
		}
		nonSpaceRunes++
		switch {
		case unicode.In(r, unicode.Cyrillic):
			cyrillicLetters++
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			latinLetters++
		case unicode.IsDigit(r):
			digits++
		case isCodeSymbol(r):
			codeSymbols++
		}
	}

	if nonSpaceRunes == 0 {
		return true
	}
	totalLetters := cyrillicLetters + latinLetters
	if totalLetters == 0 {
		return true
	}
	cyrillicRatio := float64(cyrillicLetters) / float64(totalLetters)
	codeSymbolRatio := float64(codeSymbols) / float64(nonSpaceRunes)
	digitRatio := float64(digits) / float64(nonSpaceRunes)

	// URLs / filesystem paths without prose around them.
	if reMLURLOrPath.MatchString(trimmed) && cyrillicLetters < 15 {
		return true
	}

	// Lines starting with code/SQL/markup/CLI statements.
	if reMLCodePrefix.MatchString(trimmed) && cyrillicRatio < 0.30 {
		return true
	}

	// Predominantly Latin/ASCII blocks (source code, JSON, YAML, SQL, XML, stack traces).
	if totalLetters >= 10 && cyrillicRatio < 0.30 {
		return true
	}

	// Dense programming syntax punctuation ({}[]();=<>|/\) with limited Russian prose.
	if codeSymbols >= 4 && codeSymbolRatio >= 0.12 && cyrillicRatio < 0.65 {
		return true
	}

	// Numeric/symbolic tables or plain-text equations without real prose.
	if digitRatio >= 0.45 && cyrillicLetters < 20 {
		return true
	}
	if strings.Contains(trimmed, "=") && cyrillicLetters < 12 && reMLFormulaLine.MatchString(trimmed) {
		return true
	}

	return false
}

func isCodeSymbol(r rune) bool {
	switch r {
	case '{', '}', '[', ']', ';', '=', '<', '>', '*', '/', '\\', '|', '@', '#', '$', '_', '~', '^':
		return true
	}
	return false
}
