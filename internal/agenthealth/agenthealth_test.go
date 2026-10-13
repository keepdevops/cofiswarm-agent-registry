package agenthealth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newTestBreaker() (*Breaker, *clock) {
	c := &clock{t: time.Unix(1_000_000, 0)}
	b := NewBreaker()
	b.now = c.now
	return b, c
}

func state(t *testing.T, b *Breaker, name string) map[string]any {
	t.Helper()
	v, ok := b.Snapshot()[name].(map[string]any)
	if !ok {
		t.Fatalf("no snapshot entry for %q", name)
	}
	return v
}

func TestBreakerTripsAfterThresholdAndCoolsDown(t *testing.T) {
	b, c := newTestBreaker()
	b.Record("a", false)
	b.Record("a", false)
	if state(t, b, "a")["tripped"] != false {
		t.Fatal("tripped before threshold")
	}
	b.Record("a", false)
	s := state(t, b, "a")
	if s["tripped"] != true || s["cooldown_remaining_ms"].(int64) != DefaultCooldown.Milliseconds() {
		t.Fatalf("want tripped with full cooldown, got %v", s)
	}
	c.t = c.t.Add(DefaultCooldown + time.Second) // half-open
	if state(t, b, "a")["tripped"] != false {
		t.Fatal("still tripped after cooldown")
	}
	b.Record("a", false) // failure while half-open re-trips at once
	if state(t, b, "a")["tripped"] != true {
		t.Fatal("half-open failure did not re-trip")
	}
	b.Record("a", true) // success closes it
	if s := state(t, b, "a"); s["tripped"] != false || s["recent_failures"] != 0 {
		t.Fatalf("success did not close the breaker: %v", s)
	}
}

func TestBreakerWindowForgetsOldFailures(t *testing.T) {
	b, c := newTestBreaker()
	b.Record("a", false)
	b.Record("a", false)
	c.t = c.t.Add(DefaultWindow + time.Second)
	b.Record("a", false)
	if s := state(t, b, "a"); s["tripped"] != false || s["recent_failures"] != 1 {
		t.Fatalf("stale failures counted: %v", s)
	}
}

func TestSnapshotCarriesConfig(t *testing.T) {
	b, _ := newTestBreaker()
	cfg, ok := b.Snapshot()["__config"].(map[string]any)
	if !ok || cfg["threshold"] != DefaultThreshold {
		t.Fatalf("missing __config: %v", b.Snapshot())
	}
}

func TestProberRecordsPerSharedPort(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("probe hit %s, want /v1/models", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer up.Close()
	u, _ := url.Parse(up.URL)
	upPort, _ := strconv.Atoi(u.Port())
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer down.Close()
	d, _ := url.Parse(down.URL)
	downPort, _ := strconv.Atoi(d.Port())

	b, _ := newTestBreaker()
	p := &Prober{
		Breaker: b, Host: "127.0.0.1", Interval: time.Hour, Client: &http.Client{Timeout: time.Second},
		Targets: func() []Target {
			return []Target{{"a1", upPort}, {"a2", upPort}, {"b1", downPort}, {"b2", downPort}}
		},
	}
	for i := 0; i < DefaultThreshold; i++ {
		p.Round(context.Background())
	}
	for _, n := range []string{"a1", "a2"} {
		if s := state(t, b, n); s["tripped"] != false {
			t.Errorf("%s on a healthy server tripped: %v", n, s)
		}
	}
	for _, n := range []string{"b1", "b2"} {
		if s := state(t, b, n); s["tripped"] != true {
			t.Errorf("%s on a failing server not tripped: %v", n, s)
		}
	}
}
