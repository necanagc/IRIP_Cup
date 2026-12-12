package gost

import (
	"backend-go/internal/domain"
	"fmt"
	"regexp"
)

var reValidProfileCode = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// ProfileConfig mirrors configs/gost_profiles/gost_7_32_base.yaml 1-to-1.
type ProfileConfig struct {
	Code          string `yaml:"code"`
	Name          string `yaml:"name"`
	Department    string `yaml:"department"`
	Standard      string `yaml:"standard"`
	SchemaVersion int    `yaml:"schema_version"`

	Page            PageConfig            `yaml:"page"`
	BodyText        BodyTextConfig        `yaml:"body_text"`
	Structure       StructureConfig       `yaml:"structure"`
	Headings        HeadingsConfig        `yaml:"headings"`
	TOC             TOCConfig             `yaml:"toc"`
	Figures         FiguresConfig         `yaml:"figures"`
	Tables          TablesConfig          `yaml:"tables"`
	Listings        ListingsConfig        `yaml:"listings"`
	Formulas        FormulasConfig        `yaml:"formulas"`
	Lists           ListsConfig           `yaml:"lists"`
	Bibliography    BibliographyConfig    `yaml:"bibliography"`
	Appendices      AppendicesConfig      `yaml:"appendices"`
	CrossReferences CrossReferencesConfig `yaml:"cross_references"`
}

type RuleMeta struct {
	RuleCode string `yaml:"rule_code"`
	GostRef  string `yaml:"gost_ref"`
	Enabled  bool   `yaml:"enabled"`
	Severity string `yaml:"severity"`
}

func (m RuleMeta) severity() domain.IssueSeverity {
	if m.Severity == string(domain.SeverityWarning) {
		return domain.SeverityWarning
	}
	return domain.SeverityError
}

// --- 1. PAGE ---

type PageConfig struct {
	Format    PageFormatRule    `yaml:"format"`
	Margins   PageMarginsRule   `yaml:"margins"`
	Numbering PageNumberingRule `yaml:"numbering"`
}

type PageFormatRule struct {
	RuleMeta                      `yaml:",inline"`
	Expected                      string  `yaml:"expected"`
	WidthMM                       float64 `yaml:"width_mm"`
	HeightMM                      float64 `yaml:"height_mm"`
	ToleranceMM                   float64 `yaml:"tolerance_mm"`
	AllowA3ForLargeElements       bool    `yaml:"allow_a3_for_large_elements"`
	AllowLandscapeForWideElements bool    `yaml:"allow_landscape_for_wide_elements"`
}

type PageMarginsRule struct {
	RuleMeta    `yaml:",inline"`
	LeftMM      float64 `yaml:"left_mm"`
	RightMM     float64 `yaml:"right_mm"`
	TopMM       float64 `yaml:"top_mm"`
	BottomMM    float64 `yaml:"bottom_mm"`
	ToleranceMM float64 `yaml:"tolerance_mm"`
}

type PageNumberingRule struct {
	RuleMeta            `yaml:",inline"`
	Position            string                   `yaml:"position"`
	Style               string                   `yaml:"style"`
	ForbidTrailingDot   bool                     `yaml:"forbid_trailing_dot"`
	SuppressOnTitlePage bool                     `yaml:"suppress_on_title_page"`
	StartVisiblePage    int                      `yaml:"start_visible_page"`
	Typography          PageNumberTypographyRule `yaml:"typography"`
}

type PageNumberTypographyRule struct {
	RuleMeta            `yaml:",inline"`
	AllowedFontFamilies []string `yaml:"allowed_font_families"`
	FontSizeMinPT       float64  `yaml:"font_size_min_pt"`
	FontSizeMaxPT       float64  `yaml:"font_size_max_pt"`
	FontSizeTolerancePT float64  `yaml:"font_size_tolerance_pt"`
	AllowedColorHex     []string `yaml:"allowed_color_hex"`
}

// --- 2. BODY TEXT ---

