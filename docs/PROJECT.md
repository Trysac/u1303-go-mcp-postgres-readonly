# Project record

## Objective

Read-only MCP server for PostgreSQL: schema allowlist, SELECT-only queries with a
function allowlist, row and time limits, and a JSON audit log.

## Scope

- In scope: the public API documented in [README.md](../README.md), namely the
  `list_schemas`, `list_tables`, `describe_table` and `query` tools over MCP
  stdio; parsing and rejection of statements outside the read-only policy;
  schema-qualified table references checked against the schema allowlist;
  functions checked against the configurable pure-function allowlist;
  execution in a `READ ONLY` transaction with `statement_timeout` and a row cap;
  and one JSON audit line per call without row data.
- In scope: parser, policy, server and audit tests that run offline, plus a
  PostgreSQL integration test that runs only when `POSTGRES_URL` is set and
  skips with a visible warning otherwise.
- Out of scope: writes of any kind, DDL, `COPY`, multiple statements,
  `SELECT INTO`, data-modifying CTEs, unqualified table names, and functions
  outside the pure-function allowlist.
- Out of scope: row data in audit lines, per-column masking, creation or
  management of PostgreSQL roles and grants, and forcing transport security on
  the database connection.

## Timeline

| Date | Event |
|---|---|
| 2026 | Repository created from the factory utility template. |

## Effort metrics

Measured values only; a value that has not been measured stays "pending measurement".

| Metric | Value |
|---|---|
| Tokens (input / output) | 1161833 / 892047 |
| Hours (human) | pending measurement |
| Cost (USD) | 3.0151 |

## Factory run u1303 (measured from API usage)

| Date (UTC) | Phase | Model | Batch | Input | Output | Cache write | Cache read | Cost (USD) |
|---|---|---|---|---|---|---|---|---|
| 2026-12-15 | generation | deepseek-v4.1-flash-1017 | yes | 3973 | 0 | 0 | 0 | 0.0012 |
| 2026-12-15 | generation | deepseek-v4.1-flash-1017 | yes | 3973 | 0 | 0 | 0 | 0.0012 |
| 2026-12-15 | generation | deepseek-v4.1-flash-1017 | yes | 3973 | 0 | 0 | 0 | 0.0012 |
| 2026-12-15 | generation | deepseek-v4.1-flash-1017 | yes | 0 | 128000 | 0 | 0 | 0.1536 |
| 2026-12-15 | generation | deepseek-v4.1-flash-1017 | yes | 0 | 128000 | 0 | 0 | 0.1536 |
| 2026-12-15 | generation | deepseek-v4.1-flash-1017 | yes | 0 | 128000 | 0 | 0 | 0.1536 |
| 2026-12-15 | generation | deepseek-v4.1-flash-1017 | yes | 3973 | 33676 | 0 | 0 | 0.0416 |
| 2026-12-15 | generation | deepseek-v4.1-flash-1017 | yes | 4059 | 16952 | 0 | 0 | 0.0216 |
| 2026-12-15 | generation | deepseek-v4.1-flash-1017 | yes | 4100 | 48406 | 0 | 0 | 0.0593 |
| 2026-12-16 | generation | glm-5.3 | yes | 4145 | 0 | 0 | 0 | 0.0058 |
| 2026-12-16 | generation | glm-5.3 | yes | 4145 | 0 | 0 | 0 | 0.0058 |
| 2026-12-16 | generation | glm-5.3 | yes | 4145 | 0 | 0 | 0 | 0.0058 |
| 2026-12-16 | generation | glm-5.3 | yes | 4145 | 0 | 0 | 0 | 0.0058 |
| 2026-12-16 | generation | glm-5.3 | yes | 4145 | 0 | 0 | 0 | 0.0058 |
| 2026-12-16 | generation | glm-5.3 | yes | 4145 | 0 | 0 | 0 | 0.0058 |
| 2026-12-16 | generation | glm-5.3 | yes | 4134 | 112163 | 0 | 0 | 0.4993 |
| 2026-12-16 | generation | glm-5.3 | yes | 38 | 128000 | 0 | 4096 | 0.5643 |
| 2026-12-16 | generation | glm-5.3 | yes | 4134 | 75358 | 0 | 0 | 0.3374 |
| 2026-12-16 | generation | glm-5.3 | yes | 2790 | 63345 | 0 | 1344 | 0.2830 |
| 2026-12-16 | fix-1 | glm-5.3 | no | 107316 | 6300 | 0 | 291008 | 0.2536 |
| 2026-12-16 | fix-2 | glm-5.3 | no | 90911 | 8194 | 0 | 313024 | 0.2447 |
| 2026-12-16 | fix-3 | glm-5.3 | no | 69674 | 11343 | 0 | 220288 | 0.2047 |
| 2026-12-17 | audit | deepseek-v4.1-flash-1017 | no | 0 | 0 | 0 | 0 | 0.0000 |
| 2026-12-17 | threat-model | deepseek-v4.1-flash-1017 | no | 0 | 0 | 0 | 0 | 0.0000 |
| 2026-12-17 | docs | deepseek-v4.1-flash-1017 | no | 4155 | 4310 | 0 | 0 | 0.0064 |

Total: $3.0151. Prices: huawei line, as measured by its adapter. Providers serve the current version of each model id, so the date tells which version answered; versions, launch stages and price sources per line are in the factory's model register (docs/MODELS.md).

### Run summary

| Field | Value |
|---|---|
| Configuration | config-1 |
| Generation model | glm-5.3 |
| Generation effort | low |
| Fix rounds | 0 |
| Elapsed (queue to ready) | 2775.2 min |

| Round | Gate results |
|---|---|
| 0 | format failed, format ok, vet ok, security ok, semgrep ok, tests ok, docs ok, secrets ok, vulnerabilities ok, osv ok, format ok, vet ok, security ok, semgrep ok, tests ok, docs ok, secrets ok, vulnerabilities ok, osv ok, format ok, vet ok, security ok, semgrep ok, tests ok, docs ok, secrets ok, vulnerabilities ok, osv ok |
| 1 | format ok, vet ok, security ok, semgrep ok, tests failed |
| 2 | format ok, vet failed |
| 3 | format ok, vet failed |
| 4 | run by hand on 2026-12-26, on Linux: every gate ok |
