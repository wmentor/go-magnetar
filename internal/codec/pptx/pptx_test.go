package pptx_test

import (
	"testing"

	"github.com/wmentor/go-magnetar/internal/codec/pptx"
	"github.com/wmentor/go-magnetar/internal/codec/testutil"
)

func TestReadFile(t *testing.T) {
	t.Parallel()

	codec := &pptx.Codec{}

	filename := "./testdata/1.pptx"

	data, err := codec.ReadFile(filename)
	if err != nil {
		t.Fatalf("read file %q error: %v", filename, err)
	}

	expect, err := testutil.ReadFile("testdata/1.md")
	if err != nil {
		t.Fatalf("read file %q error: %v", filename, err)
	}

	if expect != data {
		t.Fatalf("invalid result")
	}
}
