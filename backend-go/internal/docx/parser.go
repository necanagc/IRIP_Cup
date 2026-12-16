package docx

import (
	"backend-go/internal/domain"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"
)

// OOXML default page dimensions (US Letter 8.5x11in, 1in margins) when w:pgSz / w:pgMar are absent.
const (
	defaultPageWidthMM  = 215.9
	defaultPageHeightMM = 279.4
	defaultMarginMM     = 25.4
)

// Parser parses .docx archives into a normalized *Document.
type Parser struct {
	limits domain.UploadLimits
}

// NewParser creates a new .docx parser enforcing the provided upload/XML limits.
func NewParser(limits domain.UploadLimits) *Parser {
	return &Parser{limits: normalizeLimits(limits)}
}

type relEntry struct {
	ID       string
	Type     string
	Target   string
	External bool
}

type rawSection struct {
	WidthMM            float64
	HeightMM           float64
	Orientation        string
	BreakType          string
	Margins            MarginsMM
	DifferentFirstPage bool
	PageNumStart       *int
	HeaderDefaultRel   string
	HeaderFirstRel     string
	FooterDefaultRel   string
	FooterFirstRel     string
}

type parseCtx struct {
	arch        *docxArchive
	styles      *styleSheet
	numbering   *numberingDefs
	rels        map[string]relEntry
	doc         *Document
	gutterAtTop bool
	sectionIdx  int
	rawSects    []rawSection
	bodyFields  []*fieldState
}

// Parse opens and parses a .docx binary payload in memory.
// Malformed archives or XML return an error wrapping domain.ErrInvalidDocx.
func (p *Parser) Parse(ctx context.Context, data []byte) (*Document, error) {
	arch, err := openArchive(ctx, data, p.limits)
	if err != nil {
		return nil, err
	}

	themeBytes, err := arch.readPart(ctx, "word/theme/theme1.xml")
	if err != nil {
		return nil, err
	}
	theme := parseTheme(themeBytes)

	stylesBytes, err := arch.readPart(ctx, "word/styles.xml")
	if err != nil {
		return nil, err
	}
	styles := parseStyles(stylesBytes, theme)

	numBytes, err := arch.readPart(ctx, "word/numbering.xml")
	if err != nil {
		return nil, err
	}
	numbering := parseNumbering(numBytes, theme, styles)

	relsBytes, err := arch.readPart(ctx, "word/_rels/document.xml.rels")
	if err != nil {
		return nil, err
	}
	rels := parseRels(relsBytes)

	settingsBytes, err := arch.readPart(ctx, "word/settings.xml")
	if err != nil {
		return nil, err
	}

	docBytes, err := arch.readPart(ctx, "word/document.xml")
	if err != nil {
		return nil, err
	}
	if len(docBytes) == 0 {
		return nil, fmt.Errorf("%w: пустой word/document.xml", domain.ErrInvalidDocx)
	}

	autoHyphen, gutterAtTop := parseSettings(settingsBytes)
	pc := &parseCtx{
		arch:        arch,
		styles:      styles,
		numbering:   numbering,
		rels:        rels,
		gutterAtTop: gutterAtTop,
		doc: &Document{
			Bookmarks:       make(map[string]int),
			AutoHyphenation: autoHyphen,
		},
	}

	if err := pc.parseDocumentXML(ctx, docBytes); err != nil {
		return nil, err
	}

	if err := pc.resolveSections(ctx); err != nil {
		return nil, err
	}

	return pc.doc, nil
}

func (pc *parseCtx) parseDocumentXML(ctx context.Context, data []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	inBody := false
	foundDoc := false

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: некорректный XML в word/document.xml", domain.ErrInvalidDocx)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "document":
				foundDoc = true
			case "body":
				inBody = true
				if err := pc.parseBodyContainer(ctx, dec, false); err != nil {
					return err
				}
				inBody = false
			default:
				if inBody {
					skipElement(dec)
				}
			}
		}
	}
	if !foundDoc {
		return fmt.Errorf("%w: отсутствует корневой элемент w:document", domain.ErrInvalidDocx)
	}
	return nil
}

func (pc *parseCtx) parseBodyContainer(ctx context.Context, dec *xml.Decoder, inTOCSDT bool) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: ошибка разбора содержимого документа", domain.ErrInvalidDocx)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				var nestedParas []*Paragraph
				para, sectPr, err := pc.parseParagraph(dec, true, inTOCSDT, "", func(np *Paragraph) {
					if np != nil && !np.IsEmpty() {
						nestedParas = append(nestedParas, np)
					}
				})
				if err != nil {
					return err
				}
				para.Index = len(pc.doc.Paragraphs)
				para.BlockIndex = len(pc.doc.Blocks)
				para.SectionIndex = pc.sectionIdx
				if len(nestedParas) > 0 {
					for _, np := range nestedParas {
						np.Index = para.Index
						np.BlockIndex = para.BlockIndex
						np.SectionIndex = pc.sectionIdx
					}
					para.TextBoxParagraphs = nestedParas
				}
				pc.doc.Paragraphs = append(pc.doc.Paragraphs, para)
				pc.doc.Blocks = append(pc.doc.Blocks, Block{
					Index:     para.BlockIndex,
					Kind:      BlockParagraph,
					Paragraph: para,
				})
				if sectPr != nil {
					pc.rawSects = append(pc.rawSects, *sectPr)
					pc.sectionIdx++
				}
			case "tbl":
				tbl, err := pc.parseTable(dec)
				if err != nil {
					return err
				}
				tbl.BlockIndex = len(pc.doc.Blocks)
				tbl.SectionIndex = pc.sectionIdx
				pc.doc.Tables = append(pc.doc.Tables, tbl)
				pc.doc.Blocks = append(pc.doc.Blocks, Block{
					Index: tbl.BlockIndex,
					Kind:  BlockTable,
					Table: tbl,
				})
			case "sdt":
				if err := pc.parseSDT(ctx, dec, inTOCSDT); err != nil {
					return err
				}
			case "sectPr":
				sect := parseSectPrElement(dec)
				pc.rawSects = append(pc.rawSects, sect)
			case "bookmarkStart":
				if name := attrVal(t.Attr, "name"); isTrackableBookmark(name) {
					pc.doc.Bookmarks[name] = len(pc.doc.Paragraphs)
				}
				skipElement(dec)
			case "Fallback":
				skipElement(dec)
			default:
				skipElement(dec)
			}
		case xml.EndElement:
			return nil
		}
	}
}

