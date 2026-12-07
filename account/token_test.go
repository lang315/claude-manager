package account

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const tokA, tokB = "sk-ant-oat01-aaaa", "sk-ant-oat01-bbbb"

func headers(fiveH, sevenD string, reset time.Time) map[string]string {
	r := strconv.FormatInt(reset.Unix(), 10)
	return map[string]string{
		"anthropic-ratelimit-unified-5h-utilization": fiveH, "anthropic-ratelimit-unified-5h-reset": r,
		"anthropic-ratelimit-unified-7d-utilization": sevenD, "anthropic-ratelimit-unified-7d-reset": r,
	}
}

func TestAddToken(t *testing.T) {
	b, v, _, _ := switchBook(t)
	for _, bad := range []string{"sk-ant-api03-x", "x", "sk-ant-oat01 x"} {
		if _, err := b.AddToken(bad, ""); !errors.Is(err, errNotSetupToken) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if _, err := b.AddToken(tokA, "noat"); !errors.Is(err, errTokenEmail) {
		t.Errorf("email: %v", err)
	}
	a, err := b.AddToken(" "+tokA+"\n", "")
	must(t, err)
	b2, err := b.AddToken(tokB, "")
	must(t, err)
	if a.Email != "setup-token-1@token.local" || b2.Email != "setup-token-2@token.local" || !a.Token || keyOf(a.OAuthAccount) != "" {
		t.Fatalf("a %+v b %+v", a, b2)
	}
	if l, _ := parseLogin(get(t, v, ParkService, a.Key())); l.AccessToken != tokA || l.RefreshToken != "" || !slices.Equal(l.Scopes, []string{"user:inference"}) {
		t.Errorf("saved %+v", l)
	}
	_, err = b.AddToken(tokB+"x", "setup-token-1@token.local")
	must(t, err)
	if l, _ := parseLogin(get(t, v, ParkService, a.Key())); l.AccessToken != tokB+"x" {
		t.Errorf("not replaced: %q", l.AccessToken)
	}
	blocks, _ := b.Blocks()
	if n := slices.IndexFunc(blocks, func(x Account) bool { return x.Email == "setup-token-3@token.local" }); n >= 0 {
		t.Error("re-adding made a new account")
	}
}

func TestProbe(t *testing.T) {
	b, _, _, f := switchBook(t)
	reset := t0.Add(2 * time.Hour)
	f.probe[tokA+" "+probeModel] = probeAnswer{headers: headers("0.42", "0.1", reset)}
	f.probe[tokA+" claude-fable-5-1"] = probeAnswer{headers: map[string]string{"anthropic-ratelimit-unified-7d_oi-utilization": "0.5"}}
	got, err := b.API.Probe(ctx, tokA, t0, true, nil)
	must(t, err)
	want := []Limit{{Kind: "session", Percent: 42, ResetsAt: reset}, {Kind: "weekly_all", Percent: 10, ResetsAt: reset}, {Kind: "weekly_scoped", Scope: "Fable", Percent: 50}}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
	// claude-swap fa6c4cb: a refusal's Retry-After moves only when Fable is
	// asked again; the window ends at its own reset.
	fableReset := strconv.FormatInt(t0.Add(48*time.Hour).Unix(), 10)
	f.probe[tokA+" claude-fable-5-1"] = probeAnswer{status: 429, headers: map[string]string{"anthropic-ratelimit-unified-status": "rejected", "Retry-After": "60", "anthropic-ratelimit-unified-7d_oi-reset": fableReset}}
	got, _ = b.API.Probe(ctx, tokA, t0, true, nil)
	if got[2] != (Limit{Kind: "weekly_scoped", Scope: "Fable", Percent: 100, ResetsAt: t0.Add(48 * time.Hour), ProbeAfter: t0.Add(time.Minute), Refused: true}) {
		t.Errorf("refused Fable: %+v", got)
	}
	f.probe[tokA+" "+probeModel] = probeAnswer{status: 429, headers: map[string]string{"anthropic-ratelimit-unified-status": "rejected", "anthropic-ratelimit-unified-reset": "1793016000"}}
	f.took()
	got, _ = b.API.Probe(ctx, tokA, t0, true, nil)
	if len(got) != 1 || got[0].Percent != 100 || got[0].ResetsAt.Unix() != 1793016000 || !got[0].Refused || got[0].Label() != "Session (5h) · refused" {
		t.Errorf("refused: %+v", got)
	}
	if c := f.took(); len(c) != 1 {
		t.Errorf("probed further after a refusal: %v", c)
	}
	f.probe[tokA+" "+probeModel] = probeAnswer{status: 429}
	if _, err := b.API.Probe(ctx, tokA, t0, true, nil); !errors.As(err, new(*RateLimited)) {
		t.Errorf("bare 429: %v", err)
	}
	if _, err := b.API.Probe(ctx, "other", t0, true, nil); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("401: %v", err)
	}
	f.probe[tokA+" "+probeModel] = probeAnswer{headers: map[string]string{"anthropic-ratelimit-unified-5h-utilization": "-0.1"}}
	delete(f.probe, tokA+" claude-fable-5-1")
	if _, err := b.API.Probe(ctx, tokA, t0, true, nil); err == nil {
		t.Error("no usable window read as a reading")
	}
}

