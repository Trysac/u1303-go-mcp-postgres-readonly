# Testing

## Running

```sh
go test -cover .          # tests with coverage summary
go run ./scripts/check    # every gate, as CI and the factory run it
POSTGRES_URL="postgres://localhost:5432/appdb" go test -run TestPostgresIntegration -v .
```

## Policy

- Statement coverage of the library (every package except `scripts/`) must stay at or above 80 %;
  the gate fails below it.
- Unit tests live in package `gomcppostgresreadonly_test` and exercise the public API only. They assert
  return values, returned errors (`errors.Is`) and their messages.
- Table-driven tests with `t.Run` subtests cover each accepted and refused statement class: plain
  `SELECT`, `INSERT`, `UPDATE`, `DELETE`, DDL, `COPY`, multiple statements, `SELECT INTO`, data-modifying
  CTEs, unqualified table names, tables outside the allowlisted schemas and functions outside the
  pure-function allowlist.
- Parser, policy, server and audit tests run always and offline. No test calls a live model or a remote
  service.
- The PostgreSQL integration test runs only when `POSTGRES_URL` is set. Without it the test skips with a
  visible warning, so the offline gate passes.
- The MCP stdio session is replayed against a recorded inspector session kept under `testdata/`.
- The race detector runs whenever cgo and a C compiler are available; the gate prints why when it has
  to run without it.
- Each bug fix starts with a failing test that reproduces it.
- Unit tests are deterministic: no network, no wall clock, no dependence on test order.

## Layout

`<file>_test.go` sits next to the file it tests. Fixtures and the recorded inspector session go in
`testdata/`.