func (pc *parseCtx) parseSDT(ctx context.Context, dec *xml.Decoder, parentTOC bool) error {
	isTOC := parentTOC
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return nil
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "docPartGallery":
				val := strings.ToLower(attrVal(t.Attr, "val"))
				if strings.Contains(val, "table of contents") || strings.Contains(val, "оглавлен") {
					isTOC = true
				}
				skipElement(dec)
			case "alias", "tag":
				val := strings.ToLower(attrVal(t.Attr, "val"))
				if strings.Contains(val, "toc") || strings.Contains(val, "table of contents") {
					isTOC = true
				}
				skipElement(dec)
			case "sdtContent":
				if err := pc.parseBodyContainer(ctx, dec, isTOC); err != nil {
					return err
				}
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return nil
}

type fieldState struct {
	phase   int // 1 = collecting instr, 2 = collecting result
	instr   strings.Builder
	result  strings.Builder
	emitted bool
}

func (pc *parseCtx) parseParagraph(dec *xml.Decoder, topLevel bool, inTOCSDT bool, tableStyleID string, onNestedPara func(*Paragraph)) (*Paragraph, *rawSection, error) {
	para := &Paragraph{
		Index:      -1,
		BlockIndex: -1,
		InTOCSDT:   inTOCSDT,
	}
	var (
		directPPr partialPPr
		sectPr    *rawSection
		textBuf   strings.Builder
		ptabStops []TabStop
	)
	// Use a body-level field stack for top-level paragraphs so multi-paragraph Word fields
	// (especially TOC fields spanning dozens of paragraphs) are tracked cleanly.
	var localFields []*fieldState
	fieldStack := &localFields
	if topLevel {
		fieldStack = &pc.bodyFields
	}

	appendRun := func(r Run) {
		if r.Text == "" {
			return
		}
		para.Runs = append(para.Runs, r)
		textBuf.WriteString(r.Text)
		if len(*fieldStack) > 0 {
			top := (*fieldStack)[len(*fieldStack)-1]
			if top.phase == 2 {
				top.result.WriteString(r.Text)
			}
		}
	}

	var parseRun func(inHyperlink bool) (Run, bool)
	parseRun = func(inHyperlink bool) (Run, bool) {
		var (
			rPr          partialRPr
			hasDirectRPr bool
			hasFieldNode bool
			runText      strings.Builder
			hasDraw      bool
		)
		depth := 1
		for depth > 0 {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				switch t.Name.Local {
				case "rPr":
					rPr = parseRPrElement(dec, pc.styles.theme)
					hasDirectRPr = rPr.FontFamily != nil || rPr.FontSizePT != nil || rPr.ColorHex != nil || rPr.StyleID != ""
				case "t":
					txt := readElementText(dec)
					runText.WriteString(txt)
				case "tab":
					runText.WriteString("\t")
					para.HasTab = true
					skipElement(dec)
				case "ptab":
					runText.WriteString("\t")
					para.HasTab = true
					ptabStops = append(ptabStops, TabStop{
						Val:    attrVal(t.Attr, "alignment"),
						Leader: attrVal(t.Attr, "leader"),
					})
					skipElement(dec)
				case "br":
					brType := strings.ToLower(attrVal(t.Attr, "type"))
					if brType == "page" {
						para.HasInlinePageBreak = true
					} else {
						runText.WriteString("\n")
					}
					skipElement(dec)
				case "cr":
					runText.WriteString("\n")
					skipElement(dec)
				case "lastRenderedPageBreak":
					para.HasRenderedPageBreak = true
					skipElement(dec)
				case "noBreakHyphen":
					runText.WriteString("-")
					skipElement(dec)
				case "Fallback":
					skipElement(dec)
				case "drawing":
					para.HasDrawing = true
					hasDraw = true
					isInline, isAnchor := pc.inspectDrawingElement(dec, onNestedPara)
					if isAnchor && !isInline {
						para.HasFloatingDrawing = true
					}
				case "pict":
					para.HasDrawing = true
					hasDraw = true
					if onNestedPara != nil {
						pc.extractTextBoxParagraphs(dec, onNestedPara)
					} else {
						skipElement(dec)
					}
				case "object":
					if isEquationOLEObject(dec) {
						para.HasMath = true
					} else {
						para.HasDrawing = true
						hasDraw = true
					}
				case "fldChar":
					hasFieldNode = true
					ft := strings.ToLower(attrVal(t.Attr, "fldCharType"))
					switch ft {
					case "begin":
						*fieldStack = append(*fieldStack, &fieldState{phase: 1})
					case "separate":
						if len(*fieldStack) > 0 {
							top := (*fieldStack)[len(*fieldStack)-1]
							top.phase = 2
							// Emit TOC immediately on separate because its matching "end" lives many paragraphs later.
							wf := buildWordField(top.instr.String(), "")
							if wf.Kind == "TOC" && !top.emitted {
								para.Fields = append(para.Fields, wf)
								top.emitted = true
							}
						}
					case "end":
						if len(*fieldStack) > 0 {
							f := (*fieldStack)[len(*fieldStack)-1]
							*fieldStack = (*fieldStack)[:len(*fieldStack)-1]
							if !f.emitted {
								wf := buildWordField(f.instr.String(), f.result.String())
								para.Fields = append(para.Fields, wf)
							}
						}
					}
					skipElement(dec)
				case "instrText":
					hasFieldNode = true
					txt := readElementText(dec)
					if len(*fieldStack) > 0 && (*fieldStack)[len(*fieldStack)-1].phase == 1 {
						(*fieldStack)[len(*fieldStack)-1].instr.WriteString(txt)
					}
				default:
					depth++
				}
			case xml.EndElement:
				depth--
			}
		}
		_ = hasDraw
		style := pc.styles.resolveRunStyle(rPr, directPPr.StyleID, tableStyleID)
		if hasFieldNode && hasDirectRPr && para.FieldRunStyle == nil {
			s := style
			para.FieldRunStyle = &s
		}
		inField := false
		for _, f := range *fieldStack {
			// A multi-paragraph TOC field wraps regular TOC entry runs; treat only inner leaf fields (e.g. PAGEREF/REF/PAGE) as IsField.
			if f.emitted {
				continue
			}
			inField = true
			break
		}
		return Run{
			Text:        runText.String(),
			Style:       style,
			IsHyperlink: inHyperlink,
			IsField:     inField,
		}, true
	}

	var parseFldSimple func(start xml.StartElement, inHyperlink bool, hl *Hyperlink, hlText *strings.Builder)
	parseFldSimple = func(start xml.StartElement, inHyperlink bool, hl *Hyperlink, hlText *strings.Builder) {
		instr := attrVal(start.Attr, "instr")
		var resBuf strings.Builder
		fDepth := 1
		for fDepth > 0 {
			ftok, err := dec.Token()
			if err != nil {
				break
			}
			switch ft := ftok.(type) {
			case xml.StartElement:
				switch ft.Name.Local {
				case "r":
					if r, ok := parseRun(inHyperlink); ok {
						r.IsField = true
						appendRun(r)
						resBuf.WriteString(r.Text)
						if hl != nil && r.Text != "" {
							hl.Runs = append(hl.Runs, r)
							if hlText != nil {
								hlText.WriteString(r.Text)
							}
						}
					}
				case "bookmarkStart":
					if name := attrVal(ft.Attr, "name"); isTrackableBookmark(name) {
						if topLevel {
							pc.doc.Bookmarks[name] = len(pc.doc.Paragraphs)
						} else {
							pc.doc.Bookmarks[name] = max(len(pc.doc.Paragraphs)-1, 0)
						}
					}
					skipElement(dec)
				case "del", "Fallback":
					skipElement(dec)
				default:
					fDepth++
				}
			case xml.EndElement:
				fDepth--
			}
		}
		para.Fields = append(para.Fields, buildWordField(instr, resBuf.String()))
	}

	var parseParaChildren func()
	parseParaChildren = func() {
		depth := 1
		for depth > 0 {
			tok, err := dec.Token()
			if err != nil {
				return
			}
			switch t := tok.(type) {
			case xml.StartElement:
				switch t.Name.Local {
				case "pPr":
					var pSect *rawSection
					directPPr, pSect = parsePPrWithSection(dec, pc.styles.theme)
					if pSect != nil {
						sectPr = pSect
					}
				case "r":
					if r, ok := parseRun(false); ok {
						appendRun(r)
					}
				case "hyperlink":
					hl := Hyperlink{
						Anchor: attrVal(t.Attr, "anchor"),
					}
					if rid := attrVal(t.Attr, "id"); rid != "" {
						if rel, ok := pc.rels[rid]; ok {
							hl.Target = rel.Target
							hl.External = rel.External
						}
					}
					var hlText strings.Builder
					hDepth := 1
					for hDepth > 0 {
						htok, err := dec.Token()
						if err != nil {
							break
						}
						switch ht := htok.(type) {
						case xml.StartElement:
							switch ht.Name.Local {
							case "r":
								if r, ok := parseRun(true); ok {
									appendRun(r)
									if r.Text != "" {
										hl.Runs = append(hl.Runs, r)
										hlText.WriteString(r.Text)
									}
								}
							case "fldSimple":
								parseFldSimple(ht, true, &hl, &hlText)
							case "bookmarkStart":
								if name := attrVal(ht.Attr, "name"); isTrackableBookmark(name) {
									if topLevel {
										pc.doc.Bookmarks[name] = len(pc.doc.Paragraphs)
									} else {
										pc.doc.Bookmarks[name] = max(len(pc.doc.Paragraphs)-1, 0)
									}
								}
								skipElement(dec)
							case "del", "Fallback":
								skipElement(dec)
							default:
								hDepth++
							}
						case xml.EndElement:
							hDepth--
						}
					}
					hl.Text = hlText.String()
					para.Hyperlinks = append(para.Hyperlinks, hl)
				case "fldSimple":
					parseFldSimple(t, false, nil, nil)
				case "bookmarkStart":
					if name := attrVal(t.Attr, "name"); isTrackableBookmark(name) {
						if topLevel {
							pc.doc.Bookmarks[name] = len(pc.doc.Paragraphs)
						} else {
							pc.doc.Bookmarks[name] = max(len(pc.doc.Paragraphs)-1, 0)
						}
					}
					skipElement(dec)
				case "oMathPara":
					para.HasMath = true
					para.IsMathBlock = true
					txt, mathAlign := readMathPara(dec)
					if mathAlign != "" {
						para.MathAlignment = mathAlign
					} else if para.MathAlignment == "" {
						para.MathAlignment = "center"
					}
					if txt != "" {
						textBuf.WriteString(txt)
					}
				case "oMath":
					para.HasMath = true
					txt := readMathText(dec)
					if txt != "" {
						textBuf.WriteString(txt)
					}
				case "ins":
					// Tracked insertion: descend transparently.
					parseParaChildren()
				case "del", "Fallback":
					// Tracked deletion / AlternateContent fallback: ignore.
					skipElement(dec)
				case "smartTag", "sdt", "sdtContent":
					parseParaChildren()
				default:
					depth++
				}
			case xml.EndElement:
				depth--
			}
		}
	}

	parseParaChildren()

	// Prune any unclosed non-TOC fields at paragraph boundary so malformed XML or tracked
	// deletions (<w:del>) hiding fldCharType="end" cannot poison subsequent paragraphs.
	if topLevel && len(pc.bodyFields) > 0 {
		kept := pc.bodyFields[:0]
		for _, f := range pc.bodyFields {
			if f.emitted || strings.HasPrefix(strings.ToUpper(strings.TrimSpace(f.instr.String())), "TOC") {
				kept = append(kept, f)
			}
		}
		pc.bodyFields = kept
	}

	// Resolve numbering and paragraph style.
	var numID, ilvl int
	hasNum := false
	if directPPr.NumID != nil {
		numID = *directPPr.NumID
		if directPPr.NumILvl != nil {
			ilvl = *directPPr.NumILvl
		}
		hasNum = numID != 0
	} else if directPPr.StyleID != "" {
		if sid, slvl, ok := pc.styles.resolveStyleNumPr(directPPr.StyleID); ok && sid != 0 {
			numID, ilvl, hasNum = sid, slvl, true
			if directPPr.NumILvl != nil {
				ilvl = *directPPr.NumILvl
			}
		}
	}

	var numPPr *partialPPr
	if hasNum {
		if lvl := pc.numbering.levelDef(numID, ilvl); lvl != nil {
			numPPr = &lvl.PPr
		}
	}

	resolvedStyle, outlineLvl, styleName := pc.styles.resolveParagraphStyle(directPPr, numPPr, tableStyleID)
	para.DefaultRunStyle = pc.styles.resolveRunStyle(partialRPr{}, directPPr.StyleID, tableStyleID)
	if para.FieldRunStyle == nil && directPPr.RPr != nil {
		if directPPr.RPr.FontFamily != nil || directPPr.RPr.FontSizePT != nil || directPPr.RPr.ColorHex != nil || directPPr.RPr.StyleID != "" {
			s := pc.styles.resolveRunStyle(*directPPr.RPr, directPPr.StyleID, tableStyleID)
			para.FieldRunStyle = &s
		}
	}

	// Refine exact/atLeast line spacing multiplier using the actual paragraph font size.
	if (resolvedStyle.LineSpacingRule == "exact" || resolvedStyle.LineSpacingRule == "atLeast") && resolvedStyle.LineSpacingPT > 0 {
		refSize := para.DefaultRunStyle.FontSizePT
		for _, r := range para.Runs {
			if strings.TrimSpace(r.Text) != "" && r.Style.FontSizePT > 0 {
				refSize = r.Style.FontSizePT
				break
			}
		}
		if refSize > 0 {
			ratio := resolvedStyle.LineSpacingPT / refSize
			if resolvedStyle.LineSpacingRule == "atLeast" && ratio < 1.0 {
				ratio = 1.0
			}
			resolvedStyle.LineSpacing = ratio
		}
	}

	para.Style = resolvedStyle
	para.StyleID = directPPr.StyleID
	para.StyleName = styleName
	para.OutlineLevel = outlineLvl
	para.HasDirectAlign = directPPr.Alignment != nil
	para.HasPageBreakBefore = resolvedStyle.PageBreakBefore
	if len(resolvedStyle.TabStops) > 0 || len(ptabStops) > 0 {
		combined := make([]TabStop, 0, len(resolvedStyle.TabStops)+len(ptabStops))
		combined = append(combined, resolvedStyle.TabStops...)
		combined = append(combined, ptabStops...)
		para.TabStops = combined
	}
	para.Text = textBuf.String()

	if hasNum {
		listInfo, _ := pc.numbering.resolve(numID, ilvl, resolvedStyle)
		para.List = listInfo
	}

	return para, sectPr, nil
}

