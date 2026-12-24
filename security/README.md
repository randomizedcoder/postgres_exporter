# Security review artifacts (fork-local)

This directory holds the working record of a full security review of
`postgres_exporter`, executed on branch `security-analysis`. These files are
**not shipped** with the exporter and are not part of its user-facing
documentation — they exist so the review's evidence, decisions, and
verification can be audited later. Do not commit credentials here (see the
note on transcripts below).

## Reading order

| Document | Contents |
|---|---|
| [`SECURITY_REVIEW_PLAN.md`](../SECURITY_REVIEW_PLAN.md) | Scope, methodology, review-area definitions (SA–SH), file inventory, toolchain. |
| [`SECURITY_REVIEW_IMPLEMENTATION.md`](../SECURITY_REVIEW_IMPLEMENTATION.md) | Per-area execution logs, the full findings register (every `SRP-*` ID with severity and evidence), tool outputs, and the engagement changelog. **The register is the single source of truth for findings.** |
| [`SECURITY_REMEDIATION_PLAN.md`](../SECURITY_REMEDIATION_PLAN.md) | Remediation items R1–R10 mapped 1:1 to findings, no-action register, sequencing, and the **execution-status table** (item → commit → proof). |
| [`FORK_PR_PLAN.md`](FORK_PR_PLAN.md) | The fork-internal PR campaign: branch-per-fix plan (13 branches), surgery map, per-branch workflow, and the **progress log** (statuses + PR numbers as they happen). |

Branch history (local only, not opened upstream):

```
2f5fcff  review plan                       c211d8f  remediation plan (P5)
7659d83  P1 baseline + inventories         a3a8d6a  Wave 1: toolchain 1.27.5, connect_timeout docs, rc sslmode, quickstarts
8ce1784  P3 live verification (PG 17.6)    0901362  Wave 2: pprof gate, secret-perm warning, reload wrap, log redaction, injection test
33fc7ed  P2/P4 register finalized          36e30f2  Wave 3: probe request timeout + ctx-aware dials, parameterized exclusions
                                          6da6f5f  live re-verification transcript
                                          7c317b5  PG 13–18 integration matrix green
```

## Evidence

| File | What it is | Result |
|---|---|---|
| `evidence/p3-live-transcript.txt` | Pre-remediation live verification against disposable PG 17.6: probe black-hole hang (135.2 s), slot-exhaustion DoS proof, unauthenticated pprof (HTTP 200, `cmdline` argv echo), `/-/reload` storm, DSN-redaction sweeps, `--web.config.file` auth coverage. | 3 Medium + 1 Medium(toolchain) findings confirmed; everything else verified clean. |
| `evidence/p5-remediation-verify.txt` | Post-remediation verification, same environment: probe black-hole bounded by collection timeout (5.00 s), dial aborted at deadline in both runtime paths, pprof 404/200 by flag, reload 40×200 + 5×503 under 45 concurrent requests, world-readable secret-file warning, `/metrics` + `/probe` regression checks green. | All remediation items behave as designed. |
| `evidence/govulncheck.txt` | `govulncheck ./...` at go1.27.3 (before remediation). | 5 stdlib vulnerabilities affecting this code, incl. network-reachable HTTP server crash (GO-2026-6859). |
| `evidence/govulncheck-after.txt` | Same, at go1.27.5 (after R2). | 0 affecting. |
| `evidence/govet.txt` / `gotest-race.txt` / `golangci-lint.txt` | `go vet ./...`, `go test -race ./...`, `golangci-lint run` during the review. | Clean. |
| `evidence/gosec.txt` | `gosec ./...` pass. | No new issues beyond already-tracked register items. |
| `evidence/label-inventory.txt` | Every metric label emitted by default, with boundedness notes. | All label sets bounded by DB object counts; the only text label is opt-in and flag-bounded. |
| `evidence/cardinality-table.md` | Per-collector cardinality analysis: source view, key label sets, worst-case sizes, growth factors. | No unbounded cardinality in default configuration. |

## Headline outcome

No Critical or High findings. All Medium findings (unbounded dial/SRP-SD-003,
`/probe` slot exhaustion/SRP-SB-001, unauthenticated pprof/SRP-SB-002,
toolchain vulns/SRP-SF-001) were **fixed on this branch** and re-verified
live; every Low/Info finding was fixed or explicitly accepted with rationale
in the register. The severity distribution and accept-as-designed records are
in the [tracker](../SECURITY_REVIEW_IMPLEMENTATION.md); the fix-to-commit map
is in the [remediation plan](../SECURITY_REMEDIATION_PLAN.md)'s
execution-status table.

## Reproducing

```bash
# Toolchain gates
go vet ./... && go test -race ./... && golangci-lint run && govulncheck ./...

# Integration matrix (CI equivalent of .github/workflows/integration.yml)
for v in 13.22 14.19 15.14 16.10 17.6 18.1; do
  docker run -d --name pg-int -e POSTGRES_DB=circle_test \
    -e POSTGRES_USER=postgres -e POSTGRES_PASSWORD=test \
    -p 127.0.0.1:15432:5432 postgres:$v
  sleep 5   # or: docker exec pg-int pg_isready -U postgres
  DATA_SOURCE_NAME='postgresql://postgres:test@127.0.0.1:15432/circle_test?sslmode=disable' \
    go test -count=1 -race -tags integration ./...
  docker rm -f pg-int
done
```

The live-verification transcripts used a disposable
`postgres:17.6` container with throwaway credentials, both rotated and the
containers removed; transcripts contain no credential material (DSNs appear
only in the exporter's redacted form, `******`). Before reproducing, replace
the throwaway password with your own; do not reuse it elsewhere.
## Integrity manifest

SHA-256 of each evidence file, for detecting later modification:

```
54daab29d84539178e8cabcfe41f8827b0e03d1dc495f6524a8d395d7b17d4f5  evidence/cardinality-table.md
e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47  evidence/golangci-lint.txt
c96029151423ebdbf98f47ccaae9875d51b49b7d66e038711341c0728da20ea3  evidence/gosec.txt
fcb0d16a7c6580f840956d0061af43ae1e1238ac929fe0ee74c77a01715fa95b  evidence/gotest-race.txt
d701837409cc4203221750dda07cf40cdefab2f04e0789b27c90055bab26be64  evidence/govet.txt
3f2a1726ac4a7f61e24f1feb3dd18d0703312097785815fedbbc5bc547ce2fdb  evidence/govulncheck-after.txt
25f0de4eb9bbba45595d99006d20fd9bb5e33ededbd7393facb2a49680270ecc  evidence/govulncheck.txt
7cf251811f818ca8dbb9bafa4df31002098a6d42fbe34dea12d11047ed646d81  evidence/label-inventory.txt
155fe2af4823bf88c0b6178a7af514d5678f220b98cb18cede85ddc5cf79ebfa  evidence/p3-live-transcript.txt
4721c15076c7a2cf2a02d158b441364021b529f7c016b81656f53751e784fe89  evidence/p5-remediation-verify.txt
```
