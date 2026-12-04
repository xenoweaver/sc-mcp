package uex

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestGetAuthCacheAndErrors(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Errorf("Authorization = %q", got)
		}
		switch r.URL.Path {
		case "/commodities/":
			w.Write([]byte(`{"status":"ok","http_code":200,"data":[{"id":1,"name":"Agricium","code":"AGRI"}]}`))
		case "/commodities_routes/":
			w.WriteHeader(400)
			w.Write([]byte(`{"status":"missing_one_required_inputs","http_code":400,"message":"Missing required inputs"}`))
		default:
			w.WriteHeader(502)
			w.Write([]byte(`<html>bad gateway</html>`))
		}
	}))
	defer srv.Close()

	c := New(Options{BaseURL: srv.URL + "/", Token: " secret\n"})
	ctx := context.Background()

	for range 2 {
		cs, err := List[Commodity](ctx, c, "commodities", nil, time.Minute)
		if err != nil || len(cs) != 1 || cs[0].Name != "Agricium" {
			t.Fatalf("List = %v, %v", cs, err)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("second call should be served from cache; hits = %d", hits.Load())
	}

	var apiErr *APIError
	_, err := List[Route](ctx, c, "commodities_routes", nil, time.Minute)
	if !errors.As(err, &apiErr) || apiErr.Status != "missing_one_required_inputs" || apiErr.HTTPCode != 400 {
		t.Errorf("want APIError missing_one_required_inputs, got %v", err)
	}
	_, err = List[Route](ctx, c, "nope", nil, 0)
	if !errors.As(err, &apiErr) || apiErr.HTTPCode != 502 {
		t.Errorf("want APIError 502 for non-JSON body, got %v", err)
	}
}

func TestLimiterBlocksWhenEmpty(t *testing.T) {
	l := newLimiter(4, time.Hour) // burst of 1, then effectively no refill
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := l.wait(ctx); err != nil {
		t.Fatalf("first wait: %v", err)
	}
	if err := l.wait(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("second wait should block until the deadline, got %v", err)
	}
}
