package docx

import (
	"backend-go/internal/domain"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// Extractor implements domain.TextExtractor via a fast single-pass scan of word/document.xml.
type Extractor struct {
	limits domain.UploadLimits
}

var _ domain.TextExtractor = (*Extractor)(nil)

// NewExtractor creates a text extractor enforcing the provided upload/XML limits.
func NewExtractor(limits domain.UploadLimits) *Extractor {
	return &Extractor{limits: normalizeLimits(limits)}
}

// ExtractText reads word/document.xml from a .docx payload and returns normalized
// plain text ready for the Python ML service.
func (e *Extractor) ExtractText(ctx context.Context, data []byte) (string, error) {
	arch, err := openArchive(ctx, data, e.limits)
	if err != nil {
		return "", err
	}
	docBytes, err := arch.readPart(ctx, "word/document.xml")
	if err != nil {
		return "", err
	}
	if len(docBytes) == 0 {
		return "", fmt.Errorf("%w: пустой word/document.xml", domain.ErrInvalidDocx)
	}

	dec := xml.NewDecoder(bytes.NewReader(docBytes))
	var (
		foundDoc   bool
		parts      []string
		paraBuf    strings.Builder
		paraDepth  int
		inText     bool
		rowDepth   int
		cellDepth  int
		rowCells   []string
		cellBuf    strings.Builder
		skipDepth  int
	)

	flushPara := func() {
		raw := paraBuf.String()
		paraBuf.Reset()
		if cellDepth > 0 {
			if norm := normalizeParagraphForML(raw); norm != "" {
				if cellBuf.Len() > 0 {
					cellBuf.WriteString(" ")
				}
				cellBuf.WriteString(norm)
			}
			return
		}
		if norm := normalizeParagraphForML(raw); norm != "" {
			parts = append(parts, norm)
		}
	}

	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("%w: некорректный XML в word/document.xml", domain.ErrInvalidDocx)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			if skipDepth > 0 {
				skipDepth++
				continue
			}
			switch t.Name.Local {
			case "document":
				foundDoc = true
			case "del", "instrText", "pPr", "rPr", "tblPr", "trPr", "tcPr", "sectPr", "sdtPr", "drawing", "pict", "object", "Fallback":
				skipDepth = 1
			case "tr":
				rowDepth++
				if rowDepth == 1 {
					rowCells = rowCells[:0]
				}
			case "tc":
				cellDepth++
				if cellDepth == 1 {
					cellBuf.Reset()
				}
			case "p":
				paraDepth++
				if paraDepth == 1 {
					paraBuf.Reset()
				}
			case "t":
				if paraDepth > 0 {
					inText = true
				}
			case "tab":
				if paraDepth > 0 {
					paraBuf.WriteByte(' ')
				}
			case "br", "cr":
				if paraDepth > 0 {
					paraBuf.WriteByte(' ')
				}
			case "noBreakHyphen":
				if paraDepth > 0 {
					paraBuf.WriteByte('-')
				}
			}

		case xml.CharData:
			if skipDepth == 0 && paraDepth > 0 && inText {
				paraBuf.Write(t)
			}

		case xml.EndElement:
			if skipDepth > 0 {
				skipDepth--
				continue
			}
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				if paraDepth > 0 {
					paraDepth--
					if paraDepth == 0 {
						flushPara()
					}
				}
			case "tc":
				if cellDepth > 0 {
					cellDepth--
					if cellDepth == 0 {
						if c := strings.TrimSpace(cellBuf.String()); c != "" {
							rowCells = append(rowCells, c)
						}
						cellBuf.Reset()
					}
				}
			case "tr":
				if rowDepth > 0 {
					rowDepth--
					if rowDepth == 0 {
						if len(rowCells) > 0 {
							parts = append(parts, strings.Join(rowCells, " | "))
						}
						rowCells = rowCells[:0]
					}
				}
			}
		}
	}

	if !foundDoc {
		return "", fmt.Errorf("%w: отсутствует корневой элемент w:document", domain.ErrInvalidDocx)
	}
	return strings.Join(parts, "\n\n"), nil
}
