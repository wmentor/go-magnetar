package imap

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseMessage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		raw         string
		body        string
		attachments []string
		wantErr     bool
	}{
		{name: "plain", raw: "From: Alice <alice@example.com>\r\nTo: Bob <bob@example.com>\r\nSubject: Hello\r\nContent-Type: text/plain\r\n\r\nHello Bob", body: "Hello Bob"},
		{name: "html and attachment", raw: "From: a@example.com\r\nSubject: Report\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=outer\r\n\r\n--outer\r\nContent-Type: text/html\r\n\r\n<p>Hello <strong>Bob</strong></p>\r\n--outer\r\nContent-Type: application/octet-stream\r\nContent-Disposition: attachment; filename=report.pdf\r\n\r\nPDF\r\n--outer--\r\n", body: "Hello **Bob**", attachments: []string{"report.pdf"}},
		{name: "malformed", raw: "broken-header\r\n\r\n", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result, err := parseMessage([]byte(tt.raw))
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.body, result.Body)
			assert.Equal(t, tt.attachments, result.Attachments)
		})
	}
}
