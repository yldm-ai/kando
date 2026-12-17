package usage

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"
)

// queueSize is how many events wait to be sent; one more is dropped.
const queueSize = 64

// sendFor is how long one event may take to send.
const sendFor = 10 * time.Second

// event is an event as PostHog's capture endpoint takes it.
type event struct {
	APIKey     string         `json:"api_key"`
	Event      string         `json:"event"`
	DistinctID string         `json:"distinct_id"`
	Properties map[string]any `json:"properties"`
	Timestamp  string         `json:"timestamp"`
}

// Client sends events to PostHog one at a time from a goroutine of its own, started with the first event. Capture never waits: an event that finds the queue full is dropped, and one that fails to send is not tried again.
type Client struct {
	endpoint string
	key      string
	// lib is the app the events say they came from ($lib): LibDesktop or LibMobile.
	lib string
	// off is asked before each event is sent, from the client's goroutine, so an event queued before the app stopped sending (offline mode, or the user's switch) is dropped rather than sent.
	off  func() bool
	http *http.Client

	once  sync.Once
	queue chan event
}

// New is a client of the app lib (LibDesktop, LibMobile) that posts to endpoint with key, asking off before each send. off may be nil.
func New(endpoint, key, lib string, off func() bool) *Client {
	return &Client{endpoint: endpoint, key: key, lib: lib, off: off, http: &http.Client{Timeout: sendFor}, queue: make(chan event, queueSize)}
}

// Capture queues the event name with props under id. It never blocks.
func (c *Client) Capture(id, name string, props map[string]any) {
	if c == nil || id == "" || name == "" {
		return
	}
	p := make(map[string]any, len(props)+2)
	for k, v := range props {
		p[k] = v
	}
	p["$lib"] = c.lib
	// No person profile is made for the id: the events stay anonymous.
	p["$process_person_profile"] = false
	e := event{APIKey: c.key, Event: name, DistinctID: id, Properties: p, Timestamp: time.Now().UTC().Format(time.RFC3339Nano)}
	c.once.Do(func() { go c.run() })
	select {
	case c.queue <- e:
	default:
	}
}

func (c *Client) run() {
	for e := range c.queue {
		if c.off != nil && c.off() {
			continue
		}
		c.send(e)
	}
}

// send posts e and forgets what came of it.
func (c *Client) send(e event) {
	body, err := json.Marshal(e)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), sendFor)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
}
