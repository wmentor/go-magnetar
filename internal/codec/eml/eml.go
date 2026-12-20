package eml

import (
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"os"
	"strings"

	"github.com/pkg/errors"
	"golang.org/x/net/html/charset"
)

type Codec struct{}

func (c *Codec) ReadFile(filename string) (string, error) {
	file, err := os.Open(filename)
	if err != nil {
		return "", errors.Wrapf(err, "open %q error", filename)
	}
	defer file.Close()

	msg, err := mail.ReadMessage(file)
	if err != nil {
		return "", errors.Wrapf(err, "parse file %q error", filename)
	}

	var buffer strings.Builder

	header := msg.Header

	fmt.Fprintf(&buffer, "Subject: %s\n", decodeHeader(header.Get("Subject")))
	fmt.Fprintf(&buffer, "From:    %s\n", decodeHeader(header.Get("From")))
	fmt.Fprintf(&buffer, "To:      %s\n", decodeHeader(header.Get("To")))
	fmt.Fprintf(&buffer, "Date:    %s\n", header.Get("Date"))

	body, err := io.ReadAll(decodeBody(msg.Header, msg.Body))
	if err != nil {
		return "", errors.Wrap(err, "read message body")
	}
	fmt.Fprintf(&buffer, "\nRaw Body:\n\n%s\n", body)

	return buffer.String(), nil
}

// decodeHeader decodes RFC 2047 encoded words such as "=?UTF-8?B?...?=".
// A header that cannot be decoded is returned as it is.
func decodeHeader(value string) string {
	decoder := &mime.WordDecoder{CharsetReader: func(label string, input io.Reader) (io.Reader, error) {
		return charset.NewReaderLabel(label, input)
	}}

	decoded, err := decoder.DecodeHeader(value)
	if err != nil {
		return value
	}

	return decoded
}

// decodeBody undoes the Content-Transfer-Encoding (base64 or quoted-printable) and
// converts the declared charset to UTF-8 for a single-part message. Multipart messages
// and unknown encodings are returned as they are.
func decodeBody(header mail.Header, body io.Reader) io.Reader {
	mediaType, params, err := mime.ParseMediaType(header.Get("Content-Type"))
	if err == nil && strings.HasPrefix(mediaType, "multipart/") {
		return body
	}

	switch strings.ToLower(strings.TrimSpace(header.Get("Content-Transfer-Encoding"))) {
	case "base64":
		body = base64.NewDecoder(base64.StdEncoding, &newlineStripper{r: body})
	case "quoted-printable":
		body = quotedprintable.NewReader(body)
	}

	if label := params["charset"]; err == nil && label != "" {
		if converted, convErr := charset.NewReaderLabel(label, body); convErr == nil {
			body = converted
		}
	}

	return body
}

// newlineStripper removes the line breaks and spaces of wrapped base64 text.
type newlineStripper struct {
	r io.Reader
}

func (s *newlineStripper) Read(p []byte) (int, error) {
	for {
		n, err := s.r.Read(p)
		kept := 0
		for _, b := range p[:n] {
			if b != '\r' && b != '\n' && b != ' ' && b != '\t' {
				p[kept] = b
				kept++
			}
		}
		if kept > 0 || err != nil {
			return kept, err
		}
	}
}
