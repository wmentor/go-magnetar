package tui

import (
	"bytes"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
)

// highlightCode applies syntax highlighting to code using chroma.
func highlightCode(code, language string) (string, error) {
	// Get lexer for the language.
	lexer := lexers.Get(language)
	if lexer == nil {
		lexer = lexers.Fallback
	}

	// Normalize the lexer.
	lexer = chroma.Coalesce(lexer)

	// Get style.
	style := styles.Get("monokai")
	if style == nil {
		style = styles.Fallback
	}

	// Get formatter (terminal256 for ANSI colors).
	formatter := formatters.Get("terminal256")
	if formatter == nil {
		formatter = formatters.Fallback
	}

	// Tokenize the code.
	iterator, err := lexer.Tokenise(nil, code)
	if err != nil {
		return code, err
	}

	// Format the tokens.
	var buf bytes.Buffer
	if err := formatter.Format(&buf, style, iterator); err != nil {
		return code, err
	}

	return strings.TrimRight(buf.String(), "\n"), nil
}