type BodyTextConfig struct {
	IgnoreZones      []string              `yaml:"ignore_zones"`
	FontFamily       AllowedListRule       `yaml:"font_family"`
	FontSize         FontSizeRangeRule     `yaml:"font_size"`
	FontColor        AllowedHexRule        `yaml:"font_color"`
	LineSpacing      ExpectedFloatRule     `yaml:"line_spacing"`
	Alignment        AllowedListRule       `yaml:"alignment"`
	FirstLineIndent  ExpectedCMRule        `yaml:"first_line_indent"`
	SideIndents      SideIndentsRule       `yaml:"side_indents"`
	ParagraphSpacing ParagraphSpacingRule  `yaml:"paragraph_spacing"`
	BoldInBody       RuleMeta              `yaml:"bold_in_body"`
	ItalicInBody     RuleMeta              `yaml:"italic_in_body"`
	UnderlineInBody  RuleMeta              `yaml:"underline_in_body"`
	EmptyParagraphs  EmptyParagraphsRule   `yaml:"empty_paragraphs"`
}

type AllowedListRule struct {
	RuleMeta `yaml:",inline"`
	Allowed  []string `yaml:"allowed"`
}

type AllowedHexRule struct {
	RuleMeta   `yaml:",inline"`
	AllowedHex []string `yaml:"allowed_hex"`
}

type FontSizeRangeRule struct {
	RuleMeta    `yaml:",inline"`
	MinPT       float64 `yaml:"min_pt"`
	MaxPT       float64 `yaml:"max_pt"`
	TolerancePT float64 `yaml:"tolerance_pt"`
}

type ExpectedFloatRule struct {
	RuleMeta  `yaml:",inline"`
	Expected  float64 `yaml:"expected"`
	Tolerance float64 `yaml:"tolerance"`
}

type ExpectedCMRule struct {
	RuleMeta    `yaml:",inline"`
	ExpectedCM  float64 `yaml:"expected_cm"`
	ToleranceCM float64 `yaml:"tolerance_cm"`
}

type SideIndentsRule struct {
	RuleMeta    `yaml:",inline"`
	LeftCM      float64 `yaml:"left_cm"`
	RightCM     float64 `yaml:"right_cm"`
	ToleranceCM float64 `yaml:"tolerance_cm"`
}

type ParagraphSpacingRule struct {
	RuleMeta    `yaml:",inline"`
	BeforePT    float64 `yaml:"before_pt"`
	AfterPT     float64 `yaml:"after_pt"`
	TolerancePT float64 `yaml:"tolerance_pt"`
}

type EmptyParagraphsRule struct {
	RuleMeta       `yaml:",inline"`
	MaxConsecutive int `yaml:"max_consecutive"`
}

// --- 3. STRUCTURE ---

type StructureConfig struct {
	Elements        []StructureElementSpec `yaml:"elements"`
	Order           RuleMeta               `yaml:"order"`
	AbstractContent AbstractContentConfig  `yaml:"abstract_content"`
}

type StructureElementSpec struct {
	Key                  string   `yaml:"key"`
	RuleCode             string   `yaml:"rule_code"`
	Title                string   `yaml:"title"`
	Aliases              []string `yaml:"aliases"`
	CommonWrongTitles    []string `yaml:"common_wrong_titles"`
	GostRef              string   `yaml:"gost_ref"`
	Presence             string   `yaml:"presence"`         // required | recommended | optional
	MissingSeverity      string   `yaml:"missing_severity"` // error | warning | none
	HasHeading           bool     `yaml:"has_heading"`
	OptionalIfCharsUnder int      `yaml:"optional_if_chars_under"`
	IntroPhrase          string   `yaml:"intro_phrase"`
}

type AbstractContentConfig struct {
	Keywords   AbstractKeywordsRule `yaml:"keywords"`
	TextLength AbstractLengthRule   `yaml:"text_length"`
}

type AbstractKeywordsRule struct {
	RuleMeta                   `yaml:",inline"`
	MinCount                   int     `yaml:"min_count"`
	MaxCount                   int     `yaml:"max_count"`
	Uppercase                  bool    `yaml:"uppercase"`
	Separator                  string  `yaml:"separator"`
	FirstLineIndentCM          float64 `yaml:"first_line_indent_cm"`
	FirstLineIndentToleranceCM float64 `yaml:"first_line_indent_tolerance_cm"`
	ForbidTrailingDot          bool    `yaml:"forbid_trailing_dot"`
}

