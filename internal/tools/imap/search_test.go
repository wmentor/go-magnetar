package imap

import (
	"testing"
	"time"

	imaplib "github.com/emersion/go-imap/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSearchCriteria(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		params  *SearchParams
		wantErr bool
		check   func(*testing.T, *imaplib.SearchCriteria)
	}{
		{name: "empty", params: &SearchParams{}, check: func(t *testing.T, c *imaplib.SearchCriteria) { t.Helper(); assert.Empty(t, c.Header) }},
		{name: "filters", params: &SearchParams{From: testPointer(t, "a@example.com"), To: testPointer(t, "b@example.com"), Subject: testPointer(t, "hello"), Since: testPointer(t, "2026-01-01"), Before: testPointer(t, "2026-02-01"), Unseen: testPointer(t, true), Flagged: testPointer(t, true), Query: testPointer(t, "report")}, check: func(t *testing.T, c *imaplib.SearchCriteria) {
			t.Helper()
			assert.Len(t, c.Header, 3)
			assert.Equal(t, []imaplib.Flag{imaplib.FlagSeen}, c.NotFlag)
			assert.Equal(t, []imaplib.Flag{imaplib.FlagFlagged}, c.Flag)
			assert.Equal(t, []string{"report"}, c.Text)
			assert.Equal(t, 1, c.Since.Day())
			assert.Equal(t, time.February, c.Before.Month())
		}},
		{name: "bad since", params: &SearchParams{Since: testPointer(t, "yesterday")}, wantErr: true},
		{name: "bad before", params: &SearchParams{Before: testPointer(t, "2026-02-30")}, wantErr: true},
		{name: "nil", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c, err := searchCriteria(tt.params)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			tt.check(t, c)
		})
	}
}

func testPointer[T any](t *testing.T, value T) *T {
	t.Helper()
	return &value
}