// Off, a setup-token account asks nothing; on, the probe reads it.
func TestRefreshSetupToken(t *testing.T) {
	b, _, _, f := switchBook(t)
	f.usage["alice-at"], f.usage["bob-at"] = 10, 10
	_, err := b.AddToken(tokA, "ci@example.com")
	must(t, err)
	f.took()
	got, _ := b.Refresh(ctx, true)
	if a := blockOf(t, got, "ci@example.com"); a.Err != errNoProbe.Error() {
		t.Errorf("off: %+v", a)
	}
	for _, c := range f.took() {
		if strings.Contains(c, tokA) {
			t.Errorf("asked with the probe off: %s", c)
		}
	}
	s := DefaultAuto()
	s.Probe = true
	must(t, b.SetAuto(s))
	f.probe[tokA+" "+probeModel] = probeAnswer{headers: headers("0.3", "0.2", t0.Add(time.Hour))}
	got, _ = b.Refresh(ctx, true)
	if a := blockOf(t, got, "ci@example.com"); a.Err != "" || a.Limits[0].Percent != 30 {
		t.Errorf("on: %+v", a)
	}
}

// Switching onto a setup-token, then away: the token names its own
// account, never another with no refresh token.
func TestSwitchSetupTokens(t *testing.T) {
	b, v, _, f := switchBook(t)
	_, err := b.AddToken(tokA, "a@token.local")
	must(t, err)
	_, err = b.AddToken(tokB, "b@token.local")
	must(t, err)
	must(t, b.Switch(ctx, tokenUUID+"b@token.local/"))
	if l, _ := parseLogin(get(t, v, liveDefault, "me")); l.AccessToken != tokB {
		t.Fatalf("live %q", l.AccessToken)
	}
	s := DefaultAuto()
	s.Probe = true
	must(t, b.SetAuto(s))
	f.probe[tokB+" "+probeModel] = probeAnswer{headers: headers("0.3", "0.2", t0.Add(time.Hour))}
	f.took()
	got, _ := b.Refresh(ctx, true)
	if a := blockOf(t, got, "b@token.local"); !a.InUse || a.Err != "" {
		t.Errorf("token in use: %+v", a)
	}
	if slices.Contains(f.took(), "profile "+tokB) {
		t.Error("asked whose a setup-token is")
	}
	must(t, b.Switch(ctx, bob.Key()))
	if l, _ := parseLogin(get(t, v, ParkService, tokenUUID+"a@token.local/")); l.AccessToken != tokA {
		t.Errorf("a's token replaced by %q", l.AccessToken)
	}
	if l, _ := parseLogin(get(t, v, ParkService, tokenUUID+"b@token.local/")); l.AccessToken != tokB {
		t.Errorf("b's token %q", l.AccessToken)
	}
	blocks, _ := b.Blocks()
	if a := blockOf(t, blocks, "b@token.local"); !a.Token {
		t.Error("b is no longer a setup-token after being switched off")
	}
}

// A login with no refresh token that is no setup-token's is nobody's: it
// is never filed under a setup-token account.
func TestSwitchUnknownTokenlessLogin(t *testing.T) {
	b, v, _, _ := switchBook(t)
	_, err := b.AddToken(tokA, "a@token.local")
	must(t, err)
	must(t, v.Put(liveDefault, "me", []byte(`{"claudeAiOauth":{"accessToken":"sk-ant-oat01-gone"}}`)))
	must(t, b.Switch(ctx, bob.Key()))
	if kept, _ := b.UnclaimedLogins(); len(kept) != 1 {
		t.Fatalf("not kept as unclaimed: %+v", kept)
	}
	if l, _ := parseLogin(get(t, v, ParkService, tokenUUID+"a@token.local/")); l.AccessToken != tokA {
		t.Errorf("a's token replaced by %q", l.AccessToken)
	}
	if p := b.tokenOwner(Login{AccessToken: tokA, RefreshToken: "rt"}); p != nil {
		t.Error("a login with a refresh token taken for a setup-token")
	}
}

