package gomcppostgresreadonly_test

import (
	"errors"
	"strings"
	"testing"

	gomcppostgresreadonly "github.com/Trysac/u1303-go-mcp-postgres-readonly"
)

func TestNewErrorTruncatesMessage(t *testing.T) {
	err := gomcppostgresreadonly.NewError("parse_error", strings.Repeat("a", 300))
	if len(err.Message) != 200 {
		t.Fatalf("NewError message length = %d, want 200", len(err.Message))
	}
}

func TestErrorMessage(t *testing.T) {
	err := gomcppostgresreadonly.NewError("blank", "statement is blank")
	if got, want := err.Error(), "gomcppostgresreadonly: blank: statement is blank"; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	var target *gomcppostgresreadonly.Error
	if !errors.As(err, &target) {
		t.Fatal("errors.As must match the library error type")
	}
	if target.Code != "blank" {
		t.Fatalf("Code = %q, want %q", target.Code, "blank")
	}
}
