package gomcppostgresreadonly_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	gomcppostgresreadonly "github.com/Trysac/u1303-go-mcp-postgres-readonly"
)

func TestAuditLogRecord(t *testing.T) {
	var buf bytes.Buffer
	clock := func() time.Time { return time.Unix(1700000000, 0).UTC() }
	log := gomcppostgresreadonly.NewAuditLogWithClock(&buf, clock)
	if err := log.Record("query", gomcppostgresreadonly.SQLHash("SELECT 1"), 2, 1500*time.Millisecond, "allow"); err != nil {
		t.Fatalf("Record error = %v", err)
	}
	line := strings.TrimSpace(buf.String())
	if strings.Contains(line, "SELECT") {
		t.Fatal("audit line must not contain SQL text or row data")
	}
	var entry struct {
		Time       string `json:"time"`
		Tool       string `json:"tool"`
		SQLHash    string `json:"sql_sha256"`
		Rows       int    `json:"rows"`
		DurationMs int64  `json:"duration_ms"`
		Verdict    string `json:"verdict"`
	}
	if err := json.Unmarshal([]byte(line), &entry); err != nil {
		t.Fatalf("audit line is not JSON: %v", err)
	}
	if entry.Time != "2023-11-14T22:13:20Z" {
		t.Fatalf("time = %q, want the injected clock value", entry.Time)
	}
	if entry.Tool != "query" || entry.Rows != 2 || entry.DurationMs != 1500 || entry.Verdict != "allow" {
		t.Fatalf("audit entry = %+v", entry)
	}
	if entry.SQLHash != gomcppostgresreadonly.SQLHash("SELECT 1") {
		t.Fatalf("sql_sha256 = %q, want the normalized SQL hash", entry.SQLHash)
	}
}

func TestAuditLogWriteError(t *testing.T) {
	log := gomcppostgresreadonly.NewAuditLogWithClock(errWriter{}, time.Now)
	if err := log.Record("query", "abc", 0, time.Millisecond, "deny"); err == nil {
		t.Fatal("Record must report write failures")
	}
}

func TestAuditLogNilWriter(t *testing.T) {
	if err := gomcppostgresreadonly.NewAuditLog(nil).Record("query", "abc", 0, time.Millisecond, "allow"); err != nil {
		t.Fatalf("Record with a nil writer = %v, want nil", err)
	}
}

func TestAuditLogNilClock(t *testing.T) {
	var buf bytes.Buffer
	log := gomcppostgresreadonly.NewAuditLogWithClock(&buf, nil)
	if err := log.Record("query", "abc", 0, time.Millisecond, "allow"); err != nil {
		t.Fatalf("Record with a nil clock = %v, want nil", err)
	}
	if buf.Len() == 0 {
		t.Fatal("a nil clock must fall back to the system clock")
	}
}

type errWriter struct{}

func (errWriter) Write(p []byte) (int, error) { return 0, errors.New("disk full") }