func TestUnclaimedKeptOrNothingSwitched(t *testing.T) {
	b, v, _, _ := switchBook(t)
	must(t, v.Put(liveDefault, "me", []byte(`{"claudeAiOauth":{"accessToken":"sk-ant-oat01-gone"}}`)))
	v.Fail = errors.New("locked")
	if err := b.Switch(ctx, bob.Key()); err == nil || !strings.Contains(err.Error(), "could not be kept") {
		t.Fatalf("err = %v", err)
	}
	v.Fail = nil
	if l, _ := parseLogin(get(t, v, liveDefault, "me")); l.AccessToken != "sk-ant-oat01-gone" {
		t.Error("switched without keeping the login")
	}
	must(t, b.Switch(ctx, bob.Key()))
	kept, _ := b.UnclaimedLogins()
	if len(kept) != 1 || kept[0].Why == "" || !kept[0].At.Equal(t0) {
		t.Fatalf("kept %+v", kept)
	}
	if err := b.PurgeUnclaimed("nope"); !errors.Is(err, errNoUnclaimed) {
		t.Errorf("purge nope: %v", err)
	}
	again := &Book{Dir: b.Dir, Vault: v, Now: b.Now}
	if k, _ := again.UnclaimedLogins(); len(k) != 1 {
		t.Errorf("not saved: %+v", k)
	}
	must(t, b.PurgeUnclaimed(kept[0].ID))
	if _, err := v.Get(UnclaimedService, kept[0].ID); !errors.Is(err, ErrNotFound) {
		t.Error("purged login left in the keychain")
	}
	if kept, _ := b.UnclaimedLogins(); len(kept) != 0 {
		t.Errorf("still listed: %+v", kept)
	}
}

// A failure to tell whose the login is, other than its lapse, refuses the
// switch: nothing is kept as unclaimed.
func TestUnclaimedOnlyForAnUnknownLogin(t *testing.T) {
	b, v, _, _ := switchBook(t)
	b.API.Base = "http://127.0.0.1:1"
	if err := b.Switch(ctx, bob.Key()); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("err = %v", err)
	}
	if kept, _ := b.UnclaimedLogins(); len(kept) != 0 {
		t.Errorf("kept %+v", kept)
	}
	if l, _ := parseLogin(get(t, v, liveDefault, "me")); l.AccessToken != "alice-at" {
		t.Error("switched")
	}
}

// A keychain that can't be read is said so, not taken for a lapsed token.
func TestReadTokenLockedKeychain(t *testing.T) {
	b, v, _, _ := newBook(t, newAnthropic())
	must(t, b.load())
	b.auto.Probe = true
	a := &Account{AccountUUID: tokenUUID + "t@x", Email: "t@x", Token: true}
	if _, err := b.readToken(ctx, a, t0); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("no saved token: %v", err)
	}
	b.Vault = lockedVault{v}
	if _, err := b.readToken(ctx, a, t0); !errors.Is(err, ErrLocked) {
		t.Fatalf("locked: %v", err)
	}
}

// A setup-token in use whose usage isn't read, by choice, is no sign of
// trouble: auto-switch holds on it, as on an API key, where claude-swap
// fails over after its unhealthy ticks.
func TestAutoHoldsOnAnUnprobedToken(t *testing.T) {
	b, _, _, f := switchBook(t)
	f.usage["bob-at"] = 10 // bob has room: failover would take him
	_, err := b.AddToken(tokB, "b@token.local")
	must(t, err)
	must(t, b.Switch(ctx, tokenUUID+"b@token.local/"))
	var told []string
	b.Events = func(title, body string) {
		if title == "Auto-switch holds" {
			told = append(told, body)
		}
	}
	s := DefaultAuto()
	s.On = true
	must(t, b.SetAuto(s))
	var d Decision
	for m := 1; m <= 10; m++ {
		b.Now = func() time.Time { return t0.Add(time.Duration(m) * time.Minute) }
		b.Refresh(ctx, true)
		if d, _ = b.AutoSwitch(ctx); d.To != "" {
			t.Fatalf("moved off the token at minute %d: %+v", m, d)
		}
	}
	if d.Why != errTokenUnread.Error() {
		t.Errorf("why %q", d.Why)
	}
	if len(told) != 1 || !strings.Contains(told[0], "b@token.local") {
		t.Errorf("told %q, want the hold once", told)
	}
}

