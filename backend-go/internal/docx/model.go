package docx

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// BlockKind distinguishes top-level elements inside w:body.
type BlockKind string

const (
	BlockParagraph BlockKind = "paragraph"
	BlockTable     BlockKind = "table"
)

// Document is the normalized, read-only representation of a parsed .docx file.
// All measurements are converted to human units (mm, cm, pt) and styles are
// resolved through the Word inheritance cascade.
type Document struct {
	Blocks          []Block
	Paragraphs      []*Paragraph
	Tables          []*Table
	Sections        []Section
	Bookmarks       map[string]int // bookmark name -> 0-based paragraph index
	AutoHyphenation bool
}

// Block represents a top-level body element (paragraph or table) in document order.
type Block struct {
	Index     int
	Kind      BlockKind
	Paragraph *Paragraph
	Table     *Table
}

// Section represents page geometry, margins, and headers/footers of a Word section.
type Section struct {
	Index              int
	WidthMM            float64
	HeightMM           float64
	Orientation        string // "portrait" | "landscape"
	BreakType          string // "nextPage" | "continuous" | "oddPage" | "evenPage" | ""
	Margins            MarginsMM
	DifferentFirstPage bool
	PageNumStart       *int // explicit w:pgNumType w:start value, if set
	HeaderDefault      *HeaderFooter
	HeaderFirst        *HeaderFooter
	FooterDefault      *HeaderFooter
	FooterFirst        *HeaderFooter
}

// MarginsMM holds page margins in millimeters.
type MarginsMM struct {
	LeftMM   float64
	RightMM  float64
	TopMM    float64
	BottomMM float64
	GutterMM float64
}

// HeaderFooter represents a parsed header*.xml or footer*.xml part.
type HeaderFooter struct {
	Location   string // "header" | "footer"
	Type       string // "default" | "first" | "even"
	Paragraphs []*Paragraph
	PageNumber *PageNumberInfo
}

// PageNumberInfo describes detected page numbering inside a header or footer.
type PageNumberInfo struct {
	Position        string // "bottom_center" | "bottom_right" | "bottom_left" | "top_center" | "top_right" | "top_left"
	Style           string // "arabic" | "roman" | "other"
	HasTrailingDot  bool
	FontFamily      string
	FontSizePT      float64
	ColorHex        string
	ParagraphText   string
}

// Paragraph is a single w:p element with resolved paragraph and run styles.
type Paragraph struct {
	Index                int // 0-based index among top-level paragraphs (-1 inside table/header/footer)
	BlockIndex           int // index in Document.Blocks (-1 inside table/header/footer)
	SectionIndex         int
	Text                 string
	Runs                 []Run
	StyleID              string
	StyleName            string
	OutlineLevel         *int // 0-based heading outline level (0 = Heading 1)
	Style                ResolvedParagraphStyle
	List                 *ListInfo
	Fields               []WordField
	Hyperlinks           []Hyperlink
	HasDrawing           bool
	HasFloatingDrawing   bool         // true when paragraph drawing uses floating <wp:anchor> without <wp:inline>
	TextBoxParagraphs    []*Paragraph // paragraphs nested inside <w:drawing>/<w:pict> text boxes (e.g. grouped figure captions)
	HasMath              bool
	IsMathBlock          bool   // wrapped in m:oMathPara
	MathAlignment        string // effective alignment of m:oMathPara ("center", "left", "right")
	HasDirectAlign       bool   // true when w:pPr explicitly sets w:jc
	HasPageBreakBefore   bool
	HasInlinePageBreak   bool
	HasRenderedPageBreak bool
	InTOCSDT             bool // inside <w:sdt> Table of Contents block
	TabStops             []TabStop
	HasTab               bool
	DefaultRunStyle      ResolvedRunStyle  // fallback run typography (used when a field has no cached text)
	FieldRunStyle        *ResolvedRunStyle // explicit rPr captured from field runs (fldChar/instrText) or pPr/rPr for uncached fields
}

// TabStop represents a w:tab entry in w:pPr/w:tabs.
type TabStop struct {
	Val    string  // "left" | "center" | "right" | "decimal" | "clear"
	Leader string  // "dot" | "hyphen" | "underscore" | "none"
	PosCM  float64
}

// ResolvedParagraphStyle holds effective paragraph formatting after cascade resolution.
type ResolvedParagraphStyle struct {
	Alignment         string  // "left" | "center" | "right" | "justify"
	LineSpacing       float64 // multiplier (e.g. 1.5, 1.0)
	LineSpacingPT     float64 // exact/atLeast line height in points when LineSpacingRule != "auto"
	LineSpacingRule   string  // "auto" | "exact" | "atLeast"
	FirstLineIndentCM float64 // positive for first-line indent, 0 when hanging or none
	HangingIndentCM   float64 // positive when hanging indent is set
	LeftIndentCM      float64
	RightIndentCM     float64
	SpaceBeforePT     float64
	SpaceAfterPT      float64
	KeepWithNext      bool
	PageBreakBefore   bool
	SuppressHyphens   bool
	FrameXAlign       string // horizontal alignment from w:framePr/@w:xAlign ("left"|"center"|"right")
	TabStops          []TabStop
}

