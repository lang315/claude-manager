package account

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lang315/claude-manager/internal/fixture"
)

// loginBook is signInBook's claude (bob's sign-in, "bob-1") on switchBook's
// accounts: alice in use, bob added with the login bob-at.
func loginBook(t *testing.T) (*Book, *Memory, string) {
	t.Helper()
	b, v, _, f := switchBook(t)
	f.who["bob-1"] = bob
	seen := filepath.Join(t.TempDir(), "seen.json")
	b.Claude = func() (string, error) {
		return fixture.FakeClaude(t, fixture.Claude{Link: signLink, Login: bobsLoginFile(t), OAuthAccount: bobAccount, Seen: seen}), nil
	}
	return b, v, seen
}

// signInWith runs a sign-in with o to its end, typing the right code.
func signInWith(t *testing.T, b *Book, o SignInOptions) Event {
	t.Helper()
	evs := make(chan Event, 8)
	s, err := b.SignInWith(ctx, o, func(e Event) { evs <- e })
	if err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case e := <-evs:
			switch {
			case e.AsksCode:
				must(t, s.Code("good"))
			case e.Done:
				return e
			}
		case <-time.After(10 * time.Second):
			t.Fatal("no end in 10 s")
		}
	}
}

func savedAccess(t *testing.T, v *Memory, key string) string {
	t.Helper()
	l, err := parseLogin(get(t, v, ParkService, key))
	must(t, err)
	return l.AccessToken
}

func accountOf(t *testing.T, b *Book, key string) Account {
	t.Helper()
	got, err := b.Blocks()
	must(t, err)
	for _, a := range got {
		if a.Key() == key && a.Added {
			return a
		}
	}
	t.Fatalf("no added %s", key)
	return Account{}
}

// claude-swap 6d25026: an account with no slot gets the next one, stored and
// not switched to.
func TestLoginAddsANewAccount(t *testing.T) {
	b, v, _ := loginBook(t)
	must(t, b.Remove(bob.Key()))
	e := signInWith(t, b, SignInOptions{Rules: true})
	if e.Err != nil || e.Outcome != LoginAdded || e.Account.Key() != bob.Key() || savedAccess(t, v, bob.Key()) != "bob-1" {
		t.Fatalf("%+v", e)
	}
	if l, _ := parseLogin(get(t, v, liveDefault, "me")); l.AccessToken != "alice-at" {
		t.Errorf("Claude Code's login moved to %q", l.AccessToken)
	}
}

// A healthy stored login is kept, unless the slot was named or it is dead.
func TestLoginKeepsAHealthyLogin(t *testing.T) {
	b, v, _ := loginBook(t)
	e := signInWith(t, b, SignInOptions{Rules: true})
	if e.Err != nil || e.Outcome != LoginKept || e.Account.Key() != bob.Key() || savedAccess(t, v, bob.Key()) != "bob-at" {
		t.Fatalf("%+v saved %s", e, savedAccess(t, v, bob.Key()))
	}
	// Dead: the refresh token Anthropic refused is the saved one.
	b.mu.Lock()
	must(t, b.load())
	b.dead = map[string][32]byte{bob.Key(): sha256.Sum256([]byte("bob-rt"))}
	must(t, b.save())
	b.mu.Unlock()
	e = signInWith(t, b, SignInOptions{Rules: true})
	if e.Err != nil || e.Outcome != LoginUpdated || savedAccess(t, v, bob.Key()) != "bob-1" {
		t.Fatalf("dead: %+v saved %s", e, savedAccess(t, v, bob.Key()))
	}
}

func TestLoginNamedReplacesAHealthyLogin(t *testing.T) {
	b, v, _ := loginBook(t)
	target := accountOf(t, b, bob.Key())
	e := signInWith(t, b, SignInOptions{Rules: true, Target: &target})
	if e.Err != nil || e.Outcome != LoginUpdated || savedAccess(t, v, bob.Key()) != "bob-1" {
		t.Fatalf("%+v", e)
	}
}

// The account that comes back must be the slot's, the --email's, or nothing
// is stored; an --email matches however it is cased.
func TestLoginChecksWhoSignedIn(t *testing.T) {
	b, v, _ := loginBook(t)
	must(t, b.Remove(bob.Key()))
	carolAt := Account{AccountUUID: "carol", OrgUUID: "org-c", Email: "carol@example.com", Slot: 7}
	if e := signInWith(t, b, SignInOptions{Rules: true, Email: "carol@example.com"}); e.Err == nil || !strings.Contains(e.Err.Error(), "signed in as bob@example.com") || !strings.Contains(e.Err.Error(), "not carol@example.com") || !strings.Contains(e.Err.Error(), "Nothing was changed") {
		t.Errorf("--email: %+v", e)
	}
	if e := signInWith(t, b, SignInOptions{Rules: true, Target: &carolAt}); e.Err == nil || !strings.Contains(e.Err.Error(), "Account 7 is carol@example.com") {
		t.Errorf("named: %+v", e)
	}
	if _, err := v.Get(ParkService, bob.Key()); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob's login was stored: %v", err)
	}
	if e := signInWith(t, b, SignInOptions{Rules: true, Email: "BOB@example.com"}); e.Err != nil || e.Outcome != LoginAdded {
		t.Errorf("a cased --email: %+v", e)
	}
}

