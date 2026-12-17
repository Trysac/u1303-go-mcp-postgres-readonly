package gomcppostgresreadonly_test

import (
	"errors"
	"strings"
	"testing"

	gomcppostgresreadonly "github.com/Trysac/u1303-go-mcp-postgres-readonly"
)

func TestPolicyValidate(t *testing.T) {
	policy := gomcppostgresreadonly.NewPolicy([]string{"public"})
	tests := []struct {
		name     string
		sql      string
		wantCode string
	}{
		{name: "plain select allowed", sql: "SELECT * FROM public.users"},
		{name: "allowlisted functions allowed", sql: "SELECT lower(name), count(*), coalesce(x, 0), now() FROM public.users"},
		{name: "select without tables allowed", sql: "SELECT 1"},
		{name: "lowercase keyword allowed", sql: "select 1;"},
		{name: "subquery allowed", sql: "SELECT * FROM public.users WHERE id IN (SELECT id FROM public.users)"},
		{name: "insert refused", sql: "INSERT INTO public.users VALUES (1)", wantCode: "not_a_select"},
		{name: "update refused", sql: "UPDATE public.users SET name = 'x'", wantCode: "not_a_select"},
		{name: "delete refused", sql: "DELETE FROM public.users", wantCode: "not_a_select"},
		{name: "ddl refused", sql: "CREATE TABLE public.x (id int)", wantCode: "not_a_select"},
		{name: "drop refused", sql: "DROP TABLE public.users", wantCode: "not_a_select"},
		{name: "alter refused", sql: "ALTER TABLE public.users ADD COLUMN c int", wantCode: "not_a_select"},
		{name: "copy refused", sql: "COPY public.users TO STDOUT", wantCode: "not_a_select"},
		{name: "truncate refused", sql: "TRUNCATE TABLE public.users", wantCode: "not_a_select"},
		{name: "multiple statements refused", sql: "SELECT 1; SELECT 2", wantCode: "multiple_statements"},
		{name: "only a semicolon refused", sql: ";", wantCode: "multiple_statements"},
		{name: "function outside the allowlist", sql: "SELECT upper_custom(1)", wantCode: "function_not_allowed"},
		{name: "function outside the allowlist with argument", sql: "SELECT my_func('x')", wantCode: "function_not_allowed"},
		{name: "schema outside the allowlist", sql: "SELECT * FROM secret.users", wantCode: "schema_not_allowed"},
		{name: "unqualified table refused", sql: "SELECT * FROM users", wantCode: "unqualified_table"},
		{name: "select into refused", sql: "SELECT * INTO public.copy_of_users FROM public.users", wantCode: "statement_not_allowed"},
		{name: "data-modifying cte refused", sql: "WITH x AS (INSERT INTO public.users VALUES (1)) SELECT 1", wantCode: "statement_not_allowed"},
		{name: "parse error refused", sql: "SELEC 1", wantCode: "parse_error"},
		{name: "blank refused", sql: "   ", wantCode: "blank"},
		{name: "empty refused", sql: "", wantCode: "blank"},
		{name: "too long refused", sql: "SELECT " + strings.Repeat("a", 20000), wantCode: "input_too_long"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := policy.Validate(tt.sql)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("Validate(%q) error = %v, want nil", tt.sql, err)
				}
				return
			}
			var libErr *gomcppostgresreadonly.Error
			if !errors.As(err, &libErr) {
				t.Fatalf("Validate(%q) error = %v, want a library error", tt.sql, err)
			}
			if libErr.Code != tt.wantCode {
				t.Fatalf("Validate(%q) code = %q, want %q", tt.sql, libErr.Code, tt.wantCode)
			}
		})
	}
}

func TestPolicyValidateCustomAllowlists(t *testing.T) {
	custom := gomcppostgresreadonly.NewPolicy([]string{"sales"})
	custom.Functions = []string{"my_func"}
	if err := custom.Validate("SELECT my_func('x') FROM sales.orders"); err != nil {
		t.Fatalf("custom function allowlist must accept my_func: %v", err)
	}
	if err := custom.Validate("SELECT lower(name) FROM sales.orders"); err == nil {
		t.Fatal("lower must be outside the custom function allowlist")
	}
	if err := custom.Validate("SELECT my_func('x') FROM public.orders"); err == nil {
		t.Fatal("public must be outside the custom schema allowlist")
	}
}

func TestPolicyValidateCustomMaxSQLLength(t *testing.T) {
	policy := gomcppostgresreadonly.NewPolicy([]string{"public"})
	policy.MaxSQLLength = 10
	var libErr *gomcppostgresreadonly.Error
	err := policy.Validate("SELECT 12345678")
	if !errors.As(err, &libErr) || libErr.Code != "input_too_long" {
		t.Fatalf("Validate with a small size limit error = %v, want input_too_long", err)
	}
}

func TestPolicyAllowsSchema(t *testing.T) {
	policy := gomcppostgresreadonly.NewPolicy([]string{"Public"})
	if !policy.AllowsSchema("public") {
		t.Fatal("AllowsSchema must be case-insensitive")
	}
	if policy.AllowsSchema("other") {
		t.Fatal("AllowsSchema must reject schemas outside the allowlist")
	}
}

func TestNormalizeSQL(t *testing.T) {
	if got, want := gomcppostgresreadonly.NormalizeSQL("  SELECT \n 1 "), "select 1"; got != want {
		t.Fatalf("NormalizeSQL = %q, want %q", got, want)
	}
}

func TestSQLHash(t *testing.T) {
	if gomcppostgresreadonly.SQLHash("SELECT 1") != gomcppostgresreadonly.SQLHash("select  1") {
		t.Fatal("SQLHash must be stable under case and whitespace changes")
	}
	if gomcppostgresreadonly.SQLHash("SELECT 1") == gomcppostgresreadonly.SQLHash("SELECT 2") {
		t.Fatal("SQLHash must differ for different statements")
	}
	if got := gomcppostgresreadonly.SQLHash("SELECT 1"); len(got) != 16 {
		t.Fatalf("SQLHash length = %d, want 16", len(got))
	}
}

func TestPolicyValidateNonPositiveMaxSQLLength(t *testing.T) {
	policy := gomcppostgresreadonly.NewPolicy([]string{"public"})
	policy.MaxSQLLength = -1
	if err := policy.Validate("SELECT 1"); err != nil {
		t.Fatalf("a non-positive limit must fall back to the default: %v", err)
	}
}

func TestPolicyValidateSchemaQualifiedFunctionRefused(t *testing.T) {
	policy := gomcppostgresreadonly.NewPolicy([]string{"public"})
	var libErr *gomcppostgresreadonly.Error
	err := policy.Validate("SELECT pg_catalog.lower(name) FROM public.users")
	if !errors.As(err, &libErr) || libErr.Code != "function_not_allowed" {
		t.Fatalf("schema-qualified function error = %v, want function_not_allowed", err)
	}
}

func TestPolicyValidateWindowFunctionAllowed(t *testing.T) {
	policy := gomcppostgresreadonly.NewPolicy([]string{"public"})
	if err := policy.Validate("SELECT count(*) OVER () FROM public.users"); err != nil {
		t.Fatalf("an allowlisted window function must be accepted: %v", err)
	}
}
