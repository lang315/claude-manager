package account

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"strings"
)

// usage reads a's limits with token. With usage.requestLog on, it logs one
// line for the request (claude-swap c818f3f), so a 429 can be traced to the
// token, account and process that sent it.
func (b *Book) usage(ctx context.Context, a *Account, token string) ([]Limit, error) {
	if !b.settings().RequestLog {
		return b.API.Usage(ctx, token)
	}
	return b.API.UsageSeen(ctx, token, func(outcome string, h http.Header) {
		sum := sha256.Sum256([]byte(token))
		line := "Usage request: " + outcome + " token " + hex.EncodeToString(sum[:])[:12] // a hash, never the token
		if a.Slot > 0 {                                                                   // no email: a line safe to paste
			line += fmt.Sprintf(" slot %d", a.Slot)
		}
		line += fmt.Sprintf(" pid %d", os.Getpid())
		for _, name := range []string{"request-id", "x-request-id", "cf-ray"} {
			if v := logSafe(h.Get(name)); v != "" {
				line += " " + name + " " + v
			}
		}
		if outcome == "http-429" {
			if v := logSafe(h.Get("Retry-After")); v != "" {
				line += " retry-after " + v
			}
		}
		b.logf("%s", line)
	})
}

// logSafe makes a server-controlled header value fit one log line: ASCII
// letters, digits and " ._:-" only, so a folded header can't forge a line,
// cut to 64.
func logSafe(v string) string {
	var out strings.Builder
	for _, c := range v {
		if c < 0x80 && (c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || strings.ContainsRune(" ._:-", c)) {
			out.WriteRune(c)
		}
	}
	s := out.String()
	return strings.TrimSpace(s[:min(len(s), 64)])
}
