package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/reqctx"
)

type Event struct {
	Model      string          `json:"model"`
	ID         int64           `json:"id"`
	Event      string          `json:"event"`
	Old        map[string]any  `json:"old,omitempty"`
	UserID     *int64          `json:"user_id,omitempty"`
	Properties map[string]bool `json:"properties,omitempty"`
}

type Ref struct {
	Model string `json:"model"`
	ID    int64  `json:"id"`
}

type Dispatch struct {
	Event string `json:"event"`
	Args  []Ref  `json:"args"`
}

type Notify struct {
	Method  string            `json:"method"`
	UserID  int64             `json:"user_id"`
	Data    map[string]string `json:"data,omitempty"`
	ModelID int64             `json:"model_id,omitempty"`
}

type Job struct {
	Job       string `json:"job"`
	ServiceID int64  `json:"service_id"`
	Notify    bool   `json:"notify"`
}

type Message struct {
	Events     []Event
	Dispatch   []Dispatch
	Notify     []Notify
	Jobs       []Job
	FlushCache bool
}

type Local interface {
	Deliver(ctx context.Context, origin Context, m Message) error
}

type Client struct {
	url   string
	key   string
	http  *http.Client
	log   *slog.Logger
	local Local
}

func (c *Client) WithLocal(l Local) *Client {
	c.local = l
	return c
}

func (c *Client) IsLocal() bool { return c != nil && c.local != nil }

func New(upstream, key string, log *slog.Logger) *Client {
	if upstream == "" {
		return &Client{log: log}
	}
	return &Client{url: strings.TrimRight(upstream, "/") + "/api/internal/events", key: key, http: &http.Client{Timeout: 30 * time.Second}, log: log}
}

func (c *Client) Enabled() bool { return c != nil && (c.key != "" || c.local != nil) }

type Context struct {
	URL         string `json:"url,omitempty"`
	IP          string `json:"ip,omitempty"`
	UserAgent   string `json:"user_agent,omitempty"`
	Method      string `json:"method,omitempty"`
	PanelOrigin string `json:"panel_origin,omitempty"`
	Referral    string `json:"referral,omitempty"`
}

func (c *Client) Fire(ctx context.Context, origin Context, events ...Event) {
	c.Send(ctx, origin, events, nil)
}

func (c *Client) Send(ctx context.Context, origin Context, events []Event, dispatches []Dispatch) {
	c.Deliver(ctx, origin, Message{Events: events, Dispatch: dispatches})
}

func (c *Client) Deliver(ctx context.Context, origin Context, m Message) {
	if !c.Enabled() {
		if c != nil && c.log != nil && (len(m.Events) > 0 || len(m.Dispatch) > 0 || len(m.Notify) > 0 || len(m.Jobs) > 0) {
			c.log.Error("event dropped: set EVENTS_IN_GO=true or BRIDGE_KEY", "events", len(m.Events), "dispatches", len(m.Dispatch), "notify", len(m.Notify), "jobs", len(m.Jobs))
		}
		return
	}
	if err := c.Submit(ctx, origin, m); err != nil {
		c.log.Error("event bridge failed", "error", err, "events", len(m.Events), "dispatches", len(m.Dispatch), "notify", len(m.Notify), "jobs", len(m.Jobs))
	}
}

var ErrDisabled = errors.New("the laravel bridge is not configured")

func (c *Client) Submit(ctx context.Context, origin Context, m Message) error {
	if len(m.Events) == 0 && len(m.Dispatch) == 0 && len(m.Notify) == 0 && len(m.Jobs) == 0 && !m.FlushCache {
		return nil
	}
	if !c.Enabled() {
		return ErrDisabled
	}
	if m.Events == nil {
		m.Events = []Event{}
	}
	if c.local != nil {
		if origin.PanelOrigin == "" {
			origin.PanelOrigin = reqctx.PanelOrigin(ctx)
		}
		if origin.Referral == "" {
			origin.Referral = reqctx.Referral(ctx)
		}
		return c.local.Deliver(ctx, origin, m)
	}
	return c.send(context.WithoutCancel(ctx), origin, m)
}

func (c *Client) send(ctx context.Context, origin Context, m Message) error {
	if origin.PanelOrigin == "" {
		origin.PanelOrigin = reqctx.PanelOrigin(ctx)
	}
	if origin.Referral == "" {
		origin.Referral = reqctx.Referral(ctx)
	}
	payload := map[string]any{"events": m.Events, "context": origin}
	if len(m.Dispatch) > 0 {
		payload["dispatch"] = m.Dispatch
	}
	if len(m.Notify) > 0 {
		payload["notify"] = m.Notify
	}
	if len(m.Jobs) > 0 {
		payload["jobs"] = m.Jobs
	}
	if m.FlushCache {
		payload["flush_cache"] = true
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Bridge-Key", c.key)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("bridge returned %d", resp.StatusCode)
	}
	return nil
}
