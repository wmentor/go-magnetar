package excel_test

import (
	"testing"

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
