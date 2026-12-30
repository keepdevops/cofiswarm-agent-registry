# cofiswarm-agent-registry

HTTP sidecar that serves the Cofiswarm agent roster and mode configuration API.

**Part of [Cofiswarm](https://keepdevops.github.io/cofiswarm-desktop/).** Author: Bret Kuhne, Coficube LLC.

## What it does

`cofiswarm-agent-registry` is a small Go HTTP service (default listen `:8012`) that:

- Loads the agent roster from a `swarm-config.json` file
- Exposes that roster over HTTP (list, get-by-name, upsert, delete, prompt override)
- Serves mode catalog / active-mode / per-mode agent lists (flat, pipeline, cascade, router)
- Persists live edits (active mode, mode agent lists, dynamic agents, prompt overrides) to an overrides JSON file
- Probes each agent's model-server port (`GET /v1/models`) on a timer and exposes a per-agent circuit-breaker snapshot at `GET /api/agents/health`
- Optionally announces roster presence on the Cofiswarm bus when `COFISWARM_BRIDGE_URL` is set

This is a self-supporting Go module in the larger Cofiswarm application: other components (dispatch, UI, launcher) call these routes rather than reading swarm-config themselves for live roster/mode state.

## How it fits in Cofiswarm

- **Source of truth for agent definitions:** [cofiswarm-config](https://github.com/keepdevops/cofiswarm-config) (`config/agents/`). This repo keeps a byte-mirror under `data/agents/` (`make sync-agents` / `make check-agents`). The running binary does **not** read `data/agents/`; it reads the assembled `swarm-config.json` agents array.
- **Runtime roster input:** `$XDG_CONFIG_HOME/cofiswarm/config/swarm-config.json` (or `-swarm-config` / `COFISWARM_SWARM_CONFIG`).
- **Live overrides:** `$XDG_DATA_HOME/cofiswarm/agent-registry/overrides.json` (or `-state` / `COFISWARM_AGENT_REGISTRY_STATE`).
- **Legacy C++ coordinator routes** that this service replaced live under `legacy/cpp/` (reference only; not built).

## Requirements

- Go **1.25** (see `go.mod`)
- A readable `swarm-config.json` at startup (the process exits if the file is missing or invalid)
- Model servers reachable on each agent's `port` only if you want meaningful `/api/agents/health` results (probes still run either way)

## Install / build

```bash
git clone https://github.com/keepdevops/cofiswarm-agent-registry.git
cd cofiswarm-agent-registry
make build
# -> bin/cofiswarm-agent-registry
```

Tests:

```bash
go test ./...
make test   # build + standalone layout check + agents-mirror drift check
```

`make check-agents` skips cleanly (exit 0) when the cofiswarm-config SoT is not checked out beside this repo. Set `COFISWARM_CONFIG_REPO` to enable the drift check / `make sync-agents`.

A multi-stage `Dockerfile` is included (listen port 8012, non-root user). Docker was not available in the environment used to author this README, so the image build was not run here.

## Usage

Flags:

```text
-listen string
      listen address (default ":8012")
-swarm-config string
      swarm-config.json path
-state string
      overrides JSON path (active mode, mode rosters, dynamic agents, prompt overrides)
```

Minimal run with an explicit swarm config:

```bash
make build
./bin/cofiswarm-agent-registry \
  -listen :8012 \
  -swarm-config /path/to/swarm-config.json \
  -state /path/to/overrides.json
```

Or via XDG defaults / env (verified):

```bash
export XDG_CONFIG_HOME=.../config   # -> .../config/cofiswarm/config/swarm-config.json
export XDG_DATA_HOME=.../share      # -> .../share/cofiswarm/agent-registry/overrides.json
./bin/cofiswarm-agent-registry -listen :8012
```

### HTTP API

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/healthz` | Liveness; body `ok` |
| `GET` | `/api/health` | `{"status":"ok","engine":"swarm-matrix"}` |
| `GET` | `/api/agents` | Agent list (routing subset: name, port, engine, plus optional description/backend/model/draft/RAG fields) |
| `POST` | `/api/agents` | Upsert a fully specified agent (`name`, `port>0`, `engine` required); `201` when created |
| `GET` | `/api/agents/{name}` | Full agent record |
| `DELETE` | `/api/agents/{name}` | Remove agent (tombstones base agents; drops dynamic ones) |
| `PUT` | `/api/agents/{name}/prompt` | Body `{"system_prompt":"..."}`; persists via overrides |
| `GET` | `/api/agents/health` | Per-agent circuit-breaker snapshot + `__config` |
| `GET` | `/api/modes` | Mode catalog with `active` flag |
| `GET`/`POST` | `/api/modes/active` | Read / set active mode (`{"mode":"flat\|pipeline\|cascade\|router"}`) |
| `GET`/`PUT` | `/api/modes/{name}/agents` | Per-mode effective roster (+ optional `max_select`, `synthesizer`, `order`, …) |

Example checks against a running instance on `:8012`:

```bash
curl -sS http://127.0.0.1:8012/healthz
curl -sS http://127.0.0.1:8012/api/health
curl -sS http://127.0.0.1:8012/api/agents
curl -sS http://127.0.0.1:8012/api/agents/health
curl -sS http://127.0.0.1:8012/api/modes
curl -sS http://127.0.0.1:8012/api/modes/active
curl -sS -X POST http://127.0.0.1:8012/api/modes/active \
  -H 'Content-Type: application/json' -d '{"mode":"flat"}'
curl -sS http://127.0.0.1:8012/api/modes/cascade/agents
curl -sS -X PUT http://127.0.0.1:8012/api/agents/scout/prompt \
  -H 'Content-Type: application/json' -d '{"system_prompt":"You are a test scout."}'
curl -sS -X POST http://127.0.0.1:8012/api/agents \
  -H 'Content-Type: application/json' \
  -d '{"name":"demo","port":8099,"engine":"llama","model":"/models/demo.gguf"}'
curl -sS -X DELETE http://127.0.0.1:8012/api/agents/demo
```

API JSON responses set `Access-Control-Allow-Origin: *`.

## Configuration

| Source | Purpose |
|--------|---------|
| `-swarm-config` / `COFISWARM_SWARM_CONFIG` / `$XDG_CONFIG_HOME/cofiswarm/config/swarm-config.json` | Roster + coordinator modes defaults (required at start) |
| `-state` / `COFISWARM_AGENT_REGISTRY_STATE` / `$XDG_DATA_HOME/cofiswarm/agent-registry/overrides.json` | Persisted active mode, mode configs, agent upserts/edits, removed-agent tombstones |
| `-listen` | Bind address (default `:8012`) |
| `COFISWARM_AGENT_HOST` | Host for model-server probes (default `127.0.0.1`) |
| `COFISWARM_AGENT_HEALTH_INTERVAL` | Probe period, Go duration (default `10s`) |
| `COFISWARM_BRIDGE_URL` | When set, publish agent-registry + per-agent presence and re-announce on bus `hello` |
| `COFISWARM_CONFIG_REPO` | Path to cofiswarm-config for `scripts/sync-agents.sh` (default `../cofiswarm-config`) |

Unset, the XDG vars resolve under `~/.config`, `~/.local/share`, and `~/.local/state` (only config + data homes are used for this service’s files). Deployed stacks often point the XDG homes at a shared tree (for example via cofiswarm-deploy `stack-up.sh`); unit/integration layout tests use `test/standalone/` via `test/scripts/env.sh`.

`configs/agent-registry.yaml.example` is **not** read by the binary (flags/env/XDG only). It still shows older FHS-style paths.

Agent JSON shape reference: `schemas/agent.json`.

## Status / limitations

- **Works as documented above** for build, unit tests, and the HTTP routes exercised against a local binary.
- **`data/agents/` is a mirror only** — useful for sync/CI against cofiswarm-config; the process never loads those files at runtime.
- **Health probing always starts** in `main`; with no model servers listening, probes fail and the breaker accumulates `recent_failures` (trips after 3 failures in a 60s window, 30s cooldown). Snapshot shape matches the legacy C++ UI contract.
- **`GET /api/agents/health` returns 503** only if the handler is constructed without a breaker (`WithHealth` not wired). The shipped `main` always wires probing.
- **Presence publishing is optional** and inactive unless `COFISWARM_BRIDGE_URL` is set.
- **`configs/agent-registry.yaml.example` is unused** by the Go service.
- **`legacy/cpp/` is archival reference**, not part of the build.
- Process **fatals on missing/invalid swarm-config** at startup.

## License

Apache License 2.0. See [`LICENSE`](LICENSE). Copyright 2026 Bret Kuhne, Coficube LLC.
