package websearch_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin/testdata"
	"github.com/wmentor/go-magnetar/internal/tools/web/websearch"
)

// TestWebSearch_RejectsEmptyQuery checks issue #696: a blank query must be
// refused before any request is made to DuckDuckGo.
func TestWebSearch_RejectsEmptyQuery(t *testing.T) {
	t.Parallel()

	cfg := newTestConfig(t)
	printerInstance := newTestPrinter()
	factory := testdata.NewClientFactory(t)

	state := newStateWithWebProcStore()
	calls := 0
	state.WebProcStore.AddProcessorFunc(func(_ context.Context, _ string) (string, error) {
		calls++
		return "processed", nil
	})

	tool := websearch.NewTool(cfg, printerInstance, factory, state)

	for _, query := range []string{"", " ", "   ", "\t\n", " \t "} {
		got, err := tool.WebSearch(context.Background(), &websearch.Params{Query: query})

		require.Error(t, err, "query %q must be refused", query)
		require.Contains(t, err.Error(), "empty query")
		require.Nil(t, got)
	}

	require.Zero(t, calls, "a blank query must not reach the web processor")
}

// TestWebSearch_AppliesItsOwnTimeout checks issue #696: the tool must bound the
// search with its own deadline instead of waiting for the caller's context.
func TestWebSearch_AppliesItsOwnTimeout(t *testing.T) {
	t.Parallel()

	cfg := newTestConfig(t)
	printerInstance := newTestPrinter()
	factory := testdata.NewClientFactory(t)

	state := newStateWithWebProcStore()
	state.WebProcStore.AddProcessorFunc(func(ctx context.Context, _ string) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	})

	tool := websearch.NewTool(cfg, printerInstance, factory, state)
	tool.SetTimeout(200 * time.Millisecond)

	// The caller's deadline is far longer than the tool's own, so a search that
	// only honours the caller's context takes about six seconds.
	parent, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	start := time.Now()
	got, err := tool.WebSearch(parent, &websearch.Params{Query: "slow search"})
	elapsed := time.Since(start)

	require.Error(t, err)
	require.Nil(t, got)
	require.Less(t, elapsed, 2*time.Second,
		"web_search waited %s: it did not apply its own timeout", elapsed)
}
