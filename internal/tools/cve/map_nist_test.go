package cve

import (
	"strings"
	"testing"

	"github.com/wmentor/go-magnetar/internal/adapter/nist"
)

func TestMapNISTToVulnerability(t *testing.T) {
	t.Parallel()

	got := mapNISTToVulnerability(&nist.CVE{
		ID:           "CVE-2019-0001",
		Description:  "description",
		Published:    "2019-01-02T10:00:00.000",
		Modified:     "2024-05-06T07:08:09.000",
		BaseScore:    9.8,
		BaseSeverity: "CRITICAL",
		References:   []nist.Reference{{URL: "https://example.com/a"}, {URL: "https://example.com/b"}},
	})

	if got.ID != "CVE-2019-0001" || got.Summary != "description" || got.BaseScore != 9.8 || got.BaseSeverity != "CRITICAL" {
		t.Errorf("unexpected vulnerability: %+v", got)
	}
	if got.Published != "2019-01-02T10:00:00.000" || got.Modified != "2024-05-06T07:08:09.000" {
		t.Errorf("dates not mapped: published=%q modified=%q", got.Published, got.Modified)
	}
	if len(got.References) != 2 || got.References[1].URL != "https://example.com/b" {
		t.Errorf("references not mapped: %+v", got.References)
	}

	md := formatVulnerabilityMarkdown(&got)
	for _, want := range []string{"**Modified:** 2024-05-06T07:08:09.000", "**CVSS Score:** 9.8 CRITICAL"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown is missing %q:\n%s", want, md)
		}
	}
}

func TestMapNISTToVulnerabilityWithoutReferences(t *testing.T) {
	t.Parallel()

	got := mapNISTToVulnerability(&nist.CVE{ID: "CVE-2019-0002"})

	if got.ID != "CVE-2019-0002" || len(got.References) != 0 {
		t.Errorf("unexpected vulnerability: %+v", got)
	}
}
