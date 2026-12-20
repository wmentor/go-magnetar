package odt

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strconv"
	"strings"

	"github.com/pkg/errors"
)

var ErrInvalidFileFormat = errors.New("invalid file format")

// textNamespace is the OpenDocument namespace of the text elements.
const textNamespace = "urn:oasis:names:tc:opendocument:xmlns:text:1.0"

type Codec struct{}

func (c *Codec) ReadFile(filename string) (string, error) {
	zipReader, err := zip.OpenReader(filename)
	if err != nil {
		return "", err
	}
	defer zipReader.Close()

	var contentFile *zip.File
	for _, f := range zipReader.File {
		if f.Name == "content.xml" {
			contentFile = f
			break
		}
	}
	if contentFile == nil {
		return "", ErrInvalidFileFormat
	}

	// Открываем content.xml
	rc, err := contentFile.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()

	xmlData, err := io.ReadAll(rc)
	if err != nil {
		return "", err
	}

	// Парсим XML и собираем текст из тегов
	var textBuffer bytes.Buffer
	decoder := xml.NewDecoder(bytes.NewReader(xmlData))

	openP := false

	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", ErrInvalidFileFormat
		}

		// Извлекаем текстовые данные
		switch se := token.(type) {
		case xml.CharData:
			if openP {
				textBuffer.Write(se)
			}
		case xml.StartElement:
			switch se.Name.Local {
			case "p", "h": // a paragraph or a heading
				openP = true
			case "list-item":
				textBuffer.WriteString("\n* ")
			case "s": // a run of spaces: <text:s text:c="3"/>
				if openP && se.Name.Space == textNamespace {
					textBuffer.WriteString(spaces(se))
				}
			case "tab":
				if openP && se.Name.Space == textNamespace {
					textBuffer.WriteByte('\t')
				}
			case "line-break":
				if openP && se.Name.Space == textNamespace {
					textBuffer.WriteByte('\n')
				}
			}
		case xml.EndElement:
			if se.Name.Local == "p" || se.Name.Local == "h" {
				openP = false
				textBuffer.WriteString("\n\n")
			}
		}
	}

	return textBuffer.String(), nil
}

// spaces returns the spaces of a <text:s> element, which has a count in text:c
// (one space when it is missing).
func spaces(se xml.StartElement) string {
	count := 1

	for _, attr := range se.Attr {
		if attr.Name.Local == "c" {
			if n, err := strconv.Atoi(attr.Value); err == nil && n > 0 {
				count = n
			}
		}
	}

	return strings.Repeat(" ", count)
}
