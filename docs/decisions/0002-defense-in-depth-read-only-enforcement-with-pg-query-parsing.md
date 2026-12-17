# Defense-in-depth read-only enforcement with pg_query parsing

Status: accepted (generated, pending human review)

## Context

MCP clients browsing a PostgreSQL database must never be able to write. String matching on SQL text is bypassable (comments, nested statements, CTEs), and relying only on the database to refuse writes gives no pre-execution verdict and no usable audit signal.

## Decision

Parse every statement with pg_query_go and enforce, before execution: exactly one statement, a plain SelectStmt, a schema allowlist on every RangeVar (unqualified references are rejected because the effective schema cannot be verified), a configurable allowlist of pure functions on every FuncCall/Aggref/WindowFunc, and a deny set of write/DDL statement nodes anywhere in the tree (covering SELECT INTO and data-modifying CTEs). As a second layer, all execution goes through pgx in a READ ONLY transaction with SET LOCAL statement_timeout and a row cap. Every call writes one JSON audit line with a hash of the normalized SQL, never row data.

## Consequences

pgx/v5 and pg_query_go/v5 (cgo) are runtime dependencies. Unqualified table names are refused even when they would resolve to an allowed schema; functions not on the allowlist are refused even when pure, so the allowlist is configuration. The parser tests run always and offline; only the pgx layer needs a live database, gated on POSTGRES_URL.
