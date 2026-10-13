package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/keepdevops/cofiswarm-agent-registry/internal/agenthealth"
	"github.com/keepdevops/cofiswarm-agent-registry/internal/roster"
)

const defaultHealthInterval = 10 * time.Second

// startHealthProbe probes every agent's model server in the background and returns the
// breaker it feeds (served at /api/agents/health) plus a stop function.
//
//	COFISWARM_AGENT_HOST             where model servers listen (default 127.0.0.1)
//	COFISWARM_AGENT_HEALTH_INTERVAL  probe period, Go duration (default 10s)
func startHealthProbe(store *roster.Store) (*agenthealth.Breaker, func()) {
	host := os.Getenv("COFISWARM_AGENT_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	interval := defaultHealthInterval
	if v := os.Getenv("COFISWARM_AGENT_HEALTH_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			log.Printf("agent-registry: bad COFISWARM_AGENT_HEALTH_INTERVAL=%q (%v); using %s", v, err, interval)
		} else {
			interval = d
		}
	}
	breaker := agenthealth.NewBreaker()
	p := &agenthealth.Prober{
		Breaker: breaker, Host: host, Interval: interval,
		Client: &http.Client{Timeout: 3 * time.Second},
		Targets: func() []agenthealth.Target {
			agents := store.Agents()
			out := make([]agenthealth.Target, 0, len(agents))
			for _, a := range agents {
				out = append(out, agenthealth.Target{Name: a.Name, Port: a.Port})
			}
			return out
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	go p.Run(ctx)
	log.Printf("agent-registry: probing agent model servers on %s every %s", host, interval)
	return breaker, cancel
}
