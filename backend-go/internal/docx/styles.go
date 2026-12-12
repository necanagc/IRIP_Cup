package docx

import (
	"bytes"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
)

// Unit conversion helpers for OOXML.
const (
	twipsPerInch   = 1440.0
	mmPerInch      = 25.4
	cmPerInch      = 2.54
	twipsPerPT     = 20.0
	autoLineUnit   = 240.0
	defaultFont    = "Calibri"
	defaultSizePT  = 11.0
	defaultColor   = "auto"
	defaultAlign   = "left"
	defaultSpacing = 1.0
)

func twipsToMM(twips float64) float64 { return twips * mmPerInch / twipsPerInch }
func twipsToCM(twips float64) float64 { return twips * cmPerInch / twipsPerInch }
func twipsToPT(twips float64) float64 { return twips / twipsPerPT }

// themeFonts stores resolved major/minor font names from word/theme/theme1.xml.
type themeFonts struct {
	MajorLatin string
	MinorLatin string
	MajorCS    string
	MinorCS    string
}

func parseTheme(data []byte) themeFonts {
	var tf themeFonts
	if len(data) == 0 {
		return tf
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	inMajor := false
	inMinor := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "majorFont":
				inMajor = true
			case "minorFont":
				inMinor = true
			case "latin":
				face := attrVal(t.Attr, "typeface")
				if inMajor && tf.MajorLatin == "" {
					tf.MajorLatin = face
				} else if inMinor && tf.MinorLatin == "" {
					tf.MinorLatin = face
				}
			case "cs":
				face := attrVal(t.Attr, "typeface")
				if inMajor && tf.MajorCS == "" {
					tf.MajorCS = face
				} else if inMinor && tf.MinorCS == "" {
					tf.MinorCS = face
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "majorFont":
				inMajor = false
			case "minorFont":
				inMinor = false
			}
		}
	}
	return tf
}

func (tf themeFonts) resolve(themeAttr string) string {
	switch themeAttr {
	case "majorHAnsi", "majorAscii", "majorEastAsia":
		return tf.MajorLatin
	case "minorHAnsi", "minorAscii", "minorEastAsia":
		return tf.MinorLatin
	case "majorBidi":
		if tf.MajorCS != "" {
			return tf.MajorCS
		}
		return tf.MajorLatin
	case "minorBidi":
		if tf.MinorCS != "" {
			return tf.MinorCS
		}
		return tf.MinorLatin
	default:
		return ""
	}
}

// partialPPr captures explicit (optional) paragraph formatting properties.
type partialPPr struct {
	StyleID         string
	Alignment       *string
	LineVal         *float64
	LineRule        *string
	SpaceBeforePT   *float64
	SpaceAfterPT    *float64
	FirstLineCM     *float64
	HangingCM       *float64
	LeftIndentCM    *float64
	RightIndentCM   *float64
	KeepWithNext    *bool
	PageBreakBefore *bool
	SuppressHyphens *bool
	FrameXAlign     *string
	OutlineLevel    *int
	NumID           *int
	NumILvl         *int
	TabStops        []TabStop
	RPr             *partialRPr // paragraph mark run properties
}

// partialRPr captures explicit (optional) run formatting properties.
type partialRPr struct {
	StyleID    string
	FontFamily *string
	FontSizePT *float64
	ColorHex   *string
	Bold       *bool
	Italic     *bool
	Underline  *bool
	AllCaps    *bool
}

type partialBorders struct {
	Top        *bool
	Bottom     *bool
	Left       *bool
	Right      *bool
	InsideH    *bool
	InsideV    *bool
	DiagonalTL *bool
	DiagonalTR *bool
}

func (pb partialBorders) hasAnyExplicit() bool {
	return pb.Top != nil || pb.Bottom != nil || pb.Left != nil || pb.Right != nil ||
		pb.InsideH != nil || pb.InsideV != nil || pb.DiagonalTL != nil || pb.DiagonalTR != nil
}

