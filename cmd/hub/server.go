package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
)

const (
	maxPublishBytes    = 16 * 1024
	streamWriteTimeout = 5 * time.Second
	heartbeatInterval  = 15 * time.Second
)

type publishRequest struct {
	Topic string          `json:"topic"`
	Data  json.RawMessage `json:"data"`
}

func newHandler(h *hub, token string) http.Handler {
	mux := http.NewServeMux()
	tokenDigest := sha256.Sum256([]byte(token))
	mux.HandleFunc("POST /v1/publish", func(w http.ResponseWriter, r *http.Request) {
		h.servePublish(w, r, tokenDigest)
	})
	mux.HandleFunc("GET /v1/stream", h.serveStream)
	mux.HandleFunc("GET /metrics", h.serveMetrics)
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if h.waitingForKafka.Load() {
			http.Error(w, "waiting for Kafka partition assignment", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}

func (h *hub) servePublish(w http.ResponseWriter, r *http.Request, expected [sha256.Size]byte) {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	provided := sha256.Sum256([]byte(strings.TrimLeft(token, " ")))
	if !strings.EqualFold(scheme, "Bearer") || token == "" || subtle.ConstantTimeCompare(provided[:], expected[:]) != 1 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, "valid bearer token required", http.StatusUnauthorized)
		return
	}
	if mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mediaType != "application/json" {
		http.Error(w, "content type must be application/json", http.StatusUnsupportedMediaType)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPublishBytes))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		http.Error(w, "payload exceeds 16 KiB", http.StatusRequestEntityTooLarge)
		return
	}

	var payload publishRequest
	if err != nil || json.Unmarshal(body, &payload) != nil || len(payload.Data) == 0 {
		http.Error(w, "invalid publish payload", http.StatusBadRequest)
		return
	}
	var data bytes.Buffer
	if err := json.Compact(&data, payload.Data); err != nil {
		http.Error(w, "invalid event data", http.StatusBadRequest)
		return
	}

	switch err := h.publish(payload.Topic, data.Bytes()); err {
	case nil:
		w.WriteHeader(http.StatusAccepted)
	case errUnknownTopic:
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		retryLater(w, err)
	}
}

func retryLater(w http.ResponseWriter, err error) {
	w.Header().Set("Retry-After", "1")
	http.Error(w, err.Error(), http.StatusServiceUnavailable)
}

func (h *hub) serveStream(w http.ResponseWriter, r *http.Request) {
	s, err := h.subscribe(r.URL.Query().Get("topic"), r.Header.Get("Last-Event-ID"))
	if err == errUnknownTopic {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		retryLater(w, err)
		return
	}
	defer h.unsubscribe(s)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")

	controller := http.NewResponseController(w)
	write := func(frame string) bool {
		if controller.SetWriteDeadline(time.Now().Add(streamWriteTimeout)) != nil {
			return false
		}
		if _, err := io.WriteString(w, frame); err != nil || controller.Flush() != nil {
			return false
		}
		return controller.SetWriteDeadline(time.Time{}) == nil
	}
	deliver := func(e event) bool {
		select {
		case <-s.done:
			return false
		default:
		}
		if !write(fmt.Sprintf("id: %s\nevent: message\ndata: %s\n\n", s.topic.id(e.sequence), e.data)) {
			return false
		}
		h.recordDelivery(e.published)
		return true
	}

	if s.snapshot {
		if !write(fmt.Sprintf("id: %s\nevent: snapshot-required\ndata: {}\n\n", s.topic.id(s.cursor))) {
			return
		}
	} else if !write(": connected\n\n") {
		return
	}
	for _, e := range s.replay {
		if !deliver(e) {
			return
		}
	}

	heartbeat := time.NewTicker(heartbeatInterval)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		case <-heartbeat.C:
			if !write(": heartbeat\n\n") {
				return
			}
		case e := <-s.events:
			if !deliver(e) {
				return
			}
		}
	}
}
