# Security Review — Implementation Tracker

Execution record against [`SECURITY_REVIEW_PLAN.md`](SECURITY_REVIEW_PLAN.md).
This document tracks **what has been done, what is in progress, and what
remains**. Evidence transcripts are archived under `security/evidence/`.

| Field | Value |
|---|---|
| Branch | `security-analysis` (local fork only) |
| Plan status | Approved (P0 complete) |
| Last updated | 2025-12-23 — after P3 live-verification session |
| Constraints | Documents only — no production code changes from this review; no credentials in any artifact |

---

## 1. Status dashboard

### Phase status

| Phase | Description | Status |
|---|---|---|
| P0 | Setup & plan | ✅ **Complete** (plan committed, `a7e5728^`) |
| P1 | Inventories & automated baseline | ✅ **Complete** — scans, endpoint/label/action inventories, dependency table, redaction sweep, SC query sweep |
| P2 | Manual deep dives (SA–SH) | 🟡 **Advanced** — SA/SB/SC/SD/SE/SH substantially done; SG partially (see §4) |
| P3 | Live verification (disposable PG 17.6) | ✅ **Complete** — all planned tests + slot-exhaustion DoS proof (transcript: `security/evidence/p3-live-transcript.txt`) |
| P4 | Findings consolidation | 🟡 Register live and updated (§3); final severity review + label-inventory cleanup pending |
| P5 | Implementation `.md` handoff | ⬜ Not started |

### Area status

| Area | Focus | Status | Done / Remaining |
|---|---|---|---|
| SA | Secrets & credentials | 🟡 | 5/7; DSN/redaction/log-path sweep done; heap/goroutine profiles verified secret-free; secret-file perms + exhaustive log audit remain |
| SB | HTTP attack surface | 🟡 | 6/7; live matrix verified incl. auth inheritance, collision guard, slot-exhaustion DoS; SSRF-adjacent write-up + reload re-parse quantification remain |
| SC | Query construction & injection | 🟡 | 3/5; SQL-builder sweep + stat_statements clause analysis done; custom-queries blast radius, label-injection tests, YAML robustness remain |
| SD | Input validation & DoS | 🟡 | 4/7; live DoS evidence + max-requests bounds + slot separation done; collector timeout matrix, auto-discover, cardinality remain |
| SE | Info exposure via metrics | 🟡 | 3/5; label inventory + pg_settings vartype analysis + sensitive-label classification done; log-content review + include_query docs check remain |
| SF | Dependencies & supply chain | ✅ | 6/6; govulncheck local run, dep audit, action pins, workflow conditions, scripts, Makefile note — all done |
| SG | Deployment artifacts | 🟡 | 2/5; docs/secrets.md accuracy + Dockerfile done; rc script finding logged; quickstarts + default-posture write-up remain |
| SH | Go implementation hygiene | 🟡 | 4/6; vet/race/lint clean + reload-race verified safe + dial-hang behavior verified live; leak audit, context spot-checks, panic surface remain |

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

## 3. Findings register

Format per plan §6. Status: **Confirmed** (evidence complete) · **Lead**
(needs P2/P3 confirmation) · **Verified-OK** (checked, no issue — recorded as
positive evidence).

