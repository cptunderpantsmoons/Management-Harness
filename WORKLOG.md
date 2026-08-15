# Worklog — Management Harness Rectification

Chronological record of work. All dates 2026-08-15 unless noted.

## Session 1 — Critical batch (CRIT-001..010)
- Hardened request timeouts + TLS (CRIT-001).
- Added hard request body size limit (CRIT-002).
- Moved all secrets to env vars; removed dead `PostgresConfig` (CRIT-003 / HIGH-008).
- Restricted CORS to configured origins (CRIT-004).
- Added request payload validation (CRIT-005).
- Hardened in-memory store; added memory-pressure warnings (CRIT-006).
- Applied PII redaction to audit records and streamed responses (CRIT-007).
- Wired budget `Check`/`RecordUsage` into proxy after auth (CRIT-008).
- Wired `selectProvider` so a configured upstream is actually used (CRIT-009).
- Made audit writer non-blocking (no-drop) with chain-file persistence; added proxy
  rate limiter + `X-Request-ID` correlation (CRIT-010).

## Session 2 — High batch part 1 (HIGH-001, HIGH-002, HIGH-003, HIGH-006, HIGH-007, HIGH-009)
- HIGH-001: `handleReady` uses detached 2s context and pings `BudgetStore.Ping`
  (added `Ping` to `BudgetStore` interface; impl'd memory + redis).
- HIGH-002: manager `server.go` serves `/metrics`, `/readyz`, `/livez` (parity with proxy).
- HIGH-003: added real `start := time.Now()` + `RecordRequest(time.Since(start))` to
  `handleChatStream` and `handleAnthropicMessages`.
- HIGH-006: routed MCP `handleToolsCall` through guardian + budget + audit + response
  redaction; made `audit()` nil-safe; updated `proxy_test.go` with full deps.
- HIGH-007: rewrote manager auth middleware to resolve `*models.Identity` (roles from
  JWT claims / admin token); added `RequireRole`/`RequireAdmin`/`hasAnyRole`;
  gated mutating manager routes with `RequireAdmin`; added `auth_test.go`.
- HIGH-009: added `internal/components/budget/period.go` (period rollover) for
  memory + redis stores; added `period_test.go`.

## Session 3 — Circuit breaker + richer metrics (HIGH-004, HIGH-005)
- HIGH-004: created `internal/components/circuitbreaker/breaker.go` (closed/half-open/
  open, consecutive-failure trip, cooldown probe; `HealthCheck`/`EstimateCost` bypass);
  wired into `bootstrap.Build` for every provider; breaker state reporter → metrics.
- HIGH-005: switched `MetricsCollector` to a dedicated `*prometheus.Registry` +
  `Handler()`; added `breakerState` gauge, `budgetExceeded` counter; added
  `SetBreakerState`/`RecordBudgetExceeded`; record budget-exceeded in proxy handlers.
  Added `circuitbreaker/breaker_test.go`.

## Session 4 — Metrics investigation + build fix
- Investigated `/metrics` returning 0 bytes: root cause was that a Prometheus
  `CounterVec`/`GaugeVec` only emits a family after the first `.WithLabelValues()`
  (i.e., after real traffic). The earlier "promauto not registered" was a false alarm.
- Found a genuine defect: `handleChatCompletion`'s no-provider 503 path did NOT call
  `RecordRequest`, so a no-upstream proxy never populated metrics. Fixed by recording
  `("none", model, "unavailable")` on that path.
- Fixed compile error: duplicate `start` declaration in `handleChatCompletion`
  (`cmd/proxy/main.go`) — inner `start := time.Now()` changed to `start = time.Now()`.
- Smoke-tested proxy: `/metrics` now returns 1860 bytes / 19 harness series after one
  request, including the recorded request.

## Session 5 — Verification + plan/worklog
- `go build ./...`, `go vet ./...`, `go test ./... -count=1` all green.
- Manager smoke: `/healthz`,`/readyz`,`/livez` → 200; `/api/v1/users` without token →
  401; with admin token → 201; `/metrics` exposed (0 bytes pre-traffic, expected).
- Verified gaps for the plan:
  - `RecordCost` (per-identity cost) is defined in `metrics.go:118` but **never called**
    by the proxy → REM-001.
  - Circuit-breaker thresholds hardcoded via `DefaultConfig()` at
    `internal/bootstrap/bootstrap.go:82` → REM-002.
  - No integration/E2E test for the full pipeline → REM-003.
  - No performance re-baseline (P95 < 50ms) → REM-004.
  - Proxy vs manager middleware not unified → REM-005 (deferred).
- Wrote `RECTIFICATION_PLAN.md` and this `WORKLOG.md`.

## Summary of remaining work
- REM-001: wire `RecordCost` into proxy completion/stream handlers.
- REM-002: make circuit-breaker thresholds configurable via config.
- REM-003: integration / E2E test for full proxy pipeline (auth→guardian→budget→breaker→metrics).
- REM-004: performance re-baseline (P95 < 50ms).
- REM-005: unify shared middleware chain (deferred).

## Session 6 — Finish HIGH-004/HIGH-005 + REM-001..004
- REM-001 (cost metric): created `internal/core/interfaces/pricing.go` (`Pricing`
  interface) and `internal/core/pricing/price.go` (`DefaultPricing`, `Default()`,
  built-in `rateTable` keyed by `"provider:model"` with `default_rate` fallback via
  `PricingConfig`). Added `deps.Dependencies.Pricing` and wired `pricing.Default()` in
  `bootstrap.go`. Added `recordCost(d, r, provider, model, usage)` helper in
  `cmd/proxy/main.go` and called it from the completion, stream, and Anthropic success
  paths. `internal/core/pricing/price_test.go` added.
- REM-002 (configurable breaker): added `BreakerConfig` (`max_failures`, `cooldown`) to
  `Config` and `ProviderConfig`; `setDefaults` (5/10s); `bootstrap.go` now reads config
  instead of `circuitbreaker.DefaultConfig()`. Added `Config()` accessor to the breaker
  and a top-level `breaker` section in `configs/config.yaml`.
- REM-003 + REM-004 (integration + perf): added `cmd/proxy/proxy_integration_test.go`
  (package `main`, uses `setupRouter`) covering auth→guardian (injection block + PII
  redact)→budget (allow + exceed)→circuit breaker (trip)→metrics (cost + breaker
  state), plus `TestProxyLatencyBaseline` asserting P95 < 50ms over 200 requests. All
  passing.
- REM-002 test: added `internal/bootstrap/bootstrap_test.go` asserting global and
  per-provider breaker overrides are honoured. Fixed a template bug (missing newline
  between `enabled: true` and the appended `breaker:` block) that produced
  `enabled: truebreaker:` and a YAML parse panic.
- `go build ./...`, `go vet ./...`, `go test ./... -count=1` all green. Updated
  `RECTIFICATION_PLAN.md` (HIGH-004/005 + REM-001..004 → Done; REM-005 deferred) and
  this worklog.

## Final state (end of Session 6)
- All CRIT/HIGH items done. REM-001..004 done. REM-005 deferred (no per-role proxy gating needed).
- Nothing outstanding except the deferred REM-005.
