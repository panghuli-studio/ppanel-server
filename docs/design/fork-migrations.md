# Fork database migrations

The upstream and fork schema changes use golang-migrate v4 with separate sources and version tables:

| Track | Embedded source | Version table |
| --- | --- | --- |
| Upstream | `internal/app/migration/schema/database/<dialect>/` | `schema_migrations` (or the DSN's existing override) |
| Fork | `internal/app/migration/schema/fork_migrations/<dialect>/` | `schema_migrations_fork` |

`schema.Up` repairs historical numbering collisions, applies upstream migrations, then applies fork migrations. Each track uses the library's database locking and version handling. A second call reports `ErrNoChange` when both tracks are current. Fork-only changes must remain in the fork source rather than taking numbers from the upstream sequence.

The first fork migration adds `servers.target_version` idempotently. It replaces the historical fork `03024_server_target_version` file; upstream `03024_order_payment_session` retains its canonical name and number. A historical fork database at version 3024 or later may lack `order.payment_session`. Before advancing the upstream track, the compatibility repair probes that column and applies the upstream SQL if it is absent, without rewinding or changing the recorded version. The existing repair for the earlier 03000 entitlement collision remains in place. Dirty databases are not repaired automatically.

The upgrade tests cover fresh databases, a fork database at 3024, a fork database advanced past 3024 without the payment migration, and an upstream database at 3024, on MySQL, MariaDB and PostgreSQL. All paths must retain node target versions, payment sessions and listener fields, and keep independent version counters.

This change adds columns and a migration version table. Reverting application code does not require dropping either; do not run the fork down migration as part of an application rollback because older fork binaries also use `target_version`. Deployment and changes to live databases are separate operations.
