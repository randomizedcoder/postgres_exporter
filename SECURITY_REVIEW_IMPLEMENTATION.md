# Security Review — Implementation Tracker

Execution record against [`SECURITY_REVIEW_PLAN.md`](SECURITY_REVIEW_PLAN.md).
This document tracks **what has been done, what is in progress, and what
remains**. Evidence transcripts are archived under `security/evidence/`.

| Field | Value |
|---|---|
| Branch | `security-analysis` (local fork only) |
| Plan status | Approved (P0 complete) |
| Last updated | 2025-12-23 |
| Constraints | Documents only — no production code changes from this review; no credentials in any artifact |

---

## 1. Status dashboard

### Phase status

| Phase | Description | Status |
|---|---|---|
| P0 | Setup & plan | ✅ **Complete** (plan committed, `a7e5728^`) |
| P1 | Inventories & automated baseline | 🟡 **In progress** — automated scans done; endpoint + label + action inventories done; dependency table done; redaction sweep done; full SC query sweep pending |
| P2 | Manual deep dives (SA–SH) | 🟡 **Started** — SA/SB/SC/SD substantially advanced (see §4); SE/SG/SH partially advanced |
| P3 | Live verification (disposable PG) | ⬜ Not started |
| P4 | Findings consolidation | ⬜ Not started (register started in §3) |
| P5 | Implementation `.md` handoff | ⬜ Not started |

### Area status

| Area | Focus | Status | Done / Remaining |
|---|---|---|---|
| SA | Secrets & credentials | 🟡 | 4/7 checklist items; DSN/redaction/log-path sweep done; secret-file perms + exhaustive log audit remain |
| SB | HTTP attack surface | 🟡 | 4/7; endpoint matrix from code done; live (P3) verification of auth/timeout/refresh remains |
| SC | Query construction & injection | 🟡 | 1/5; `statDatabaseQuery` verified; full SQL-builder sweep, custom-queries blast radius, label injection tests remain |
| SD | Input validation & DoS | 🟡 | 2/7; max-requests bound + race baseline done; timeout matrix, cardinality, auto-discover, retry-backoff remain |
| SE | Info exposure via metrics | ⬜ | 0/5; label inventory collected, analysis pending |
| SF | Dependencies & supply chain | ✅ | 6/6; govulncheck local run, dep audit, action pins, workflow conditions, scripts, Makefile note — all done |
| SG | Deployment artifacts | 🟡 | 2/5; docs/secrets.md accuracy + Dockerfile done; rc script finding logged; quickstarts remain |
| SH | Go implementation hygiene | 🟡 | 2/6; vet/race/lint clean; reload race analysis, leak audit, context spot-checks remain |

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
| SRP-SB-001 | SB | **Medium** | Correctness | Lead | `/probe` has no per-request timeout (`TODO(@sysadmind): Timeout`, `cmd/postgres_exporter/probe.go`). Slow/black-holed targets hold worker slots; mitigated by `--web.max-requests` (default 40) and collection-timeout (verify honor in P3). |
| SRP-SB-002 | SB | **Medium** (posture-dependent) | Lead | Lead | `/debug/` (pprof) mounted on the main listener (`cmd/postgres_exporter/main.go:20,214` → `http.DefaultServeMux`). Without `--web.config.file`, unauthenticated clients can pull heap profiles (may contain DSNs/passwords in memory) and CPU profiles (DoS). P3: confirm reachability. |
| SRP-SE-001 | SE | Low | Improvement | Confirmed | `pg_stat_statements` exposes raw SQL text as `query` label when `include_query` enabled (default **off**); `user`/`datname` labels always on. Docs warn (`docs/secrets.md:53`). Cardinality bounded by `limit`/`query_length` flags. |
| SRP-SG-001 | SG | Low | Improvement | Confirmed | `postgres_exporter.rc` default DSN uses `sslmode=disable` — unencrypted DB channel by default on FreeBSD deployments. |
| SRP-SF-002 | SF | Info | — | Verified-OK | govulncheck CI skips forks by design; local run now mandatory and performed. |
| SRP-SF-003 | SF | Info | — | Confirmed | On fork push to `master`, `ci.yml` `publish_main` job triggers (`if: push && ref == refs/heads/master`) and attempts quay.io push — fails without secrets (noise, no exposure). Consider disabling on fork. |
| SRP-SA-001 | SA | — | — | Verified-OK | DSN parse errors never echo credentials: `dsnFromURL` replaces `url.Error` (which quotes input incl. password) with a generic error; `dsnFromString` blocks key=value→URL fallback that would leak via host/path; `parseFingerprint` returns generic "malformed dsn" (`config/dsn.go:177-209,257`, `exporter/util.go:177-184`). Tests explicitly assert `DSN.String()` non-leak (`config/dsn_test.go:170,173`). |
| SRP-SA-002 | SA | — | — | Verified-OK (partial) | `/probe` HTTP error bodies carry no DSN/credential content: `Config.Validate` errors are field-generic; `ConfigureTarget` errors are generic ("could not parse DSN as a URL" / "could not understand DSN"); `NewRuntime` construction-time errors don't embed DSNs (`config/config.go`, `collector/runtime.go:57-77`). |
| SRP-SA-003 | SA | — | — | Verified-OK (partial) | Log sweep: all connection/discovery error paths use `config.RedactError` or `loggableDSN` (never the raw DSN): `collector/collector.go:325-372`, `exporter/datasource.go:43-113`, `exporter/postgres_exporter.go:624`, `exporter/util.go:233`. Remaining: exhaustive audit of remaining log sites + secret-file permission checks (see §4 SA). |
| SRP-SD-001 | SD | — | — | Verified-OK | `/probe` wrapped in `MaxRequestsHandler` (`main.go:286`); toolkit bounds concurrent requests with 503s, `--web.max-requests` default **40** (`exporter-toolkit@v0.20.0 bootstrap.go:85-97,214-222`). Metrics handler + landing page are bounded by the same mechanism per toolkit bootstrap. |
| SRP-SC-001 | SC | — | — | Verified-OK (partial) | `statDatabaseQuery` builds SQL by joining a **constant** column list — no user input reaches SQL construction (`collector/pg_stat_database.go:230-264`). Version-conditional column (`active_time`) is also constant-derived. Full sweep of all collectors pending. |
| SRP-SH-001 | SH | — | — | Verified-OK | `go vet`, `go test -race`, `golangci-lint` all clean on this tree (§2). |
| SRP-SG-002 | SG | — | — | Verified-OK | `docs/secrets.md` accurately documents: no-auth default on `/metrics`, `web.config.file` for TLS/basic-auth, plaintext passwords in config file + permission guidance, preference for file-based secrets. Dockerfile: `USER nobody`, busybox base, no secrets baked in. |

