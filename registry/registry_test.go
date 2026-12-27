package registry

import (
	"testing"
	"time"
)

func TestHeartbeatNewAndKnown(t *testing.T) {
	r := New(6 * time.Second)
	now := time.Now()

	if !r.Heartbeat("ABC-1234", now) {
		t.Fatal("first heartbeat should report a new device")
	}
	if r.Heartbeat("ABC-1234", now.Add(2*time.Second)) {
		t.Fatal("second heartbeat should not report a new device")
	}
}

func TestExpire(t *testing.T) {
	r := New(6 * time.Second)
	now := time.Now()
	r.Heartbeat("A", now)
	r.Heartbeat("B", now.Add(5*time.Second))

	expired := r.Expire(now.Add(7 * time.Second))

	if len(expired) != 1 || expired[0] != "A" {
		t.Fatalf("expected [A] expired, got %v", expired)
	}
	if got := r.List(); len(got) != 1 || got[0] != "B" {
		t.Fatalf("expected [B] online, got %v", got)
	}
}
