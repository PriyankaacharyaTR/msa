package main

import (
	"bytes"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"observability/dashboard/internal/api"
)

func TestMetricsPageRendersLiveChartData(t *testing.T) {
	t.Setenv("TEMPLATES_DIR", "../templates")
	templates, err := loadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 15, 52, 0, 0, time.UTC)
	metrics := api.PagedResponse[api.AggregatedMetric]{
		Data: []api.AggregatedMetric{{MetricName: "payment.errors", Sum: 5, WindowStart: now}},
		Total: 1,
	}
	var page bytes.Buffer
	err = templates["metrics.html"].ExecuteTemplate(&page, "layout", map[string]any{
		"Page": "metrics", "Filters": url.Values{}, "Metrics": metrics, "Now": now,
	})
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?s)<script id="metrics-data" type="application/json">(.*?)</script>`).FindStringSubmatch(page.String())
	var result api.PagedResponse[api.AggregatedMetric]
	if len(match) != 2 || json.Unmarshal([]byte(match[1]), &result) != nil || len(result.Data) != 1 || result.Data[0].Sum != 5 {
		t.Fatal("metrics page did not supply the recorded failure count as chart JSON")
	}
	if !strings.Contains(page.String(), `datetime="2026-12-15T15:52:00Z"`) {
		t.Fatal("missing timezone on displayed timestamp")
	}
}
