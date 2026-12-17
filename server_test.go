package gomcppostgresreadonly_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	gomcppostgresreadonly "github.com/Trysac/u1303-go-mcp-postgres-readonly"
)

type fakeExecutor struct {
	schemas   []string
	tables    []string
	columns   []gomcppostgresreadonly.Column
	result    *gomcppostgresreadonly.QueryResult
	err       error
	gotQuery  string
	gotSchema string
	gotTable  string
}

func (f *fakeExecutor) ListSchemas(ctx context.Context) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.schemas, nil
}

func (f *fakeExecutor) ListTables(ctx context.Context, schema string) ([]string, error) {
	f.gotSchema = schema
	if f.err != nil {
		return nil, f.err
	}
	return f.tables, nil
}

func (f *fakeExecutor) DescribeTable(ctx context.Context, schema, table string) ([]gomcppostgresreadonly.Column, error) {
	f.gotSchema, f.gotTable = schema, table
	if f.err != nil {
		return nil, f.err
	}
	return f.columns, nil
}

func (f *fakeExecutor) Query(ctx context.Context, sql string) (*gomcppostgresreadonly.QueryResult, error) {
	f.gotQuery = sql
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

func newTestServer() (*gomcppostgresreadonly.Server, *fakeExecutor, *bytes.Buffer) {
	exec := &fakeExecutor{
		schemas: []string{"public", "other"},
		tables:  []string{"users"},
		columns: []gomcppostgresreadonly.Column{{Name: "id", DataType: "integer", Nullable: false}},
		result: &gomcppostgresreadonly.QueryResult{
			Columns: []string{"id"},
			Rows:    [][]string{{"1"}, {"2"}},
		},
	}
	var audit bytes.Buffer
	server := gomcppostgresreadonly.NewServer(
		exec,
		gomcppostgresreadonly.NewPolicy([]string{"public"}),
		gomcppostgresreadonly.NewAuditLog(&audit),
	)
	return server, exec, &audit
}

func decodeResponse(t *testing.T, line []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(line, &m); err != nil {
		t.Fatalf("response is not JSON: %v\n%s", err, line)
	}
	return m
}

func auditLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	raw := strings.TrimSpace(buf.String())
	if raw == "" {
		return nil
	}
	var out []map[string]any
	for _, line := range strings.Split(raw, "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("audit line is not JSON: %v", err)
		}
		out = append(out, m)
	}
	return out
}

func callTool(t *testing.T, server *gomcppostgresreadonly.Server, params string) map[string]any {
	t.Helper()
	line := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":` + params + `}`
	resp := decodeResponse(t, server.Handle(context.Background(), []byte(line)))
	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("tools/call response has no result: %v", resp)
	}
	return result
}

func resultText(t *testing.T, result map[string]any) string {
	t.Helper()
	content, ok := result["content"].([]any)
	if !ok || len(content) != 1 {
		t.Fatalf("tools/call result has no content: %v", result)
	}
	first, _ := content[0].(map[string]any)
	text, _ := first["text"].(string)
	return text
}

func TestHandleInitialize(t *testing.T) {
	server, _, _ := newTestServer()
	resp := decodeResponse(t, server.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)))
	result, _ := resp["result"].(map[string]any)
	if result["protocolVersion"] != "2024-11-05" {
		t.Fatalf("protocolVersion = %v, want 2024-11-05", result["protocolVersion"])
	}
	info, _ := result["serverInfo"].(map[string]any)
	if info["name"] != "go-mcp-postgres-readonly" {
		t.Fatalf("serverInfo.name = %v", info["name"])
	}
}

