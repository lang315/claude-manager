package account

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// claude-swap's header probe (oauth.py request_usage_via_probe): the usage
// endpoint doesn't answer a setup-token, but every /v1/messages answer
// carries the account's unified 5h and 7d utilization; a model's own
// weekly window comes only on that model's answers.
const (
	probeModel   = "claude-haiku-5-5"
	probeVersion = "2023-06-01"
	probeSystem  = "You are Claude Code, Anthropic's official CLI for Claude." // OAuth inference needs Claude Code's prompt
)

// probeScoped is each model probed for its own weekly window: its header
// bucket, the name the usage endpoint gives that window, and the
// representative claim the headers give when it is the limit in question
// (Claude Code labels Fable's the "Fable limit").
var probeScoped = []struct{ model, bucket, name, claim string }{{"claude-fable-5-1", "7d_oi", "Fable", "seven_day_overage_included"}}

const (
	scopedRetry    = time.Hour          // a spent window that names no reset nor Retry-After: asked again after this
	scopedMaxPause = 7 * 24 * time.Hour // no pause is longer than a weekly window
)

// Probe reads token's limits from the rate-limit headers of 1-token
// requests: a Haiku one for the 5h and 7d windows, then, with fable (the
// opt-in usage.fableProbe, a request of its own on Fable's quota), one per
// scoped model. A 429 refusing the account reads as its five-hour window at
// 100% until the refusal ends.
//
// A scoped window read as spent (claude-swap fa6c4cb) is 100%, ends at its
// own reset and carries ProbeAfter: usage only rises within a window, so
// until then another request could only be refused or billed to usage
// credits. last, the account's stored reading, is where that is found: a
// paused row is kept as it is, not asked about. None is sent for a main
// probe that was refused or served as rejected: the account is past a
// limit of its own.
func (a *API) Probe(ctx context.Context, token string, now time.Time, fable bool, last []Limit) ([]Limit, error) {
	h, status, err := a.probe(ctx, token, probeModel)
	if err != nil {
		return nil, err
	}
	var out []Limit
	rejected := h.Get("anthropic-ratelimit-unified-status") == "rejected"
	if refused(h, status) {
		out = []Limit{{Kind: "session", Percent: 100, ResetsAt: refusalEnds(h, now), Refused: true}}
	} else {
		if status != http.StatusOK {
			return nil, probeError(status, h)
		}
		for _, w := range []struct{ bucket, kind string }{{"5h", "session"}, {"7d", "weekly_all"}} {
			if l, ok := unified(h, w.bucket, w.kind, ""); ok {
				out = append(out, l)
			}
		}
	}
	for _, s := range probeScoped {
		if !fable {
			break
		}
		if l, ok := pausedScoped(last, s.name, now); ok {
			out = append(out, l)
			continue
		}
		if rejected {
			continue
		}
		h, status, err := a.probe(ctx, token, s.model)
		if err == nil && (status == http.StatusOK || refused(h, status)) {
			if l, ok := scopedLimit(h, status, s.bucket, s.name, s.claim, now); ok {
				out = append(out, l)
			}
		}
	}
	if len(out) == 0 {
		return nil, errNoLimits
	}
	return out, nil
}

// pausedScoped is the stored row for the window name while its probe is
// paused: ProbeAfter ahead, no more than a week away (a reading imported
// from another machine can carry anything), and the window's own reset not
// passed.
func pausedScoped(last []Limit, name string, now time.Time) (Limit, bool) {
	for _, l := range last {
		if l.Kind == "weekly_scoped" && l.Scope == name && l.ProbeAfter.After(now) && !l.ProbeAfter.After(now.Add(scopedMaxPause)) &&
			(l.ResetsAt.IsZero() || now.Before(l.ResetsAt)) {
			return l, true
		}
	}
	return Limit{}, false
}