// A named slot is checked against the account it held when the command
// started, and must still hold it when the sign-in ends.
func TestLoginNamedSlotMovedOrRemoved(t *testing.T) {
	b, v, _ := loginBook(t)
	target := accountOf(t, b, bob.Key())
	must(t, b.Move(target.Slot, 9))
	if e := signInWith(t, b, SignInOptions{Rules: true, Target: &target}); e.Err == nil || !strings.Contains(e.Err.Error(), "removed or moved") {
		t.Errorf("moved: %+v", e)
	}
	must(t, b.Remove(bob.Key()))
	if e := signInWith(t, b, SignInOptions{Rules: true, Target: &target}); e.Err == nil || !strings.Contains(e.Err.Error(), "removed or moved") {
		t.Errorf("removed: %+v", e)
	}
	if _, err := v.Get(ParkService, bob.Key()); !errors.Is(err, ErrNotFound) {
		t.Errorf("a login was stored: %v", err)
	}
}

// The account in use that is not added is left to `add`.
func TestLoginLeavesTheAccountInUseToAdd(t *testing.T) {
	b, v, _ := loginBook(t)
	must(t, b.Remove(bob.Key()))
	must(t, os.WriteFile(b.Home.ClaudeJSON, []byte(`{"oauthAccount":`+bobAccount+`}`), 0o600)) // Claude Code is signed in as bob, not added
	e := signInWith(t, b, SignInOptions{Rules: true})
	if e.Err != nil || e.Outcome != LoginUnmanaged {
		t.Fatalf("%+v", e)
	}
	if _, err := v.Get(ParkService, bob.Key()); !errors.Is(err, ErrNotFound) {
		t.Errorf("stored: %v", err)
	}
}

// Signing the account in use in again rewrites the login Claude Code holds
// as well, so the two do not differ.
func TestLoginRewritesTheLoginInUse(t *testing.T) {
	b, v, _ := loginBook(t)
	must(t, b.Switch(ctx, bob.Key()))
	target := accountOf(t, b, bob.Key())
	e := signInWith(t, b, SignInOptions{Rules: true, Target: &target})
	if e.Err != nil || e.Outcome != LoginUpdated {
		t.Fatalf("%+v", e)
	}
	if l, _ := parseLogin(get(t, v, liveDefault, "me")); l.AccessToken != "bob-1" || savedAccess(t, v, bob.Key()) != "bob-1" {
		t.Errorf("live %q saved %q", l.AccessToken, savedAccess(t, v, bob.Key()))
	}
}

// --alias is set on the account stored, and one another account has is refused
// before anything is stored.
func TestLoginAlias(t *testing.T) {
	b, v, _ := loginBook(t)
	must(t, b.Remove(bob.Key()))
	if _, err := b.AddInUse(ctx); err != nil {
		t.Fatal(err)
	}
	must(t, b.SetAlias(alice.Key(), "work"))
	if e := signInWith(t, b, SignInOptions{Rules: true, Alias: "work"}); e.Err == nil || !strings.Contains(e.Err.Error(), "already has the alias") {
		t.Errorf("taken: %+v", e)
	}
	if _, err := v.Get(ParkService, bob.Key()); !errors.Is(err, ErrNotFound) {
		t.Errorf("stored under a refused alias: %v", err)
	}
	if e := signInWith(t, b, SignInOptions{Rules: true, Alias: "Home"}); e.Err != nil || accountOf(t, b, bob.Key()).Alias != "home" {
		t.Errorf("alias: %+v", e)
	}
}

// What claude is started with: the address and SSO passed on, no browser
// unless asked, and a folder of its own for Anthropic's profile store.
func TestSignInStartsClaudeAs(t *testing.T) {
	for name, c := range map[string]struct {
		o       SignInOptions
		args    string
		browser string // "" when unset
	}{
		"as the app":  {SignInOptions{}, "auth login --claudeai", ""},
		"no browser":  {SignInOptions{NoBrowser: true}, "auth login --claudeai", "true"},
		"email + sso": {SignInOptions{Email: "me@example.com", SSO: true, NoBrowser: true}, "auth login --claudeai --email me@example.com --sso", "true"},
	} {
		b, _, seen := loginBook(t)
		signInWith(t, b, c.o)
		var st fixture.Started
		raw, err := os.ReadFile(seen)
		must(t, err)
		must(t, json.Unmarshal(raw, &st))
		if strings.Join(st.Args, " ") != c.args || st.Browser != c.browser || st.BrowserSet != (c.browser != "") || !strings.HasPrefix(st.AnthropicConfigDir, b.Dir) {
			t.Errorf("%s: %+v", name, st)
		}
	}
}

// Before claude is asked anything: an alias that can't be, an address that
// isn't one, an account with no sign-in (an API key, a setup-token), or an
// address given beside the account it belongs to.
func TestLoginRefusesBeforeStarting(t *testing.T) {
	b, _, seen := loginBook(t)
	target := accountOf(t, b, bob.Key())
	key, token := target, target
	key.APIKey, token.Token = true, true
	for name, c := range map[string]struct {
		o    SignInOptions
		want string
	}{
		"alias":         {SignInOptions{Rules: true, Alias: "12"}, "all digits"},
		"address":       {SignInOptions{Rules: true, Email: "nobody"}, "isn't an email address"},
		"api key":       {SignInOptions{Rules: true, Target: &key}, "API key"},
		"setup-token":   {SignInOptions{Rules: true, Target: &token}, "added from a token"},
		"both":          {SignInOptions{Rules: true, Target: &target, Email: "bob@example.com"}, "can't be given with an account"},
		"kept: is fine": {SignInOptions{Rules: true, Target: &target}, ""},
	} {
		s, err := b.SignInWith(ctx, c.o, func(Event) {})
		if c.want == "" {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			s.Cancel()
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if raw, err := os.ReadFile(seen); err == nil && strings.Contains(string(raw), "--email") {
		t.Errorf("claude was started with a refused option: %s", raw)
	}
}
