# Security Review — Implementation Tracker

Execution record against [`SECURITY_REVIEW_PLAN.md`](SECURITY_REVIEW_PLAN.md).
This document tracks **what has been done, what is in progress, and what
remains**. Evidence transcripts are archived under `security/evidence/`.

| Field | Value |
|---|---|
| Branch | `security-analysis` (local fork only) |
| Plan status | Approved (P0 complete) |
| Last updated | 2025-12-23 — **review complete (P0–P5)** |
| Constraints | Documents only — no production code changes from this review; no credentials in any artifact |

---

## 1. Status dashboard

### Phase status

| Phase | Description | Status |
|---|---|---|
| P0 | Setup & plan | ✅ **Complete** |
| P1 | Inventories & automated baseline | ✅ **Complete** — scans, endpoint/label/action inventories, dependency table, redaction sweep, SC query sweep |
| P2 | Manual deep dives (SA–SH) | ✅ **Complete** — all area checklists closed (this session) |
| P3 | Live verification (disposable PG 17.6) | ✅ **Complete** — all planned tests + slot-exhaustion DoS proof (transcript: `security/evidence/p3-live-transcript.txt`) |
| P4 | Findings consolidation | ✅ **Complete** — register finalized below (35 records, deduplicated, severities reviewed) |
| P5 | Implementation `.md` handoff | ✅ **Complete — and executed** — [`SECURITY_REMEDIATION_PLAN.md`](SECURITY_REMEDIATION_PLAN.md): all 10 items (R1–R10) implemented in 3 waves (commits `a3a8d6a`, `0901362`, `36e30f2`), live-verified against disposable PG 17.6 |

### Area status — all ✅ complete

| Area | Focus | Status | Highlights |
|---|---|---|---|
| SA | Secrets & credentials | ✅ 7/7 | DSN/redaction/log sweeps; profiles secret-free; secret-file decision made (SRP-SA-005) |
| SB | HTTP attack surface | ✅ 7/7 | Live endpoint matrix; DoS + pprof findings; auth inheritance + collision guard verified |
| SC | Query construction & injection | ✅ 5/5 | Full SQL sweep; escaping verified; YAML libs patched; label-injection analysis closed |
| SD | Input validation & DoS | ✅ 7/7 | **Root cause of dial-unboundedness found (SRP-SD-003)**; auto-discover + cardinality closed |
| SE | Info exposure via metrics | ✅ 5/5 | pg_settings vartype analysis; log-content review; include_query docs adequate |
| SF | Dependencies & supply chain | ✅ 6/6 | govulncheck local run, dep audit, action pins, workflow conditions, scripts, Makefile note |
| SG | Deployment artifacts | ✅ 5/5 | Dockerfile, rc script (full pass), docs/quickstarts, default posture classified |
| SH | Go implementation hygiene | ✅ 6/6 | vet/race/lint clean; reload race safe; leaks/ctx/panics audited; partial-metric buffering verified |

---

## 2. Automated baseline (P1) — results

All commands run locally on the fork (required: `.github/workflows/govulncheck.yml`
has `if: github.repository_owner == 'prometheus' || ...` and **skips forks**).

| Tool | Command | Result | Evidence |
|---|---|---|---|
| `govulncheck` | `govulncheck ./...` | ⚠️ **5 stdlib vulns affect this code** at go1.27.3; +2 imported / +1 required-but-not-called | `security/evidence/govulncheck.txt` |
| `go vet` | `go vet ./...` | ✅ Clean (exit 0) | `security/evidence/govet.txt` |
| `go test -race` | `go test -race ./...` (unit; integration is `//go:build integration`-gated) | ✅ All 5 packages pass, no races | `security/evidence/gotest-race.txt` |
| `golangci-lint` | `golangci-lint run ./...` | ✅ 0 issues | `security/evidence/golangci-lint.txt` |
| `gosec` | `gosec -quiet ./...` | ❌ Tool failure — panics (`unsupported version: 5`, bundled `x/tools@v0.1.12` predates Go 1.27 export data) | `security/evidence/gosec.txt` |

### govulncheck detail (see SRP-SF-001)

