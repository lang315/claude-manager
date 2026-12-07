package account

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// claude-swap c818f3f: usage.requestLog, off by default, writes one line per
// usage request: outcome, a 12-hex hash of the token (never the token), the
// account's slot, and the request-id and cf-ray headers.
func TestUsageRequestLog(t *testing.T) {
	b, _, _, f := switchBook(t)
	var log bytes.Buffer
	b.Log = &log
	f.usage["alice-at"], f.usage["bob-at"] = 10, 20
	f.usageHdr = map[string]string{"request-id": "req_01", "cf-ray": "8a1b-SJC"}
	usageLines := func() []string {
		var out []string
		for _, l := range strings.Split(log.String(), "\n") {
			if strings.Contains(l, "Usage request") {
				out = append(out, l)
			}
		}
		log.Reset()
		return out
	}
	tag := func(tok string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(tok)))[:12] }

	if _, err := b.Refresh(ctx, true); err != nil {
		t.Fatal(err)
	}
	if got := usageLines(); len(got) != 0 {
		t.Fatalf("logged while off: %q", got)
	}

	must(t, b.Set("usage.requestLog", "true"))
	if _, err := b.Refresh(ctx, true); err != nil {
		t.Fatal(err)
	}
	lines := usageLines()
	if len(lines) != 2 {
		t.Fatalf("lines %q", lines)
	}
	for _, tok := range []string{"alice-at", "bob-at"} {
		var l string
		for _, x := range lines {
			if strings.Contains(x, "token "+tag(tok)) {
				l = x
			}
		}
		if !strings.Contains(l, "Usage request: http-200 token "+tag(tok)) || !strings.Contains(l, "request-id req_01") || !strings.Contains(l, "cf-ray 8a1b-SJC") ||
			strings.Contains(l, tok) || strings.Contains(l, "example.com") || strings.Contains(l, "retry-after") {
			t.Errorf("%s: %q", tok, l)
		}
	}
	if !strings.Contains(strings.Join(lines, "\n"), " slot ") {
		t.Errorf("no slot in %q", lines)
	}

	f.status["bob-at"] = http.StatusTooManyRequests // Retry-After 600
	if _, err := b.Refresh(ctx, true); err != nil {
		t.Fatal(err)
	}
	var limited string
	for _, x := range usageLines() {
		if strings.Contains(x, "http-429") {
			limited = x
		}
	}
	if !strings.Contains(limited, "token "+tag("bob-at")) || !strings.Contains(limited, "retry-after 600") {
		t.Errorf("429 line %q", limited)
	}

	must(t, b.Set("usage.requestLog", "false"))
	if _, err := b.Refresh(ctx, true); err != nil {
		t.Fatal(err)
	}
	if got := usageLines(); len(got) != 0 {
		t.Errorf("logged after off: %q", got)
	}
}

// A header is the server's to write: only what an id or a number needs
// reaches the log, capped, so a folded header can't forge a line.
func TestLogSafe(t *testing.T) {
	for in, want := range map[string]string{"req_01-A.b:c": "req_01-A.b:c", "a\r\nforged line": "aforged line", "é-ok": "-ok", strings.Repeat("x", 100): strings.Repeat("x", 64)} {
		if got := logSafe(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
