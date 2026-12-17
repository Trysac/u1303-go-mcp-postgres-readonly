package gomcppostgresreadonly

import (
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"strings"

	"github.com/pganalyze/pg_query_go/v5"
)

// DefaultMaxSQLLength bounds the size of a statement accepted by Validate.
const DefaultMaxSQLLength = 20000

// DefaultFunctions is the default allowlist of pure functions.
var DefaultFunctions = []string{
	"abs", "avg", "coalesce", "concat", "count", "date_trunc", "length",
	"lower", "max", "min", "now", "round", "substring", "sum", "trim", "upper",
}

// maxASTDepth bounds recursion while walking a parsed statement.
const maxASTDepth = 500

// deniedNodes lists statement node names that never appear in a read-only
// SELECT; seeing any of them anywhere in the tree refuses the statement
// (this also covers SELECT INTO and data-modifying CTEs).
var deniedNodes = map[string]bool{
	"AlterDomainStmt": true, "AlterEnumStmt": true, "AlterFunctionStmt": true,
	"AlterObjectDependsStmt": true, "AlterObjectSchemaStmt": true,
	"AlterOwnerStmt": true, "AlterPolicyStmt": true, "AlterRoleStmt": true,
	"AlterSeqStmt": true, "AlterSystemStmt": true, "AlterTableMoveAllStmt": true,
	"AlterTableStmt": true, "AlterTSConfigStmt": true, "AlterTypeStmt": true,
	"AlterUserMappingStmt": true, "CallStmt": true, "CheckPointStmt": true,
	"ClosePortalStmt": true, "ClusterStmt": true, "CommentStmt": true,
	"CompositeTypeStmt": true, "CopyStmt": true, "CreateCastStmt": true,
	"CreateConversionStmt": true, "CreateDomainStmt": true, "CreateEnumStmt": true,
	"CreateEventTrigStmt": true, "CreateExtensionStmt": true, "CreateFdwStmt": true,
	"CreateForeignServerStmt": true, "CreateForeignTableStmt": true,
	"CreateFunctionStmt": true, "CreateOpClassStmt": true, "CreateOperatorStmt": true,
	"CreatePLangStmt": true, "CreatePolicyStmt": true, "CreatePublicationStmt": true,
	"CreateRangeStmt": true, "CreateRoleStmt": true, "CreateSchemaStmt": true,
	"CreateSeqStmt": true, "CreateStmt": true, "CreateSubscriptionStmt": true,
	"CreateTableAsStmt": true, "CreateTransformStmt": true, "CreateTrigStmt": true,
	"CreateUserMappingStmt": true, "DeallocateStmt": true, "DeclareCursorStmt": true,
	"DefineStmt": true, "DeleteStmt": true, "DiscardStmt": true, "DoStmt": true,
	"DropOwnedStmt": true, "DropRoleStmt": true, "DropStmt": true,
	"DropSubscriptionStmt": true, "DropTableSpaceStmt": true,
	"DropUserMappingStmt": true, "ExecuteStmt": true, "FetchStmt": true,
	"GrantRoleStmt": true, "GrantStmt": true, "ImportForeignSchemaStmt": true,
	"IndexStmt": true, "InsertStmt": true, "IntoClause": true,
	"ListenStmt": true, "LoadStmt": true, "LockClause": true,
	"LockingClause": true, "LockStmt": true, "MergeStmt": true,
	"NotifyStmt": true, "PrepareStmt": true, "RefreshMatViewStmt": true,
	"ReindexStmt": true, "RenameStmt": true, "RuleStmt": true,
	"SecLabelStmt": true, "SetRoleStmt": true, "SetStmt": true,
	"TransactionStmt": true, "TruncateStmt": true, "UpdateStmt": true,
	"VacuumStmt": true, "VariableSetStmt": true, "VariableShowStmt": true,
	"ViewStmt": true,
}

// Policy is the read-only policy enforced before anything reaches the
// database. Schemas is the schema allowlist, Functions the allowlist of pure
// functions, and MaxSQLLength the input size limit.
type Policy struct {
	Schemas      []string
	Functions    []string
	MaxSQLLength int
}

// NewPolicy returns a Policy allowing schemas, with the default pure-function
// allowlist and the default statement size limit.
func NewPolicy(schemas []string) *Policy {
	return &Policy{
		Schemas:      append([]string(nil), schemas...),
		Functions:    append([]string(nil), DefaultFunctions...),
		MaxSQLLength: DefaultMaxSQLLength,
	}
}

