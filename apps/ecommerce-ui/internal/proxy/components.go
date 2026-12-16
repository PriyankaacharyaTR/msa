package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// ComponentEndpoints lists the platform components whose live status is
// surfaced next to the test-result links on the simulation page.
type ComponentEndpoints struct {
	Dashboard      string
	Prometheus     string
	Grafana        string
	RabbitMQ       string
	RabbitMQUser   string
	RabbitMQPass   string
	Tempo          string
	Loki           string
	OTelCollector  string
	Vector         string
}

// ComponentStatus is one probe result rendered in the UI.
type ComponentStatus struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Link    string `json:"link"`
	Up      bool   `json:"up"`
}

// ComponentStatuses probes every linked platform component in parallel and
// returns their real reachability and a live detail line (open alerts,
// Prometheus target health, RabbitMQ queue depth, ...). Nothing here is
// hardcoded: every field comes from a live API response.
func (c *Client) ComponentStatuses(ctx context.Context) []ComponentStatus {
	type task struct {
		name   string
		link   string
		probe  func(context.Context) (string, bool)
	}
	tasks := []task{
		{"ObsEngine", "http://localhost:8085/overview", c.probeObsEngine},
		{"Prometheus", "http://localhost:9090/graph", c.probePrometheus},
		{"Grafana", "http://localhost:3000/d/obs-platform-overview/observability-platform", c.probeGrafana},
		{"RabbitMQ", "http://localhost:15672/#/queues", c.probeRabbitMQ},
		{"Tempo", "http://localhost:3200/search", c.probeURL(c.components.Tempo + "/status")},
		{"Loki", "http://localhost:3100/ready", c.probeURL(c.components.Loki + "/ready")},
		{"OTel Collector", "http://localhost:8888/metrics", c.probeURL(c.components.OTelCollector + "/metrics")},
		{"Vector", "http://localhost:8686/health", c.probeURL(c.components.Vector + "/health")},
		{"Order service", "http://localhost:9003/orders", c.probeURL(c.orderURL + "/health")},
		{"Payment service", "http://localhost:9004/payments", c.probeURL(c.paymentURL + "/health")},
	}

	results := make([]ComponentStatus, len(tasks))
	var wg sync.WaitGroup
	for i, t := range tasks {
		wg.Add(1)
		go func(i int, t task) {
			defer wg.Done()
			probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			detail, up := t.probe(probeCtx)
			status := "down"
			if up {
				status = "up"
			}
			results[i] = ComponentStatus{Name: t.name, Status: status, Detail: detail, Link: t.link, Up: up}
		}(i, t)
	}
	wg.Wait()
	return results
}

func (c *Client) statusClient() *http.Client {
	return &http.Client{Timeout: 3 * time.Second}
}

func (c *Client) probeURL(url string) func(context.Context) (string, bool) {
	return func(ctx context.Context) (string, bool) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err.Error(), false
		}
		resp, err := c.statusClient().Do(req)
		if err != nil {
			return err.Error(), false
		}
		resp.Body.Close()
		if resp.StatusCode >= 400 {
			return resp.Status, false
		}
		return "reachable", true
	}
}

func (c *Client) probeObsEngine(ctx context.Context) (string, bool) {
	if _, ok := c.probeURL(c.components.Dashboard + "/health")(ctx); !ok {
		return "dashboard unreachable", false
	}
	var alerts struct {
		Total int `json:"total"`
	}
	if err := c.fetchStatusJSON(ctx, c.components.Dashboard+"/api/alerts?status=open&limit=1", "", "", &alerts); err != nil {
		return "alerts unavailable: " + err.Error(), true
	}
	return fmt.Sprintf("open alerts: %d", alerts.Total), true
}

func (c *Client) probePrometheus(ctx context.Context) (string, bool) {
	var targets struct {
		Data struct {
			ActiveTargets []struct {
				Health string `json:"health"`
			} `json:"activeTargets"`
		} `json:"data"`
	}
	if err := c.fetchStatusJSON(ctx, c.components.Prometheus+"/api/v1/targets", "", "", &targets); err != nil {
		return err.Error(), false
	}
	total := len(targets.Data.ActiveTargets)
	if total == 0 {
		return "no scrape targets", false
	}
	up := 0
	for _, t := range targets.Data.ActiveTargets {
		if t.Health == "up" {
			up++
		}
	}
	return fmt.Sprintf("targets up: %d/%d", up, total), true
}

func (c *Client) probeGrafana(ctx context.Context) (string, bool) {
	var health struct {
		Version string `json:"version"`
	}
	if err := c.fetchStatusJSON(ctx, c.components.Grafana+"/api/health", "", "", &health); err != nil {
		return err.Error(), false
	}
	if health.Version != "" {
		return "v" + health.Version, true
	}
	return "reachable", true
}

func (c *Client) probeRabbitMQ(ctx context.Context) (string, bool) {
	var queues []struct {
		Name          string `json:"name"`
		MessagesReady int64  `json:"messages_ready"`
		Unacked       int64  `json:"messages_unacknowledged"`
	}
	if err := c.fetchStatusJSON(ctx, c.components.RabbitMQ+"/api/queues", c.components.RabbitMQUser, c.components.RabbitMQPass, &queues); err != nil {
		return err.Error(), false
	}
	var messages int64
	for _, q := range queues {
		messages += q.MessagesReady + q.Unacked
	}
	return fmt.Sprintf("%d queues · %d messages", len(queues), messages), true
}

func (c *Client) fetchStatusJSON(ctx context.Context, url, user, pass string, dest interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if user != "" || pass != "" {
		req.SetBasicAuth(user, pass)
	}
	resp, err := c.statusClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, dest)
}
