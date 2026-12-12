package docx

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
)

type numberingLevel struct {
	Level     int
	Start     int
	NumFmt    string
	LevelText string
	PPr       partialPPr
	RPr       partialRPr
}

type abstractNumDef struct {
	ID           int
	NumStyleLink string
	Levels       map[int]*numberingLevel
}

type numInstance struct {
	ID            int
	AbstractNumID int
	Overrides     map[int]*numberingLevel
}

type numberingDefs struct {
	abstracts map[int]*abstractNumDef
	nums      map[int]*numInstance
	counters  map[numCounterKey]int
	styles    *styleSheet
}

type numCounterKey struct {
	numID int
	level int
}

func parseNumbering(data []byte, theme themeFonts, styles *styleSheet) *numberingDefs {
	nd := &numberingDefs{
		abstracts: make(map[int]*abstractNumDef),
		nums:      make(map[int]*numInstance),
		counters:  make(map[numCounterKey]int),
		styles:    styles,
	}
	if len(data) == 0 {
		return nd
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
		case "abstractNum":
			if id, ok := parseIntAttr(se.Attr, "abstractNumId"); ok {
				nd.abstracts[id] = parseAbstractNum(dec, id, theme)
			} else {
				skipElement(dec)
			}
		case "num":
			if id, ok := parseIntAttr(se.Attr, "numId"); ok {
				nd.nums[id] = parseNumInstance(dec, id, theme)
			} else {
				skipElement(dec)
			}
		}
	}
	return nd
}

