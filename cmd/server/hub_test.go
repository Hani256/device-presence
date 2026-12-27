package main

import "testing"

func TestHubDelivers(t *testing.T) {
	h := NewHub()
	a := h.Subscribe()
	b := h.Subscribe()

	h.Publish(Event{Type: "online", ID: "ABC-1234"})

	for _, ch := range []chan Event{a, b} {
		if e := <-ch; e.ID != "ABC-1234" || e.Type != "online" {
			t.Fatalf("unexpected event %+v", e)
		}
	}
}

func TestHubDropsSlowSubscriber(t *testing.T) {
	h := NewHub()
	ch := h.Subscribe()

	// Nobody reads, so the 256-event buffer overflows.
	for range 300 {
		h.Publish(Event{Type: "online", ID: "X"})
	}

	n := 0
	for range ch {
		n++
	}
	if n != 256 {
		t.Fatalf("expected 256 buffered events before close, got %d", n)
	}
}
