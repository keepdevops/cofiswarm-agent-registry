// Package agenthealth keeps a per-agent circuit breaker, fed by probing each agent's model
// server, and serves its snapshot to the UI (GET /api/agents/health).
//
// Go port of the archived C++ proxy's agent_health: THRESHOLD failures inside a sliding
// WINDOW trip an agent's breaker, which stays open for COOLDOWN. After the cooldown the
// breaker is half-open — the next failure re-trips it immediately, a success closes it.
// The snapshot keeps the C++ wire shape, which the UI already parses:
//
//	{ "<agent>": {"recent_failures": n, "tripped": bool, "cooldown_remaining_ms": ms},
//	  "__config": {"window_ms": …, "threshold": …, "cooldown_ms": …} }
package agenthealth

import (
	"log"
	"sync"
	"time"
)

// Defaults match the C++ breaker (lenient enough for model cold starts).
const (
	DefaultWindow    = 60 * time.Second
	DefaultThreshold = 3
	DefaultCooldown  = 30 * time.Second
)

type entry struct {
	failures      []time.Time
	tripped       bool
	cooldownUntil time.Time
}

// Breaker is safe for concurrent use.
type Breaker struct {
	mu        sync.Mutex
	state     map[string]*entry
	window    time.Duration
	threshold int
	cooldown  time.Duration
	now       func() time.Time // injectable for tests
}

// NewBreaker returns a breaker with the C++ defaults.
func NewBreaker() *Breaker {
	return &Breaker{
		state: map[string]*entry{}, window: DefaultWindow,
		threshold: DefaultThreshold, cooldown: DefaultCooldown, now: time.Now,
	}
}

func (b *Breaker) prune(e *entry, now time.Time) {
	keep := e.failures[:0]
	for _, t := range e.failures {
		if now.Sub(t) < b.window {
			keep = append(keep, t)
		}
	}
	e.failures = keep
}

// Record notes one probe outcome for an agent.
func (b *Breaker) Record(agent string, ok bool) {
	if agent == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.state[agent]
	if e == nil {
		e = &entry{}
		b.state[agent] = e
	}
	now := b.now()
	b.prune(e, now)
	if ok {
		if e.tripped {
			log.Printf("agenthealth: %s breaker reset (healthy after cooldown)", agent)
		}
		e.failures, e.tripped, e.cooldownUntil = nil, false, time.Time{}
		return
	}
	e.failures = append(e.failures, now)
	switch {
	case e.tripped:
		e.cooldownUntil = now.Add(b.cooldown)
	case len(e.failures) >= b.threshold:
		e.tripped, e.cooldownUntil = true, now.Add(b.cooldown)
		log.Printf("agenthealth: %s breaker TRIPPED (%d failures in %s); cooldown %s",
			agent, len(e.failures), b.window, b.cooldown)
	}
}

// Snapshot returns the C++-compatible wire shape described in the package doc.
func (b *Breaker) Snapshot() map[string]any {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	out := make(map[string]any, len(b.state)+1)
	for name, e := range b.state {
		b.prune(e, now)
		open := e.tripped && now.Before(e.cooldownUntil)
		var remaining int64
		if open {
			remaining = e.cooldownUntil.Sub(now).Milliseconds()
		}
		out[name] = map[string]any{
			"recent_failures": len(e.failures), "tripped": open, "cooldown_remaining_ms": remaining,
		}
	}
	out["__config"] = map[string]any{
		"window_ms": b.window.Milliseconds(), "threshold": b.threshold,
		"cooldown_ms": b.cooldown.Milliseconds(),
	}
	return out
}
