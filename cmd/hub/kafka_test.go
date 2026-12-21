package main

import (
	"encoding/json"
	"testing"
)

func TestKafkaPlacementPublishesOnlyPublicFieldData(t *testing.T) {
	hub := newHub(2, 2, 2)
	stream, err := hub.subscribe("field", "")
	if err != nil {
		t.Fatal(err)
	}
	defer hub.unsubscribe(stream)

	message := []byte(`{
		"x":0,"y":2,"color":"#ff595e","team":"red",
		"event_id":"00000000-0000-7000-8000-000000000001",
		"subject_id":"player-digest","tenant_id":"red","quantity":1
	}`)
	if err := hub.publishKafkaPlacement(message); err != nil {
		t.Fatal(err)
	}

	select {
	case event := <-stream.events:
		var data map[string]any
		if err := json.Unmarshal(event.data, &data); err != nil {
			t.Fatal(err)
		}
		if len(data) != 4 || data["x"] != float64(0) || data["y"] != float64(2) ||
			data["color"] != "#ff595e" || data["team"] != "red" {
			t.Fatalf("unexpected public field data: %s", event.data)
		}
	default:
		t.Fatal("field subscriber did not receive the Kafka placement")
	}
}

func TestKafkaPlacementRejectsIncompleteFieldData(t *testing.T) {
	hub := newHub(2, 2, 2)
	stream, err := hub.subscribe("field", "")
	if err != nil {
		t.Fatal(err)
	}
	defer hub.unsubscribe(stream)

	message := []byte(`{"y":2,"color":"#ff595e","team":"red"}`)
	if err := hub.publishKafkaPlacement(message); err == nil {
		t.Fatal("placement without x was accepted")
	}
	select {
	case event := <-stream.events:
		t.Fatalf("incomplete Kafka placement was published: %s", event.data)
	default:
	}
}