func parsePPrWithSection(dec *xml.Decoder, theme themeFonts) (partialPPr, *rawSection) {
	var p partialPPr
	var sect *rawSection
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return p, sect
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "pStyle":
				p.StyleID = attrVal(t.Attr, "val")
				skipElement(dec)
			case "jc":
				al := normalizeAlignment(attrVal(t.Attr, "val"))
				if al != "" {
					p.Alignment = &al
				}
				skipElement(dec)
			case "spacing":
				if v, ok := parseFloatAttr(t.Attr, "before"); ok {
					pt := twipsToPT(v)
					p.SpaceBeforePT = &pt
				}
				if v, ok := parseFloatAttr(t.Attr, "after"); ok {
					pt := twipsToPT(v)
					p.SpaceAfterPT = &pt
				}
				if v, ok := parseFloatAttr(t.Attr, "line"); ok {
					p.LineVal = &v
				}
				if r := attrVal(t.Attr, "lineRule"); r != "" {
					p.LineRule = &r
				}
				skipElement(dec)
			case "ind":
				if v, ok := parseFloatAttr(t.Attr, "firstLine"); ok {
					cm := twipsToCM(v)
					p.FirstLineCM = &cm
				}
				if v, ok := parseFloatAttr(t.Attr, "hanging"); ok {
					cm := twipsToCM(v)
					p.HangingCM = &cm
				}
				if v, ok := parseFloatAttr(t.Attr, "left"); ok {
					cm := twipsToCM(v)
					p.LeftIndentCM = &cm
				} else if v, ok := parseFloatAttr(t.Attr, "start"); ok {
					cm := twipsToCM(v)
					p.LeftIndentCM = &cm
				}
				if v, ok := parseFloatAttr(t.Attr, "right"); ok {
					cm := twipsToCM(v)
					p.RightIndentCM = &cm
				} else if v, ok := parseFloatAttr(t.Attr, "end"); ok {
					cm := twipsToCM(v)
					p.RightIndentCM = &cm
				}
				skipElement(dec)
			case "keepNext":
				b := parseOOXMLBoolAttr(t.Attr, "val", true)
				p.KeepWithNext = &b
				skipElement(dec)
			case "pageBreakBefore":
				b := parseOOXMLBoolAttr(t.Attr, "val", true)
				p.PageBreakBefore = &b
				skipElement(dec)
			case "suppressAutoHyphens":
				b := parseOOXMLBoolAttr(t.Attr, "val", true)
				p.SuppressHyphens = &b
				skipElement(dec)
			case "framePr":
				if xa := normalizeAlignment(attrVal(t.Attr, "xAlign")); xa != "" {
					p.FrameXAlign = &xa
				}
				skipElement(dec)
			case "outlineLvl":
				if v, ok := parseIntAttr(t.Attr, "val"); ok && v >= 0 && v < 9 {
					p.OutlineLevel = &v
				}
				skipElement(dec)
			case "numPr":
				numID, ilvl := parseNumPrElement(dec)
				if numID != nil {
					p.NumID = numID
				}
				if ilvl != nil {
					p.NumILvl = ilvl
				}
			case "tabs":
				p.TabStops = parseTabsElement(dec)
			case "rPr":
				rpr := parseRPrElement(dec, theme)
				p.RPr = &rpr
			case "sectPr":
				s := parseSectPrElement(dec)
				sect = &s
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return p, sect
}