No `Critical`/`High` findings so far. Nothing here warrants coordinated
disclosure handling at this time; reassess after P3.

---

## 4. Per-area execution log

### SA — Secrets & credential handling

- ✅ DSN parse error analysis (SRP-SA-001) — `config/dsn.go`, `exporter/util.go`
- ✅ `/probe` error-body content analysis (SRP-SA-002)
- ✅ Log-path redaction sweep (SRP-SA-003)
- ✅ Secret-file reading flow reviewed: `cmd/postgres_exporter/datasource.go` — precedence `DATA_SOURCE_NAME > {USER,PASS,URI}_FILE > {USER,PASS,URI}`; flags deliberately absent for user/pass (comment: flags readable via `/proc`); file errors include **path only, never contents**.
- ⬜ Secret-file permission check: `os.ReadFile` doesn't warn on world-readable files — decide if a warning is worth recommending (Improvement candidate).
- ⬜ Exhaustive audit of remaining `logger.*` sites (beyond the secret-adjacent grep) and `docs/secrets.md` cross-check end-to-end.
- ⬜ `Servers` map (DSN-keyed, `exporter/server.go:172-180`) retention/leak analysis — note: with pprof heap exposure (SRP-SB-002) the raw DSNs in map keys are dumpable; fold into P3 heap-profile test.

### SB — HTTP attack surface

- ✅ Endpoint matrix (from code; P3 confirms live behavior):

| Path | Methods | Auth (default) | Concurrency bound | Notes |
|---|---|---|---|---|
| `--web.telemetry-path` (`/metrics`) | GET | **None** | 40 (`--web.max-requests`) | accepts `collect[]`/`exclude[]` (`cmd/postgres_exporter/filter.go:53-70`) |
| `/probe` | GET | **None** | 40 (`MaxRequestsHandler`) | params `target`, `auth_module`, `collect[]`, `exclude[]`; **no request timeout** (SRP-SB-001) |
| `/-/reload` | POST only (`reload.go:19-21`) | **None** | unbounded | re-reads config file per request |
| `/debug/*` | GET | **None** | pprof's own | `http.DefaultServeMux` via pprof import (SRP-SB-002) |
| `/` | GET | **None** | bounded | toolkit landing page |