func TestHandlePing(t *testing.T) {
	server, _, _ := newTestServer()
	resp := decodeResponse(t, server.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"ping"}`)))
	result, _ := resp["result"].(map[string]any)
	if len(result) != 0 {
		t.Fatalf("ping result = %v, want an empty object", result)
	}
}

func TestHandleToolsList(t *testing.T) {
	server, _, _ := newTestServer()
	resp := decodeResponse(t, server.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)))
	result, _ := resp["result"].(map[string]any)
	tools, _ := result["tools"].([]any)
	want := []string{"list_schemas", "list_tables", "describe_table", "query"}
	if len(tools) != len(want) {
		t.Fatalf("tools count = %d, want %d", len(tools), len(want))
	}
	for i, name := range want {
		tool, _ := tools[i].(map[string]any)
		if tool["name"] != name {
			t.Fatalf("tools[%d].name = %v, want %q", i, tool["name"], name)
		}
	}
}

func TestHandleNotification(t *testing.T) {
	server, _, _ := newTestServer()
	if resp := server.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); resp != nil {
		t.Fatalf("notification response = %s, want none", resp)
	}
}

func TestHandleParseError(t *testing.T) {
	server, _, _ := newTestServer()
	resp := decodeResponse(t, server.Handle(context.Background(), []byte("this is not json")))
	rpcErr, _ := resp["error"].(map[string]any)
	if rpcErr["code"] != float64(-32700) {
		t.Fatalf("error code = %v, want -32700", rpcErr["code"])
	}
}

func TestHandleUnknownMethod(t *testing.T) {
	server, _, _ := newTestServer()
	resp := decodeResponse(t, server.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":9,"method":"resources/list"}`)))
	rpcErr, _ := resp["error"].(map[string]any)
	if rpcErr["code"] != float64(-32601) {
		t.Fatalf("error code = %v, want -32601", rpcErr["code"])
	}
}

func TestToolsCallQueryAllow(t *testing.T) {
	server, exec, audit := newTestServer()
	sql := "SELECT id FROM public.users"
	result := callTool(t, server, `{"name":"query","arguments":{"sql":"`+sql+`"}}`)
	if result["isError"] != false {
		t.Fatalf("isError = %v, want false", result["isError"])
	}
	if exec.gotQuery != sql {
		t.Fatalf("executor saw %q, want %q", exec.gotQuery, sql)
	}
	var qr gomcppostgresreadonly.QueryResult
	if err := json.Unmarshal([]byte(resultText(t, result)), &qr); err != nil {
		t.Fatalf("query text is not a QueryResult: %v", err)
	}
	if len(qr.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(qr.Rows))
	}
	lines := auditLines(t, audit)
	last := lines[len(lines)-1]
	if last["tool"] != "query" || last["verdict"] != "allow" || last["rows"] != float64(2) {
		t.Fatalf("audit line = %v", last)
	}
	if last["sql_sha256"] != gomcppostgresreadonly.SQLHash(sql) {
		t.Fatalf("sql_sha256 = %v", last["sql_sha256"])
	}
}

func TestToolsCallQueryDenied(t *testing.T) {
	server, exec, audit := newTestServer()
	result := callTool(t, server, `{"name":"query","arguments":{"sql":"DELETE FROM public.users"}}`)
	if result["isError"] != true {
		t.Fatalf("isError = %v, want true", result["isError"])
	}
	if exec.gotQuery != "" {
		t.Fatal("a denied statement must never reach the executor")
	}
	lines := auditLines(t, audit)
	last := lines[len(lines)-1]
	if last["verdict"] != "deny" || last["tool"] != "query" {
		t.Fatalf("audit line = %v", last)
	}
}

func TestToolsCallQueryExecutionError(t *testing.T) {
	server, exec, audit := newTestServer()
	exec.err = errors.New("connection closed")
	result := callTool(t, server, `{"name":"query","arguments":{"sql":"SELECT id FROM public.users"}}`)
	if result["isError"] != true {
		t.Fatalf("isError = %v, want true", result["isError"])
	}
	if !strings.Contains(resultText(t, result), "connection closed") {
		t.Fatalf("text = %q, want the execution error", resultText(t, result))
	}
	lines := auditLines(t, audit)
	if lines[len(lines)-1]["verdict"] != "error" {
		t.Fatalf("audit verdict = %v, want error", lines[len(lines)-1]["verdict"])
	}
}

func TestToolsCallQueryMissingSQL(t *testing.T) {
	server, _, _ := newTestServer()
	result := callTool(t, server, `{"name":"query","arguments":{}}`)
	if result["isError"] != true || !strings.Contains(resultText(t, result), "missing required argument: sql") {
		t.Fatalf("result = %v", result)
	}
}