func (pc *parseCtx) parseTable(dec *xml.Decoder) (*Table, error) {
	tbl := &Table{}
	var (
		tblStyleID      string
		explicitBorders partialBorders
		anyDiagonal     bool
		anyCellBorder   bool
	)

	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tblPr":
				tblStyleID, explicitBorders = parseTblPrElement(dec)
			case "tr":
				row, err := pc.parseTableRow(dec, tblStyleID)
				if err != nil {
					return nil, err
				}
				if len(tbl.Rows) == 0 && row.IsHeader {
					tbl.HasRepeatHeader = true
				}
				for _, c := range row.Cells {
					if c.Borders.HasDiagonal() {
						anyDiagonal = true
					}
					if c.Borders.HasAnyBorder() {
						anyCellBorder = true
					}
				}
				tbl.Rows = append(tbl.Rows, row)
			case "bookmarkStart":
				if name := attrVal(t.Attr, "name"); isTrackableBookmark(name) {
					pc.doc.Bookmarks[name] = max(len(pc.doc.Paragraphs)-1, 0)
				}
				skipElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}

	var merged partialBorders
	if tblStyleID != "" {
		merged = pc.styles.resolveTableBorders(tblStyleID)
	}
	merged = mergePartialBorders(merged, explicitBorders)
	tbl.Borders = merged.toTableBorders()
	if anyDiagonal {
		tbl.Borders.DiagonalTL = true
	}

	// If any outer border side was drawn via individual cell borders instead of tblBorders, merge it
	// across all edge cells (handles LibreOffice / Google Docs exports and merged header cells).
	if anyCellBorder && len(tbl.Rows) > 0 {
		firstRow := tbl.Rows[0]
		lastRow := tbl.Rows[len(tbl.Rows)-1]
		for _, c := range firstRow.Cells {
			if c.Borders.Top {
				tbl.Borders.Top = true
				break
			}
		}
		for _, c := range lastRow.Cells {
			if c.Borders.Bottom {
				tbl.Borders.Bottom = true
				break
			}
		}
		for _, r := range tbl.Rows {
			if len(r.Cells) == 0 {
				continue
			}
			if r.Cells[0].Borders.Left {
				tbl.Borders.Left = true
			}
			if r.Cells[len(r.Cells)-1].Borders.Right {
				tbl.Borders.Right = true
			}
		}
	}

	tbl.IsBorderlessLayout = !tbl.Borders.HasAnyBorder() && !anyCellBorder
	return tbl, nil
}

