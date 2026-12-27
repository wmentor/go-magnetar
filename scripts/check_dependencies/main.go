// check_dependencies reads go.mod and prints direct dependencies that have
// newer versions available, in the format: package cur_ver -> new_ver
//
// go.mod is parsed with golang.org/x/mod/modfile; new versions are resolved
// via the Go module proxy (GOPROXY).
//
// Usage:
//
//	go run scripts/check_dependencies.go [-mod file]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

const (
	defaultProxyTimeout = 15 * time.Second
	defaultGoproxy      = "https://proxy.golang.org"
)

func main() {
	modFile := flag.String("mod", "go.mod", "path to go.mod file")
	flag.Parse()

	reqs, err := directRequires(*modFile)
	if err != nil {
		log.Fatalf("read go.mod: %v", err)
	}
	if len(reqs) == 0 {
		fmt.Fprintln(os.Stderr, "no direct dependencies found")
		return
	}

	// Check packages in alphabetical order (case-insensitive).
	sort.Slice(reqs, func(i, j int) bool {
		return strings.ToLower(reqs[i].Mod.Path) < strings.ToLower(reqs[j].Mod.Path)
	})

	proxy := proxyBase()
	client := &http.Client{Timeout: defaultProxyTimeout}

	found := 0
	for _, req := range reqs {
		modPath, version := req.Mod.Path, req.Mod.Version
		latest, err := latestVersion(context.Background(), client, proxy, modPath, version)
		if err != nil {
			// Report the error and continue with the next package.
			fmt.Fprintf(os.Stderr, "error: %s: %v\n", modPath, err)
			continue
		}
		if latest != "" && latest != version {
			found++
			fmt.Printf("%s %s -> %s\n", modPath, version, latest)
		}
	}

	if found == 0 {
		fmt.Println("all dependencies are up to date")
	}
}

// directRequires parses go.mod and returns direct requirements (module path + version).
func directRequires(path string) ([]*modfile.Require, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	mod, err := modfile.Parse(path, data, nil)
	if err != nil {
		return nil, err
	}

	var reqs []*modfile.Require
	for _, r := range mod.Require {
		if r.Indirect {
			continue
		}
		reqs = append(reqs, r)
	}
	return reqs, nil
}

// proxyBase returns the configured GOPROXY base URL (first non-"off"/"direct" entry).
func proxyBase() string {
	proxy := os.Getenv("GOPROXY")
	if proxy == "" {
		return defaultGoproxy
	}
	for p := range strings.SplitSeq(proxy, ",") {
		p = strings.TrimSpace(p)
		if p != "" && p != "off" && p != "direct" {
			return strings.TrimSuffix(p, "/")
		}
	}
	return defaultGoproxy
}

// latestVersion queries the proxy @latest endpoint and returns the newest
// valid semver version reported for the module.
func latestVersion(ctx context.Context, client *http.Client, proxy, modPath, _ string) (string, error) {
	url := fmt.Sprintf("%s/%s/@latest", proxy, escapePath(modPath))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("create proxy request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("proxy request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", nil
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("proxy returned status %d", resp.StatusCode)
	}

	var info struct {
		Version string `json:"Version"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return "", fmt.Errorf("decode proxy response: %w", err)
	}
	if !semver.IsValid(info.Version) {
		return "", nil
	}
	return info.Version, nil
}

// escapePath applies the module path escaping rules from the proxy protocol:
// uppercase letters are replaced with "!lowercase".
func escapePath(p string) string {
	var sb strings.Builder
	for _, r := range p {
		if r >= 'A' && r <= 'Z' {
			sb.WriteRune('!')
			sb.WriteRune(r + ('a' - 'A'))
			continue
		}
		sb.WriteRune(r)
	}
	return sb.String()
}
