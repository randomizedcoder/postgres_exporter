# Security Remediation Plan (P5)

Sequenced remediation items mapped **1:1 to finding IDs** in
[`SECURITY_REVIEW_IMPLEMENTATION.md`](SECURITY_REVIEW_IMPLEMENTATION.md) §3.
This is the handoff document for implementation work. All work stays on the
fork (`security-analysis` branch or follow-ups); nothing is pushed upstream
without explicit decision.

Priorities: **P1** = do first (Medium findings) · **P2** = valuable hardening ·
**P3** = optional/quality. Effort: S (< 1h) / M (hours) / L (days, needs design).
Every code change needs: a `.chloggen` entry, unit tests, and — where server
semantics matter — integration tests (per `AGENTS.md` and
`.github/workflows/integration.yml` version matrix: PG 13–18).

---

## Execution status — **all waves complete on `security-analysis`**

| Item | Status | Commit | Proof |
|---|---|---|---|
| R1a probe request timeout | ✅ done | `36e30f2` | black-holed probe 5.00s (was 135.2s); unit + live |
| R1b ctx-aware dial (`pq.NewConnector`) | ✅ done | `36e30f2` | dial aborted at deadline (`i/o timeout` at 5s); both runtime paths |
| R1c `connect_timeout` docs | ✅ done | `a3a8d6a` | connecting.md / secrets.md / README + updated after R1b |
| R2 toolchain ≥ 1.27.5 | ✅ done | `a3a8d6a` | govulncheck clean (was 5 affecting) |
| R3 pprof flag gate | ✅ done | `0901362` | live: 404 without flag, 200 with |
| R4 rc-script sslmode | ✅ done | `a3a8d6a` | `sslmode=prefer` default + `pg_sslmode` knob |
| R5 secret-file perms warning | ✅ done | `0901362` | live: warning with path+mode, contents never logged |
| R6 reload max-requests wrap | ✅ done | `0901362` | live: 40×200 + 5×503 under 45 concurrent reloads |
| R7 quickstart sslmode guidance | ✅ done | `a3a8d6a` | `prefer`/`require` in examples, `verify-full` notes |
| R8 cell-value log redaction | ✅ done | `0901362` | column + Go type logged, not the value |
| R9 label-injection test | ✅ done | `0901362` | `TestLabelValuesAreEscapedInExposition` PASS |
| R10 parameterized exclusions | ✅ done | `36e30f2` | `$N` placeholders + args; 5 existing tests updated, 2 new |