func parseTblPrElement(dec *xml.Decoder) (string, partialBorders) {
	var (
		styleID string
		borders partialBorders
	)
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tblStyle":
				styleID = attrVal(t.Attr, "val")
				skipElement(dec)
			case "tblBorders":
				borders = parsePartialBordersElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return styleID, borders
}

func (pc *parseCtx) parseTableRow(dec *xml.Decoder, tableStyleID string) (TableRow, error) {
	var row TableRow
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "trPr":
				row.IsHeader = parseTrPrHeader(dec)
			case "tc":
				cell, err := pc.parseTableCell(dec, tableStyleID)
				if err != nil {
					return row, err
				}
				row.Cells = append(row.Cells, cell)
			case "bookmarkStart":
				if name := attrVal(t.Attr, "name"); isTrackableBookmark(name) {
					pc.doc.Bookmarks[name] = max(len(pc.doc.Paragraphs)-1, 0)
				}
				skipElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return row, nil
}

func parseTrPrHeader(dec *xml.Decoder) bool {
	isHeader := false
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "tblHeader" {
				isHeader = parseOOXMLBoolAttr(t.Attr, "val", true)
				skipElement(dec)
			} else {
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return isHeader
}

func (pc *parseCtx) parseTableCell(dec *xml.Decoder, tableStyleID string) (TableCell, error) {
	cell := TableCell{GridSpan: 1}
	var parts []string
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tcPr":
				cell.Borders, cell.GridSpan = parseTcPr(dec)
			case "p":
				para, _, err := pc.parseParagraph(dec, false, false, tableStyleID, nil)
				if err != nil {
					return cell, err
				}
				cell.Paragraphs = append(cell.Paragraphs, para)
				if txt := strings.TrimSpace(para.Text); txt != "" {
					parts = append(parts, txt)
				}
			case "tbl":
				// Parse nested table independently so its tcPr does not overwrite the outer cell's borders/gridSpan.
				nested, err := pc.parseTable(dec)
				if err != nil {
					return cell, err
				}
				for _, nr := range nested.Rows {
					for _, nc := range nr.Cells {
						cell.Paragraphs = append(cell.Paragraphs, nc.Paragraphs...)
						if txt := strings.TrimSpace(nc.Text); txt != "" {
							parts = append(parts, txt)
						}
					}
				}
			case "bookmarkStart":
				if name := attrVal(t.Attr, "name"); isTrackableBookmark(name) {
					pc.doc.Bookmarks[name] = max(len(pc.doc.Paragraphs)-1, 0)
				}
				skipElement(dec)
			case "Fallback":
				skipElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	cell.Text = strings.Join(parts, "\n")
	return cell, nil
}

func parseTcPr(dec *xml.Decoder) (TableBorders, int) {
	var b TableBorders
	span := 1
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tcBorders":
				b = parseBordersElement(dec)
			case "gridSpan":
				if v, ok := parseIntAttr(t.Attr, "val"); ok && v > 0 {
					span = v
				}
				skipElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return b, span
}

func parseSectPrElement(dec *xml.Decoder) rawSection {
	s := rawSection{
		WidthMM:     defaultPageWidthMM,
		HeightMM:    defaultPageHeightMM,
		Orientation: "portrait",
		Margins: MarginsMM{
			LeftMM:   defaultMarginMM,
			RightMM:  defaultMarginMM,
			TopMM:    defaultMarginMM,
			BottomMM: defaultMarginMM,
		},
	}
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "pgSz":
				if w, ok := parseFloatAttr(t.Attr, "w"); ok {
					s.WidthMM = twipsToMM(w)
				}
				if h, ok := parseFloatAttr(t.Attr, "h"); ok {
					s.HeightMM = twipsToMM(h)
				}
				if o := strings.ToLower(attrVal(t.Attr, "orient")); o == "landscape" {
					s.Orientation = "landscape"
				} else if s.WidthMM > s.HeightMM {
					s.Orientation = "landscape"
				}
				skipElement(dec)
			case "pgMar":
				if v, ok := parseFloatAttr(t.Attr, "left"); ok {
					s.Margins.LeftMM = twipsToMM(v)
				}
				if v, ok := parseFloatAttr(t.Attr, "right"); ok {
					s.Margins.RightMM = twipsToMM(v)
				}
				if v, ok := parseFloatAttr(t.Attr, "top"); ok {
					s.Margins.TopMM = twipsToMM(v)
				}
				if v, ok := parseFloatAttr(t.Attr, "bottom"); ok {
					s.Margins.BottomMM = twipsToMM(v)
				}
				if v, ok := parseFloatAttr(t.Attr, "gutter"); ok && v > 0 {
					s.Margins.GutterMM = twipsToMM(v)
				}
				skipElement(dec)
			case "type":
				s.BreakType = strings.ToLower(strings.TrimSpace(attrVal(t.Attr, "val")))
				skipElement(dec)
			case "titlePg":
				s.DifferentFirstPage = parseOOXMLBoolAttr(t.Attr, "val", true)
				skipElement(dec)
			case "pgNumType":
				if v, ok := parseIntAttr(t.Attr, "start"); ok {
					s.PageNumStart = &v
				}
				skipElement(dec)
			case "headerReference":
				rid := attrVal(t.Attr, "id")
				switch strings.ToLower(attrVal(t.Attr, "type")) {
				case "first":
					s.HeaderFirstRel = rid
				case "default", "":
					s.HeaderDefaultRel = rid
				}
				skipElement(dec)
			case "footerReference":
				rid := attrVal(t.Attr, "id")
				switch strings.ToLower(attrVal(t.Attr, "type")) {
				case "first":
					s.FooterFirstRel = rid
				case "default", "":
					s.FooterDefaultRel = rid
				}
				skipElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return s
}

func (pc *parseCtx) resolveSections(ctx context.Context) error {
	if len(pc.rawSects) == 0 {
		pc.rawSects = []rawSection{{
			WidthMM:     defaultPageWidthMM,
			HeightMM:    defaultPageHeightMM,
			Orientation: "portrait",
			Margins: MarginsMM{
				LeftMM:   defaultMarginMM,
				RightMM:  defaultMarginMM,
				TopMM:    defaultMarginMM,
				BottomMM: defaultMarginMM,
			},
		}}
	}

	pc.doc.Sections = make([]Section, 0, len(pc.rawSects))
	var prevHeaderDefault, prevFooterDefault, prevHeaderFirst, prevFooterFirst *HeaderFooter
	for i, rs := range pc.rawSects {
		margins := rs.Margins
		if margins.GutterMM > 0 {
			if pc.gutterAtTop {
				margins.TopMM += margins.GutterMM
			} else {
				margins.LeftMM += margins.GutterMM
			}
		}
		sec := Section{
			Index:              i,
			WidthMM:            rs.WidthMM,
			HeightMM:           rs.HeightMM,
			Orientation:        rs.Orientation,
			BreakType:          rs.BreakType,
			Margins:            margins,
			DifferentFirstPage: rs.DifferentFirstPage,
			PageNumStart:       rs.PageNumStart,
		}
		var err error
		if rs.HeaderDefaultRel != "" {
			if sec.HeaderDefault, err = pc.parseHeaderFooter(ctx, rs.HeaderDefaultRel, "header", "default"); err != nil {
				return err
			}
		} else if i > 0 {
			// OOXML Link-to-Previous: omitting headerReference inherits from the prior section.
			sec.HeaderDefault = prevHeaderDefault
		}
		if rs.HeaderFirstRel != "" {
			if sec.HeaderFirst, err = pc.parseHeaderFooter(ctx, rs.HeaderFirstRel, "header", "first"); err != nil {
				return err
			}
		} else if i > 0 && rs.DifferentFirstPage {
			sec.HeaderFirst = prevHeaderFirst
		}
		if rs.FooterDefaultRel != "" {
			if sec.FooterDefault, err = pc.parseHeaderFooter(ctx, rs.FooterDefaultRel, "footer", "default"); err != nil {
				return err
			}
		} else if i > 0 {
			sec.FooterDefault = prevFooterDefault
		}
		if rs.FooterFirstRel != "" {
			if sec.FooterFirst, err = pc.parseHeaderFooter(ctx, rs.FooterFirstRel, "footer", "first"); err != nil {
				return err
			}
		} else if i > 0 && rs.DifferentFirstPage {
			sec.FooterFirst = prevFooterFirst
		}
		prevHeaderDefault = sec.HeaderDefault
		prevFooterDefault = sec.FooterDefault
		prevHeaderFirst = sec.HeaderFirst
		prevFooterFirst = sec.FooterFirst
		pc.doc.Sections = append(pc.doc.Sections, sec)
	}
	return nil
}

func (pc *parseCtx) inspectDrawingElement(dec *xml.Decoder, onNestedPara func(*Paragraph)) (hasInline, hasAnchor bool) {
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "Fallback":
				skipElement(dec)
			case "inline":
				hasInline = true
				depth++
			case "anchor":
				hasAnchor = true
				depth++
			case "p":
				if onNestedPara != nil {
					if p, _, err := pc.parseParagraph(dec, false, false, "", onNestedPara); err == nil && p != nil {
						onNestedPara(p)
					}
				} else {
					skipElement(dec)
				}
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return hasInline, hasAnchor
}

func (pc *parseCtx) extractTextBoxParagraphs(dec *xml.Decoder, onNestedPara func(*Paragraph)) {
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "Fallback":
				skipElement(dec)
			case "p":
				if p, _, err := pc.parseParagraph(dec, false, false, "", onNestedPara); err == nil && p != nil {
					onNestedPara(p)
				}
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
}

func (pc *parseCtx) parseHeaderFooter(ctx context.Context, relID, location, hfType string) (*HeaderFooter, error) {
	rel, ok := pc.rels[relID]
	if !ok || rel.External {
		return nil, nil
	}
	partPath := resolveWordRelPath(rel.Target)
	raw, err := pc.arch.readPart(ctx, partPath)
	if err != nil || len(raw) == 0 {
		return nil, err
	}

	hf := &HeaderFooter{
		Location: location,
		Type:     hfType,
	}
	recordPara := func(para *Paragraph) {
		hf.Paragraphs = append(hf.Paragraphs, para)
		if hf.PageNumber == nil {
			if pn := detectPageNumberInParagraph(para, location); pn != nil {
				hf.PageNumber = pn
			}
		}
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "Fallback":
			skipElement(dec)
		case "p":
			para, _, err := pc.parseParagraph(dec, false, false, "", recordPara)
			if err != nil {
				return nil, err
			}
			recordPara(para)
		}
	}
	return hf, nil
}

