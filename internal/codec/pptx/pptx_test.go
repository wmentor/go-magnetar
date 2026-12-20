package pptx_test

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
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

func TestReadFileSlidesInNumericOrder(t *testing.T) {
	t.Parallel()

	filename := filepath.Join(t.TempDir(), "deck.pptx")

	file, err := os.Create(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	zw := zip.NewWriter(file)

	// Zip entries can be stored in any order; here slide10 and slide11 come before slide2.
	for _, n := range []int{1, 10, 11, 2, 3} {
		w, err := zw.Create(fmt.Sprintf("ppt/slides/slide%d.xml", n))
		if err != nil {
			t.Fatal(err)
		}

		xml := fmt.Sprintf(`<p:sld xmlns:p="p" xmlns:a="a"><a:t>text of slide %d</a:t></p:sld>`, n)
		if _, err := w.Write([]byte(xml)); err != nil {
			t.Fatal(err)
		}
	}

	// not a slide, must be ignored
	w, err := zw.Create("ppt/slides/_rels/slide1.xml.rels")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := w.Write([]byte("<Relationships/>")); err != nil {
		t.Fatal(err)
	}

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	data, err := (&pptx.Codec{}).ReadFile(filename)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}

	want := "\n\nPage 1:\n\ntext of slide 1 " +
		"\n\nPage 2:\n\ntext of slide 2 " +
		"\n\nPage 3:\n\ntext of slide 3 " +
		"\n\nPage 10:\n\ntext of slide 10 " +
		"\n\nPage 11:\n\ntext of slide 11 "
	if data != want {
		t.Errorf("ReadFile() = %q, want %q", data, want)
	}
}