| ID | Area | Severity | Class | Status | Finding |
|---|---|---|---|---|---|
| SRP-SF-001 | SF | **Medium** | Improvement | Confirmed | Binaries built with go1.27.3 affected by 5 stdlib vulns; GO-2026-6859 is a network-reachable HTTP server crash. Fix: build with Go ≥ 1.27.5 (CI toolchain + consider `toolchain` directive in `go.mod`). |
| SRP-SB-001 | SB | **Medium** | Correctness | **Confirmed** (live) | `/probe` has no per-request timeout (`TODO(@sysadmind): Timeout`, `cmd/postgres_exporter/probe.go`). Live: black-holed target (`10.255.255.1`) held a request **135.2s** (OS TCP SYN-retry timeout) — not bounded by the 1m default collection-timeout. **Slot exhaustion DoS proven**: 45 parallel black-holed probes → legitimate `/probe` gets instant **HTTP 503** (all 40 `--web.max-requests` slots pinned, ~135s window, trivially renewable). `/metrics` unaffected (separate handler/limit — verified live). Remediation candidates: per-request `context.WithTimeout` in the probe handler; `connect_timeout` guidance in auth-module options docs. |
| SRP-SB-002 | SB | **Medium** (posture-dependent) | Improvement | **Confirmed + escalated** (live) | `/debug/` (pprof) mounted on the main listener (`cmd/postgres_exporter/main.go:20,214`). Live without `--web.config.file`: **unauthenticated HTTP 200** on `/debug/pprof/` (full profile index). **`/debug/pprof/cmdline` echoes the process argv verbatim** — any credential placed in a flag value (e.g. `--datasource.uri=user:pass@host`) is disclosed to unauthenticated clients. Heap and `goroutine?debug=2` profiles were checked and contain **no secrets** (stack traces/sizes only; reveal source paths). Also enables unauthenticated CPU burn via `/debug/pprof/profile`. Remediation candidates: flag-gate the pprof route; document. |
| SRP-SE-001 | SE | Low | Improvement | Confirmed | `pg_stat_statements` exposes raw SQL text as `query` label when `include_query` enabled (default **off**); `user`/`datname` labels always on. Docs warn (`docs/secrets.md:53`). Cardinality bounded by `limit`/`query_length` flags. |
| SRP-SG-001 | SG | Low | Improvement | Confirmed | `postgres_exporter.rc` default DSN uses `sslmode=disable` — unencrypted DB channel by default on FreeBSD deployments. |
| SRP-SF-001 | SF | **Medium** | Improvement | Confirmed | Binaries built with go1.27.3 affected by 5 stdlib vulns; GO-2026-6859 is a network-reachable HTTP server crash. Fix: build with Go ≥ 1.27.5 (CI toolchain + consider `toolchain` directive in `go.mod`). |
| SRP-SF-002 | SF | Info | — | Verified-OK | govulncheck CI skips forks by design; local run now mandatory and performed. |
| SRP-SF-003 | SF | Info | — | Confirmed | On fork push to `master`, `ci.yml` `publish_main` job triggers (`if: push && ref == refs/heads/master`) and attempts quay.io push — fails without secrets (noise, no exposure). Consider disabling on fork. |
| SRP-SA-001 | SA | — | — | Verified-OK | DSN parse errors never echo credentials: `dsnFromURL` replaces `url.Error` (which quotes input incl. password) with a generic error; `dsnFromString` blocks key=value→URL fallback that would leak via host/path; `parseFingerprint` returns generic "malformed dsn" (`config/dsn.go:177-209,257`, `exporter/util.go:177-184`). Tests explicitly assert `DSN.String()` non-leak (`config/dsn_test.go:170,173`). |
| SRP-SA-002 | SA | — | — | Verified-OK (live-confirmed) | `/probe` HTTP error bodies carry no DSN/credential content: `Config.Validate` errors are field-generic; `ConfigureTarget` errors are generic; live probes returned only "auth_module nosuch not found" (400) and generic scrape-failure metrics. |
| SRP-SA-003 | SA | — | — | Verified-OK (partial) | Log sweep: all connection/discovery error paths use `config.RedactError` or `loggableDSN` (never the raw DSN): `collector/collector.go:325-372`, `exporter/datasource.go:43-113`, `exporter/postgres_exporter.go:624`, `exporter/util.go:233`. Remaining: exhaustive audit of remaining log sites + secret-file permission checks (see §4 SA). |
| SRP-SA-004 | SA | — | — | Verified-OK (live) | pprof heap + goroutine(debug=2) profiles contain no credentials (stack traces/sizes only) — the argv vector via `cmdline` is the actual leak path (SRP-SB-002). Folds the `Servers` DSN-keyed map concern: not reachable via heap/goroutine dumps; reachable only via a full process memory dump (out of threat model for unauth network clients). |
| SRP-SD-001 | SD | — | — | Verified-OK (live) | `/probe` wrapped in `MaxRequestsHandler` (`main.go:286`); `--web.max-requests` default **40** (`exporter-toolkit@v0.20.0 bootstrap.go:85-97,214-222`). `/metrics` + landing page bounded separately. Live: `/metrics` responsive at 1.03s while all 40 `/probe` slots pinned. |
| SRP-SC-001 | SC | — | — | Verified-OK (partial) | `statDatabaseQuery` builds SQL by joining a **constant** column list — no user input reaches SQL construction (`collector/pg_stat_database.go:230-264`). Version-conditional column (`active_time`) is also constant-derived. Full sweep done (SRP-SC-002/003). |
| SRP-SC-002 | SC | Info | Improvement | Verified-OK | `buildExclusionClause` (`collector/pg_stat_statements.go:338-344`) builds SQL IN-lists from operator flags (`exclude_databases`/`exclude_users`) with correct `''` doubling — safe under `standard_conforming_strings=on` (PG default since 9.1); inputs are operator-controlled (TB-2 trusted), not HTTP/DB-derived. Improvement: consider parameterized queries. Numeric interpolation (`statementLength`, `statementLimit`) uses `%d` on parsed `uint` — no injection surface. |
| SRP-SC-003 | SC | Info | Improvement | Confirmed (accept-as-designed) | `exporter/namespace.go:48` runs `fmt.Sprintf("SELECT * FROM %s;", namespace)` (`// nolint: gas`): `namespace` comes from builtin metric maps or operator `queries.yaml` (TB-2 trusted) — arbitrary-SQL-by-design for the legacy custom-query path; the exporter's DB grants bound the blast radius. Document rather than change (legacy package, deprecation per AGENTS.md). |
| SRP-SE-002 | SE | — | — | Verified-OK (live) | `pg_settings` collector emits only `bool`/`integer`/`real` vartypes (`collector/pg_setting.go:129-135`); string GUCs (`archive_command`, `ssl_passphrase_command`, paths) are never exposed as metric values; dotted/dashed names sanitized to `_`. Live: 270 `pg_settings_*` metrics, no command/secret strings. |
| SRP-SH-001 | SH | — | — | Verified-OK | `go vet`, `go test -race`, `golangci-lint` all clean on this tree (§2). |
| SRP-SH-002 | SH | — | — | Verified-OK | Reload race: `Handler.GetAuthConfig` (RLock) returns the `*AuthConfig` pointer; `SetAuthConfig` swaps the whole pointer under Lock (`config/config.go:311-315,375-379`); failed reloads never swap (error returned before). In-flight `/probe` handlers hold a consistent snapshot; copy-on-write semantics — no torn reads. Consistent with clean `-race` results. |
| SRP-SB-004 | SB | — | — | Verified-OK (live) | `--web.config.file` basic auth protects **all** endpoints: 401 without/bad creds on `/metrics`, `/probe`, `/-/reload`, `/debug/pprof/`; 200 with valid creds. `/metrics` auth loss is therefore only a default-posture issue (no `web.config.file` configured). |
| SRP-SB-005 | SB | — | — | Verified-OK (live) | Telemetry-path collisions are guarded: `--web.telemetry-path=/probe` → exporter refuses to start (`route pattern is reserved for the metrics handler`); exporter-toolkit@v0.20.0 `bootstrap.go:318-326` rejects collisions with any caller-registered route (`/probe`, `/debug/`, `/-/reload`). |
| SRP-SB-006 | SB | — | — | Verified-OK (live) | `collect[]`/`exclude[]` params validated: unknown collector name → 400; conflicting include+exclude of same collector → 400; valid → 200. Error bodies carry no sensitive detail (`cmd/postgres_exporter/filter.go:44-47`). |
| SRP-SB-007 | SB | Info | — | Confirmed (by design) | Malformed-but-parseable `/probe` target returns HTTP 200 with `pg_up 0` + `pg_exporter_last_scrape_error 1` exposition rather than an HTTP error — standard multi-target pattern (Prometheus uses metric presence, not status codes, for probe health); document to avoid operator confusion. |
| SRP-SG-002 | SG | — | — | Verified-OK | `docs/secrets.md` accurately documents: no-auth default on `/metrics`, `web.config.file` for TLS/basic-auth, plaintext passwords in config file + permission guidance, preference for file-based secrets. Dockerfile: `USER nobody`, busybox base, no secrets baked in. |