type AbstractLengthRule struct {
	RuleMeta     `yaml:",inline"`
	OptimalChars int `yaml:"optimal_chars"`
	MaxChars     int `yaml:"max_chars"`
}

// --- 4. HEADINGS ---

type HeadingsConfig struct {
	Structural StructuralHeadingConfig `yaml:"structural"`
	Sections   SectionHeadingConfig    `yaml:"sections"`
}

type StructuralHeadingConfig struct {
	Style   StructuralHeadingStyleRule `yaml:"style"`
	NewPage RuleMeta                   `yaml:"new_page"`
}

type StructuralHeadingStyleRule struct {
	RuleMeta                   `yaml:",inline"`
	AllowedFontFamilies        []string `yaml:"allowed_font_families"`
	FontSizeMinPT              float64  `yaml:"font_size_min_pt"`
	FontSizeMaxPT              float64  `yaml:"font_size_max_pt"`
	FontSizeTolerancePT        float64  `yaml:"font_size_tolerance_pt"`
	AllowedColorHex            []string `yaml:"allowed_color_hex"`
	Bold                       bool     `yaml:"bold"`
	Italic                     bool     `yaml:"italic"`
	ForbidUnderline            bool     `yaml:"forbid_underline"`
	Uppercase                  bool     `yaml:"uppercase"`
	Alignment                  string   `yaml:"alignment"`
	FirstLineIndentCM          float64  `yaml:"first_line_indent_cm"`
	FirstLineIndentToleranceCM float64  `yaml:"first_line_indent_tolerance_cm"`
	ForbidTrailingDot          bool     `yaml:"forbid_trailing_dot"`
}

type SectionHeadingConfig struct {
	Style            SectionHeadingStyleRule     `yaml:"style"`
	Numbering        SectionHeadingNumberingRule `yaml:"numbering"`
	Level1NewPage    RuleMeta                    `yaml:"level1_new_page"`
	SingleSubsection RuleMeta                    `yaml:"single_subsection"`
	KeepWithNext     RuleMeta                    `yaml:"keep_with_next"`
	NoHyphenation    RuleMeta                    `yaml:"no_hyphenation"`
}

type SectionHeadingStyleRule struct {
	RuleMeta                   `yaml:",inline"`
	AllowedFontFamilies        []string `yaml:"allowed_font_families"`
	FontSizeMinPT              float64  `yaml:"font_size_min_pt"`
	FontSizeMaxPT              float64  `yaml:"font_size_max_pt"`
	FontSizeTolerancePT        float64  `yaml:"font_size_tolerance_pt"`
	AllowedColorHex            []string `yaml:"allowed_color_hex"`
	Bold                       bool     `yaml:"bold"`
	Italic                     bool     `yaml:"italic"`
	ForbidUnderline            bool     `yaml:"forbid_underline"`
	RequireFirstCharUppercase  bool     `yaml:"require_first_char_uppercase"`
	ForbidAllCaps              bool     `yaml:"forbid_all_caps"`
	AllowedAlignments          []string `yaml:"allowed_alignments"`
	FirstLineIndentCM          float64  `yaml:"first_line_indent_cm"`
	FirstLineIndentToleranceCM float64  `yaml:"first_line_indent_tolerance_cm"`
	ForbidTrailingDot          bool     `yaml:"forbid_trailing_dot"`
	ForbidDotAfterNumber       bool     `yaml:"forbid_dot_after_number"`
}

type SectionHeadingNumberingRule struct {
	RuleMeta          `yaml:",inline"`
	MaxDepth          int  `yaml:"max_depth"`
	RequireSequential bool `yaml:"require_sequential"`
}

// --- 5. TOC ---

type TOCConfig struct {
	AutoField    TOCAutoFieldRule    `yaml:"auto_field"`
	Formatting   TOCFormattingRule   `yaml:"formatting"`
	Completeness TOCCompletenessRule `yaml:"completeness"`
}

