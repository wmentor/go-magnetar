package tsv

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"

	"github.com/wmentor/go-magnetar/internal/markdown"
)

type Codec struct{}

func (c *Codec) ReadFile(filename string) (string, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return "", fmt.Errorf("unable to open file %s: %w", filename, err)
	}

	// Spreadsheet exports often start with a UTF-8 byte order mark, which would
	// otherwise become part of the first header cell.
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))

	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = '\t'
	// Rows may have a different number of fields than the header (the table
	// writer pads short rows), and quotes can appear inside unquoted fields.
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	rows, err := reader.ReadAll()
	if err != nil {
		return "", fmt.Errorf("unable to parse file %s: %w", filename, err)
	}

	return markdown.RowsToTable(rows), nil
}