| Vuln | Summary | Found in | Fixed in |
|---|---|---|---|
| GO-2026-6859 | **HTTP/1 server crash via MaxBytesReader header race** (DoS) | `net/http@go1.27.3` | go1.27.4 |
| GO-2026-7037 | Excessive allocations in media type parsing | `net/http@go1.27.3` | go1.27.5 |
| GO-2026-7038 | Excessive memory from unused JSON errors | `encoding/json@go1.27.3` | go1.27.5 |
| GO-2026-7039 | Content-Disposition memory pinning | `mime/multipart@go1.27.3` | go1.27.5 |
| GO-2026-7052 | ReverseProxy trailer CPU (also stdlib http2 path) | `golang.org/x/net@v0.62.0`, `net/http/internal/http2@go1.27.3` | x/net v0.64.0, go1.27.5 |

Reachability: traces enter through `bootstrap.Run` → `http.Server.Serve` — i.e. the
exporter's own listener — so GO-2026-6859 (server crash) is reachable from the
network by default posture. Local toolchain is go1.27.3; **CI also builds with
1.27.x** (`golangci-lint.yml` `go-version: 1.27.x`, `changelog.yml` `1.27`),
so CI-built binaries carry the same exposure until the toolchain is ≥ 1.27.5.

---

## 3. Findings register (final, P4)

Format per plan §6. Status: **Confirmed** (evidence complete) · **Verified-OK**
(checked, no issue — recorded as positive evidence).

### Actionable findings (9)

| ID | Area | Severity | Class | Finding |
|---|---|---|---|---|
| SRP-SD-003 | SD | **Medium** | Correctness | **Collection-timeout cannot bound connection establishment (root cause of the live 135.2s hang).** Both runtime paths call `sql.Open("postgres", dsn)` with a **string DSN**; lib/pq v1.12.3 implements no `driver.DriverContext`, so database/sql falls back to `dsnConnector` whose `Connect(_ context.Context)` **ignores ctx** (Go stdlib `database/sql/sql.go:813-815`), and lib/pq's `Open(dsn)` dials with `context.Background()` (`lib/pq@v1.12.3 conn.go:232-241`). Dials therefore run to the OS TCP timeout (~130s) regardless of `--collection-timeout` — verified live (SRP-SB-001: 135.2s). Affects `/metrics` (operator DSNs) and `/probe` (client-chosen targets). **`connect_timeout` in the DSN *is* honored** (lib/pq `cfg.ConnectTimeout` → `DialTimeout` + deadline, `conn.go:434-458`) — practical mitigation today. Code remediation: `sql.OpenDB(pq.NewConnector(dsn))` so `Connect(ctx)` propagates, or set a default `connect_timeout`. |
| SRP-SB-001 | SB | **Medium** | Correctness | `/probe` has no per-request timeout (`TODO(@sysadmind): Timeout`, `cmd/postgres_exporter/probe.go`). Live: black-holed target held a request **135.2s** (mechanism: SRP-SD-003). **Slot exhaustion DoS proven**: 45 parallel black-holed probes → legitimate `/probe` gets instant **HTTP 503** (all 40 `--web.max-requests` slots pinned, ~135s window, trivially renewable). `/metrics` unaffected (separate handler/limit — verified live). Remediation: per-request `context.WithTimeout` in the probe handler + `connect_timeout` guidance in auth-module options docs. |
| SRP-SB-002 | SB | **Medium** (posture-dependent) | Improvement | `/debug/` (pprof) mounted on the main listener (`cmd/postgres_exporter/main.go:20,214`). Live without `--web.config.file`: **unauthenticated HTTP 200** on `/debug/pprof/`. **`/debug/pprof/cmdline` echoes the process argv verbatim** — any credential placed in a flag value is disclosed to unauthenticated clients. Heap and `goroutine?debug=2` profiles contain **no secrets** (stack traces/sizes only). Also enables unauthenticated CPU burn via `/debug/pprof/profile`. Remediation: flag-gate the pprof route (cf. `--web.enable-pprof` pattern in other exporters). |
| SRP-SF-001 | SF | **Medium** | Improvement | Binaries built with go1.27.3 affected by 5 stdlib vulns; GO-2026-6859 is a network-reachable HTTP server crash. Fix: build with Go ≥ 1.27.5 (CI toolchain + consider `toolchain` directive in `go.mod`). |
| SRP-SE-001 | SE | Low | Improvement | `pg_stat_statements` exposes raw SQL text as `query` label when `include_query` enabled (default **off**); `user`/`datname` labels always on. Docs warn (`docs/secrets.md:53`, `configuration.md:101`). Cardinality bounded by `limit` (default 100)/`query_length` (120). |
| SRP-SG-001 | SG | Low | Improvement | `postgres_exporter.rc` default DSN uses `sslmode=disable` — unencrypted DB channel by default on FreeBSD deployments. |
| SRP-SA-005 | SA | Low | Improvement | Secret files (`datasource.*-file`, config file) are read with `os.ReadFile` with **no warning for world-readable files**. Decision (this review): recommend a startup/parse-time warning when secret-bearing files are group/world-readable. |
| SRP-SB-008 | SB | Low | Info | `/-/reload` is **not** wrapped in `MaxRequestsHandler` (`main.go:289` registers via `b.HandleFunc` directly, unlike `/probe` at `main.go:286`) — unauthenticated unbounded concurrent config file reads + YAML parses. Per-request cost is bounded (fixed operator-controlled file); classification: low DoS surface. Optional hardening: wrap like `/probe`. |
| SRP-SG-003 | SG | Info | Improvement | README/docs quickstarts use `sslmode=disable` + sample passwords (localhost-scoped examples: `README.md:26,298,331,409,418,562`). Suggest a production note recommending `sslmode=verify-full` for non-localhost connections. |