// claude-swap fa6c4cb: the Fable request is the caller's to ask for, and is
// not sent for a window known to be spent.
func TestProbeFable(t *testing.T) {
	b, _, _, f := switchBook(t)
	main := headers("0.42", "0.1", t0.Add(2*time.Hour))
	fable := tokA + " claude-fable-5-1"
	reset := t0.Add(48 * time.Hour)
	spent := map[string]string{"anthropic-ratelimit-unified-7d_oi-utilization": "0.3", "anthropic-ratelimit-unified-7d_oi-status": "rejected",
		"anthropic-ratelimit-unified-7d_oi-reset": strconv.FormatInt(reset.Unix(), 10)}
	f.probe[tokA+" "+probeModel] = probeAnswer{headers: main}
	f.probe[fable] = probeAnswer{headers: map[string]string{"anthropic-ratelimit-unified-7d_oi-utilization": "0.5"}}
	asked := func() bool {
		for _, c := range f.took() {
			if c == "probe "+fable {
				return true
			}
		}
		return false
	}
	fableOf := func(got []Limit) (Limit, bool) {
		for _, l := range got {
			if l.Scope == "Fable" {
				return l, true
			}
		}
		return Limit{}, false
	}

	f.took()
	got, _ := b.API.Probe(ctx, tokA, t0, false, nil)
	if _, ok := fableOf(got); ok || asked() {
		t.Errorf("Fable asked with it off: %+v", got)
	}

	// A bucket marked spent by its own status, though served: 100%, to its
	// own reset, and not asked again until then.
	f.probe[fable] = probeAnswer{headers: spent}
	got, _ = b.API.Probe(ctx, tokA, t0, true, nil)
	if l, _ := fableOf(got); l != (Limit{Kind: "weekly_scoped", Scope: "Fable", Percent: 100, ResetsAt: reset, ProbeAfter: reset}) {
		t.Errorf("spent: %+v", l)
	}
	l, _ := fableOf(got)
	f.took()
	got, _ = b.API.Probe(ctx, tokA, t0.Add(time.Hour), true, []Limit{l})
	if k, ok := fableOf(got); !ok || k != l || asked() {
		t.Errorf("paused: %+v", got)
	}
	got, _ = b.API.Probe(ctx, tokA, reset.Add(time.Second), true, []Limit{l})
	if !asked() {
		t.Error("asked no more once it reset")
	}
	// A pause is no longer than a week, so an imported one beyond it is no pause.
	far := l
	far.ProbeAfter, far.ResetsAt = t0.Add(30*24*time.Hour), t0.Add(30*24*time.Hour)
	b.API.Probe(ctx, tokA, t0, true, []Limit{far})
	if !asked() {
		t.Error("paused for longer than a week")
	}

	// A refusal that names another limit isn't Fable's.
	f.probe[fable] = probeAnswer{status: 429, headers: map[string]string{"anthropic-ratelimit-unified-status": "rejected",
		"anthropic-ratelimit-unified-representative-claim": "five_hour", "Retry-After": "60", "anthropic-ratelimit-unified-7d_oi-utilization": "0.3"}}
	got, _ = b.API.Probe(ctx, tokA, t0, true, nil)
	if l, _ := fableOf(got); l.Percent != 30 || !l.ProbeAfter.IsZero() || l.Refused {
		t.Errorf("another limit's refusal: %+v", l)
	}
	f.probe[fable] = probeAnswer{status: 429, headers: map[string]string{"anthropic-ratelimit-unified-status": "rejected", "anthropic-ratelimit-unified-representative-claim": "five_hour"}}
	if got, _ = b.API.Probe(ctx, tokA, t0, true, nil); len(got) != 2 {
		t.Errorf("another limit's refusal, no figure: %+v", got)
	}
	// Its own claim, or none, is.
	f.probe[fable] = probeAnswer{status: 429, headers: map[string]string{"anthropic-ratelimit-unified-status": "rejected",
		"anthropic-ratelimit-unified-representative-claim": "seven_day_overage_included", "anthropic-ratelimit-unified-reset": strconv.FormatInt(reset.Unix(), 10)}}
	got, _ = b.API.Probe(ctx, tokA, t0, true, nil)
	if l, _ := fableOf(got); l != (Limit{Kind: "weekly_scoped", Scope: "Fable", Percent: 100, ResetsAt: reset, ProbeAfter: reset, Refused: true}) {
		t.Errorf("own claim, the unified reset: %+v", l)
	}

	// No reset and no Retry-After: an hour. A Retry-After past a week: a week.
	f.probe[fable] = probeAnswer{status: 429, headers: map[string]string{"anthropic-ratelimit-unified-status": "rejected"}}
	got, _ = b.API.Probe(ctx, tokA, t0, true, nil)
	if l, _ := fableOf(got); !l.ProbeAfter.Equal(t0.Add(time.Hour)) || !l.ResetsAt.IsZero() {
		t.Errorf("no reset: %+v", l)
	}
	f.probe[fable] = probeAnswer{status: 429, headers: map[string]string{"anthropic-ratelimit-unified-status": "rejected", "Retry-After": strconv.Itoa(30 * 86400)}}
	got, _ = b.API.Probe(ctx, tokA, t0, true, nil)
	if l, _ := fableOf(got); !l.ProbeAfter.Equal(t0.Add(7 * 24 * time.Hour)) {
		t.Errorf("a month: %+v", l)
	}

	// A main probe that was refused, or served and rejected, has Fable not
	// asked; a paused row is still kept.
	f.probe[fable] = probeAnswer{headers: spent}
	f.probe[tokA+" "+probeModel] = probeAnswer{status: 429, headers: map[string]string{"anthropic-ratelimit-unified-status": "rejected", "anthropic-ratelimit-unified-reset": "1793016000"}}
	f.took()
	got, _ = b.API.Probe(ctx, tokA, t0, true, []Limit{l0(reset)})
	if asked() || len(got) != 2 || got[1].Scope != "Fable" || got[1].ProbeAfter.IsZero() {
		t.Errorf("main refused: %+v", got)
	}
	served := map[string]string{"anthropic-ratelimit-unified-status": "rejected"}
	for k, v := range main {
		served[k] = v
	}
	f.probe[tokA+" "+probeModel] = probeAnswer{headers: served}
	f.took()
	if got, _ = b.API.Probe(ctx, tokA, t0, true, nil); asked() || len(got) != 2 {
		t.Errorf("main served and rejected: %+v", got)
	}
}

