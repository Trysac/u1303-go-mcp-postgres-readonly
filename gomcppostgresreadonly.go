package gomcppostgresreadonly

// Machine-readable error codes carried by [Error].
const (
	// CodeBlank rejects empty or whitespace-only input.
	CodeBlank = "blank"
	// CodeTooLong rejects input above the configured size limit.
	CodeTooLong = "input_too_long"
	// CodeParse rejects statements that do not parse as PostgreSQL SQL.
	CodeParse = "parse_error"
	// CodeMultiple rejects more (or fewer) than one statement.
	CodeMultiple = "multiple_statements"
	// CodeNotSelect rejects statements that are not a plain SELECT.
	CodeNotSelect = "not_a_select"
	// CodeStatementNotAllowed rejects statement nodes outside the policy.
	CodeStatementNotAllowed = "statement_not_allowed"
	// CodeFunctionNotAllowed rejects functions outside the allowlist.
	CodeFunctionNotAllowed = "function_not_allowed"
	// CodeSchemaNotAllowed rejects schemas outside the allowlist.
	CodeSchemaNotAllowed = "schema_not_allowed"
	// CodeUnqualifiedTable rejects unqualified table references.
	CodeUnqualifiedTable = "unqualified_table"
	// CodeConnect reports invalid connection settings.
	CodeConnect = "connect_error"
	// CodeTimeout reports a canceled or timed-out statement.
	CodeTimeout = "timeout"
	// CodeQueryFailed reports any other execution failure.
	CodeQueryFailed = "query_failed"
	// CodeAudit reports an audit-log failure.
	CodeAudit = "audit_error"
)

// maxErrorDetail bounds how much detail an error message may carry.
const maxErrorDetail = 200

// Error is the library's base error. Code is a stable machine-readable
// identifier; Message never contains more than 200 characters of input.
type Error struct {
	Code    string
	Message string
}

// NewError returns an *Error with code and message, truncating the message to
// the library's detail limit.
func NewError(code, message string) *Error {
	if len(message) > maxErrorDetail {
		message = message[:maxErrorDetail]
	}
	return &Error{Code: code, Message: message}
}

// Error implements the error interface with a stable, greppable format.
func (e *Error) Error() string {
	return "gomcppostgresreadonly: " + e.Code + ": " + e.Message
}
