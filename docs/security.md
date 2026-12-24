---
title: Security
sort_rank: 9
---
# Security

This page is an operator's guide to running `postgres_exporter` with a
hardened posture. It focuses on the decisions that affect security — where
credentials live, who can reach the exporter's endpoints, how the database
channel is protected, and how slow or unreachable targets are bounded — and
cross-links to the dedicated pages for details:

- [Secrets](secrets.md) — credential delivery options and protecting the
  exporter's own HTTP endpoint.
- [Connecting to PostgreSQL](connecting.md) — DSNs, timeouts, and the
  connection-timeout interaction with scrapes.
- [Database Permissions](database-permissions.md) — the SQL grants the
  exporter actually needs.
- [Reporting a security issue](../SECURITY.md).

## Threat surface

Four trust boundaries matter for this exporter:

1. **Database credentials at rest** — how the DSN reaches the process
   (environment, files, argv).
2. **The exporter's HTTP endpoint** — anything that can reach it can scrape
   metrics, drive `/probe` against arbitrary targets, trigger config
   reloads, and (if enabled) read pprof profiles.
3. **The database channel** — whether traffic between exporter and server is
   encrypted and whether the server is authenticated.
4. **Slow or unreachable targets** — how long a scrape of a dead host can
   pin a request slot, and what stops that being an exhaustion vector.

## Credentials

The exporter resolves credentials in the order documented in
[Secrets](secrets.md). The security-relevant properties:

- Username and password deliberately have **no command-line flags** — argv is
  world-readable via `/proc/<pid>/cmdline` on Linux.
- Environment variables (`DATA_SOURCE_PASS`, …) are readable by anything
  that can read the process environment; prefer
  `--datasource.user-file`/`--datasource.pass-file`.
- Secret-bearing files should be `0600`, owned by the exporter's user. The
  exporter logs a warning if a secret file is group- or world-readable; it
  never logs the file's contents.
- DSNs are redacted (password replaced with `******`) in all error paths and
  logs.

## The exporter's HTTP endpoint

By default the exporter listens on `:9187` and serves unauthenticated HTTP.
Endpoints: `/metrics`, `/-/reload`, `/probe` (multi-target mode), and
`/debug/pprof/*` (only with `--web.enable-pprof`).

- **Bind narrowly.** If Prometheus scrapes from the same host, bind to
  `127.0.0.1:9187` or use systemd socket activation
  (`--web.systemd-socket`). Avoid binding on interfaces reachable by
  untrusted networks.
- **Authenticate if exposed.** `--web.config.file` enables TLS and/or basic
  auth (including on a Unix socket) and protects **all** endpoints —
  `/metrics`, `/probe`, `/-/reload`, and the debug endpoints — not just
  telemetry.
- **Treat `/probe` as a connection proxy.** In multi-target mode the
  *client* chooses which database the exporter connects to. Do not expose it
  to untrusted networks; prefer an authenticated endpoint
  (`--web.config.file`) and network-level restriction.
- **Keep pprof off.** `--web.enable-pprof` is off by default; enable it only
  for debugging, and only behind endpoint authentication.
  `/debug/pprof/cmdline` echoes the process command line verbatim.
- **`/-/reload`** re-reads the config file on request. It is bounded by
  `--web.max-requests` like the scrape paths, but requires authentication
  (via `--web.config.file`) to be exposed at all.

## The database channel

Set `sslmode` explicitly in every DSN and auth module. The values that
matter:

| `sslmode` | Channel encrypted | Server certificate verified |
|---|---|---|
| `disable` | no | — |
| `require` | yes | **no** |
| `verify-ca` | yes | CA chain, not hostname |
| `verify-full` | yes | CA chain **and** hostname |

`require` encrypts but does not authenticate the server — a MITM can
terminate the TLS layer. For anything beyond localhost, use `verify-full`
(with the CA deployed where the exporter can find it, e.g. system trust
store or `sslrootcert`). Note the driver's default is `require`, and
`sslmode` may also be forced through an auth module's `options`.

Also set `connect_timeout` (seconds) in every DSN. It bounds TCP connect
**and** the TLS handshake; without it, connecting to a black-holed address
waits for the OS-level TCP timeout (minutes). See
[Connecting](connecting.md#connection-timeout).

## Bounding slow targets

Three mechanisms interact:

- `--collection-timeout` (default `1m`) bounds a whole scrape, including
  connection establishment, and every query. A target that cannot be
  connected to within the timeout yields `pg_up 0` and failed scrape
  metrics, not a hung request. Keep it comfortably below Prometheus's
  `scrape_timeout`.
- `--web.max-requests` (default `40`) caps concurrent scrapes per endpoint
  (`/metrics`, `/probe`, `/-/reload`); excess requests get an immediate
  HTTP 503. `0` disables the cap.
- A request holds its slot for the full collection timeout. Sustained
  scrapes of unreachable targets can therefore temporarily occupy all
  slots — keep `--web.max-requests` at a sane value and set
  `connect_timeout` in DSNs so dead targets fail fast.

## Baselines

### Single-target sidecar (recommended)

```bash
postgres_exporter \
  --datasource.uri="mydb.internal:5432/postgres?sslmode=verify-full&connect_timeout=5" \
  --datasource.user-file=/etc/postgres_exporter/user \
  --datasource.pass-file=/etc/postgres_exporter/pass \
  --web.listen-address=127.0.0.1:9187 \
  --collection-timeout=30s
```

with `/etc/postgres_exporter/user` and `pass` owned by the exporter user and
mode `0600`. If Prometheus runs off-host, switch to `--web.config.file` with
TLS + basic auth instead of the loopback bind.

### Multi-target (`/probe`)

Auth module with explicit TLS and timeout options:

```yaml
auth_modules:
  prod:
    type: userpass
    userpass:
      username: postgres_exporter
      password: <from file: use pass-file instead where possible>
    options:
      sslmode: verify-full
      connect_timeout: "5"
```

plus `--web.config.file` authentication on the exporter's endpoint, since
`/probe` lets clients direct connections.

## Hardening checklist

- [ ] Credentials in files (`--datasource.*-file`), owned by the exporter
      user, mode `0600` — not environment variables, not argv.
- [ ] `sslmode=verify-full` (or at minimum `require`) in every DSN and auth
      module; never `disable` off-localhost.
- [ ] `connect_timeout` set in every DSN and auth module.
- [ ] Exporter endpoint bound to loopback, or behind `--web.config.file`
      TLS/basic auth. `/probe` never unauthenticated.
- [ ] `--web.enable-pprof` left off.
- [ ] `--collection-timeout` below Prometheus `scrape_timeout`;
      `--web.max-requests` left capped (default `40`).
- [ ] Database user restricted to monitoring grants — see
      [Database Permissions](database-permissions.md).
- [ ] Watch the exporter's own logs at startup: world-readable secret files
      and other configuration problems produce warnings there.