Plus **accept-as-designed** records: SRP-SC-003 (legacy `SELECT * FROM %s` — operator `queries.yaml`, TB-2 trusted), SRP-SB-007 (malformed probe target → 200 + `pg_up 0` exposition — standard multi-target pattern), SRP-SE-004 (conversion-failure logs echo a single DB cell value, `exporter/postgres_exporter.go:306` — legacy path, error-only).

### Verified-OK records (positive evidence, 21)

| ID | Area | Verified property |
|---|---|---|
| SRP-SA-001 | SA | DSN parse errors never echo credentials (generic errors; key=value→URL fallback blocked; tests assert `DSN.String()` non-leak). `config/dsn.go:177-209,257`, `exporter/util.go:177-184`. |
| SRP-SA-002 | SA | `/probe` HTTP error bodies carry no DSN/credential content (code + live). |
| SRP-SA-003 | SA | Connection/discovery error paths consistently use `config.RedactError`/`loggableDSN`. |
| SRP-SA-004 | SA | pprof heap/goroutine profiles contain no credentials (live); `Servers` DSN map keys not dumpable via profiles. |
| SRP-SA-006 | SA | Exhaustive log-site audit (54 sites; 31 dynamic-content reviewed): no credential exposure anywhere; only catalog names, fingerprints, errors, and the SRP-SE-004 cell-value case. |
| SRP-SB-004 | SB | `--web.config.file` auth protects **all** endpoints (live: 401 without/bad creds on `/metrics`, `/probe`, `/-/reload`, `/debug/pprof/`). |
| SRP-SB-005 | SB | Telemetry-path collisions guarded at startup (toolkit `bootstrap.go:318-326`). |
| SRP-SB-006 | SB | `collect[]`/`exclude[]` validated → 400 on unknown/conflict (live). |
| SRP-SC-001 | SC | `statDatabaseQuery` composes SQL from constant column list only. |
| SRP-SC-002 | SC | `buildExclusionClause` quote-doubling correct (PG default `standard_conforming_strings=on`); operator-flag input only; numerics via `%d` on parsed `uint`. |
| SRP-SC-004 | SC | YAML libs at patched versions (`yaml.v2 v2.4.0`, `yaml.v3 v3.0.1`), operator-controlled input, govulncheck clean. |
| SRP-SC-005 | SC | Label injection: DB-derived label values are escaped by `client_golang`/`expfmt` at exposition time (text-format escaping of `\`, `"`, newline); metric names from GUCs sanitized (`.`/`-`→`_`, `pg_setting.go:124`). Unit tests to be added in implementation phase. |
| SRP-SD-001 | SD | `/probe` bounded by `--web.max-requests` default 40; `/metrics` responsive while probe slots pinned (live). |
| SRP-SD-004 | SD | Auto-discover bounded: default concurrency 10, ctx-cancelling workers and feeder, per-scrape rediscovery, single shared deadline (`collector/database_discovery.go`, `collector.go:279-305`). |
| SRP-SD-005 | SD | Cardinality table built (`security/evidence/cardinality-table.md`): all default-on label sets bounded by DB object counts; the only text label is opt-in and flag-bounded. |
| SRP-SE-002 | SE | `pg_settings` emits only bool/int/real; string GUCs (commands, paths) never exposed (live: 270 metrics). |
| SRP-SE-003 | SE | `include_query` documentation adequate: warns about query literals in 3 places (`README.md:201`, `configuration.md:101`, `secrets.md:53`). |
| SRP-SF-002 | SF | govulncheck CI skips forks by design; local run mandatory and performed. |
| SRP-SH-001 | SH | `go vet`, `go test -race`, `golangci-lint` all clean. |
| SRP-SH-002 | SH | Reload race safe: pointer-swap under RWMutex, copy-on-write, failed reloads never swap. |
| SRP-SH-003 | SH | Panic surface minimal: single init-time guard (`registerCollector`, `collector/collector.go:115`); `MustNewConstMetric` used with static descs; no runtime panics from DB-derived data. |
| SRP-SH-004 | SH | All collectors use ctx-aware DB APIs (`QueryContext`/`QueryRowContext`; zero non-ctx DB I/O); `execute()` buffers metrics so partial sets are never emitted after error (AGENTS.md requirement honored, `collector/collector.go:417-437`). |
| SRP-SH-005 | SH | Leak audit clean: `Servers.GetServer` closes+deletes on ping failure; `PostgresCollector.Collect` defers `inst.Close()`; probe defers `runtime.Close()`; `NewRuntime` closes on error paths. |
| SRP-SF-003 | SF | Fork-ops note: `ci.yml` `publish_main` fires on push to fork `master`, fails harmlessly (no secrets). |
| SRP-SG-002 | SG | `docs/secrets.md` accurate; Dockerfile: `USER nobody`, no secrets baked in. |
| SRP-SG-004 | SG | rc script full pass: `nobody` default, pidfile installed with owner/group perms, daemon wrapper. |

### Severity summary

No `Critical`/`High`. Three `Medium` findings — SRP-SD-003 (root cause),
SRP-SB-001 (its `/probe` DoS consequence), SRP-SB-002 (unauthenticated pprof +
argv disclosure) — are **default-posture dependent**: all are fully mitigated
today by configuring `--web.config.file` auth (SRP-SB-004), and SRP-SD-003/SB-001
additionally by `connect_timeout` in DSNs. Nothing warrants coordinated
disclosure handling; all findings have practical mitigations available in
current versions.

---

## 4. Per-area execution log — all closed

### SA — Secrets & credential handling ✅
- ✅ DSN parse error analysis (SRP-SA-001); `/probe` error bodies (SRP-SA-002); log-path redaction sweep (SRP-SA-003)
- ✅ pprof profile secret-content check, live (SRP-SA-004)
- ✅ Secret-file flow reviewed: precedence `DATA_SOURCE_NAME > {USER,PASS,URI}_FILE > {USER,PASS,URI}`; user/pass deliberately have **no flags** (readable via `/proc`); file errors log path only, never contents
- ✅ Secret-file permission check → improvement decision recorded (SRP-SA-005)
- ✅ Exhaustive log audit, all 54 sites (SRP-SA-006); `docs/secrets.md` cross-checked accurate (SRP-SG-002)

### SB — HTTP attack surface ✅
- ✅ Endpoint matrix verified live (table below)
- ✅ `--web.max-requests` default 40; env override registered (`main.go:153`)
- ✅ `/-/reload` method-gated; auth inheritance verified (SRP-SB-004); unwrapped-handler quantified → SRP-SB-008
- ✅ `/probe` SSRF-adjacent classification: accept-as-designed (same trust model as other multi-target exporters); hardening = `connect_timeout` guidance
- ✅ Telemetry-path collision guard (SRP-SB-005); filter validation (SRP-SB-006); malformed-target semantics (SRP-SB-007)

| Path | Methods | Auth (default) | Concurrency bound | Notes |
|---|---|---|---|---|
| `--web.telemetry-path` (`/metrics`) | GET | **None** | 40 (`--web.max-requests`) | accepts `collect[]`/`exclude[]` |
| `/probe` | GET | **None** | 40 (`MaxRequestsHandler`) | `target`, `auth_module`, `collect[]`, `exclude[]`; no request timeout (SRP-SB-001/SD-003) |
| `/-/reload` | POST only | **None** | **unbounded** (SRP-SB-008) | config re-read per request |
| `/debug/*` | GET | **None** | pprof's own | argv disclosure via `cmdline` (SRP-SB-002) |
| `/` | GET | **None** | bounded | toolkit landing page |

### SC — Query construction & injection ✅
- ✅ `statDatabaseQuery` constant composition (SRP-SC-001); full SQL-builder sweep across `collector/` + `exporter/` (all constant templates; numerics via `%d`; operator-flag IN-lists correctly escaped, SRP-SC-002)
- ✅ Custom `queries.yaml` blast radius: accept-as-designed (SRP-SC-003) — operator input (TB-2), exporter grants bound the risk; legacy package is deprecated per AGENTS.md
- ✅ Label-injection analysis closed (SRP-SC-005): exposition escaping handled by `client_golang`/`expfmt`; GUC-derived metric names sanitized; unit tests deferred to implementation phase per plan §5
- ✅ YAML robustness closed (SRP-SC-004): patched lib versions, operator-controlled input

### SD — Input validation, DoS & resource exhaustion ✅
- ✅ Concurrency bound verified (SRP-SD-001); dial-unboundedness root-caused (SRP-SD-003)
- ✅ `/probe` slot-exhaustion DoS proven live; `/metrics` isolation confirmed
- ✅ Timeout matrix closed: collection-timeout bounds queries/iteration in **both** paths (`context.WithTimeout` at `collector/collector.go:337-339`, `exporter/postgres_exporter.go:517`) — **except connection establishment** (SRP-SD-003); `connect_timeout` DSN param is the effective dial bound
- ✅ Auto-discover analysis closed (SRP-SD-004): bounded, ctx-aware, deprecated feature
- ✅ Retry/backoff: `Servers.GetServer` bounded (`retries = 1`), ctx-cancellable sleeps
- ✅ Cardinality analysis closed (SRP-SD-005 + evidence table)
- ✅ Config parse DoS: closed with SRP-SC-004 (patched libs, operator input)

### SE — Information exposure via metrics ✅
- ✅ Label inventory + sensitive-label classification (usernames/roles/addresses are documented, DB-operator-scoped behavior; accept-as-designed)
- ✅ `pg_setting` GUC analysis (SRP-SE-002); log-content review (SRP-SA-006 + SRP-SE-004 note); `include_query` docs check (SRP-SE-003)

### SF — Dependencies & supply chain ✅
- ✅ govulncheck local run (SRP-SF-001); dependency posture (`lib/pq` maintenance-mode noted as risk-register item)
- ✅ Actions pin audit (all SHA-pinned); workflow permissions minimal; fork behavior noted (SRP-SF-003)
- ✅ Helper scripts clean; `Makefile.common` left to upstream (AGENTS.md)

### SG — Deployment artifacts & defaults ✅
- ✅ Dockerfile (SRP-SG-002); rc script full pass (SRP-SG-001 + SRP-SG-004)
- ✅ README/docs example review (SRP-SG-003); default posture classified: `:9187` no-auth default is the documented exporter convention — change not recommended (compatibility surface), `--web.config.file` is the supported hardening path and is documented

### SH — Go implementation hygiene ✅
- ✅ vet/race/lint clean (SRP-SH-001); gosec incompatibility recorded
- ✅ Reload race safe (SRP-SH-002); leak audit clean (SRP-SH-005); ctx-awareness sweep (SRP-SH-004); panic surface minimal (SRP-SH-003); partial-metric buffering verified
- ✅ pprof import assessed → remediation candidate (SRP-SB-002)

---

## 5. Evidence inventory

| File | Contents |
|---|---|
| `security/evidence/govulncheck.txt` | Full govulncheck output incl. call traces (sanitized) |
| `security/evidence/govet.txt` | `go vet ./...` — clean |
| `security/evidence/gotest-race.txt` | `go test -race ./...` — all pass |
| `security/evidence/golangci-lint.txt` | `golangci-lint run ./...` — 0 issues |
| `security/evidence/gosec.txt` | gosec panic transcript (tool incompatibility) |
| `security/evidence/label-inventory.txt` | Extracted label sets per collector (raw; see cardinality table for the cleaned analysis) |
| `security/evidence/p3-live-transcript.txt` | P3 live-verification transcript (sanitized) |
| `security/evidence/cardinality-table.md` | Per-collector label cardinality analysis (SRP-SD-005) |

---

## 6. Next actions

**Review and remediation are both complete.** All 10 remediation items
(R1–R10) are implemented, tested, and live-verified
(`security/evidence/p5-remediation-verify.txt`); see the execution-status
table in [`SECURITY_REMEDIATION_PLAN.md`](SECURITY_REMEDIATION_PLAN.md).

Remaining (fork ops, not code):
1. Before opening upstream PRs: fill `issues:` in the `.chloggen` entries
   with the PR numbers, and split the three waves into separate upstream PRs
   (Wave 1 docs/config → Wave 2 hardening → Wave 3 dial fix), keeping the
   `pprof` default change flagged as breaking.
2. Optional: run the PG 13–18 integration matrix
   (`.github/workflows/integration.yml`) on the fork before opening PRs.
3. Re-run `govulncheck` locally after any dependency/toolchain change
   (CI skips forks).

---

## 7. Change log for this document

| Date | Change |
|---|---|
| 2025-12-23 | Initial tracker; P0 complete; P1 automated baseline + inventories; P2 progress on SA/SB/SC/SD/SG/SH; findings SRP-SF-001…003, SRP-SB-001/002, SRP-SE-001, SRP-SG-001 + 8 Verified-OK records |
| 2025-12-23 (P3 session) | P1 complete (SC sweep closed); P3 complete against disposable PG 17.6: SRP-SB-001 confirmed (135.2s dial hang, 40-slot exhaustion DoS proven), SRP-SB-002 confirmed+escalated (unauth pprof; `cmdline` argv disclosure), new Verified-OK records SRP-SA-004, SRP-SB-004/005/006/007, SRP-SC-002/003, SRP-SE-002, SRP-SH-002; transcript archived |
| 2025-12-23 (P2/P4 session) | **P2 and P4 complete — all areas closed.** Root cause of dial-unboundedness found and proven (SRP-SD-003: string-DSN `sql.Open` → stdlib `dsnConnector` drops ctx → lib/pq dials on `context.Background()`). New findings: SRP-SD-003, SRP-SA-005, SRP-SB-008, SRP-SG-003. New Verified-OK: SRP-SA-006, SRP-SC-004/005, SRP-SD-004/005, SRP-SE-003, SRP-SH-003/004/005, SRP-SG-004. Register finalized (9 actionable + accept-as-designed + 21+ Verified-OK), deduplicated. Cardinality table archived. |
| 2025-12-23 (P5 session) | **P5 complete — review fully executed (P0–P5).** [`SECURITY_REMEDIATION_PLAN.md`](SECURITY_REMEDIATION_PLAN.md) written: R1–R10 mapped 1:1 to findings (R1 dial bounding incl. `connect_timeout` docs + probe timeout + optional `sql.OpenDB(pq.NewConnector)`; R2 toolchain ≥ 1.27.5; R3 pprof flag-gate; R4–R10 hardening), no-action register, 3-wave sequencing, verification protocol. |
| 2025-12-23 (remediation session) | **All remediation waves executed and verified.** Wave 1 (`a3a8d6a`): toolchain go1.27.5 + integration image 1.27-base (govulncheck now clean), connect_timeout docs, rc-script `sslmode=prefer`, quickstart guidance. Wave 2 (`0901362`): `--web.enable-pprof` flag gate (breaking: `/debug` off by default), secret-file perms warning, `/-/reload` wrapped in MaxRequestsHandler, cell-value log redaction, label-injection regression test. Wave 3 (`36e30f2`): probe request timeout + ctx-aware dials via `pq.NewConnector` (black-holed probe now 5.00s vs 135.2s — SRP-SB-001/SD-003 resolved), parameterized stat_statements exclusions. Live verification transcript archived (`p5-remediation-verify.txt`): R3 404/200, R5 warning, R6 40×200+5×503, regressions green. All tests/-race/vet/lint clean. |
| 2025-12-23 (integration matrix) | PG 13.22–18.1 integration matrix run locally (`go test -race -tags integration ./...` against disposable postgres containers, matching `integration.yml`): all 5 packages pass on every version. Confirms the `pq.NewConnector` connection path and `$N`-parameterized stat_statements SQL work across the supported server range. |
