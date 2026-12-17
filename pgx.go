package gomcppostgresreadonly

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DefaultMaxRows is the row cap applied when MaxRows is not set.
const DefaultMaxRows = 100

// DefaultQueryTimeout bounds every statement when Timeout is not set.
const DefaultQueryTimeout = 5 * time.Second

// dbConn is the connection surface PgxExecutor needs; *pgx.Conn satisfies
// it and tests may provide their own implementation.
type dbConn interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
	Close(ctx context.Context) error
}

// PgxExecutor runs the tools against PostgreSQL through pgx. Every statement
// runs inside a READ ONLY transaction with a statement timeout and a row cap.
type PgxExecutor struct {
	conn dbConn
	// MaxRows caps the number of rows returned by Query.
	MaxRows int
	// Timeout bounds every statement.
	Timeout time.Duration
}

// NewPgxExecutor connects to the PostgreSQL database at url (a libpq
// connection string or URL).
func NewPgxExecutor(ctx context.Context, url string) (*PgxExecutor, error) {
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return nil, NewError(CodeConnect, "invalid PostgreSQL connection settings")
	}
	return &PgxExecutor{conn: conn, MaxRows: DefaultMaxRows, Timeout: DefaultQueryTimeout}, nil
}

// Close releases the connection.
func (e *PgxExecutor) Close() {
	if e.conn != nil {
		_ = e.conn.Close(context.Background())
	}
}

func (e *PgxExecutor) maxRows() int {
	if e.MaxRows > 0 {
		return e.MaxRows
	}
	return DefaultMaxRows
}

func (e *PgxExecutor) timeout() time.Duration {
	if e.Timeout > 0 {
		return e.Timeout
	}
	return DefaultQueryTimeout
}

// readOnly runs fn inside a READ ONLY transaction with a statement timeout;
// nothing is ever committed.
func (e *PgxExecutor) readOnly(ctx context.Context, fn func(context.Context, pgx.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, e.timeout())
	defer cancel()
	tx, err := e.conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return mapPgxError(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = $1", e.timeout().Milliseconds()); err != nil {
		return mapPgxError(err)
	}
	return mapPgxError(fn(ctx, tx))
}

// Query runs one statement and returns at most MaxRows rows.
func (e *PgxExecutor) Query(ctx context.Context, sql string) (*QueryResult, error) {
	var out *QueryResult
	err := e.readOnly(ctx, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, sql)
		if err != nil {
			return err
		}
		defer rows.Close()
		descs := rows.FieldDescriptions()
		columns := make([]string, len(descs))
		for i, d := range descs {
			columns[i] = d.Name
		}
		res := &QueryResult{Columns: columns, Rows: [][]string{}}
		for rows.Next() {
			values, err := rows.Values()
			if err != nil {
				return err
			}
			row := make([]string, len(values))
			for i, v := range values {
				row[i] = formatValue(v)
			}
			res.Rows = append(res.Rows, row)
			if len(res.Rows) >= e.maxRows() {
				res.Truncated = true
				break
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		out = res
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListSchemas returns the non-system schemas visible to the connection.
func (e *PgxExecutor) ListSchemas(ctx context.Context) ([]string, error) {
	out := []string{}
	err := e.readOnly(ctx, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT schema_name FROM information_schema.schemata WHERE schema_name NOT LIKE 'pg\\_%' ESCAPE '\\' AND schema_name <> 'information_schema' ORDER BY schema_name")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			out = append(out, name)
		}
		return rows.Err()
	})
	return out, mapPgxError(err)
}

// ListTables returns the base tables of one schema.
func (e *PgxExecutor) ListTables(ctx context.Context, schema string) ([]string, error) {
	out := []string{}
	err := e.readOnly(ctx, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT table_name FROM information_schema.tables WHERE table_schema = $1 AND table_type = 'BASE TABLE' ORDER BY table_name", schema)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			out = append(out, name)
		}
		return rows.Err()
	})
	return out, mapPgxError(err)
}

// DescribeTable returns the columns of one table.
func (e *PgxExecutor) DescribeTable(ctx context.Context, schema, table string) ([]Column, error) {
	out := []Column{}
	err := e.readOnly(ctx, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT column_name, data_type, is_nullable FROM information_schema.columns WHERE table_schema = $1 AND table_name = $2 ORDER BY ordinal_position", schema, table)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name, dataType, isNullable string
			if err := rows.Scan(&name, &dataType, &isNullable); err != nil {
				return err
			}
			out = append(out, Column{Name: name, DataType: dataType, Nullable: isNullable == "YES"})
		}
		return rows.Err()
	})
	return out, mapPgxError(err)
}

// mapPgxError converts pgx and PostgreSQL errors to the library's typed
// error; already-mapped errors pass through unchanged.
func mapPgxError(err error) error {
	if err == nil {
		return nil
	}
	var libErr *Error
	if errors.As(err, &libErr) {
		return libErr
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "57014" {
		return NewError(CodeTimeout, "statement was canceled by the statement timeout")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return NewError(CodeTimeout, "query exceeded the time limit")
	}
	return NewError(CodeQueryFailed, err.Error())
}

// formatValue renders one scanned value as text.
func formatValue(v any) string {
	switch t := v.(type) {
	case nil:
		return "NULL"
	case string:
		return t
	case []byte:
		return string(t)
	default:
		return fmt.Sprintf("%v", t)
	}
}
