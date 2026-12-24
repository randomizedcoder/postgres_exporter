# Security Review Plan — postgres_exporter (fork)

| Field | Value |
|---|---|
| Repository | `randomizedcoder/postgres_exporter` (fork of `prometheus-community/postgres_exporter`) |
| Base version | `0.21.1` (`VERSION`), Go 1.26 module |
| Review branch | `security-analysis` (local fork only — **no upstream pushes**) |
| Status | **PLAN ONLY** — implementation work is tracked separately in a follow-up `.md` (step 2) |
| Upstream security policy | `SECURITY.md` (defers to Prometheus policy for vulnerability reporting) |

---

## 1. Objectives

Produce a comprehensive, evidence-backed security review of this codebase and its
artifacts, culminating in:

1. A **findings register** — every finding classified by severity, with concrete
   code/test/doc evidence, and a recommendation (fix, harden, accept, document).
2. A **verified attack-surface inventory** — every network endpoint, file input,
   environment input, database interaction, and build/deployment path.
3. A **prioritized remediation plan** — the follow-up implementation `.md`
   (step 2), each item traceable to a finding in this plan.

### Non-goals

- **No code changes in this phase.** The review plan and findings documents only.
- No pushing to `prometheus-community/postgres_exporter`. All branches stay on
  the fork.
- No penetration testing of third-party infrastructure; Postgres instances used
  for verification are local/disposable.
- No full cryptographic audit of the TLS stack (delegated to `exporter-toolkit`
  and `lib/pq` upstream, but their *configuration and usage* by this repo is in
  scope).

### Ground rules (from `AGENTS.md` and `SECURITY.md`)

- Never log credentials, unredacted DSNs, auth tokens, or secret-file contents —
  during review *and* in any resulting tooling.
- Metric names, types, labels, help text, collector flags, and config keys are
  **public compatibility surfaces**; any recommended change must justify the
  breakage and consider migration.
- Separate correctness problems from optional improvements in findings.
- Claims about Postgres behavior are verified against official Postgres
  documentation; Prometheus semantics against Prometheus docs.
- `.github/workflows/integration.yml` is the source of truth for CI-exercised
  Postgres versions.

---

## 2. System context

### 2.1 Components

| Component | Path | Role | Notes |
|---|---|---|---|
| CLI entrypoint | `cmd/postgres_exporter/` | Flags, HTTP wiring, bootstrap, `/probe`, reload | `main.go` uses `prometheus/exporter-toolkit` bootstrap |
| Collectors (native path) | `collector/` | `collector.Runtime` + per-view collectors | ~30 collectors incl. Aurora variants |
| Legacy exporter | `exporter/` | `exporter.Server`, custom queries (`queries.go`), `server.go` | Deprecated; still active for `extend.query-path` |
| Config | `config/` | Config file, DSN parsing (`dsn.go`), redaction (`redact.go`), auth modules, reload handler | |
| Metric util | `internal/metricutil/` | Counter wrapping | |
| Mixin | `postgres_mixin/` | Alerts/dashboards (jsonnet) | Generated artifacts; low code risk |
| Deployment | `Dockerfile`, `postgres_exporter.rc`, `docs/` | Container, FreeBSD rc, docs | |
| CI | `.github/workflows/`, `.promu.yml`, `Makefile.common`, `.golangci.yml` | Build/test/lint/vulncheck | `govulncheck.yml` **skips forks** (`if: github.repository_owner == 'prometheus'...`) |

### 2.2 Runtime data flows

1. **Single-target `/metrics`**: flags/env/config-file → DSN(s) → `collector.Runtime`
   (which may also route through legacy `exporter.Server` for custom queries) →
   Postgres → Prometheus exposition.
2. **Multi-target `/probe`**: HTTP query params (`target`, `auth_module`,
   `collect[]`, `exclude[]`) → `AuthModule.ConfigureTarget` → per-request DSN →
   fresh `collector.Runtime` → Postgres → exposition.
3. **Config reload**: `SIGHUP` or `POST /-/reload` → `config.Handler.ReloadAuthConfig`
   re-reads the config file and swaps auth modules.
4. **Database discovery** (deprecated): connect to one DB, enumerate databases,
   open connections to each.

### 2.3 Assets to protect

