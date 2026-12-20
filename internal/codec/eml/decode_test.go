package eml

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readEML(t *testing.T, content string) string {
	t.Helper()

	filename := filepath.Join(t.TempDir(), "message.eml")
	if err := os.WriteFile(filename, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	data, err := (&Codec{}).ReadFile(filename)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}

	return data
}

func TestCodec_ReadFile_EncodedHeaders(t *testing.T) {
	t.Parallel()

	data := readEML(t, "From: =?UTF-8?Q?Jos=C3=A9_Mu=C3=B1oz?= <jose@example.com>\r\n"+
		"To: =?ISO-8859-1?Q?Andr=E9?= <andre@example.com>\r\n"+
		"Subject: =?UTF-8?B?0J/RgNC40LLQtdGCLCDQvNC40YA=?=\r\n"+
		"Date: Wed, 28 Oct 2026 00:00:00 +0000\r\n"+
		"\r\nbody\r\n")

	for _, want := range []string{
		"Subject: Привет, мир\n",
		"From:    José Muñoz <jose@example.com>\n",
		"To:      André <andre@example.com>\n",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("output is missing %q:\n%s", want, data)
		}
	}
}

func TestCodec_ReadFile_UndecodableHeaderIsKept(t *testing.T) {
	t.Parallel()

	data := readEML(t, "From: a@example.com\r\nSubject: =?no-such-charset?Q?abc?=\r\n\r\nbody\r\n")

	if !strings.Contains(data, "Subject: =?no-such-charset?Q?abc?=\n") {
		t.Errorf("an undecodable subject should be printed as it is:\n%s", data)
	}
}

func TestCodec_ReadFile_TransferEncodings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		headers string
		body    string
		want    string
	}{
		{
			name:    "base64 wrapped over lines",
			headers: "Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n",
			body:    "SGVsbG8s\r\nIHdvcmxkIOKAkyDQv9GA\r\n0LjQstC10YI=\r\n",
			want:    "Hello, world – привет",
		},
		{
			name:    "quoted-printable with a soft line break",
			headers: "Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n",
			body:    "Caf=C3=A9 is a long=\r\n word\r\n",
			want:    "Café is a long word",
		},
		{
			name:    "latin-1 text",
			headers: "Content-Type: text/plain; charset=iso-8859-1\r\nContent-Transfer-Encoding: quoted-printable\r\n",
			body:    "Fran=E7ais\r\n",
			want:    "Français",
		},
		{
			name:    "no encoding is left alone",
			headers: "Content-Type: text/plain\r\n",
			body:    "plain =C3=A9 text\r\n",
			want:    "plain =C3=A9 text",
		},
		{
			name:    "unknown encoding is left alone",
			headers: "Content-Transfer-Encoding: x-weird\r\n",
			body:    "as is\r\n",
			want:    "as is",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data := readEML(t, "From: a@example.com\r\nSubject: s\r\n"+tt.headers+"\r\n"+tt.body)

			if !strings.Contains(data, "Raw Body:\n\n"+tt.want) {
				t.Errorf("body is not %q:\n%s", tt.want, data)
			}
		})
	}
}

func TestCodec_ReadFile_MultipartStaysRaw(t *testing.T) {
	t.Parallel()

	data := readEML(t, "From: a@example.com\r\nSubject: s\r\n"+
		"Content-Type: multipart/mixed; boundary=\"b1\"\r\nContent-Transfer-Encoding: base64\r\n\r\n"+
		"--b1\r\nContent-Type: text/plain\r\n\r\nhello\r\n--b1--\r\n")

	if !strings.Contains(data, "--b1\r\nContent-Type: text/plain\r\n\r\nhello") {
		t.Errorf("a multipart body should not be decoded:\n%s", data)
	}
}
