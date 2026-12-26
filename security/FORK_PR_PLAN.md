# Fork PR campaign — plan and progress tracker

Branch-per-fix extraction of the `security-analysis` work into independently
reviewable PRs, **inside the fork only** (`randomizedcoder/postgres_exporter`,
PR base: the fork's `master`, or `upstream-master` for #19-#25). Reviewed fixes
are then opened against `prometheus-community/postgres_exporter`, once the
owner approves each one; see "Opened upstream" below. This document is the campaign's
single source of truth; progress entries are appended as work proceeds.

Companion docs: the findings register lives in
[`SECURITY_REVIEW_IMPLEMENTATION.md`](../SECURITY_REVIEW_IMPLEMENTATION.md),
the fix→commit map in
[`SECURITY_REMEDIATION_PLAN.md`](../SECURITY_REMEDIATION_PLAN.md).

## Current status (2026-12-26)

The maintainer has agreed to public PRs. The fixes are being prepared as
upstream-ready branches (`upstream/*`), reviewed in the fork first. **#20, #22 and #24
are open upstream. Nothing else goes upstream until the owner says so.**

### Opened upstream (2026-12-26)

The owner reviewed and approved these three, and has notified the maintainer.

| Fork PR | Upstream PR | State when opened |
|---|---|---|
| #20 | 1529 | No conflicts, DCO passes, changelog number set |
| #22 | 1530 | No conflicts, DCO passes, changelog number set |
| #24 | 1531 | No conflicts, DCO passes, no changelog entry needed (`[chore]`) |

Upstream CI was waiting for approval (`action_required`), so it had not run.

### Wave 1: all fork PRs

One signed-off commit each, plus a changelog-number commit on #20 and #22.
#19-#25 are based on upstream `master` `719cd42`,
which the fork carries as branch `upstream-master`. #18 is based on the fork's
`master` (`a7e5728`).

| PR | Branch | Items | Replaces | Difference from the original |
|---|---|---|---|---|
| #18 | `upstream/duration-columns` | new | - | Bug found during this work: text values of `DURATION` columns were never converted |
| #19 | `upstream/integration-go-1.27` | R2 | #1 | No `go.mod` toolchain pin |
| #20 | `upstream/reload-max-requests` | R6 | #3 | Docs updated to match |
| #21 | `upstream/no-cell-values-in-logs` | R8 | #5 | #5 only changed code that never runs; this fixes the places that log values |
| #22 | `upstream/stat-statements-exclusion-params` | R10 | #7 | New table-driven test |
| #23 | `upstream/rc-script-sslmode` | R4 | #9 | No `connect_timeout`: its `&` breaks under the `eval` in `rc.subr` |
| #24 | `upstream/docs-sslmode-connect-timeout` | R1c, R7 | #8, #10 | Combined, wording corrected |
| #25 | `upstream/label-escaping-test` | R9 | #6 | Optional, test only |

Open points:

- **Fork CI has not run on #18-#25.** GitHub created no workflow runs; cause unknown.
  Build, vet, race tests, lint and style passed locally. The integration tests
  have not been run, which matters most for #19.
- #18 and #21 change the same lines; whichever lands second needs a rebase.
- #22 conflicts with open upstream PRs 1513 and 1523, and #24 with 1463 and 1490.
- #18, #19, #21, #23 and #25 are not open upstream and await the owner's
  go-ahead. Their descriptions no longer mention the fork or older PRs. After
  opening #18, #21 or #23, set `issues:` in its changelog entry to the upstream
  PR number.

### Later waves: not started

| PR | Items | Before it can go upstream |
|---|---|---|
| #2 | R3 | Upstream added pprof on purpose (PR 1212), so expect pushback on a default-off flag |
| #4 | R5 | Warn on world-readable files only |
| #16 | R1a, R1b | A server that accepts the connection but never answers still blocks past the timeout. Overlaps upstream issues 1449 and 1455 and PRs 1450, 1456 and 1490; add findings there rather than compete |
| #17 | docs | Wait for the behaviour it describes; correct the claims about `/-/reload` auth and pass-files for auth modules |
| #13 | record | Stays in the fork |

#16 is still stacked on the branch of closed PR #8
(`security/r1c-connect-timeout-sslmode-docs`). **Do not delete that branch.**

The sections below describe the original December campaign.

## Snapshot (verified 2025-12-23)

| Fact | Value |
|---|---|
| Fork remote (`origin`) | `git@github.com:randomizedcoder/postgres_exporter` |
| Fork `master` | `a7e5728` (= upstream `master` at #1465; merge-base confirmed) |
| Working branch | `security-analysis` — 11 commits ahead, local only |
| `gh` CLI | authenticated as `randomizedcoder` ✓ |
| Local gates already green | `go vet`, `go test -race ./...`, `golangci-lint run`, `govulncheck`, PG 13.22–18.1 integration matrix |

## Decisions

| # | Decision | Status |
|---|---|---|
| D1 | Merge style for PRs: squash vs merge commits | ✅ **squash** — one clean commit per fix on fork master (2025-12-23) |
| D2 | PR pacing: all at once vs phased | ✅ **all at once** — every PR open simultaneously; stacked PRs (#11–#13) use their parent branch as PR base, and GitHub auto-retargets them to `master` when the parent merges (2025-12-23) |
| D3 | Ship operator docs in the fork | ✅ **ship now** — fork `master` becomes fully self-consistent (code + docs + drift fix) (2025-12-23) |

**Standing constraint (owner): nothing goes upstream until the owner
explicitly says so.** Until then, all pushes and PRs are confined to
`randomizedcoder/postgres_exporter`. Approved so far: #20, #22 and #24 only.

## Ground rules

- **Fork-only.** No pushes to `prometheus-community/postgres_exporter`; PRs
  target the fork's own `master`. The `security-analysis` branch is never
  deleted — it remains the archived full record (original commits +
  verification history); per-fix branches carry new commit hashes.
- **Every branch is self-sufficient**: builds, `go vet`, and
  `go test -race ./...` green *on that branch alone* before push.
- **Stacked branches** (#11–#13) are rebased onto refreshed `master` right
  before their PR opens, so each PR diff shows only its own fix.
- **chloggen**: each PR's `.chloggen` entry gets `issues: [<PR#>]` filled in
  after the PR is created (the `changelog` workflow validates entries on PRs).
- **Fork CI on every PR** (all already proven green locally): `ci.yml`,
  `golangci-lint`, `changelog`, full PG 13–18 `integration.yml` matrix.
  `govulncheck` skips forks by design — it stays a local gate.
- **No credentials** in any PR body, branch, or diff (transcripts carry only
  the exporter's redacted DSNs).

## Branches

Status legend: ◻ planned · 🔀 surgery (extracting hunks) · ✅ local gates green
· ⬆ pushed · 🔁 PR open · ✔ merged · ✖ closed, replaced.

| # | Branch | Items | Content | Based on | Status | PR |
|---|---|---|---|---|---|---|
| 1 | `security/r2-toolchain-1.27.5` | R2 | `go.mod` toolchain, `integration.yml` builder image, `.chloggen/go-toolchain-1.27.5.yaml`, `security/evidence/govulncheck-after.txt` | master | ✖ replaced by #19 | #1 |
| 2 | `security/r3-pprof-flag-gate` | R3 | `main.go` (pprof hunks), `pprof_test.go`, README flag docs, `.chloggen/pprof-flag-gate.yaml` | master | 🔁 open | #2 |
| 3 | `security/r6-reload-max-requests` | R6 | `main.go` (reload hunk), `.chloggen/reload-max-requests.yaml` | master | ✖ replaced by #20 | #3 |
| 4 | `security/r5-secret-file-perms-warning` | R5 | `config/config.go`, `config/warn_test.go`, `datasource.go`, `datasource_perms_test.go`, chloggen | master | 🔁 open | #4 |
| 5 | `security/r8-no-cell-values-in-logs` | R8 | `exporter/postgres_exporter.go` (R8 hunks), chloggen | master | ✖ replaced by #21 | #5 |
| 6 | `security/r9-label-injection-test` | R9 | `collector/label_injection_test.go` (new file only) | master | ✖ replaced by #25 | #6 |
| 7 | `security/r10-statements-exclusion-parameters` | R10 | `pg_stat_statements.go`, `pg_stat_statements_exclude_test.go`, `pg_stat_statements_test.go`, chloggen | master | ✖ replaced by #22 | #7 |
| 8 | `security/r1c-connect-timeout-sslmode-docs` | R1c | `docs/connecting.md` + `docs/secrets.md` (**a3a8d6a state**, pre-R1b wording) + `.chloggen/connect-timeout-sslmode-docs.yaml` (a3a8d6a state) | master | ✖ replaced by #24 | #8 |
| 9 | `security/r4-rc-script-sslmode` | R4 | `postgres_exporter.rc`, `.chloggen/rc-script-sslmode.yaml` | master | ✖ replaced by #23 | #9 |
| 10 | `security/r7-quickstart-sslmode` | R7 | `README.md` (R7 hunks), `docs/docker.md`, `docs/getting-started.md` | master | ✖ replaced by #24 | #10 |
| 11 | `security/r1-bounded-dials` (renamed from `security/r1-probe-timeout-ctx-dial`) | R1a+R1b | `probe.go`, `filter.go`, `collector/collector.go`, `collector/instance.go`, `exporter/server.go`, `exporter/postgres_exporter.go` (R1a hunks), `scrape_context_test.go`, `.chloggen/probe-request-timeout.yaml`, R1b's revision of `connecting.md` + chloggen wording | stacked on #8 | 🔁 open | #16 |
| 12 | `security/operator-security-docs` | docs | `docs/security.md`, `docs/README.md`, `docs/configuration.md` drift fix (content of `0627fff` minus `security/README.md`) | stacked on #16 | 🔁 open | #17 |
| 13 | `security/review-record` | record | `SECURITY_*.md` × 3, evidence transcripts, `security/README.md` + integrity manifest, R-item → PR-number map appended to the remediation plan, this document | stacked on #17 | 🔁 open | #13 |

**Merge order**: superseded, see [Current status](#current-status-2026-12-26).

## Surgery map (files carrying changes from multiple items)

Audited per-file with `git log` attribution across the wave commits
(`a3a8d6a`, `0901362`, `36e30f2`); extraction is by hunk, not by file:

| File | Items | How it splits |
|---|---|---|
| `cmd/postgres_exporter/main.go` | R3, R6 | different regions (pprof mux setup vs reload registration); both off master, merge cleanly |
| `README.md` | R7, R3 | different regions (quickstart sslmode examples vs pprof flag row) |
| `exporter/postgres_exporter.go` | R8, R1a | different regions (conversion-failure log vs `CollectWithContext`) |
| `docs/connecting.md` + `.chloggen/connect-timeout-sslmode-docs.yaml` | R1c → R1b | R1c branch carries the **a3a8d6a state** ("collection timeout cannot bound the dial; use `connect_timeout`"); branch #11 carries R1b's revision ("collection timeout now bounds the dial") — stacking #11 on #8 avoids the conflict |
| `docs/configuration.md` | drift fix | only in #12, after R3+R6 are merged (the text describes their behavior) |

## Why R1a and R1b are one branch (evidence)

`TestHandleProbeBoundedByCollectionTimeout` (in `scrape_context_test.go`)
dials a non-routable address and asserts the **HTTP response** returns within
the collection deadline. With R1a alone the request context does not reach
the dial (string-DSN `sql.Open` ignores ctx), the response blocks for the
OS TCP timeout (~130 s), and the test fails. R1a alone therefore fixes
nothing observable for the black-hole case and cannot carry its regression
test; the items form one vulnerability chain (SRP-SD-003 → SRP-SB-001) and
ship together.

## Per-branch workflow

1. Create branch from its base (see table).
2. Extract the item's hunks from `security-analysis` (surgery map above).
3. Local gates on the branch: `go build ./...`, `go vet ./...`,
   `go test -race ./...` — all green before push.
4. `git push -u origin security/<name>`.
5. `gh pr create --repo randomizedcoder/postgres_exporter --base master
   --head security/<name>` with the PR template below.
6. Fill `issues: [<PR#>]` in the branch's `.chloggen` entry; push.
7. Watch fork CI (`ci`, `golangci-lint`, `changelog`, PG 13–18 integration).
8. On merge (per D1): fast-forward local `master`, rebase any stacked
   branches, update the status table + progress log here.

### PR body template

```markdown
## Finding
<SRP-ID(s)> — <severity> — one-line description
(register: SECURITY_REVIEW_IMPLEMENTATION.md)

## Change
<what and why, referencing the remediation plan item>

## Verification
<tests added/updated; live-verification pointer if applicable>

## Compatibility
<metric/flag/doc surfaces touched; breaking notes>
```

## Post-campaign tasks

- [ ] Append R-item → PR-number map to `SECURITY_REMEDIATION_PLAN.md`
      (execution-status table gains a fork-PR column).
- [ ] Regenerate `security/README.md` SHA-256 manifest on the final merged
      tree.
- [ ] Final credential sweep across all merged branches.
- [ ] Decide the fate of `security-analysis` (keep as archive — recommended).

## Progress log

- **2025-12-23** — Campaign planned. Full per-file attribution audit completed
  (51 changed files → 13 branches, 10 remediation items + operator docs +
  review record); R1a/R1b merge decision made on test-independence evidence;
  decisions D1–D3 recorded pending. No branches created yet.
- **2025-12-23** — Decisions confirmed by owner: **D1 squash · D2 all at
  once · D3 ship now**, with the standing constraint that nothing goes to
  upstream — the campaign prepares the fixes inside the fork only.
  Branch surgery begins.

- **2025-12-23** — Branch surgery executed. All 12 branches created (whole-file
  checkouts from pinned commits; hunk surgery for `main.go` R3/R6,
  `exporter/postgres_exporter.go` R8/R1a, `README.md` R7/R3); every branch
  passed `go build`/`go vet`/`go test -race` locally before push. Pushed to
  the fork and PRs opened (D2: all at once): #1 r2-toolchain · #2 r3-pprof ·
  #3 r6-reload · #4 r5-secret-perms · #5 r8-cell-values · #6 r9-label-test ·
  #7 r10-statements-params · #8 r1c-docs · #9 r4-rc-sslmode · #10
  r7-quickstart · #11 r1-probe-timeout-ctx-dial (base: #8 branch) · #12
  operator-security-docs (base: #11 branch). chloggen `issues:` filled on
  every branch; entries created for #6 and #10 which had none. PR bodies use
  the finding/change/verification/compatibility template. Nothing sent
  upstream.
- **2025-12-23** — Branch #13 (`security/review-record`) created on top of
  #12, gates green, pushed; **PR #13** opened (base: #12 branch) and its
  chloggen entry references it. Campaign fully staged: 13/13 branches
  pushed, 13 PRs open in the fork, nothing upstream. Awaiting owner review
  and merges (squash, per D1) in the order: #1 → #2–#10 (any order) → #11
  → #12 → #13. GitHub auto-retargets the stacked PRs (#11, #12, #13) to
  master as their bases merge; after each squash-merge, refresh stacked
  branches onto updated master before merging the next (the post-merge
  checklist below governs).

- **2025-12-23 (CI phase)** — Two real issues surfaced by fork CI and fixed:
  1. **gofmt**: PR #7's Go-tests job failed on `common-style` —
     `collector/pg_stat_statements_exclude_test.go` was committed
     unformatted in Wave 3 (local gates never ran `make common-style`;
     golangci-lint does not include gofmt). Fixed on the branch and on
     `security-analysis`; PR #7 subsequently all-green.
  2. **Stacked-PR merge-ref poisoning**: PR #11 (R1) had *zero* workflow
     runs for any push. Root cause: the chloggen `issues:` fill commits,
     pushed after branch creation, rewrote the same line of
     `.chloggen/connect-timeout-sslmode-docs.yaml` on BOTH the base
     (#8's branch) and the head (#11's branch) after they had diverged →
     PR `mergeable=CONFLICTING` → GitHub cannot build the merge ref that
     `pull_request` workflows run against → no runs, on every push
     (recreated PRs #14/#15 reproduced it identically; a control push on
     an unrelated branch got runs instantly, isolating the cause).
     **Fix**: rebuilt the stacked branches cleanly on their (filled)
     bases — exactly the "refresh stacked branches" step this plan
     prescribes pre-merge: R1 branch renamed `security/r1-bounded-dials`,
     single clean commit on #8's tip → **PR #16** (mergeable, 4 runs);
     #12's branch rebuilt on R1's tip; #13 to follow. PRs #11/#14/#15
     closed (superseded).
     **Campaign lesson**: fill chloggen `issues:` *before* opening stacked
     PRs, or rebase/refresh stacked branches after any post-creation
     commit on their base — and check `mergeable != CONFLICTING` before
     debugging missing CI.
- **2025-12-23 (stack repair complete)** — Final PR map after the CI-phase
  repairs: #1 R2 · #2 R3 · #3 R6 · #4 R5 · #5 R8 · #6 R9 · #7 R10 · #8 R1c ·
  #9 R4 · #10 R7 · **#16 R1a+R1b** (renamed branch `security/r1-bounded-dials`,
  stacked on #8) · **#17 operator docs** (recreated; PR #12 broke when its
  original base branch was renamed — deleting a PR's base branch closes it,
  and it could not be reopened/retargeted) · **#13 review record** (rebuilt on
  #17's tip). All three stacked PRs verified `mergeable=MERGEABLE` with 4
  workflow runs each at their tips. PRs #11/#12/#14/#15 closed as superseded.
  Merge order: #1 → #2–#10 (any order) → #16 → #17 → #13. **Additional
  campaign lesson**: never delete a branch that is another open PR's base —
  rename PR branches by pushing the new ref and retargeting dependents
  *before* deleting the old ref.
- **2025-12-23 (CI green)** — Final fixes: the hand-written chloggen entry
  for the operator-docs PR broke YAML parsing (unquoted `guide:` colon in the
  note → both `yamllint` and `chloggen validate` failed; the review-record PR
  inherited it via its base branch). Note rewritten colon-free; both PRs
  re-verified. **Final state: all 13 open PRs fully green** (13 checks pass +
  2 publish jobs skipping, as designed for PRs; every PR `mergeable=MERGEABLE`).
  Campaign staged and verified end-to-end in the fork; nothing upstream.
  Ready for owner review and squash merges in the order:
  #1 → #2–#10 (any order) → #16 → #17 → #13.
- **2026-12-26 (upstream preparation)** — Maintainer agreed to public PRs.
  Wave 1 rebuilt as `upstream/*` branches and opened in the fork as #19-#25,
  plus #18 for the `DURATION` bug. Searched upstream issues and PRs: none
  reports a wave 1 bug directly; upstream issue 1023 shows the logging that
  #21 fixes. #1, #3 and #5-#10 closed as replaced. No CI runs were created for
  #18-#25. Nothing opened upstream at that point.
- **2026-12-26 (first upstream PRs)** — Owner reviewed #20, #22 and #24 and
  approved opening them: upstream PRs 1529, 1530 and 1531. Changelog numbers
  pushed to the first two. Owner notified the maintainer; upstream CI awaits
  approval.
