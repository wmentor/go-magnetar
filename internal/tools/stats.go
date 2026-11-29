package tools

import "sync/atomic"

// readStat counts file access operations. It is shared by every tool that
// reads file content — file_read, archive_list and archive_read — so that the
// /stat command reports a single, accurate figure for all of them.
var readStat atomic.Int64

// IncReadStat records one file access operation.
func IncReadStat() {
	readStat.Add(1)
}

// GetReadStat returns the total number of file access operations.
func GetReadStat() int64 {
	return readStat.Load()
}
