package main

import (
	"fmt"
	"net/http"
	"time"
)

var deliveryBuckets = [...]float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5}

type metrics struct {
	published       uint64
	delivered       uint64
	dropped         uint64
	overflow        uint64
	deliverySum     float64
	deliveryBuckets [len(deliveryBuckets)]uint64
}

func (h *hub) recordDelivery(published time.Time) {
	seconds := time.Since(published).Seconds()

	h.mu.Lock()
	defer h.mu.Unlock()

	h.stats.delivered++
	h.stats.deliverySum += seconds
	for i, limit := range deliveryBuckets {
		if seconds <= limit {
			h.stats.deliveryBuckets[i]++
		}
	}
}

func (h *hub) serveMetrics(w http.ResponseWriter, _ *http.Request) {
	h.mu.Lock()
	stats := h.stats
	connections := h.connections
	h.mu.Unlock()

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	fmt.Fprintf(w, "# TYPE kotiki_hub_connections gauge\nkotiki_hub_connections %d\n", connections)
	fmt.Fprintf(w, "# TYPE kotiki_hub_events_published_total counter\nkotiki_hub_events_published_total %d\n", stats.published)
	fmt.Fprintf(w, "# TYPE kotiki_hub_events_delivered_total counter\nkotiki_hub_events_delivered_total %d\n", stats.delivered)
	fmt.Fprintf(w, "# TYPE kotiki_hub_events_dropped_total counter\nkotiki_hub_events_dropped_total %d\n", stats.dropped)
	fmt.Fprintf(w, "# TYPE kotiki_hub_overflow_disconnects_total counter\nkotiki_hub_overflow_disconnects_total %d\n", stats.overflow)

	const latency = "kotiki_hub_delivery_duration_seconds"
	fmt.Fprintf(w, "# TYPE %s histogram\n", latency)
	for i, limit := range deliveryBuckets {
		fmt.Fprintf(w, "%s_bucket{le=\"%g\"} %d\n", latency, limit, stats.deliveryBuckets[i])
	}
	fmt.Fprintf(w, "%s_bucket{le=\"+Inf\"} %d\n", latency, stats.delivered)
	fmt.Fprintf(w, "%s_sum %g\n%s_count %d\n", latency, stats.deliverySum, latency, stats.delivered)
}
