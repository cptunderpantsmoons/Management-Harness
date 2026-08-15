# Rectification Plan — Management Harness

Status as of **2026-08-15**. Scope: pre-production gate review hardening of the
proxy + manager + core components. Severity tiers: **Critical** (must-fix before
any deploy), **High** (must-fix before production traffic), **Remaining** (post-hardening
polish / verification that was explicitly deferred).

Legend: ✅ Done · 🟡 Partial · ⬜ Not started

---

## Status Overview

| ID | Item | Status |
|----|------|--------|
| CRIT-001 | Request timeouts + TLS hardening | ✅ Done |
| CRIT-002 | Request body size limit | ✅ Done |
| CRIT-003 | Secrets via env (remove PostgresConfig) | ✅ Done |
| CRIT-004 | CORS restriction | ✅ Done |
| CRIT-005 | Input validation | ✅ Done |
| CRIT-006 | In-memory store hardening / memory warnings | ✅ Done |
| CRIT-007 | PII redaction (audit + responses) | ✅ Done |
| CRIT-008 | Budget enforcement wired into proxy | ✅ Done |
| CRIT-009 | Router / `selectProvider` wired | ✅ Done |
| CRIT-010 | Audit no-drop + chain persistence + proxy rate limit + X-Request-ID | ✅ Done |
| HIGH-001 | Realistic `/readyz` (detached ctx + BudgetStore.Ping) | ✅ Done |
| HIGH-002 | Manager `/metrics` + `/readyz` + `/livez` parity | ✅ Done |
| HIGH-003 | Accurate request durations on all handlers | ✅ Done |
| HIGH-004 | Circuit breaker component + wiring | 🟡 Partial |
| HIGH-005 | Richer metrics (breaker state, budget-exceeded, cost) | 🟡 Partial |
| HIGH-006 | MCP governance (guardian + budget + audit) | ✅ Done |
| HIGH-007 | Manager RBAC (role/permission enforcement) | ✅ Done |
| HIGH-008 | PostgresConfig removed (verify no refs) | ✅ Done |
| HIGH-009 | Budget monthly/quarterly/annual rollover | ✅ Done |
| REM-001 | Wire `RecordCost` (per-identity cost) into proxy handlers | ⬜ Not started |
| REM-002 | Make circuit-breaker thresholds configurable via config | ⬜ Not started |
| REM-003 | Integration / E2E test for full proxy pipeline | ⬜ Not started |
| REM-004 | Performance re-baseline (P95 < 50ms) | ⬜ Not started |
| REM-005 | Unify shared middleware chain (proxy vs manager) | ⬜ Deferred |

---

## Done (verified)

### Critical batch (CRIT-001..010)
- **CRIT-001** — Per-request client/server timeouts and TLS config hardened.
- **CRIT-002** — Hard request body size limit on proxy + manager.
- **CRIT-003** — All secrets sourced from env (`MH_*` vars, `.env.example`); dead
  `PostgresConfig` removed (HIGH-008 confirms zero postgres references in Go).
- **CRIT-004** — CORS restricted to configured origins.
- **CRIT-005** — Request payloads validated before use.
- **CRIT-006** — In-memory store hardened; memory-pressure warnings.
- **CRIT-007** — PII redaction applied to audit records and streamed responses.
- **CRIT-008** — Budget `Check`/`RecordUsage` enforced in proxy after auth.
- **CRIT-009** — `selectProvider` wired so a configured provider is actually used.
- **CRIT-010** — Audit writer made non-blocking (no-drop) with chain-file
  persistence; proxy rate limiter + `X-Request-ID` correlation.

### High batch (HIGH-001..009)
- **HIGH-001** — `handleReady` uses a detached 2s context and pings `BudgetStore.Ping`
  (added to the `BudgetStore` interface; implemented for memory + redis stores).
- **HIGH-002** — Manager `server.go` now serves `/metrics` (`MetricsCollector.Handler()`),
  `/readyz` (`handleReady` pings BudgetStore), `/livez`. Smoke-tested: all 200.
- **HIGH-003** — `handleChatCompletion`, `handleChatStream`, `handleAnthropicMessages`
  record real durations + status. Fixed a real gap: the no-provider 503 path in
  `handleChatCompletion` was not recording a metric — now records
  `("none", model, "unavailable")` so `/metrics` populates even with no upstreams.
- **HIGH-006** — `internal/adapters/mcp/proxy.go` `handleToolsCall` runs the guardian
  scan (block injection/jailbreak, PII redact), budget check/record when `RequireAuth`,
  audit log, and response redaction. `audit()` made nil-safe.
- **HIGH-007** — `internal/api/middleware/auth.go` resolves `*models.Identity` from JWT
  claims / admin token; `RequireRole`/`RequireAdmin`/`hasAnyRole`/`IdentityFromContext`
  added; manager mutating routes gated by `RequireAdmin`. Tests added.