// scopedLimit is the window a scoped model's answer reports, if it reports
// one. It is spent when the unified status is rejected for it, when the
// window's own status is, or at 100%: Claude Code reads a rejected status
// as "at or past its limit", and a served one as run on usage credits, so
// either way no further request is sent before ProbeAfter. The unified
// status is for this window only when its representative claim names it
// or there is none: one that names another limit (the 5h window filling,
// the credits running out) is not, and the window reads from its own
// headers alone. A wrongly spent window stays so until ProbeAfter; a
// wrongly open one costs a request the next poll corrects.
func scopedLimit(h http.Header, status int, bucket, name, claim string, now time.Time) (Limit, bool) {
	base := "anthropic-ratelimit-unified-" + bucket
	l, ok := unified(h, bucket, "weekly_scoped", name)
	own := h.Get("anthropic-ratelimit-unified-status") == "rejected" && slices.Contains([]string{"", claim}, h.Get("anthropic-ratelimit-unified-representative-claim"))
	if !own && h.Get(base+"-status") != "rejected" && !(ok && l.Percent >= 100) {
		return l, ok
	}
	// A refusal's Retry-After moves only ProbeAfter: as the reset it would
	// end before the window does.
	var retry time.Duration
	l = Limit{Kind: "weekly_scoped", Scope: name, Percent: max(l.Percent, 100), ResetsAt: epoch(h.Get(base + "-reset"))}
	if own {
		retry = retrySeconds(h)
		if l.ResetsAt.IsZero() {
			l.ResetsAt = epoch(h.Get("anthropic-ratelimit-unified-reset"))
		}
		l.Refused = status == http.StatusTooManyRequests
	}
	l.ProbeAfter = probeAfter(now, l.ResetsAt, retry)
	return l, true
}

// probeAfter is when a window just read as spent is asked about again: the
// server's Retry-After, else its reset, else in an hour; never past the
// reset (the row says nothing after it) nor more than a week away.
func probeAfter(now, resets time.Time, retry time.Duration) time.Time {
	until := now.Add(scopedRetry)
	switch {
	case retry > 0:
		until = now.Add(retry)
	case !resets.IsZero():
		until = resets
	}
	if !resets.IsZero() && resets.Before(until) {
		until = resets
	}
	return minTime(until, now.Add(scopedMaxPause))
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func (a *API) probe(ctx context.Context, token, model string) (http.Header, int, error) {
	body, _ := json.Marshal(map[string]any{"model": model, "max_tokens": 1, "system": probeSystem,
		"messages": []map[string]string{{"role": "user", "content": "hi"}}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.Base+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	req.Header.Set("anthropic-version", probeVersion)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", a.Agent)
	start := time.Now()
	resp, err := a.Client.Do(req)
	a.debug(req, resp, start)
	if err != nil {
		return nil, 0, unreachable(err)
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	return resp.Header, resp.StatusCode, nil
}

func refused(h http.Header, status int) bool {
	return status == http.StatusTooManyRequests && h.Get("anthropic-ratelimit-unified-status") == "rejected"
}

// refusalEnds is when a refusal lifts: Retry-After from now, else the
// unified reset.
func refusalEnds(h http.Header, now time.Time) time.Time {
	if d := retrySeconds(h); d > 0 {
		return now.Add(d)
	}
	return epoch(h.Get("anthropic-ratelimit-unified-reset"))
}

// retrySeconds is a refusal's Retry-After, 0 where it gives none.
func retrySeconds(h http.Header) time.Duration {
	if s, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After"))); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	return 0
}

func probeError(status int, h http.Header) error {
	switch status {
	case http.StatusTooManyRequests:
		return &RateLimited{Wait: retryAfter(h.Get("Retry-After"))}
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrUnauthorized
	}
	return refusal(status, nil)
}

// unified reads one bucket of the unified headers: utilization a 0–1
// fraction, reset epoch seconds.
func unified(h http.Header, bucket, kind, scope string) (Limit, bool) {
	base := "anthropic-ratelimit-unified-" + bucket
	f, err := strconv.ParseFloat(h.Get(base+"-utilization"), 64)
	if err != nil || f < 0 || math.IsInf(f, 0) || math.IsNaN(f) {
		return Limit{}, false
	}
	return Limit{Kind: kind, Scope: scope, Percent: math.Min(math.Round(f*10000)/100, 100), ResetsAt: epoch(h.Get(base + "-reset"))}, true
}

func epoch(s string) time.Time {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || f <= 0 || math.IsInf(f, 0) {
		return time.Time{}
	}
	return time.Unix(int64(f), 0).UTC()
}
