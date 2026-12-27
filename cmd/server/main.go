package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"device-presence/registry"
)

//go:embed index.html
var indexHTML []byte

// stateMu keeps a registry change and its event together, so the
// UDP listener and the expiry loop can't publish events out of order.
var stateMu sync.Mutex

func main() {
	reg := registry.New(6 * time.Second)
	hub := NewHub()
	go listenUDP(":9999", reg, hub)
	go expireLoop(reg, hub, time.Second)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})

	mux.HandleFunc("GET /devices", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(reg.List())
	})
	mux.Handle("GET /events", eventsHandler(reg, hub))

	log.Printf("http listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}

func listenUDP(addr string, reg *registry.Registry, hub *Hub) {
	conn, err := net.ListenPacket("udp", addr)
	if err != nil {
		log.Fatalf("udp listen: %v", err)
	}
	log.Printf("listening for heartbeats on udp %s", addr)

	buf := make([]byte, 128)
	for {
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			log.Printf("udp read: %v", err)
			continue
		}
		kind, id, ok := strings.Cut(strings.TrimSpace(string(buf[:n])), " ")
		if !ok || id == "" {
			continue
		}
		stateMu.Lock()
		switch kind {
		case "HB":
			if reg.Heartbeat(id, time.Now()) {
				log.Printf("online: %s", id)
				hub.Publish(Event{Type: "online", ID: id})
			}
		case "BYE":
			if reg.Remove(id) {
				log.Printf("offline: %s", id)
				hub.Publish(Event{Type: "offline", ID: id})
			}
		}
		stateMu.Unlock()
	}
}

func expireLoop(reg *registry.Registry, hub *Hub, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for now := range ticker.C {
		stateMu.Lock()
		for _, id := range reg.Expire(now) {
			log.Printf("offline (timeout): %s", id)
			hub.Publish(Event{Type: "offline", ID: id})
		}
		stateMu.Unlock()
	}
}

func eventsHandler(reg *registry.Registry, hub *Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming not supported", http.StatusInternalServerError)
			return
		}

		// Subscribe before taking the snapshot so no event is missed.
		ch := hub.Subscribe()
		defer hub.Unsubscribe(ch)

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")

		snapshot, _ := json.Marshal(reg.List())
		fmt.Fprintf(w, "event: snapshot\ndata: %s\n\n", snapshot)
		flusher.Flush()

		for {
			select {
			case <-r.Context().Done():
				return
			case e, ok := <-ch:
				if !ok {
					return
				}
				data, _ := json.Marshal(e)
				fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, data)
				flusher.Flush()
			}
		}
	}
}
