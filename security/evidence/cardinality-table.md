# Label Cardinality Table (SD area)
# Generated 2025-12-23 from label-inventory.txt + config.DefaultCollectorConfig().
# "Bound" = the natural maximum number of distinct label-value combinations.

## Default-ON collectors

| Collector | Labels | Bound | Notes |
|---|---|---|---|
| stat_database | datid, datname | # databases | |
| database | datname | # databases | size/allowconn metrics |
| locks | datname, mode | # databases × ~10 lock modes | fixed enum for mode |
| replication | (per-replication row) | # replication slots/peers | |
| replication_slots | slot_name, database, slot_type, wal_status | # slots × small enums | |
| roles | rolname | # roles | username enumeration (documented) |
| settings | name | ~300 server GUCs | fixed catalog |
| stat_activity | datname, state, usename, application_name, backend_type, wait_event_type, wait_event | ≤ max_connections × states | largest per-row set; bounded by max_connections |
| stat_archiver | — | 1 | |
| stat_bgwriter | — | 1 | |
| stat_replication | application_name, client_addr, state, slot_name, pid | # standbys | |
| stat_user_tables | datname, schemaname, relname | **# tables (largest default cardinality)** | 100k+ on large DBs |
| stat_progress_vacuum | datname, relname, phase | # active vacuums × phases | transient |
| statio_user_tables | datname, schemaname, relname | # tables | |
| version | version, short_version | 1 | |
| wal | — | 1 | |
| exporter (legacy) | server fingerprint, filename/hashsum (queries file) | # DSNs | DSN fingerprint, no creds |

## Default-OFF collectors (opt-in)

| Collector | Labels | Bound |
|---|---|---|
| stat_statements | user, datname, queryid (+ query text when include_query) | limit flag (default 100) × query_length (120 chars) |
| statio_user_indexes | datname, schemaname, relname, indexrelname | # indexes |
| stat_io | backend_type, object, context | small enum cross-product |
| process_idle | state, application_name | # idle backends |
| long_running_transactions | datname, usename? | # long txs (threshold-gated) |
| database_wraparound | datname | # databases |
| buffercache_summary | datname | # databases |
| stat_activity_autovacuum | datname, schemaname, relname | # autovacuum targets |
| stat_walreceiver | upstream_host, slot_name, status | 1/few |
| postmaster / checkpointer / xlog_location | — | 1 |
| aurora_* (all) | server_id, aws_region, etc. | Aurora fleet size |

## Assessment
- No unbounded label sources in default configuration: every set is bounded by
  a database object count (tables being the practical maximum) or a fixed enum.
- The only text-valued label (`stat_statements.query`) is opt-in and bounded
  by `--collector.stat_statements.limit` (default 100) — see SRP-SE-001.
- Prometheus-server memory impact from high table counts is a documented
  operational concern, not a defect: mitigation is collector opt-out
  (`--no-collector.stat_user_tables`) per deployment.
- /probe mode: each request is single-target; no per-request label fan-out
  beyond the target's own object counts.
