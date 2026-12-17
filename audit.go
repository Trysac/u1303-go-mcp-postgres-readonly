package gomcppostgresreadonly

import (
	"encoding/json"
	"io"
	"sync"
	"time"
)

// Verdicts written to the audit log.
const (
	VerdictAllow = "allow"
	VerdictDeny  = "deny"
	VerdictError = "error"
)

// AuditEntry is one JSON audit line: time, tool, normalized SQL hash, row
// count, duration and verdict. It never contains row data or SQL text.
type AuditEntry struct {
	Time       string `json:"time"`
	Tool       string `json:"tool"`
	SQLHash    string `json:"sql_sha256"`
	Rows       int    `json:"rows"`
	DurationMs int64  `json:"duration_ms"`
	Verdict    string `json:"verdict"`
}

// AuditLog writes one JSON line per tool call.
type AuditLog struct {
	mu  sync.Mutex
	w   io.Writer
	now func() time.Time
}

// NewAuditLog returns an AuditLog writing to w with the system clock.
func NewAuditLog(w io.Writer) *AuditLog {
	return NewAuditLogWithClock(w, time.Now)
}

// NewAuditLogWithClock returns an AuditLog with an injected clock, so tests
// are deterministic.
func NewAuditLogWithClock(w io.Writer, now func() time.Time) *AuditLog {
	if now == nil {
		now = time.Now
	}
	return &AuditLog{w: w, now: now}
}

// Record writes one audit line and returns the write error, if any.
func (a *AuditLog) Record(tool, sqlHash string, rows int, duration time.Duration, verdict string) error {
	if a == nil || a.w == nil {
		return nil
	}
	entry := AuditEntry{
		Time:       a.now().UTC().Format(time.RFC3339),
		Tool:       tool,
		SQLHash:    sqlHash,
		Rows:       rows,
		DurationMs: duration.Milliseconds(),
		Verdict:    verdict,
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return NewError(CodeAudit, "audit encoding failed")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := a.w.Write(append(line, '\n')); err != nil {
		return NewError(CodeAudit, "audit write failed")
	}
	return nil
}
