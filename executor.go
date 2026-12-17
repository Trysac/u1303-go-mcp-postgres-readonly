package gomcppostgresreadonly

import "context"

// Column describes one column of a table.
type Column struct {
	Name     string `json:"name"`
	DataType string `json:"data_type"`
	Nullable bool   `json:"nullable"`
}

// QueryResult is the capped result of one query; Truncated reports whether
// the row cap stopped iteration early.
type QueryResult struct {
	Columns   []string   `json:"columns"`
	Rows      [][]string `json:"rows"`
	Truncated bool       `json:"truncated"`
}

// Executor is the database access surface used by the Server. The pgx
// implementation is [PgxExecutor]; tests may provide their own.
type Executor interface {
	// ListSchemas returns the non-system schemas visible to the connection.
	ListSchemas(ctx context.Context) ([]string, error)
	// ListTables returns the base tables of one schema.
	ListTables(ctx context.Context, schema string) ([]string, error)
	// DescribeTable returns the columns of one table.
	DescribeTable(ctx context.Context, schema, table string) ([]Column, error)
	// Query runs one already-validated statement under the row and time limits.
	Query(ctx context.Context, sql string) (*QueryResult, error)
}
