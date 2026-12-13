package chromem

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// ParseDataDir parses the chromem data directory path.
// Only a leading "~/" (or a bare "~") is expanded to the home directory;
// a "~" anywhere else in the path is left untouched.
func ParseDataDir(dataDir string) (string, error) {
	if dataDir == "" {
		return "", fmt.Errorf("data_dir is required")
	}

	if dataDir != "~" && !strings.HasPrefix(dataDir, "~/") {
		return dataDir, nil
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory for chromem data_dir: %w", err)
	}

	return filepath.Join(homeDir, strings.TrimPrefix(dataDir, "~")), nil
}

// Preview returns the first n runes of s followed by "…" if s was truncated.
func Preview(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "…"
}

// CosineSimilarity computes the cosine similarity between two vectors.
func CosineSimilarity(a, b []float32) float32 {
	if len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		normA += float64(a[i]) * float64(a[i])
		normB += float64(b[i]) * float64(b[i])
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return float32(dot / (math.Sqrt(normA) * math.Sqrt(normB)))
}
