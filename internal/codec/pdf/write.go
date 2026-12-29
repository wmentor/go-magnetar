package pdf

import (
	"bytes"
	"context"
	"fmt"
	"os"

	"github.com/pkg/errors"
	gmpdf "github.com/stephenafamo/goldmark-pdf"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// WriteFile converts Markdown content to a PDF document and writes it to
// filename. All fonts are embedded in the binary.
func (c *Codec) WriteFile(filename string, content string) error {
	data, err := render(content)
	if err != nil {
		return errors.Wrapf(err, "render pdf %s error", filename)
	}

	if err := os.WriteFile(filename, data, 0o644); err != nil {
		return errors.Wrapf(err, "write pdf file %s error", filename)
	}

	return nil
}

// render converts Markdown to PDF bytes.
func render(content string) ([]byte, error) {
	set := pickFonts(content)

	pdfDoc := gmpdf.NewFpdf(context.Background(), gmpdf.FpdfConfig{}, nil)

	for _, family := range set.families() {
		// Styles may map to the same embedded file; each is still registered
		// separately so gofpdf can resolve every family/style pair.
		for _, style := range []string{
			gmpdf.FontStyleRegular, gmpdf.FontStyleBold,
			gmpdf.FontStyleItalic, gmpdf.FontStyleBoldItalic,
		} {
			data, err := fontData(family, style)
			if err != nil {
				return nil, err
			}
			if err := pdfDoc.AddFont(family, style, data); err != nil {
				return nil, fmt.Errorf("add font %s/%s: %w", family, style, err)
			}
		}
	}

	// A font must be selected before layout: table column widths are measured
	// before the first style is applied.
	if err := pdfDoc.SetFont(set.body, gmpdf.FontStyleRegular, 12); err != nil {
		return nil, fmt.Errorf("select font %s: %w", set.body, err)
	}

	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithRenderer(gmpdf.New(
			gmpdf.WithPDF(pdfDoc),
			gmpdf.WithBodyFont(customFont(set.body)),
			gmpdf.WithHeadingFont(customFont(set.body)),
			gmpdf.WithCodeFont(customFont(set.code)),
			// PDF is not HTML: characters like <, > and & must stay as is.
			gmpdf.WithEscapeHTML(false),
		)),
	)

	var buf bytes.Buffer
	if err := md.Convert([]byte(content), &buf); err != nil {
		return nil, fmt.Errorf("convert markdown: %w", err)
	}

	return buf.Bytes(), nil
}
