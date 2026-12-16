// Package gomcppostgresreadonly is a small, dependency-free Go library: Read-only MCP server for PostgreSQL: schema allowlist, SELECT-only queries with a function allowlist, row and time limits, and a JSON audit log
//
// The public API is every exported identifier of this root package. Functions are pure: they do
// no I/O, keep no global mutable state and report invalid input through returned errors.
package gomcppostgresreadonly
