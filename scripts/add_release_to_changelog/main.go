//go:build ignore

// Command add_release_to_changelog prepares a new release in CHANGELOG.md.
//
// It is a Go rewrite of scripts/add_release_to_changelog.sh and is run via:
//
//	go run scripts/add_release_to_changelog.go [--no-commit]
//
// The program:
//  1. Verifies required external tools (git, git-cliff) are available.
//  2. Ensures the working tree is clean (unless --no-commit).
//  3. Resolves commit author emails to GitHub logins (with GITHUB_TOKEN-based
//     API fallbacks).
//  4. Runs git-cliff to bump the version and prepend the changelog entry.
//  5. Appends a "### 👥 Contributors" section with avatar images to the
//     newest release entry.
//  6. Commits the result (unless --no-commit).
//
// External dependencies: git and git-cliff must be installed. GitHub API
// lookups use net/http (no curl/jq required).
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	githubAPIBase = "https://api.github.com"
	httpTimeout   = 30 * time.Second
)

// loginCount is a GitHub login with the aggregated commit count.
type loginCount struct {
	Login string
	Count int
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run() error {
	noCommit := false
	fs := flag.NewFlagSet("add_release_to_changelog", flag.ContinueOnError)
	fs.BoolVar(&noCommit, "no-commit", false, "skip git add / commit")
	fs.BoolVar(&noCommit, "n", false, "skip git add / commit (shorthand)")
	if err := fs.Parse(os.Args[1:]); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unknown argument: %s", fs.Arg(0))
	}

	fmt.Println("check required commands")
	for _, tool := range []string{"git", "git-cliff"} {
		if _, err := exec.LookPath(tool); err != nil {
			return fmt.Errorf("%s is required", tool)
		}
	}

	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}
	fmt.Println("work directory:", wd)

	if !noCommit {
		fmt.Println("check uncommited changes")
		if err := gitQuiet("diff", "--quiet", "HEAD"); err != nil {
			return fmt.Errorf("found local changes")
		}
	}

	owner, name, err := parseGitHubRemote()
	if err != nil {
		return err
	}
	fmt.Printf("github repo: %s/%s\n", owner, name)

	lastTag, err := lastGitTag()
	if err != nil {
		return err
	}
	commitRange := "HEAD"
	if lastTag != "" {
		commitRange = lastTag + "..HEAD"
	}
	fmt.Println("collecting contributors from commits:", commitRange)

	// Step 1: collect commit counts per email, sorted by count descending.
	emailCounts, err := collectEmailCounts(commitRange)
	if err != nil {
		return err
	}

	// Step 2: resolve each email to a GitHub login and aggregate per login.
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		fmt.Println("Warning: GITHUB_TOKEN is not set. Some email addresses may not be resolved.")
		fmt.Println("To enable API lookups, set GITHUB_TOKEN: export GITHUB_TOKEN=...")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	logins := resolveLogins(ctx, emailCounts, owner, name, token)
	if len(logins) == 0 {
		fmt.Println("resolved 0 contributor(s)")
	} else {
		fmt.Printf("resolved %d contributor(s)\n", len(logins))
	}

	// Determine the next release tag.
	nextTag, err := gitOutput("cliff", "--bumped-version")
	if err != nil {
		return fmt.Errorf("git cliff --bumped-version: %w", err)
	}
	nextTag = strings.TrimSpace(nextTag)
	fmt.Println("new release tag:", nextTag)

	fmt.Println("update changelog")
	cliff := exec.Command("git", "cliff", "-u", "--tag", nextTag, "--prepend", "CHANGELOG.md")
	cliff.Stdout = os.Stdout
	cliff.Stderr = os.Stderr
	if err := cliff.Run(); err != nil {
		return fmt.Errorf("git cliff: %w", err)
	}

	// Insert the contributors section at the end of the newest release entry.
	if len(logins) > 0 {
		if err := insertContributors("CHANGELOG.md", logins); err != nil {
			return err
		}
		fmt.Println("contributors section appended to changelog")
	}

	if noCommit {
		fmt.Println("skipping git add / commit (--no-commit)")
		return nil
	}

	if err := gitQuiet("add", "CHANGELOG.md"); err != nil {
		return fmt.Errorf("git add: %w", err)
	}
	if err := gitQuiet("commit", "-m", "chore(release): prepare for "+nextTag); err != nil {
		return fmt.Errorf("git commit: %w", err)
	}
	return nil
}

