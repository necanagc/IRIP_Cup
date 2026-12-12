package docx

import (
	"archive/zip"
	"backend-go/internal/domain"
	"bytes"
	"context"
	"errors"
	"math"
	"strings"
	"testing"
)

func buildTestDocx(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if _, ok := parts["[Content_Types].xml"]; !ok {
		parts["[Content_Types].xml"] = `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`
	}
	for name, body := range parts {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestParser_InvalidInputsAndLimits(t *testing.T) {
	limits := domain.UploadLimits{
		MaxFileBytes: 1 << 20,
		MaxXMLBytes:  2048,
		MaxZipFiles:  5,
	}
	p := NewParser(limits)
	e := NewExtractor(limits)
	ctx := context.Background()

	t.Run("not a zip", func(t *testing.T) {
		if _, err := p.Parse(ctx, []byte("plain text")); !errors.Is(err, domain.ErrInvalidDocx) {
			t.Fatalf("got %v, want ErrInvalidDocx", err)
		}
		if _, err := e.ExtractText(ctx, []byte("plain text")); !errors.Is(err, domain.ErrInvalidDocx) {
			t.Fatalf("got %v, want ErrInvalidDocx", err)
		}
	})

	t.Run("missing document.xml", func(t *testing.T) {
		data := buildTestDocx(t, map[string]string{"word/styles.xml": `<w:styles/>`})
		if _, err := p.Parse(ctx, data); !errors.Is(err, domain.ErrInvalidDocx) {
			t.Fatalf("got %v, want ErrInvalidDocx", err)
		}
	})

	t.Run("malformed XML", func(t *testing.T) {
		data := buildTestDocx(t, map[string]string{
			"word/document.xml": `<w:document><w:body><w:p><w:r></w:p></w:body></w:document>`,
		})
		if _, err := p.Parse(ctx, data); !errors.Is(err, domain.ErrInvalidDocx) {
			t.Fatalf("got %v, want ErrInvalidDocx", err)
		}
	})

	t.Run("xml budget exceeded", func(t *testing.T) {
		big := `<w:document><w:body><w:p><w:r><w:t>` + strings.Repeat("a", 3000) + `</w:t></w:r></w:p></w:body></w:document>`
		data := buildTestDocx(t, map[string]string{"word/document.xml": big})
		if _, err := p.Parse(ctx, data); !errors.Is(err, domain.ErrInvalidDocx) {
			t.Fatalf("got %v, want ErrInvalidDocx", err)
		}
		if _, err := e.ExtractText(ctx, data); !errors.Is(err, domain.ErrInvalidDocx) {
			t.Fatalf("got %v, want ErrInvalidDocx", err)
		}
	})
}

func TestParser_StyleCascadeThemeAndNumbering(t *testing.T) {
	data := buildTestDocx(t, map[string]string{
		"word/theme/theme1.xml": `<?xml version="1.0"?>
<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <a:themeElements>
    <a:fontScheme>
      <a:majorFont><a:latin typeface="Cambria"/></a:majorFont>
      <a:minorFont><a:latin typeface="Times New Roman"/></a:minorFont>
    </a:fontScheme>
  </a:themeElements>
</a:theme>`,
		"word/styles.xml": `<?xml version="1.0"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults>
    <w:rPrDefault><w:rPr>
      <w:rFonts w:asciiTheme="minorHAnsi" w:hAnsiTheme="minorHAnsi"/>
      <w:sz w:val="28"/>
      <w:color w:val="000000"/>
    </w:rPr></w:rPrDefault>
    <w:pPrDefault><w:pPr>
      <w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/>
      <w:jc w:val="both"/>
    </w:pPr></w:pPrDefault>
  </w:docDefaults>
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal">
    <w:name w:val="Normal"/>
    <w:pPr><w:ind w:firstLine="709"/></w:pPr>
  </w:style>
  <w:style w:type="paragraph" w:styleId="Heading1">
    <w:name w:val="heading 1"/>
    <w:basedOn w:val="Normal"/>
    <w:pPr><w:outlineLvl w:val="0"/><w:keepNext/></w:pPr>
    <w:rPr><w:b/></w:rPr>
  </w:style>
</w:styles>`,
		"word/numbering.xml": `<?xml version="1.0"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="1">
    <w:lvl w:ilvl="0">
      <w:start w:val="1"/>
      <w:numFmt w:val="bullet"/>
      <w:lvlText w:val="–"/>
      <w:pPr><w:ind w:left="1063" w:hanging="354"/></w:pPr>
    </w:lvl>
  </w:abstractNum>
  <w:num w:numId="10"><w:abstractNumId w:val="1"/></w:num>
</w:numbering>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdFooter1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>
</Relationships>`,
		"word/footer1.xml": `<?xml version="1.0"?>
<w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:p>
    <w:pPr><w:jc w:val="center"/></w:pPr>
    <w:fldSimple w:instr=" PAGE "><w:r><w:t>2</w:t></w:r></w:fldSimple>
  </w:p>
</w:ftr>`,
		"word/document.xml": `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <w:body>
    <w:p>
      <w:pPr><w:pStyle w:val="Heading1"/></w:pPr>
      <w:bookmarkStart w:id="0" w:name="sec1"/>
      <w:r><w:t>1 Раздел</w:t></w:r>
      <w:r><w:rPr><w:b w:val="0"/></w:rPr><w:t> без жирного</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="10"/></w:numPr></w:pPr>
      <w:r><w:t>Элемент списка;</w:t></w:r>
      <w:del><w:r><w:delText>удалённый текст</w:delText></w:r></w:del>
    </w:p>
    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:titlePg/>
      <w:footerReference w:type="default" r:id="rIdFooter1"/>
    </w:sectPr>
  </w:body>
</w:document>`,
	})

	p := NewParser(domain.UploadLimits{})
	doc, err := p.Parse(context.Background(), data)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(doc.Paragraphs) != 2 {
		t.Fatalf("paragraphs = %d, want 2", len(doc.Paragraphs))
	}

	h := doc.Paragraphs[0]
	if h.OutlineLevel == nil || *h.OutlineLevel != 0 {
		t.Fatalf("outline level = %v, want 0", h.OutlineLevel)
	}
	if !h.Style.KeepWithNext {
		t.Fatal("expected KeepWithNext from Heading1")
	}
	if len(h.Runs) != 2 || !h.Runs[0].Style.Bold || h.Runs[1].Style.Bold {
		t.Fatalf("unexpected bold cascade: %+v", h.Runs)
	}
	if h.Runs[0].Style.FontFamily != "Times New Roman" {
		t.Fatalf("theme font = %q, want Times New Roman", h.Runs[0].Style.FontFamily)
	}
	if math.Abs(h.Runs[0].Style.FontSizePT-14.0) > 0.01 {
		t.Fatalf("font size = %v, want 14", h.Runs[0].Style.FontSizePT)
	}
	if math.Abs(h.Style.FirstLineIndentCM-1.25) > 0.02 {
		t.Fatalf("first line indent = %v cm, want ~1.25", h.Style.FirstLineIndentCM)
	}
	if _, ok := doc.Bookmarks["sec1"]; !ok {
		t.Fatal("expected bookmark sec1")
	}

	item := doc.Paragraphs[1]
	if strings.Contains(item.Text, "удалённый") {
		t.Fatalf("deleted text leaked into paragraph: %q", item.Text)
	}
	if item.List == nil || item.List.MarkerText != "–" {
		t.Fatalf("unexpected list info: %+v", item.List)
	}
	if math.Abs(item.List.VisualIndentCM-1.25) > 0.05 {
		t.Fatalf("list visual indent = %.3f cm, want ~1.25", item.List.VisualIndentCM)
	}

	if len(doc.Sections) != 1 {
		t.Fatalf("sections = %d, want 1", len(doc.Sections))
	}
	sec := doc.Sections[0]
	if math.Abs(sec.Margins.LeftMM-30.0) > 0.2 || math.Abs(sec.Margins.RightMM-15.0) > 0.2 {
		t.Fatalf("margins = %+v, want left~30 right~15", sec.Margins)
	}
	if !sec.DifferentFirstPage {
		t.Fatal("expected DifferentFirstPage = true")
	}
	if sec.FooterDefault == nil || sec.FooterDefault.PageNumber == nil {
		t.Fatal("expected footer page number")
	}
	if sec.FooterDefault.PageNumber.Position != "bottom_center" {
		t.Fatalf("page num position = %q, want bottom_center", sec.FooterDefault.PageNumber.Position)
	}
}

func TestExtractor_PlainTextAndNFC(t *testing.T) {
	// NFD decomposed "й" (и + combining breve) should normalize to NFC "й".
	decomposed := "Исследовани\u0438\u0306   текст\r\n"
	data := buildTestDocx(t, map[string]string{
		"word/document.xml": `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:r><w:t>` + decomposed + `</w:t></w:r></w:p>
    <w:p><w:r><w:t>   </w:t></w:r></w:p>
    <w:p><w:r><w:t>12</w:t></w:r></w:p>
    <w:p><w:r><w:t>Второй абзац</w:t></w:r><w:del><w:r><w:t>скрыто</w:t></w:r></w:del></w:p>
    <w:tbl><w:tr><w:tc><w:p><w:r><w:t>Ячейка 1</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Ячейка 2</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
  </w:body>
</w:document>`,
	})

	ext := NewExtractor(domain.UploadLimits{})
	got, err := ext.ExtractText(context.Background(), data)
	if err != nil {
		t.Fatalf("ExtractText failed: %v", err)
	}
	want := "Исследований текст\n\nВторой абзац\n\nЯчейка 1 | Ячейка 2"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	// Verify full Parser.Parse().PlainText() produces identical output.
	doc, err := NewParser(domain.UploadLimits{}).Parse(context.Background(), data)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if doc.PlainText() != want {
		t.Fatalf("Document.PlainText() = %q, want %q", doc.PlainText(), want)
	}
}

func TestParser_AuditFixes_StylesTabsTablesFooterMathAndExtractor(t *testing.T) {
	data := buildTestDocx(t, map[string]string{
		"word/styles.xml": `<?xml version="1.0"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults>
    <w:rPrDefault><w:rPr>
      <w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/>
      <w:sz w:val="28"/>
      <w:color w:val="000000"/>
    </w:rPr></w:rPrDefault>
    <w:pPrDefault><w:pPr>
      <w:spacing w:before="0" w:after="0" w:line="360" w:lineRule="auto"/>
      <w:jc w:val="both"/>
    </w:pPr></w:pPrDefault>
  </w:docDefaults>
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal">
    <w:name w:val="Normal"/>
    <w:pPr><w:ind w:firstLine="709"/></w:pPr>
  </w:style>
  <w:style w:type="paragraph" w:styleId="TOC1">
    <w:name w:val="toc 1"/>
    <w:basedOn w:val="Normal"/>
    <w:pPr><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="9350"/></w:tabs></w:pPr>
  </w:style>
  <w:style w:type="table" w:styleId="TableGrid">
    <w:name w:val="Table Grid"/>
    <w:pPr><w:ind w:firstLine="0"/><w:spacing w:line="240" w:lineRule="auto"/></w:pPr>
    <w:rPr><w:sz w:val="24"/></w:rPr>
    <w:tblPr>
      <w:tblBorders>
        <w:top w:val="single"/><w:bottom w:val="single"/>
        <w:left w:val="single"/><w:right w:val="single"/>
        <w:insideH w:val="single"/><w:insideV w:val="single"/>
      </w:tblBorders>
    </w:tblPr>
    <w:tblStylePr w:type="firstRow">
      <w:rPr><w:color w:val="ff0000"/><w:sz w:val="18"/></w:rPr>
      <w:tblBorders><w:top w:val="none"/><w:bottom w:val="none"/></w:tblBorders>
    </w:tblStylePr>
  </w:style>
</w:styles>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdFtr1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>
</Relationships>`,
		// Footer with page number inside a text box (w:drawing/w:txbxContent), centered via tab, and uncached PAGE field.
		"word/footer1.xml": `<?xml version="1.0"?>
<w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:p>
    <w:r>
      <w:drawing>
        <w:txbxContent>
          <w:p>
            <w:pPr><w:jc w:val="left"/><w:ind w:firstLine="0"/></w:pPr>
            <w:r><w:tab/></w:r>
            <w:r><w:fldChar w:fldCharType="begin"/></w:r>
            <w:r><w:instrText> PAGE </w:instrText></w:r>
            <w:r><w:fldChar w:fldCharType="separate"/></w:r>
            <w:r><w:fldChar w:fldCharType="end"/></w:r>
          </w:p>
        </w:txbxContent>
      </w:drawing>
    </w:r>
  </w:p>
</w:ftr>`,
		"word/document.xml": `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
            xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
            xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math"
            xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006">
  <w:body>
    <!-- TOC1 style tab inheritance + multi-paragraph TOC field -->
    <w:p>
      <w:pPr><w:pStyle w:val="TOC1"/></w:pPr>
      <w:r><w:fldChar w:fldCharType="begin"/></w:r>
      <w:r><w:instrText> TOC \o "1-3" \h \z \u </w:instrText></w:r>
      <w:r><w:fldChar w:fldCharType="separate"/></w:r>
      <w:r><w:t>1 Раздел</w:t><w:tab/><w:t>2</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:jc w:val="left"/></w:pPr>
      <w:r><w:t>2 Раздел</w:t></w:r>
      <w:r><w:ptab w:alignment="right" w:leader="dot"/></w:r>
      <w:r><w:t>3</w:t></w:r>
      <w:r><w:fldChar w:fldCharType="end"/></w:r>
    </w:p>
    <!-- Exact 21pt (420 twips) line spacing for 14pt font = 1.50 -->
    <w:p>
      <w:pPr><w:spacing w:line="420" w:lineRule="exact"/></w:pPr>
      <w:bookmarkStart w:id="1" w:name="Рис_1"/>
      <w:r><w:t>Текст до </w:t></w:r>
      <w:r><w:drawing><w:txbxContent><w:p><w:r><w:t>внутренний</w:t></w:r></w:p></w:txbxContent></w:drawing></w:r>
      <w:r><w:t>и после</w:t></w:r>
      <mc:AlternateContent>
        <mc:Choice><w:r><w:t> выбор</w:t></w:r></mc:Choice>
        <mc:Fallback><w:r><w:t> дубль</w:t></w:r></mc:Fallback>
      </mc:AlternateContent>
    </w:p>
    <!-- Cyrillic bookmark REF + m:oMathPara default center alignment -->
    <w:p>
      <w:fldSimple w:instr=" REF Рис_1 \h "><w:r><w:t>Рисунок 1</w:t></w:r></w:fldSimple>
    </w:p>
    <w:p>
      <m:oMathPara><m:oMath><m:r><m:t>E=mc^2</m:t></m:r></m:oMath></m:oMathPara>
    </w:p>
    <!-- Table with TableGrid style + partial tblBorders override -->
    <w:tbl>
      <w:tblPr>
        <w:tblStyle w:val="TableGrid"/>
        <w:tblBorders><w:insideH w:val="single"/></w:tblBorders>
      </w:tblPr>
      <w:tr>
        <w:tc><w:p><w:r><w:t>Ячейка</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
    <w:p><w:pPr><w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:footerReference w:type="default" r:id="rIdFtr1"/>
    </w:sectPr></w:pPr></w:p>
    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:pgNumType w:start="1"/>
    </w:sectPr>
  </w:body>
</w:document>`,
	})

	doc, err := NewParser(domain.UploadLimits{}).Parse(context.Background(), data)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// 1. TOC1 tab inheritance & multi-para TOC field
	p0 := doc.Paragraphs[0]
	if len(p0.TabStops) == 0 || p0.TabStops[0].Val != "right" || p0.TabStops[0].Leader != "dot" {
		t.Fatalf("expected TOC1 inherited right dot tab, got %+v", p0.TabStops)
	}
	hasTOC := false
	for _, f := range p0.Fields {
		if f.Kind == "TOC" {
			hasTOC = true
		}
	}
	if !hasTOC {
		t.Fatalf("expected multi-paragraph TOC field to be emitted on p0, got %+v", p0.Fields)
	}

	// 2. ptab preserved (not overwritten by directPPr.TabStops)
	p1 := doc.Paragraphs[1]
	foundPtab := false
	for _, ts := range p1.TabStops {
		if ts.Val == "right" && ts.Leader == "dot" {
			foundPtab = true
		}
	}
	if !foundPtab {
		t.Fatalf("expected ptab right/dot in p1.TabStops, got %+v", p1.TabStops)
	}

	// 3. Exact line spacing 420 twips / 14pt = 1.50
	p2 := doc.Paragraphs[2]
	if math.Abs(p2.Style.LineSpacing-1.5) > 0.02 {
		t.Fatalf("exact 21pt line spacing for 14pt font = %.3f, want 1.50", p2.Style.LineSpacing)
	}
	if strings.Contains(p2.Text, "дубль") {
		t.Fatalf("mc:Fallback text leaked into paragraph: %q", p2.Text)
	}

	// 4. Cyrillic bookmark target in REF
	p3 := doc.Paragraphs[3]
	if len(p3.Fields) == 0 || p3.Fields[0].Target != "Рис_1" {
		t.Fatalf("expected Cyrillic REF target Рис_1, got %+v", p3.Fields)
	}

	// 5. m:oMathPara default alignment
	p4 := doc.Paragraphs[4]
	if !p4.IsMathBlock || p4.MathAlignment != "center" {
		t.Fatalf("expected IsMathBlock=true MathAlignment=center, got %v %q", p4.IsMathBlock, p4.MathAlignment)
	}

	// 6. TableGrid borders merged with partial override + tblStylePr ignored + cell inherits 0 indent & 12pt
	if len(doc.Tables) != 1 {
		t.Fatalf("tables = %d, want 1", len(doc.Tables))
	}
	tbl := doc.Tables[0]
	if !tbl.Borders.HasOuterBorders() {
		t.Fatalf("expected TableGrid outer borders preserved across partial override, got %+v", tbl.Borders)
	}
	cellP := tbl.Rows[0].Cells[0].Paragraphs[0]
	if cellP.Style.FirstLineIndentCM != 0 {
		t.Fatalf("cell firstLine = %.2f, want 0 (from TableGrid)", cellP.Style.FirstLineIndentCM)
	}
	if math.Abs(cellP.Runs[0].Style.FontSizePT-12.0) > 0.01 {
		t.Fatalf("cell fontSize = %.1f, want 12.0 (from TableGrid, not tblStylePr 9pt)", cellP.Runs[0].Style.FontSizePT)
	}

	// 7. Footer page number in text box + tab centered + uncached PAGE typography + section 2 Link-to-Previous & PageNumStart
	if len(doc.Sections) != 2 {
		t.Fatalf("sections = %d, want 2", len(doc.Sections))
	}
	pn := doc.Sections[0].FooterDefault.PageNumber
	if pn == nil {
		t.Fatal("expected footer page number detected inside w:txbxContent")
	}
	if pn.Position != "bottom_center" {
		t.Fatalf("footer page num position = %q, want bottom_center", pn.Position)
	}
	if pn.FontFamily != "Times New Roman" || math.Abs(pn.FontSizePT-14.0) > 0.01 {
		t.Fatalf("uncached PAGE typography = %s %.1fpt, want Times New Roman 14.0pt", pn.FontFamily, pn.FontSizePT)
	}
	if doc.Sections[1].FooterDefault == nil || doc.Sections[1].FooterDefault.PageNumber == nil {
		t.Fatal("expected section 2 to inherit FooterDefault via Link-to-Previous")
	}
	if doc.Sections[1].PageNumStart == nil || *doc.Sections[1].PageNumStart != 1 {
		t.Fatalf("expected section 2 PageNumStart = 1, got %v", doc.Sections[1].PageNumStart)
	}

	// 8. Extractor preserves text after drawing w:txbxContent and skips mc:Fallback
	extracted, err := NewExtractor(domain.UploadLimits{}).ExtractText(context.Background(), data)
	if err != nil {
		t.Fatalf("ExtractText failed: %v", err)
	}
	if !strings.Contains(extracted, "Текст до и после выбор") {
		t.Fatalf("Extractor lost post-drawing text or Choice text: %q", extracted)
	}
	if strings.Contains(extracted, "дубль") {
		t.Fatalf("Extractor included mc:Fallback duplicate text: %q", extracted)
	}
}

func TestParser_FreshAuditFixes_NumStyleLinkBookmarksOLETabStopsAndUncachedPage(t *testing.T) {
	data := buildTestDocx(t, map[string]string{
		"word/styles.xml": `<?xml version="1.0"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults>
    <w:rPrDefault><w:rPr>
      <w:rFonts w:ascii="Calibri" w:hAnsi="Calibri"/>
      <w:sz w:val="22"/>
      <w:color w:val="000000"/>
    </w:rPr></w:rPrDefault>
  </w:docDefaults>
  <w:style w:type="numbering" w:styleId="GostListStyle">
    <w:name w:val="GostListStyle"/>
    <w:pPr><w:numPr><w:numId w:val="20"/></w:numPr></w:pPr>
  </w:style>
</w:styles>`,
		"word/numbering.xml": `<?xml version="1.0"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="1">
    <w:numStyleLink w:val="GostListStyle"/>
  </w:abstractNum>
  <w:abstractNum w:abstractNumId="2">
    <w:lvl w:ilvl="0">
      <w:start w:val="1"/>
      <w:numFmt w:val="bullet"/>
      <w:lvlText w:val="–"/>
      <w:pPr><w:ind w:left="1063" w:hanging="354"/></w:pPr>
    </w:lvl>
  </w:abstractNum>
  <w:num w:numId="10"><w:abstractNumId w:val="1"/></w:num>
  <w:num w:numId="20"><w:abstractNumId w:val="2"/></w:num>
</w:numbering>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdFtrRight" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer_right.xml"/>
</Relationships>`,
		// Footer with a single explicit right tab stop + single leading tab + uncached PAGE field styled Times New Roman 12pt.
		"word/footer_right.xml": `<?xml version="1.0"?>
<w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:p>
    <w:pPr>
      <w:jc w:val="left"/>
      <w:tabs><w:tab w:val="right" w:pos="9638"/></w:tabs>
    </w:pPr>
    <w:r><w:tab/></w:r>
    <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="24"/></w:rPr><w:fldChar w:fldCharType="begin"/></w:r>
    <w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:sz w:val="24"/></w:rPr><w:instrText> PAGE </w:instrText></w:r>
    <w:r><w:fldChar w:fldCharType="separate"/></w:r>
    <w:r><w:fldChar w:fldCharType="end"/></w:r>
  </w:p>
</w:ftr>`,
		"word/document.xml": `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
            xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
            xmlns:o="urn:schemas-microsoft-com:office:office">
  <w:body>
    <w:p>
      <w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="10"/></w:numPr></w:pPr>
      <w:r><w:t>Пункт через numStyleLink;</w:t></w:r>
    </w:p>
    <w:p>
      <w:r><w:object><o:OLEObject Type="Embed" ProgID="Equation.DSMT4"/></w:object></w:r>
    </w:p>
    <w:p>
      <w:r><w:object><o:OLEObject Type="Embed" ProgID="Excel.Sheet.12"/></w:object></w:r>
    </w:p>
    <w:tbl>
      <w:bookmarkStart w:id="1" w:name="Tbl_Outer_Bm"/>
      <w:tr>
        <w:bookmarkStart w:id="2" w:name="Tbl_Row_Bm"/>
        <w:tc><w:p><w:r><w:t>A</w:t></w:r></w:p></w:tc>
        <w:tc><w:tcPr><w:tcBorders><w:top w:val="single"/></w:tcBorders></w:tcPr><w:p><w:r><w:t>B</w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:p><w:r><w:t>C</w:t></w:r></w:p></w:tc>
        <w:tc><w:tcPr><w:tcBorders><w:bottom w:val="single"/></w:tcBorders></w:tcPr><w:p><w:r><w:t>D</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
    <w:p><w:pPr><w:sectPr>
      <w:type w:val="continuous"/>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
    </w:sectPr></w:pPr></w:p>
    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701"/>
      <w:footerReference w:type="default" r:id="rIdFtrRight"/>
    </w:sectPr>
  </w:body>
</w:document>`,
	})

	doc, err := NewParser(domain.UploadLimits{}).Parse(context.Background(), data)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// 1. numStyleLink resolved
	if doc.Paragraphs[0].List == nil || doc.Paragraphs[0].List.MarkerText != "–" {
		t.Fatalf("expected numStyleLink bullet '–', got %+v", doc.Paragraphs[0].List)
	}
	// 2. OLE Equation vs non-Equation object
	if !doc.Paragraphs[1].HasMath || doc.Paragraphs[1].HasDrawing {
		t.Fatalf("expected OLE Equation object to set HasMath=true HasDrawing=false, got math=%v draw=%v", doc.Paragraphs[1].HasMath, doc.Paragraphs[1].HasDrawing)
	}
	if !doc.Paragraphs[2].HasDrawing || doc.Paragraphs[2].HasMath {
		t.Fatalf("expected non-equation OLE object to set HasDrawing=true HasMath=false, got math=%v draw=%v", doc.Paragraphs[2].HasMath, doc.Paragraphs[2].HasDrawing)
	}
	// 3. Bookmarks in <w:tbl> and <w:tr>
	if _, ok := doc.Bookmarks["Tbl_Outer_Bm"]; !ok {
		t.Fatal("expected bookmark inside <w:tbl> to be collected")
	}
	if _, ok := doc.Bookmarks["Tbl_Row_Bm"]; !ok {
		t.Fatal("expected bookmark inside <w:tr> to be collected")
	}
	// 4. Table cell border aggregation across non-first cells
	if !doc.Tables[0].Borders.Top || !doc.Tables[0].Borders.Bottom {
		t.Fatalf("expected Top & Bottom borders aggregated from cell borders, got %+v", doc.Tables[0].Borders)
	}
	// 5. Continuous section break type
	if doc.Sections[0].BreakType != "continuous" {
		t.Fatalf("expected section 0 BreakType=continuous, got %q", doc.Sections[0].BreakType)
	}
	// 6. Single right tab stop + uncached PAGE field typography
	pn := doc.Sections[1].FooterDefault.PageNumber
	if pn == nil {
		t.Fatal("expected footer page number in section 1")
	}
	if pn.Position != "bottom_right" {
		t.Fatalf("expected bottom_right for single right tab stop, got %q", pn.Position)
	}
	if pn.FontFamily != "Times New Roman" || math.Abs(pn.FontSizePT-12.0) > 0.01 {
		t.Fatalf("expected uncached PAGE field typography Times New Roman 12pt, got %s %.1fpt", pn.FontFamily, pn.FontSizePT)
	}
}

func TestParser_DeepAuditFixes_GutterFramePrIlvlOverrideAtLeastAnchorUnclosedField(t *testing.T) {
	data := buildTestDocx(t, map[string]string{
		"word/settings.xml": `<?xml version="1.0"?><w:settings xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"/>`,
		"word/styles.xml": `<?xml version="1.0"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults>
    <w:rPrDefault><w:rPr>
      <w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/>
      <w:sz w:val="28"/>
      <w:color w:val="000000"/>
    </w:rPr></w:rPrDefault>
  </w:docDefaults>
  <w:style w:type="paragraph" w:styleId="CustomList">
    <w:name w:val="CustomList"/>
    <w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="7"/></w:numPr></w:pPr>
  </w:style>
</w:styles>`,
		"word/numbering.xml": `<?xml version="1.0"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="7">
    <w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="bullet"/><w:lvlText w:val="–"/><w:pPr><w:ind w:left="1063" w:hanging="354"/></w:pPr></w:lvl>
    <w:lvl w:ilvl="1"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%2)"/><w:pPr><w:ind w:left="1700" w:hanging="354"/></w:pPr></w:lvl>
  </w:abstractNum>
  <w:num w:numId="7"><w:abstractNumId w:val="7"/></w:num>
</w:numbering>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdFtrFrame" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer_frame.xml"/>
</Relationships>`,
		// Footer using legacy w:framePr xAlign="center" without w:jc="center"
		"word/footer_frame.xml": `<?xml version="1.0"?>
<w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:p>
    <w:pPr><w:framePr w:xAlign="center" w:hAnchor="margin"/></w:pPr>
    <w:fldSimple w:instr=" PAGE "><w:r><w:t>2</w:t></w:r></w:fldSimple>
  </w:p>
</w:ftr>`,
		// Case-variant Document.xml path + gutter + ilvl override + atLeast clamping + wp:anchor vs wp:inline + unclosed field in <w:del>
		"word/Document.xml": `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
            xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
            xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">
  <w:body>
    <!-- p0: omitted w:line should default to 1.0 (ECMA-376) -->
    <w:p><w:r><w:t>Одинарный по умолчанию</w:t></w:r></w:p>
    <!-- p1: atLeast 12pt (240 twips) on 14pt font must clamp to 1.0 -->
    <w:p><w:pPr><w:spacing w:line="240" w:lineRule="atLeast"/></w:pPr><w:r><w:t>AtLeast тест</w:t></w:r></w:p>
    <!-- p2: style-inherited numId=7 with direct ilvl=1 override -->
    <w:p><w:pPr><w:pStyle w:val="CustomList"/><w:numPr><w:ilvl w:val="1"/></w:numPr></w:pPr><w:r><w:t>Вложенный пункт</w:t></w:r></w:p>
    <!-- p3: floating wp:anchor drawing -->
    <w:p><w:r><w:t>Короткий абзац:</w:t></w:r><w:r><w:drawing><wp:anchor/></w:drawing></w:r></w:p>
    <!-- p4: inline wp:inline drawing -->
    <w:p><w:r><w:drawing><wp:inline/></w:drawing></w:r></w:p>
    <!-- p5: unclosed REF field whose end was deleted in <w:del> -->
    <w:p>
      <w:r><w:fldChar w:fldCharType="begin"/></w:r>
      <w:r><w:instrText> REF bm1 </w:instrText></w:r>
      <w:r><w:fldChar w:fldCharType="separate"/></w:r>
      <w:r><w:t>1</w:t></w:r>
      <w:del><w:r><w:fldChar w:fldCharType="end"/></w:r></w:del>
    </w:p>
    <!-- p6: next paragraph must NOT be poisoned with IsField=true -->
    <w:p><w:r><w:t>Обычный следующий абзац</w:t></w:r></w:p>
    <w:sectPr>
      <w:pgSz w:w="11906" w:h="16838"/>
      <!-- left 20mm (1134) + gutter 10mm (567) = 30mm -->
      <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1134" w:gutter="567"/>
      <w:footerReference w:type="default" r:id="rIdFtrFrame"/>
    </w:sectPr>
  </w:body>
</w:document>`,
	})

	doc, err := NewParser(domain.UploadLimits{}).Parse(context.Background(), data)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if math.Abs(doc.Paragraphs[0].Style.LineSpacing-1.0) > 0.01 {
		t.Fatalf("default omitted line spacing = %.2f, want 1.00", doc.Paragraphs[0].Style.LineSpacing)
	}
	if math.Abs(doc.Paragraphs[1].Style.LineSpacing-1.0) > 0.01 {
		t.Fatalf("atLeast 12pt on 14pt font = %.2f, want 1.00", doc.Paragraphs[1].Style.LineSpacing)
	}
	if doc.Paragraphs[2].List == nil || doc.Paragraphs[2].List.Level != 1 || doc.Paragraphs[2].List.MarkerText != "1)" {
		t.Fatalf("expected direct ilvl=1 override on styled list, got %+v", doc.Paragraphs[2].List)
	}
	if !doc.Paragraphs[3].HasDrawing || !doc.Paragraphs[3].HasFloatingDrawing {
		t.Fatalf("expected wp:anchor to set HasFloatingDrawing=true, got draw=%v float=%v", doc.Paragraphs[3].HasDrawing, doc.Paragraphs[3].HasFloatingDrawing)
	}
	if !doc.Paragraphs[4].HasDrawing || doc.Paragraphs[4].HasFloatingDrawing {
		t.Fatalf("expected wp:inline to keep HasFloatingDrawing=false, got draw=%v float=%v", doc.Paragraphs[4].HasDrawing, doc.Paragraphs[4].HasFloatingDrawing)
	}
	if len(doc.Paragraphs[6].Runs) == 0 || doc.Paragraphs[6].Runs[0].IsField {
		t.Fatalf("unclosed non-TOC field poisoned next paragraph: %+v", doc.Paragraphs[6].Runs)
	}
	if math.Abs(doc.Sections[0].Margins.LeftMM-30.0) > 0.2 {
		t.Fatalf("expected left+gutter = 30mm, got %.2f mm", doc.Sections[0].Margins.LeftMM)
	}
	if doc.Sections[0].FooterDefault == nil || doc.Sections[0].FooterDefault.PageNumber == nil || doc.Sections[0].FooterDefault.PageNumber.Position != "bottom_center" {
		t.Fatalf("expected framePr xAlign=center -> bottom_center, got %+v", doc.Sections[0].FooterDefault)
	}
}
