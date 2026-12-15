package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// A failed checkout can be the expected result of a successful test.
type SimulationResult struct {
	Code     int    `json:"code"`
	Message  string `json:"message"`
	TraceID  string `json:"trace_id,omitempty"`
	Duration int64  `json:"duration_ms"`
}

func (c *Client) TriggerSimulation(ctx context.Context, scenario string, count, percent int) (*SimulationResult, error) {
	method, endpoint := http.MethodPost, c.orderURL+"/orders"
	payload := map[string]any{"product_id": "p-3", "user_id": "u-1", "quantity": 1, "amount": 39.99}
	fault := scenario
	switch scenario {
	case "normal":
		fault = ""
	case "slow_user", "slow_product":
		method, fault, payload = http.MethodGet, "slow_db", nil
		endpoint = c.userURL + "/users/u-1"
		if scenario == "slow_product" {
			endpoint = c.productURL + "/products/p-3"
		}
	case "high_traffic", "error_burst":
		endpoint, fault = c.paymentURL+"/simulate", ""
		payload = map[string]any{"scenario": scenario, "count": count}
	}

	var body bytes.Buffer
	if payload != nil {
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, &body)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if fault != "" {
		req.Header.Set("X-Shop-Simulation", fault)
	}
	if scenario == "payment_failure" {
		req.Header.Set("X-Failure-Percent", strconv.Itoa(percent))
	}

	// Let the order service's 10-second payment deadline fire first.
	client := *c.http
	client.Timeout = 14 * time.Second
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var data struct {
		Message string `json:"message"`
		Order   Order  `json:"order"`
		TraceID string `json:"trace_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	if data.TraceID == "" {
		data.TraceID = resp.Header.Get("X-Trace-ID")
	}
	if resp.StatusCode == http.StatusCreated {
		data.Message = fmt.Sprintf("Order %s %s", data.Order.ID, data.Order.Status)
	} else if resp.StatusCode == http.StatusOK && method == http.MethodGet {
		data.Message = "Lookup completed"
	} else if data.Message == "" {
		data.Message = http.StatusText(resp.StatusCode)
	}
	return &SimulationResult{Code: resp.StatusCode, Message: data.Message, TraceID: data.TraceID, Duration: time.Since(start).Milliseconds()}, nil
}
