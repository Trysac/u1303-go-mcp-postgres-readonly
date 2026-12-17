# Security notes

## Threat model

`github.com/Trysac/u1303-go-mcp-postgres-readonly` connects to PostgreSQL through
`pgx` and exposes four MCP tools over stdio. The caller supplies the connection
string in `POSTGRES_URL`; the process runs with whatever database role that
string names.

### Defended

- **Writes through the query tool**: every statement is parsed with `pg_query`
  and must be a single plain `SELECT`. `INSERT`, `UPDATE`, `DELETE`, DDL, `COPY`,
  multiple statements, `SELECT INTO`, data-modifying CTEs and statements using
  functions outside the pure-function allowlist are refused before execution.
- **Tables outside the allowlist**: every table reference must be
  schema-qualified and its schema must be in the policy passed to
  `NewPolicy`. Unqualified table names are rejected because the effective schema
  cannot be verified before execution.
- **Function allowlist**: only pure functions named in the configurable allowlist,
  such as `lower`, `count`, `coalesce` and `now`, are accepted.
- **Execution limits**: accepted queries run inside a `READ ONLY` transaction
  with `statement_timeout` and a row cap, so a parser gap cannot turn into a
  write and runaway queries or result sets are bounded.
- **Audit leakage**: audit lines contain time, tool name, a hash of the
  normalized SQL, row count, duration and verdict. They do not contain SQL text
  or row data.

### Not defended

- **Database privileges**: the server does not create roles or grants. If the
  connection string names a role with write privileges, those privileges still
  exist outside this server; the `READ ONLY` transaction is the runtime guard.
- **Transport security**: TLS and certificate verification depend on the libpq
  connection string and the PostgreSQL server configuration. The server does not
  force TLS.
- **Row confidentiality**: rows returned by an allowed query are returned to the
  MCP client in full. There is no per-column masking or redaction.
- **Host and process compromise**: a compromised binary, a malicious operator or
  an attacker who can read the process environment can read `POSTGRES_URL` and
  the audit stream. Audit integrity is limited to the trust placed in stdout.
- **Query cost**: `statement_timeout` and the row cap bound execution time and
  rows returned, but they do not make every allowed query cheap.
- **Allowlist completeness**: the pure-function allowlist is small by design and
  rejects valid read-only functions that are not listed.

## Publishing

Releases are git tags served through the Go module proxy and checksum database. No registry token
is stored in the repository.

To report a vulnerability, see [SECURITY.md](../SECURITY.md).