func parseAbstractNum(dec *xml.Decoder, id int, theme themeFonts) *abstractNumDef {
	def := &abstractNumDef{
		ID:     id,
		Levels: make(map[int]*numberingLevel),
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
			case "lvl":
				if ilvl, ok := parseIntAttr(t.Attr, "ilvl"); ok {
					def.Levels[ilvl] = parseNumLevel(dec, ilvl, theme)
				} else {
					skipElement(dec)
				}
			case "numStyleLink":
				def.NumStyleLink = attrVal(t.Attr, "val")
				skipElement(dec)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return def
}

func parseNumInstance(dec *xml.Decoder, id int, theme themeFonts) *numInstance {
	inst := &numInstance{
		ID:        id,
		Overrides: make(map[int]*numberingLevel),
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
			case "abstractNumId":
				if v, ok := parseIntAttr(t.Attr, "val"); ok {
					inst.AbstractNumID = v
				}
				skipElement(dec)
			case "lvlOverride":
				ilvl, _ := parseIntAttr(t.Attr, "ilvl")
				ov := parseLvlOverride(dec, ilvl, theme)
				if ov != nil {
					inst.Overrides[ilvl] = ov
				}
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return inst
}

func parseLvlOverride(dec *xml.Decoder, ilvl int, theme themeFonts) *numberingLevel {
	var ov *numberingLevel
	var startOverride *int
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "startOverride":
				if v, ok := parseIntAttr(t.Attr, "val"); ok {
					startOverride = &v
				}
				skipElement(dec)
			case "lvl":
				ov = parseNumLevel(dec, ilvl, theme)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	if ov == nil && startOverride != nil {
		ov = &numberingLevel{Level: ilvl, Start: *startOverride}
	} else if ov != nil && startOverride != nil {
		ov.Start = *startOverride
	}
	return ov
}

func parseNumLevel(dec *xml.Decoder, ilvl int, theme themeFonts) *numberingLevel {
	lvl := &numberingLevel{
		Level: ilvl,
		Start: 1,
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
			case "start":
				if v, ok := parseIntAttr(t.Attr, "val"); ok {
					lvl.Start = v
				}
				skipElement(dec)
			case "numFmt":
				lvl.NumFmt = attrVal(t.Attr, "val")
				skipElement(dec)
			case "lvlText":
				lvl.LevelText = attrVal(t.Attr, "val")
				skipElement(dec)
			case "pPr":
				lvl.PPr = parsePPrElement(dec, theme)
			case "rPr":
				lvl.RPr = parseRPrElement(dec, theme)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	return lvl
}

func (nd *numberingDefs) levelDef(numID, ilvl int) *numberingLevel {
	return nd.levelDefVisited(numID, ilvl, nil)
}

func (nd *numberingDefs) levelDefVisited(numID, ilvl int, visited map[int]bool) *numberingLevel {
	if nd == nil || numID == 0 {
		return nil
	}
	if visited[numID] {
		return nil
	}
	inst, ok := nd.nums[numID]
	if !ok {
		return nil
	}
	var base *numberingLevel
	if abs, ok := nd.abstracts[inst.AbstractNumID]; ok {
		base = abs.Levels[ilvl]
		if base == nil && abs.NumStyleLink != "" && nd.styles != nil {
			if linkedNumID, _, ok := nd.styles.resolveStyleNumPr(abs.NumStyleLink); ok && linkedNumID != 0 {
				if visited == nil {
					visited = make(map[int]bool)
				}
				visited[numID] = true
				base = nd.levelDefVisited(linkedNumID, ilvl, visited)
			}
		}
	}
	ov, hasOv := inst.Overrides[ilvl]
	if !hasOv {
		return base
	}
	if base == nil {
		return ov
	}
	merged := *base
	if ov.Start > 0 {
		merged.Start = ov.Start
	}
	if ov.NumFmt != "" {
		merged.NumFmt = ov.NumFmt
	}
	if ov.LevelText != "" {
		merged.LevelText = ov.LevelText
	}
	if ov.PPr.LeftIndentCM != nil {
		merged.PPr.LeftIndentCM = ov.PPr.LeftIndentCM
	}
	if ov.PPr.HangingCM != nil {
		merged.PPr.HangingCM = ov.PPr.HangingCM
	}
	if ov.PPr.FirstLineCM != nil {
		merged.PPr.FirstLineCM = ov.PPr.FirstLineCM
	}
	return &merged
}

func (nd *numberingDefs) resolve(numID, ilvl int, resolvedStyle ResolvedParagraphStyle) (*ListInfo, *partialPPr) {
	lvl := nd.levelDef(numID, ilvl)
	if lvl == nil {
		if numID == 0 {
			return nil, nil
		}
		return &ListInfo{
			NumID:          numID,
			Level:          ilvl,
			LeftIndentCM:   resolvedStyle.LeftIndentCM,
			HangingCM:      resolvedStyle.HangingIndentCM,
			VisualIndentCM: resolvedStyle.LeftIndentCM - resolvedStyle.HangingIndentCM + resolvedStyle.FirstLineIndentCM,
		}, nil
	}
	if lvl.NumFmt == "none" && strings.TrimSpace(lvl.LevelText) == "" {
		return nil, &lvl.PPr
	}

	key := numCounterKey{numID: numID, level: ilvl}
	count := nd.counters[key]
	if count == 0 {
		count = lvl.Start
		if count <= 0 {
			count = 1
		}
	} else {
		count++
	}
	nd.counters[key] = count
	// Reset deeper levels when a higher level advances.
	for k := range nd.counters {
		if k.numID == numID && k.level > ilvl {
			delete(nd.counters, k)
		}
	}

	isOrdered := lvl.NumFmt != "" && lvl.NumFmt != "bullet" && lvl.NumFmt != "none"
	marker := nd.renderMarker(numID, ilvl, lvl.NumFmt, lvl.LevelText, count)

	left := resolvedStyle.LeftIndentCM
	hanging := resolvedStyle.HangingIndentCM
	firstLine := resolvedStyle.FirstLineIndentCM
	visual := left - hanging + firstLine

	return &ListInfo{
		NumID:          numID,
		Level:          ilvl,
		NumFmt:         lvl.NumFmt,
		LevelText:      lvl.LevelText,
		MarkerText:     marker,
		IsOrdered:      isOrdered,
		LeftIndentCM:   left,
		HangingCM:      hanging,
		VisualIndentCM: visual,
	}, &lvl.PPr
}

var russianLowerLetters = []rune("абвгдежзиклмнопрстуфхцчшщэюя")
var russianUpperLetters = []rune("АБВГДЕЖЗИКЛМНОПРСТУФХЦЧШЩЭЮЯ")

func (nd *numberingDefs) renderMarker(numID, ilvl int, numFmt, lvlText string, num int) string {
	if numFmt == "bullet" {
		return strings.TrimSpace(lvlText)
	}
	if lvlText == "" {
		return formatNumber(numFmt, num)
	}
	out := lvlText
	replaced := false
	for l := 0; l <= ilvl; l++ {
		ph := fmt.Sprintf("%%%d", l+1)
		if !strings.Contains(out, ph) {
			continue
		}
		var val int
		var lf string
		if l == ilvl {
			val = num
			lf = numFmt
		} else {
			val = nd.counters[numCounterKey{numID: numID, level: l}]
			if parentLvl := nd.levelDef(numID, l); parentLvl != nil {
				if val == 0 {
					val = parentLvl.Start
				}
				lf = parentLvl.NumFmt
			}
			if val <= 0 {
				val = 1
			}
			if lf == "" {
				lf = "decimal"
			}
		}
		out = strings.ReplaceAll(out, ph, formatNumber(lf, val))
		replaced = true
	}
	if !replaced && strings.Contains(out, "%1") {
		out = strings.ReplaceAll(out, "%1", formatNumber(numFmt, num))
	}
	return strings.TrimSpace(out)
}

func formatNumber(numFmt string, num int) string {
	if num < 1 {
		num = 1
	}
	switch numFmt {
	case "decimal", "decimalZero":
		return fmt.Sprintf("%d", num)
	case "russianLower":
		return string(russianLowerLetters[(num-1)%len(russianLowerLetters)])
	case "russianUpper":
		return string(russianUpperLetters[(num-1)%len(russianUpperLetters)])
	case "lowerLetter":
		return string(rune('a' + (num-1)%26))
	case "upperLetter":
		return string(rune('A' + (num-1)%26))
	case "lowerRoman":
		return strings.ToLower(toRoman(num))
	case "upperRoman":
		return toRoman(num)
	default:
		return fmt.Sprintf("%d", num)
	}
}

func toRoman(n int) string {
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	var b strings.Builder
	for i, v := range vals {
		for n >= v {
			b.WriteString(syms[i])
			n -= v
		}
	}
	return b.String()
}