- **A1** Database credentials: `datasource.uri`, `datasource.uri-file`,
  `datasource.user-file`, `datasource.pass-file`, `DATA_SOURCE_NAME` env (deprecated),
  auth-module credentials in the config file.
- **A2** The exporter's Postgres login: grants (see `docs/database-permissions.md`),
  connection limits, ability to run custom queries.
- **A3** Metric content: may embed usernames, role names, database names, and —
  with `collector.stat_statements.include_query` — raw SQL text.
- **A4** Exporter availability: scrape liveness, memory, connection pool health.
- **A5** Config file integrity (`postgres_exporter.yml`, `queries.yaml`).
- **A6** Host/container: exporter runs with DB creds on the operator's network.

### 2.4 Trust boundaries

```
                    TB-1 (network, unauth by default)
  HTTP client ──►  exporter HTTP listener  (/metrics, /probe, /-/reload, /debug/)
                          │
                 TB-2 (operator-controlled inputs)
  flags / env / config files / secret files ──► exporter process
                          │
                 TB-3 (DB protocol, creds in DSN)
  exporter ──►  PostgreSQL server(s)  (incl. /probe-chosen targets)
```

- **TB-1**: anyone with network reach to `--web.listen-address` (default `:9187`).
  TLS/basic auth optional via `--web.config.file` (exporter-toolkit).
- **TB-2**: operator or anything that can write the config files / env of the
  process; also the CI/CD pipeline that produces binaries/images.
- **TB-3**: the exporter's DB user; in probe mode, targets are chosen by HTTP
  clients (crosses TB-1 → TB-3).

---

## 3. Threat model summary (STRIDE-mapped)

| # | Threat (STRIDE) | Scenario | Areas |
|---|---|---|---|
| T1 | Information disclosure | DSN or password leaked via logs, error strings, or HTTP error bodies (e.g. `/probe` returns `err.Error()` to the client; DSNs stored unredacted as map keys) | SA, SB |
| T2 | Information disclosure | Sensitive data exposed through metrics: query text labels (`include_query`), usernames/roles, DB names | SE |
| T3 | Spoofing / tampering | Unauthenticated `/-/reload` or `/probe` used to pivot config or connect to attacker-influenced DB servers | SB |
| T4 | SSRF-adjacent | `/probe?target=` makes the exporter open DB connections to arbitrary host:port on its network | SB, SD |
| T5 | DoS | Resource exhaustion: unbounded `/probe` concurrency, no per-request timeout (TODO in `probe.go`), label cardinality blowup, connection storms | SD |
| T6 | Tampering / injection | Malicious `queries.yaml` or crafted DB values injecting into queries or exposition (label injection, newline injection into metric output) | SC |
| T7 | Elevation of privilege | Container/image issues, CI supply chain (unpinned actions, vulnerable deps), `go install` path | SF, SG |
| T8 | Repudiation/availability | Reload races leaving stale auth modules; goroutine/connection leaks after errors | SH |

---

## 4. Review areas

Each area lists: scope (files), checklist, and evidence to collect. Evidence
means file/line references, command output, or test results — per `AGENTS.md`,
findings must be supported by concrete evidence.

### SA — Secrets & credential handling

**Scope:** `config/dsn.go`, `config/redact.go` (+ tests), `config/config.go`
(`AuthModule`, `ReloadAuthConfig`), `cmd/postgres_exporter/datasource.go`
(secret-file reading), `exporter/server.go` (DSN-keyed `Servers` map),
`exporter/postgres_exporter.go` (error paths), all `logger.*` calls.

**Checklist:**
- [ ] Enumerate every place a DSN, password, or auth-module credential exists in
      memory, logs, error strings, metric labels, or map keys. Verify each is
      redacted where exposed (`config.RedactError`/`RedactSecrets` coverage).
- [ ] Verify HTTP error responses cannot echo DSN fragments: `/probe` handlers
      and `Validate()` error strings returned via `http.Error(..., err.Error(), ...)`.
- [ ] Verify `Servers` map (keyed by raw DSN) and any cached config cannot leak
      via logs, `pprof` heap dumps, or panic output.
- [ ] Review secret-file handling (`datasource.uri-file/user-file/pass-file`):
      file permissions guidance, read-once vs re-read behavior, error messages.
