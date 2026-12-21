package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testToken = "ci-placeholder-for-hub-publish-only"

func TestReadinessFollowsKafkaPartitionAssignment(t *testing.T) {
	hub := newHub(4, 2, 2)
	handler := newHandler(hub, testToken)
	assertStatus := func(want int) {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != want {
			t.Fatalf("readiness status = %d, want %d", response.Code, want)
		}
	}
	assertStatus(http.StatusNoContent)
	hub.waitingForKafka.Store(true)
	assertStatus(http.StatusServiceUnavailable)
	hub.waitingForKafka.Store(false)
	assertStatus(http.StatusNoContent)
}

func TestPublish(t *testing.T) {
	handler := newHandler(newHub(4, 2, 2), testToken)

	tests := []struct {
		name   string
		token  string
		body   string
		status int
	}{
		{"missing token", "", `{"topic":"field","data":{}}`, http.StatusUnauthorized},
		{"wrong token", "invalid", `{"topic":"field","data":{}}`, http.StatusUnauthorized},
		{"unknown topic", testToken, `{"topic":"other","data":{}}`, http.StatusBadRequest},
		{"missing data", testToken, `{"topic":"field"}`, http.StatusBadRequest},
		{"multiple JSON values", testToken, `{"topic":"field","data":{}} {}`, http.StatusBadRequest},
		{"field", testToken, `{"topic":"field","data":{"column":4}}`, http.StatusAccepted},
		{"leaderboard", testToken, `{"topic":"leaderboard","data":{}}`, http.StatusAccepted},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/v1/publish", strings.NewReader(tt.body))
			request.Header.Set("Content-Type", "application/json")
			if tt.token != "" {
				request.Header.Set("Authorization", "Bearer "+tt.token)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != tt.status {
				t.Fatalf("status = %d, want %d (body %q)", response.Code, tt.status, response.Body.String())
			}
		})
	}
}

func TestMetricsExposeCountersAndDeliveryHistogram(t *testing.T) {
	hub := newHub(4, 2, 2)
	handler := newHandler(hub, testToken)
	stream, err := hub.subscribe("field", "")
	if err != nil {
		t.Fatal(err)
	}
	defer hub.unsubscribe(stream)

	publishField(t, handler, 4)
	hub.recordDelivery((<-stream.events).published)

	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("metrics status = %d", response.Code)
	}
	for _, sample := range []string{
		"kotiki_hub_connections 1\n",
		"kotiki_hub_events_published_total 1\n",
		"kotiki_hub_events_delivered_total 1\n",
		"kotiki_hub_events_dropped_total 0\n",
		"kotiki_hub_overflow_disconnects_total 0\n",
		"kotiki_hub_delivery_duration_seconds_bucket{le=\"+Inf\"} 1\n",
		"kotiki_hub_delivery_duration_seconds_count 1\n",
	} {
		if !strings.Contains(response.Body.String(), sample) {
			t.Errorf("missing metric %q in response", sample)
		}
	}
}