// AllowsSchema reports whether schema is on the schema allowlist
// (case-insensitive).
func (p *Policy) AllowsSchema(schema string) bool {
	return p.allowsSchema(schema)
}

func (p *Policy) allowsSchema(schema string) bool {
	for _, s := range p.Schemas {
		if strings.EqualFold(s, schema) {
			return true
		}
	}
	return false
}

func (p *Policy) allowsFunction(fn string) bool {
	for _, f := range p.Functions {
		if strings.EqualFold(f, fn) {
			return true
		}
	}
	return false
}

// Validate enforces the read-only policy on one statement: it must parse as
// PostgreSQL SQL, be a single plain SELECT, reference only allowlisted
// (schema-qualified) tables and call only allowlisted functions. The
// statement is never executed here.
func (p *Policy) Validate(sql string) error {
	if strings.TrimSpace(sql) == "" {
		return NewError(CodeBlank, "statement is blank")
	}
	maxLen := p.MaxSQLLength
	if maxLen <= 0 {
		maxLen = DefaultMaxSQLLength
	}
	if len(sql) > maxLen {
		return NewError(CodeTooLong, "statement exceeds the size limit")
	}
	parsed, err := pg_query.Parse(sql)
	if err != nil {
		return NewError(CodeParse, "statement does not parse as PostgreSQL SQL")
	}
	names, err := statementNames(parsed)
	if err != nil {
		return err
	}
	if len(names) != 1 {
		return NewError(CodeMultiple, "exactly one statement is required")
	}
	if names[0] != "SelectStmt" {
		return NewError(CodeNotSelect, "only plain SELECT statements are accepted")
	}
	return walkValue(reflect.ValueOf(parsed).Elem(), 0, p.visit)
}

// NormalizeSQL lower-cases sql and collapses runs of whitespace into single
// spaces; it is used for hashing, never for execution.
func NormalizeSQL(sql string) string {
	return strings.Join(strings.Fields(strings.ToLower(sql)), " ")
}

// SQLHash returns the first 16 hex characters of the SHA-256 of the
// normalized statement.
func SQLHash(sql string) string {
	sum := sha256.Sum256([]byte(NormalizeSQL(sql)))
	return hex.EncodeToString(sum[:])[:16]
}

// statementNames returns the statement message name of each parsed statement,
// unwrapping RawStmt wrappers when the parser emits them.
func statementNames(parsed *pg_query.ParseResult) ([]string, error) {
	rv := reflect.ValueOf(parsed).Elem()
	field := rv.FieldByName("Stmts")
	if !field.IsValid() || field.Kind() != reflect.Slice {
		return nil, NewError(CodeParse, "unexpected parser output")
	}
	names := make([]string, 0, field.Len())
	for i := 0; i < field.Len(); i++ {
		name, ok := statementName(field.Index(i))
		if !ok {
			return nil, NewError(CodeParse, "unexpected parser output")
		}
		names = append(names, name)
	}
	return names, nil
}

// concrete unwraps pointers and protobuf oneof interfaces down to the
// underlying struct value.
func concrete(v reflect.Value) (reflect.Value, bool) {
	if !v.IsValid() {
		return reflect.Value{}, false
	}
	for v.Kind() == reflect.Interface || v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return reflect.Value{}, false
		}
		v = v.Elem()
	}
	return v, true
}

// payload returns the message inside a protobuf oneof wrapper struct
// (for example Node -> SelectStmt): the one member that is actually set.
func payload(wrapper reflect.Value) (reflect.Value, bool) {
	t := wrapper.Type()
	for i := 0; i < t.NumField(); i++ {
		if t.Field(i).PkgPath != "" {
			continue
		}
		f := wrapper.Field(i)
		switch f.Kind() {
		case reflect.Ptr, reflect.Interface:
			if !f.IsNil() {
				msg, ok := concrete(f)
				if !ok {
					continue
				}
				return unwrapOneof(msg), true
			}
		case reflect.Slice:
			if f.Len() > 0 {
				return f, true
			}
		default:
			if !f.IsZero() {
				return f, true
			}
		}
	}
	return reflect.Value{}, false
}