Live verification transcript: `security/evidence/p5-remediation-verify.txt`
(upstream test DB torn down; artifacts credential-free). `issues: []` in the
`.chloggen` entries is pre-PR state — PR numbers are added when the PRs open
(the repo's chloggen workflow enforces this at PR time).

---

Compatibility rule (AGENTS.md): metric names/types/labels/help, collector
flags, and config keys are public surfaces. Items below are chosen to avoid
breaking them; where a default changes, it is called out explicitly.

---

## R1 — Bound connection establishment (SRP-SD-003 + SRP-SB-001) — Priority 1

**Problem:** Dials run to the OS TCP timeout (~130s) regardless of
`--collection-timeout`: string-DSN `sql.Open` → stdlib `dsnConnector` drops ctx
(`database/sql/sql.go:813-815`) → lib/pq `Open` dials on `context.Background()`
(`conn.go:232-241`). Consequence: unauthenticated `/probe` slot-exhaustion DoS
(40 slots × ~135s, proven live) and stalled `/metrics` scrapes against dead targets.

**Fix (three independent parts, ship a+c first, b optional):**

### R1a — Per-request timeout in the probe handler
- File: `cmd/postgres_exporter/probe.go` (resolves the in-code `TODO(@sysadmind): Timeout`)
- Change: wrap the per-request runtime in `context.WithTimeout(r.Context(), baseConfig.CollectionTimeout)`;
  plumb the ctx into `serveScrape` collection (the promhttp scrape path) so a
  slow target cannot outlive the request. Error out with `504`/`503` semantics
  consistent with the multi-target pattern (SRP-SB-007 stays: metrics + status).
- Tests: `probe_test.go` — handler returns promptly for a black-holed target
  (use a non-routable IP; assert wall-clock bound), existing 400-path tests intact.
- Effort: M · Risk: low — behavior change is "fails faster".

### R1b — Make dials ctx-propagating (optional, structural fix)
- Files: `collector/instance.go` (`setup`), `exporter/server.go` (`NewServer`)
- Change: replace `sql.Open("postgres", dsn)` with
  `sql.OpenDB(pq.NewConnector(dsn))` — lib/pq's `Connector.Connect(ctx)`
  honors ctx, so collection-timeout bounds the dial itself. Note lib/pq's
  `NewConnector` rejects DSNs it can't parse; parse errors must keep current
  messages (SRP-SA-001 generic-error property).
- Tests: unit (connector construction), integration (PG 13–18) to confirm
  scrape parity; a live-ish test that a black-holed DSN fails within
  `collection-timeout` instead of OS timeout.
- Effort: M–L · Risk: medium (connection-establishment path shared by both
  runtime paths — needs careful regression runs; AGENTS.md: trace both paths).

### R1c — `connect_timeout` documentation guidance
- Files: `docs/secrets.md` (auth-module options), `docs/connecting.md`, `README.md` (probe/auth_modules sections)
- Change: document `options: { connect_timeout: "5" }` in auth modules and
  `connect_timeout` in DSNs as the supported knob for bounding dials today
  (lib/pq honors it: `conn.go:434-458`). This alone mitigates both SRP-SD-003
  symptoms without code changes.
- Effort: S · Risk: none.

## R2 — Build with Go ≥ 1.27.5 (SRP-SF-001) — Priority 1

- Files: `go.mod` (add `toolchain go1.27.5` or later), `.github/workflows/golangci-lint.yml` (`go-version: 1.27.x` — resolves to latest patch at run time; make explicit), `.github/workflows/changelog.yml` (`1.27` → `1.27.5`), `.promu.yml` if it pins Go.
- Change: ensure no supported build path produces go1.27.3/1.27.4 binaries
  (5 stdlib vulns incl. network-reachable GO-2026-6859 server crash).
- Tests: `govulncheck ./...` locally (CI skips forks) as the gate; re-run and
  archive in `security/evidence/`.
- Effort: S · Risk: none.

## R3 — Flag-gate `/debug/pprof` (SRP-SB-002) — Priority 1

- Files: `cmd/postgres_exporter/main.go` (drop `_ "net/http/pprof"` blanket
  import; register pprof handlers on `b.Handle("/debug/", ...)` only when enabled)
- Change: add `--web.enable-pprof` flag (default **off**). Behavior change:
  `/debug/*` disappears by default — flag is new (not a compatibility surface),
  but the *endpoint* default changes; requires a `.chloggen` entry calling it out.
  This also closes the unauthenticated `cmdline` argv-disclosure vector.
- Alternative if breaking change is unacceptable: keep default on, log a
  warning at startup when no `--web.config.file` is set (weaker).
- Tests: `main_test.go` — flag off → `/debug/` 404; flag on → 200. Live-check
  argv no longer exposed.
- Effort: S–M · Risk: low; **compatibility note required**.

## R4 — rc script `sslmode` default (SRP-SG-001) — Priority 2

- File: `postgres_exporter.rc`
- Change: default DSN `sslmode=disable` → `sslmode=prefer`, with a comment
  pointing to `verify-full` for non-localhost servers. FreeBSD-only artifact;
  `.chloggen` entry.
- Effort: S · Risk: none.

## R5 — Warn on world-readable secret files (SRP-SA-005) — Priority 2

- Files: `cmd/postgres_exporter/datasource.go` (`getDataSources`), `config/config.go` (`LoadAuthConfig`)
- Change: after reading each secret-bearing file, `os.Stat` and `logger.Warn`
  when mode has any group/other bits (`mode.Perm()&0o077 != 0`). No error, no
  behavior change — advisory only.
- Tests: unit tests with a temp file chmod 0644/0600 asserting warn/no-warn.
- Effort: S · Risk: none.

## R6 — Wrap `/-/reload` in `MaxRequestsHandler` (SRP-SB-008) — Priority 2

- File: `cmd/postgres_exporter/main.go` (`b.HandleFunc("/-/reload", ...)` → `b.Handle("/-/reload", b.MaxRequestsHandler(...))` with a POST-guarding handler)
- Effort: S · Risk: none.

## R7 — Production `sslmode` guidance in quickstarts (SRP-SG-003) — Priority 2

- Files: `README.md` quickstarts, `docs/getting-started.md`, `docs/connecting.md`
- Change: keep `sslmode=disable` only for localhost examples; add a short note
  ("use `verify-full` with CA + host verification for remote servers") near the
  first occurrence. Docs-only.
- Effort: S · Risk: none.

## R8 — Redact DB cell values in conversion-error logs (SRP-SE-004) — Priority 3

- File: `exporter/postgres_exporter.go:306` — log the column name and type,
  not the raw value. Legacy path (deprecated), so minimal effort only.
- Effort: S · Risk: none.

## R9 — Label-injection unit tests (SRP-SC-005) — Priority 3

- File: new/extended test in `collector/` (e.g. `exposition_escaping_test.go`)
- Change: feed DB-derived label values containing `"`, `\`, newline, and
  invalid UTF-8 through a collector scrape + `promhttp` exposition; assert the
  rendered text format escapes them (and that no fake metric lines can be
  injected). Documents the SRP-SC-005 property as a regression guard.
- Effort: S · Risk: none.

## R10 — Parameterize stat_statements exclusion clause (SRP-SC-002) — Priority 3

- File: `collector/pg_stat_statements.go` (`buildExclusionClause`)
- Change: optional refactor to `pg_stat_statements` query with `$1`-style
  placeholders for exclusion lists. Correct today; purely defense-in-depth.
  Note: changes SQL text only — no metric surface change.
- Effort: M · Risk: low (query rewrite needs PG 13–18 integration coverage).

---

## Explicit no-action items (recorded, not remediated)

| Finding | Reason |
|---|---|
| SRP-SC-003 (`SELECT * FROM %s` in legacy namespace path) | Accept-as-designed: operator `queries.yaml` input (TB-2), legacy package is deprecated per AGENTS.md; document only. |
| SRP-SB-007 (malformed probe target → 200 + `pg_up 0`) | Standard multi-target semantics; document in `docs/connecting.md` probe section. |
| SRP-SE-001 (`include_query` text labels) | Opt-in, documented in 3 places, flag-bounded; no change. |
| SRP-SF-002 (govulncheck skips forks) | Upstream CI design; local runs are the documented mitigation (this review). |
| SRP-SF-003 (fork `publish_main` noise) | Fork-local ops concern; optionally disable the job on the fork only. |
| SRP-SD-005 (cardinality) | All label sets bounded; operational concern with per-deployment collector opt-outs. |

## Suggested sequencing

1. **Wave 1 (docs + config, zero code risk):** R1c, R2, R4, R7 — immediately
   deployable mitigations for the two Medium operational findings.
2. **Wave 2 (small code changes):** R3, R5, R6, R8, R9 — each independently
   shippable, low regression risk, each with `.chloggen` + tests.
3. **Wave 3 (structural):** R1a, then R1b, then R10 — R1b last because it
   touches the shared connection-establishment path in both runtime paths.

## Verification (after implementation) — ✅ executed

- ✅ Re-ran the P3 live matrix against a disposable PG 17.6
  (`security/evidence/p5-remediation-verify.txt`): `/probe` black-hole
  bounded by collection-timeout (5.00s vs 135.2s), `/debug/` 404 without
  flag (200 with), `/-/reload` 503 under load, secret-file warning emitted,
  `/metrics` and auth-module `/probe` regressions green (`pg_up 1`).
- ✅ `govulncheck ./...` clean at go1.27.5 (R2);
  archived as `security/evidence/govulncheck-after.txt`.
- ✅ `go vet`, `go test -race ./...`, `golangci-lint run` clean.
- ✅ PG 13–18 integration matrix (CI equivalent of
  `.github/workflows/integration.yml`): `go test -count=1 -race -tags
  integration ./...` against disposable postgres 13.22 / 14.19 / 15.14 /
  16.10 / 17.6 / 18.1 containers — all 5 packages `ok` on every version.
  Exercises the `pq.NewConnector` connection path and the `$N`-parameterized
  `stat_statements` SQL against real servers across the supported range.
- ✅ No credentials in any new artifact, log, or test fixture (AGENTS.md) —
  sweep of committed files for the disposable test passwords used in the P3
  and P5 environments (both rotated/torn down): 0 occurrences.