func detectPageNumberInParagraph(p *Paragraph, location string) *PageNumberInfo {
	hasPageField := false
	style := "arabic"
	for _, f := range p.Fields {
		if f.Kind == "PAGE" {
			hasPageField = true
			low := strings.ToLower(f.Instruction)
			if strings.Contains(low, "roman") {
				style = "roman"
			}
			break
		}
	}
	trimmed := strings.TrimSpace(p.Text)
	if !hasPageField {
		// Also accept a plain numeric page number if a student typed it manually in footer/header.
		if !reOnlyPageNum.MatchString(strings.TrimSuffix(trimmed, ".")) {
			return nil
		}
	}

	vert := "bottom"
	if location == "header" {
		vert = "top"
	}
	horiz := p.Style.Alignment
	if horiz == "" || horiz == "justify" {
		horiz = "left"
	}
	if horiz == "left" && (p.Style.FrameXAlign == "center" || p.Style.FrameXAlign == "right") {
		horiz = p.Style.FrameXAlign
	}
	// Detect Word tab-aligned page numbers (e.g. Footer style with center/right tab stops or <w:ptab>).
	if horiz == "left" && p.HasTab {
		for _, ts := range p.TabStops {
			if ts.PosCM == 0 && (ts.Val == "center" || ts.Val == "right") {
				horiz = ts.Val
				break
			}
		}
		if horiz == "left" {
			leadTabs := 0
			for _, ch := range p.Text {
				if ch == '\t' {
					leadTabs++
				} else if ch != ' ' {
					break
				}
			}
			if leadTabs > 0 {
				var posTabs []TabStop
				for _, ts := range p.TabStops {
					if ts.PosCM > 0 && !strings.EqualFold(ts.Val, "clear") {
						posTabs = append(posTabs, ts)
					}
				}
				if len(posTabs) >= leadTabs {
					sort.Slice(posTabs, func(i, j int) bool { return posTabs[i].PosCM < posTabs[j].PosCM })
					val := strings.ToLower(posTabs[leadTabs-1].Val)
					if val == "center" || val == "right" || val == "left" {
						horiz = val
					}
				} else if leadTabs == 1 {
					horiz = "center"
				} else if leadTabs >= 2 {
					horiz = "right"
				}
			}
		}
	}

	// Pick typography from the run carrying the page field or first non-empty run;
	// fall back to explicit field/paragraph-mark run style (for uncached PAGE fields) and then style default.
	font := p.DefaultRunStyle.FontFamily
	size := p.DefaultRunStyle.FontSizePT
	color := p.DefaultRunStyle.ColorHex
	if p.FieldRunStyle != nil {
		if p.FieldRunStyle.FontFamily != "" {
			font = p.FieldRunStyle.FontFamily
		}
		if p.FieldRunStyle.FontSizePT > 0 {
			size = p.FieldRunStyle.FontSizePT
		}
		if p.FieldRunStyle.ColorHex != "" {
			color = p.FieldRunStyle.ColorHex
		}
	}
	if font == "" {
		font = defaultFont
	}
	if size == 0 {
		size = defaultSizePT
	}
	if color == "" {
		color = defaultColor
	}
	for _, r := range p.Runs {
		if r.IsField || strings.TrimSpace(r.Text) != "" {
			font = r.Style.FontFamily
			size = r.Style.FontSizePT
			color = r.Style.ColorHex
			if r.IsField {
				break
			}
		}
	}

	return &PageNumberInfo{
		Position:       vert + "_" + horiz,
		Style:          style,
		HasTrailingDot: strings.HasSuffix(trimmed, "."),
		FontFamily:     font,
		FontSizePT:     size,
		ColorHex:       color,
		ParagraphText:  trimmed,
	}
}