- [ ] Confirm deprecated `DATA_SOURCE_NAME` / `PG_EXPORTER_*` env handling warns
      without echoing values.
- [ ] Cross-check documented guidance (`docs/secrets.md`) against actual behavior.
- [ ] Review error-message construction in `config/dsn.go` parse failures for
      credential reflection.

**Evidence:** annotated call-site table (exposure → redaction status), test
inventory from `redact_test.go`/`exposition_test.go`/`redact_test.go` in `collector`
and `exporter` packages.

### SB — HTTP attack surface & endpoint hardening

**Scope:** `cmd/postgres_exporter/main.go` (endpoint registration), `probe.go`,
`reload.go`, `exporter/server.go`, exporter-toolkit `web`/`bootstrap` usage,
`net/http/pprof` import, README/docs for `web.config.file`.

**Checklist:**
- [ ] Endpoint inventory: `/metrics` (telemetry path), `/probe`, `/-/reload`,
      `/debug/` (pprof via `http.DefaultServeMux`), landing page. For each:
      auth requirements, methods accepted, rate/concurrency limits.
- [ ] Determine exposure conditions for `/debug/pprof` — reachable unauthenticated
      when no `web.config.file` is set; heap profiles may contain secrets (A1).
      Verify and classify.
- [ ] `/probe`: verify SSRF-adjacent risk (attacker-chosen `target`, `auth_module`
      selection), error-body content, missing request timeout (`TODO(@sysadmind):
      Timeout` in `probe.go`), per-request runtime teardown correctness.
- [ ] `/-/reload`: confirm method gate (POST), interaction with TLS/basic-auth
      from `web.config.file`, whether reload failure can be triggered remotely to
      force repeated config parses (DoS).
- [ ] Verify behavior with `--web.telemetry-path` collisions (e.g. `/probe`
      or `/debug` chosen as telemetry path) and the deprecated
      `PG_EXPORTER_WEB_TELEMETRY_PATH` env override.
- [ ] Review exporter-toolkit `MaxRequestsHandler` usage and its limits.
- [ ] Confirm no other handlers/`HandleFunc` registrations leak state.

**Evidence:** endpoint matrix (path × method × auth × limits), manual test
transcripts with a local instance.

### SC — Query construction & injection

**Scope:** `exporter/queries.go` (custom-query parsing), `config/config.go`
(validation of user queries), all `collector/*.go` query strings, label
construction in `collector/`, `internal/metricutil/`, exposition writing.

**Checklist:**
- [ ] Verify every SQL statement uses constant strings or parameterized forms;
      no string concatenation of config- or DB-derived values into SQL.
