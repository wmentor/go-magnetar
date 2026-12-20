package github

import (
	"strings"
	"testing"
)

func TestFormatPullRequestMarkdownReviews(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		state string
		want  []string
	}{
		{"approved", "APPROVED", []string{"### ✅ Review by @reviewer", "**Status:** APPROVED\n"}},
		{"changes requested", "CHANGES_REQUESTED", []string{"### 🔄 Review by @reviewer", "**Status:** CHANGES_REQUESTED\n"}},
		{"commented", "COMMENTED", []string{"### 💬 Review by @reviewer", "**Status:** COMMENTED\n"}},
		{"lower case is passed through", "approved", []string{"### ✅ Review by @reviewer", "**Status:** approved\n"}},
		{"dismissed has no icon of its own", "DISMISSED", []string{"### ⚪ Review by @reviewer", "**Status:** DISMISSED\n"}},
		{"empty state", "", []string{"### ⚪ Review by @reviewer", "**Status:** \n"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			review := PullRequestReview{State: tt.state, Body: "Looks fine.", Submitted: "2024-01-02T00:00:00Z"}
			review.User.Login = "reviewer"
			pr := &PullRequest{Number: 7, Title: "Fix it", State: "open", Reviews: []PullRequestReview{review}}

			got := (&GitHubTools{}).formatPullRequestMarkdown(pr)

			if !strings.Contains(got, "## Reviews (1)\n\n") {
				t.Errorf("missing reviews heading in %q", got)
			}
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("output is missing %q:\n%s", want, got)
				}
			}
			if !strings.Contains(got, "Looks fine.\n\n") || !strings.Contains(got, "**Submitted:** 2024-01-02T00:00:00Z\n") {
				t.Errorf("review body or date missing:\n%s", got)
			}
		})
	}
}

func TestFormatPullRequestMarkdownWithoutReviews(t *testing.T) {
	t.Parallel()

	pr := &PullRequest{Number: 7, Title: "Fix it", State: "open"}

	got := (&GitHubTools{}).formatPullRequestMarkdown(pr)

	if strings.Contains(got, "## Reviews") {
		t.Errorf("a pull request without reviews should have no reviews section:\n%s", got)
	}
	if !strings.HasPrefix(got, "# Pull Request #7: Fix it\n\n**Status:** open\n\n") {
		t.Errorf("unexpected header: %q", got)
	}
}