func parseRels(data []byte) map[string]relEntry {
	out := make(map[string]relEntry)
	if len(data) == 0 {
		return out
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "Relationship" {
			continue
		}
		id := attrVal(se.Attr, "Id")
		if id == "" {
			continue
		}
		out[id] = relEntry{
			ID:       id,
			Type:     attrVal(se.Attr, "Type"),
			Target:   attrVal(se.Attr, "Target"),
			External: strings.EqualFold(attrVal(se.Attr, "TargetMode"), "External"),
		}
	}
	return out
}

func resolveWordRelPath(target string) string {
	target = strings.ReplaceAll(target, "\\", "/")
	if strings.HasPrefix(target, "/") {
		return normalizeZipPath(target)
	}
	return normalizeZipPath(path.Join("word", target))
}

func parseSettings(data []byte) (autoHyphenation bool, gutterAtTop bool) {
	if len(data) == 0 {
		return false, false
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "autoHyphenation":
			autoHyphenation = parseOOXMLBoolAttr(se.Attr, "val", true)
		case "gutterAtTop":
			gutterAtTop = parseOOXMLBoolAttr(se.Attr, "val", true)
		}
	}
	return autoHyphenation, gutterAtTop
}

var reRefTarget = regexp.MustCompile(`(?i)^\s*(?:REF|PAGEREF)\s+"?([\p{L}\p{N}_.\-]+)"?`)
var reHyperlinkLocal = regexp.MustCompile(`(?i)\\l\s+"?([\p{L}\p{N}_.\-]+)"?`)

