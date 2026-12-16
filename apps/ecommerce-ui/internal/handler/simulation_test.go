package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"observability/ecommerce-ui/internal/proxy"
)

func TestSimulationRouting(t *testing.T) {
	tests := []struct {
		scenario, path, fault, percent string
		code                           int
	}{
		{"slow_db", "/orders", "slow_db", "", 201},
		{"slow_order", "/orders", "slow_order", "", 201},
		{"slow_user", "/users/u-1", "slow_db", "", 200},
		{"slow_product", "/products/p-3", "slow_db", "", 200},
		{"payment_failure", "/orders", "payment_failure", "100", 402},
		{"http_500", "/orders", "http_500", "", 500},
		{"timeout", "/orders", "timeout", "", 504},
		{"normal", "/orders", "", "", 201},
		{"error_burst", "/simulate", "", "", 202},
		{"high_traffic", "/simulate", "", "", 202},
	}
	for _, tc := range tests {
		t.Run(tc.scenario, func(t *testing.T) {
			backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.path || r.Header.Get("X-Shop-Simulation") != tc.fault || r.Header.Get("X-Failure-Percent") != tc.percent {
					t.Errorf("unexpected request %s %v", r.URL.Path, r.Header)
				}
				if tc.path == "/simulate" {
					var burst struct {
						Scenario string
						Count    int
					}
					if err := json.NewDecoder(r.Body).Decode(&burst); err != nil || burst.Scenario != tc.scenario || burst.Count != 25 {
						t.Errorf("unexpected burst %+v", burst)
					}
				}
				w.Header().Set("X-Trace-ID", "trace-test")
				w.WriteHeader(tc.code)
				w.Write([]byte(`{"message":"test"}`))
			}))
			defer backend.Close()
			h := New(proxy.New(backend.URL, backend.URL, backend.URL, backend.URL, proxy.ComponentEndpoints{}), nil)
			input := url.Values{"scenario": {tc.scenario}, "count": {"25"}, "percent": {"100"}}
			req := httptest.NewRequest("POST", "/api/simulate", strings.NewReader(input.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			h.APISimulate(rec, req)
			var result proxy.SimulationResult
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil || result.Code != tc.code || result.TraceID != "trace-test" {
				t.Fatalf("response %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestSimulationValidation(t *testing.T) {
	h := New(nil, nil)
	for _, body := range []string{"scenario=unknown", "scenario=error_burst&count=-1", "scenario=high_traffic&count=201", "scenario=payment_failure&percent=101", "scenario=payment_failure&percent=abc"} {
		req := httptest.NewRequest("POST", "/api/simulate", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.APISimulate(rec, req)
		if rec.Code != 400 {
			t.Errorf("%s returned %d", body, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	h.APISimulate(rec, httptest.NewRequest("GET", "/api/simulate", nil))
	if rec.Code != 405 {
		t.Fatalf("GET returned %d", rec.Code)
	}
}
