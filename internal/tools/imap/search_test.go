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
		{name: "filters", params: &SearchParams{From: "a@example.com", To: "b@example.com", Subject: "hello", Since: "2026-01-01", Before: "2026-02-01", Unseen: true, Flagged: true, Query: "report"}, check: func(t *testing.T, c *imaplib.SearchCriteria) {
			t.Helper()
			assert.Len(t, c.Header, 3)
			assert.Equal(t, []imaplib.Flag{imaplib.FlagSeen}, c.NotFlag)
			assert.Equal(t, []imaplib.Flag{imaplib.FlagFlagged}, c.Flag)
			assert.Equal(t, []string{"report"}, c.Text)
			assert.Equal(t, 1, c.Since.Day())
			assert.Equal(t, time.February, c.Before.Month())
		}},
		{name: "bad since", params: &SearchParams{Since: "yesterday"}, wantErr: true},
		{name: "bad before", params: &SearchParams{Before: "2026-02-30"}, wantErr: true},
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
