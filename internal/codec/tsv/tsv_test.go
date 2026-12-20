package tsv_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wmentor/go-magnetar/internal/codec/testutil"
	"github.com/wmentor/go-magnetar/internal/codec/tsv"
)

func TestReadFile(t *testing.T) {
	t.Parallel()

	filename := "./testdata/table1.tsv"

	codec := &tsv.Codec{}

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

func TestReadFileTolerantInput(t *testing.T) {
	t.Parallel()

	sep := "\t"

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "short row is padded",
			input: "name" + sep + "age\nann" + sep + "30\nbob\n",
			want:  "| name | age |\n| --- | --- |\n| ann | 30 |\n| bob |  |\n",
		},
		{
			name:  "byte order mark is not part of the first header",
			input: "\xef\xbb\xbfname" + sep + "age\nann" + sep + "30\n",
			want:  "| name | age |\n| --- | --- |\n| ann | 30 |\n",
		},
		{
			name:  "quote inside an unquoted field",
			input: "item" + sep + "size\npipe" + sep + "5\" long\n",
			want:  "| item | size |\n| --- | --- |\n| pipe | 5\" long |\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			filename := filepath.Join(t.TempDir(), "table.tsv")
			if err := os.WriteFile(filename, []byte(tt.input), 0o600); err != nil {
				t.Fatal(err)
			}

			got, err := (&tsv.Codec{}).ReadFile(filename)
			if err != nil {
				t.Fatalf("ReadFile() error: %v", err)
			}
			if got != tt.want {
				t.Errorf("ReadFile() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReadFileMissing(t *testing.T) {
	t.Parallel()

	if _, err := (&tsv.Codec{}).ReadFile(filepath.Join(t.TempDir(), "missing.tsv")); err == nil {
		t.Error("expected an error for a file that does not exist")
	}
}
