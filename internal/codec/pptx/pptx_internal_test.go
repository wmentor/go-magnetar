package pptx

import "testing"

func TestGetPageNumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		filename string
		want     int
	}{
		{
			name:     "valid single-digit slide",
			filename: "ppt/slides/slide1.xml",
			want:     1,
		},
		{
			name:     "valid multi-digit slide",
			filename: "ppt/slides/slide42.xml",
			want:     42,
		},
		{
			name:     "prefixed path is rejected",
			filename: "foo/ppt/slides/slide3.xml",
			want:     -1,
		},
		{
			name:     "trailing suffix is rejected",
			filename: "ppt/slides/slide3.xml.bak",
			want:     -1,
		},
		{
			name:     "rels entry is rejected",
			filename: "ppt/slides/_rels/slide1.xml.rels",
			want:     -1,
		},
		{
			name:     "missing number is rejected",
			filename: "ppt/slides/slide.xml",
			want:     -1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := getPageNumber(tt.filename); got != tt.want {
				t.Errorf("getPageNumber(%q) = %d, want %d", tt.filename, got, tt.want)
			}
		})
	}
}
