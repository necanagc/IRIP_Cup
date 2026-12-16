package gost

import (
	"backend-go/internal/docx"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Zone names match body_text.ignore_zones in gost_7_32_base.yaml.
type Zone string

const (
	ZoneTitlePage            Zone = "title_page"
	ZoneExecutors            Zone = "executors"
	ZoneAbstract             Zone = "abstract"
	ZoneAbstractKeywords     Zone = "abstract_keywords"
	ZoneTOC                  Zone = "toc"
	ZoneTermsAndAbbrev       Zone = "terms_and_abbreviations"
	ZoneHeadings             Zone = "headings"
	ZoneFigures              Zone = "figures"
	ZoneTables               Zone = "tables"
	ZoneListings             Zone = "listings"
	ZoneCaptions             Zone = "captions"
	ZoneFormulas             Zone = "formulas"
	ZoneLists                Zone = "lists"
	ZoneReferences           Zone = "references"
	ZoneBodyText             Zone = "body_text"
)

// AnalyzedDocument is the enriched structural view produced once per document
// before all GOST rules execute.
type AnalyzedDocument struct {
	Doc *docx.Document

	ParaZone         map[int]Zone    // Paragraph.Index -> Zone
	ParaChapter      map[int]*string // Paragraph.Index -> current chapter label
	BlockZone        map[int]Zone    // Block.Index -> Zone
	BlockChap        map[int]*string // Block.Index -> current chapter label
	BlockSectionNum  map[int]int     // Block.Index -> current top-level numbered section (0 if none)
	BlockAppendixLet map[int]string  // Block.Index -> current appendix letter ("" if none)

	TotalChars int

	// Structure
	HasTitlePage       bool
	StructuralFound    map[string]*StructuralMatch // element key -> match
	StructuralOrdered  []*StructuralMatch          // in appearance order
	AbstractKeywords   *docx.Paragraph
	AbstractParagraphs []*docx.Paragraph

	// Headings
	SectionHeadings []*SectionHeadingInfo
	Appendices      []*AppendixInfo

	// TOC
	HasTOCField bool
	TOCMaxDepth int // parsed from Word TOC field \o "1-N" if present (0 = unspecified)
	TOCEntries  []*TOCEntryInfo

	// Objects
	Figures    []*FigureInfo
	Tables     []*TableInfo
	Listings   []*ListingInfo
	Formulas   []*FormulaInfo
	ListGroups []*ListGroupInfo
	BibEntries []*BibEntryInfo

	// Cross-references
	CrossRefs []*CrossRefInfo
}

type StructuralMatch struct {
	Key         string
	MatchedText string
	WrongTitle  bool // matched common_wrong_titles
	Paragraph   *docx.Paragraph
}

type SectionHeadingInfo struct {
	Paragraph         *docx.Paragraph
	RawNumber         string
	Numbers           []int
	Depth             int
	HasDotAfterNumber bool
	HasWordPrefix     bool
	Title             string
	Chapter           *string
}

type AppendixInfo struct {
	Paragraph         *docx.Paragraph
	TitlePara         *docx.Paragraph // optional separate title line right below "ПРИЛОЖЕНИЕ А"
	Letter            string
	Title             string
	Chapter           *string
	FirstBlockID      int
	LastHeaderBlockID int // updated when optional status line "(справочное)" is matched
}

type TOCEntryInfo struct {
	Paragraph     *docx.Paragraph
	RawText       string
	TitleText     string
	PageNumber    string
	HasPageNumber bool
	HasDotLeader  bool
	IsAutoField   bool
	Chapter       *string
}

type ParsedCaption struct {
	Paragraph         *docx.Paragraph
	Prefix            string
	IsForbidden       bool
	MisplacedPosition bool
	NumberRaw         string // "1", "2.1", "А.1"
	Mode              string // "continuous" | "per_section" | "appendix"
	SectionNum        int
	SeqNum            int
	AppendixLet       string
	Dash               string
	Title              string
	HasDash            bool
	HasTitle           bool
	Chapter            *string
	CurrentSectionNum  int    // active top-level section number where caption appears (0 if none)
	CurrentAppendixLet string // active appendix letter where caption appears ("" if none)
}

type FigureInfo struct {
	ObjectPara *docx.Paragraph
	Caption    *ParsedCaption
	Chapter    *string
	BlockIndex int
}

type TableInfo struct {
	Table            *docx.Table
	Caption          *ParsedCaption
	ContinuationPara *docx.Paragraph
	IsContinuation   bool
	Chapter          *string
	BlockIndex       int
	IsLayout         bool
}

type ListingInfo struct {
	Caption          *ParsedCaption
	ContinuationPara *docx.Paragraph
	IsContinuation   bool
	CodeParas        []*docx.Paragraph
	CodeTable        *docx.Table
	Chapter          *string
	BlockIndex       int
}

type FormulaInfo struct {
	Paragraph       *docx.Paragraph // top-level paragraph (or nil if layout table)
	Table           *docx.Table
	NumberRaw       string // "1", "3.1", "А.1"
	InParentheses   bool
	Mode            string
	Alignment       string
	ExplanationPara *docx.Paragraph
	Chapter         *string
	BlockIndex      int
}

type ListGroupInfo struct {
	IntroPara *docx.Paragraph
	Items     []*ListItemInfo
	Chapter   *string
}

type ListItemInfo struct {
	Paragraph     *docx.Paragraph
	IsWordList    bool
	Level         int
	Marker        string
	IsOrdered     bool
	OrderedKind   string // "cyrillic_letter_paren" | "latin_letter_paren" | "arabic_digit_paren" | "arabic_dot" | "other"
	OrderedLetter string
	VisualIndent  float64
	HasIndentInfo bool
}

type BibEntryInfo struct {
	Paragraph  *docx.Paragraph
	Number     int
	HasNumber  bool
	Style      string // "arabic_dot" | "other"
	BodyText   string
	Chapter    *string
}

type CrossRefKind string

const (
	XRefFigure   CrossRefKind = "figure"
	XRefTable    CrossRefKind = "table"
	XRefListing  CrossRefKind = "listing"
	XRefFormula  CrossRefKind = "formula"
	XRefAppendix CrossRefKind = "appendix"
	XRefSection  CrossRefKind = "section"
	XRefCitation CrossRefKind = "citation"
)

type CrossRefInfo struct {
	Kind           CrossRefKind
	Target         string   // e.g. "1", "2.1", "А", "3"
	Targets        []string // expanded for citations like [1-3] -> ["1","2","3"]
	RawText        string
	Abbreviation   string // non-empty if forbidden abbreviation was used
	RoundBrackets  bool   // true if citation used (1) instead of [1]
	HasWordRef     bool
	Paragraph      *docx.Paragraph
	BlockIndex     int
	Chapter        *string
}

var (
	reSectionHeading        = regexp.MustCompile(`^(\d+(?:\.\d+){0,5})(?:(\.)\s*|\s+)(.+)$`)
	reChapterWordHeading    = regexp.MustCompile(`(?i)^(ГЛАВА|РАЗДЕЛ)\s+(\d+)(\.)?\s+(.+)$`)
	reAppendixHeader        = regexp.MustCompile(`(?i)^(ПРИЛОЖЕНИЕ)\s+([А-ЯЁA-Z]|\d+)\.?(?:\s*[\(（].*?[\)）])?(?:\s+(.+))?$`)
	reAppendixStatus        = regexp.MustCompile(`(?i)^\s*[\(（]\s*(?:обязательное|рекомендуемое|справочное|информационное)\s*[\)）]\s*$`)
	reTOCPageSuffix         = regexp.MustCompile(`^(.*?)(?:\t+|\s*\.{2,}\s*|\s{2,})(\d{1,4})\s*$`)
	reCaptionPrefix         = regexp.MustCompile(`(?i)^(Рисунок|Рис\.?|Таблица|Табл\.?|Листинг|Лист\.?)\s+([А-ЯЁA-Z]\.\d+|\d+(?:\.\d+)?)(.*)$`)
	reTableContinuation     = regexp.MustCompile(`(?i)^(Продолжение|Окончание)\s+(?:таблицы|табл\.?)\s+([А-ЯЁA-Z]\.\d+|\d+(?:\.\d+)?)\s*\.?$`)
	reListingContinuation   = regexp.MustCompile(`(?i)^(Продолжение|Окончание)\s+(?:листинга|лист\.?)\s+([А-ЯЁA-Z]\.\d+|\d+(?:\.\d+)?)\s*\.?$`)
	reFormulaNumber         = regexp.MustCompile(`\((\s*[А-ЯЁA-Z]\.\d+|\d+(?:\.\d+)?)\s*\)\s*$`)
	reTextBullet            = regexp.MustCompile(`^([-–—−•●○▪▫■□*✓➢➤])\s+(.+)$`)
	reTextCyrillicLetter    = regexp.MustCompile(`^([а-яё])\)\s+(.+)$`)
	reTextLatinLetter       = regexp.MustCompile(`^([a-z])\)\s+(.+)$`)
	reTextDigitParen        = regexp.MustCompile(`^(\d+)\)\s+(.+)$`)
	reTextDigitDot          = regexp.MustCompile(`^(\d+)\.\s+(.+)$`)
	reBibNumDot             = regexp.MustCompile(`^(\d+)\.\s+(.+)$`)
	reBibNumOther           = regexp.MustCompile(`^(\d+)[)\]]\s+(.+)$`)

	// Cross-reference regexes (RE2 \b is ASCII-only, so use Unicode letter boundaries for Cyrillic).
	// Multi-object references such as "рисунках 1 и 2", "таблицах 2.1–2.3", "приложениях А, Б" are captured in full.
	// Range dashes require no spaces around the dash so Russian sentence dashes ("На рисунке 1 — 3 компонента") are not expanded as ranges.
	reXRefFigure             = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(рисунок|рисунк[а-яё]+|рис\.?)\s+((?:[А-ЯЁA-Z]\.\d+|\d+(?:\.\d+)?)(?:(?:\s*,\s*|\s+и\s+|[–—\-−])(?:[А-ЯЁA-Z]\.\d+|\d+(?:\.\d+)?))*)`)
	reXRefTable              = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(таблиц[а-яё]*|табл\.?)\s+((?:[А-ЯЁA-Z]\.\d+|\d+(?:\.\d+)?)(?:(?:\s*,\s*|\s+и\s+|[–—\-−])(?:[А-ЯЁA-Z]\.\d+|\d+(?:\.\d+)?))*)`)
	reXRefListing            = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(листинг[а-яё]*|лист\.?)\s+((?:[А-ЯЁA-Z]\.\d+|\d+(?:\.\d+)?)(?:(?:\s*,\s*|\s+и\s+|[–—\-−])(?:[А-ЯЁA-Z]\.\d+|\d+(?:\.\d+)?))*)`)
	reXRefAppendix           = regexp.MustCompile(`(?:^|[^\p{L}\-])((?i:приложени[а-яё]*|прил\.?))\s+([А-ЯЁA-Z](?:(?:\s*,\s*|\s+и\s+|[–—\-−])[А-ЯЁA-Z])*)(?:[^\p{L}#+/]|$)`)
	reSoftwareAppBeforeCtx   = regexp.MustCompile(`(?i)(?:мобильн[а-яё]*|серверн[а-яё]*|клиентск[а-яё]*|десктопн[а-яё]*|пользовательск[а-яё]*|программн[а-яё]*|разработанн[а-яё]*|созданн[а-яё]*|сторонн[а-яё]*|внешн[а-яё]*|тестов[а-яё]*|веб)\s+$`)
	reInitialsAfterLetter    = regexp.MustCompile(`^\.\s*[А-ЯЁA-Z]\.`)
	reXRefSection            = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:раздел[а-яё]*|подраздел[а-яё]*|пункт[а-яё]*|п\.|пп\.)\s+(\d+(?:\.\d+){0,3})(?:[^\d.]|$)`)
	reLegalSectionContext    = regexp.MustCompile(`(?i)^[\s,;]*(?:настоящ[а-яё]*\s+стать|стать[а-яё]+|ст\.|федеральн[а-яё]*\s+закон|закон[а-яё]*|договор[а-яё]*|гост|стандарт[а-яё]*|iso\s*\d|rfc\s*\d|тк\s+рф|гк\s+рф|ук\s+рф|нк\s+рф|коап|постановлен[а-яё]*|приказ[а-яё]*|положен[а-яё]*|части\s+\d|ч\.\s*\d|(?:тз|меню)(?:[^\p{L}]|$)|списк[а-яё]*|документац[а-яё]*|спецификац[а-яё]*|инструкц[а-яё]*|руководств[а-яё]*|регламент[а-яё]*|устав[а-яё]*|политик[а-яё]*|соглашен[а-яё]*|сайт[а-яё]*|каталог[а-яё]*|кабинет[а-яё]*|анкет[а-яё]*|опрос[а-яё]*|алгоритм[а-яё]*|чек-лист[а-яё]*|план[а-яё]*|таблиц[а-яё]*|рисунк[а-яё]*|методик[а-яё]*|правил[а-яё]*|требован[а-яё]*|этап[а-яё]*|перечн[а-яё]*)`)
	reExternalSecBeforeCtx   = regexp.MustCompile(`(?i)(?:гост\s+[\d.\-]+|фз|закон[а-яё]*|кодекс[а-яё]*|тз|спецификац[а-яё]*|документац[а-яё]*|договор[а-яё]*|стандарт[а-яё]*|инструкц[а-яё]*|регламент[а-яё]*|руководств[а-яё]*)\s*[\(,]*\s*$`)
	reMenuItemBeforeCtx      = regexp.MustCompile(`(?i)(?:ввод[а-яё]*|введ[а-яё]*|выбор[а-яё]*|выбер[а-яё]*|выбра[а-яё]*|нажати[а-яё]*|нажа[а-яё]*)\s*$`)
	reMenuWordInContext      = regexp.MustCompile(`(?i)(?:^|[^\p{L}])меню(?:$|[^\p{L}])`)
	reExternalStandardWindow = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:гост|санпин|снип|сп\s+\d|фз|тк\s+рф|гк\s+рф|ук\s+рф|нк\s+рф|коап|iso\s*\d|rfc\s*\d)(?:[^\p{L}]|$)`)
	reXRefFormula            = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:формул[а-яё]*|уравнени[а-яё]*|выражени[а-яё]*)\s+(\(?\s*(?:[А-ЯЁA-Z]\.\d+|\d+(?:\.\d+)?)\s*\)?(?:(?:\s*,\s*|\s+и\s+|[–—\-−])\(?\s*(?:[А-ЯЁA-Z]\.\d+|\d+(?:\.\d+)?)\s*\)?)*)(?:[^\p{L}\d/%+\-]|$)`)
	reSquareCite             = regexp.MustCompile(`\[(\d+(?:\s*[,;–\-—]\s*\d+)*(?:\s*,\s*(?:с\.|стр\.|С\.|п\.|разд\.|гл\.|pp?\.?)\s*[\d.\s–\-—]+)?(?:\s*;\s*\d+(?:\s*[,–\-—]\s*\d+)*(?:\s*,\s*(?:с\.|стр\.|С\.|п\.|разд\.|гл\.|pp?\.?)\s*[\d.\s–\-—]+)?)*)\]`)
	reSquareCitePageSuffix   = regexp.MustCompile(`(?i),\s*(?:с\.|стр\.|п\.|разд\.|гл\.|pp?\.?)\s*[\d.\s–\-—]+`)
	reRoundCiteHint          = regexp.MustCompile(`(?i)(?:источник[а-яё]*|литератур[а-яё]*|работ[а-яё]*|ссылк[а-яё]*|согласно|по\s+данным|исследовани[а-яё]*)\s*\((\d+(?:\s*[,–\-—]\s*\d+)*)\)`)
	reMathIntervalBefore     = regexp.MustCompile(`(?i)(?:(?:диапазон[а-яё]*|интервал[а-яё]*|отрез[а-яё]*|промежут[а-яё]*|множеств[а-яё]*|матриц[а-яё]*|вектор[а-яё]*|тензор[а-яё]*|размерност[а-яё]*|размер[а-яё]*|массив[а-яё]*|индекс[а-яё]*|http-код[а-яё]*|статус-код[а-яё]*|код[а-яё]*\s+ответ[а-яё]*)(?:\s+[\p{L}\d\-]+){0,2}|[=∈⊂⊆])\s*$`)
	reSheetListContext       = regexp.MustCompile(`(?i)(?:excel|книг[а-яё]*|чертеж[а-яё]*|чертёж[а-яё]*|формат[а-яё]*|альбом[а-яё]*|титульн[а-яё]*|электронн[а-яё]*\s+таблиц)`)
	reTitlePageMarkers       = regexp.MustCompile(`(?i)(?:по\s+дисциплин|выполнил|проверил|преподавател|руководител|студент|факультет|кафедр|групп[аы])`)
	reTOCOutlineDepth        = regexp.MustCompile(`(?i)\\o\s+"?\d+\s*[-–]\s*(\d+)"?`)
	reAcronymHyphenWord      = regexp.MustCompile(`^[A-ZА-ЯЁ]{2,}-[а-яёa-z]+`)
	reDigitsOnly             = regexp.MustCompile(`^\d+$`)
)

type structEntry struct {
	key        string
	wrongTitle bool
}

// Analyze classifies every block/paragraph into zones and extracts structural entities.
func Analyze(doc *docx.Document, cfg *ProfileConfig) *AnalyzedDocument {
	ad := &AnalyzedDocument{
		Doc:              doc,
		ParaZone:         make(map[int]Zone, len(doc.Paragraphs)),
		ParaChapter:      make(map[int]*string, len(doc.Paragraphs)),
		BlockZone:        make(map[int]Zone, len(doc.Blocks)),
		BlockChap:        make(map[int]*string, len(doc.Blocks)),
		BlockSectionNum:  make(map[int]int, len(doc.Blocks)),
		BlockAppendixLet: make(map[int]string, len(doc.Blocks)),
		StructuralFound:  make(map[string]*StructuralMatch),
	}

	// Build lookup tables for structural titles from YAML config.
	structTitles := make(map[string]structEntry)
	for _, el := range cfg.Structure.Elements {
		if !el.HasHeading {
			continue
		}
		if el.Key == "appendices" {
			continue // handled via reAppendixHeader ("ПРИЛОЖЕНИЕ А ...")
		}
		structTitles[normTitle(el.Title)] = structEntry{key: el.Key}
		for _, a := range el.Aliases {
			structTitles[normTitle(a)] = structEntry{key: el.Key}
		}
		for _, w := range el.CommonWrongTitles {
			structTitles[normTitle(w)] = structEntry{key: el.Key, wrongTitle: true}
		}
	}
	// Built-in common wrong structural titles (fallback if omitted from a profile YAML).
	builtinWrongTitles := map[string]string{
		"ОГЛАВЛЕНИЕ":                       "toc",
		"СПИСОК ИСПОЛЬЗУЕМОЙ ЛИТЕРАТУРЫ":   "references",
		"СПИСОК ИСПОЛЬЗОВАННОЙ ЛИТЕРАТУРЫ": "references",
		"СПИСОК ИСПОЛЬЗУЕМЫХ ИСТОЧНИКОВ":   "references",
		"СПИСОК ИСТОЧНИКОВ":                "references",
	}
	for title, key := range builtinWrongTitles {
		if _, exists := structTitles[title]; !exists {
			structTitles[title] = structEntry{key: key, wrongTitle: true}
		}
	}

	// 1. Identify title page boundary (everything before the first structural heading or first page break after non-empty content).
	firstNonTitleBlock := findTitlePageEnd(doc, structTitles)
	if firstNonTitleBlock > 0 {
		ad.HasTitlePage = true
		ad.StructuralFound["title_page"] = &StructuralMatch{
			Key:         "title_page",
			MatchedText: "ТИТУЛЬНЫЙ ЛИСТ",
		}
		ad.StructuralOrdered = append(ad.StructuralOrdered, ad.StructuralFound["title_page"])
	}

	// 2. First pass over blocks: determine major section zones, chapters, structural/section/appendix headings, TOC, bib.
	activeSection := "" // "executors" | "abstract" | "toc" | "terms" | "abbreviations" | "introduction" | "main_body" | "conclusion" | "references" | "appendices"
	var currentChapter *string
	currentSectionNum := 0
	currentAppendixLet := ""
	mainBodyRecorded := false
	appendixRecorded := false

	for i, blk := range doc.Blocks {
		if i < firstNonTitleBlock {
			ad.BlockZone[i] = ZoneTitlePage
			if blk.Kind == docx.BlockParagraph && blk.Paragraph != nil {
				ad.ParaZone[blk.Paragraph.Index] = ZoneTitlePage
			}
			continue
		}

		if blk.Kind == docx.BlockParagraph && blk.Paragraph != nil {
			p := blk.Paragraph
			trimmed := normSpaces(strings.TrimSpace(p.Text))
			ad.TotalChars += utf8.RuneCountInString(trimmed)

			// Check for TOC Word field and parse \o "1-N" outline depth if present.
			if p.InTOCSDT || hasFieldKind(p, "TOC") {
				ad.HasTOCField = true
				for _, f := range p.Fields {
					if f.Kind == "TOC" {
						if m := reTOCOutlineDepth.FindStringSubmatch(f.Instruction); len(m) > 1 {
							if d, err := strconv.Atoi(m[1]); err == nil && d > 0 {
								ad.TOCMaxDepth = d
							}
						}
					}
				}
			}

			// Check for Appendix title / status line immediately following "ПРИЛОЖЕНИЕ А" BEFORE structural titles
			// (e.g., an appendix titled "Перечень сокращений и обозначений" must stay an appendix title, not a standalone structural element).
			// Guard against swallowing a new page, the next ПРИЛОЖЕНИЕ, a figure/table/listing caption, or text after a drawing/table.
			if len(ad.Appendices) > 0 {
				lastApp := ad.Appendices[len(ad.Appendices)-1]
				if lastApp.Title == "" && lastApp.TitlePara == nil && i <= lastApp.LastHeaderBlockID+3 &&
					trimmed != "" && !p.HasDrawing && !p.StartsNewPage() && utf8.RuneCountInString(trimmed) <= 180 &&
					onlyEmptyBlocksBetween(doc.Blocks, lastApp.LastHeaderBlockID, i) &&
					!reAppendixHeader.MatchString(trimmed) &&
					normTitle(strings.TrimSuffix(trimmed, ".")) != "ПРИЛОЖЕНИЯ" &&
					!reCaptionPrefix.MatchString(trimmed) &&
					!reTableContinuation.MatchString(trimmed) &&
					!reListingContinuation.MatchString(trimmed) {
					if reAppendixStatus.MatchString(trimmed) {
						lastApp.LastHeaderBlockID = i
						ad.BlockZone[i] = ZoneHeadings
						ad.ParaZone[p.Index] = ZoneHeadings
						ad.BlockChap[i] = currentChapter
						ad.ParaChapter[p.Index] = currentChapter
						ad.BlockAppendixLet[i] = currentAppendixLet
						continue
					}
					lastApp.Title = trimmed
					lastApp.TitlePara = p
					lastApp.LastHeaderBlockID = i
					ad.BlockZone[i] = ZoneHeadings
					ad.ParaZone[p.Index] = ZoneHeadings
					ad.BlockChap[i] = currentChapter
					ad.ParaChapter[p.Index] = currentChapter
					ad.BlockAppendixLet[i] = currentAppendixLet
					continue
				}
			}

			// Check for structural heading match.
			// Allow the "СОДЕРЖАНИЕ" heading even when Word places it inside the TOC <w:sdt> (as long as it has no page number/PAGEREF).
			norm := normTitle(strings.TrimSuffix(trimmed, "."))
			if entry, ok := structTitles[norm]; ok && !p.HasDrawing && !hasFieldKind(p, "PAGEREF") && (!p.InTOCSDT || (entry.key == "toc" && !reTOCPageSuffix.MatchString(trimmed))) {
				// Guard 1: inside manual TOC, do not prematurely exit on an unstyled line missing its page number
				// if the next non-empty line is still a TOC entry (e.g. forgotten page number on "ЗАКЛЮЧЕНИЕ" in TOC).
				stayInTOC := false
				if activeSection == "toc" && entry.key != "toc" && !p.StartsNewPage() && !isParagraphMostlyBold(p) && p.Style.Alignment != "center" && !isHeadingStyle(p.StyleID, p.StyleName) && p.OutlineLevel == nil {
					if nextIdx := nextNonEmptyParagraph(doc.Blocks, i+1, 2); nextIdx >= 0 {
						nextTxt := normSpaces(strings.TrimSpace(doc.Blocks[nextIdx].Paragraph.Text))
						if reTOCPageSuffix.MatchString(nextTxt) || hasFieldKind(doc.Blocks[nextIdx].Paragraph, "PAGEREF") {
							stayInTOC = true
						}
					}
				}
				// Guard 2: inside appendices, do not let an already-seen structural word (e.g. "Введение" inside an appendix example)
				// hijack activeSection away from "appendices".
				_, alreadyFound := ad.StructuralFound[entry.key]
				ignoreInsideAppendix := activeSection == "appendices" && alreadyFound
				if !stayInTOC && !ignoreInsideAppendix {
					ad.BlockZone[i] = ZoneHeadings
					ad.ParaZone[p.Index] = ZoneHeadings
					ch := trimmed
					currentChapter = &ch
					ad.BlockChap[i] = currentChapter
					ad.ParaChapter[p.Index] = currentChapter
					activeSection = entry.key
					currentSectionNum = 0
					currentAppendixLet = ""

					if !alreadyFound {
						m := &StructuralMatch{
							Key:         entry.key,
							MatchedText: trimmed,
							WrongTitle:  entry.wrongTitle,
							Paragraph:   p,
						}
						ad.StructuralFound[entry.key] = m
						ad.StructuralOrdered = append(ad.StructuralOrdered, m)
					}
					continue
				}
			}

			// Check for plural "ПРИЛОЖЕНИЯ" divider heading (so we exit references/main_body cleanly).
			if norm == "ПРИЛОЖЕНИЯ" && !p.InTOCSDT && !hasFieldKind(p, "PAGEREF") && activeSection != "toc" {
				ad.BlockZone[i] = ZoneHeadings
				ad.ParaZone[p.Index] = ZoneHeadings
				ch := trimmed
				currentChapter = &ch
				ad.BlockChap[i] = currentChapter
				ad.ParaChapter[p.Index] = currentChapter
				activeSection = "appendices"
				currentSectionNum = 0
				currentAppendixLet = ""
				continue
			}

			// Check for Appendix heading ("ПРИЛОЖЕНИЕ А ..." or numeric "Приложение 1 ...").
			if m := reAppendixHeader.FindStringSubmatch(trimmed); len(m) > 0 && !p.InTOCSDT && !hasFieldKind(p, "PAGEREF") && activeSection != "toc" && isLikelyAppendixHeading(p, trimmed, m[3], activeSection) {
				ad.BlockZone[i] = ZoneHeadings
				ad.ParaZone[p.Index] = ZoneHeadings
				ch := trimmed
				currentChapter = &ch
				ad.BlockChap[i] = currentChapter
				ad.ParaChapter[p.Index] = currentChapter
				activeSection = "appendices"
				currentSectionNum = 0
				currentAppendixLet = strings.ToUpper(m[2])
				ad.BlockAppendixLet[i] = currentAppendixLet

				app := &AppendixInfo{
					Paragraph:         p,
					Letter:            strings.ToUpper(m[2]),
					Title:             strings.TrimSpace(m[3]),
					Chapter:           currentChapter,
					FirstBlockID:      i,
					LastHeaderBlockID: i,
				}
				ad.Appendices = append(ad.Appendices, app)

				if !appendixRecorded {
					appendixRecorded = true
					sm := &StructuralMatch{Key: "appendices", MatchedText: trimmed, Paragraph: p}
					ad.StructuralFound["appendices"] = sm
					ad.StructuralOrdered = append(ad.StructuralOrdered, sm)
				}
				continue
			}

			// Check for TOC entries (inside TOC section, TOC SDT, or TOC style; do NOT treat standalone PAGEREF in body prose as TOC).
			if activeSection == "toc" || p.InTOCSDT || isTOCStyle(p.StyleID) {
				// Make sure we didn't fall out of TOC into a numbered section heading or a new-page non-TOC block!
				exitedTOC := activeSection == "toc" && !p.InTOCSDT && !isTOCStyle(p.StyleID) && !hasFieldKind(p, "PAGEREF") && !reTOCPageSuffix.MatchString(trimmed) &&
					(isLikelySectionHeading(p) || (len(ad.TOCEntries) > 0 && trimmed != "" && paraStartsNewPageInBlocks(doc.Blocks, p)))
				if exitedTOC {
					// Exited TOC directly into main body
					activeSection = "main_body"
				} else {
					ad.BlockZone[i] = ZoneTOC
					ad.ParaZone[p.Index] = ZoneTOC
					ad.BlockChap[i] = currentChapter
					ad.ParaChapter[p.Index] = currentChapter
					if trimmed != "" {
						ad.TOCEntries = append(ad.TOCEntries, parseTOCEntry(p, currentChapter))
					}
					continue
				}
			}

			// Check for numbered section heading (not inside references, executors, abstract, or appendices).
			if activeSection != "references" && activeSection != "executors" && activeSection != "abstract" && activeSection != "appendices" && isLikelySectionHeading(p) {
				sh := parseSectionHeading(p)
				if sh != nil {
					ad.BlockZone[i] = ZoneHeadings
					ad.ParaZone[p.Index] = ZoneHeadings
					ch := trimmed
					currentChapter = &ch
					sh.Chapter = currentChapter
					ad.BlockChap[i] = currentChapter
					ad.ParaChapter[p.Index] = currentChapter
					ad.SectionHeadings = append(ad.SectionHeadings, sh)
					if len(sh.Numbers) > 0 && (sh.Depth == 1 || currentSectionNum == 0) {
						currentSectionNum = sh.Numbers[0]
					}
					ad.BlockSectionNum[i] = currentSectionNum
					if activeSection != "appendices" {
						activeSection = "main_body"
						if !mainBodyRecorded {
							mainBodyRecorded = true
							sm := &StructuralMatch{Key: "main_body", MatchedText: trimmed, Paragraph: p}
							ad.StructuralFound["main_body"] = sm
							ad.StructuralOrdered = append(ad.StructuralOrdered, sm)
						}
					}
					continue
				}
			}

			// Assign base zone according to active section.
			ad.BlockChap[i] = currentChapter
			ad.ParaChapter[p.Index] = currentChapter
			ad.BlockSectionNum[i] = currentSectionNum
			ad.BlockAppendixLet[i] = currentAppendixLet
			switch activeSection {
			case "executors":
				ad.BlockZone[i] = ZoneExecutors
				ad.ParaZone[p.Index] = ZoneExecutors
			case "abstract":
				if ad.AbstractKeywords == nil && isLikelyAbstractKeywords(p, trimmed) {
					ad.AbstractKeywords = p
					ad.BlockZone[i] = ZoneAbstractKeywords
					ad.ParaZone[p.Index] = ZoneAbstractKeywords
				} else if ad.AbstractKeywords != nil && isKeywordsLabelOnly(ad.AbstractKeywords.Text) && trimmed != "" {
					// Handle two-line keywords where line 1 is just "КЛЮЧЕВЫЕ СЛОВА:" and line 2 holds the actual keywords.
					ad.AbstractKeywords = p
					ad.BlockZone[i] = ZoneAbstractKeywords
					ad.ParaZone[p.Index] = ZoneAbstractKeywords
				} else {
					if trimmed != "" {
						ad.AbstractParagraphs = append(ad.AbstractParagraphs, p)
					}
					ad.BlockZone[i] = ZoneBodyText
					ad.ParaZone[p.Index] = ZoneBodyText
				}
			case "terms", "abbreviations":
				ad.BlockZone[i] = ZoneTermsAndAbbrev
				ad.ParaZone[p.Index] = ZoneTermsAndAbbrev
			case "references":
				ad.BlockZone[i] = ZoneReferences
				ad.ParaZone[p.Index] = ZoneReferences
				if trimmed != "" {
					ad.BibEntries = append(ad.BibEntries, parseBibEntry(p, currentChapter))
				}
			default:
				ad.BlockZone[i] = ZoneBodyText
				ad.ParaZone[p.Index] = ZoneBodyText
			}
			continue
		}

		// Table block
		if blk.Kind == docx.BlockTable && blk.Table != nil {
			ad.BlockZone[i] = ZoneTables
			ad.BlockChap[i] = currentChapter
			ad.BlockSectionNum[i] = currentSectionNum
			ad.BlockAppendixLet[i] = currentAppendixLet
			for _, row := range blk.Table.Rows {
				for _, cell := range row.Cells {
					ad.TotalChars += utf8.RuneCountInString(cell.Text)
				}
			}
		}
	}

	// 3. Second pass: classify figures, tables, listings, formulas, captions, and lists.
	classifyObjects(ad, cfg)

	// 4. Third pass: extract cross-references from non-ignored prose paragraphs.
	extractCrossReferences(ad, cfg)

	return ad
}

func isFrontStructuralKey(key string) bool {
	switch key {
	case "executors", "abstract", "toc", "terms", "abbreviations", "introduction":
		return true
	}
	return false
}

func findTitlePageEnd(doc *docx.Document, structTitles map[string]structEntry) int {
	// Pass 1: find the earliest front-end structural heading (or TOC block).
	// This reliably skips multi-page front-matter (title page, individual assignment sheet,
	// practice act, calendar plan, diary) before РЕФЕРАТ / СОДЕРЖАНИЕ / ВВЕДЕНИЕ.
	for i, blk := range doc.Blocks {
		if blk.Kind != docx.BlockParagraph || blk.Paragraph == nil {
			continue
		}
		p := blk.Paragraph
		trimmed := normSpaces(strings.TrimSpace(p.Text))
		norm := normTitle(strings.TrimSuffix(trimmed, "."))

		if entry, ok := structTitles[norm]; ok && isFrontStructuralKey(entry.key) &&
			!p.HasDrawing && !hasFieldKind(p, "PAGEREF") &&
			(!p.InTOCSDT || (entry.key == "toc" && !reTOCPageSuffix.MatchString(trimmed))) {
			// Guard against "РЕФЕРАТ" printed as the work type in the middle of a title page.
			if entry.key == "abstract" && isAbstractLabelOnTitlePage(doc.Blocks, i) {
				continue
			}
			return i
		}
		if p.InTOCSDT || isTOCStyle(p.StyleID) || (hasFieldKind(p, "PAGEREF") && reTOCPageSuffix.MatchString(trimmed)) {
			return i
		}
	}

	// Pass 2: fallback when no front-end structural heading exists — stop at the first section/page break.
	seenContent := false
	for i, blk := range doc.Blocks {
		if blk.Kind == docx.BlockParagraph && blk.Paragraph != nil {
			p := blk.Paragraph
			trimmed := strings.TrimSpace(p.Text)
			norm := normTitle(strings.TrimSuffix(trimmed, "."))

			if i > 0 {
				if _, isStruct := structTitles[norm]; isStruct {
					return i
				}
				if p.SectionIndex > 0 {
					return i
				}
				if seenContent && (p.HasPageBreakBefore || p.HasRenderedPageBreak) {
					return i
				}
			}
			if trimmed != "" || p.HasDrawing {
				seenContent = true
			}
			if seenContent && p.HasInlinePageBreak {
				return i + 1
			}
		} else if blk.Kind == docx.BlockTable {
			if i > 0 && blk.Table != nil && blk.Table.SectionIndex > 0 {
				return i
			}
			seenContent = true
		}
	}
	return 0
}

func classifyObjects(ad *AnalyzedDocument, cfg *ProfileConfig) {
	blocks := ad.Doc.Blocks
	n := len(blocks)

	// Track which caption blocks have already been paired with an object.
	claimed := make(map[int]bool)

	// A. Identify formulas (m:oMathPara paragraphs or borderless layout tables containing math/(N)).
	markFormulaExplanationZone := func(expPara *docx.Paragraph) {
		if expPara == nil || expPara.BlockIndex < 0 {
			return
		}
		// Per GOST 7.32 §6.8.5, "где ..." and variable definition lines after a formula start without first-line indent.
		ad.BlockZone[expPara.BlockIndex] = ZoneFormulas
		ad.ParaZone[expPara.Index] = ZoneFormulas
		for j := expPara.BlockIndex + 1; j < n; j++ {
			if blocks[j].Kind != docx.BlockParagraph || blocks[j].Paragraph == nil {
				break
			}
			cand := blocks[j].Paragraph
			if cand.IsEmpty() {
				break
			}
			if ad.BlockZone[j] != ZoneBodyText {
				break
			}
			ct := normSpaces(strings.TrimSpace(cand.Text))
			// Continuation lines of symbol definitions typically look like "x — ...;" or "y — ...."
			if !strings.Contains(ct, "—") && !strings.Contains(ct, "–") && !strings.Contains(ct, " - ") {
				break
			}
			if utf8.RuneCountInString(ct) > 200 {
				break
			}
			ad.BlockZone[j] = ZoneFormulas
			ad.ParaZone[cand.Index] = ZoneFormulas
			if endsWithSentencePeriod(ct) {
				break
			}
		}
	}
	for i, blk := range blocks {
		if ad.BlockZone[i] == ZoneTitlePage || ad.BlockZone[i] == ZoneTOC || ad.BlockZone[i] == ZoneReferences {
			continue
		}
		if blk.Kind == docx.BlockParagraph && blk.Paragraph != nil {
			p := blk.Paragraph
			if p.IsMathBlock || (p.HasMath && isFormulaOnlyParagraph(p)) {
				fi := buildFormulaFromPara(p, i, ad.BlockChap[i])
				fi.ExplanationPara = findFormulaExplanation(blocks, i+1)
				ad.Formulas = append(ad.Formulas, fi)
				ad.BlockZone[i] = ZoneFormulas
				ad.ParaZone[p.Index] = ZoneFormulas
				claimed[i] = true
				markFormulaExplanationZone(fi.ExplanationPara)
			}
		} else if blk.Kind == docx.BlockTable && blk.Table != nil && blk.Table.IsBorderlessLayout {
			if fi := tryFormulaFromLayoutTable(blk.Table, i, ad.BlockChap[i]); fi != nil {
				fi.ExplanationPara = findFormulaExplanation(blocks, i+1)
				ad.Formulas = append(ad.Formulas, fi)
				ad.BlockZone[i] = ZoneFormulas
				claimed[i] = true
				markFormulaExplanationZone(fi.ExplanationPara)
			}
		}
	}

	// B. Identify figures (paragraphs with HasDrawing) + caption below (or above if misplaced).
	figWantAbove := strings.EqualFold(cfg.Figures.CaptionStyle.Position, "above")
	for i, blk := range blocks {
		if ad.BlockZone[i] == ZoneTitlePage || ad.BlockZone[i] == ZoneTOC || ad.BlockZone[i] == ZoneHeadings || claimed[i] {
			continue
		}
		if blk.Kind != docx.BlockParagraph || blk.Paragraph == nil || !blk.Paragraph.HasDrawing {
			continue
		}
		p := blk.Paragraph
		// Check whether this drawing paragraph already carries a caption directly or inside a grouped <w:txbxContent>.
		inlineCaption := tryParseCaption(p, ad.BlockChap[i], "figure", true, cfg.Figures.CaptionStyle)
		txbxCaption := findDrawingTextBoxCaption(p, ad.BlockChap[i], cfg.Figures.CaptionStyle)
		// Skip inline icons/symbols embedded inside ordinary prose paragraphs, and skip prose paragraphs
		// that merely carry a floating <wp:anchor> image anchored to them (not a standalone figure paragraph).
		pTrimmed := normSpaces(strings.TrimSpace(p.Text))
		if inlineCaption == nil && txbxCaption == nil {
			if (p.HasFloatingDrawing && pTrimmed != "" && hasLettersOrDigits(pTrimmed)) ||
				(pTrimmed != "" && !strings.Contains(p.Text, "\n") && utf8.RuneCountInString(pTrimmed) > 30) {
				continue
			}
		}
		ad.BlockZone[i] = ZoneFigures
		ad.ParaZone[p.Index] = ZoneFigures

		// Composite figure: consecutive drawing paragraphs on the same page immediately followed by another drawing paragraph share the final caption.
		if inlineCaption == nil && txbxCaption == nil && !p.HasInlinePageBreak {
			if nextIdx := nextNonEmptyParagraph(blocks, i+1, 2); nextIdx >= 0 && blocks[nextIdx].Paragraph.HasDrawing && !blocks[nextIdx].Paragraph.StartsNewPage() {
				continue
			}
		}

		fig := &FigureInfo{
			ObjectPara: p,
			Chapter:    ad.BlockChap[i],
			BlockIndex: i,
		}
		// Case 1: Drawing and caption live in the same paragraph (inline image + caption) or inside a grouped drawing text box.
		if inlineCaption != nil {
			fig.Caption = inlineCaption
			claimed[i] = true
			ad.BlockZone[i] = ZoneCaptions
			ad.ParaZone[p.Index] = ZoneCaptions
		} else if txbxCaption != nil {
			fig.Caption = txbxCaption
			claimed[i] = true
		} else if capIdx := nextNonEmptyParagraph(blocks, i+1, 2); capIdx >= 0 && !claimed[capIdx] {
			// Case 2: Look below (skipping at most 1 empty paragraph) for figure caption,
			// or allow GOST §6.5.7 explanatory legend lines ("1 — датчик; 2 — контроллер") between drawing and caption.
			if cp := tryParseCaption(blocks[capIdx].Paragraph, ad.BlockChap[capIdx], "figure", true, cfg.Figures.CaptionStyle); cp != nil {
				if figWantAbove {
					cp.MisplacedPosition = true
				}
				fig.Caption = cp
				claimed[capIdx] = true
				ad.BlockZone[capIdx] = ZoneCaptions
				ad.ParaZone[blocks[capIdx].Paragraph.Index] = ZoneCaptions
			} else if isLikelyFigureLegendLine(blocks[capIdx].Paragraph) {
				legendIndices := []int{capIdx}
				for scan := capIdx + 1; scan < n && len(legendIndices) <= 4; scan++ {
					if blocks[scan].Kind != docx.BlockParagraph || blocks[scan].Paragraph == nil {
						break
					}
					sp := blocks[scan].Paragraph
					if sp.IsEmpty() {
						continue
					}
					if claimed[scan] {
						break
					}
					if cp := tryParseCaption(sp, ad.BlockChap[scan], "figure", true, cfg.Figures.CaptionStyle); cp != nil {
						if figWantAbove {
							cp.MisplacedPosition = true
						}
						fig.Caption = cp
						claimed[scan] = true
						ad.BlockZone[scan] = ZoneCaptions
						ad.ParaZone[sp.Index] = ZoneCaptions
						for _, li := range legendIndices {
							claimed[li] = true
							ad.BlockZone[li] = ZoneFigures
							ad.ParaZone[blocks[li].Paragraph.Index] = ZoneFigures
						}
						break
					}
					if !isLikelyFigureLegendLine(sp) {
						break
					}
					legendIndices = append(legendIndices, scan)
				}
			}
		}
		// Case 3: Look above (if caption was placed above the image instead of below, or profile expects "above").
		if fig.Caption == nil {
			if capIdx := prevNonEmptyParagraph(blocks, i-1, 2); capIdx >= 0 && !claimed[capIdx] {
				if cp := tryParseCaption(blocks[capIdx].Paragraph, ad.BlockChap[capIdx], "figure", true, cfg.Figures.CaptionStyle); cp != nil {
					if !figWantAbove {
						cp.MisplacedPosition = true
					}
					fig.Caption = cp
					claimed[capIdx] = true
					ad.BlockZone[capIdx] = ZoneCaptions
					ad.ParaZone[blocks[capIdx].Paragraph.Index] = ZoneCaptions
				}
			}
		}
		ad.Figures = append(ad.Figures, fig)
	}

	// C. Identify listings (caption "Листинг ..." or "Продолжение Листинга ..." + code paragraphs or 1-column/2-column code table).
	monoFonts := buildCodeFontSet(cfg.Listings.CodeStyle.AllowedFontFamilies)
	lstWantBelow := strings.EqualFold(cfg.Listings.CaptionStyle.Position, "below")
	attachListingBodyBelow := func(lst *ListingInfo, startIdx int) bool {
		nextIdx := nextNonEmptyBlock(blocks, startIdx, 2)
		if nextIdx < 0 || claimed[nextIdx] {
			return false
		}
		nb := blocks[nextIdx]
		if nb.Kind == docx.BlockTable && nb.Table != nil && (isSingleColumnTable(nb.Table) || isCodeTable(nb.Table, monoFonts)) {
			lst.CodeTable = nb.Table
			claimed[nextIdx] = true
			ad.BlockZone[nextIdx] = ZoneListings
			return true
		} else if nb.Kind == docx.BlockParagraph && nb.Paragraph != nil {
			for j := nextIdx; j < n; j++ {
				if blocks[j].Kind != docx.BlockParagraph || blocks[j].Paragraph == nil {
					break
				}
				if ad.BlockZone[j] != ZoneBodyText {
					break
				}
				cand := blocks[j].Paragraph
				if cand.IsEmpty() {
					// Allow a single blank line inside code only if next line is still a code paragraph.
					if j+1 < n && blocks[j+1].Kind == docx.BlockParagraph && blocks[j+1].Paragraph != nil && isLikelyCodeParagraph(blocks[j+1].Paragraph, monoFonts) {
						continue
					}
					break
				}
				if !isLikelyCodeParagraph(cand, monoFonts) {
					break
				}
				lst.CodeParas = append(lst.CodeParas, cand)
				claimed[j] = true
				ad.BlockZone[j] = ZoneListings
				ad.ParaZone[cand.Index] = ZoneListings
			}
			return len(lst.CodeParas) > 0
		}
		return false
	}
	attachListingBodyAbove := func(lst *ListingInfo, startIdx int) bool {
		prevIdx := prevNonEmptyBlock(blocks, startIdx, 2)
		if prevIdx < 0 || claimed[prevIdx] {
			return false
		}
		pb := blocks[prevIdx]
		if pb.Kind == docx.BlockTable && pb.Table != nil && (isSingleColumnTable(pb.Table) || isCodeTable(pb.Table, monoFonts)) {
			lst.CodeTable = pb.Table
			claimed[prevIdx] = true
			ad.BlockZone[prevIdx] = ZoneListings
			return true
		}
		if pb.Kind == docx.BlockParagraph && pb.Paragraph != nil && ad.BlockZone[prevIdx] == ZoneBodyText && isLikelyCodeParagraph(pb.Paragraph, monoFonts) {
			var rev []*docx.Paragraph
			for j := prevIdx; j >= 0; j-- {
				if blocks[j].Kind != docx.BlockParagraph || blocks[j].Paragraph == nil || claimed[j] {
					break
				}
				if ad.BlockZone[j] != ZoneBodyText {
					break
				}
				cand := blocks[j].Paragraph
				if cand.IsEmpty() {
					if j-1 >= 0 && blocks[j-1].Kind == docx.BlockParagraph && blocks[j-1].Paragraph != nil && isLikelyCodeParagraph(blocks[j-1].Paragraph, monoFonts) {
						continue
					}
					break
				}
				if !isLikelyCodeParagraph(cand, monoFonts) {
					break
				}
				rev = append(rev, cand)
				claimed[j] = true
				ad.BlockZone[j] = ZoneListings
				ad.ParaZone[cand.Index] = ZoneListings
			}
			for l, r := 0, len(rev)-1; l < r; l, r = l+1, r-1 {
				rev[l], rev[r] = rev[r], rev[l]
			}
			lst.CodeParas = rev
			return len(lst.CodeParas) > 0
		}
		return false
	}
	for i, blk := range blocks {
		if ad.BlockZone[i] == ZoneTitlePage || ad.BlockZone[i] == ZoneTOC || claimed[i] {
			continue
		}
		if blk.Kind == docx.BlockParagraph && blk.Paragraph != nil {
			trimmed := normSpaces(strings.TrimSpace(blk.Paragraph.Text))
			if cp := tryParseCaption(blk.Paragraph, ad.BlockChap[i], "listing", false, cfg.Listings.CaptionStyle); cp != nil {
				claimed[i] = true
				ad.BlockZone[i] = ZoneCaptions
				ad.ParaZone[blk.Paragraph.Index] = ZoneCaptions

				lst := &ListingInfo{
					Caption:    cp,
					Chapter:    ad.BlockChap[i],
					BlockIndex: i,
				}
				if lstWantBelow {
					if !attachListingBodyAbove(lst, i-1) {
						if attachListingBodyBelow(lst, i+1) {
							cp.MisplacedPosition = true
						}
					}
				} else {
					if !attachListingBodyBelow(lst, i+1) {
						if attachListingBodyAbove(lst, i-1) {
							cp.MisplacedPosition = true
						}
					}
				}
				ad.Listings = append(ad.Listings, lst)
			} else if reListingContinuation.MatchString(trimmed) {
				claimed[i] = true
				ad.BlockZone[i] = ZoneCaptions
				ad.ParaZone[blk.Paragraph.Index] = ZoneCaptions

				lst := &ListingInfo{
					ContinuationPara: blk.Paragraph,
					IsContinuation:   true,
					Chapter:          ad.BlockChap[i],
					BlockIndex:       i,
				}
				attachListingBodyBelow(lst, i+1)
				ad.Listings = append(ad.Listings, lst)
			}
		}
	}

	// D. Identify data tables + caption or continuation above (ignoring layout tables / already claimed formula & listing tables).
	ignoreTableZones := make(map[Zone]bool)
	for _, z := range cfg.Tables.Detection.IgnoreZones {
		ignoreTableZones[Zone(z)] = true
	}
	tblWantBelow := strings.EqualFold(cfg.Tables.CaptionStyle.Position, "below")
	for i, blk := range blocks {
		if blk.Kind != docx.BlockTable || blk.Table == nil || claimed[i] {
			continue
		}
		if ignoreTableZones[ad.BlockZone[i]] || ad.BlockZone[i] == ZoneTitlePage {
			continue
		}
		if cfg.Tables.Detection.IgnoreBorderlessLayoutTables && blk.Table.IsBorderlessLayout {
			continue
		}
		ti := &TableInfo{
			Table:      blk.Table,
			Chapter:    ad.BlockChap[i],
			BlockIndex: i,
		}
		// Look above (skipping at most 1 empty paragraph) for table caption or continuation label ("Продолжение таблицы N").
		if capIdx := prevNonEmptyParagraph(blocks, i-1, 2); capIdx >= 0 && !claimed[capIdx] {
			candPara := blocks[capIdx].Paragraph
			candTrimmed := normSpaces(strings.TrimSpace(candPara.Text))
			if reTableContinuation.MatchString(candTrimmed) {
				ti.IsContinuation = true
				ti.ContinuationPara = candPara
				claimed[capIdx] = true
				ad.BlockZone[capIdx] = ZoneCaptions
				ad.ParaZone[candPara.Index] = ZoneCaptions
			} else if cp := tryParseCaption(candPara, ad.BlockChap[capIdx], "table", true, cfg.Tables.CaptionStyle); cp != nil {
				if tblWantBelow {
					cp.MisplacedPosition = true
				}
				ti.Caption = cp
				claimed[capIdx] = true
				ad.BlockZone[capIdx] = ZoneCaptions
				ad.ParaZone[candPara.Index] = ZoneCaptions
			}
		}
		// Fallback: if caption was mistakenly placed below the table, pair it and flag MisplacedPosition.
		if ti.Caption == nil && !ti.IsContinuation {
			if capIdx := nextNonEmptyParagraph(blocks, i+1, 2); capIdx >= 0 && !claimed[capIdx] {
				if cp := tryParseCaption(blocks[capIdx].Paragraph, ad.BlockChap[capIdx], "table", true, cfg.Tables.CaptionStyle); cp != nil {
					if !tblWantBelow {
						cp.MisplacedPosition = true
					}
					ti.Caption = cp
					claimed[capIdx] = true
					ad.BlockZone[capIdx] = ZoneCaptions
					ad.ParaZone[blocks[capIdx].Paragraph.Index] = ZoneCaptions
				}
			}
		}
		ad.Tables = append(ad.Tables, ti)
	}

	// E. Also catch standalone figure/table captions or continuations that weren't paired with a drawing/table
	// (e.g. drawing inside a table or misplaced caption) so they aren't checked as body_text.
	for i, blk := range blocks {
		if claimed[i] || blk.Kind != docx.BlockParagraph || blk.Paragraph == nil {
			continue
		}
		if ad.BlockZone[i] != ZoneBodyText {
			continue
		}
		trimmed := normSpaces(strings.TrimSpace(blk.Paragraph.Text))
		if reTableContinuation.MatchString(trimmed) || reListingContinuation.MatchString(trimmed) {
			claimed[i] = true
			ad.BlockZone[i] = ZoneCaptions
			ad.ParaZone[blk.Paragraph.Index] = ZoneCaptions
			continue
		}
		if cp := tryParseCaption(blk.Paragraph, ad.BlockChap[i], "figure", false, cfg.Figures.CaptionStyle); cp != nil {
			claimed[i] = true
			ad.BlockZone[i] = ZoneCaptions
			ad.ParaZone[blk.Paragraph.Index] = ZoneCaptions
			ad.Figures = append(ad.Figures, &FigureInfo{
				Caption:    cp,
				Chapter:    ad.BlockChap[i],
				BlockIndex: i,
			})
		} else if cp := tryParseCaption(blk.Paragraph, ad.BlockChap[i], "table", false, cfg.Tables.CaptionStyle); cp != nil {
			claimed[i] = true
			ad.BlockZone[i] = ZoneCaptions
			ad.ParaZone[blk.Paragraph.Index] = ZoneCaptions
		}
	}

	// F. Identify list items and group contiguous lists (only within body_text).
	var curGroup *ListGroupInfo
	for i, blk := range blocks {
		if blk.Kind != docx.BlockParagraph || blk.Paragraph == nil {
			curGroup = nil
			continue
		}
		p := blk.Paragraph
		if ad.BlockZone[i] != ZoneBodyText {
			curGroup = nil
			continue
		}
		if p.IsEmpty() {
			// Keep a Word numbered/bulleted list group continuous across a single blank line if the next item shares the same NumID.
			if curGroup != nil && len(curGroup.Items) > 0 && curGroup.Items[len(curGroup.Items)-1].IsWordList && i+1 < n {
				if nb := blocks[i+1]; nb.Kind == docx.BlockParagraph && nb.Paragraph != nil && ad.BlockZone[i+1] == ZoneBodyText &&
					nb.Paragraph.List != nil && curGroup.Items[len(curGroup.Items)-1].Paragraph.List != nil &&
					nb.Paragraph.List.NumID == curGroup.Items[len(curGroup.Items)-1].Paragraph.List.NumID {
					continue
				}
			}
			curGroup = nil
			continue
		}
		item := detectListItem(p)
		if item == nil {
			curGroup = nil
			continue
		}
		ad.BlockZone[i] = ZoneLists
		ad.ParaZone[p.Index] = ZoneLists

		if curGroup == nil {
			var intro *docx.Paragraph
			if prevIdx := prevNonEmptyParagraph(blocks, i-1, 2); prevIdx >= 0 && blocks[prevIdx].Kind == docx.BlockParagraph {
				if ad.BlockZone[prevIdx] == ZoneBodyText {
					intro = blocks[prevIdx].Paragraph
				}
			}
			curGroup = &ListGroupInfo{
				IntroPara: intro,
				Chapter:   ad.BlockChap[i],
			}
			ad.ListGroups = append(ad.ListGroups, curGroup)
		} else if !item.IsWordList && len(curGroup.Items) > 0 {
			// Infer nesting level for manual text sub-lists (larger indent or marker switch after ":" lead-in).
			prev := curGroup.Items[len(curGroup.Items)-1]
			prevText := strings.TrimSpace(prev.Paragraph.Text)
			if item.VisualIndent > prev.VisualIndent+0.35 ||
				(strings.HasSuffix(prevText, ":") && (item.IsOrdered != prev.IsOrdered || item.OrderedKind != prev.OrderedKind)) {
				item.Level = prev.Level + 1
			} else if prev.Level > 0 && item.VisualIndent >= prev.VisualIndent-0.15 &&
				item.IsOrdered == prev.IsOrdered && item.OrderedKind == prev.OrderedKind {
				item.Level = prev.Level
			}
		}
		curGroup.Items = append(curGroup.Items, item)
	}

	// Populate active section / appendix context on all parsed captions for per_section/appendix consistency checks.
	setCaptionContext := func(cp *ParsedCaption) {
		if cp == nil || cp.Paragraph == nil {
			return
		}
		bi := cp.Paragraph.BlockIndex
		cp.CurrentSectionNum = ad.BlockSectionNum[bi]
		cp.CurrentAppendixLet = ad.BlockAppendixLet[bi]
	}
	for _, fig := range ad.Figures {
		setCaptionContext(fig.Caption)
	}
	for _, tbl := range ad.Tables {
		setCaptionContext(tbl.Caption)
	}
	for _, lst := range ad.Listings {
		setCaptionContext(lst.Caption)
	}
}

func extractCrossReferences(ad *AnalyzedDocument, cfg *ProfileConfig) {
	isForbiddenAbbr := func(kw string, configured []string, defaults ...string) bool {
		if len(configured) > 0 {
			return containsStr(configured, kw)
		}
		for _, d := range defaults {
			if strings.EqualFold(kw, d) {
				return true
			}
		}
		return false
	}

	scanParagraph := func(p *docx.Paragraph, blockIdx int, chap *string) {
		if p == nil {
			return
		}
		txt := normSpaces(strings.TrimSpace(p.Text))
		if txt == "" {
			return
		}
		hasWordRef := hasFieldKind(p, "REF") || hasFieldKind(p, "PAGEREF")

		for _, m := range reXRefFigure.FindAllStringSubmatch(txt, -1) {
			kw := strings.ToLower(m[1])
			abbr := ""
			if isForbiddenAbbr(kw, cfg.CrossReferences.Figures.ForbiddenAbbreviations, "рис.", "рис") {
				abbr = m[1]
			}
			for idx, tgt := range expandObjectNumbers(m[2]) {
				itemAbbr := ""
				if idx == 0 {
					itemAbbr = abbr
				}
				ad.CrossRefs = append(ad.CrossRefs, &CrossRefInfo{
					Kind:         XRefFigure,
					Target:       tgt,
					RawText:      strings.TrimSpace(m[0]),
					Abbreviation: itemAbbr,
					HasWordRef:   hasWordRef,
					Paragraph:    p,
					BlockIndex:   blockIdx,
					Chapter:      chap,
				})
			}
		}

		for _, m := range reXRefTable.FindAllStringSubmatch(txt, -1) {
			kw := strings.ToLower(m[1])
			abbr := ""
			if isForbiddenAbbr(kw, cfg.CrossReferences.Tables.ForbiddenAbbreviations, "табл.", "табл") {
				abbr = m[1]
			}
			for idx, tgt := range expandObjectNumbers(m[2]) {
				itemAbbr := ""
				if idx == 0 {
					itemAbbr = abbr
				}
				ad.CrossRefs = append(ad.CrossRefs, &CrossRefInfo{
					Kind:         XRefTable,
					Target:       tgt,
					RawText:      strings.TrimSpace(m[0]),
					Abbreviation: itemAbbr,
					HasWordRef:   hasWordRef,
					Paragraph:    p,
					BlockIndex:   blockIdx,
					Chapter:      chap,
				})
			}
		}

		for _, m := range reXRefListing.FindAllStringSubmatch(txt, -1) {
			kw := strings.ToLower(m[1])
			// Avoid false positives on Russian word "лист 1" (Excel sheet / drawing sheet) when not abbreviated with a dot.
			if kw == "лист" && (len(ad.Listings) == 0 || reSheetListContext.MatchString(txt)) {
				continue
			}
			abbr := ""
			if isForbiddenAbbr(kw, cfg.CrossReferences.Listings.ForbiddenAbbreviations, "лист.", "лист") {
				abbr = m[1]
			}
			for idx, tgt := range expandObjectNumbers(m[2]) {
				itemAbbr := ""
				if idx == 0 {
					itemAbbr = abbr
				}
				ad.CrossRefs = append(ad.CrossRefs, &CrossRefInfo{
					Kind:         XRefListing,
					Target:       tgt,
					RawText:      strings.TrimSpace(m[0]),
					Abbreviation: itemAbbr,
					HasWordRef:   hasWordRef,
					Paragraph:    p,
					BlockIndex:   blockIdx,
					Chapter:      chap,
				})
			}
		}

		for _, idx := range reXRefAppendix.FindAllStringSubmatchIndex(txt, -1) {
			rawMatch := strings.TrimSpace(txt[idx[0]:idx[1]])
			kwRaw := txt[idx[2]:idx[3]]
			lettersRaw := txt[idx[4]:idx[5]]
			kw := strings.ToLower(strings.TrimLeft(kwRaw, "(«\"["))
			// Avoid false positives on Russian IT prose like "мобильное приложение А. С. Иванова" or "разработанное приложение X".
			if reInitialsAfterLetter.MatchString(txt[idx[5]:]) {
				continue
			}
			if !strings.HasPrefix(kw, "прил.") && kw != "прил" && reSoftwareAppBeforeCtx.MatchString(txt[:idx[2]]) {
				continue
			}
			abbr := ""
			if isForbiddenAbbr(kw, cfg.CrossReferences.Appendices.ForbiddenAbbreviations, "прил.", "прил") {
				abbr = kwRaw
			}
			for kIdx, tgt := range expandAppendixLetters(lettersRaw) {
				itemAbbr := ""
				if kIdx == 0 {
					itemAbbr = abbr
				}
				ad.CrossRefs = append(ad.CrossRefs, &CrossRefInfo{
					Kind:         XRefAppendix,
					Target:       tgt,
					RawText:      rawMatch,
					Abbreviation: itemAbbr,
					HasWordRef:   hasWordRef,
					Paragraph:    p,
					BlockIndex:   blockIdx,
					Chapter:      chap,
				})
			}
		}

		for _, idx := range reXRefSection.FindAllStringSubmatchIndex(txt, -1) {
			fullMatch := txt[idx[0]:idx[1]]
			target := strings.TrimSpace(txt[idx[2]:idx[3]])
			// Skip legal/standard/external references such as "пункте 1 настоящей статьи", "п. 2 ст. 15",
			// "ГОСТ 7.32 (п. 6.1.1)", or "согласно требованиям ГОСТ 7.32-2017 к таблицам (п. 6.6.3)".
			before := txt[:idx[0]]
			if reLegalSectionContext.MatchString(txt[idx[3]:]) || reExternalSecBeforeCtx.MatchString(before) || hasExternalStandardInSentence(before) {
				continue
			}
			// Skip UI/console menu references like "при вводе пункта 6 выведена ошибка меню" or "при выборе пункта 3".
			lowMatch := strings.ToLower(strings.TrimSpace(fullMatch))
			if strings.HasPrefix(lowMatch, "пункт") && (reMenuItemBeforeCtx.MatchString(before) || reMenuWordInContext.MatchString(txt)) {
				continue
			}
			ad.CrossRefs = append(ad.CrossRefs, &CrossRefInfo{
				Kind:       XRefSection,
				Target:     target,
				RawText:    strings.TrimSpace(fullMatch),
				HasWordRef: hasWordRef,
				Paragraph:  p,
				BlockIndex: blockIdx,
				Chapter:    chap,
			})
		}

		for _, m := range reXRefFormula.FindAllStringSubmatch(txt, -1) {
			for _, item := range expandFormulaRefs(m[1]) {
				ad.CrossRefs = append(ad.CrossRefs, &CrossRefInfo{
					Kind:          XRefFormula,
					Target:        item.target,
					RawText:       strings.TrimSpace(m[0]),
					RoundBrackets: item.inParens,
					HasWordRef:    hasWordRef,
					Paragraph:     p,
					BlockIndex:    blockIdx,
					Chapter:       chap,
				})
			}
		}

		for _, idx := range reSquareCite.FindAllStringSubmatchIndex(txt, -1) {
			// Skip programming array indexing like arr[1], dp[1, 2], x_1[3].
			if idx[0] > 0 {
				prevRune, _ := utf8.DecodeLastRuneInString(txt[:idx[0]])
				if unicode.In(prevRune, unicode.Latin) || unicode.IsDigit(prevRune) || prevRune == '_' {
					continue
				}
			}
			// Skip mathematical intervals/matrices/vectors/HTTP codes like "вектор признаков [1, 0, 1]", "HTTP-код [200]".
			if reMathIntervalBefore.MatchString(txt[:idx[0]]) {
				continue
			}
			inner := txt[idx[2]:idx[3]]
			targets := expandCitationNumbers(inner)
			if len(targets) > 0 {
				ad.CrossRefs = append(ad.CrossRefs, &CrossRefInfo{
					Kind:       XRefCitation,
					Target:     inner,
					Targets:    targets,
					RawText:    txt[idx[0]:idx[1]],
					Paragraph:  p,
					BlockIndex: blockIdx,
					Chapter:    chap,
				})
			}
		}

		for _, m := range reRoundCiteHint.FindAllStringSubmatch(txt, -1) {
			targets := expandCitationNumbers(m[1])
			// Skip 4-digit publication years like "по данным (2024)".
			filtered := targets[:0]
			for _, t := range targets {
				if n, err := strconv.Atoi(t); err == nil && (n < 1900 || n > 2100) {
					filtered = append(filtered, t)
				}
			}
			if len(filtered) > 0 {
				ad.CrossRefs = append(ad.CrossRefs, &CrossRefInfo{
					Kind:          XRefCitation,
					Target:        m[1],
					Targets:       filtered,
					RawText:       m[0],
					RoundBrackets: true,
					Paragraph:     p,
					BlockIndex:    blockIdx,
					Chapter:       chap,
				})
			}
		}
	}

	scanCitationsOnly := func(p *docx.Paragraph, blockIdx int, chap *string) {
		if p == nil {
			return
		}
		txt := normSpaces(strings.TrimSpace(p.Text))
		if txt == "" {
			return
		}
		for _, idx := range reSquareCite.FindAllStringSubmatchIndex(txt, -1) {
			if idx[0] > 0 {
				prevRune, _ := utf8.DecodeLastRuneInString(txt[:idx[0]])
				if unicode.In(prevRune, unicode.Latin) || unicode.IsDigit(prevRune) || prevRune == '_' {
					continue
				}
			}
			if reMathIntervalBefore.MatchString(txt[:idx[0]]) {
				continue
			}
			inner := txt[idx[2]:idx[3]]
			targets := expandCitationNumbers(inner)
			if len(targets) > 0 {
				ad.CrossRefs = append(ad.CrossRefs, &CrossRefInfo{
					Kind:       XRefCitation,
					Target:     inner,
					Targets:    targets,
					RawText:    txt[idx[0]:idx[1]],
					Paragraph:  p,
					BlockIndex: blockIdx,
					Chapter:    chap,
				})
			}
		}
	}

	for i, blk := range ad.Doc.Blocks {
		z := ad.BlockZone[i]
		if z == ZoneTitlePage || z == ZoneTOC || z == ZoneHeadings || z == ZoneReferences || z == ZoneListings {
			continue
		}
		chap := ad.BlockChap[i]
		if z == ZoneCaptions {
			if blk.Kind == docx.BlockParagraph && blk.Paragraph != nil {
				scanCitationsOnly(blk.Paragraph, i, chap)
			}
			continue
		}
		if blk.Kind == docx.BlockParagraph && blk.Paragraph != nil {
			scanParagraph(blk.Paragraph, i, chap)
		} else if blk.Kind == docx.BlockTable && blk.Table != nil && !blk.Table.IsBorderlessLayout {
			for _, row := range blk.Table.Rows {
				for _, cell := range row.Cells {
					for _, cp := range cell.Paragraphs {
						scanParagraph(cp, i, chap)
					}
				}
			}
		}
	}
}

// --- Helper functions ---

func normSpaces(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\u00a0', '\u202f', '\u2009', '\u2007', '\u2002', '\u2003':
			return ' '
		case '\u2011':
			return '-'
		default:
			return r
		}
	}, s)
}

func normTitle(s string) string {
	s = strings.ToUpper(strings.TrimSpace(normSpaces(s)))
	s = strings.ReplaceAll(s, "Ё", "Е")
	return strings.Join(strings.Fields(s), " ")
}

func hasFieldKind(p *docx.Paragraph, kind string) bool {
	for _, f := range p.Fields {
		if f.Kind == kind {
			return true
		}
	}
	return false
}

func isTOCStyle(styleID string) bool {
	low := strings.ToLower(styleID)
	return strings.HasPrefix(low, "toc") || strings.Contains(low, "оглавлен")
}

func isLikelyAbstractKeywords(p *docx.Paragraph, trimmed string) bool {
	if trimmed == "" || utf8.RuneCountInString(trimmed) > 400 {
		return false
	}
	// Keywords line is comma-separated and mostly uppercase (or styled AllCaps, or starts with "КЛЮЧЕВЫЕ СЛОВА").
	if strings.Contains(strings.ToUpper(trimmed), "КЛЮЧЕВЫЕ СЛОВА") {
		return true
	}
	parts := strings.Split(trimmed, ",")
	if len(parts) < 3 {
		return false
	}
	upperCount, letterCount := 0, 0
	for _, r := range trimmed {
		if unicode.IsLetter(r) {
			letterCount++
			if unicode.IsUpper(r) {
				upperCount++
			}
		}
	}
	if letterCount < 10 {
		return false
	}
	if p != nil && isParagraphAllCapsStyled(p) {
		return true
	}
	return float64(upperCount)/float64(letterCount) >= 0.75
}

func effectiveHeadingText(p *docx.Paragraph) (string, bool) {
	trimmed := normSpaces(strings.TrimSpace(p.Text))
	if trimmed == "" || p.HasDrawing || p.HasMath {
		return "", false
	}
	if p.List != nil {
		// Allow Word auto-numbered headings (Heading style or explicit OutlineLevel + ordered numbering).
		if p.List.IsOrdered && (isHeadingStyle(p.StyleID, p.StyleName) || p.OutlineLevel != nil) {
			marker := strings.TrimSpace(p.List.MarkerText)
			if marker != "" {
				return marker + " " + trimmed, true
			}
		}
		return "", false
	}
	return trimmed, true
}

func isAbstractLabelOnTitlePage(blocks []docx.Block, idx int) bool {
	if idx < 0 || idx >= len(blocks) || blocks[idx].Paragraph == nil {
		return false
	}
	p := blocks[idx].Paragraph
	if p.StartsNewPage() || p.SectionIndex > 0 {
		return false
	}
	if idx > 0 {
		prev := blocks[idx-1]
		if prev.Kind == docx.BlockParagraph && prev.Paragraph != nil && prev.Paragraph.HasInlinePageBreak {
			return false
		}
	}
	// If title-page metadata ("по дисциплине", "Выполнил", "Проверил", "Руководитель", etc.)
	// appears within the next 12 non-empty blocks on the same page, this "РЕФЕРАТ" is the work type label on the cover page.
	nonEmptySeen := 0
	for j := idx + 1; j < len(blocks) && nonEmptySeen < 12; j++ {
		if blocks[j].Kind == docx.BlockParagraph && blocks[j].Paragraph != nil {
			np := blocks[j].Paragraph
			if np.StartsNewPage() || np.SectionIndex > p.SectionIndex {
				break
			}
			if np.IsEmpty() {
				continue
			}
			nonEmptySeen++
			if reTitlePageMarkers.MatchString(np.Text) {
				return true
			}
		} else if blocks[j].Kind == docx.BlockTable && blocks[j].Table != nil {
			nonEmptySeen++
			for _, row := range blocks[j].Table.Rows {
				for _, cell := range row.Cells {
					if reTitlePageMarkers.MatchString(cell.Text) {
						return true
					}
				}
			}
		}
	}
	return false
}

var appendixProseVerbs = []string{
	"содержит", "представляет", "включает", "описывает", "иллюстрирует",
	"приводит", "показывает", "дает", "даёт", "имеет", "является", "служит",
	"посвящено", "раскрывает", "демонстрирует", "отражает",
}

func isLikelyAppendixHeading(p *docx.Paragraph, trimmed, tail, activeSection string) bool {
	if utf8.RuneCountInString(trimmed) > 180 {
		return false
	}
	tail = strings.TrimSpace(tail)
	if tail == "" {
		return true
	}
	// Multiple sentences are prose, never an appendix heading.
	if strings.Count(tail, ". ") >= 1 {
		return false
	}
	styledAsHeading := p.StartsNewPage() || p.Style.Alignment == "center" || isParagraphMostlyBold(p) || isHeadingStyle(p.StyleID, p.StyleName) || p.OutlineLevel != nil
	lowTail := strings.ToLower(tail)
	for _, v := range appendixProseVerbs {
		if strings.HasPrefix(lowTail, v+" ") || lowTail == v {
			if !styledAsHeading {
				return false
			}
		}
	}
	// Inside main body / introduction, a normal non-heading sentence starting with "Приложение А ..." is prose.
	if !styledAsHeading && strings.HasSuffix(tail, ".") {
		return false
	}
	if !styledAsHeading && (activeSection == "introduction" || activeSection == "main_body") {
		return false
	}
	return true
}

var measurementUnits = map[string]bool{
	"раз": true, "раза": true, "год": true, "года": true, "лет": true, "г": true, "гг": true,
	"секунд": true, "секунды": true, "сек": true, "с": true, "мс": true, "мин": true, "минут": true, "ч": true, "часов": true, "дней": true, "дн": true,
	"мм": true, "см": true, "м": true, "км": true, "кг": true, "т": true, "л": true, "мл": true,
	"руб": true, "тыс": true, "млн": true, "млрд": true,
	"кб": true, "мб": true, "гб": true, "тб": true, "бит": true, "байт": true, "ггц": true, "мгц": true, "квт": true, "вт": true,
	"человек": true, "человека": true, "пользователей": true, "процентов": true, "процента": true, "балла": true, "баллов": true,
	"января": true, "февраля": true, "марта": true, "апреля": true, "мая": true, "июня": true,
	"июля": true, "августа": true, "сентября": true, "октября": true, "ноября": true, "декабря": true,
}

func isLikelySectionHeading(p *docx.Paragraph) bool {
	trimmed, ok := effectiveHeadingText(p)
	if !ok {
		return false
	}
	if utf8.RuneCountInString(trimmed) > 220 {
		return false
	}
	// List lead-ins or legal clauses ending with ':' are not section headings.
	if strings.HasSuffix(trimmed, ":") {
		return false
	}
	if m := reChapterWordHeading.FindStringSubmatch(trimmed); len(m) > 0 {
		title := strings.TrimSpace(m[4])
		if title == "" {
			return false
		}
		firstRune, _ := utf8.DecodeRuneInString(title)
		if !unicode.IsLetter(firstRune) || strings.Count(title, ". ") >= 2 {
			return false
		}
		return true
	}
	m := reSectionHeading.FindStringSubmatch(trimmed)
	if len(m) == 0 {
		return false
	}
	numStr := m[1]
	hasDot := m[2] == "."
	title := strings.TrimSpace(m[3])
	if title == "" {
		return false
	}
	// First word of title should start with a letter (not a year/dimension like "2026 г.").
	firstRune, _ := utf8.DecodeRuneInString(title)
	if !unicode.IsLetter(firstRune) {
		return false
	}
	parts := strings.Split(numStr, ".")
	firstNum, err := strconv.Atoi(parts[0])
	if err != nil || firstNum <= 0 || firstNum > 50 {
		return false
	}
	styledAsHeading := p.OutlineLevel != nil || isHeadingStyle(p.StyleID, p.StyleName) || isParagraphMostlyBold(p)

	// Reject prose sentences starting with a number + unit/month or count + hyphenated tech acronym
	// (e.g. "2.5 раза быстрее...", "15 июня проведено...", "3 человека...", "2 HTTP-запроса выполняются параллельно").
	firstRawWord := strings.TrimRight(strings.Fields(title)[0], ".,;:!?")
	firstWord := strings.ToLower(firstRawWord)
	if !styledAsHeading && (measurementUnits[firstWord] || (len(parts) == 1 && reAcronymHyphenWord.MatchString(firstRawWord))) {
		return false
	}
	// If there was no space after the dot ("1.Правила..."), require uppercase first letter and heading/bold styling.
	if hasDot && strings.HasPrefix(trimmed, numStr+"."+title) {
		if !unicode.IsUpper(firstRune) || !styledAsHeading {
			return false
		}
	}
	// Exclude "1. ..." if it looks like a plain sentence list item rather than a heading.
	if !strings.Contains(numStr, ".") && hasDot && !styledAsHeading {
		return false
	}
	// Exclude unstyled single-number prose sentences ("3 модуля образуют систему.", "5 Пользователей вошли в систему.").
	if !styledAsHeading {
		if !unicode.IsUpper(firstRune) {
			if len(parts) == 1 || strings.HasSuffix(title, ".") || strings.HasSuffix(title, ";") || strings.HasSuffix(title, ",") {
				return false
			}
		}
		if len(parts) == 1 && (strings.HasSuffix(title, ".") || strings.HasSuffix(title, ";") || strings.HasSuffix(title, ",") || strings.HasSuffix(title, "!") || strings.HasSuffix(title, "?")) {
			return false
		}
	}
	// Exclude sentences with multiple terminal periods inside.
	if strings.Count(title, ". ") >= 2 {
		return false
	}
	return true
}

func isHeadingStyle(styleID, styleName string) bool {
	lowID := strings.ToLower(styleID)
	lowName := strings.ToLower(styleName)
	return strings.HasPrefix(lowID, "heading") || strings.HasPrefix(lowName, "heading") ||
		strings.Contains(lowID, "заголовок") || strings.Contains(lowName, "заголовок")
}

func isParagraphMostlyBold(p *docx.Paragraph) bool {
	boldChars, totalChars := 0, 0
	for _, r := range p.Runs {
		n := utf8.RuneCountInString(strings.TrimSpace(r.Text))
		if n == 0 {
			continue
		}
		totalChars += n
		if r.Style.Bold {
			boldChars += n
		}
	}
	return totalChars > 0 && float64(boldChars)/float64(totalChars) >= 0.7
}

func parseSectionHeading(p *docx.Paragraph) *SectionHeadingInfo {
	trimmed, ok := effectiveHeadingText(p)
	if !ok {
		return nil
	}
	if m := reChapterWordHeading.FindStringSubmatch(trimmed); len(m) > 0 {
		v, err := strconv.Atoi(m[2])
		if err != nil {
			return nil
		}
		return &SectionHeadingInfo{
			Paragraph:         p,
			RawNumber:         m[2],
			Numbers:           []int{v},
			Depth:             1,
			HasDotAfterNumber: m[3] == ".",
			HasWordPrefix:     true,
			Title:             strings.TrimSpace(m[4]),
		}
	}
	m := reSectionHeading.FindStringSubmatch(trimmed)
	if len(m) == 0 {
		return nil
	}
	parts := strings.Split(m[1], ".")
	nums := make([]int, 0, len(parts))
	for _, pt := range parts {
		v, err := strconv.Atoi(pt)
		if err != nil {
			return nil
		}
		nums = append(nums, v)
	}
	return &SectionHeadingInfo{
		Paragraph:         p,
		RawNumber:         m[1],
		Numbers:           nums,
		Depth:             len(nums),
		HasDotAfterNumber: m[2] == ".",
		Title:             strings.TrimSpace(m[3]),
	}
}

func parseTOCEntry(p *docx.Paragraph, chap *string) *TOCEntryInfo {
	raw := normSpaces(strings.TrimSpace(p.Text))
	entry := &TOCEntryInfo{
		Paragraph:   p,
		RawText:     raw,
		TitleText:   raw,
		IsAutoField: p.InTOCSDT || hasFieldKind(p, "PAGEREF") || hasFieldKind(p, "HYPERLINK") || hasFieldKind(p, "TOC"),
		Chapter:     chap,
	}
	if m := reTOCPageSuffix.FindStringSubmatch(raw); len(m) > 0 {
		entry.TitleText = strings.TrimSpace(m[1])
		entry.PageNumber = strings.TrimSpace(m[2])
		entry.HasPageNumber = true
	}
	hasExplicitRightTab := false
	for _, ts := range p.TabStops {
		if ts.Val == "right" {
			hasExplicitRightTab = true
			if ts.Leader == "dot" {
				entry.HasDotLeader = true
				break
			}
		}
	}
	if !entry.HasDotLeader && (strings.Contains(raw, "...") || (p.HasTab && entry.IsAutoField && !hasExplicitRightTab)) {
		entry.HasDotLeader = true
	}
	return entry
}

func findDrawingTextBoxCaption(p *docx.Paragraph, chap *string, rule CaptionStyleRule) *ParsedCaption {
	if p == nil || len(p.TextBoxParagraphs) == 0 {
		return nil
	}
	for _, tp := range p.TextBoxParagraphs {
		if cp := tryParseCaption(tp, chap, "figure", true, rule); cp != nil {
			return cp
		}
	}
	return nil
}

func tryParseCaption(p *docx.Paragraph, chap *string, kind string, adjacentToObject bool, rule CaptionStyleRule) *ParsedCaption {
	if p == nil {
		return nil
	}
	trimmed := normSpaces(strings.TrimSpace(p.Text))
	m := reCaptionPrefix.FindStringSubmatch(trimmed)
	if len(m) == 0 {
		return nil
	}
	prefix := m[1]
	lowPrefix := strings.ToLower(prefix)

	var matchKind string
	var isForbidden bool
	switch {
	case lowPrefix == "рисунок":
		matchKind = "figure"
	case strings.HasPrefix(lowPrefix, "рис"):
		matchKind = "figure"
		isForbidden = true
	case lowPrefix == "таблица":
		matchKind = "table"
	case strings.HasPrefix(lowPrefix, "табл"):
		matchKind = "table"
		isForbidden = true
	case lowPrefix == "листинг":
		matchKind = "listing"
	case strings.HasPrefix(lowPrefix, "лист"):
		matchKind = "listing"
		isForbidden = true
	default:
		return nil
	}
	if matchKind != kind {
		return nil
	}
	if !isForbidden && len(rule.ForbiddenPrefixes) > 0 && containsStr(rule.ForbiddenPrefixes, prefix) {
		isForbidden = true
	}

	numRaw := strings.ToUpper(strings.TrimSpace(m[2]))
	rest := strings.TrimSpace(m[3])

	cp := &ParsedCaption{
		Paragraph:   p,
		Prefix:      prefix,
		IsForbidden: isForbidden,
		NumberRaw:   numRaw,
		Chapter:     chap,
	}

	// Parse numbering mode ("1" vs "2.1" vs "А.1").
	if strings.Contains(numRaw, ".") {
		parts := strings.SplitN(numRaw, ".", 2)
		if secN, err := strconv.Atoi(parts[0]); err == nil {
			cp.Mode = "per_section"
			cp.SectionNum = secN
		} else {
			cp.Mode = "appendix"
			cp.AppendixLet = parts[0]
		}
		cp.SeqNum, _ = strconv.Atoi(parts[1])
	} else {
		cp.Mode = "continuous"
		cp.SeqNum, _ = strconv.Atoi(numRaw)
	}

	// Parse dash and title from remainder.
	if rest != "" {
		firstRune, size := utf8.DecodeRuneInString(rest)
		if firstRune == '—' || firstRune == '–' || firstRune == '-' || firstRune == '−' {
			cp.HasDash = true
			if firstRune == '−' {
				cp.Dash = "-"
			} else {
				cp.Dash = string(firstRune)
			}
			cp.Title = strings.TrimSpace(rest[size:])
		} else {
			// Avoid misclassifying normal prose sentences like "Рисунок 2 читается построчно: ..."
			// or "Таблица 1 показывает, что..." as captions when there is no dash.
			if !adjacentToObject {
				return nil
			}
			restNoLeadDot := strings.TrimSpace(strings.TrimPrefix(rest, "."))
			if utf8.RuneCountInString(trimmed) > 180 || strings.Contains(restNoLeadDot, ": ") || strings.Contains(restNoLeadDot, ". ") || strings.Contains(restNoLeadDot, "; ") {
				return nil
			}
			cp.Title = restNoLeadDot
		}
		cp.HasTitle = cp.Title != ""
	}

	return cp
}

func buildFormulaFromPara(p *docx.Paragraph, blockIdx int, chap *string) *FormulaInfo {
	align := p.Style.Alignment
	if p.IsMathBlock {
		// In MS Word, m:oMathPara defaults to centerGroup even when the enclosing paragraph inherits justify from Normal,
		// or uses tab stops to push "(N)" to the right margin. Respect explicit left/right on w:pPr unless m:jc says otherwise.
		if p.HasDirectAlign && (p.Style.Alignment == "left" || p.Style.Alignment == "right") && !p.HasTab {
			align = p.Style.Alignment
		} else if p.MathAlignment != "" {
			align = p.MathAlignment
		}
	}
	fi := &FormulaInfo{
		Paragraph:  p,
		Alignment:  align,
		Chapter:    chap,
		BlockIndex: blockIdx,
	}
	if m := reFormulaNumber.FindStringSubmatch(strings.TrimSpace(p.Text)); len(m) > 1 {
		fi.NumberRaw = strings.ToUpper(strings.TrimSpace(m[1]))
		fi.InParentheses = true
		fi.Mode = classifyFormulaMode(fi.NumberRaw)
	}
	return fi
}

func tryFormulaFromLayoutTable(tbl *docx.Table, blockIdx int, chap *string) *FormulaInfo {
	if len(tbl.Rows) != 1 || len(tbl.Rows[0].Cells) < 2 || len(tbl.Rows[0].Cells) > 3 {
		return nil
	}
	hasMath := false
	numRaw := ""
	align := "center"
	for _, cell := range tbl.Rows[0].Cells {
		for _, p := range cell.Paragraphs {
			if p.HasMath {
				hasMath = true
				align = p.Style.Alignment
			}
		}
		if m := reFormulaNumber.FindStringSubmatch(strings.TrimSpace(cell.Text)); len(m) > 1 {
			numRaw = strings.ToUpper(strings.TrimSpace(m[1]))
		}
	}
	if !hasMath {
		return nil
	}
	return &FormulaInfo{
		Table:         tbl,
		NumberRaw:     numRaw,
		InParentheses: numRaw != "",
		Mode:          classifyFormulaMode(numRaw),
		Alignment:     align,
		Chapter:       chap,
		BlockIndex:    blockIdx,
	}
}

func classifyFormulaMode(numRaw string) string {
	if numRaw == "" {
		return ""
	}
	if !strings.Contains(numRaw, ".") {
		return "continuous"
	}
	parts := strings.SplitN(numRaw, ".", 2)
	if _, err := strconv.Atoi(parts[0]); err == nil {
		return "per_section"
	}
	return "appendix"
}

func isFormulaOnlyParagraph(p *docx.Paragraph) bool {
	// If the paragraph has math and very little non-math prose, treat as displayed formula.
	// Never steal figure/table/listing captions containing inline math symbols (e.g. "Рисунок 3 — Зависимость от λ").
	trimmed := normSpaces(strings.TrimSpace(p.Text))
	if trimmed == "" {
		return true
	}
	if reCaptionPrefix.MatchString(trimmed) || reTableContinuation.MatchString(trimmed) || reListingContinuation.MatchString(trimmed) {
		return false
	}
	return p.Style.Alignment == "center" && utf8.RuneCountInString(trimmed) <= 120
}

func isKeywordsLabelOnly(text string) bool {
	s := strings.TrimSpace(normSpaces(text))
	if idx := strings.Index(s, ":"); idx >= 0 && strings.Contains(strings.ToUpper(s[:idx]), "КЛЮЧЕВ") {
		return strings.TrimSpace(s[idx+1:]) == ""
	}
	return normTitle(s) == "КЛЮЧЕВЫЕ СЛОВА"
}

func isLikelyFigureLegendLine(p *docx.Paragraph) bool {
	if p == nil || p.HasDrawing || p.IsEmpty() {
		return false
	}
	t := normSpaces(strings.TrimSpace(p.Text))
	if utf8.RuneCountInString(t) > 160 {
		return false
	}
	return strings.Contains(t, "—") || strings.Contains(t, "–") || strings.Contains(t, " - ") ||
		reTextCyrillicLetter.MatchString(t) || reTextDigitParen.MatchString(t)
}

func hasExternalStandardInSentence(before string) bool {
	if idx := strings.LastIndex(before, ". "); idx >= 0 {
		before = before[idx+2:]
	}
	runes := []rune(before)
	if len(runes) > 100 {
		before = string(runes[len(runes)-100:])
	}
	return reExternalStandardWindow.MatchString(before)
}

func findFormulaExplanation(blocks []docx.Block, startIdx int) *docx.Paragraph {
	idx := nextNonEmptyParagraph(blocks, startIdx, 2)
	if idx < 0 {
		return nil
	}
	p := blocks[idx].Paragraph
	low := strings.ToLower(strings.TrimSpace(p.Text))
	if strings.HasPrefix(low, "где ") || strings.HasPrefix(low, "где:") || strings.HasPrefix(low, "где\u00a0") || low == "где" {
		return p
	}
	return nil
}

func isSingleColumnTable(tbl *docx.Table) bool {
	if len(tbl.Rows) == 0 {
		return false
	}
	for _, r := range tbl.Rows {
		if len(r.Cells) != 1 {
			return false
		}
	}
	return true
}

func isCodeTable(tbl *docx.Table, monoFonts map[string]bool) bool {
	if len(tbl.Rows) == 0 {
		return false
	}
	cols := len(tbl.Rows[0].Cells)
	if cols != 1 && cols != 2 {
		return false
	}
	monoRuns, totalRuns := 0, 0
	// For 2-column tables (line numbers | code), check if col 0 is numeric line numbers and inspect code in col 1.
	col0Numeric := cols == 2
	for _, r := range tbl.Rows {
		if len(r.Cells) != cols {
			return false
		}
		if col0Numeric {
			for _, line := range strings.Fields(r.Cells[0].Text) {
				if !reDigitsOnly.MatchString(line) {
					col0Numeric = false
					break
				}
			}
		}
		startCol := 0
		if cols == 2 && col0Numeric {
			startCol = 1
		}
		for ci := startCol; ci < len(r.Cells); ci++ {
			for _, p := range r.Cells[ci].Paragraphs {
				for _, run := range p.Runs {
					if strings.TrimSpace(run.Text) == "" {
						continue
					}
					totalRuns++
					if monoFonts[strings.ToLower(run.Style.FontFamily)] {
						monoRuns++
					}
				}
			}
		}
	}
	return totalRuns > 0 && float64(monoRuns)/float64(totalRuns) >= 0.5
}

func buildCodeFontSet(allowed []string) map[string]bool {
	fonts := map[string]bool{
		"courier new":       true,
		"courier":           true,
		"consolas":          true,
		"dejavu sans mono":  true,
		"liberation mono":   true,
		"jetbrains mono":    true,
		"fira code":         true,
		"fira mono":         true,
		"cascadia code":     true,
		"cascadia mono":     true,
		"menlo":             true,
		"monaco":            true,
		"source code pro":   true,
		"roboto mono":       true,
		"ubuntu mono":       true,
		"lucida console":    true,
		"sf mono":           true,
		"inconsolata":       true,
		"hack":              true,
		"ibm plex mono":     true,
		"pt mono":           true,
	}
	for _, f := range allowed {
		if s := strings.ToLower(strings.TrimSpace(f)); s != "" {
			fonts[s] = true
		}
	}
	return fonts
}

func isCodeStyleName(styleID, styleName string) bool {
	s := strings.ToLower(styleID + " " + styleName)
	return strings.Contains(s, "code") || strings.Contains(s, "listing") ||
		strings.Contains(s, "листинг") || strings.Contains(s, "код") ||
		strings.Contains(s, "preformatted")
}

func isLikelyCodeParagraph(p *docx.Paragraph, monoFonts map[string]bool) bool {
	if isCodeStyleName(p.StyleID, p.StyleName) {
		return true
	}
	monoChars, totalChars := 0, 0
	for _, r := range p.Runs {
		n := utf8.RuneCountInString(strings.TrimSpace(r.Text))
		if n == 0 {
			continue
		}
		totalChars += n
		if monoFonts[strings.ToLower(r.Style.FontFamily)] {
			monoChars += n
		}
	}
	return totalChars > 0 && float64(monoChars)/float64(totalChars) >= 0.5
}

func detectListItem(p *docx.Paragraph) *ListItemInfo {
	if p.List != nil {
		item := &ListItemInfo{
			Paragraph:     p,
			IsWordList:    true,
			Level:         p.List.Level,
			Marker:        p.List.MarkerText,
			IsOrdered:     p.List.IsOrdered,
			VisualIndent:  p.List.VisualIndentCM,
			HasIndentInfo: true,
		}
		if item.IsOrdered {
			item.OrderedKind, item.OrderedLetter = classifyOrderedMarker(p.List.NumFmt, p.List.LevelText, p.List.MarkerText)
		}
		return item
	}

	trimmed := normSpaces(strings.TrimSpace(p.Text))
	if m := reTextBullet.FindStringSubmatch(trimmed); len(m) > 0 {
		return &ListItemInfo{
			Paragraph:     p,
			IsWordList:    false,
			Marker:        m[1],
			IsOrdered:     false,
			VisualIndent:  p.Style.LeftIndentCM - p.Style.HangingIndentCM + p.Style.FirstLineIndentCM,
			HasIndentInfo: true,
		}
	}
	if m := reTextCyrillicLetter.FindStringSubmatch(trimmed); len(m) > 0 {
		return &ListItemInfo{
			Paragraph:     p,
			IsWordList:    false,
			Marker:        m[1] + ")",
			IsOrdered:     true,
			OrderedKind:   "cyrillic_letter_paren",
			OrderedLetter: strings.ToLower(m[1]),
			VisualIndent:  p.Style.LeftIndentCM - p.Style.HangingIndentCM + p.Style.FirstLineIndentCM,
			HasIndentInfo: true,
		}
	}
	if m := reTextLatinLetter.FindStringSubmatch(trimmed); len(m) > 0 {
		return &ListItemInfo{
			Paragraph:     p,
			IsWordList:    false,
			Marker:        m[1] + ")",
			IsOrdered:     true,
			OrderedKind:   "latin_letter_paren",
			OrderedLetter: strings.ToLower(m[1]),
			VisualIndent:  p.Style.LeftIndentCM - p.Style.HangingIndentCM + p.Style.FirstLineIndentCM,
			HasIndentInfo: true,
		}
	}
	if m := reTextDigitParen.FindStringSubmatch(trimmed); len(m) > 0 {
		return &ListItemInfo{
			Paragraph:     p,
			IsWordList:    false,
			Marker:        m[1] + ")",
			IsOrdered:     true,
			OrderedKind:   "arabic_digit_paren",
			VisualIndent:  p.Style.LeftIndentCM - p.Style.HangingIndentCM + p.Style.FirstLineIndentCM,
			HasIndentInfo: true,
		}
	}
	if m := reTextDigitDot.FindStringSubmatch(trimmed); len(m) > 0 {
		return &ListItemInfo{
			Paragraph:     p,
			IsWordList:    false,
			Marker:        m[1] + ".",
			IsOrdered:     true,
			OrderedKind:   "arabic_dot",
			VisualIndent:  p.Style.LeftIndentCM - p.Style.HangingIndentCM + p.Style.FirstLineIndentCM,
			HasIndentInfo: true,
		}
	}
	return nil
}

func classifyOrderedMarker(numFmt, lvlText, marker string) (kind string, letter string) {
	switch numFmt {
	case "russianLower":
		if strings.HasSuffix(lvlText, ")") || strings.HasSuffix(marker, ")") {
			l := strings.TrimSuffix(marker, ")")
			return "cyrillic_letter_paren", strings.ToLower(l)
		}
	case "decimal", "decimalZero":
		if strings.HasSuffix(lvlText, ")") || strings.HasSuffix(marker, ")") {
			return "arabic_digit_paren", ""
		}
		if strings.HasSuffix(lvlText, ".") || strings.HasSuffix(marker, ".") {
			return "arabic_dot", ""
		}
	}
	return "other", ""
}

func parseBibEntry(p *docx.Paragraph, chap *string) *BibEntryInfo {
	trimmed := normSpaces(strings.TrimSpace(p.Text))
	be := &BibEntryInfo{
		Paragraph: p,
		BodyText:  trimmed,
		Chapter:   chap,
	}
	if p.List != nil && p.List.IsOrdered {
		be.HasNumber = true
		if strings.HasSuffix(p.List.MarkerText, ".") && (p.List.NumFmt == "decimal" || p.List.NumFmt == "decimalZero") {
			be.Style = "arabic_dot"
			be.Number, _ = strconv.Atoi(strings.TrimSuffix(p.List.MarkerText, "."))
		} else {
			be.Style = "other"
		}
		return be
	}
	if m := reBibNumDot.FindStringSubmatch(trimmed); len(m) > 0 {
		be.HasNumber = true
		be.Style = "arabic_dot"
		be.Number, _ = strconv.Atoi(m[1])
		be.BodyText = strings.TrimSpace(m[2])
		return be
	}
	if m := reBibNumOther.FindStringSubmatch(trimmed); len(m) > 0 {
		be.HasNumber = true
		be.Style = "other"
		be.Number, _ = strconv.Atoi(m[1])
		be.BodyText = strings.TrimSpace(m[2])
		return be
	}
	return be
}

func expandCitationNumbers(expr string) []string {
	// Strip optional page/section qualifiers like ", с. 15" inside "[1, с. 15; 2, с. 20]".
	cleaned := reSquareCitePageSuffix.ReplaceAllString(expr, "")
	var out []string
	parts := strings.FieldsFunc(cleaned, func(r rune) bool { return r == ',' || r == ';' })
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		// Check range like "1-4" or "1–4"
		var sep string
		for _, dash := range []string{"–", "—", "-", "−"} {
			if strings.Contains(p, dash) {
				sep = dash
				break
			}
		}
		if sep != "" {
			bounds := strings.SplitN(p, sep, 2)
			a, err1 := strconv.Atoi(strings.TrimSpace(bounds[0]))
			b, err2 := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if err1 == nil && err2 == nil {
				if a <= 0 || b <= 0 {
					// Zero in brackets (e.g. "[0–1]") indicates a math/code range, not a citation.
					return nil
				}
				if b >= a && b-a <= 50 {
					for x := a; x <= b; x++ {
						out = append(out, strconv.Itoa(x))
					}
					continue
				}
			}
		}
		if n, err := strconv.Atoi(p); err == nil {
			if n <= 0 {
				// Zero in brackets (e.g. "[1, 0, 1]") indicates a vector/array, not a bibliography citation.
				return nil
			}
			out = append(out, strconv.Itoa(n))
		}
	}
	return out
}

var reSplitListItems = regexp.MustCompile(`\s*,\s*|\s+(?i:и)\s+`)

func expandObjectNumbers(expr string) []string {
	var out []string
	for _, part := range reSplitListItems.Split(strings.TrimSpace(expr), -1) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		var sep string
		for _, dash := range []string{"–", "—", "-", "−"} {
			if strings.Contains(part, dash) {
				sep = dash
				break
			}
		}
		if sep != "" {
			bounds := strings.SplitN(part, sep, 2)
			aStr := strings.ToUpper(strings.TrimSpace(bounds[0]))
			bStr := strings.ToUpper(strings.TrimSpace(bounds[1]))
			if expanded := expandObjectRange(aStr, bStr); len(expanded) > 0 {
				out = append(out, expanded...)
				continue
			}
		}
		out = append(out, strings.ToUpper(part))
	}
	return out
}

func expandObjectRange(aStr, bStr string) []string {
	// Continuous range: "1" .. "3"
	if a, err1 := strconv.Atoi(aStr); err1 == nil {
		if b, err2 := strconv.Atoi(bStr); err2 == nil && a > 0 && b >= a && b-a <= 30 {
			out := make([]string, 0, b-a+1)
			for x := a; x <= b; x++ {
				out = append(out, strconv.Itoa(x))
			}
			return out
		}
	}
	// Dotted range within same prefix: "2.1" .. "2.3" or "А.1" .. "А.3"
	if strings.Contains(aStr, ".") && strings.Contains(bStr, ".") {
		ap := strings.SplitN(aStr, ".", 2)
		bp := strings.SplitN(bStr, ".", 2)
		if ap[0] == bp[0] {
			a, err1 := strconv.Atoi(ap[1])
			b, err2 := strconv.Atoi(bp[1])
			if err1 == nil && err2 == nil && a > 0 && b >= a && b-a <= 30 {
				out := make([]string, 0, b-a+1)
				for x := a; x <= b; x++ {
					out = append(out, fmt.Sprintf("%s.%d", ap[0], x))
				}
				return out
			}
		}
	}
	return nil
}

func expandAppendixLetters(expr string) []string {
	var out []string
	for _, part := range reSplitListItems.Split(strings.TrimSpace(expr), -1) {
		part = strings.ToUpper(strings.TrimSpace(part))
		if part == "" {
			continue
		}
		var sep string
		for _, dash := range []string{"–", "—", "-", "−"} {
			if strings.Contains(part, dash) {
				sep = dash
				break
			}
		}
		if sep != "" {
			bounds := strings.SplitN(part, sep, 2)
			a := strings.TrimSpace(bounds[0])
			b := strings.TrimSpace(bounds[1])
			if expanded := expandAppendixLetterRange(a, b); len(expanded) > 0 {
				out = append(out, expanded...)
				continue
			}
		}
		out = append(out, part)
	}
	return out
}

func expandAppendixLetterRange(a, b string) []string {
	for _, order := range [][]string{validCyrillicAppendixOrder, validLatinAppendixOrder} {
		ia, ib := -1, -1
		for i, l := range order {
			if l == a {
				ia = i
			}
			if l == b {
				ib = i
			}
		}
		if ia >= 0 && ib >= ia && ib-ia <= 15 {
			return append([]string(nil), order[ia:ib+1]...)
		}
	}
	return nil
}

type formulaRefItem struct {
	target   string
	inParens bool
}

func expandFormulaRefs(expr string) []formulaRefItem {
	var out []formulaRefItem
	for _, part := range reSplitListItems.Split(strings.TrimSpace(expr), -1) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		var sep string
		for _, dash := range []string{"–", "—", "-", "−"} {
			if strings.Contains(part, dash) {
				sep = dash
				break
			}
		}
		if sep != "" {
			bounds := strings.SplitN(part, sep, 2)
			rawA := strings.TrimSpace(bounds[0])
			rawB := strings.TrimSpace(bounds[1])
			inParens := strings.HasPrefix(rawA, "(") && strings.HasSuffix(rawA, ")") &&
				strings.HasPrefix(rawB, "(") && strings.HasSuffix(rawB, ")")
			aClean := strings.ToUpper(strings.TrimSpace(strings.Trim(rawA, "()")))
			bClean := strings.ToUpper(strings.TrimSpace(strings.Trim(rawB, "()")))
			if expanded := expandObjectRange(aClean, bClean); len(expanded) > 0 {
				for _, t := range expanded {
					out = append(out, formulaRefItem{target: t, inParens: inParens})
				}
				continue
			}
		}
		inParens := strings.HasPrefix(part, "(") && strings.HasSuffix(part, ")")
		clean := strings.ToUpper(strings.TrimSpace(strings.Trim(part, "()")))
		if clean != "" {
			out = append(out, formulaRefItem{target: clean, inParens: inParens})
		}
	}
	return out
}

func nextNonEmptyParagraph(blocks []docx.Block, start, maxLookahead int) int {
	for i := start; i < len(blocks) && i < start+maxLookahead; i++ {
		if blocks[i].Kind != docx.BlockParagraph || blocks[i].Paragraph == nil {
			return -1
		}
		if !blocks[i].Paragraph.IsEmpty() {
			return i
		}
	}
	return -1
}

func prevNonEmptyParagraph(blocks []docx.Block, start, maxLookback int) int {
	for i := start; i >= 0 && i > start-maxLookback; i-- {
		if blocks[i].Kind != docx.BlockParagraph || blocks[i].Paragraph == nil {
			return -1
		}
		if !blocks[i].Paragraph.IsEmpty() {
			return i
		}
	}
	return -1
}

func nextNonEmptyBlock(blocks []docx.Block, start, maxLookahead int) int {
	for i := start; i < len(blocks) && i < start+maxLookahead; i++ {
		if blocks[i].Kind == docx.BlockTable {
			return i
		}
		if blocks[i].Paragraph != nil && !blocks[i].Paragraph.IsEmpty() {
			return i
		}
	}
	return -1
}

func prevNonEmptyBlock(blocks []docx.Block, start, maxLookback int) int {
	for i := start; i >= 0 && i > start-maxLookback; i-- {
		if blocks[i].Kind == docx.BlockTable {
			return i
		}
		if blocks[i].Paragraph != nil && !blocks[i].Paragraph.IsEmpty() {
			return i
		}
	}
	return -1
}

func onlyEmptyBlocksBetween(blocks []docx.Block, fromIdx, toIdx int) bool {
	for k := fromIdx + 1; k < toIdx; k++ {
		if blocks[k].Kind != docx.BlockParagraph || blocks[k].Paragraph == nil || !blocks[k].Paragraph.IsEmpty() {
			return false
		}
	}
	return true
}

func paraStartsNewPageInBlocks(blocks []docx.Block, p *docx.Paragraph) bool {
	if p == nil {
		return false
	}
	if p.StartsNewPage() {
		return true
	}
	for idx := p.BlockIndex - 1; idx >= 0; idx-- {
		prev := blocks[idx]
		if prev.Kind == docx.BlockParagraph && prev.Paragraph != nil {
			if prev.Paragraph.SectionIndex < p.SectionIndex || prev.Paragraph.HasInlinePageBreak {
				return true
			}
			if prev.Paragraph.IsEmpty() {
				if prev.Paragraph.HasRenderedPageBreak {
					return true
				}
				continue
			}
			return false
		}
		if prev.Kind == docx.BlockTable && prev.Table != nil {
			return prev.Table.SectionIndex < p.SectionIndex
		}
		return false
	}
	return false
}