type TOCAutoFieldRule struct {
	RuleMeta           `yaml:",inline"`
	PreferWordTOCField bool `yaml:"prefer_word_toc_field"`
}

type TOCFormattingRule struct {
	RuleMeta                   `yaml:",inline"`
	Alignment                  string   `yaml:"alignment"`
	RequireRightTabDotLeader   bool     `yaml:"require_right_tab_with_dot_leader"`
	RequirePageNumber          bool     `yaml:"require_page_number"`
	AllowedFontFamilies        []string `yaml:"allowed_font_families"`
	FontSizeMinPT              float64  `yaml:"font_size_min_pt"`
	FontSizeMaxPT              float64  `yaml:"font_size_max_pt"`
	FontSizeTolerancePT        float64  `yaml:"font_size_tolerance_pt"`
	AllowedColorHex            []string `yaml:"allowed_color_hex"`
	LineSpacingMin             float64  `yaml:"line_spacing_min"`
	LineSpacingMax             float64  `yaml:"line_spacing_max"`
	LineSpacingTolerance       float64  `yaml:"line_spacing_tolerance"`
	Bold                       bool     `yaml:"bold"`
	ForbidUnderline            bool     `yaml:"forbid_underline"`
}

type TOCCompletenessRule struct {
	RuleMeta                      `yaml:",inline"`
	MustIncludeStructuralAfterTOC bool `yaml:"must_include_structural_after_toc"`
	MustIncludeSections           bool `yaml:"must_include_sections"`
	MustIncludeAppendices         bool `yaml:"must_include_appendices"`
	ForbidSelfAndTitle            bool `yaml:"forbid_self_and_title"`
}

// --- 6. FIGURES ---

type FiguresConfig struct {
	ObjectStyle  FigureObjectStyleRule `yaml:"object_style"`
	CaptionStyle CaptionStyleRule      `yaml:"caption_style"`
	Numbering    ObjectNumberingRule   `yaml:"numbering"`
}

type FigureObjectStyleRule struct {
	RuleMeta                   `yaml:",inline"`
	Alignment                  string  `yaml:"alignment"`
	FirstLineIndentCM          float64 `yaml:"first_line_indent_cm"`
	FirstLineIndentToleranceCM float64 `yaml:"first_line_indent_tolerance_cm"`
	RequireCaption             bool    `yaml:"require_caption"`
}

type CaptionStyleRule struct {
	RuleMeta                   `yaml:",inline"`
	RequireCaption             bool     `yaml:"require_caption"`
	Position                   string   `yaml:"position"` // above | below
	Alignment                  string   `yaml:"alignment"`
	FirstLineIndentCM          float64  `yaml:"first_line_indent_cm"`
	FirstLineIndentToleranceCM float64  `yaml:"first_line_indent_tolerance_cm"`
	AllowedFontFamilies        []string `yaml:"allowed_font_families"`
	FontSizeMinPT              float64  `yaml:"font_size_min_pt"`
	FontSizeMaxPT              float64  `yaml:"font_size_max_pt"`
	FontSizeTolerancePT        float64  `yaml:"font_size_tolerance_pt"`
	AllowedColorHex            []string `yaml:"allowed_color_hex"`
	Bold                       bool     `yaml:"bold"`
	Italic                     bool     `yaml:"italic"`
	ForbidUnderline            bool     `yaml:"forbid_underline"`
	Prefix                     string   `yaml:"prefix"`
	ForbiddenPrefixes          []string `yaml:"forbidden_prefixes"`
	AllowedDashes              []string `yaml:"allowed_dashes"`
	RequireTitle               bool     `yaml:"require_title"`
	RequireTitleCapitalized    bool     `yaml:"require_title_capitalized"`
	ForbidTrailingDot          bool     `yaml:"forbid_trailing_dot"`
	ForbidHyphenation          bool     `yaml:"forbid_hyphenation"`
}

