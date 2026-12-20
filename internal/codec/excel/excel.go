package excel

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/wmentor/go-magnetar/internal/markdown"
	"github.com/wmentor/go-magnetar/internal/printer"
)

type Codec struct{}

func (c *Codec) ReadFile(filename string) (string, error) {
	f, err := excelize.OpenFile(filename)
	if err != nil {
		return "", fmt.Errorf("open file %s error: %w", filename, err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return "", fmt.Errorf("no sheets found in file %s", filename)
	}

	result := bytes.NewBuffer(nil)

	for _, sheet := range sheets {
		if data, err := readSheet(filename, f, sheet); err == nil {
			result.WriteString(data)
		} else {
			printer.ToolCall(printer.IconError, "file_read: %v", err)
		}
	}

	return result.String(), nil
}

func readSheet(filename string, f *excelize.File, sheet string) (string, error) {
	rows, err := f.GetRows(sheet)
	if err != nil {
		return "", fmt.Errorf("unable to read rows from sheet %s in file %s: %w", sheet, filename, err)
	}

	md := markdown.RowsToTable(trimLeadingBlankRows(rows))

	return fmt.Sprintf("# %s\n\n%s\n", sheet, md), nil
}

// trimLeadingBlankRows drops the empty rows above the first row that has content.
// A sheet whose data starts below row 1 would otherwise get an empty header row and
// no table at all.
func trimLeadingBlankRows(rows [][]string) [][]string {
	for len(rows) > 0 && isBlankRow(rows[0]) {
		rows = rows[1:]
	}

	return rows
}

func isBlankRow(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}

	return true
}
