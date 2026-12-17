package gomcppostgresreadonly

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestFormatValue(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want string
	}{
		{name: "nil", in: nil, want: "NULL"},
		{name: "string", in: "x", want: "x"},
		{name: "bytes", in: []byte("b"), want: "b"},
		{name: "int", in: 42, want: "42"},
		{name: "float", in: 3.5, want: "3.5"},
		{name: "bool", in: true, want: "true"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatValue(tt.in); got != tt.want {
				t.Fatalf("formatValue(%v) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestMapPgxError(t *testing.T) {
	if got := mapPgxError(nil); got != nil {
		t.Fatalf("mapPgxError(nil) = %v, want nil", got)
	}
	var libErr *Error
	canceled := mapPgxError(&pgconn.PgError{Code: "57014", Message: "canceling statement due to statement timeout"})
	if !errors.As(canceled, &libErr) || libErr.Code != CodeTimeout {
		t.Fatalf("mapPgxError(57014) = %v, want code %s", canceled, CodeTimeout)
	}
	deadline := mapPgxError(context.DeadlineExceeded)
	if !errors.As(deadline, &libErr) || libErr.Code != CodeTimeout {
		t.Fatalf("mapPgxError(DeadlineExceeded) = %v, want code %s", deadline, CodeTimeout)
	}
	other := mapPgxError(errors.New("boom"))
	if !errors.As(other, &libErr) || libErr.Code != CodeQueryFailed {
		t.Fatalf("mapPgxError(other) = %v, want code %s", other, CodeQueryFailed)
	}
	mapped := mapPgxError(NewError(CodeTimeout, "already mapped"))
	if !errors.As(mapped, &libErr) || libErr.Code != CodeTimeout {
		t.Fatalf("mapPgxError must pass mapped errors through, got %v", mapped)
	}
}

func TestNewPgxExecutorInvalidURL(t *testing.T) {
	if _, err := NewPgxExecutor(context.Background(), "://not a url"); err == nil {
		t.Fatal("NewPgxExecutor must reject invalid connection settings")
	}
}

// fakes so the pgx code paths run without a live database.

type fakeConn struct {
	tx  pgx.Tx
	err error
}

func (c *fakeConn) BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	if c.err != nil {
		return nil, c.err
	}
	return c.tx, nil
}

func (c *fakeConn) Close(ctx context.Context) error { return nil }

type fakeTx struct {
	pgx.Tx
	query   func(context.Context, string, ...any) (pgx.Rows, error)
	execErr error
	rolled  bool
}

func (t *fakeTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if t.execErr != nil {
		var tag pgconn.CommandTag
		return tag, t.execErr
	}
	var tag pgconn.CommandTag
	return tag, nil
}

func (t *fakeTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return t.query(ctx, sql, args...)
}

func (t *fakeTx) Rollback(ctx context.Context) error {
	t.rolled = true
	return nil
}

type fakeRows struct {
	pgx.Rows
	cols   []string
	rows   [][]any
	i      int
	valErr error
	err    error
}

func (r *fakeRows) FieldDescriptions() []pgconn.FieldDescription {
	out := make([]pgconn.FieldDescription, len(r.cols))
	for i, c := range r.cols {
		out[i] = pgconn.FieldDescription{Name: c}
	}
	return out
}

func (r *fakeRows) Next() bool {
	if r.i < len(r.rows) {
		r.i++
		return true
	}
	return false
}

func (r *fakeRows) Values() ([]any, error) {
	if r.valErr != nil {
		return nil, r.valErr
	}
	return r.rows[r.i-1], nil
}

func (r *fakeRows) Scan(dest ...any) error {
	row := r.rows[r.i-1]
	for i := range dest {
		p, ok := dest[i].(*string)
		if !ok {
			return errors.New("unsupported scan target")
		}
		*p, _ = row[i].(string)
	}
	return nil
}

func (r *fakeRows) Err() error { return r.err }

func (r *fakeRows) Close() {}

func newFakeExecutor(tx *fakeTx) *PgxExecutor {
	return &PgxExecutor{conn: &fakeConn{tx: tx}, MaxRows: DefaultMaxRows, Timeout: DefaultQueryTimeout}
}

func TestPgxQueryRowCap(t *testing.T) {
	rows := &fakeRows{cols: []string{"g"}, rows: [][]any{{"1"}, {"2"}, {"3"}, {"4"}}}
	tx := &fakeTx{query: func(context.Context, string, ...any) (pgx.Rows, error) { return rows, nil }}
	e := newFakeExecutor(tx)
	e.MaxRows = 3
	res, err := e.Query(context.Background(), "SELECT g")
	if err != nil {
		t.Fatalf("Query error = %v", err)
	}
	if len(res.Rows) != 3 || !res.Truncated || res.Columns[0] != "g" {
		t.Fatalf("result = %+v, want 3 truncated rows", res)
	}
	if !tx.rolled {
		t.Fatal("the READ ONLY transaction must roll back")
	}
}

func TestPgxQueryErrors(t *testing.T) {
	tests := []struct {
		name string
		conn *fakeConn
		tx   *fakeTx
		code string
	}{
		{
			name: "begin fails",
			conn: &fakeConn{err: errors.New("begin failed")},
			tx:   &fakeTx{},
			code: CodeQueryFailed,
		},
		{
			name: "set local fails",
			conn: &fakeConn{},
			tx:   &fakeTx{execErr: errors.New("set failed")},
			code: CodeQueryFailed,
		},
		{
			name: "query fails",
			conn: &fakeConn{},
			tx: &fakeTx{query: func(context.Context, string, ...any) (pgx.Rows, error) {
				return nil, errors.New("query failed")
			}},
			code: CodeQueryFailed,
		},
		{
			name: "value scan fails",
			conn: &fakeConn{},
			tx: &fakeTx{query: func(context.Context, string, ...any) (pgx.Rows, error) {
				return &fakeRows{cols: []string{"a"}, rows: [][]any{{"1"}}, valErr: errors.New("bad value")}, nil
			}},
			code: CodeQueryFailed,
		},
		{
			name: "rows error",
			conn: &fakeConn{},
			tx: &fakeTx{query: func(context.Context, string, ...any) (pgx.Rows, error) {
				return &fakeRows{cols: []string{"a"}, rows: [][]any{{"1"}}, err: errors.New("rows failed")}, nil
			}},
			code: CodeQueryFailed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.conn.tx = tt.tx
			e := &PgxExecutor{conn: tt.conn, MaxRows: DefaultMaxRows, Timeout: DefaultQueryTimeout}
			_, err := e.Query(context.Background(), "SELECT 1")
			var libErr *Error
			if !errors.As(err, &libErr) || libErr.Code != tt.code {
				t.Fatalf("Query error = %v, want code %s", err, tt.code)
			}
		})
	}
}

func TestPgxListSchemas(t *testing.T) {
	tx := &fakeTx{query: func(context.Context, string, ...any) (pgx.Rows, error) {
		return &fakeRows{cols: []string{"schema_name"}, rows: [][]any{{"public"}, {"sales"}}}, nil
	}}
	e := newFakeExecutor(tx)
	schemas, err := e.ListSchemas(context.Background())
	if err != nil {
		t.Fatalf("ListSchemas error = %v", err)
	}
	if len(schemas) != 2 || schemas[0] != "public" || schemas[1] != "sales" {
		t.Fatalf("schemas = %v", schemas)
	}
}

func TestPgxListTables(t *testing.T) {
	tx := &fakeTx{query: func(_ context.Context, _ string, args ...any) (pgx.Rows, error) {
		if len(args) != 1 || args[0] != "public" {
			return nil, errors.New("missing schema argument")
		}
		return &fakeRows{cols: []string{"table_name"}, rows: [][]any{{"users"}}}, nil
	}}
	e := newFakeExecutor(tx)
	tables, err := e.ListTables(context.Background(), "public")
	if err != nil {
		t.Fatalf("ListTables error = %v", err)
	}
	if len(tables) != 1 || tables[0] != "users" {
		t.Fatalf("tables = %v", tables)
	}
}

func TestPgxDescribeTable(t *testing.T) {
	tx := &fakeTx{query: func(_ context.Context, _ string, args ...any) (pgx.Rows, error) {
		if len(args) != 2 {
			return nil, errors.New("missing arguments")
		}
		return &fakeRows{cols: []string{"column_name", "data_type", "is_nullable"}, rows: [][]any{{"id", "integer", "NO"}}}, nil
	}}
	e := newFakeExecutor(tx)
	columns, err := e.DescribeTable(context.Background(), "public", "users")
	if err != nil {
		t.Fatalf("DescribeTable error = %v", err)
	}
	if len(columns) != 1 || columns[0].Name != "id" || columns[0].DataType != "integer" || columns[0].Nullable {
		t.Fatalf("columns = %+v", columns)
	}
}

func TestPgxMetadataErrors(t *testing.T) {
	e := newFakeExecutor(&fakeTx{query: func(context.Context, string, ...any) (pgx.Rows, error) {
		return nil, errors.New("connection closed")
	}})
	if _, err := e.ListSchemas(context.Background()); err == nil {
		t.Fatal("ListSchemas must report errors")
	}
	if _, err := e.ListTables(context.Background(), "public"); err == nil {
		t.Fatal("ListTables must report errors")
	}
	if _, err := e.DescribeTable(context.Background(), "public", "users"); err == nil {
		t.Fatal("DescribeTable must report errors")
	}
}

func TestPgxDefaults(t *testing.T) {
	e := &PgxExecutor{}
	if e.maxRows() != DefaultMaxRows {
		t.Fatalf("maxRows = %d, want %d", e.maxRows(), DefaultMaxRows)
	}
	if e.timeout() != DefaultQueryTimeout {
		t.Fatalf("timeout = %v, want %v", e.timeout(), DefaultQueryTimeout)
	}
	e.Close() // must not panic with a nil connection
}
