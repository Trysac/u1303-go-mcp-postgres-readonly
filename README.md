# go-mcp-postgres-readonly

Read-only [Model Context Protocol](https://modelcontextprotocol.io) server for PostgreSQL.
Teams that let an MCP client browse a PostgreSQL database want it to read, never
write: this server parses every statement, accepts only SELECT over allowlisted
schemas and allowlisted pure functions, runs it inside a read-only transaction
with row and time limits, and writes one JSON audit line per call.

## Features

- Tools `list_schemas`, `list_tables`, `describe_table` and `query` over MCP stdio
  (newline-delimited JSON-RPC, protocol version `2024-11-05`).
- Only plain `SELECT` statements are accepted. `INSERT`, `UPDATE`, `DELETE`, DDL,
  `COPY`, multiple statements, `SELECT INTO`, data-modifying CTEs and any function
  not on the configurable allowlist of pure functions (for example `lower`,
  `count`, `coalesce`, `now`) are refused before execution.
- Queries outside the allowlisted schemas are rejected. Unqualified table names
  are rejected too, because the effective schema cannot be verified before
  execution.
- Every query runs in a `READ ONLY` transaction with `statement_timeout` and a
  row cap.
- Every call writes one JSON audit line (time, tool, normalized SQL hash, rows,
  duration, verdict) without row data.

## Install

```
go get github.com/Trysac/u1303-go-mcp-postgres-readonly
```

## Usage

```go
policy := gomcppostgresreadonly.NewPolicy([]string{"public"})
exec, err := gomcppostgresreadonly.NewPgxExecutor(ctx, os.Getenv("POSTGRES_URL"))
if err != nil { log.Fatal(err) }
defer exec.Close()
audit := gomcppostgresreadonly.NewAuditLog(os.Stdout)
server := gomcppostgresreadonly.NewServer(exec, policy, audit)
if err := server.Serve(ctx, os.Stdin, os.Stdout); err != nil { log.Fatal(err) }
```

Point any MCP stdio client at the resulting binary; `POSTGRES_URL` is a standard
libpq connection string.

## How to verify

```
go run ./scripts/check
go test -cover .
POSTGRES_URL="postgres://localhost:5432/appdb" go test -run TestPostgresIntegration -v .
```

The parser, policy, server and audit tests run always and offline. The
PostgreSQL integration test runs only when `POSTGRES_URL` is set and skips with a
visible warning otherwise.

## Security

Enforcement is layered: the statement is parsed with `pg_query` and must be a
single plain `SELECT` whose table references are schema-qualified and allowlisted
and whose functions are on the pure-function allowlist; execution then happens
inside a `READ ONLY` transaction with a statement timeout and a row cap, so even
a parser gap cannot turn into a write. Audit lines contain a hash of the
normalized SQL, never SQL text or row data. See [docs/SECURITY.md](docs/SECURITY.md)
for the threat model.

## License

MIT
