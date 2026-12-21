package main

import (
	"crypto/rand"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	errUnknownTopic    = errors.New("unknown topic")
	errConnectionLimit = errors.New("connection limit reached")
	errClosed          = errors.New("hub is shutting down")
)

type event struct {
	sequence  uint64
	data      []byte
	published time.Time
}

type topic struct {
	generation  string
	sequence    uint64
	history     []event
	subscribers map[*subscription]struct{}
}

type subscription struct {
	topic    *topic
	events   chan event
	done     chan struct{}
	replay   []event
	snapshot bool
	cursor   uint64
}

type hub struct {
	mu             sync.Mutex
	topics         map[string]*topic
	queueSize      int
	maxConnections int
	connections    int
	closed         bool
	stats          metrics

	waitingForKafka atomic.Bool
}

func newHub(historySize, queueSize, maxConnections int) *hub {
	h := &hub{
		topics:         make(map[string]*topic, 2),
		queueSize:      queueSize,
		maxConnections: maxConnections,
	}
	for _, name := range []string{"field", "leaderboard"} {
		h.topics[name] = &topic{
			generation:  rand.Text(),
			history:     make([]event, historySize),
			subscribers: make(map[*subscription]struct{}),
		}
	}
	return h
}

func (t *topic) id(sequence uint64) string {
	return t.generation + ":" + strconv.FormatUint(sequence, 10)
}

func (t *topic) eventIndex(sequence uint64) uint64 {
	return (sequence - 1) % uint64(len(t.history))
}

func (t *topic) replayAfter(cursor string) ([]event, bool) {
	generation, rawSequence, _ := strings.Cut(cursor, ":")
	sequence, err := strconv.ParseUint(rawSequence, 10, 64)
	oldestCursor := t.sequence - min(t.sequence, uint64(len(t.history)))
	if err != nil || generation != t.generation || sequence < oldestCursor || sequence > t.sequence {
		return nil, false
	}

	replay := make([]event, 0, t.sequence-sequence)
	for sequence < t.sequence {
		sequence++
		replay = append(replay, t.history[t.eventIndex(sequence)])
	}
	return replay, true
}

func (h *hub) subscribe(name, cursor string) (*subscription, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	t, ok := h.topics[name]
	if !ok {
		return nil, errUnknownTopic
	}
	if h.closed {
		return nil, errClosed
	}
	if h.connections >= h.maxConnections {
		return nil, errConnectionLimit
	}

	replay, canReplay := t.replayAfter(cursor)
	s := &subscription{
		topic:    t,
		events:   make(chan event, h.queueSize),
		done:     make(chan struct{}),
		replay:   replay,
		snapshot: !canReplay,
		cursor:   t.sequence,
	}
	t.subscribers[s] = struct{}{}
	h.connections++
	return s, nil
}

// disconnect is called with h.mu held. The HTTP handler releases its
// connection slot after it stops writing to the client.
func (h *hub) disconnect(s *subscription) {
	if _, connected := s.topic.subscribers[s]; connected {
		delete(s.topic.subscribers, s)
		close(s.done)
	}
}

func (h *hub) unsubscribe(s *subscription) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.disconnect(s)
	h.connections--
}

func (h *hub) publish(name string, data []byte) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	t, ok := h.topics[name]
	if !ok {
		return errUnknownTopic
	}
	if h.closed {
		return errClosed
	}

	t.sequence++
	e := event{sequence: t.sequence, data: data, published: time.Now()}
	t.history[t.eventIndex(e.sequence)] = e
	h.stats.published++

	for s := range t.subscribers {
		select {
		case s.events <- e:
		default:
			h.stats.dropped++
			h.stats.overflow++
			h.disconnect(s)
		}
	}
	return nil
}

func (h *hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.closed = true
	for _, t := range h.topics {
		for s := range t.subscribers {
			h.disconnect(s)
		}
	}
}