// gitQuiet runs a git command, discarding output; returns error on failure.
func gitQuiet(args ...string) error {
	cmd := exec.Command("git", args...)
	return cmd.Run()
}

// gitOutput runs a git command and returns its trimmed stdout.
func gitOutput(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// parseGitHubRemote extracts owner and repository name from the origin remote.
// Supports both git@github.com:owner/repo.git and https://github.com/owner/repo.git.
func parseGitHubRemote() (owner, name string, err error) {
	remote, err := gitOutput("remote", "get-url", "origin")
	if err != nil {
		return "", "", fmt.Errorf("failed to get origin remote URL: %w", err)
	}

	remote = strings.TrimSuffix(remote, ".git")
	re := regexp.MustCompile(`github\.com[:/]([^/]+)/([^/]+)$`)
	m := re.FindStringSubmatch(remote)
	if m == nil {
		return "", "", fmt.Errorf("cannot parse GitHub owner/repo from remote URL: %s", remote)
	}
	return m[1], m[2], nil
}

// lastGitTag returns the most recent tag, or an empty string if there are none.
func lastGitTag() (string, error) {
	out, err := gitOutput("describe", "--tags", "--abbrev=0")
	if err != nil {
		return "", nil // no tags yet
	}
	return out, nil
}

// collectEmailCounts runs git log and returns commit counts per author email,
// sorted by count descending.
func collectEmailCounts(commitRange string) ([]loginCount, error) {
	out, err := gitOutput("log", "--format=%ae", commitRange)
	if err != nil {
		return nil, fmt.Errorf("git log: %w", err)
	}

	counts := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		email := strings.TrimSpace(line)
		if email == "" {
			continue
		}
		counts[email]++
	}

	result := make([]loginCount, 0, len(counts))
	for email, count := range counts {
		result = append(result, loginCount{Login: email, Count: count})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Count != result[j].Count {
			return result[i].Count > result[j].Count
		}
		return result[i].Login < result[j].Login
	})
	return result, nil
}

var (
	// ID+login@users.noreply.github.com
	noreplyPlusRe = regexp.MustCompile(`^\d+\+(.+)@users\.noreply\.github\.com$`)
	// ID@users.noreply.github.com (legacy format)
	noreplyIDRe = regexp.MustCompile(`^(\d+)@users\.noreply\.github\.com$`)
)

// resolveLogins maps each email to a GitHub login, aggregating counts per
// login and returning the result sorted by count descending. Unresolved
// emails are skipped with a warning.
func resolveLogins(ctx context.Context, emails []loginCount, owner, name, token string) []loginCount {
	byLogin := map[string]int{}
	order := []string{}

	for _, ec := range emails {
		email := ec.Login // reuse field: email address
		login := resolveLogin(ctx, email, owner, name, token)
		if login == "" {
			fmt.Printf("  warning: could not resolve GitHub login for %s (set GITHUB_TOKEN to enable API lookups)\n", email)
			continue
		}
		if _, ok := byLogin[login]; !ok {
			order = append(order, login)
		}
		byLogin[login] += ec.Count
		if len(order) > 1 && byLogin[login] > ec.Count {
			// merged case: multiple emails resolved to the same login
			fmt.Printf("  merged:   %s (%d commits) -> @%s (total: %d)\n", email, ec.Count, login, byLogin[login])
		} else {
			fmt.Printf("  resolved: %s (%d commits) -> @%s\n", email, ec.Count, login)
		}
	}

	result := make([]loginCount, 0, len(order))
	for _, login := range order {
		result = append(result, loginCount{Login: login, Count: byLogin[login]})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Count != result[j].Count {
			return result[i].Count > result[j].Count
		}
		return result[i].Login < result[j].Login
	})
	return result
}

