package webfetch

import (
	"io"
	"os"
	"os/signal"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wmentor/go-magnetar/internal/plugin"
	"github.com/wmentor/go-magnetar/internal/plugin/testdata"
	"github.com/wmentor/go-magnetar/internal/printer"
)

func TestMimeCodecWorkWriteFailureClosesTempFile(t *testing.T) {
	const maxFileSize = 1

	originalLimit := &syscall.Rlimit{}
	require.NoError(t, syscall.Getrlimit(syscall.RLIMIT_FSIZE, originalLimit))
	if originalLimit.Max < maxFileSize {
		t.Skip("file size limit is too small to trigger a write failure")
	}

	limit := &syscall.Rlimit{Cur: maxFileSize, Max: originalLimit.Max}
	require.NoError(t, syscall.Setrlimit(syscall.RLIMIT_FSIZE, limit))
	t.Cleanup(func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, originalLimit); err != nil {
			t.Errorf("restore file size limit: %v", err)
		}
	})

	signal.Ignore(syscall.SIGXFSZ)
	t.Cleanup(func() {
		signal.Reset(syscall.SIGXFSZ)
	})

	// Trigger SIGXFSZ once before measuring so one-time runtime setup does not
	// affect the file descriptor counts around the operation under test.
	warmupFile, err := os.CreateTemp("", "magnetar-warmup-")
	require.NoError(t, err)
	warmupName := warmupFile.Name()
	t.Cleanup(func() {
		_ = warmupFile.Close()
		_ = os.Remove(warmupName)
	})
	_, err = warmupFile.Write([]byte("content exceeds the file size limit"))
	require.Error(t, err)
	require.NoError(t, warmupFile.Close())
	require.NoError(t, os.Remove(warmupName))

	countFileDescriptors := func() int {
		entries, err := os.ReadDir("/proc/self/fd")
		require.NoError(t, err)
		return len(entries)
	}

	tool := NewTool(testdata.NewConfig(t), printer.New(io.Discard, false), testdata.NewClientFactory(t), &plugin.State{})
	before := countFileDescriptors()
	got, err := tool.mimeCodecWork(fakeReadCodec{}, []byte("content exceeds the file size limit"))
	require.ErrorContains(t, err, "write temp file error")
	assert.Empty(t, got)
	assert.Equal(t, before, countFileDescriptors(), "temporary file descriptor should be closed after a write error")
}
