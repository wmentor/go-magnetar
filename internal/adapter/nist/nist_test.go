package nist

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// mockClient implements ClientHTTP interface for testing.
type mockClient struct {
	resp *http.Response
	err  error
}

func (m *mockClient) Do(req *http.Request) (*http.Response, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.resp, nil
}

func TestAdapter_Get_EmptyCveID(t *testing.T) {
	t.Parallel()

	adapter := NewAdapter(&mockClient{})

	ctx := context.Background()
	cve, err := adapter.Get(ctx, "")

	require.ErrorIs(t, err, ErrCveIDRequired)
	require.Nil(t, cve)
	require.Contains(t, err.Error(), "cveID is required")
}

func TestAdapter_Get_WithMockClient(t *testing.T) {
	t.Parallel()

	// Create a mock response matching the NIST API structure
	responseData := Response{
		ResultsPerPage: 1,
		TotalResults:   1,
		Vulnerabilities: []Vulnerability{{CVE: CVEData{
			ID:           "CVE-2026-78659",
			Descriptions: []Description{{Lang: "en", Value: "Test description"}},
			Published:    "2026-10-15T00:00:00Z",
			Metrics: Metrics{
				CvssMetricV31: []CvssMetric{{CvssData: CvssData{
					Version:      "3.1",
					BaseScore:    7.5,
					BaseSeverity: "HIGH",
				}}},
			},
			References: []Reference{{URL: "https://example.com"}},
		}}},
	}
	jsonData, err := json.Marshal(responseData)
	require.NoError(t, err)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(string(jsonData))),
		Header:     make(http.Header),
	}
	resp.Header.Set("Content-Type", "application/json")

	mock := &mockClient{resp: resp}
	adapter := NewAdapter(mock)

	ctx := context.Background()
	cve, err := adapter.Get(ctx, "CVE-2026-78659")

	require.NoError(t, err)
	require.Equal(t, "CVE-2026-78659", cve.ID)
	require.Equal(t, "Test description", cve.Description)
	require.Equal(t, 7.5, cve.BaseScore)
	require.Equal(t, "HIGH", cve.BaseSeverity)
	require.Equal(t, "2026-10-15T00:00:00Z", cve.Published)
}

func TestAdapter_Get_LimiterWaitError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		ctx     context.Context
		wantErr string
	}{
		{
			name:    "context canceled",
			ctx:     canceledContext(),
			wantErr: "nist.Adapter.Get: context canceled",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			adapter := NewAdapter(&mockClient{})
			cve, err := adapter.Get(tt.ctx, "CVE-2026-78659")
			require.Error(t, err)
			require.Nil(t, cve)
			require.Equal(t, tt.wantErr, err.Error())
		})
	}
}

func canceledContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestAdapter_extractCVE_Scores(t *testing.T) {
	t.Parallel()

	metric := func(version string, score float64, severity string) []CvssMetric {
		return []CvssMetric{{CvssData: CvssData{Version: version, BaseScore: score, BaseSeverity: severity}}}
	}

	tests := []struct {
		name         string
		metrics      Metrics
		wantScore    float64
		wantSeverity string
	}{
		{"no metrics", Metrics{}, 0, ""},
		{"3.1 only", Metrics{CvssMetricV31: metric("3.1", 7.5, "HIGH")}, 7.5, "HIGH"},
		{"4.0 only", Metrics{CvssMetricV40: metric("4.0", 6.9, "MEDIUM")}, 6.9, "MEDIUM"},
		{"3.0 only, as on CVEs scored in 2016-2019", Metrics{CvssMetricV30: metric("3.0", 9.8, "CRITICAL")}, 9.8, "CRITICAL"},
		{
			"3.1 wins over 4.0 and 3.0",
			Metrics{CvssMetricV31: metric("3.1", 7.5, "HIGH"), CvssMetricV40: metric("4.0", 6.9, "MEDIUM"), CvssMetricV30: metric("3.0", 9.8, "CRITICAL")},
			7.5, "HIGH",
		},
		{
			"4.0 wins over 3.0",
			Metrics{CvssMetricV40: metric("4.0", 6.9, "MEDIUM"), CvssMetricV30: metric("3.0", 9.8, "CRITICAL")},
			6.9, "MEDIUM",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := (&Adapter{}).extractCVE(CVEData{ID: "CVE-2019-0001", Metrics: tt.metrics})

			require.Equal(t, tt.wantScore, got.BaseScore)
			require.Equal(t, tt.wantSeverity, got.BaseSeverity)
		})
	}
}

func TestResponse_DecodesNVDFields(t *testing.T) {
	t.Parallel()

	// the field names are the ones the NVD 2.0 API returns
	const body = `{"resultsPerPage":1,"totalResults":1,"vulnerabilities":[{"cve":{
		"id":"CVE-2019-0001",
		"published":"2019-01-02T10:00:00.000",
		"lastModified":"2024-05-06T07:08:09.000",
		"descriptions":[{"lang":"es","value":"descripcion"},{"lang":"en","value":"description"}],
		"metrics":{"cvssMetricV30":[{"cvssData":{"version":"3.0","baseScore":9.8,"baseSeverity":"CRITICAL"}}]},
		"references":[{"url":"https://example.com/a"}]}}]}`

	var resp Response
	require.NoError(t, json.Unmarshal([]byte(body), &resp))

	got := (&Adapter{}).extractCVE(resp.Vulnerabilities[0].CVE)

	require.Equal(t, "CVE-2019-0001", got.ID)
	require.Equal(t, "description", got.Description)
	require.Equal(t, "2019-01-02T10:00:00.000", got.Published)
	require.Equal(t, "2024-05-06T07:08:09.000", got.Modified)
	require.Equal(t, 9.8, got.BaseScore)
	require.Equal(t, "CRITICAL", got.BaseSeverity)
}
