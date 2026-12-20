package main

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type streamEvent struct {
	id   string
	name string
	data string
}

func openStream(t *testing.T, url, topic, cursor string) (*http.Response, func()) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"/v1/stream?topic="+topic, nil)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if cursor != "" {
		request.Header.Set("Last-Event-ID", cursor)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	closeStream := func() {
		cancel()
		response.Body.Close()
	}
	t.Cleanup(closeStream)
	return response, closeStream
}

func readEvent(t *testing.T, stream *bufio.Scanner) streamEvent {
	t.Helper()

	var event streamEvent
	for stream.Scan() {
		line := stream.Text()
		if line == "" && event.id != "" {
			return event
		}
		key, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		switch key {
		case "id":
			event.id = strings.TrimPrefix(value, " ")
		case "event":
			event.name = strings.TrimPrefix(value, " ")
		case "data":
			event.data = strings.TrimPrefix(value, " ")
		}
	}
	t.Fatalf("stream ended before event: %v", stream.Err())
	return streamEvent{}
}

func publishField(t *testing.T, handler http.Handler, column int) {
	t.Helper()

	payload := fmt.Sprintf(`{"topic":"field","data":{"column":%d}}`, column)
	request := httptest.NewRequest(http.MethodPost, "/v1/publish", strings.NewReader(payload))
	request.Header.Set("Authorization", "Bearer "+testToken)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("publish status = %d, want %d", response.Code, http.StatusAccepted)
	}
}

func TestStreamReplaysEventsInOrder(t *testing.T) {
	handler := newHandler(newHub(2, 2, 2), testToken)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	response, closeStream := openStream(t, server.URL, "field", "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d", response.StatusCode)
	}
	if !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("Content-Type = %q", response.Header.Get("Content-Type"))
	}
	start := readEvent(t, bufio.NewScanner(response.Body))
	closeStream()
	if start.name != "snapshot-required" {
		t.Fatalf("initial event = %q, want snapshot-required", start.name)
	}

	publishField(t, handler, 1)
	publishField(t, handler, 2)

	replay, _ := openStream(t, server.URL, "field", start.id)
	if replay.StatusCode != http.StatusOK {
		t.Fatalf("replay status = %d", replay.StatusCode)
	}
	events := bufio.NewScanner(replay.Body)
	previousID := start.id
	for _, data := range []string{`{"column":1}`, `{"column":2}`} {
		event := readEvent(t, events)
		if event.id == previousID || event.name != "message" || event.data != data {
			t.Fatalf("event = %+v, want new message ID and data %s", event, data)
		}
		previousID = event.id
	}
}

func TestExpiredCursorRequiresSnapshot(t *testing.T) {
	handler := newHandler(newHub(1, 2, 2), testToken)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	response, closeStream := openStream(t, server.URL, "field", "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d", response.StatusCode)
	}
	start := readEvent(t, bufio.NewScanner(response.Body))
	closeStream()
	publishField(t, handler, 1)
	publishField(t, handler, 2)

	resumed, _ := openStream(t, server.URL, "field", start.id)
	if resumed.StatusCode != http.StatusOK {
		t.Fatalf("resume status = %d", resumed.StatusCode)
	}
	event := readEvent(t, bufio.NewScanner(resumed.Body))
	if event.name != "snapshot-required" || event.id == start.id {
		t.Fatalf("event = %+v, want snapshot-required at a new cursor", event)
	}
}

func TestConnectionLimitReturnsRetryAfter(t *testing.T) {
	handler := newHandler(newHub(2, 2, 1), testToken)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	first, _ := openStream(t, server.URL, "field", "")
	if first.StatusCode != http.StatusOK {
		t.Fatalf("first stream status = %d", first.StatusCode)
	}
	second, _ := openStream(t, server.URL, "leaderboard", "")
	if second.StatusCode != http.StatusServiceUnavailable || second.Header.Get("Retry-After") == "" {
		t.Fatalf("second stream status = %d, Retry-After = %q", second.StatusCode, second.Header.Get("Retry-After"))
	}
}
