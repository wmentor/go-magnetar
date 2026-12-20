package excel_test

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/wmentor/go-magnetar/internal/codec/excel"
	"github.com/wmentor/go-magnetar/internal/codec/testutil"
)

func TestReadFile(t *testing.T) {
	t.Parallel()

	filename := "./testdata/table1.xlsx"

	codec := &excel.Codec{}

	data, err := codec.ReadFile(filename)
	if err != nil {
		t.Fatalf("read file %q error: %v", filename, err)
	}

	expect, err := testutil.ReadFile("./testdata/table1.md")
	if err != nil {
		t.Fatalf("read file %q error: %v", filename, err)
	}

	if expect != data {
		t.Fatalf("invalid result")
	}
}

func TestReadFileDataBelowFirstRow(t *testing.T) {
	t.Parallel()

	f := excelize.NewFile()
	for cell, value := range map[string]any{"B3": "Name", "C3": "Age", "B4": "ann", "C4": 30} {
		if err := f.SetCellValue("Sheet1", cell, value); err != nil {
			t.Fatal(err)
		}
	}

	filename := filepath.Join(t.TempDir(), "offset.xlsx")
	if err := f.SaveAs(filename); err != nil {
		t.Fatal(err)
	}

	data, err := (&excel.Codec{}).ReadFile(filename)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}

	want := "# Sheet1\n\n|  | Name | Age |\n| --- | --- | --- |\n|  | ann | 30 |\n\n"
	if data != want {
		t.Errorf("ReadFile() = %q, want %q", data, want)
	}
}

func TestReadFileEmptySheet(t *testing.T) {
	t.Parallel()

	f := excelize.NewFile()

	filename := filepath.Join(t.TempDir(), "empty.xlsx")
	if err := f.SaveAs(filename); err != nil {
		t.Fatal(err)
	}

	data, err := (&excel.Codec{}).ReadFile(filename)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}

	if want := "# Sheet1\n\n\n"; data != want {
		t.Errorf("ReadFile() = %q, want %q", data, want)
	}
}