- [ ] Custom queries (`extend.query-path`, `queries.yaml`): assess blast radius
      of a malicious queries file (arbitrary SQL under exporter's DB grants) and
      whether the threat is accepted (TB-2 operator-controlled) or needs
      hardening/docs.
- [ ] Metric label injection: verify DB-derived label values (usernames,
      datnames, application_name, query text, replication slot names) cannot
      contain newlines/quotes that break exposition or inject fake samples.
      Prometheus client behavior must be verified against `client_golang`.
- [ ] Exposition output paths (`serveScrape`, exposition tests) — confirm
      content cannot be attacker-influenced beyond data values.
- [ ] YAML parsing (`config`, `queries.yaml`): duplicate keys, aliases/billion-laughs
      concerns (`yaml.v2`/`yaml.v3` behavior), type confusion on unexpected fields.

**Evidence:** query-inventory table (collector → SQL text → parameterization),
label-injection test matrix (unit tests suffice for exposition semantics).

### SD — Input validation, DoS & resource exhaustion

**Scope:** `probe.go` (params), `filter.go` (`collect[]`/`exclude[]`),
`config/config.go` (validation), `collector/runtime.go`,
`collector/database_discovery.go` (auto-discover), `exporter/server.go`
(retry/backoff loops), timeout plumbing.

**Checklist:**
- [ ] `/probe` concurrency: unbounded parallel scrapes from many clients →
      connection exhaustion / fd exhaustion. Verify `MaxRequestsHandler` scope.
- [ ] Missing per-request timeout on `/probe` (code TODO): a slow target stalls
      goroutines/connections; verify collection-timeout propagation.
- [ ] Auto-discover databases: `max-concurrency` default vs unbounded DB count;
      connection storms against the server (deprecated feature, but still present).
- [ ] Retry/backoff in `Servers.GetServer` (`exporter/server.go`): bounded?
      context-cancellation honored (AGENTS.md requires it)?
- [ ] Cardinality: labels derived from unbounded sets (roles, users, databases,
      query IDs, statements) — memory blowup on the Prometheus side is a
      documented exporter failure mode; inventory every label and its boundedness.
- [ ] `collection-timeout` parsing and enforcement across both
  `collector.Runtime` and legacy `exporter` paths (AGENTS.md: trace both).
- [ ] Config parsing DoS: huge files, deep YAML, giant lists.

**Evidence:** per-label cardinality table; timeout-coverage matrix per collector.

### SE — Information exposure via metrics & logs

**Scope:** collectors emitting user/role/query-derived data:
`collector/pg_roles.go`, `collector/pg_stat_statements.go`
(`include_query`, `query_length`), `collector/pg_stat_activity*.go`,
`collector/pg_setting.go` (may expose security-sensitive GUCs), logger calls
throughout.

**Checklist:**
- [ ] `pg_stat_statements.include_query` default (disabled) and behavior:
      raw SQL text as label — quantify information disclosure, cardinality, and
      whether docs warn adequately.
- [ ] `pg_settings`: identify GUCs whose values are sensitive (e.g. anything
      embedding file paths or tokens) and verify existing filtering.
- [ ] User/role name labels: information disclosure in multi-tenant DBs.
- [ ] Log review: grep all `logger.Info/Debug/Error` for anything derived from
      DSNs, targets, or query results.
- [ ] Verify `docs/secrets.md` claims against code; note gaps.

**Evidence:** sensitive-metric table (metric, label, source view, exposure).

### SF — Dependencies & supply chain

**Scope:** `go.mod`/`go.sum`, `.github/workflows/*` (action pins, permissions),
`Makefile.common`, `.promu.yml`, `.golangci.yml`, `Dockerfile`, `gh-*.sh` scripts.

**Checklist:**
- [ ] Run `govulncheck ./...` **locally** — CI workflow skips forks by design
      (`if: github.repository_owner == 'prometheus' || ...`), so it never runs on
      this fork. Record results for the pinned dependency set.
- [ ] Audit each direct dependency for known CVEs and required versions
      (`lib/pq`, `client_golang`, `exporter-toolkit`, `kingpin`, `yaml`).
      Note: `lib/pq` is in maintenance mode; flag as risk register item.
- [ ] Verify all GitHub Actions are SHA-pinned and workflow `permissions:` are
      minimal; check which workflows run on forks vs upstream-only.
- [ ] Review `gh-assets-clone.sh`, `gh-metrics-push.sh`,
      `postgres-metrics-get-changes.sh` for credential handling.
- [ ] Check golangci-lint enabled linters (`.golangci.yml`) for security-relevant
      coverage; consider (in implementation phase) adding `gosec` — flag as
      optional improvement, not correctness.
- [ ] `Makefile.common` is shared Prometheus infra: local-only generic changes
      are out of scope (AGENTS.md) — note upstream-worthy items instead.

**Evidence:** `govulncheck` output, dependency/CVE table, actions-pin audit table.

### SG — Deployment artifacts & defaults

**Scope:** `Dockerfile`, `.dockerignore`, `postgres_exporter.rc`, `docs/docker.md`,
`docs/configuration.md`, `docs/connecting.md`, `docs/aws-rds.md`, README quickstarts.

**Checklist:**
- [ ] `Dockerfile`: base image (`quay.io/prometheus/busybox`), `USER nobody`,
      binary provenance (copied from `.build`), no secrets baked in.
- [ ] `postgres_exporter.rc`: default DSN uses `sslmode=disable` — assess as a
      documentation/default risk (unencrypted DB channel); also check pidfile
      handling and user defaults (`nobody`).
- [ ] Docs review: do recommended DSNs favor `sslmode=verify-full`? Any examples
      embedding passwords? Any docs recommending disabled auth on the HTTP side?
- [ ] Verify `docs/secrets.md` guidance order (file > env) matches code behavior.
- [ ] Assess default listener `:9187` (all interfaces) + no auth as default
      posture; document expectation vs. change recommendation (compatibility
      surfaces: flags/defaults).

**Evidence:** artifact checklist with pass/fail, doc-accuracy diff list.

### SH — Go implementation hygiene (security-relevant)

**Scope:** concurrency-sensitive code: `exporter/server.go` (`Servers`,
`metricCache`), `collector/runtime.go`, `config/config.go` (reload swap),
`cmd/postgres_exporter/reload.go` (SIGHUP goroutine), context propagation in
`collector/*`.

**Checklist:**
- [ ] Race detector: `go test -race ./...` and `go vet ./...`; record results.
- [ ] Reload races: `ReloadAuthConfig` swap semantics vs in-flight `/probe`
      handlers reading `GetAuthConfig()` — verify atomicity.
- [ ] Goroutine/connection leaks: error paths in `Runtime`, `Servers`, probe
      teardown (`defer runtime.Close()` correctness on partial init).
- [ ] Context cancellation honored through connection setup, queries, iteration,
      and retry sleeps (AGENTS.md requirement) — spot-check collectors.
- [ ] Panic handling: any `panic`/index ops on DB-derived data lengths in
      collectors or query parsing.
- [ ] `pprof` import justified vs. moving behind a flag (compatibility note).

**Evidence:** `-race`/`vet` output, race-risk notes per file.

---

## 5. Methodology & tooling

| Tool | Purpose | Command (planned) | Notes |
|---|---|---|---|
| `govulncheck` | Vuln scan of deps + call paths | `govulncheck ./...` | CI skips forks; must run locally |
| `go vet` / `go test -race` | Static + runtime checks | `go vet ./... && go test -race ./...` | |
| `golangci-lint` | Existing lint config | `golangci-lint run` | Per `.golangci.yml`; versions per CI |
| Manual code review | Primary method | Per-area checklists (§4) | Grep-driven, file-by-file |
| Local live instance | Endpoint behavior (`/probe`, `/debug`, `/-/reload`) | Disposable Postgres (version from `integration.yml`) | Manual probes with `curl` |
| Unit/integration tests | Evidence for findings | Existing tests + targeted new tests **deferred to implementation phase** | Real-PG tests where semantics matter (AGENTS.md) |
| `syft`/`grype` (optional) | SBOM/image scan of built container | TBD if tooling available | Optional, non-blocking |

Automated tooling supplements but does not replace manual review: the highest
value here is logic/data-flow review (redaction coverage, probe semantics),
which scanners do not find.

---

## 6. Findings framework

Each finding gets a unique ID and must include:

1. **ID** `SRP-<area>-###` (e.g. `SRP-SB-001`)
2. **Title** and **area** (§4)
3. **Severity**: `Critical` / `High` / `Medium` / `Low` / `Informational`
   — impact × likelihood, considering default deployment posture
   (unauth `:9187`, operator-controlled config).
4. **Evidence**: file:line, command output, or reproduced behavior. No finding
   without evidence.
5. **Class**: `Correctness` (definite defect) vs `Improvement` (hardening/optional)
   — kept separate per `AGENTS.md`.
6. **Recommendation**: fix / harden / document / accept-as-is.
7. **Compatibility impact**: touches metric/label/flag/config compatibility
   surfaces? If yes, migration notes required.
8. **Effort estimate** for the implementation `.md` (step 2).

Anything that turns out to be a genuine vulnerability is *not* published or
disclosed from this fork — it is recorded internally and (if applicable)
reported per `SECURITY.md` (Prometheus policy), with the fork owner's consent.

---

## 7. Phased execution plan

| Phase | Activities | Exit criteria |
|---|---|---|
| **P0 — Setup** (this doc) | Branch created; plan reviewed; tool availability checked (`govulncheck`, `golangci-lint`, Docker) | Plan approved; no code changes |
| **P1 — Inventory & automated baseline** | Endpoint/config/label inventories (§2, SD, SE tables); run `govulncheck`, `vet`, `race`, `golangci-lint`, actions-pin audit | All inventories complete; tool output archived |
| **P2 — Manual deep dives** | Work each area SA–SH in checklist order; for each item record evidence or "verified OK" | Every checklist box has a disposition |
| **P3 — Live verification** | Disposable Postgres + local exporter; probe `/probe` error paths, `/debug/pprof` reachability, `/-/reload` behavior, timeout behavior against a black-holed target | Reproduction transcripts captured |
| **P4 — Consolidation** | Findings register finalized (IDs, severities, evidence); cross-check against compatibility surfaces | Peer-ready findings doc |
| **P5 — Handoff** | Write the implementation `.md` (step 2): sequenced remediation items, tests to add, docs to update — each mapped to a finding ID | Implementation plan traceable 1:1 to findings |

Phases P2/P3 can interleave per area. P1–P4 produce **documents only**; code
changes happen only in the implementation phase after the plan is agreed.

---

## 8. Deliverables (from executing this plan)

1. `SECURITY_REVIEW_FINDINGS.md` — the findings register (IDs, evidence, severity).
2. Inventory appendices: endpoint matrix, label/cardinality table, exposure
   (redaction) table, dependency/CVE table, actions-pin audit.
3. Tool-output transcripts (archived, sanitized — no credentials).
4. The **implementation `.md`** (step 2) mapping findings → changes, tests, docs.

---

## 9. Acceptance criteria for the review

- [ ] All §4 checklist items have an explicit disposition (finding or verified-OK).
- [ ] Every finding has evidence, severity, class, and recommendation.
- [ ] Both runtime paths (`/metrics` single-target and `/probe` multi-target)
      and both code paths (`collector.Runtime` and legacy `exporter`) covered.
- [ ] Deployment artifacts (Dockerfile, rc script, docs) reviewed.
- [ ] Supply chain reviewed with local `govulncheck` (CI skips forks).
- [ ] No credentials appear in any produced document or transcript.
- [ ] No pushes outside the fork; no code changes on this branch.

---

## 10. Risks & assumptions

- **Assumption:** default deployments are operator-trusted at TB-2 (config/env
  writers are trusted); TB-1 HTTP clients are *untrusted* by default. Severity
  ratings follow this model. Findings that assume a hostile config writer will
  be downgraded to documentation items.
- **Assumption:** `exporter-toolkit` and `lib/pq` handle their own security
  correctly at current pinned versions; verify via `govulncheck`, not code audit.
- **Risk:** fork CI does not run `govulncheck`/some workflows (owner-conditional)
  — mitigated by local tool runs (P1).
- **Risk:** legacy `exporter/` package is scheduled for deprecation (AGENTS.md);
  findings there may be marked *wontfix* rather than remediated — call this out
  explicitly in the findings register.
- **Risk:** integration behavior differences across Postgres versions — verified
  against versions in `.github/workflows/integration.yml`.

---

## Appendix A — Pre-identified review targets (from initial recon)

These were noted during planning and seed the checklists; they are **leads, not
findings**:

1. `cmd/postgres_exporter/main.go` — `b.Handle("/debug/", http.DefaultServeMux)`
   mounts `net/http/pprof` on the main listener.
2. `cmd/postgres_exporter/probe.go` — `TODO(@sysadmind): Timeout`; error bodies
   built from `err.Error()` (validate no DSN/credential content); `target` param
   drives outbound connections.
3. `cmd/postgres_exporter/reload.go` — `/-/reload` endpoint gated only by method;
   confirm interaction with `web.config.file` auth.
4. `exporter/server.go` — `Servers.servers` map keyed by raw DSN (secret retained
   in memory; assess exposure paths).
5. `postgres_exporter.rc` — default DSN uses `sslmode=disable`.
6. `.github/workflows/govulncheck.yml` — `if:` guard skips forks entirely.
7. `collector/pg_stat_statements.go` — `include_query` option exposes raw SQL
   text as metric labels.
8. `config/redact.go` — redaction exists; verify complete coverage of log and
   HTTP error paths (esp. `probe.go`, `config.Validate` errors).

## Appendix B — Reference material

- Prometheus security policy (linked from `SECURITY.md`):
  https://prometheus.io/docs/operating/security/
- exporter-toolkit web configuration (TLS/basic auth):
  https://github.com/prometheus/exporter-toolkit/blob/master/docs/web-configuration.md
- Prometheus metric/label naming & cardinality:
  https://prometheus.io/docs/practices/naming/
- PostgreSQL documentation for GUCs/views under review — per version matrix in
  `.github/workflows/integration.yml`
- OWASP Top 10 (2021) — framing for T1–T8 classification
- CWE references per finding added during consolidation (P4)
