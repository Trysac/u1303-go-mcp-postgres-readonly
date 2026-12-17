package gomcppostgresreadonly_test

import (
	"context"
	"fmt"

	gomcppostgresreadonly "github.com/Trysac/u1303-go-mcp-postgres-readonly"
)

func ExampleNewPolicy() {
	policy := gomcppostgresreadonly.NewPolicy([]string{"public"})
	fmt.Println(policy.Validate("SELECT * FROM public.users"))
	fmt.Println(policy.Validate("SELECT * FROM other.users"))
	// Output:
	// <nil>
	// gomcppostgresreadonly: schema_not_allowed: schema other is outside the read-only policy
}

func ExampleServer_Handle() {
	exec := &fakeExecutor{
		schemas: []string{"public"},
		result: &gomcppostgresreadonly.QueryResult{
			Columns: []string{"id"},
			Rows:    [][]string{{"1"}},
		},
	}
	server := gomcppostgresreadonly.NewServer(exec, gomcppostgresreadonly.NewPolicy([]string{"public"}), nil)
	response := server.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"query","arguments":{"sql":"SELECT id FROM public.users"}}}`))
	fmt.Println(string(response))
	// Output:
	// {"jsonrpc":"2.0","id":7,"result":{"content":[{"type":"text","text":"{\"columns\":[\"id\"],\"rows\":[[\"1\"]],\"truncated\":false}"}],"isError":false}}
}
