package gost

import (
	"backend-go/internal/docx"
	"backend-go/internal/domain"
	"context"
	"fmt"
	"sort"
)

// Checker implements domain.GostChecker and domain.GostAndTextChecker.
type Checker struct {
	parser            *docx.Parser
	cache             *profileCache
	rules             []Rule
	maxPerRuleChapter int
}

var (
	_ domain.GostChecker        = (*Checker)(nil)
	_ domain.GostAndTextChecker = (*Checker)(nil)
	_ domain.TextExtractor      = (*Checker)(nil)
)

// Option customizes a Checker instance.
type Option func(*Checker)

// WithPreloadedProfiles registers pre-parsed fallback profiles (keyed by profile code).
func WithPreloadedProfiles(profiles map[string]*ProfileConfig) Option {
	return func(c *Checker) {
		if len(profiles) > 0 {
			c.cache = newProfileCache(profiles)
		}
	}
}

// WithMaxIssuesPerRuleChapter sets the repetition cap per (rule_code, chapter).
// Use 0 to disable capping.
func WithMaxIssuesPerRuleChapter(limit int) Option {
	return func(c *Checker) {
		if limit >= 0 {
			c.maxPerRuleChapter = limit
		}
	}
}

// NewChecker constructs a GOST 7.32 checker using the provided .docx parser.
func NewChecker(parser *docx.Parser, opts ...Option) *Checker {
	if parser == nil {
		parser = docx.NewParser(domain.UploadLimits{})
	}
	c := &Checker{
		parser:            parser,
		cache:             newProfileCache(nil),
		rules:             defaultRules(),
		maxPerRuleChapter: defaultMaxIssuesPerRuleChapter,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Check parses the .docx payload and evaluates all enabled rules of the given GOST profile.
func (c *Checker) Check(ctx context.Context, profile domain.GostProfile, data []byte) (domain.GostReport, error) {
	if err := ctx.Err(); err != nil {
		return domain.GostReport{}, err
	}
	cfg, err := c.cache.get(profile)
	if err != nil {
		return domain.GostReport{}, fmt.Errorf("load gost profile: %w", err)
	}
	doc, err := c.parser.Parse(ctx, data)
	if err != nil {
		return domain.GostReport{}, err
	}
	return c.CheckDocument(cfg, doc), nil
}

// ExtractText parses the .docx payload and returns clean main-body prose for the
// ML service, excluding title pages, TOC, tables, formulas, code listings,
// bibliography, and appendices.
func (c *Checker) ExtractText(ctx context.Context, data []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	doc, err := c.parser.Parse(ctx, data)
	if err != nil {
		return "", err
	}
	cfg := c.cache.defaultConfig()
	ad := Analyze(doc, cfg)
	return ad.ExtractMLText(cfg), nil
}

// CheckAndExtractText parses the .docx payload once, runs GOST checks, and extracts
// clean main-body prose for the ML service without re-reading the archive.
func (c *Checker) CheckAndExtractText(ctx context.Context, profile domain.GostProfile, data []byte) (domain.GostReport, string, error) {
	if err := ctx.Err(); err != nil {
		return domain.GostReport{}, "", err
	}
	cfg, err := c.cache.get(profile)
	if err != nil {
		return domain.GostReport{}, "", fmt.Errorf("load gost profile: %w", err)
	}
	doc, err := c.parser.Parse(ctx, data)
	if err != nil {
		return domain.GostReport{}, "", err
	}
	ad := Analyze(doc, cfg)
	report := c.checkAnalyzed(ad, cfg)
	text := ad.ExtractMLText(cfg)
	return report, text, nil
}

// CheckDocument evaluates a pre-parsed *docx.Document against a *ProfileConfig.
func (c *Checker) CheckDocument(cfg *ProfileConfig, doc *docx.Document) domain.GostReport {
	ad := Analyze(doc, cfg)
	return c.checkAnalyzed(ad, cfg)
}

func (c *Checker) checkAnalyzed(ad *AnalyzedDocument, cfg *ProfileConfig) domain.GostReport {
	collector := newIssueCollector(c.maxPerRuleChapter)

	for _, rule := range c.rules {
		rule.Check(ad, cfg, collector)
	}

	issues := collector.finalize()
	sort.SliceStable(issues, func(i, j int) bool {
		pi, pj := issues[i].ParagraphIndex, issues[j].ParagraphIndex
		if pi == nil && pj == nil {
			return false
		}
		if pi == nil {
			return true
		}
		if pj == nil {
			return false
		}
		return *pi < *pj
	})

	if issues == nil {
		issues = []domain.GostIssue{}
	}

	var errCount, warnCount int
	for _, iss := range issues {
		switch iss.Severity {
		case domain.SeverityError:
			errCount++
		case domain.SeverityWarning:
			warnCount++
		}
	}

	status := domain.GostStatusPassed
	switch {
	case errCount > 0:
		status = domain.GostStatusFailed
	case warnCount > 0:
		status = domain.GostStatusWarnings
	}

	return domain.GostReport{
		Status:        status,
		ErrorsCount:   errCount,
		WarningsCount: warnCount,
		Issues:        issues,
	}
}