// resolveLogin resolves a single email address to a GitHub login using the
// same fallback chain as the original shell script:
//  1. ID+login@users.noreply.github.com — extract login from the email.
//  2. ID@users.noreply.github.com — GET /user/{id} (public, no token needed).
//  3. Regular email + GITHUB_TOKEN — GET /search/users?q={email}+in:email.
//  4. Regular email + GITHUB_TOKEN — GET /repos/{owner}/{name}/commits?author={email}.
//
// Returns an empty string if the login could not be resolved.
func resolveLogin(ctx context.Context, email, owner, name, token string) string {
	if m := noreplyPlusRe.FindStringSubmatch(email); m != nil {
		return m[1]
	}
	if m := noreplyIDRe.FindStringSubmatch(email); m != nil {
		var resp struct {
			Login string `json:"login"`
		}
		if err := getJSON(ctx, githubAPIBase+"/user/"+m[1], token, &resp); err == nil && resp.Login != "" {
			return resp.Login
		}
	}
	if token == "" {
		return ""
	}

	// Case 3: search users by email.
	q := url.QueryEscape(email) + "+in:email"
	var search struct {
		Items []struct {
			Login string `json:"login"`
		} `json:"items"`
	}
	if err := getJSON(ctx, githubAPIBase+"/search/users?q="+q, token, &search); err == nil && len(search.Items) > 0 {
		return search.Items[0].Login
	}

	// Case 4: look up author via repository commits API.
	var commits []struct {
		Author struct {
			Login string `json:"login"`
		} `json:"author"`
	}
	commitsURL := fmt.Sprintf("%s/repos/%s/%s/commits?author=%s&per_page=1",
		githubAPIBase, owner, name, url.QueryEscape(email))
	if err := getJSON(ctx, commitsURL, token, &commits); err == nil && len(commits) > 0 {
		return commits[0].Author.Login
	}
	return ""
}

// getJSON performs a GET request and decodes the JSON response into dst.
func getJSON(ctx context.Context, rawURL, token string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("github api: %s returned status %d", rawURL, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}

// insertContributors appends a "### 👥 Contributors" section with avatar
// images to the end of the newest release entry in the changelog file.
// The section is inserted before the second "## [" header, or at the end of
// the file if there is only one release.
func insertContributors(changelogPath string, logins []loginCount) error {
	data, err := os.ReadFile(changelogPath)
	if err != nil {
		return fmt.Errorf("read changelog: %w", err)
	}

	content := insertContributorsInto(string(data), logins)
	if err := os.WriteFile(changelogPath, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write changelog: %w", err)
	}
	return nil
}

// insertContributorsInto is the pure logic behind insertContributors,
// exposed for unit testing.
func insertContributorsInto(changelog string, logins []loginCount) string {
	block := contributorsBlock(logins)

	lines := strings.Split(changelog, "\n")
	var out []string
	seenFirst, inserted := false, false
	releaseHeader := regexp.MustCompile(`^## \[`)

	for _, line := range lines {
		if releaseHeader.MatchString(line) {
			if seenFirst && !inserted {
				// Second release header found — insert contributors before it.
				out = append(out, "", strings.TrimRight(block, "\n"), "")
				inserted = true
			}
			seenFirst = true
		}
		out = append(out, line)
	}

	if !inserted && seenFirst {
		// Only one release in the file — append contributors at the end.
		out = append(out, "", strings.TrimRight(block, "\n"))
	}
	return strings.Join(out, "\n")
}

// contributorsBlock builds the "### 👥 Contributors" markdown section with
// the avatar row, matching the markup produced by the original shell script.
func contributorsBlock(logins []loginCount) string {
	var sb strings.Builder
	sb.WriteString("### 👥 Contributors\n\n")
	sb.WriteString("<div align=\"left\" style=\"padding-left: 20px;\">\n")
	for _, lc := range logins {
		sb.WriteString(avatarHTML(lc.Login))
		sb.WriteString(" ")
	}
	sb.WriteString("\n</div><br/><br/>\n")
	return sb.String()
}

// avatarHTML renders a single contributor avatar link.
func avatarHTML(login string) string {
	return fmt.Sprintf(
		"<a href=\"https://github.com/%s\" data-hovercard-type=\"user\" data-hovercard-url=\"/users/%s/hovercard\" "+
			"data-octo-click=\"hovercard-link-click\" data-octo-dimensions=\"link_type:self\" aria-keyshortcuts=\"Alt+ArrowUp\">"+
			"<img src=\"https://avatars.githubusercontent.com/%s?v=4&s=64\" width=\"32\" height=\"32\" "+
			"data-view-component=\"true\" class=\"avatar-user\" alt=\"@%s\" title=\"@%s\" "+
			"style=\"border-radius: 50%% !important;\"></a>",
		login, login, login, login, login)
}
