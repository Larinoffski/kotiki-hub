package main

import "testing"

func TestHubDisconnectsSlowSubscriberAndRemainsAvailable(t *testing.T) {
	hub := newHub(2, 1, 2)
	slow, err := hub.subscribe("field", "")
	if err != nil {
		t.Fatal(err)
	}
	defer hub.unsubscribe(slow)

	fast, err := hub.subscribe("field", "")
	if err != nil {
		t.Fatal(err)
	}
	defer hub.unsubscribe(fast)

	hub.publish("field", []byte("1"))
	<-fast.events
	hub.publish("field", []byte("2"))

	select {
	case <-slow.done:
	default:
		t.Fatal("slow subscriber is still connected")
	}
	select {
	case event := <-fast.events:
		if event.sequence != 2 {
			t.Fatalf("sequence = %d, want 2", event.sequence)
		}
	default:
		t.Fatal("fast subscriber did not receive the second event")
	}
	if hub.stats.overflow != 1 || hub.stats.dropped != 1 {
		t.Fatalf("overflow = %d, dropped = %d, want 1 each", hub.stats.overflow, hub.stats.dropped)
	}
}

func TestHubClosesStreamsAndRejectsNewSubscriptions(t *testing.T) {
	hub := newHub(2, 2, 2)
	stream, err := hub.subscribe("field", "")
	if err != nil {
		t.Fatal(err)
	}
	defer hub.unsubscribe(stream)

	hub.close()
	select {
	case <-stream.done:
	default:
		t.Fatal("stream is still connected after shutdown")
	}
	if _, err := hub.subscribe("field", ""); err != errClosed {
		t.Fatalf("subscription error = %v, want %v", err, errClosed)
	}
	if err := hub.publish("field", []byte("1")); err != errClosed {
		t.Fatalf("publish error = %v, want %v", err, errClosed)
	}
}
