package gomcppostgresreadonly_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	gomcppostgresreadonly "github.com/Trysac/u1303-go-mcp-postgres-readonly"
)

// TestPostgresIntegration runs against a live PostgreSQL database when the
// POSTGRES_URL environment variable is set, and skips with a visible warning
// otherwise so the local gates pass offline.
func TestPostgresIntegration(t *testing.T) {
	url := os.Getenv("POSTGRES_URL")
	if url == "" {
		t.Skip("POSTGRES_URL is not set: skipping live PostgreSQL integration test (warning: this tier needs a reachable database)")
	}
	ctx := context.Background()
	exec, err := gomcppostgresreadonly.NewPgxExecutor(ctx, url)
	if err != nil {
		t.Fatalf("NewPgxExecutor: %v", err)
	}
	defer exec.Close()

	res, err := exec.Query(ctx, "SELECT 1 AS one")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(res.Rows) != 1 || res.Rows[0][0] != "1" || res.Columns[0] != "one" {
		t.Fatalf("Query result = %+v", res)
	}

	exec.MaxRows = 3
	capped, err := exec.Query(ctx, "SELECT g FROM generate_series(1, 10) AS g")
	if err != nil {
		t.Fatalf("Query with row cap: %v", err)
	}
	if len(capped.Rows) != 3 || !capped.Truncated {
		t.Fatalf("row cap result = %+v, want 3 truncated rows", capped)
	}

	exec.Timeout = 200 * time.Millisecond
	_, err = exec.Query(ctx, "SELECT pg_sleep(2)")
	var timeoutErr *gomcppostgresreadonly.Error
	if !errors.As(err, &timeoutErr) || timeoutErr.Code != "timeout" {
		t.Fatalf("timeout error = %v, want code timeout", err)
	}

	if _, err := exec.Query(ctx, "CREATE TABLE must_fail (id integer)"); err == nil {
		t.Fatal("a READ ONLY transaction must refuse writes")
	}

	schemas, err := exec.ListSchemas(ctx)
	if err != nil {
		t.Fatalf("ListSchemas: %v", err)
	}
	if len(schemas) == 0 {
		t.Fatal("ListSchemas returned no schemas")
	}

	tables, err := exec.ListTables(ctx, "public")
	if err != nil {
		t.Fatalf("ListTables: %v", err)
	}
	if len(tables) > 0 {
		columns, err := exec.DescribeTable(ctx, "public", tables[0])
		if err != nil {
			t.Fatalf("DescribeTable: %v", err)
		}
		if len(columns) == 0 {
			t.Fatal("DescribeTable returned no columns")
		}
	}
}