type ObjectNumberingRule struct {
	RuleMeta             `yaml:",inline"`
	AllowedModes         []string `yaml:"allowed_modes"` // continuous | per_section
	RequireConsistent    bool     `yaml:"require_consistent_mode"`
	RequireSequential    bool     `yaml:"require_sequential"`
	AppendixPrefixLetter bool     `yaml:"appendix_prefix_letter"`
}

// --- 7. TABLES ---

type TablesConfig struct {
	Detection      TableDetectionConfig   `yaml:"detection"`
	CaptionStyle   CaptionStyleRule       `yaml:"caption_style"`
	Numbering      ObjectNumberingRule    `yaml:"numbering"`
	Borders        TableBordersRule       `yaml:"borders"`
	CellTypography TableCellTypographyRule `yaml:"cell_typography"`
	RepeatHeader   TableRepeatHeaderRule  `yaml:"repeat_header"`
}

type TableDetectionConfig struct {
	IgnoreBorderlessLayoutTables bool     `yaml:"ignore_borderless_layout_tables"`
	IgnoreZones                  []string `yaml:"ignore_zones"`
}

type TableBordersRule struct {
	RuleMeta              `yaml:",inline"`
	RequireOuterBorders   bool `yaml:"require_outer_borders"`
	ForbidDiagonalBorders bool `yaml:"forbid_diagonal_borders"`
}

type TableCellTypographyRule struct {
	RuleMeta                   `yaml:",inline"`
	AllowedFontFamilies        []string `yaml:"allowed_font_families"`
	FontSizeMinPT              float64  `yaml:"font_size_min_pt"`
	FontSizeMaxPT              float64  `yaml:"font_size_max_pt"`
	FontSizeTolerancePT        float64  `yaml:"font_size_tolerance_pt"`
	AllowedColorHex            []string `yaml:"allowed_color_hex"`
	LineSpacingMin             float64  `yaml:"line_spacing_min"`
	LineSpacingMax             float64  `yaml:"line_spacing_max"`
	LineSpacingTolerance       float64  `yaml:"line_spacing_tolerance"`
	FirstLineIndentCM          float64  `yaml:"first_line_indent_cm"`
	FirstLineIndentToleranceCM float64  `yaml:"first_line_indent_tolerance_cm"`
	HeaderAlignment            string   `yaml:"header_alignment"`
	ForbidTrailingDotInHeaders bool     `yaml:"forbid_trailing_dot_in_headers"`
}

type TableRepeatHeaderRule struct {
	RuleMeta       `yaml:",inline"`
	MinRowsToCheck int `yaml:"min_rows_to_check"`
}

// --- 8. LISTINGS ---

type ListingsConfig struct {
	CaptionStyle CaptionStyleRule    `yaml:"caption_style"`
	Numbering    ObjectNumberingRule `yaml:"numbering"`
	CodeStyle    ListingCodeRule     `yaml:"code_style"`
}

type ListingCodeRule struct {
	RuleMeta                   `yaml:",inline"`
	AllowedFontFamilies        []string `yaml:"allowed_font_families"`
	FontSizeMinPT              float64  `yaml:"font_size_min_pt"`
	FontSizeMaxPT              float64  `yaml:"font_size_max_pt"`
	FontSizeTolerancePT        float64  `yaml:"font_size_tolerance_pt"`
	LineSpacingExpected        float64  `yaml:"line_spacing_expected"`
	LineSpacingTolerance       float64  `yaml:"line_spacing_tolerance"`
	Alignment                  string   `yaml:"alignment"`
	FirstLineIndentCM          float64  `yaml:"first_line_indent_cm"`
	FirstLineIndentToleranceCM float64  `yaml:"first_line_indent_tolerance_cm"`
	AllowedColorHex            []string `yaml:"allowed_color_hex"`
}

// --- 9. FORMULAS ---

type FormulasConfig struct {
	Style FormulaStyleRule `yaml:"style"`
}

type FormulaStyleRule struct {
	RuleMeta               `yaml:",inline"`
	Alignment              string   `yaml:"alignment"`
	NumberingInParentheses bool     `yaml:"numbering_in_parentheses"`
	AllowedModes           []string `yaml:"allowed_modes"`
	AppendixPrefixLetter   bool     `yaml:"appendix_prefix_letter"`
	ExplanationKeyword     string   `yaml:"explanation_keyword"`
	ForbidColonAfterWhere  bool     `yaml:"forbid_colon_after_where"`
}

