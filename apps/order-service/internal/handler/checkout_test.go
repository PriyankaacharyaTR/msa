package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"observability/order-service/internal/store"
	sharedobserv "observability/shared/otel"
)

func TestStorefrontCheckout(t *testing.T) {
	for _, tc := range []struct {
		name, size, payment, actions string
		amount                       float64
		status                       int
	}{
		{"confirmed", "8", "success", "hold,pay,commit", 39.98, 201},
		{"declined", "8", "failed", "hold,pay,release", 39.98, 402},
		{"missing confirmation", "8", "invalid", "hold,pay,release", 39.98, 402},
		{"changed price", "8", "", "", 0.01, 409},
		{"invalid size", "9", "", "", 39.98, 422},
	} {
		t.Run(tc.name, func(t *testing.T) {
			actions := make(chan string, 10)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/products/p-5/availability":
					io.WriteString(w, `{"available":true,"price":19.99,"sizes":["8"]}`)
				case "/products/p-5/reserve":
					var hold struct {
						Action, Token string
						Quantity      int
					}
					if err := json.NewDecoder(r.Body).Decode(&hold); err != nil {
						t.Error(err)
					}
					if hold.Quantity != 2 || (hold.Action != "hold" && hold.Token != "key") {
						t.Errorf("unexpected reservation %+v", hold)
					}
					actions <- hold.Action
					io.WriteString(w, `{"token":"key"}`)
				case "/payments":
					actions <- "pay"
					if tc.payment == "failed" {
						w.WriteHeader(http.StatusPaymentRequired)
					}
					if tc.payment == "invalid" {
						io.WriteString(w, "{}")
						return
					}
					fmt.Fprintf(w, `{"payment_id":"pay-1","status":%q,"amount":39.98}`, tc.payment)
				default:
					w.WriteHeader(http.StatusAccepted)
				}
			}))
			defer server.Close()
			reporter := sharedobserv.NewReporter("order-service", server.URL)
			defer reporter.Close()
			h := New(store.New(), reporter, server.URL, server.URL)
			body := fmt.Sprintf(`{"user_id":"u-1","product_id":"p-5","delivery":{"name":"Private Recipient","address":"Private Address","city":"Madison","country":"USA","postal":"53703"},"quantity":2,"size":%q,"amount":%v}`, tc.size, tc.amount)
			res := httptest.NewRecorder()
			h.CreateOrder(res, httptest.NewRequest("POST", "/orders", strings.NewReader(body)))
			if res.Code != tc.status || strings.Contains(res.Body.String(), "Private") {
				t.Fatalf("%d %s", res.Code, res.Body)
			}
			close(actions)
			var got []string
			for action := range actions {
				got = append(got, action)
			}
			if strings.Join(got, ",") != tc.actions {
				t.Fatalf("got %v, expected %s", got, tc.actions)
			}
		})
	}
}