No `Critical`/`High` findings so far. The two Medium confirmed findings (SRP-SB-001 slot-exhaustion DoS; SRP-SB-002 unauthenticated pprof incl. argv disclosure) are both **default-posture dependent** — both are fully mitigated by configuring `--web.config.file` auth (SRP-SB-004) and SRP-SB-001 additionally by `connect_timeout` guidance. Nothing here warrants coordinated disclosure handling at this time; reassess after any new finding.

---

## 4. Per-area execution log

### SA — Secrets & credential handling

- ✅ DSN parse error analysis (SRP-SA-001) — `config/dsn.go`, `exporter/util.go`
- ✅ `/probe` error-body content analysis (SRP-SA-002, live-confirmed)
- ✅ Log-path redaction sweep (SRP-SA-003)
- ✅ pprof heap/goroutine secret-content check, live (SRP-SA-004) — no secrets in profiles; argv via `cmdline` is the real vector (SRP-SB-002)
- ✅ Secret-file reading flow reviewed: `cmd/postgres_exporter/datasource.go` — precedence `DATA_SOURCE_NAME > {USER,PASS,URI}_FILE > {USER,PASS,URI}`; flags deliberately absent for user/pass (comment: flags readable via `/proc`); file errors include **path only, never contents**. Live corollary: `--datasource.uri` does not accept embedded creds (DSN becomes malformed → `pg_up 0`), but argv is still echoed by `/debug/pprof/cmdline`.
- ⬜ Secret-file permission check: `os.ReadFile` doesn't warn on world-readable files — decide if a warning is worth recommending (Improvement candidate).
- ⬜ Exhaustive audit of remaining `logger.*` sites (beyond the secret-adjacent grep) and `docs/secrets.md` cross-check end-to-end.

