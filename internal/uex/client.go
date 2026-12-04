// Package uex is a small read-only client for the UEX Corp API 2.0.
package uex

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// DefaultBaseURL is the host used throughout the UEX API documentation.
const DefaultBaseURL = "https://api.uexcorp.uk/2.0"

// Cache lifetimes, matching the "Cache TTL" values in the UEX documentation.
const (
	TTLPrices    = 30 * time.Minute
	TTLReference = 12 * time.Hour
	TTLItems     = 24 * time.Hour
)

const maxBodyBytes = 64 << 20

// APIError is a non-"ok" response from the API.
type APIError struct {
	Resource string
	Status   string
	HTTPCode int
	Message  string
}

func (e *APIError) Error() string {
	switch e.Status {
	case "requests_limit_reached":
		return "UEX API rate limit reached; try again in a minute"
	case "not_allowed":
		return fmt.Sprintf("UEX API %s needs a valid bearer token (set UEX_API_TOKEN or --token-file)", e.Resource)
	case "":
		return fmt.Sprintf("UEX API %s: HTTP %d", e.Resource, e.HTTPCode)
	}
	msg := fmt.Sprintf("UEX API %s: %s (HTTP %d)", e.Resource, e.Status, e.HTTPCode)
	if e.Message != "" {
		msg += ": " + e.Message
	}
	return msg
}

// Options configures a Client. Zero values select sensible defaults.
type Options struct {
	BaseURL    string
	Token      string // bearer token; empty means unauthenticated
	UserAgent  string
	HTTPClient *http.Client
	// RequestsPerMinute caps outgoing requests. Default 100, under the
	// documented limit of 120.
	RequestsPerMinute int
}

// Client calls the UEX API with caching and rate limiting. It is safe for
// concurrent use.
type Client struct {
	baseURL string
	token   string
	ua      string
	http    *http.Client
	limiter *limiter

	mu    sync.Mutex
	cache map[string]cacheEntry
}

type cacheEntry struct {
	data    json.RawMessage
	expires time.Time
}

// New returns a Client.
func New(o Options) *Client {
	if o.BaseURL == "" {
		o.BaseURL = DefaultBaseURL
	}
	if o.UserAgent == "" {
		o.UserAgent = "uex-mcp"
	}
	if o.HTTPClient == nil {
		o.HTTPClient = &http.Client{Timeout: 60 * time.Second}
	}
	if o.RequestsPerMinute <= 0 {
		o.RequestsPerMinute = 100
	}
	return &Client{
		baseURL: strings.TrimRight(o.BaseURL, "/"),
		token:   strings.TrimSpace(o.Token),
		ua:      o.UserAgent,
		http:    o.HTTPClient,
		limiter: newLimiter(o.RequestsPerMinute, time.Minute),
		cache:   map[string]cacheEntry{},
	}
}

// Authenticated reports whether the client sends a bearer token.
func (c *Client) Authenticated() bool { return c.token != "" }

type envelope struct {
	Status   string          `json:"status"`
	HTTPCode int             `json:"http_code"`
	Data     json.RawMessage `json:"data"`
	Message  string          `json:"message"`
}

// Get fetches a resource and decodes its "data" payload into out. Responses
// are cached for ttl; ttl <= 0 disables caching for the call.
func (c *Client) Get(ctx context.Context, resource string, q url.Values, ttl time.Duration, out any) error {
	key := resource + "?" + q.Encode()
	if ttl > 0 {
		if data, ok := c.cached(key); ok {
			return json.Unmarshal(data, out)
		}
	}
	data, err := c.fetch(ctx, resource, q)
	if err != nil {
		return err
	}
	if ttl > 0 {
		c.store(key, data, ttl)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("UEX API %s: decoding data: %w", resource, err)
	}
	return nil
}

// List fetches a resource whose data payload is a JSON array of T.
func List[T any](ctx context.Context, c *Client, resource string, q url.Values, ttl time.Duration) ([]T, error) {
	var out []T
	if err := c.Get(ctx, resource, q, ttl, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) fetch(ctx context.Context, resource string, q url.Values) (json.RawMessage, error) {
	if err := c.limiter.wait(ctx); err != nil {
		return nil, err
	}
	u := c.baseURL + "/" + resource + "/"
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.ua)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// url.Error includes the URL but never the Authorization header.
		return nil, fmt.Errorf("UEX API %s: %w", resource, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, fmt.Errorf("UEX API %s: reading response: %w", resource, err)
	}
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, &APIError{Resource: resource, HTTPCode: resp.StatusCode}
	}
	if env.Status != "ok" {
		code := env.HTTPCode
		if code == 0 {
			code = resp.StatusCode
		}
		return nil, &APIError{Resource: resource, Status: env.Status, HTTPCode: code, Message: env.Message}
	}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		return json.RawMessage("[]"), nil
	}
	return env.Data, nil
}

func (c *Client) cached(key string) (json.RawMessage, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.cache[key]
	if !ok || time.Now().After(e.expires) {
		return nil, false
	}
	return e.data, true
}

func (c *Client) store(key string, data json.RawMessage, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.cache) >= 512 {
		now := time.Now()
		for k, e := range c.cache {
			if now.After(e.expires) {
				delete(c.cache, k)
			}
		}
		if len(c.cache) >= 512 {
			clear(c.cache)
		}
	}
	c.cache[key] = cacheEntry{data: data, expires: time.Now().Add(ttl)}
}

// limiter is a token bucket: n requests per interval, refilled continuously.
type limiter struct {
	mu     sync.Mutex
	tokens float64
	max    float64
	rate   float64 // tokens per second
	last   time.Time
}

func newLimiter(n int, per time.Duration) *limiter {
	// Allow a burst of a quarter of the budget so reference loads are quick.
	burst := float64(n) / 4
	if burst < 1 {
		burst = 1
	}
	return &limiter{tokens: burst, max: burst, rate: float64(n) / per.Seconds(), last: time.Now()}
}

func (l *limiter) wait(ctx context.Context) error {
	for {
		l.mu.Lock()
		now := time.Now()
		l.tokens += now.Sub(l.last).Seconds() * l.rate
		if l.tokens > l.max {
			l.tokens = l.max
		}
		l.last = now
		if l.tokens >= 1 {
			l.tokens--
			l.mu.Unlock()
			return nil
		}
		need := time.Duration((1 - l.tokens) / l.rate * float64(time.Second))
		l.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(need):
		}
	}
}