func TestToolsCallListSchemas(t *testing.T) {
	server, _, _ := newTestServer()
	result := callTool(t, server, `{"name":"list_schemas","arguments":{}}`)
	var payload struct {
		Schemas []string `json:"schemas"`
	}
	if err := json.Unmarshal([]byte(resultText(t, result)), &payload); err != nil {
		t.Fatalf("schemas text is not JSON: %v", err)
	}
	if !reflect.DeepEqual(payload.Schemas, []string{"public"}) {
		t.Fatalf("schemas = %v, want only the allowed schema", payload.Schemas)
	}
}

func TestToolsCallListTables(t *testing.T) {
	server, exec, _ := newTestServer()
	result := callTool(t, server, `{"name":"list_tables","arguments":{"schema":"public"}}`)
	if exec.gotSchema != "public" {
		t.Fatalf("executor saw schema %q", exec.gotSchema)
	}
	var payload struct {
		Schema string   `json:"schema"`
		Tables []string `json:"tables"`
	}
	if err := json.Unmarshal([]byte(resultText(t, result)), &payload); err != nil {
		t.Fatalf("tables text is not JSON: %v", err)
	}
	if payload.Schema != "public" || !reflect.DeepEqual(payload.Tables, []string{"users"}) {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestToolsCallListTablesSchemaOutsidePolicy(t *testing.T) {
	server, exec, audit := newTestServer()
	result := callTool(t, server, `{"name":"list_tables","arguments":{"schema":"other"}}`)
	if result["isError"] != true {
		t.Fatal("a schema outside the allowlist must be refused")
	}
	if exec.gotSchema != "" {
		t.Fatal("a refused schema must never reach the executor")
	}
	lines := auditLines(t, audit)
	if lines[len(lines)-1]["verdict"] != "deny" {
		t.Fatalf("audit verdict = %v, want deny", lines[len(lines)-1]["verdict"])
	}
}

func TestToolsCallListTablesMissingSchema(t *testing.T) {
	server, _, _ := newTestServer()
	result := callTool(t, server, `{"name":"list_tables","arguments":{}}`)
	if result["isError"] != true {
		t.Fatal("missing schema must be refused")
	}
}

func TestToolsCallDescribeTable(t *testing.T) {
	server, exec, _ := newTestServer()
	result := callTool(t, server, `{"name":"describe_table","arguments":{"schema":"public","table":"users"}}`)
	if exec.gotSchema != "public" || exec.gotTable != "users" {
		t.Fatalf("executor saw %q.%q", exec.gotSchema, exec.gotTable)
	}
	var payload struct {
		Schema  string                         `json:"schema"`
		Table   string                         `json:"table"`
		Columns []gomcppostgresreadonly.Column `json:"columns"`
	}
	if err := json.Unmarshal([]byte(resultText(t, result)), &payload); err != nil {
		t.Fatalf("columns text is not JSON: %v", err)
	}
	if payload.Schema != "public" || payload.Table != "users" || len(payload.Columns) != 1 {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.Columns[0].Name != "id" || payload.Columns[0].DataType != "integer" {
		t.Fatalf("columns = %+v", payload.Columns)
	}
}

func TestToolsCallDescribeTableRejections(t *testing.T) {
	server, exec, _ := newTestServer()
	tests := []struct {
		name   string
		params string
	}{
		{name: "schema outside the policy", params: `{"name":"describe_table","arguments":{"schema":"other","table":"users"}}`},
		{name: "missing schema", params: `{"name":"describe_table","arguments":{"table":"users"}}`},
		{name: "missing table", params: `{"name":"describe_table","arguments":{"schema":"public"}}`},
		{name: "invalid table name", params: `{"name":"describe_table","arguments":{"schema":"public","table":"not-valid!"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := callTool(t, server, tt.params)
			if result["isError"] != true {
				t.Fatalf("isError = %v, want true", result["isError"])
			}
		})
	}
	if exec.gotTable != "" {
		t.Fatal("refused describe_table calls must never reach the executor")
	}
}

func TestToolsCallDescribeTableNotFound(t *testing.T) {
	server, exec, _ := newTestServer()
	exec.columns = nil
	result := callTool(t, server, `{"name":"describe_table","arguments":{"schema":"public","table":"missing"}}`)
	if result["isError"] != true || !strings.Contains(resultText(t, result), "table not found") {
		t.Fatalf("result = %v", result)
	}
}

func TestToolsCallUnknownTool(t *testing.T) {
	server, _, _ := newTestServer()
	result := callTool(t, server, `{"name":"drop_database","arguments":{}}`)
	if result["isError"] != true || !strings.Contains(resultText(t, result), "unknown tool") {
		t.Fatalf("result = %v", result)
	}
}

func TestToolsCallInvalidParams(t *testing.T) {
	server, _, _ := newTestServer()
	line := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"query","arguments":"not an object"}}`
	resp := decodeResponse(t, server.Handle(context.Background(), []byte(line)))
	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("tools/call response has no result: %v", resp)
	}
	if result["isError"] != true || !strings.Contains(resultText(t, result), "invalid tools/call parameters") {
		t.Fatalf("result = %v", result)
	}
}

func TestServe(t *testing.T) {
	server, _, _ := newTestServer()
	input := "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}\nthis is not json\n"
	var out bytes.Buffer
	if err := server.Serve(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("Serve error = %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("Serve wrote %d lines, want 2", len(lines))
	}
	if !strings.Contains(lines[0], `"result":{}`) {
		t.Fatalf("line 0 = %q", lines[0])
	}
	if !strings.Contains(lines[1], "-32700") {
		t.Fatalf("line 1 = %q", lines[1])
	}
}

func TestServeContextCanceled(t *testing.T) {
	server, _, _ := newTestServer()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := server.Serve(ctx, strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}\n"), io.Discard)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Serve error = %v, want context.Canceled", err)
	}
}

func TestServeWriteError(t *testing.T) {
	server, _, _ := newTestServer()
	err := server.Serve(context.Background(), strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}\n"), errWriter{})
	if err == nil {
		t.Fatal("Serve must report write failures")
	}
}

func TestServeMessageTooLong(t *testing.T) {
	server, _, _ := newTestServer()
	line := strings.Repeat("x", gomcppostgresreadonly.MaxMessageSize+1) + "\n"
	err := server.Serve(context.Background(), strings.NewReader(line), io.Discard)
	var libErr *gomcppostgresreadonly.Error
	if !errors.As(err, &libErr) || libErr.Code != "input_too_long" {
		t.Fatalf("Serve error = %v, want input_too_long", err)
	}
}

func TestHandleLongUnknownMethodTruncated(t *testing.T) {
	server, _, _ := newTestServer()
	method := strings.Repeat("m", 300)
	resp := decodeResponse(t, server.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"`+method+`"}`)))
	rpcErr, _ := resp["error"].(map[string]any)
	if msg, _ := rpcErr["message"].(string); len(msg) != 200 {
		t.Fatalf("message length = %d, want 200", len(msg))
	}
}

func TestNewServerNilPolicyAndAudit(t *testing.T) {
	exec := &fakeExecutor{schemas: []string{"public"}}
	server := gomcppostgresreadonly.NewServer(exec, nil, nil)
	result := callTool(t, server, `{"name":"list_schemas","arguments":{}}`)
	if result["isError"] != false {
		t.Fatalf("list_schemas with a nil policy = %v, want an empty allow", result)
	}
}

func TestRecordedMCPSession(t *testing.T) {
	data, err := os.ReadFile("testdata/mcp_session.txt")
	if err != nil {
		t.Fatalf("reading recorded session: %v", err)
	}
	server, _, _ := newTestServer()
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines)%2 != 0 {
		t.Fatalf("recorded session must have request/response pairs, got %d lines", len(lines))
	}
	for i := 0; i < len(lines); i += 2 {
		request := strings.TrimSpace(lines[i])
		expected := strings.TrimSpace(lines[i+1])
		if !strings.HasPrefix(request, "> ") {
			t.Fatalf("line %d is not a request: %q", i, request)
		}
		response := server.Handle(context.Background(), []byte(strings.TrimPrefix(request, "> ")))
		if expected == "< -" {
			if response != nil {
				t.Fatalf("request %d: expected no response, got %s", i, response)
			}
			continue
		}
		if response == nil {
			t.Fatalf("request %d: expected a response", i)
		}
		var got, want any
		if err := json.Unmarshal(response, &got); err != nil {
			t.Fatalf("request %d: response is not JSON: %v", i, err)
		}
		if err := json.Unmarshal([]byte(strings.TrimPrefix(expected, "< ")), &want); err != nil {
			t.Fatalf("request %d: expected value is not JSON: %v", i, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("request %d:\n got  %s\n want %s", i, response, expected)
		}
	}
}