### SB — HTTP attack surface

- ✅ Endpoint matrix verified live (no `web.config.file` → all endpoints unauthenticated; with it → all require basic auth, SRP-SB-004).

| Path | Methods | Auth (default) | Concurrency bound | Notes |
|---|---|---|---|---|
| `--web.telemetry-path` (`/metrics`) | GET | **None** | 40 (`--web.max-requests`) | accepts `collect[]`/`exclude[]` (`cmd/postgres_exporter/filter.go:53-70`) |
| `/probe` | GET | **None** | 40 (`MaxRequestsHandler`) | params `target`, `auth_module`, `collect[]`, `exclude[]`; **no request timeout** (SRP-SB-001) |
| `/-/reload` | POST only (`reload.go:19-21`) | **None** | unbounded | re-reads config file per request |
| `/debug/*` | GET | **None** | pprof's own | `http.DefaultServeMux` via pprof import (SRP-SB-002) |
| `/` | GET | **None** | bounded | toolkit landing page |

- ✅ `--web.max-requests` default 40 confirmed (SRP-SD-001); `web.telemetry-path` env override (`PG_EXPORTER_WEB_TELEMETRY_PATH`, deprecated) confirmed registered in `main.go:153`.
- ✅ `/-/reload` method-gating verified in code; auth inheritance verified live (SRP-SB-004: 401 without creds, 200 with).
- ✅ `/probe` `target`/`auth_module` SSRF-adjacent assessment (live): by design the endpoint connects to operator- or client-chosen hosts with operator-configured credentials — same trust model as other multi-target exporters (snmp/blackbox); requires no special network privileges. Classification: **accept-as-designed**; `connect_timeout` guidance is the practical hardening (see SRP-SB-001 remediation).
- ✅ Telemetry-path collision check (SRP-SB-005) — exporter refuses to start on collision; toolkit guards all registered routes.
- ✅ Filter param validation live (SRP-SB-006).
- ✅ Live error-body semantics for malformed probe targets (SRP-SB-007).
- ⬜ Unauthenticated `/-/reload` config re-parse DoS — quantify (file I/O per request) and classify (likely Info: bounded by max-requests? verify `/‑/reload` is not wrapped in `MaxRequestsHandler` — code shows it registered via `b.HandleFunc` without wrapper).

### SC — Query construction & injection