// unwrapOneof peels protobuf oneof wrapper structs (for example
// Node_SelectStmt) down to the message they hold.
func unwrapOneof(v reflect.Value) reflect.Value {
	if v.Kind() != reflect.Struct || !strings.HasPrefix(v.Type().Name(), "Node_") {
		return v
	}
	t := v.Type()
	exported := 0
	var msg reflect.Value
	for i := 0; i < t.NumField(); i++ {
		if t.Field(i).PkgPath != "" {
			continue
		}
		exported++
		msg = v.Field(i)
	}
	if exported == 1 && msg.Kind() == reflect.Ptr && !msg.IsNil() {
		return msg.Elem()
	}
	return v
}

// nodePayload unwraps a value that is (or points to) a protobuf oneof Node
// wrapper and returns the message it holds.
func nodePayload(v reflect.Value) (reflect.Value, bool) {
	v, ok := concrete(v)
	if !ok {
		return reflect.Value{}, false
	}
	if v.Type().Name() == "Node" {
		return payload(v)
	}
	wrapper, ok := concrete(v.FieldByName("Node"))
	if !ok {
		return reflect.Value{}, false
	}
	return payload(wrapper)
}

// statementName unwraps a parsed statement node (optionally wrapped in a
// RawStmt) to its statement message name.
func statementName(node reflect.Value) (string, bool) {
	node, ok := concrete(node)
	if !ok || node.Kind() != reflect.Struct {
		return "", false
	}
	if node.Type().Name() == "RawStmt" {
		stmtField := node.FieldByName("StmtNode")
		if !stmtField.IsValid() {
			stmtField = node.FieldByName("Stmt")
		}
		msg, ok := nodePayload(stmtField)
		if !ok {
			return "", false
		}
		return msg.Type().Name(), true
	}
	msg, ok := nodePayload(node.FieldByName("Node"))
	if !ok {
		return "", false
	}
	return msg.Type().Name(), true
}

// walkValue visits every struct in the parsed tree, with a depth limit.
func walkValue(v reflect.Value, depth int, visit func(reflect.Value) error) error {
	if depth > maxASTDepth {
		return NewError(CodeParse, "statement is too deeply nested")
	}
	switch v.Kind() {
	case reflect.Ptr, reflect.Interface:
		if v.IsNil() {
			return nil
		}
		return walkValue(v.Elem(), depth+1, visit)
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			if err := walkValue(v.Index(i), depth, visit); err != nil {
				return err
			}
		}
		return nil
	case reflect.Struct:
		if err := visit(v); err != nil {
			return err
		}
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			if t.Field(i).PkgPath != "" {
				continue
			}
			if err := walkValue(v.Field(i), depth, visit); err != nil {
				return err
			}
		}
		return nil
	}
	return nil
}

// visit applies the policy to one node of the parsed tree.
func (p *Policy) visit(rv reflect.Value) error {
	switch rv.Type().Name() {
	case "RangeVar":
		schema := rv.FieldByName("Schemaname").String()
		if schema == "" {
			return NewError(CodeUnqualifiedTable, "table references must be schema-qualified")
		}
		if !p.allowsSchema(schema) {
			return NewError(CodeSchemaNotAllowed, "schema "+schema+" is outside the read-only policy")
		}
	case "FuncCall", "Aggref", "WindowFunc":
		fn, ok := functionName(rv)
		if !ok {
			return NewError(CodeFunctionNotAllowed, "function call is outside the read-only policy")
		}
		if !p.allowsFunction(fn) {
			return NewError(CodeFunctionNotAllowed, "function "+fn+" is outside the read-only policy")
		}
	default:
		if deniedNodes[rv.Type().Name()] {
			return NewError(CodeStatementNotAllowed, rv.Type().Name()+" is outside the read-only policy")
		}
	}
	return nil
}

// functionName extracts the single unqualified function name of a FuncCall,
// Aggref or WindowFunc node; anything else is outside the policy.
func functionName(rv reflect.Value) (string, bool) {
	field := rv.FieldByName("Funcname")
	if !field.IsValid() {
		field = rv.FieldByName("Func")
	}
	if !field.IsValid() {
		return "", false
	}
	var elem reflect.Value
	switch field.Kind() {
	case reflect.Slice:
		if field.Len() != 1 {
			return "", false
		}
		elem = field.Index(0)
	default:
		elem = field
	}
	msg, ok := nodePayload(elem)
	if !ok || msg.Type().Name() != "String" {
		return "", false
	}
	sval := msg.FieldByName("Sval")
	if !sval.IsValid() || sval.Kind() != reflect.String {
		return "", false
	}
	return strings.ToLower(sval.String()), true
}
