package tools

import "testing"

func TestIncReadStat(t *testing.T) {
	t.Parallel()

	before := GetReadStat()
	IncReadStat()
	IncReadStat()

	if got := GetReadStat(); got != before+2 {
		t.Fatalf("GetReadStat() = %d, want %d", got, before+2)
	}
}