- ✅ `--web.max-requests` default 40 confirmed (SRP-SD-001); `web.telemetry-path` env override (`PG_EXPORTER_WEB_TELEMETRY_PATH`, deprecated) confirmed registered in `main.go:153`.
- ✅ `/-/reload` method-gating verified in code; auth inheritance (toolkit wraps all handlers when `web.config.file` set) — ⬜ confirm in P3.
- ⬜ `/probe` `target`/`auth_module` SSRF-adjacent assessment write-up (design is intentional multi-target scrape; classify risk posture + docs).
- ⬜ Telemetry-path collision check (`--web.telemetry-path=/probe` etc.) — P3.
- ⬜ Unauthenticated `/-/reload` config re-parse DoS — quantify (file I/O per request) and classify.

### SC — Query construction & injection

- ✅ `statDatabaseQuery` constant-composition verified (SRP-SC-001).
- ⬜ Sweep all `QueryContext`/`Sprintf`-built SQL across `collector/*.go` (grep inventory + spot reads).
- ⬜ Custom `queries.yaml` blast-radius write-up (operator-trusted input; arbitrary SQL under exporter's grants — likely accept-as-designed + document).
- ⬜ Label-injection tests (newline/quote in DB-derived label values vs `client_golang` escaping) — unit tests.
- ⬜ YAML parsing robustness (duplicate keys, alias bombs; `yaml.v2`/`v3` behavior in `config/` and `exporter/queries.go`).

### SD — Input validation, DoS & resource exhaustion

- ✅ Concurrency bound verified (SRP-SD-001).
- ✅ Race/vet/lint baseline clean (SRP-SH-001).
- ⬜ Timeout matrix per collector: does `collection-timeout` bound every DB interaction (incl. connection setup, retries) in **both** `collector.Runtime` and legacy `exporter` paths?
- ⬜ `/probe` per-request timeout absence (SRP-SB-001) — live black-hole target test in P3.
- ⬜ Auto-discover (`database_discovery.go`) concurrency + connection-storm analysis (deprecated feature).
- ⬜ `Servers.GetServer` retry/backoff boundedness (`exporter/server.go:180-215`): `errCount > retries` with `retries = 1` — verify sleep is context-cancellable (code shows `select` on `ctx.Done()` — appears honored; confirm and record).
- ⬜ Cardinality analysis per label set (see `security/evidence/label-inventory.txt`): `datname/schemaname/relname`, `usename`, `rolname`, `queryid(+query)`, `application_name`, `slot_name`, `client_addr`, `wait_event*`, Aurora IDs.

### SE — Information exposure via metrics

- ✅ Label inventory extracted → `security/evidence/label-inventory.txt` (note: contains a few non-label `[]string{}` false positives — column lists in `pg_stat_database.go`, unit suffixes in `pg_setting.go`, phase names in `pg_process_idle.go`/`pg_stat_progress_vacuum.go`, and `probe.go`'s DSN slice; to be cleaned in P4).
- ⬜ Sensitive-label analysis (usernames via `pg_roles`/`pg_stat_activity`/`pg_stat_statements`; `client_addr` in replication; `version` strings).
- ⬜ `pg_setting` GUC value exposure review (identify any sensitive GUCs surfaced).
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
- ⬜ Reload-race analysis: `ReloadAuthConfig` swap vs. in-flight `/probe` reading `GetAuthConfig()` (verify atomic pointer swap semantics in `config/handler`).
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

---

## 6. Next actions (ordered)

1. **P3 (live)**: disposable Postgres + local exporter binary —
   a. `/debug/pprof` reachability without `web.config.file`; heap-profile DSN
      content (closes SRP-SB-002, feeds SRP-SA-004 analysis).
   b. `/probe` against black-holed target — confirm timeout behavior (closes
      SRP-SB-001 classification).
   c. `/-/reload` under `web.config.file` basic auth (auth inheritance).
   d. Telemetry-path collision behavior.
2. **P2**: SC full SQL-builder sweep + label-injection unit tests (P4 tests
   follow in implementation phase if findings emerge).
3. **P2**: SE sensitive-label + `pg_setting` GUC analysis.
4. **P2**: SH reload-race + leak audit.
5. **P4**: consolidate findings register; clean label inventory; severity
   review; re-run govulncheck after any toolchain bump.
6. **P5**: write remediation plan `.md` mapped 1:1 to finding IDs
   (SRP-SF-001 toolchain bump is the current top remediation candidate).

---

## 7. Change log for this document

| Date | Change |
|---|---|
| 2025-12-23 | Initial tracker; P0 complete; P1 automated baseline + inventories; P2 progress on SA/SB/SC/SD/SG/SH; findings SRP-SF-001…003, SRP-SB-001/002, SRP-SE-001, SRP-SG-001 + 8 Verified-OK records |