- **HIGH-008** — `grep -rin "Postgres\|postgres"` across Go sources returns nothing.
- **HIGH-009** — `internal/components/budget/period.go` (`PeriodStart`, `rolloverUsage`)
  applied to `GetUsage`/`IncrementUsage` (memory) and `GetUsage`/`resetUsage` (redis, Lua).
  Tests added.

---

## 🟡 Partial (needs finishing)

### HIGH-004 — Circuit breaker (component done, config hardcoded)
- ✅ `internal/components/circuitbreaker/breaker.go` wraps `LLMProvider`
  (closed/half-open/open, trips after N consecutive failures, cooldown probe);
  `HealthCheck`/`EstimateCost` bypass the breaker. Wired in `bootstrap.Build`.
- ⬜ **Left:** thresholds are hardcoded via `circuitbreaker.DefaultConfig()` at
  `internal/bootstrap/bootstrap.go:82` (`MaxFailures: 5`, `Cooldown: 10s`).
  Make them configurable via `ProxyConfig`/`ProviderConfig` (and surface in configs).

### HIGH-005 — Richer metrics (most wired, cost not recorded)
- ✅ `breakerState` gauge (0/1/2), `budgetExceeded` counter, token counters
  (`RecordTokens`) all wired and emitting.
- ✅ `MetricsCollector` switched to a dedicated `*prometheus.Registry` + `Handler()`
  so exposition is independent of the global default registry.
- ⬜ **Left (REM-001):** `RecordCost(userID, teamID, provider, cost float64)` exists
  in `metrics.go:118` but is **never called** by the proxy. Wire it into the
  completion + stream success paths (compute cost from `resp.Usage` via a pricing
  source). Without this, the per-identity/per-team cost metric stays empty.

---

## ⬜ What Is Left To Do (explicit)

1. **REM-001 — Wire `RecordCost` into proxy handlers.**
   - Files: `cmd/proxy/main.go` (completion + stream success paths).
   - Add cost computation (usage → USD via model pricing) and call
     `d.Metrics.RecordCost(identity.ID, identity.TeamID, provider.Name(), cost)`.
   - Depends on a pricing source (reuse `optimizer`/router pricing or a small
     priced-model map).
   - Acceptance: `harness_*_cost_total{user_id,team_id,provider}` increments after a
     successful completion.

2. **REM-002 — Configurable circuit-breaker thresholds.**
   - Files: `internal/core/config` (add breaker fields to `ProxyConfig`/`ProviderConfig`),
     `internal/bootstrap/bootstrap.go` (read config instead of `DefaultConfig()`),
     `configs/config.yaml` (document defaults).
   - Acceptance: changing `max_failures`/`cooldown` in config changes breaker behavior;
     unit test for config-driven thresholds.

3. **REM-003 — Integration / E2E test for the full proxy pipeline.**
   - Stand up proxy with a mock/fake upstream provider (in-process `LLMProvider`).
   - Assert the chain: auth → guardian (threat block + PII redact) → budget
     (allow + exceed) → circuit breaker (trip on repeated failures) → metrics
     (`/metrics` reflects requests, budget-exceeded, breaker state).
   - Acceptance: a Go integration test under `cmd/proxy` or `internal/integration`.

4. **REM-004 — Performance re-baseline.**
   - Load test the proxy path (guardian + budget + breaker + metrics) and capture
     p50/p95/p99 latency. Verify the plan's **P95 < 50ms** target with the hardened
     middleware in place.
   - Acceptance: a recorded baseline (numbers committed to docs) showing P95 < 50ms;
     flag any regression from the added governance layers.

5. **REM-005 — Unify shared middleware chain (deferred).**
   - Proxy applies `d.Auth.Middleware` (auth) but not `RequireRole`; manager applies
     `RequireAdmin`. Consider a shared identity/RBAC middleware package so role checks
     are consistent across both binaries. Deferred — proxy does not currently need
     per-role gating, only identity for budget keying.

---

## Verification (last run, 2026-08-15)
- `go build ./...` → clean
- `go vet ./...` → clean
- `go test ./... -count=1` → all packages pass
  (new: `circuitbreaker`, `budget`, `api/middleware`, `adapters/mcp`, metrics)
- Proxy smoke: POST `/v1/chat/completions` with no upstream → `/metrics` returns
  1860 bytes, 19 harness series incl.
  `harness_proxy_requests_total{model="gpt-4o",provider="none",status="unavailable"} 1`.
- Manager smoke: `/healthz`,`/readyz`,`/livez` → 200; `/api/v1/users` without token
  → 401; with admin token → 201.

## Out of scope / explicitly dropped
- **Postgres stores** — removed dead `PostgresConfig` rather than implementing
  Postgres backends (HIGH-008). Redis + in-memory remain the only BudgetStore impls.
