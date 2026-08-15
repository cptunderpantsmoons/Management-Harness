# Management Harness

A production-ready **AI Management Harness** — a Go-based proxy gateway that
intercepts, secures, governs, and optimizes AI tool traffic (Claude Desktop,
Claude Code, Cursor, Cline, custom agents) for enterprise teams.

It sits between end-user AI tools and upstream LLM providers (OpenAI, Anthropic),
providing:

- **Unified authentication** via `hk_`-prefixed API keys (SHA-256 hashed, never stored raw).
- **Per-user / team / org budget enforcement** with soft/hard limits.
- **Security guardian** — prompt-injection, jailbreak, tool-escalation detection and PII redaction (18 PII patterns).
- **Policy engine** — priority-ordered, hot-reloadable YAML rules.
- **Model router** — cost/performance-based provider selection with health checks.
- **Immutable audit logging** — SHA-256 hash-chained events, tamper-evident.
- **Prompt optimizer** — compression with semantic-preservation safeguards.
- **Observability** — Prometheus metrics and a management dashboard.

## Architecture

```
AI Tool ──► Proxy (auth → budget → guardian → router → provider) ──► LLM
              │
              ├── Metrics (Prometheus)
              ├── Audit (hash-chained, immutable)
              └── Manager API + Web Dashboard
```

Components are modular and independently testable:

| Component | Package |
|-----------|---------|
| Core models / interfaces | `internal/core/models`, `internal/core/interfaces` |
| Config | `internal/core/config` (Viper) |
| Auth | `internal/components/auth` |
| Budget | `internal/components/budget` |
| Guardian | `internal/components/guardian` |
| Policy | `internal/components/policy` |
| Router | `internal/components/router` |
| Optimizer | `internal/components/optimizer` |
| Cache | `internal/components/cache` |
| Providers | `internal/adapters/{openai,anthropic,mcp}` |
| Observability | `internal/observability/{metrics,audit}` |
| Manager API | `internal/api` |
| Proxy / Manager / MCP | `cmd/{proxy,manager,mcp-proxy}` |

## Quick start

```bash
# 1. Install Go 1.23+ and dependencies
go mod download

# 2. Build all binaries
make build            # -> bin/management-harness-{proxy,manager,mcp}

# 3. (Optional) Start local infra (Postgres, Redis, Prometheus, Grafana)
make docker-up

# 4. Run the proxy + manager
MH_CONFIG_FILE=./configs/config.yaml ./bin/management-harness-proxy &
MH_CONFIG_FILE=./configs/config.yaml ./bin/management-harness-manager &
```

The proxy listens on `:8080` (OpenAI-compatible `/v1/chat/completions`,
`/v1/messages`, streaming at `/v1/chat/completions/stream`). The manager
listens on `:8090` (`/api/v1/...` + embedded dashboard at `/`).

## Configuration

Configuration is loaded from `configs/config.yaml` and overridden by
`MH_*` environment variables (e.g. `MH_SERVER_PORT`, `MH_PROXY_REQUIRE_AUTH`).
See `.env.example` for the full list.

Providers are disabled by default. Enable and configure them under
`providers:` in `configs/config.yaml` (or `MH_PROVIDERS_OPENAI_ENABLED=true`).

## Authentication flow

1. Create a user via the Manager API (`POST /api/v1/users`).
2. Mint an API key (`POST /api/v1/users/{id}/keys`) — the raw key is returned **once**.
3. Call the proxy with `Authorization: Bearer hk_...`.

> **Note:** The default `MemoryKeyStore` / `MemoryBudgetStore` are per-process
> state. When running the proxy and manager as **separate processes** (as above),
> they each have their own in-memory stores, so a key minted by the manager is
> not visible to the proxy. For multi-process or production deployments, enable
> **Redis** (`MH_REDIS_ENABLED=true`) so the key/budget stores are shared, or run
> both behind a shared Postgres-backed store.

## Testing

```bash
make test    # go test ./... -race
make vet     # go vet ./...
```

## API reference

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/users` | List users |
| POST | `/api/v1/users` | Create user |
| GET/PUT/DELETE | `/api/v1/users/{id}` | Get/update/delete user |
| GET/POST | `/api/v1/users/{id}/keys` | List/create keys |
| POST | `/api/v1/users/{id}/keys/{key_id}/revoke` | Revoke key |
| GET/PUT | `/api/v1/users/{id}/budget` | Get/set budget |
| GET | `/api/v1/budget/usage` | Budget usage |
| GET/POST | `/api/v1/policies` | List/create policies |
| PUT/POST | `/api/v1/policies/{id}` + `/activate` | Update/activate |
| GET | `/api/v1/audit/events` | Audit events |
| GET | `/api/v1/audit/verify` | Verify hash-chain integrity |

## Docker

```bash
docker build -t management-harness .
docker run -p 8080:8080 -p 8090:8090 management-harness
```

## Status

This is the MVP foundation: a compiling, tested, runnable proxy + manager with
auth, budget, guardian, policy, router, cache, optimizer, observability, and a
dashboard. Provider SDKs are implemented over `net/http` for transparency; the
Redis budget store, Kubernetes manifests, and Terraform are provided for
production rollout.
