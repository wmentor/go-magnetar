package pdf

import (
	"embed"
	"fmt"
	"unicode"

	gmpdf "github.com/stephenafamo/goldmark-pdf"
)

// Embedded TrueType fonts used by WriteFile. They make the binary
// self-contained: no external components or network access are needed.
//
// DejaVu covers Latin, Cyrillic and Greek. The Noto Sans CJK families cover
// Chinese, Japanese and Korean (and also contain Latin glyphs).
//
//go:embed fonts/*.ttf
var fontFiles embed.FS

const (
	bodyFontFamily = "DejaVuSans"
	codeFontFamily = "DejaVuSansMono"
	scFontFamily   = "NotoSansSC"
	jpFontFamily   = "NotoSansJP"
	krFontFamily   = "NotoSansKR"
)

// fontSet describes the fonts used to render one document.
type fontSet struct {
	body string
	code string
}

// fontFile maps a gofpdf style to an embedded file. To keep the binary small,
// not every family ships every variant: Noto CJK has only Regular (bold and
// italic render upright) and DejaVu Sans Mono has Regular and Bold (italic
// renders upright).
func fontFile(family, style string) string {
	bold := style == gmpdf.FontStyleBold || style == gmpdf.FontStyleBoldItalic
	italic := style == gmpdf.FontStyleItalic || style == gmpdf.FontStyleBoldItalic

	switch family {
	case scFontFamily, jpFontFamily, krFontFamily:
		bold, italic = false, false
	case codeFontFamily:
		italic = false
	}

	variant := "Regular"
	switch {
	case bold && italic:
		variant = "BoldItalic"
	case bold:
		variant = "Bold"
	case italic:
		variant = "Italic"
	}
	return "fonts/" + family + "-" + variant + ".ttf"
}

// fontData returns embedded TTF bytes for a family/style pair.
func fontData(family, style string) ([]byte, error) {
	data, err := fontFiles.ReadFile(fontFile(family, style))
	if err != nil {
		return nil, fmt.Errorf("read embedded font %s/%s: %w", family, style, err)
	}
	return data, nil
}

// pickFonts chooses fonts for the document based on its content. Hangul
// selects Korean, kana selects Japanese, other Han ideographs select
// Simplified Chinese. Everything else uses DejaVu.
func pickFonts(content string) fontSet {
	var han, kana, hangul bool
	for _, r := range content {
		switch {
		case unicode.Is(unicode.Hangul, r):
			hangul = true
		case unicode.Is(unicode.Hiragana, r), unicode.Is(unicode.Katakana, r):
			kana = true
		case unicode.Is(unicode.Han, r):
			han = true
		}
	}
	switch {
	case hangul:
		return fontSet{body: krFontFamily, code: krFontFamily}
	case kana:
		return fontSet{body: jpFontFamily, code: jpFontFamily}
	case han:
		return fontSet{body: scFontFamily, code: scFontFamily}
	}
	return fontSet{body: bodyFontFamily, code: codeFontFamily}
}

// families returns the distinct families of a set.
func (s fontSet) families() []string {
	if s.body == s.code {
		return []string{s.body}
	}
	return []string{s.body, s.code}
}

// customFont builds a goldmark-pdf font descriptor for an embedded family.
func customFont(family string) gmpdf.Font {
	return gmpdf.Font{
		CanUseForText: true,
		CanUseForCode: true,
		Family:        family,
		Type:          gmpdf.FontTypeCustom,
	}
}