// --- 10. LISTS ---

type ListsConfig struct {
	Markers     ListMarkersRule     `yaml:"markers"`
	Indent      ListIndentRule      `yaml:"indent"`
	Typography  TypographyRangeRule `yaml:"typography"`
	Punctuation ListPunctuationRule `yaml:"punctuation"`
}

type ListMarkersRule struct {
	RuleMeta                  `yaml:",inline"`
	AllowedUnordered          []string `yaml:"allowed_unordered"`
	AllowedOrderedPatterns    []string `yaml:"allowed_ordered_patterns"`
	ForbiddenCyrillicLetters  []string `yaml:"forbidden_cyrillic_letters"`
	ForbiddenMarkers          []string `yaml:"forbidden_markers"`
	ForbidArabicDotInBodyList bool     `yaml:"forbid_arabic_dot_in_body_lists"`
}

type ListIndentRule struct {
	RuleMeta          `yaml:",inline"`
	FirstLineIndentCM float64 `yaml:"first_line_indent_cm"`
	ToleranceCM       float64 `yaml:"tolerance_cm"`
}

type TypographyRangeRule struct {
	RuleMeta             `yaml:",inline"`
	AllowedFontFamilies  []string `yaml:"allowed_font_families"`
	FontSizeMinPT        float64  `yaml:"font_size_min_pt"`
	FontSizeMaxPT        float64  `yaml:"font_size_max_pt"`
	FontSizeTolerancePT  float64  `yaml:"font_size_tolerance_pt"`
	AllowedColorHex      []string `yaml:"allowed_color_hex"`
	LineSpacingExpected  float64  `yaml:"line_spacing_expected"`
	LineSpacingTolerance float64  `yaml:"line_spacing_tolerance"`
}

type ListPunctuationRule struct {
	RuleMeta                `yaml:",inline"`
	RequireColonBeforeList  bool     `yaml:"require_colon_before_list"`
	AllowedItemEndings      []string `yaml:"allowed_item_endings"`
	RequirePeriodOnLastItem bool     `yaml:"require_period_on_last_item"`
}

// --- 11. BIBLIOGRAPHY ---

type BibliographyConfig struct {
	Numbering   BibNumberingRule    `yaml:"numbering"`
	Typography  TypographyRangeRule `yaml:"typography"`
	BareURL     RuleMeta            `yaml:"bare_url"`
	EntryFormat BibEntryFormatRule  `yaml:"entry_format"`
	Ordering    BibOrderingRule     `yaml:"ordering"`
}

type BibNumberingRule struct {
	RuleMeta                   `yaml:",inline"`
	Style                      string  `yaml:"style"`
	RequireSequential          bool    `yaml:"require_sequential"`
	FirstLineIndentCM          float64 `yaml:"first_line_indent_cm"`
	FirstLineIndentToleranceCM float64 `yaml:"first_line_indent_tolerance_cm"`
	MinCount                   int     `yaml:"min_count"`
}

type BibEntryFormatRule struct {
	RuleMeta                    `yaml:",inline"`
	RequireTrailingDot          bool `yaml:"require_trailing_dot"`
	ElectronicRequireURLPrefix  bool `yaml:"electronic_require_url_prefix"`
	ElectronicRequireAccessDate bool `yaml:"electronic_require_access_date"`
}

type BibOrderingRule struct {
	RuleMeta `yaml:",inline"`
	Mode     string `yaml:"mode"` // appearance | alphabetical
}

// --- 12. APPENDICES ---

type AppendicesConfig struct {
	Format AppendixFormatRule `yaml:"format"`
}

