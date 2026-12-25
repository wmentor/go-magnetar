package pptx

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var slideRegex = regexp.MustCompile(`^ppt/slides/slide(\d+)\.xml$`)

type Codec struct{}

func getPageNumber(filename string) int {
	matches := slideRegex.FindStringSubmatch(filename)

	if len(matches) < 2 {
		return -1
	}

	pageNum, err := strconv.Atoi(matches[1])
	if err != nil {
		return -1
	}

	return pageNum
}

func (c *Codec) ReadFile(path string) (string, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer r.Close()

	var sb strings.Builder

	// Zip entries are in no guaranteed order (slide10.xml can come before slide2.xml).
	slides := make([]*zip.File, 0, len(r.File))

	for _, f := range r.File {
		if strings.HasPrefix(f.Name, "ppt/slides/slide") && strings.HasSuffix(f.Name, ".xml") &&
			getPageNumber(f.Name) != -1 {
			slides = append(slides, f)
		}
	}

	sort.SliceStable(slides, func(i, j int) bool {
		return getPageNumber(slides[i].Name) < getPageNumber(slides[j].Name)
	})

	for _, f := range slides {
		fmt.Fprintf(&sb, "\n\nPage %d:\n\n", getPageNumber(f.Name))

		if err := readSlide(f, &sb); err != nil {
			return "", err
		}
	}

	return sb.String(), nil
}

// readSlide appends the text of one slide to sb.
func readSlide(f *zip.File, sb *strings.Builder) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	decoder := xml.NewDecoder(rc)

	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return err
		}

		if startElement, ok := token.(xml.StartElement); ok && startElement.Name.Local == "t" {
			var content string
			if err := decoder.DecodeElement(&content, &startElement); err != nil {
				return err
			}

			sb.WriteString(content)
			sb.WriteString(" ")
		}
	}
}
