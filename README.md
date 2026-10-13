# cofiswarm-agent-registry

Agent roster + mode configuration API (extracted from coordinator).

- Migration: Sprint 7 in [MIGRATION-SPRINTS](https://github.com/keepdevops/cofiswarm-docs/blob/main/MIGRATION-SPRINTS.md)
- SoT for agent JSON: `cofiswarm-config` — `data/agents/` is a mirror
- Legacy C++: `legacy/cpp/`

## HTTP (coordinator parity)

| Route | Description |
|-------|-------------|
| `GET /healthz` | Liveness |
| `GET /api/health` | `{"status":"ok","engine":"swarm-matrix"}` |
| `GET /api/agents` | Agent list |
| `PUT /api/agents/{name}/prompt` | Update system prompt (live; config mirror sprint 13) |
| `GET /api/modes` | Mode catalog + active flag |
| `GET/POST /api/modes/active` | Read/set active mode |
| `GET/PUT /api/modes/{name}/agents` | Per-mode roster |

Default listen: `:8012`.

## Build & run

```bash
make build
./bin/cofiswarm-agent-registry    # roster: $XDG_CONFIG_HOME/cofiswarm/config/swarm-config.json, or -swarm-config <path>
```

## Paths (XDG)

| Path | Purpose |
|------|---------|
| `$XDG_CONFIG_HOME/cofiswarm/config/swarm-config.json` | roster source (read) |
| `$XDG_DATA_HOME/cofiswarm/agent-registry/overrides.json` | mode roster overrides |

Unset, the XDG vars default to `~/.config`, `~/.local/share` and `~/.local/state`.
The deployed stack points them at `~/cofiswarm/home` (`cofiswarm-deploy/scripts/stack-up.sh`);
tests point them at `test/standalone/` (`test/scripts/env.sh`).

