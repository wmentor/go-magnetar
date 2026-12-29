package pdf_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/wmentor/go-magnetar/internal/codec"
	"github.com/wmentor/go-magnetar/internal/codec/pdf"
)

func TestWriteFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		want    []string
	}{
		{
			name:    "english",
			content: "# Title\n\nHello **world** and `code`.\n\n- one\n- two\n",
			want:    []string{"Title", "Hello", "world"},
		},
		{
			name:    "russian",
			content: "# Заголовок\n\nПривет, мир! Съешь ещё этих мягких булок.\n",
			want:    []string{"Заголовок", "Привет"},
		},
		{
			name:    "german spanish french italian",
			content: "Größe Straße\n\nEspañol ñ ¿Qué?\n\nFrançais é à ç\n\nItaliano è ù\n",
			want:    []string{"Größe", "Español", "Français", "Italiano"},
		},
		{
			name:    "chinese",
			content: "# 标题\n\n你好，世界。\n",
			want:    []string{"标题", "你好"},
		},
		{
			name:    "japanese",
			content: "# 見出し\n\nこんにちは、世界。\n",
			want:    []string{"こんにちは"},
		},
		{
			name:    "korean",
			content: "# 제목\n\n안녕하세요 세계.\n",
			want:    []string{"안녕하세요"},
		},
		{
			name:    "table and code block",
			content: "| a | b |\n|---|---|\n| 1 | 2 |\n\n```go\nfmt.Println(\"hi\")\n```\n",
			want:    []string{"fmt"},
		},
		{
			name:    "special characters",
			content: "a < b && c > d \"quoted\" it's\n\n`x < y & z`\n\n```\nif a < b && c > d {}\n```\n",
			want:    []string{"a < b && c > d", "x < y & z", "if a < b && c > d"},
		},
		{
			name:    "empty",
			content: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			filename := filepath.Join(t.TempDir(), "out.pdf")

			c := &pdf.Codec{}
			if err := c.WriteFile(filename, tt.content); err != nil {
				t.Fatalf("write error: %v", err)
			}

			got, err := c.ReadFile(filename)
			if err != nil {
				t.Fatalf("read back error: %v", err)
			}

			for _, bad := range []string{"&lt;", "&gt;", "&amp;", "&quot;"} {
				if strings.Contains(got, bad) {
					t.Errorf("unexpected entity %q in %q", bad, got)
				}
			}

			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("text %q not found in %q", w, got)
				}
			}
		})
	}
}

func TestWriteFileHeader(t *testing.T) {
	t.Parallel()

	filename := filepath.Join(t.TempDir(), "out.pdf")

	c := &pdf.Codec{}
	if err := c.WriteFile(filename, "# Hi"); err != nil {
		t.Fatalf("write error: %v", err)
	}

	rc, err := codec.GetCodec(".pdf")
	if err != nil {
		t.Fatalf("get codec error: %v", err)
	}
	if _, err := rc.ReadFile(filename); err != nil {
		t.Fatalf("read error: %v", err)
	}

	wc, err := codec.GetWriteCodec(".PDF")
	if err != nil {
		t.Fatalf("write codec not registered: %v", err)
	}
	if wc == nil {
		t.Fatal("nil write codec")
	}
}
