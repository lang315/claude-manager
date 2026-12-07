package account

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func apiOn(t *testing.T, h http.HandlerFunc) *API {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	a := NewAPI("9.9.9")
	a.Base, a.AuthBase = srv.URL, srv.URL
	return a
}

func TestUsageRequest(t *testing.T) {
	a := apiOn(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/oauth/usage" || r.Header.Get("Authorization") != "Bearer tok" ||
			r.Header.Get("anthropic-beta") != "oauth-2025-04-20" || r.Header.Get("User-Agent") != "claude-manager/9.9.9" {
			t.Errorf("request %s %s %v", r.Method, r.URL.Path, r.Header)
		}
		io.WriteString(w, `{"limits":[{"kind":"session","percent":12}]}`)
	})
	got, err := a.Usage(context.Background(), "tok")
	if err != nil || len(got) != 1 || got[0].Percent != 12 {
		t.Fatalf("Usage = %+v, %v", got, err)
	}
}

func TestProfile(t *testing.T) {
	a := apiOn(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/oauth/profile" {
			t.Errorf("path %s", r.URL.Path)
		}
		io.WriteString(w, `{"account":{"uuid":"acc","email_address":"me@example.com","full_name":"Me"},"organization":{"uuid":"org","name":"Acme"}}`)
	})
	got, err := a.Profile(context.Background(), "tok")
	want := Profile{AccountUUID: "acc", Email: "me@example.com", OrgUUID: "org", OrgName: "Acme"}
	if err != nil || got != want || got.Key() != "acc/org" {
		t.Fatalf("Profile = %+v, %v", got, err)
	}
	// As /api/oauth/profile answered on the user's Mac, 2026-10-28: "email".
	a = apiOn(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"account":{"uuid":"acc","email":"me@example.com","display_name":"Me"},"organization":{"uuid":"org","name":"Acme","rate_limit_tier":"x"}}`)
	})
	want.Tier = "x"
	if got, err := a.Profile(context.Background(), "tok"); err != nil || got != want {
		t.Fatalf("Profile of the real shape = %+v, %v", got, err)
	}
	a = apiOn(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{}`) })
	if _, err := a.Profile(context.Background(), "tok"); err == nil {
		t.Fatal("a profile with no account worked")
	}
}

func is(target error) func(error) bool {
	return func(err error) bool { return errors.Is(err, target) }
}

func refusedWith(msg string) func(error) bool {
	return func(err error) bool {
		var r *Refused
		return errors.As(err, &r) && r.Message == msg
	}
}

func TestRefusals(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		ok     func(error) bool
	}{
		{401, `{"type":"error","error":{"type":"authentication_error","message":"OAuth access token is invalid."}}`, is(ErrUnauthorized)},
		// claude-swap renews on 401 only: a 403 is a refusal, not a lapsed token.
		{403, `{"type":"error","error":{"type":"permission_error","message":"OAuth token does not meet scope requirement user:profile"}}`, is(ErrForbidden)},
		{403, `{"type":"error","error":{"type":"permission_error","message":"x","details":{"error_code":"oauth_not_allowed_for_organization"}}}`,
			refusedWith("x" + orgNote)},
		{403, `{"type":"error","error":{"type":"permission_error","message":"Verify your account","details":{"error_code":"verification_required"}}}`, refusedWith("Verify your account")},
		{401, `{"type":"error","error":{"type":"authentication_error","message":"OAuth authentication is currently not allowed for this organization."}}`,
			refusedWith("OAuth authentication is currently not allowed for this organization." + orgNote)},
		{500, `{"leak":"SECRET"}`, func(err error) bool { return err.Error() == "Anthropic answered 500." }},
	} {
		a := apiOn(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			io.WriteString(w, c.body)
		})
		if _, err := a.Usage(context.Background(), "tok"); err == nil || !c.ok(err) {
			t.Errorf("%d %s: err = %v", c.status, c.body, err)
		}
	}
}

func TestRateLimited(t *testing.T) {
	for header, want := range map[string]time.Duration{"120": 2 * time.Minute, "": 5 * time.Minute} {
		a := apiOn(t, func(w http.ResponseWriter, r *http.Request) {
			if header != "" {
				w.Header().Set("Retry-After", header)
			}
			w.WriteHeader(http.StatusTooManyRequests)
		})
		_, err := a.Usage(context.Background(), "tok")
		var rl *RateLimited
		if !errors.As(err, &rl) || rl.Wait != want {
			t.Errorf("Retry-After %q: err = %v, want a wait of %v", header, err, want)
		}
	}
}

func TestUnreachable(t *testing.T) {
	a := NewAPI("9.9.9")
	a.Base = "http://127.0.0.1:1"
	if _, err := a.Usage(context.Background(), "tok"); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("err = %v", err)
	}
}

func TestRenew(t *testing.T) {
	a := apiOn(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		want := map[string]string{"grant_type": "refresh_token", "refresh_token": "rt", "client_id": claudeCodeClient, "scope": "user:inference user:profile"}
		if r.Method != http.MethodPost || r.URL.Path != "/v1/oauth/token" || !maps.Equal(body, want) || r.Header.Get("User-Agent") != "claude-manager/9.9.9" {
			t.Errorf("request %s %s %v", r.Method, r.URL.Path, body)
		}
		io.WriteString(w, `{"access_token":"new","expires_in":28800,"refresh_token_expires_in":2592000}`)
	})
	got, err := a.Renew(context.Background(), login("old", "rt", t0), t0)
	if err != nil || got.AccessToken != "new" || got.RefreshToken != "rt" || got.ExpiresAt != t0.Add(8*time.Hour).UnixMilli() ||
		got.RefreshTokenExpiresAt != t0.Add(30*24*time.Hour).UnixMilli() || got.SubscriptionType != "max" {
		t.Fatalf("Renew = %+v, %v", got, err)
	}
}