func mergePartialBorders(base, override partialBorders) partialBorders {
	out := base
	if override.Top != nil {
		out.Top = override.Top
	}
	if override.Bottom != nil {
		out.Bottom = override.Bottom
	}
	if override.Left != nil {
		out.Left = override.Left
	}
	if override.Right != nil {
		out.Right = override.Right
	}
	if override.InsideH != nil {
		out.InsideH = override.InsideH
	}
	if override.InsideV != nil {
		out.InsideV = override.InsideV
	}
	if override.DiagonalTL != nil {
		out.DiagonalTL = override.DiagonalTL
	}
	if override.DiagonalTR != nil {
		out.DiagonalTR = override.DiagonalTR
	}
	return out
}

func (pb partialBorders) toTableBorders() TableBorders {
	deref := func(p *bool) bool { return p != nil && *p }
	return TableBorders{
		Top:        deref(pb.Top),
		Bottom:     deref(pb.Bottom),
		Left:       deref(pb.Left),
		Right:      deref(pb.Right),
		InsideH:    deref(pb.InsideH),
		InsideV:    deref(pb.InsideV),
		DiagonalTL: deref(pb.DiagonalTL),
		DiagonalTR: deref(pb.DiagonalTR),
	}
}

type rawStyle struct {
	ID         string
	Type       string // "paragraph" | "character" | "table" | "numbering"
	Name       string
	BasedOn    string
	IsDefault  bool
	PPr        partialPPr
	RPr        partialRPr
	TblBorders *partialBorders
}

type styleSheet struct {
	theme          themeFonts
	styles         map[string]*rawStyle
	defaultParaID  string
	defaultCharID  string
	defaultTableID string
	docDefaultPPr  partialPPr
	docDefaultRPr  partialRPr
}

func parseStyles(stylesXML []byte, theme themeFonts) *styleSheet {
	ss := &styleSheet{
		theme:  theme,
		styles: make(map[string]*rawStyle),
	}
	if len(stylesXML) == 0 {
		return ss
	}
	dec := xml.NewDecoder(bytes.NewReader(stylesXML))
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
		case "docDefaults":
			ss.parseDocDefaults(dec)
		case "style":
			st := ss.parseStyleElement(dec, se)
			if st != nil && st.ID != "" {
				ss.styles[st.ID] = st
				if st.IsDefault {
					switch st.Type {
					case "paragraph":
						ss.defaultParaID = st.ID
					case "character":
						ss.defaultCharID = st.ID
					case "table":
						ss.defaultTableID = st.ID
					}
				}
			}
		}
	}
	if ss.defaultParaID == "" {
		if _, ok := ss.styles["Normal"]; ok {
			ss.defaultParaID = "Normal"
		}
	}
	return ss
}

func (ss *styleSheet) parseDocDefaults(dec *xml.Decoder) {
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
				ss.docDefaultPPr = parsePPrElement(dec, ss.theme)
			case "rPr":
				ss.docDefaultRPr = parseRPrElement(dec, ss.theme)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
}

