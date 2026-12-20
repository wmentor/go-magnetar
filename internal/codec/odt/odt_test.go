package odt_test

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/wmentor/go-magnetar/internal/codec/odt"
	"github.com/wmentor/go-magnetar/internal/codec/testutil"
)

func TestReadFile(t *testing.T) {
	t.Parallel()

	filename := "./testdata/test.odt"

	codec := &odt.Codec{}

	data, err := codec.ReadFile(filename)
	if err != nil {
		t.Fatalf("read file %q error: %v", filename, err)
	}

	expect, err := testutil.ReadFile("testdata/test.txt")
	if err != nil {
		t.Fatalf("read file %q error: %v", filename, err)
	}

	if expect != data {
		t.Fatalf("invalid result")
	}
}

const contentHeader = `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"><office:body><office:text>`

const contentFooter = `</office:text></office:body></office:document-content>`

func writeODT(t *testing.T, body string) string {
	t.Helper()

	filename := filepath.Join(t.TempDir(), "doc.odt")

	file, err := os.Create(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	zw := zip.NewWriter(file)

	w, err := zw.Create("content.xml")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := w.Write([]byte(contentHeader + body + contentFooter)); err != nil {
		t.Fatal(err)
	}

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	return filename
}

func TestReadFileText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "headings are kept",
			body: `<text:h text:outline-level="1">Title</text:h><text:p>Body text</text:p>`,
			want: "Title\n\nBody text\n\n",
		},
		{
			name: "a run of spaces",
			body: `<text:p>a<text:s text:c="3"/>b</text:p>`,
			want: "a   b\n\n",
		},
		{
			name: "one space without a count",
			body: `<text:p>a<text:s/>b</text:p>`,
			want: "a b\n\n",
		},
		{
			name: "tab and line break",
			body: `<text:p>one<text:tab/>two<text:line-break/>three</text:p>`,
			want: "one\ttwo\nthree\n\n",
		},
		{
			name: "list item",
			body: `<text:list><text:list-item><text:p>first</text:p></text:list-item></text:list>`,
			want: "\n* first\n\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := (&odt.Codec{}).ReadFile(writeODT(t, tt.body))
			if err != nil {
				t.Fatalf("ReadFile() error: %v", err)
			}

			if got != tt.want {
				t.Errorf("ReadFile() = %q, want %q", got, tt.want)
			}
		})
	}
}