type AppendixFormatRule struct {
	RuleMeta                 `yaml:",inline"`
	Prefix                   string   `yaml:"prefix"`
	StartNewPage             bool     `yaml:"start_new_page"`
	Alignment                string   `yaml:"alignment"`
	AllowedFontFamilies      []string `yaml:"allowed_font_families"`
	FontSizeMinPT            float64  `yaml:"font_size_min_pt"`
	FontSizeMaxPT            float64  `yaml:"font_size_max_pt"`
	FontSizeTolerancePT      float64  `yaml:"font_size_tolerance_pt"`
	AllowedColorHex          []string `yaml:"allowed_color_hex"`
	TitleBold                bool     `yaml:"title_bold"`
	TitleFirstCharUppercase  bool     `yaml:"title_first_char_uppercase"`
	ForbidTrailingDot        bool     `yaml:"forbid_trailing_dot"`
	ForbiddenCyrillicLetters []string `yaml:"forbidden_cyrillic_letters"`
	ForbiddenLatinLetters    []string `yaml:"forbidden_latin_letters"`
	RequireSequential        bool     `yaml:"require_sequential"`
}

// --- 13. CROSS REFERENCES ---

type CrossReferencesConfig struct {
	Figures    XRefObjectRule     `yaml:"figures"`
	Tables     XRefObjectRule     `yaml:"tables"`
	Listings   XRefObjectRule     `yaml:"listings"`
	Formulas   XRefFormulaRule    `yaml:"formulas"`
	Appendices XRefObjectRule     `yaml:"appendices"`
	Sections   XRefSectionRule    `yaml:"sections"`
	Citations  XRefCitationRule   `yaml:"citations"`
	WordFields XRefWordFieldsConf `yaml:"word_fields"`
}

type XRefObjectRule struct {
	RuleMeta                     `yaml:",inline"`
	RequireReferenceToEvery      bool     `yaml:"require_reference_to_every_object"`
	RequireExistingTarget        bool     `yaml:"require_existing_target"`
	RequiredKeywordStem          string   `yaml:"required_keyword_stem"`
	ForbiddenAbbreviations       []string `yaml:"forbidden_abbreviations"`
	OrderCheck                   RuleMeta `yaml:"order_check"`
}

type XRefFormulaRule struct {
	RuleMeta              `yaml:",inline"`
	RequireParentheses    bool `yaml:"require_parentheses"`
	RequireExistingTarget bool `yaml:"require_existing_target"`
}

type XRefSectionRule struct {
	RuleMeta              `yaml:",inline"`
	RequireExistingTarget bool `yaml:"require_existing_target"`
}

type XRefCitationRule struct {
	RuleMeta              `yaml:",inline"`
	BracketStyle          string   `yaml:"bracket_style"`
	ForbidRoundBrackets   bool     `yaml:"forbid_round_brackets"`
	RequireExistingSource bool     `yaml:"require_existing_source"`
	UncitedSource         RuleMeta `yaml:"uncited_source"`
}

type XRefWordFieldsConf struct {
	BrokenFields      XRefBrokenFieldsRule `yaml:"broken_fields"`
	HyperlinkStyle    XRefHyperlinkRule    `yaml:"hyperlink_style"`
	PreferWordRef     RuleMeta             `yaml:"prefer_word_ref_fields"`
}

type XRefBrokenFieldsRule struct {
	RuleMeta              `yaml:",inline"`
	CheckMissingBookmarks bool     `yaml:"check_missing_bookmarks"`
	ErrorPhrases          []string `yaml:"error_phrases"`
}

type XRefHyperlinkRule struct {
	RuleMeta        `yaml:",inline"`
	AllowedColorHex []string `yaml:"allowed_color_hex"`
	ForbidUnderline bool     `yaml:"forbid_underline"`
}

// Validate performs structural sanity checks on a loaded GOST profile.
func (c *ProfileConfig) Validate() error {
	if !reValidProfileCode.MatchString(c.Code) {
		return fmt.Errorf("invalid gost profile code %q: must match ^[a-z0-9_]{1,64}$", c.Code)
	}
	if c.Name == "" {
		return fmt.Errorf("gost profile %q: name is required", c.Code)
	}
	if c.SchemaVersion <= 0 {
		return fmt.Errorf("gost profile %q: schema_version must be >= 1", c.Code)
	}
	return nil
}