func (ss *styleSheet) parseStyleElement(dec *xml.Decoder, start xml.StartElement) *rawStyle {
	st := &rawStyle{
		ID:        attrVal(start.Attr, "styleId"),
		Type:      attrVal(start.Attr, "type"),
		IsDefault: parseOOXMLBool(attrVal(start.Attr, "default"), false),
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
			case "name":
				st.Name = attrVal(t.Attr, "val")
				skipElement(dec)
			case "basedOn":
				st.BasedOn = attrVal(t.Attr, "val")
				skipElement(dec)
			case "pPr":
				st.PPr = parsePPrElement(dec, ss.theme)
			case "rPr":
				st.RPr = parseRPrElement(dec, ss.theme)
			case "tblBorders":
				b := parsePartialBordersElement(dec)
				st.TblBorders = &b
			case "tblStylePr":
				// Conditional table formatting (firstRow, lastRow, band1Horz, etc.)
				// must NOT overwrite the base table style's PPr/RPr/TblBorders.
				skipElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return st
}

// resolveParagraphStyle resolves paragraph properties through:
// direct pPr -> numbering pPr -> explicit para style chain -> table style chain (if inside a table) ->
// default paragraph style -> docDefaults -> Word defaults.
func (ss *styleSheet) resolveParagraphStyle(direct partialPPr, numPPr *partialPPr, tableStyleID string) (ResolvedParagraphStyle, *int, string) {
	var layers []partialPPr
	layers = append(layers, direct)

	// Numbering level indents sit below direct pPr and above style defaults.
	if numPPr != nil {
		layers = append(layers, *numPPr)
	}

	styleID := direct.StyleID
	if styleID == "" {
		styleID = ss.defaultParaID
	}
	styleName := ""
	visited := make(map[string]bool)
	// Walk explicit paragraph style chain, pausing before defaultParaID when inside a table
	// so the table style can override Normal (e.g. firstLine=0, single spacing) as in MS Word.
	for cur := styleID; cur != "" && !visited[cur]; {
		if tableStyleID != "" && cur == ss.defaultParaID {
			if st, ok := ss.styles[cur]; ok && styleName == "" {
				styleName = st.Name
			}
			break
		}
		visited[cur] = true
		st, ok := ss.styles[cur]
		if !ok {
			break
		}
		if styleName == "" {
			styleName = st.Name
		}
		layers = append(layers, st.PPr)
		cur = st.BasedOn
	}
	if tableStyleID != "" {
		tblVisited := make(map[string]bool)
		for cur := tableStyleID; cur != "" && !tblVisited[cur]; {
			tblVisited[cur] = true
			st, ok := ss.styles[cur]
			if !ok {
				break
			}
			layers = append(layers, st.PPr)
			cur = st.BasedOn
		}
	}
	if ss.defaultParaID != "" && !visited[ss.defaultParaID] {
		for cur := ss.defaultParaID; cur != "" && !visited[cur]; {
			visited[cur] = true
			st, ok := ss.styles[cur]
			if !ok {
				break
			}
			if styleName == "" {
				styleName = st.Name
			}
			layers = append(layers, st.PPr)
			cur = st.BasedOn
		}
	}
	layers = append(layers, ss.docDefaultPPr)

	res := ResolvedParagraphStyle{
		Alignment:       defaultAlign,
		LineSpacing:     defaultSpacing,
		LineSpacingRule: "auto",
	}

	var (
		alignSet, lineSet, beforeSet, afterSet bool
		firstSet, hangSet, leftSet, rightSet   bool
		keepSet, breakSet, hyphenSet           bool
		frameAlignSet                          bool
		outlineLevel                           *int
		lineVal                                float64
		lineRule                               = "auto"
	)

	for _, l := range layers {
		if !alignSet && l.Alignment != nil {
			res.Alignment = *l.Alignment
			alignSet = true
		}
		if !lineSet && l.LineVal != nil {
			lineVal = *l.LineVal
			if l.LineRule != nil && *l.LineRule != "" {
				lineRule = *l.LineRule
			}
			lineSet = true
		}
		if !beforeSet && l.SpaceBeforePT != nil {
			res.SpaceBeforePT = *l.SpaceBeforePT
			beforeSet = true
		}
		if !afterSet && l.SpaceAfterPT != nil {
			res.SpaceAfterPT = *l.SpaceAfterPT
			afterSet = true
		}
		if !firstSet && !hangSet {
			if l.FirstLineCM != nil {
				res.FirstLineIndentCM = *l.FirstLineCM
				firstSet = true
			}
			if l.HangingCM != nil {
				res.HangingIndentCM = *l.HangingCM
				hangSet = true
			}
		}
		if !leftSet && l.LeftIndentCM != nil {
			res.LeftIndentCM = *l.LeftIndentCM
			leftSet = true
		}
		if !rightSet && l.RightIndentCM != nil {
			res.RightIndentCM = *l.RightIndentCM
			rightSet = true
		}
		if !keepSet && l.KeepWithNext != nil {
			res.KeepWithNext = *l.KeepWithNext
			keepSet = true
		}
		if !breakSet && l.PageBreakBefore != nil {
			res.PageBreakBefore = *l.PageBreakBefore
			breakSet = true
		}
		if !hyphenSet && l.SuppressHyphens != nil {
			res.SuppressHyphens = *l.SuppressHyphens
			hyphenSet = true
		}
		if !frameAlignSet && l.FrameXAlign != nil {
			res.FrameXAlign = *l.FrameXAlign
			frameAlignSet = true
		}
		if outlineLevel == nil && l.OutlineLevel != nil {
			v := *l.OutlineLevel
			outlineLevel = &v
		}
	}

	// Merge tab stops from base to most-specific layer, respecting w:val="clear".
	var resolvedTabs []TabStop
	for i := len(layers) - 1; i >= 0; i-- {
		for _, ts := range layers[i].TabStops {
			if strings.EqualFold(ts.Val, "clear") {
				filtered := resolvedTabs[:0]
				for _, prev := range resolvedTabs {
					if absDiff(prev.PosCM, ts.PosCM) > 0.05 {
						filtered = append(filtered, prev)
					}
				}
				resolvedTabs = filtered
				continue
			}
			resolvedTabs = append(resolvedTabs, ts)
		}
	}
	res.TabStops = resolvedTabs

	if lineSet {
		res.LineSpacingRule = lineRule
		switch lineRule {
		case "auto", "":
			res.LineSpacing = lineVal / autoLineUnit
		case "exact", "atLeast":
			// In OOXML, exact/atLeast line height is specified in twips (1/20 pt).
			// Store points here; parseParagraph refines the multiplier using the actual paragraph font size.
			res.LineSpacingPT = twipsToPT(lineVal)
			res.LineSpacing = lineVal / autoLineUnit
		}
	}

	return res, outlineLevel, styleName
}

// resolveRunStyle resolves run properties through the OOXML run cascade:
// direct rPr -> character style chain -> paragraph style chain -> table style chain -> default para style -> docDefaults -> Word defaults.
// Note: per ECMA-376 §17.3.1.29, w:pPr/w:rPr applies only to the paragraph mark glyph (¶), not to text runs.
func (ss *styleSheet) resolveRunStyle(direct partialRPr, paraStyleID, tableStyleID string) ResolvedRunStyle {
	var layers []partialRPr
	layers = append(layers, direct)

	// Character style chain
	if direct.StyleID != "" {
		visited := make(map[string]bool)
		for cur := direct.StyleID; cur != "" && !visited[cur]; {
			visited[cur] = true
			st, ok := ss.styles[cur]
			if !ok {
				break
			}
			layers = append(layers, st.RPr)
			cur = st.BasedOn
		}
	}

	// Paragraph style chain (pausing before defaultParaID inside tables so table style wins over Normal)
	pID := paraStyleID
	if pID == "" {
		pID = ss.defaultParaID
	}
	visited := make(map[string]bool)
	for cur := pID; cur != "" && !visited[cur]; {
		if tableStyleID != "" && cur == ss.defaultParaID {
			break
		}
		visited[cur] = true
		st, ok := ss.styles[cur]
		if !ok {
			break
		}
		layers = append(layers, st.RPr)
		cur = st.BasedOn
	}

	if tableStyleID != "" {
		tblVisited := make(map[string]bool)
		for cur := tableStyleID; cur != "" && !tblVisited[cur]; {
			tblVisited[cur] = true
			st, ok := ss.styles[cur]
			if !ok {
				break
			}
			layers = append(layers, st.RPr)
			cur = st.BasedOn
		}
	}

	if ss.defaultParaID != "" && !visited[ss.defaultParaID] {
		for cur := ss.defaultParaID; cur != "" && !visited[cur]; {
			visited[cur] = true
			st, ok := ss.styles[cur]
			if !ok {
				break
			}
			layers = append(layers, st.RPr)
			cur = st.BasedOn
		}
	}
	layers = append(layers, ss.docDefaultRPr)

	res := ResolvedRunStyle{
		FontFamily: defaultFont,
		FontSizePT: defaultSizePT,
		ColorHex:   defaultColor,
	}

	var fontSet, sizeSet, colorSet, boldSet, italicSet, underlineSet, capsSet bool
	for _, l := range layers {
		if !fontSet && l.FontFamily != nil && *l.FontFamily != "" {
			res.FontFamily = *l.FontFamily
			fontSet = true
		}
		if !sizeSet && l.FontSizePT != nil {
			res.FontSizePT = *l.FontSizePT
			sizeSet = true
		}
		if !colorSet && l.ColorHex != nil && *l.ColorHex != "" {
			res.ColorHex = strings.ToLower(*l.ColorHex)
			colorSet = true
		}
		if !boldSet && l.Bold != nil {
			res.Bold = *l.Bold
			boldSet = true
		}
		if !italicSet && l.Italic != nil {
			res.Italic = *l.Italic
			italicSet = true
		}
		if !underlineSet && l.Underline != nil {
			res.Underline = *l.Underline
			underlineSet = true
		}
		if !capsSet && l.AllCaps != nil {
			res.AllCaps = *l.AllCaps
			capsSet = true
		}
	}

	return res
}

func (ss *styleSheet) resolveTableBorders(styleID string) partialBorders {
	var chain []partialBorders
	visited := make(map[string]bool)
	for cur := styleID; cur != "" && !visited[cur]; {
		visited[cur] = true
		st, ok := ss.styles[cur]
		if !ok {
			break
		}
		if st.TblBorders != nil {
			chain = append(chain, *st.TblBorders)
		}
		cur = st.BasedOn
	}
	var merged partialBorders
	for i := len(chain) - 1; i >= 0; i-- {
		merged = mergePartialBorders(merged, chain[i])
	}
	return merged
}

func absDiff(a, b float64) float64 {
	if a > b {
		return a - b
	}
	return b - a
}

func (ss *styleSheet) resolveStyleNumPr(styleID string) (numID int, ilvl int, ok bool) {
	visited := make(map[string]bool)
	for cur := styleID; cur != "" && !visited[cur]; {
		visited[cur] = true
		st, exists := ss.styles[cur]
		if !exists {
			break
		}
		if st.PPr.NumID != nil {
			lvl := 0
			if st.PPr.NumILvl != nil {
				lvl = *st.PPr.NumILvl
			}
			return *st.PPr.NumID, lvl, true
		}
		cur = st.BasedOn
	}
	return 0, 0, false
}

// --- XML element parsers for pPr, rPr, borders ---

func parsePPrElement(dec *xml.Decoder, theme themeFonts) partialPPr {
	var p partialPPr
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return p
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
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return p
}

func parseNumPrElement(dec *xml.Decoder) (*int, *int) {
	var numID, ilvl *int
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "numId":
				if v, ok := parseIntAttr(t.Attr, "val"); ok {
					numID = &v
				}
				skipElement(dec)
			case "ilvl":
				if v, ok := parseIntAttr(t.Attr, "val"); ok {
					ilvl = &v
				}
				skipElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return numID, ilvl
}

func parseTabsElement(dec *xml.Decoder) []TabStop {
	var tabs []TabStop
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "tab" {
				pos, _ := parseFloatAttr(t.Attr, "pos")
				tabs = append(tabs, TabStop{
					Val:    attrVal(t.Attr, "val"),
					Leader: attrVal(t.Attr, "leader"),
					PosCM:  twipsToCM(pos),
				})
				skipElement(dec)
			} else {
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return tabs
}

func parseRPrElement(dec *xml.Decoder, theme themeFonts) partialRPr {
	var r partialRPr
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return r
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "rStyle":
				r.StyleID = attrVal(t.Attr, "val")
				skipElement(dec)
			case "rFonts":
				font := extractFontName(t.Attr, theme)
				if font != "" {
					r.FontFamily = &font
				}
				skipElement(dec)
			case "sz":
				if v, ok := parseFloatAttr(t.Attr, "val"); ok {
					pt := v / 2.0
					r.FontSizePT = &pt
				}
				skipElement(dec)
			case "color":
				if c := attrVal(t.Attr, "val"); c != "" {
					lc := strings.ToLower(c)
					r.ColorHex = &lc
				}
				skipElement(dec)
			case "b":
				b := parseOOXMLBoolAttr(t.Attr, "val", true)
				r.Bold = &b
				skipElement(dec)
			case "i":
				b := parseOOXMLBoolAttr(t.Attr, "val", true)
				r.Italic = &b
				skipElement(dec)
			case "u":
				val := strings.ToLower(attrVal(t.Attr, "val"))
				u := val != "" && val != "none"
				r.Underline = &u
				skipElement(dec)
			case "caps":
				b := parseOOXMLBoolAttr(t.Attr, "val", true)
				r.AllCaps = &b
				skipElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return r
}

func extractFontName(attrs []xml.Attr, theme themeFonts) string {
	// Per ECMA-376 §17.3.2.26, w:rFonts defines independent slots for ASCII, High ANSI (Cyrillic/Latin),
	// East Asian (CJK), and Complex Script (RTL/Indic). Only hAnsi/ascii apply to Cyrillic/Latin text;
	// eastAsia/cs (e.g. MS Gothic / MS Mincho on TOC runs) must NOT overwrite inherited hAnsi/ascii fonts.
	for _, key := range []string{"hAnsi", "ascii"} {
		if v := strings.TrimSpace(attrVal(attrs, key)); v != "" {
			return v
		}
	}
	for _, key := range []string{"hAnsiTheme", "asciiTheme"} {
		if v := strings.TrimSpace(attrVal(attrs, key)); v != "" {
			if resolved := theme.resolve(v); resolved != "" {
				return resolved
			}
		}
	}
	return ""
}

func parsePartialBordersElement(dec *xml.Decoder) partialBorders {
	var b partialBorders
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			visible := isBorderVisible(t.Attr)
			v := visible
			switch t.Name.Local {
			case "top":
				b.Top = &v
			case "bottom":
				b.Bottom = &v
			case "left", "start":
				b.Left = &v
			case "right", "end":
				b.Right = &v
			case "insideH":
				b.InsideH = &v
			case "insideV":
				b.InsideV = &v
			case "tl2br":
				b.DiagonalTL = &v
			case "tr2bl":
				b.DiagonalTR = &v
			}
			skipElement(dec)
		case xml.EndElement:
			depth--
		}
	}
	return b
}

