// Package connectiontime measures the union of observed TCP connection intervals.
package connectiontime

import (
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Key struct {
	Tag   string
	Port  int
	IP    string
	User  bool
	Email string
}

type Delta struct {
	Key
	First int64 // Unix seconds, for display
	Last  int64
	Nanos int64 // elapsed monotonic time, including subsecond connections
}

type entry struct {
	Delta
	count int
	since time.Time
}

type tracker struct {
	mu      sync.Mutex
	entries map[Key]*entry
	now     func() time.Time
	closed  bool
}

type contextKey struct{}
type connection struct {
	accepted time.Time
	owner    *tracker
	key      Key
	user     *Key
	ended    bool
}

// The panel supplies a dedicated inherited pipe only to its running core.
var live *tracker

func Start() func() {
	fd, err := strconv.Atoi(os.Getenv("DUI_CONNECTION_TIME_FD"))
	if err != nil || fd < 3 {
		return func() {}
	}
	out := os.NewFile(uintptr(fd), "dui-connection-time")
	if out == nil {
		return func() {}
	}
	t := &tracker{entries: make(map[Key]*entry), now: time.Now}
	live = t // initialized before the first inbound starts
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		defer out.Close()
		enc := json.NewEncoder(out)
		if err := enc.Encode("dui-connection-time-v1"); err != nil {
			t.disable()
			return
		}
		timer := time.NewTicker(5 * time.Second)
		defer timer.Stop()
		for {
			final := false
			select {
			case <-timer.C:
			case <-stop:
				final = true
			}
			if err := t.flush(enc, final); err != nil {
				t.disable()
				return
			}
			if final {
				return
			}
		}
	}()
	return func() { close(stop); <-done }
}

func (t *tracker) disable() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	t.entries = nil
}

// Begin is called once per accepted inbound transport. UDP-backed transports
// have a separate lifetime and are deliberately excluded from TCP accounting.
func Begin(ctx context.Context, tag string, port int, remote net.Addr) (context.Context, func()) {
	if live == nil || tag == "" || tag == "api" || remote == nil || !strings.HasPrefix(remote.Network(), "tcp") {
		return ctx, nil
	}
	host, _, err := net.SplitHostPort(remote.String())
	if err != nil {
		return ctx, nil
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return ctx, nil
	}
	c := live.begin(Key{Tag: tag, Port: port, IP: ip.Unmap().String()})
	if c == nil {
		return ctx, nil
	}
	return context.WithValue(ctx, contextKey{}, c), c.end
}

func (t *tracker) begin(key Key) *connection {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil
	}
	now := t.now()
	t.add(key, now, now)
	return &connection{owner: t, key: key, accepted: now}
}

func (t *tracker) add(key Key, now, accepted time.Time) {
	e := t.entries[key]
	if e == nil {
		e = &entry{Delta: Delta{Key: key, First: accepted.Unix(), Last: accepted.Unix()}}
		t.entries[key] = e
	}
	e.First = min(e.First, accepted.Unix())
	e.Last = max(e.Last, accepted.Unix())
	if e.count == 0 {
		e.since = now
	}
	e.count++
}

// Identify attaches the authenticated user to this transport exactly once,
// including when mux dispatches multiple child links.
func Identify(ctx context.Context, email string) {
	if live == nil {
		return
	}
	c, _ := ctx.Value(contextKey{}).(*connection)
	if c != nil {
		c.identify(email)
	}
}

func (c *connection) identify(email string) {
	t := c.owner
	t.mu.Lock()
	defer t.mu.Unlock()
	if c.ended || c.user != nil || t.closed {
		return
	}
	key := c.key
	key.User = true
	key.Email = strings.ToLower(strings.TrimSpace(email))
	t.add(key, t.now(), c.accepted)
	c.user = &key
}

func (c *connection) end() {
	t := c.owner
	t.mu.Lock()
	defer t.mu.Unlock()
	if c.ended || t.closed {
		return
	}
	c.ended = true
	now := t.now()
	t.remove(c.key, now)
	if c.user != nil {
		t.remove(*c.user, now)
	}
}

func (t *tracker) remove(key Key, now time.Time) {
	e := t.entries[key]
	e.count--
	if e.count == 0 {
		e.Nanos += now.Sub(e.since).Nanoseconds()
	}
}

func (t *tracker) take(final bool) []Delta {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	rows := make([]Delta, 0, len(t.entries))
	for k, e := range t.entries {
		if e.count != 0 {
			e.Nanos += now.Sub(e.since).Nanoseconds()
			e.since = now
		}
		rows = append(rows, e.Delta)
		if e.count == 0 || final {
			delete(t.entries, k)
		} else {
			e.Nanos = 0
		}
	}
	t.closed = final
	return rows
}

func (t *tracker) flush(enc *json.Encoder, final bool) error {
	rows := t.take(final)
	for len(rows) > 0 {
		n := min(128, len(rows))
		if err := enc.Encode(rows[:n]); err != nil {
			return err
		}
		rows = rows[n:]
	}
	return nil
}