func buildWordField(instr, result string) WordField {
	trimmed := strings.TrimSpace(instr)
	upper := strings.ToUpper(trimmed)
	wf := WordField{
		Kind:        "OTHER",
		Instruction: trimmed,
		Result:      strings.TrimSpace(result),
	}
	fields := strings.Fields(upper)
	if len(fields) == 0 {
		return wf
	}
	switch fields[0] {
	case "TOC":
		wf.Kind = "TOC"
	case "PAGE":
		wf.Kind = "PAGE"
	case "REF":
		wf.Kind = "REF"
		if m := reRefTarget.FindStringSubmatch(trimmed); len(m) > 1 {
			wf.Target = m[1]
		}
	case "PAGEREF":
		wf.Kind = "PAGEREF"
		if m := reRefTarget.FindStringSubmatch(trimmed); len(m) > 1 {
			wf.Target = m[1]
		}
	case "HYPERLINK":
		wf.Kind = "HYPERLINK"
		if m := reHyperlinkLocal.FindStringSubmatch(trimmed); len(m) > 1 {
			wf.Target = m[1]
		}
	case "SEQ":
		wf.Kind = "SEQ"
	}
	return wf
}

func readElementText(dec *xml.Decoder) string {
	var b strings.Builder
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return b.String()
}

func isTrackableBookmark(name string) bool {
	return name != "" && name != "_GoBack"
}

// isEquationOLEObject consumes a <w:object> element and reports whether it wraps a MathType / MS Equation OLE object.
func isEquationOLEObject(dec *xml.Decoder) bool {
	isEq := false
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "OLEObject" {
				prog := strings.ToLower(strings.TrimSpace(attrVal(t.Attr, "ProgID")))
				if strings.HasPrefix(prog, "equation") || strings.Contains(prog, "mathtype") {
					isEq = true
				}
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return isEq
}

func readMathPara(dec *xml.Decoder) (string, string) {
	var b strings.Builder
	align := "center" // OMML default alignment for m:oMathPara is centerGroup
	depth := 1
	inPr := false
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "oMathParaPr":
				inPr = true
				depth++
			case "jc":
				if inPr {
					switch strings.ToLower(attrVal(t.Attr, "val")) {
					case "left":
						align = "left"
					case "right":
						align = "right"
					case "center", "centergroup":
						align = "center"
					}
				}
				skipElement(dec)
			case "t":
				b.WriteString(readElementText(dec))
			default:
				depth++
			}
		case xml.EndElement:
			if t.Name.Local == "oMathParaPr" {
				inPr = false
			}
			depth--
		}
	}
	return b.String(), align
}

func readMathText(dec *xml.Decoder) string {
	var b strings.Builder
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "t" {
				b.WriteString(readElementText(dec))
			} else {
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return b.String()
}
