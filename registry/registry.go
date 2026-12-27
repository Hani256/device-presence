package registry

import (
	"slices"
	"sync"
	"time"
)

type Registry struct {
	mu       sync.Mutex
	lastSeen map[string]time.Time
	timeout  time.Duration
}

func New(timeout time.Duration) *Registry {
	return &Registry{
		lastSeen: make(map[string]time.Time),
		timeout:  timeout,
	}
}

// Heartbeat records a heartbeat from device id at time now.
// It returns true if the device was not online before.
func (r *Registry) Heartbeat(id string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	_, known := r.lastSeen[id]
	r.lastSeen[id] = now
	return !known
}

// Remove deletes device id. It returns true if the device was online.
func (r *Registry) Remove(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	_, known := r.lastSeen[id]
	delete(r.lastSeen, id)
	return known
}

// Expire removes all devices whose last heartbeat is older than the
// timeout and returns their IDs.
func (r *Registry) Expire(now time.Time) []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	var expired []string
	for id, seen := range r.lastSeen {
		if now.Sub(seen) > r.timeout {
			delete(r.lastSeen, id)
			expired = append(expired, id)
		}
	}
	return expired
}

// List returns the IDs of all online devices, sorted.
func (r *Registry) List() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	ids := make([]string, 0, len(r.lastSeen))
	for id := range r.lastSeen {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
