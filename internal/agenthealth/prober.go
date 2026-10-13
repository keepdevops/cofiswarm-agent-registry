package agenthealth

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"
)

// Target is one agent and the model-server port it is served from.
type Target struct {
	Name string
	Port int
}

// Prober checks each agent's model server and feeds the Breaker. Several agents often share
// one server (one port), so each distinct port is probed once per round and its outcome is
// recorded for every agent on it.
type Prober struct {
	Breaker  *Breaker
	Targets  func() []Target // read each round, so roster edits are picked up
	Host     string          // where the model servers listen, e.g. 127.0.0.1
	Interval time.Duration
	Client   *http.Client
}

// probe reports whether the OpenAI-compatible server on port answers GET /v1/models with
// a 2xx. llama-server and mlx_lm.server both serve it.
func (p *Prober) probe(ctx context.Context, port int) error {
	url := fmt.Sprintf("http://%s:%d/v1/models", p.Host, port)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return nil
}

// Round probes every distinct port once, concurrently, and records the outcomes.
func (p *Prober) Round(ctx context.Context) {
	byPort := map[int][]string{}
	for _, t := range p.Targets() {
		if t.Port > 0 {
			byPort[t.Port] = append(byPort[t.Port], t.Name)
		}
	}
	var wg sync.WaitGroup
	for port, names := range byPort {
		wg.Add(1)
		go func(port int, names []string) {
			defer wg.Done()
			err := p.probe(ctx, port)
			if err != nil {
				log.Printf("agenthealth: probe :%d (%v) failed: %v", port, names, err)
			}
			for _, n := range names {
				p.Breaker.Record(n, err == nil)
			}
		}(port, names)
	}
	wg.Wait()
}

// Run probes immediately and then every Interval until ctx is cancelled.
func (p *Prober) Run(ctx context.Context) {
	p.Round(ctx)
	t := time.NewTicker(p.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			p.Round(ctx)
		}
	}
}