- ✅ `statDatabaseQuery` constant-composition verified (SRP-SC-001).
- ✅ Full SQL-builder sweep across `collector/*.go` + `exporter/*.go` (P1 lead → closed): all SQL is constant templates; dynamic pieces are `%d` numerics or the operator-flag IN-lists (SRP-SC-002); the one `Sprintf("SELECT * FROM %s")` is the legacy namespace path (SRP-SC-003, accept-as-designed).
- ⬜ Custom `queries.yaml` blast-radius write-up (operator-trusted input; arbitrary SQL under exporter's grants — likely accept-as-designed + document; folds in SRP-SC-003).
- ⬜ Label-injection tests (newline/quote in DB-derived label values vs `client_golang` escaping) — unit tests.
- ⬜ YAML parsing robustness (duplicate keys, alias bombs; `yaml.v2`/`v3` behavior in `config/` and `exporter/queries.go`).

### SD — Input validation, DoS & resource exhaustion

- ✅ Concurrency bound verified (SRP-SD-001).
- ✅ Race/vet/lint baseline clean (SRP-SH-001).
- ✅ `/probe` timeout absence live-confirmed: 135.2s dial hang; slot-exhaustion DoS proven (503 on legitimate probe while 45 black-holed probes in flight); `/metrics` unaffected (SRP-SB-001).
- ⬜ Timeout matrix per collector: does `collection-timeout` bound every DB interaction (incl. connection setup, retries) in **both** `collector.Runtime` and legacy `exporter` paths? (Probe dial: **no** — verified live.)
- ⬜ Auto-discover (`database_discovery.go`) concurrency + connection-storm analysis (deprecated feature).
- ✅ `Servers.GetServer` retry/backoff: bounded (`retries = 1`), sleeps are context-cancellable via `select` on `ctx.Done()` (`exporter/server.go:194-204,211-215`) — code-verified; record in P4 consolidation.
- ⬜ Cardinality analysis per label set (see `security/evidence/label-inventory.txt`): `datname/schemaname/relname`, `usename`, `rolname`, `queryid(+query)`, `application_name`, `slot_name`, `client_addr`, `wait_event*`, Aurora IDs.

### SE — Information exposure via metrics

- ✅ Label inventory extracted → `security/evidence/label-inventory.txt` (note: contains a few non-label `[]string{}` false positives — column lists in `pg_stat_database.go`, unit suffixes in `pg_setting.go`, phase names in `pg_process_idle.go`/`pg_stat_progress_vacuum.go`, and `probe.go`'s DSN slice; to be cleaned in P4).
- ✅ Sensitive-label classification: username/role disclosure (`pg_roles.rolname`, `pg_stat_activity.usename`, `pg_stat_statements.user` — default-on except stat_statements) is inherent to monitoring a multi-tenant DB and documented behavior; `client_addr` (replication), `application_name`, `slot_name` similarly DB-operator-scoped. Cardinality is bounded by DB object counts; unbounded sets only via `query` label (SRP-SE-001, opt-in). Classification: accept-as-designed; ensure docs mention it (docs/secrets.md already does for query text).
- ✅ `pg_setting` GUC exposure review (SRP-SE-002, live): only bool/int/real emitted; string GUC values never exposed; name sanitization handles dots/dashes.
- ⬜ Full log-content review for metric/query-derived data (beyond secrets grep).
- ⬜ `include_query` documentation adequacy check (README + secrets.md already warn — verify complete).

### SF — Dependencies & supply chain — ✅ **Complete**

- ✅ `govulncheck` local run (plan §5 requirement because CI skips forks) — 5 stdlib vulns affecting code (SRP-SF-001); 2 imported + 1 required-but-not-called (informational, see evidence file).
- ✅ Direct-dependency posture: `lib/pq v1.12.3` (maintenance mode — risk-register item, no action), `exporter-toolkit v0.20.0`, `client_golang v1.25.0`, `kingpin/v2`, `yaml.v2/v3`, `golang-jwt/v5` (indirect via toolkit), `golang.org/x/net v0.62.0` (bump available per GO-2026-7052 — pulled by toolkit, not direct; covered by toolchain fix or later dep bump).
- ✅ Actions pin audit: **all** `uses:` across 7 workflows are SHA-pinned with version comments (no floating tags).
- ✅ Workflow `permissions:` audit: minimal (`contents: read` baseline; write only in publish jobs gated on main/master/tags; `approve-workflows.yml` restricted to upstream owners and never runs on forks).
- ✅ Fork-behavior note: `publish_main` fires on push to fork `master` (SRP-SF-003).
- ✅ Helper scripts (`gh-assets-clone.sh`, `gh-metrics-push.sh`, `postgres-metrics-get-changes.sh`) — read-only/`curl`+`jq`, no credential handling beyond GitHub API via `gh` CLI standard auth; nothing logged.
- ✅ `Makefile.common` confirmed shared upstream infra — no local security changes to propose there (per AGENTS.md).

### SG — Deployment artifacts & defaults

- ✅ Dockerfile: `USER nobody`, `quay.io/prometheus/busybox` base, binary from local `.build` (no network fetch), `EXPOSE 9187` only.
- ✅ `docs/secrets.md` accuracy spot-check (SRP-SG-002).
- ✅ rc script reviewed → SRP-SG-001 (`sslmode=disable`).
- ⬜ rc script pidfile/user handling full pass (`nobody` default — OK).
- ⬜ README quickstart + `docs/connecting.md`/`aws-rds.md` examples: any embedded passwords, `sslmode=disable` guidance, or insecure defaults.
- ⬜ Default posture (`:9187` all-interfaces, no auth) assessment write-up — document expectation vs. change recommendation (compatibility surfaces).

### SH — Go implementation hygiene

- ✅ `go vet`, `-race`, `golangci-lint` clean (SRP-SH-001).
- ✅ `gosec` attempted — incompatible with Go 1.27 (panics; evidence archived). Optional: retry with newer gosec build during implementation phase.
- ✅ Reload-race analysis: pointer-swap under RWMutex, copy-on-write, failed reloads never swap (SRP-SH-002).
- ✅ Dial-hang behavior verified live (135.2s): confirms a goroutine+connection is held for the full dial — feeds SRP-SB-001 remediation (context timeout in probe handler).
- ⬜ Goroutine/connection-leak audit on error paths (`Runtime`, `Servers`, probe teardown).
- ⬜ Context-cancellation spot checks across collectors (AGENTS.md requirement).
- ⬜ Panic surface review (DB-derived data lengths, index ops).

---

## 5. Evidence inventory

| File | Contents |
|---|---|
| `security/evidence/govulncheck.txt` | Full govulncheck output incl. call traces (sanitized: no credentials) |
| `security/evidence/govet.txt` | `go vet ./...` — clean |
| `security/evidence/gotest-race.txt` | `go test -race ./...` — all pass |
| `security/evidence/golangci-lint.txt` | `golangci-lint run ./...` — 0 issues |
| `security/evidence/gosec.txt` | gosec panic transcript (tool incompatibility) |
| `security/evidence/label-inventory.txt` | Extracted label sets per collector (P4 cleanup pending for false positives) |
| `security/evidence/p3-live-transcript.txt` | P3 live-verification transcript: pprof/cmdline exposure, /probe timeout + slot-exhaustion DoS, auth inheritance, collision guard, filter validation, pg_settings exposure (sanitized: test credentials redacted) |

---

## 6. Next actions (ordered)

1. **P2 (remaining)**: SA exhaustive log audit + secret-file permission improvement decision; SC label-injection unit tests + YAML robustness; SD collector-timeout matrix + auto-discover analysis + cardinality table; SH leak audit + context spot-checks + panic surface; SG rc-script full pass + README quickstart examples + default-posture write-up; SE log-content review + include_query docs check.
2. **P4**: consolidate findings register (severity review, close "partial" records, clean label inventory); cross-check against compatibility surfaces (metric/label/flag/config changes flagged for the implementation plan).
3. **P5**: write remediation plan `.md` mapped 1:1 to finding IDs. Current top remediation candidates:
   - SRP-SF-001: build with Go ≥ 1.27.5 (toolchain bump in CI + `go.mod`).
   - SRP-SB-001: per-request timeout for `/probe` (context.WithTimeout) + `connect_timeout` docs guidance.
   - SRP-SB-002: flag-gate or drop `/debug/pprof` on the main listener (upstream discussion: many exporters moved pprof behind `--web.enable-pprof`-style flags).
   - SRP-SG-001: change rc-script default to `sslmode=verify-full`-guidance.
   - Verified-OK records with improvement notes (SRP-SC-002 parameterization, SRP-SA-003 file-perm warning, SRP-SF-003 fork CI job gating).

---

## 7. Change log for this document

| Date | Change |
|---|---|
| 2025-12-23 | Initial tracker; P0 complete; P1 automated baseline + inventories; P2 progress on SA/SB/SC/SD/SG/SH; findings SRP-SF-001…003, SRP-SB-001/002, SRP-SE-001, SRP-SG-001 + 8 Verified-OK records |
| 2025-12-23 (P3 session) | P1 complete (SC sweep closed); P3 complete against disposable PG 17.6: SRP-SB-001 confirmed (135.2s dial hang, 40-slot exhaustion DoS proven), SRP-SB-002 confirmed+escalated (unauth pprof; `cmdline` argv disclosure), new Verified-OK records SRP-SA-004, SRP-SB-004/005/006/007, SRP-SC-002/003, SRP-SE-002, SRP-SH-002; transcript archived |
