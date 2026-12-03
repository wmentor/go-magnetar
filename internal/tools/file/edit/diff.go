package edit

import (
	"strings"
)

// diffOp represents a single diff operation.
type diffOp int

const (
	diffEqual  diffOp = 0
	diffInsert diffOp = 1
	diffDelete diffOp = 2
)

// diffLine represents a single line in the diff output.
type diffLine struct {
	op   diffOp
	text string
}

// computeDiff computes a line-level diff between oldText and newText
// using the Longest Common Subsequence (LCS) algorithm.
func computeDiff(oldText, newText string) []diffLine {
	oldLines := splitLines(oldText)
	newLines := splitLines(newText)

	m, n := len(oldLines), len(newLines)

	// Build LCS table.
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if oldLines[i-1] == newLines[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else if dp[i-1][j] >= dp[i][j-1] {
				dp[i][j] = dp[i-1][j]
			} else {
				dp[i][j] = dp[i][j-1]
			}
		}
	}

	// Backtrack to build the diff.
	return backtrack(dp, oldLines, newLines)
}

// splitLines splits text into lines, preserving empty trailing lines
// so that the diff accurately represents the original content.
func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// backtrack reconstructs the diff sequence from the LCS table.
func backtrack(dp [][]int, oldLines, newLines []string) []diffLine {
	i, j := len(oldLines), len(newLines)
	var result []diffLine

	for i > 0 || j > 0 {
		if i > 0 && j > 0 && oldLines[i-1] == newLines[j-1] {
			result = append(result, diffLine{op: diffEqual, text: oldLines[i-1]})
			i--
			j--
		} else if j > 0 && (i == 0 || dp[i][j-1] >= dp[i-1][j]) {
			result = append(result, diffLine{op: diffInsert, text: newLines[j-1]})
			j--
		} else {
			result = append(result, diffLine{op: diffDelete, text: oldLines[i-1]})
			i--
		}
	}

	// Reverse the result since we built it backwards.
	for l, r := 0, len(result)-1; l < r; l, r = l+1, r-1 {
		result[l], result[r] = result[r], result[l]
	}

	return result
}

// ANSI color codes for terminal output.
const (
	ansiRed   = "\033[31m"
	ansiGreen = "\033[32m"
	ansiReset = "\033[0m"
)

// formatDiff renders the diff lines as a git-style colored string.
// Deleted lines are shown in red with a "- " prefix.
// Added lines are shown in green with a "+ " prefix.
// Unchanged lines are shown without color or prefix.
func formatDiff(lines []diffLine) string {
	var sb strings.Builder

	for _, line := range lines {
		switch line.op {
		case diffDelete:
			sb.WriteString(ansiRed)
			sb.WriteString("- ")
			sb.WriteString(line.text)
			sb.WriteString(ansiReset)
		case diffInsert:
			sb.WriteString(ansiGreen)
			sb.WriteString("+ ")
			sb.WriteString(line.text)
			sb.WriteString(ansiReset)
		case diffEqual:
			sb.WriteString("  ")
			sb.WriteString(line.text)
		}
		sb.WriteByte('\n')
	}

	return sb.String()
}