func l0(reset time.Time) Limit {
	return Limit{Kind: "weekly_scoped", Scope: "Fable", Percent: 100, ResetsAt: reset, ProbeAfter: reset}
}

// The Fable request needs usage.fableProbe and usage.headerProbe both, and a
// spent window it read is not asked about again by the next refresh.
func TestRefreshFableProbe(t *testing.T) {
	b, _, _, f := switchBook(t)
	f.usage["alice-at"], f.usage["bob-at"] = 10, 10
	_, err := b.AddToken(tokA, "ci@example.com")
	must(t, err)
	reset := t0.Add(48 * time.Hour)
	fable := "probe " + tokA + " claude-fable-5-1"
	f.probe[tokA+" "+probeModel] = probeAnswer{headers: headers("0.3", "0.2", t0.Add(time.Hour))}
	f.probe[tokA+" claude-fable-5-1"] = probeAnswer{status: 429, headers: map[string]string{"anthropic-ratelimit-unified-status": "rejected",
		"anthropic-ratelimit-unified-7d_oi-reset": strconv.FormatInt(reset.Unix(), 10)}}
	asked := func() bool { return slices.Contains(f.took(), fable) }
	fableRow := func() (Limit, bool) {
		got, _ := b.Blocks()
		for _, l := range blockOf(t, got, "ci@example.com").Limits {
			if l.Scope == "Fable" {
				return l, true
			}
		}
		return Limit{}, false
	}

	must(t, b.Set("usage.fableProbe", "true")) // headerProbe still off: nothing is asked
	b.Refresh(ctx, true)
	if asked() {
		t.Error("asked with the header probe off")
	}
	must(t, b.Set("usage.headerProbe", "true"))
	must(t, b.Set("usage.fableProbe", "false"))
	f.took()
	b.Refresh(ctx, true)
	if asked() {
		t.Error("asked with the Fable probe off")
	}
	if _, ok := fableRow(); ok {
		t.Error("a Fable row with the probe off")
	}
	must(t, b.Set("usage.fableProbe", "true"))
	b.Refresh(ctx, true)
	if !asked() {
		t.Error("not asked with both on")
	}
	if l, ok := fableRow(); !ok || l.Percent != 100 || !l.ProbeAfter.Equal(reset) {
		t.Errorf("on: %+v", l)
	}
	b.Refresh(ctx, true)
	if asked() {
		t.Error("asked again while spent")
	}
	if _, ok := fableRow(); !ok {
		t.Error("the spent row was dropped")
	}
	again := &Book{Dir: b.Dir, Vault: b.Vault, Now: b.Now, API: b.API}
	if got, _ := again.Blocks(); !slices.ContainsFunc(blockOf(t, got, "ci@example.com").Limits, func(l Limit) bool { return l.ProbeAfter.Equal(reset) }) {
		t.Error("the pause isn't kept")
	}
}