func parseBordersElement(dec *xml.Decoder) TableBorders {
	return parsePartialBordersElement(dec).toTableBorders()
}

func isBorderVisible(attrs []xml.Attr) bool {
	val := strings.ToLower(attrVal(attrs, "val"))
	return val != "" && val != "none" && val != "nil"
}

func normalizeAlignment(val string) string {
	switch strings.ToLower(val) {
	case "left", "start":
		return "left"
	case "center":
		return "center"
	case "right", "end":
		return "right"
	case "both", "distribute", "justify":
		return "justify"
	default:
		return ""
	}
}

func attrVal(attrs []xml.Attr, local string) string {
	for _, a := range attrs {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func hasAttr(attrs []xml.Attr, local string) bool {
	for _, a := range attrs {
		if a.Name.Local == local {
			return true
		}
	}
	return false
}

func parseFloatAttr(attrs []xml.Attr, local string) (float64, bool) {
	v := strings.TrimSpace(attrVal(attrs, local))
	if v == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

func parseIntAttr(attrs []xml.Attr, local string) (int, bool) {
	v := strings.TrimSpace(attrVal(attrs, local))
	if v == "" {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, false
	}
	return n, true
}

func parseOOXMLBool(val string, defaultVal bool) bool {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "":
		return defaultVal
	case "1", "true", "on":
		return true
	case "0", "false", "off":
		return false
	default:
		return defaultVal
	}
}

func parseOOXMLBoolAttr(attrs []xml.Attr, local string, defaultWhenMissing bool) bool {
	if !hasAttr(attrs, local) {
		return defaultWhenMissing
	}
	return parseOOXMLBool(attrVal(attrs, local), defaultWhenMissing)
}

// skipElement consumes tokens until the matching EndElement of the just-read StartElement.
func skipElement(dec *xml.Decoder) {
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				return
			}
			return
		}
		switch tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
	}
}