// the identity fields are best-effort: a malformed one must not lose the rotated refresh token
func TestRenewIdentityIsBestEffort(t *testing.T) {
	for _, c := range []struct{ name, extra, acct, org string }{
		{"account array", `"account":[]`, "", ""},
		{"organization string", `"account":{"uuid":"u1"},"organization":"x"`, "u1", ""},
		{"well formed", `"account":{"uuid":"u1"},"organization":{"uuid":"o1"}`, "u1", "o1"},
	} {
		a := apiOn(t, func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, `{"access_token":"new","refresh_token":"rt2","expires_in":60,`+c.extra+`}`)
		})
		got, err := a.Renew(context.Background(), login("old", "rt", t0), t0)
		if err != nil || got.RefreshToken != "rt2" || got.TokenAccount != c.acct || got.TokenOrg != c.org {
			t.Errorf("%s: Renew = %+v, %v", c.name, got, err)
		}
	}
}

func TestRenewAsTheLoginsClient(t *testing.T) {
	a := apiOn(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["client_id"] != "other" {
			t.Errorf("client_id = %q", body["client_id"])
		}
		io.WriteString(w, `{"access_token":"new","refresh_token":"rt2","expires_in":60}`)
	})
	l := login("old", "rt", t0)
	l.ClientID = "other"
	if got, err := a.Renew(context.Background(), l, t0); err != nil || got.RefreshToken != "rt2" {
		t.Fatalf("Renew = %+v, %v", got, err)
	}
}

func TestRenewRefusals(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		ok     func(error) bool
	}{
		{400, `{"error":"invalid_grant","error_description":"Refresh token not found or invalid"}`, is(ErrInvalidGrant)},
		{401, `{"error":{"type":"invalid_grant"}}`, is(ErrInvalidGrant)},
		{403, `{"error":"invalid_grant"}`, is(ErrInvalidGrant)},
		{400, `{"error":"invalid_grant","error_description":"account_on_hold"}`, refusedWith("Your Anthropic account is on hold.")},
		{500, `{"access_token":"SECRET"}`, func(err error) bool { return err.Error() == "Anthropic answered 500." }},
		{200, `{}`, func(err error) bool { return err != nil && !strings.Contains(err.Error(), "SECRET") }},
	} {
		a := apiOn(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			io.WriteString(w, c.body)
		})
		if _, err := a.Renew(context.Background(), login("old", "rt", t0), t0); err == nil || !c.ok(err) {
			t.Errorf("%d %s: err = %v", c.status, c.body, err)
		}
	}
}

// claude-swap's tls-cert note: a refused certificate says so, not "couldn't reach".
func TestTLSRefused(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(srv.Close)
	a := NewAPI("test")
	a.Base = srv.URL
	if _, err := a.Usage(context.Background(), "tok"); !errors.Is(err, ErrTLS) {
		t.Errorf("err = %v", err)
	}
	a.Base = "http://127.0.0.1:1"
	if _, err := a.Usage(context.Background(), "tok"); !errors.Is(err, ErrUnreachable) {
		t.Errorf("err = %v", err)
	}
}

func TestStoreNote(t *testing.T) {
	if StoreNote(func(string) string { return "" }) != "" || StoreNote(func(string) string { return "/x" }) == "" {
		t.Error("StoreNote")
	}
}

// A renewal rotates the refresh token: one cut short by the reads' timeout
// would spend it unseen. It gets Claude Code's 30 seconds (claude-swap 8042fe0).
func TestRenewOutwaitsReads(t *testing.T) {
	a := apiOn(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		io.WriteString(w, `{"access_token":"new","expires_in":60,"limits":[]}`)
	})
	a.Client.Timeout = 50 * time.Millisecond
	if _, err := a.Usage(context.Background(), "tok"); err == nil {
		t.Error("a slow read wasn't cut short")
	}
	if got, err := a.Renew(context.Background(), login("old", "rt", t0), t0); err != nil || got.AccessToken != "new" {
		t.Errorf("Renew = %+v, %v", got, err)
	}
}

// A login with no refresh token is not posted: claude-swap's
// no_refresh_token, as final as a refused one.
func TestRenewWithoutRefreshToken(t *testing.T) {
	a := apiOn(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("posted an empty refresh token")
	})
	if _, err := a.Renew(context.Background(), login("old", "", t0), t0); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("err = %v", err)
	}
}

type deadlineSeer struct {
	http.RoundTripper
	left time.Duration
}

func (d *deadlineSeer) RoundTrip(r *http.Request) (*http.Response, error) {
	if t, ok := r.Context().Deadline(); ok {
		d.left = time.Until(t)
	}
	return d.RoundTripper.RoundTrip(r)
}

func TestRenewWaits30Seconds(t *testing.T) {
	a := apiOn(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"access_token":"new","expires_in":60}`)
	})
	seer := &deadlineSeer{RoundTripper: http.DefaultTransport}
	a.Client.Transport = seer
	if _, err := a.Renew(context.Background(), login("old", "rt", t0), t0); err != nil {
		t.Fatal(err)
	}
	if seer.left < 25*time.Second || seer.left > 30*time.Second {
		t.Errorf("the request had %v to be answered", seer.left)
	}
}