// Run represents a contiguous formatted text run inside a paragraph.
type Run struct {
	Text        string
	Style       ResolvedRunStyle
	IsHyperlink bool
	IsField     bool
}

// ResolvedRunStyle holds effective character formatting after cascade resolution.
type ResolvedRunStyle struct {
	FontFamily string
	FontSizePT float64
	ColorHex   string // lowercase 6-digit hex or "auto"
	Bold       bool
	Italic     bool
	Underline  bool
	AllCaps    bool
}

// ListInfo describes list membership resolved via word/numbering.xml.
type ListInfo struct {
	NumID          int
	Level          int
	NumFmt         string // "bullet", "decimal", "russianLower", "lowerLetter", etc.
	LevelText      string // raw w:lvlText e.g. "•", "-", "%1)", "%1."
	MarkerText     string // rendered marker for this item (e.g. "•", "–", "а)", "1)")
	IsOrdered      bool
	LeftIndentCM   float64
	HangingCM      float64
	VisualIndentCM float64 // visual position of marker: LeftIndentCM - HangingCM
}

// WordField represents a Word field (w:fldSimple or w:fldChar begin/separate/end).
type WordField struct {
	Kind        string // "TOC", "REF", "PAGEREF", "PAGE", "HYPERLINK", "SEQ", "OTHER"
	Instruction string
	Result      string
	Target      string // bookmark target for REF / PAGEREF / HYPERLINK \l
}

// Hyperlink represents a w:hyperlink element inside a paragraph.
type Hyperlink struct {
	Target   string // external URL or internal anchor
	Anchor   string // internal bookmark name
	External bool
	Text     string
	Runs     []Run
}

// Table represents a w:tbl element inside w:body.
type Table struct {
	BlockIndex         int
	SectionIndex       int
	Rows               []TableRow
	Borders            TableBorders
	HasRepeatHeader    bool // first row has w:tblHeader
	IsBorderlessLayout bool
}

// TableRow represents a w:tr element.
type TableRow struct {
	Cells    []TableCell
	IsHeader bool // w:tblHeader
}

// TableCell represents a w:tc element.
type TableCell struct {
	Paragraphs []*Paragraph
	Borders    TableBorders
	GridSpan   int
	Text       string
}

// TableBorders summarizes border presence on a table or cell.
type TableBorders struct {
	Top        bool
	Bottom     bool
	Left       bool
	Right      bool
	InsideH    bool
	InsideV    bool
	DiagonalTL bool // tl2br
	DiagonalTR bool // tr2bl
}

// HasOuterBorders reports whether all 4 outer sides have visible borders.
func (b TableBorders) HasOuterBorders() bool {
	return b.Top && b.Bottom && b.Left && b.Right
}

// HasAnyBorder reports whether any border side is visible.
func (b TableBorders) HasAnyBorder() bool {
	return b.Top || b.Bottom || b.Left || b.Right || b.InsideH || b.InsideV
}

// HasDiagonal reports whether either diagonal border is present.
func (b TableBorders) HasDiagonal() bool {
	return b.DiagonalTL || b.DiagonalTR
}

// IsEmpty reports whether the paragraph contains no visible text, drawings, or formulas.
func (p *Paragraph) IsEmpty() bool {
	return strings.TrimSpace(p.Text) == "" && !p.HasDrawing && !p.HasMath
}

// StartsNewPage reports whether the paragraph explicitly begins on a new page.
func (p *Paragraph) StartsNewPage() bool {
	return p.HasPageBreakBefore || p.HasInlinePageBreak || p.HasRenderedPageBreak
}

var (
	reOnlyPageNum    = regexp.MustCompile(`^\d{1,4}$`)
	reMultiWhitespace = regexp.MustCompile(`[ \t\f\v\p{Zs}]+`)
)

// PlainText extracts normalized plain text suitable for the Python ML service
// (NFC Unicode, \r removed, collapsed horizontal spaces, empty paragraphs and
// standalone page numbers omitted, paragraph breaks preserved).
func (d *Document) PlainText() string {
	var parts []string
	for _, blk := range d.Blocks {
		switch blk.Kind {
		case BlockParagraph:
			if blk.Paragraph == nil {
				continue
			}
			if line := normalizeParagraphForML(blk.Paragraph.Text); line != "" {
				parts = append(parts, line)
			}
		case BlockTable:
			if blk.Table == nil {
				continue
			}
			for _, row := range blk.Table.Rows {
				var cells []string
				for _, cell := range row.Cells {
					if t := normalizeParagraphForML(cell.Text); t != "" {
						cells = append(cells, t)
					}
				}
				if len(cells) > 0 {
					parts = append(parts, strings.Join(cells, " | "))
				}
			}
		}
	}
	return strings.Join(parts, "\n\n")
}

func normalizeParagraphForML(raw string) string {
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
	s = reMultiWhitespace.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	if s == "" || reOnlyPageNum.MatchString(s) {
		return ""
	}
	return s
}
