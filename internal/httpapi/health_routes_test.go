package httpapi

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/keepdevops/cofiswarm-agent-registry/internal/agenthealth"
	"github.com/keepdevops/cofiswarm-agent-registry/internal/roster"
)

func newStore(t *testing.T) *roster.Store {
	t.Helper()
	dir := t.TempDir()
	swarm := filepath.Join(dir, "swarm-config.json")
	doc := `{"agents":[{"name":"synthesis","port":8085,"engine":"llama"}],"coordinator":{}}`
	if err := os.WriteFile(swarm, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := roster.New(swarm, filepath.Join(dir, "overrides.json"))
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestAgentHealthServesBreakerSnapshot(t *testing.T) {
	b := agenthealth.NewBreaker()
	b.Record("synthesis", false)
	h := New(newStore(t)).WithHealth(b).Handler()
	rr := do(t, h, http.MethodGet, "/api/agents/health", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/agents/health = %d %s", rr.Code, rr.Body.String())
	}
	var snap map[string]map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &snap); err != nil {
		t.Fatalf("not a JSON object: %v", err)
	}
	if snap["synthesis"]["recent_failures"] != float64(1) || snap["__config"] == nil {
		t.Fatalf("unexpected snapshot (route may be swallowed by /api/agents/{name}): %v", snap)
	}
}

func TestAgentHealthWithoutBreakerIs503(t *testing.T) {
	rr := do(t, New(newStore(t)).Handler(), http.MethodGet, "/api/agents/health", "")
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("want 503 when probing is not wired, got %d", rr.Code)
	}
}
