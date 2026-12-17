package gomcppostgresreadonly

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"time"
)

// ProtocolVersion is the Model Context Protocol version implemented.
const ProtocolVersion = "2024-11-05"

// ServerName is reported in the initialize result.
const ServerName = "go-mcp-postgres-readonly"

// ServerVersion is reported in the initialize result.
const ServerVersion = "1.0.0"

// MaxMessageSize is the largest accepted stdio JSON-RPC message in bytes.
const MaxMessageSize = 1 << 20

// Tool names exposed over MCP.
const (
	ToolListSchemas   = "list_schemas"
	ToolListTables    = "list_tables"
	ToolDescribeTable = "describe_table"
	ToolQuery         = "query"
)

var identPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,62}$`)

// Server exposes the read-only tools over MCP stdio JSON-RPC.
type Server struct {
	exec   Executor
	policy *Policy
	audit  *AuditLog
}

// NewServer returns a Server using exec under policy; audit may be nil to
// disable auditing.
func NewServer(exec Executor, policy *Policy, audit *AuditLog) *Server {
	if policy == nil {
		policy = NewPolicy(nil)
	}
	return &Server{exec: exec, policy: policy, audit: audit}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type toolCallParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

type toolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolCallResult struct {
	Content []toolContent `json:"content"`
	IsError bool          `json:"isError"`
}

type toolsCapability struct {
	ListChanged bool `json:"listChanged"`
}

type serverCapabilities struct {
	Tools *toolsCapability `json:"tools,omitempty"`
}

type serverInfoStruct struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type toolProperty struct {
	Type        string `json:"type"`
	Description string `json:"description"`
}

type toolSchema struct {
	Type       string                  `json:"type"`
	Properties map[string]toolProperty `json:"properties,omitempty"`
	Required   []string                `json:"required,omitempty"`
}

type tool struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	InputSchema toolSchema `json:"inputSchema"`
}

type toolsResult struct {
	Tools []tool `json:"tools"`
}

// Handle processes one newline-delimited JSON-RPC message and returns the
// response bytes, or nil for notifications and blank lines.
func (s *Server) Handle(ctx context.Context, line []byte) []byte {
	if len(line) == 0 {
		return nil
	}
	var req rpcRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return s.rpcErrorResponse(nil, -32700, "parse error: invalid JSON")
	}
	if len(req.ID) == 0 {
		return nil
	}
	switch req.Method {
	case "initialize":
		return s.rpcResult(req.ID, struct {
			ProtocolVersion string             `json:"protocolVersion"`
			Capabilities    serverCapabilities `json:"capabilities"`
			ServerInfo      serverInfoStruct   `json:"serverInfo"`
		}{
			ProtocolVersion: ProtocolVersion,
			Capabilities:    serverCapabilities{Tools: &toolsCapability{ListChanged: false}},
			ServerInfo:      serverInfoStruct{Name: ServerName, Version: ServerVersion},
		})
	case "ping":
		return s.rpcResult(req.ID, map[string]any{})
	case "tools/list":
		return s.rpcResult(req.ID, s.toolsResult())
	case "tools/call":
		return s.rpcResult(req.ID, s.callTool(ctx, req.Params))
	default:
		return s.rpcErrorResponse(req.ID, -32601, "method not found: "+req.Method)
	}
}

// Serve reads newline-delimited JSON-RPC messages from r and writes one
// response line per request to w until EOF, a write error or context
// cancellation.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), MaxMessageSize)
	out := bufio.NewWriter(w)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		resp := s.Handle(ctx, scanner.Bytes())
		if resp == nil {
			continue
		}
		if _, err := out.Write(append(resp, '\n')); err != nil {
			return err
		}
		if err := out.Flush(); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return NewError(CodeTooLong, "message exceeds the size limit")
		}
		return err
	}
	return out.Flush()
}

func (s *Server) rpcResult(id json.RawMessage, result any) []byte {
	encoded, err := json.Marshal(rpcResponse{JSONRPC: "2.0", ID: id, Result: result})
	if err != nil {
		return s.rpcErrorResponse(id, -32603, "internal error")
	}
	return encoded
}

func (s *Server) rpcErrorResponse(id json.RawMessage, code int, message string) []byte {
	if len(message) > maxErrorDetail {
		message = message[:maxErrorDetail]
	}
	encoded, _ := json.Marshal(rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: message}})
	return encoded
}

// toolsResult describes the four read-only tools.
func (s *Server) toolsResult() toolsResult {
	return toolsResult{Tools: []tool{
		{
			Name:        ToolListSchemas,
			Description: "List the schemas allowed by the read-only policy.",
			InputSchema: toolSchema{Type: "object"},
		},
		{
			Name:        ToolListTables,
			Description: "List tables in one allowed schema.",
			InputSchema: toolSchema{
				Type: "object",
				Properties: map[string]toolProperty{
					"schema": {Type: "string", Description: "Schema name from the allowlist."},
				},
				Required: []string{"schema"},
			},
		},
		{
			Name:        ToolDescribeTable,
			Description: "Describe the columns of one table in an allowed schema.",
			InputSchema: toolSchema{
				Type: "object",
				Properties: map[string]toolProperty{
					"schema": {Type: "string", Description: "Schema name from the allowlist."},
					"table":  {Type: "string", Description: "Table name."},
				},
				Required: []string{"schema", "table"},
			},
		},
		{
			Name:        ToolQuery,
			Description: "Run one read-only SELECT statement over allowlisted schemas.",
			InputSchema: toolSchema{
				Type: "object",
				Properties: map[string]toolProperty{
					"sql": {Type: "string", Description: "A single SELECT statement."},
				},
				Required: []string{"sql"},
			},
		},
	}}
}

func (s *Server) callTool(ctx context.Context, params json.RawMessage) toolCallResult {
	if len(params) == 0 {
		params = []byte("{}")
	}
	var p toolCallParams
	if err := json.Unmarshal(params, &p); err != nil {
		return toolError("invalid tools/call parameters")
	}
	start := time.Now()
	switch p.Name {
	case ToolListSchemas:
		return s.toolListSchemas(ctx, start)
	case ToolListTables:
		return s.toolListTables(ctx, p.Arguments, start)
	case ToolDescribeTable:
		return s.toolDescribeTable(ctx, p.Arguments, start)
	case ToolQuery:
		return s.toolQuery(ctx, p.Arguments, start)
	default:
		return toolError("unknown tool: " + p.Name)
	}
}

func (s *Server) toolListSchemas(ctx context.Context, start time.Time) toolCallResult {
	schemas, err := s.exec.ListSchemas(ctx)
	if err != nil {
		s.record(ToolListSchemas, "", 0, start, VerdictError)
		return toolError(err.Error())
	}
	allowed := []string{}
	for _, name := range schemas {
		if s.policy.allowsSchema(name) {
			allowed = append(allowed, name)
		}
	}
	s.record(ToolListSchemas, "", len(allowed), start, VerdictAllow)
	return toolJSON(struct {
		Schemas []string `json:"schemas"`
	}{Schemas: allowed})
}

func (s *Server) toolListTables(ctx context.Context, args map[string]any, start time.Time) toolCallResult {
	schema, ok := argString(args, "schema")
	if !ok {
		s.record(ToolListTables, "", 0, start, VerdictDeny)
		return toolError("missing required argument: schema")
	}
	if !s.policy.allowsSchema(schema) {
		s.record(ToolListTables, schema, 0, start, VerdictDeny)
		return toolError("schema " + schema + " is outside the read-only policy")
	}
	tables, err := s.exec.ListTables(ctx, schema)
	if err != nil {
		s.record(ToolListTables, schema, 0, start, VerdictError)
		return toolError(err.Error())
	}
	s.record(ToolListTables, schema, len(tables), start, VerdictAllow)
	return toolJSON(struct {
		Schema string   `json:"schema"`
		Tables []string `json:"tables"`
	}{Schema: schema, Tables: tables})
}

func (s *Server) toolDescribeTable(ctx context.Context, args map[string]any, start time.Time) toolCallResult {
	schema, ok := argString(args, "schema")
	if !ok {
		s.record(ToolDescribeTable, "", 0, start, VerdictDeny)
		return toolError("missing required argument: schema")
	}
	if !s.policy.allowsSchema(schema) {
		s.record(ToolDescribeTable, schema, 0, start, VerdictDeny)
		return toolError("schema " + schema + " is outside the read-only policy")
	}
	table, ok := argString(args, "table")
	if !ok {
		s.record(ToolDescribeTable, schema, 0, start, VerdictDeny)
		return toolError("missing required argument: table")
	}
	if !identPattern.MatchString(table) {
		s.record(ToolDescribeTable, schema+"."+table, 0, start, VerdictDeny)
		return toolError("invalid table name")
	}
	columns, err := s.exec.DescribeTable(ctx, schema, table)
	if err != nil {
		s.record(ToolDescribeTable, schema+"."+table, 0, start, VerdictError)
		return toolError(err.Error())
	}
	if len(columns) == 0 {
		s.record(ToolDescribeTable, schema+"."+table, 0, start, VerdictDeny)
		return toolError("table not found in the allowed schema")
	}
	s.record(ToolDescribeTable, schema+"."+table, len(columns), start, VerdictAllow)
	return toolJSON(struct {
		Schema  string   `json:"schema"`
		Table   string   `json:"table"`
		Columns []Column `json:"columns"`
	}{Schema: schema, Table: table, Columns: columns})
}

func (s *Server) toolQuery(ctx context.Context, args map[string]any, start time.Time) toolCallResult {
	sql, ok := argString(args, "sql")
	if !ok {
		s.record(ToolQuery, "", 0, start, VerdictDeny)
		return toolError("missing required argument: sql")
	}
	if err := s.policy.Validate(sql); err != nil {
		s.record(ToolQuery, sql, 0, start, VerdictDeny)
		return toolError(err.Error())
	}
	result, err := s.exec.Query(ctx, sql)
	if err != nil {
		s.record(ToolQuery, sql, 0, start, VerdictError)
		return toolError(err.Error())
	}
	s.record(ToolQuery, sql, len(result.Rows), start, VerdictAllow)
	return toolJSON(result)
}

// record writes one audit line; audit failures never block the tool call.
func (s *Server) record(toolName, subject string, rows int, start time.Time, verdict string) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(toolName, SQLHash(subject), rows, time.Since(start), verdict)
}

func argString(args map[string]any, key string) (string, bool) {
	v, ok := args[key]
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func toolError(message string) toolCallResult {
	return toolCallResult{
		Content: []toolContent{{Type: "text", Text: message}},
		IsError: true,
	}
}

func toolJSON(payload any) toolCallResult {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return toolError("result encoding failed")
	}
	return toolCallResult{Content: []toolContent{{Type: "text", Text: string(encoded)}}}
}
