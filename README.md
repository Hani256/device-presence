# device-presence

A small Go service that knows which devices on a network are online right
now, and pushes every change to a browser as it happens.

Devices announce themselves with a tiny UDP heartbeat, simple enough for any
microcontroller with a network stack. The service keeps the live list in
memory and streams changes to a web page over Server-Sent Events. It uses the
Go standard library only, with no database or message broker.

## Quick start

Requires Go 1.22 or newer.

```bash
go run ./cmd/server                    # UDP :9999 for devices, HTTP :8080
go run ./cmd/simulator -n 50 -churn    # in a second terminal
```

Open http://localhost:8080 to watch devices come and go, or query it directly:

```bash
curl localhost:8080/devices    # current list as JSON
curl -N localhost:8080/events  # live stream
```

Simulator flags: `-n` (number of devices), `-churn` (devices randomly drop
out and come back), `-interval` (default 2s), `-addr`.

## Real hardware: ESP32

`firmware/esp32-heartbeat` is a PlatformIO project (Arduino framework) for an
ESP32 DevKit board. It joins Wi-Fi and sends `HB ESP32-XXXXXX` every 2 s, with
an ID built from the board's MAC address, so every board gets its own ID
without any setup. The on-board LED blinks on each packet, and Wi-Fi drops
are retried in the background without blocking the loop. Pressing the BOOT
button sends `BYE` and stops the heartbeats; pressing it again brings the
board back online.

```bash
cd firmware/esp32-heartbeat
cp include/config.example.h include/config.h   # set Wi-Fi and server IP
pio run -t upload -t monitor
```

The real board and thousands of simulated devices show up side by side on the
same page.

## Protocol

**Device to service (UDP :9999)**

| Message    | When                          |
|------------|-------------------------------|
| `HB <id>`  | every 2 s while running       |
| `BYE <id>` | optional, on a clean shutdown |

A device counts as offline after 6 s without a heartbeat (three missed
beats), or immediately after `BYE`. Anything else is ignored.

**Service to browser (HTTP :8080)**

- `GET /devices`: sorted JSON array of online IDs
- `GET /events`: Server-Sent Events. First a `snapshot` with the full list,
  then `online` and `offline` events such as `{"type":"online","id":"SIM-0042"}`
- `GET /`: a small live page built on `/events`, embedded in the binary

## How it works

- **Registry** (`registry/`): a mutex-protected map of device ID to last
  heartbeat time. Time is passed in, so expiry is tested without sleeping.
- **Hub** (`cmd/server/hub.go`): fans events out to every connected browser.
  Each subscriber has a buffered channel, and a subscriber that falls behind
  is disconnected so it reconnects and gets a fresh snapshot.
- **Expiry loop**: once a second, removes devices whose last heartbeat is
  too old and publishes an `offline` event for each.
- **One lock for change and event**: the UDP listener and the expiry loop
  run concurrently. Each registry change and the event it causes happen under
  one shared mutex, so a timeout and a fresh heartbeat for the same device
  can't publish `online` and `offline` in the wrong order.

## Design choices

- **UDP instead of TCP or MQTT:** stateless and cheap on a microcontroller.
  3000 devices are about 1500 packets per second. A lost packet is covered by
  the timeout, and after a service restart the list rebuilds within one
  heartbeat interval. MQTT with a Last Will would remove the timeout logic,
  but adds a broker and a TCP connection per device.
- **6 s timeout:** a balance between noticing a dead device quickly and
  marking a healthy one offline because of one lost packet.
- **SSE instead of WebSockets:** the browser only listens. SSE is plain HTTP,
  works natively in browsers and reconnects on its own.
- **Subscribe before snapshot:** a new client subscribes to events before it
  reads the snapshot, so no change can fall into the gap. A duplicate event is
  harmless because the page keeps a set.
- **In memory only:** the heartbeats themselves rebuild the state, so there is
  nothing to persist.

## Testing

- **Unit tests:** `go test -race ./...` covers heartbeats and expiry with
  injected time, hub broadcast, and dropping a slow subscriber.
- **By hand:** `HB`, `BYE` and garbage packets with `nc -u`, the timeout,
  `/devices`, `curl -N /events` including reconnects, and the live page
  across a server restart.
- **Load:** 3000 simulated devices held a steady count for over a minute with
  no false timeouts, and the page stayed responsive. 3000 churning devices
  against a `-race` build with a live SSE client ran for about two minutes
  with no data races reported.

For 3000 devices on macOS, raise the open-file limit first, because each
simulated device has its own socket:

```bash
ulimit -n 10240
go run ./cmd/simulator -n 3000
```

## Next steps

- Authentication: signed heartbeats or binding an ID to its source address,
  so a device can't announce itself as another one.
- Hardening: SSE keepalive pings, graceful shutdown, HTTP timeouts, and ports
  and timeout as flags.
- An end-to-end test that starts the server on random ports, sends UDP and
  checks the SSE stream.
- A simulator that shares one socket, so `ulimit` is no longer needed.
