package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lang315/claude-manager/account"
	"github.com/lang315/claude-manager/internal/fixture"
	"github.com/lang315/claude-manager/store"
)

func TestAddAndTune(t *testing.T) {
	a := newApp(t)
	if code, out, errs := a.run(t, "", "add", "--slot", "5", "--alias", "me"); code != ok || !strings.Contains(out, "Added alice@example.com in slot 5") {
		t.Fatalf("add: %d %s %s", code, out, errs)
	}
	accts, _ := a.b.Blocks()
	i := slices.IndexFunc(accts, func(x account.Account) bool { return x.Email == "alice@example.com" })
	if accts[i].Slot != 5 || accts[i].Alias != "me" {
		t.Errorf("alice %+v", accts[i])
	}
	for _, c := range [][]string{{"disable", "bob@example.com"}, {"threshold", "bob@example.com", "85"}, {"priority", "bob@example.com", "7"}} {
		if code, _, errs := a.run(t, "", c...); code != ok {
			t.Fatalf("%v: %s", c, errs)
		}
	}
	accts, _ = a.b.Blocks()
	i = slices.IndexFunc(accts, func(x account.Account) bool { return x.Email == "bob@example.com" })
	if b := accts[i]; !b.AutoOff || b.Line != 85 || b.Priority != 7 {
		t.Errorf("bob %+v", b)
	}
	if _, out, _ := a.run(t, "", "threshold"); !strings.Contains(out, "global  90") || !strings.Contains(out, "bob@example.com  85") {
		t.Errorf("threshold list %q", out)
	}
	if _, out, _ := a.run(t, "", "priority"); !strings.Contains(out, "bob@example.com  7") {
		t.Errorf("priority list %q", out)
	}
	for _, c := range [][]string{{"enable", "bob@example.com"}, {"threshold", "bob@example.com", "--unset"}, {"priority", "bob@example.com", "--unset"}} {
		a.run(t, "", c...)
	}
	accts, _ = a.b.Blocks()
	if b := accts[i]; b.AutoOff || b.Line != 0 || b.Priority != 0 {
		t.Errorf("bob after %+v", b)
	}
	if code, _, _ := a.run(t, "", "threshold", "bob@example.com", "40"); code == failed {
		t.Error("threshold 40 refused")
	}
	for _, bad := range [][]string{{"threshold", "bob@example.com", "39.9"}, {"priority", "bob@example.com", "2000"}} {
		if code, _, _ := a.run(t, "", bad...); code != failed {
			t.Errorf("%v taken", bad)
		}
	}
}

func TestSwitchWithoutAccount(t *testing.T) {
	a := newApp(t)
	must(t, os.WriteFile(filepath.Join(a.b.Dir, "accounts.json"), []byte(`{"accounts":[`+
		`{"accountUuid":"bob","orgUuid":"org","email":"bob@example.com","slot":1,"oauthAccount":{"accountUuid":"bob","organizationUuid":"org"}},`+
		`{"accountUuid":"carol","orgUuid":"org","email":"carol@example.com","slot":2,"oauthAccount":{"accountUuid":"carol","organizationUuid":"org"}}]}`), 0o600))
	must(t, a.v.Put(account.ParkService, "carol/org", login("carol")))
	a.usage["bob"], a.usage["carol"] = 100, 20
	c := &cmd{b: a.b, out: new(strings.Builder), errs: new(strings.Builder)}
	for strategy, want := range map[string]string{"": "bob@example.com", "rotate": "bob@example.com", "next-available": "carol@example.com", "best": "carol@example.com"} {
		got, err := c.pick(context.Background(), strategy)
		if err != nil || got.Email != want {
			t.Errorf("%q: %s %v", strategy, got.Email, err)
		}
	}
	must(t, a.b.SetAccountAuto("bob/org", true, 0, 0)) // held out: bare switch skips it, as cswap's
	if got, _ := c.pick(context.Background(), ""); got.Email != "carol@example.com" {
		t.Errorf("held out picked: %s", got.Email)
	}
	must(t, a.b.SetAccountAuto("bob/org", false, 0, 0))
	if _, err := c.pick(context.Background(), "worst"); err == nil {
		t.Error("worst taken")
	}
	if code, out, _ := a.run(t, "", "switch"); code != ok || !strings.Contains(out, "bob@example.com") {
		t.Errorf("rotate: %d %s", code, out)
	}
	// From bob (slot 1) rotation goes on to carol.
	if code, out, _ := a.run(t, "", "switch"); code != ok || !strings.Contains(out, "carol@example.com") {
		t.Errorf("rotate on: %d %s", code, out)
	}
}

func TestAutoLoopAndFlags(t *testing.T) {
	a := newApp(t)
	maxTicks = 2
	var waited []time.Duration
	after = func(d time.Duration) <-chan time.Time {
		waited = append(waited, d)
		c := make(chan time.Time, 1)
		c <- time.Time{}
		return c
	}
	t.Cleanup(func() { maxTicks, after = 0, time.After })
	code, out, errs := a.run(t, "", "auto", "--threshold", "40", "--strategy", "best", "--interval", "30")
	if code != ok || !strings.Contains(out, "Switched to bob@example.com") {
		t.Fatalf("auto: %d %q %s", code, out, errs)
	}
	if len(waited) == 0 || waited[0] != 30*time.Second {
		t.Errorf("waited %v, want --interval's 30s", waited)
	}
	if strings.Count(out, "\n") != 2 {
		t.Errorf("ticks: %q", out)
	}
	again := &account.Book{Dir: a.b.Dir, Vault: a.v, Now: a.b.Now}
	if s, _ := again.AutoSettings(); s.Line != 90 || s.Interval != 0 {
		t.Errorf("the run's flags were saved: %+v", s)
	}
	if code, _, _ := a.run(t, "", "auto", "--once", "--strategy", "worst"); code != failed {
		t.Error("worst strategy taken")
	}
	for _, f := range []string{"--threshold", "--weekly-threshold", "--interval"} {
		if code, out, _ := a.run(t, "", "auto", "--once", f, "nan"); code != failed || strings.Contains(out, "Switched") {
			t.Errorf("%s nan: %d %s", f, code, out)
		}
	}
}

func TestTokenStatusRunArgsStdio(t *testing.T) {
	a := newApp(t)
	if _, out, _ := a.run(t, "", "list", "--token-status"); !strings.Contains(out, "alice@example.com: Claude Code's, in use") || !strings.Contains(out, "bob@example.com: saved by the app; access token until") {
		t.Errorf("token status %q", out)
	}
	code, out, _ := a.run(t, "", "export", "-")
	if code != ok || !strings.Contains(out, `"version": 1`) {
		t.Fatalf("export -: %d %s", code, out)
	}
	var got []string
	a.b.Launch = func(f, p string, args ...string) error { got = args; return nil }
	a.b.Running = func(string) (bool, error) { return false, nil }
	if code, _, errs := a.run(t, "", "run", "bob@example.com", t.TempDir(), "--", "--resume", "x y"); code != ok || !slices.Equal(got, []string{"--resume", "x y"}) {
		t.Errorf("run args: %d %s %q", code, errs, got)
	}
	if !strings.HasSuffix(account.RunCommand("/c/claude", "/f", "/p", "--resume", "x y"), ` '/c/claude' '--resume' 'x y'`) {
		t.Error("RunCommand args")
	}
	b := newApp(t)
	must(t, b.b.Remove("bob/org"))
	if code, res, errs := b.run(t, out, "import", "-"); code != ok || !strings.Contains(res, "Added 1") {
		t.Errorf("import -: %d %s %s", code, res, errs)
	}
}

func TestMenubarService(t *testing.T) {
	a := newApp(t)
	dir := t.TempDir()
	var calls []string
	agentsDir = func() string { return filepath.Join(dir, "LaunchAgents") }
	autostart = func() string { return filepath.Join(dir, "autostart") }
	system = func(name string, args ...string) error {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return nil
	}
	exe = func() (string, error) { return "/Applications/Claude Manager.app/Contents/MacOS/claude-manager", nil }
	t.Cleanup(func() {
		agentsDir = func() string { h, _ := os.UserHomeDir(); return filepath.Join(h, "Library", "LaunchAgents") }
		autostart = func() string { d, _ := os.UserConfigDir(); return filepath.Join(d, "autostart") }
		system = func(name string, args ...string) error { return nil }
		exe = os.Executable
		goos = "darwin"
	})
	goos = "darwin"
	t.Setenv("HTTPS_PROXY", "http://proxy:8080")
	// cswap's --install-service --auto-switch does both.
	if code, _, errs := a.run(t, "", "menubar", "--install-service", "--auto-switch"); code != ok {
		t.Fatal(errs)
	}
	if s, _ := a.b.AutoSettings(); !s.On {
		t.Error("--install-service --auto-switch didn't turn auto-switch on")
	}
	plist, _ := os.ReadFile(filepath.Join(dir, "LaunchAgents", label+".plist"))
	for _, want := range []string{"<string>/Applications/Claude Manager.app/Contents/MacOS/claude-manager</string>", "<key>RunAtLoad</key><true/>",
		"<key>SuccessfulExit</key><false/>", "<key>StandardErrorPath</key>", "<key>HTTPS_PROXY</key><string>http://proxy:8080</string>"} {
		if !strings.Contains(string(plist), want) {
			t.Errorf("no %s in plist %s", want, plist)
		}
	}
	// cswap's StandardOutPath is <label>.log, StandardErrorPath <label>.err: two files.
	for _, want := range []string{"<key>StandardOutPath</key><string>" + filepath.Join(a.b.Dir, "menubar.log") + "</string>",
		"<key>StandardErrorPath</key><string>" + filepath.Join(a.b.Dir, "menubar.err") + "</string>"} {
		if !strings.Contains(string(plist), want) {
			t.Errorf("no %s in plist %s", want, plist)
		}
	}
	if !slices.ContainsFunc(calls, func(c string) bool { return strings.HasPrefix(c, "launchctl bootstrap gui/") }) {
		t.Errorf("calls %q", calls)
	}
	launchctlPrint = func() string { return "state = running\n\tpid = 4242\n" }
	if _, out, _ := a.run(t, "", "menubar", "--service-status"); !strings.Contains(out, "starts at login: true") || !strings.Contains(out, "auto-switch: true") ||
		!strings.Contains(out, "running: pid 4242") || !strings.Contains(out, label+".plist") {
		t.Errorf("status %q", out)
	}
	a.run(t, "", "menubar", "--auto-switch")
	if s, _ := a.b.AutoSettings(); !s.On {
		t.Error("auto-switch not on")
	}
	a.run(t, "", "menubar", "--uninstall-service")
	if _, err := os.Stat(filepath.Join(dir, "LaunchAgents", label+".plist")); err == nil {
		t.Error("plist left")
	}
	goos = "linux"
	a.run(t, "", "menubar", "--install-service")
	if d, _ := os.ReadFile(filepath.Join(dir, "autostart", "claude-manager.desktop")); !strings.Contains(string(d), `Exec="/Applications/Claude Manager.app/Contents/MacOS/claude-manager"`) {
		t.Errorf("desktop %s", d)
	}
	goos, calls = "windows", nil
	a.run(t, "", "menubar", "--install-service")
	if len(calls) != 1 || !strings.HasPrefix(calls[0], `reg add HKCU\Software\Microsoft\Windows\CurrentVersion\Run`) {
		t.Errorf("windows %q", calls)
	}
	if code, _, _ := a.run(t, "", "menubar", "--bogus"); code != failed {
		t.Error("bad flag")
	}
}

func TestGUI(t *testing.T) {
	for args, want := range map[string]bool{"": true, "tui": true, "watch": true, "menubar": true, "menubar --foreground": true,
		"menubar --service-status": false, "list": false} {
		if got := GUI(strings.Fields(args)); got != want {
			t.Errorf("%q: %v", args, got)
		}
	}
}

// cswap export --account, import --force, switch --force.
func TestForceAndOneAccount(t *testing.T) {
	a := newApp(t)
	a.run(t, "", "list") // alice is followed
	path := filepath.Join(t.TempDir(), "one.json")
	if code, out, errs := a.run(t, "", "export", path, "--account", "bob@example.com"); code != ok || !strings.Contains(out, "Exported 1 accounts") {
		t.Fatalf("export --account: %d %s %s", code, out, errs)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "alice") {
		t.Error("exported alice too")
	}

	// A login for alice, the account in use, from another Mac.
	b := newApp(t)
	b.run(t, "", "list")
	other := newApp(t)
	other.run(t, "", "list")
	must(t, other.v.Put(account.ParkService, "alice/org", login("alice2")))
	file := filepath.Join(t.TempDir(), "alice.json")
	other.run(t, "", "export", file, "--account", "alice@example.com")
	if _, out, _ := b.run(t, "", "import", file); !strings.Contains(out, "left 1") {
		t.Errorf("import without --force: %s", out)
	}
	if _, out, _ := b.run(t, "", "import", file, "--force"); !strings.Contains(out, "updated 1") {
		t.Errorf("import --force: %s", out)
	}
	if code, _, _ := b.run(t, "", "switch", "alice@example.com"); code != ok {
		t.Fatal("plain switch to the account in use")
	}
	if live, _ := b.v.Get("Claude Code-credentials", "me"); strings.Contains(string(live), "alice2") {
		t.Error("a plain switch to the account in use put the import in use")
	}
	if code, _, errs := b.run(t, "", "switch", "alice@example.com", "--force"); code != ok {
		t.Fatal(errs)
	}
	if live, _ := b.v.Get("Claude Code-credentials", "me"); !strings.Contains(string(live), "alice2-at") {
		t.Errorf("switch --force: live %s", live)
	}
	if saved, _ := b.v.Get(account.ParkService, "alice/org"); !strings.Contains(string(saved), "alice2-at") {
		t.Errorf("the import was overwritten by the old login: %s", saved)
	}
}

func TestObserve(t *testing.T) {
	a := newApp(t)
	a.run(t, "", "switch", "bob@example.com")
	if _, out, _ := a.run(t, "", "history"); !strings.Contains(out, "alice@example.com -> bob@example.com  by hand\n") {
		t.Errorf("history %q", out)
	}
	Instances = func() []store.Instance {
		return []store.Instance{{Kind: "VS Code", Folder: "/w"}, {Kind: "CLI", Folder: "/x", Profile: "/p"}}
	}
	t.Cleanup(func() { Instances = nil })
	if _, out, _ := a.run(t, "", "status"); !strings.Contains(out, "Running instances:") || !strings.Contains(out, "VS Code  /w") || !strings.Contains(out, "/x (a terminal's profile)") {
		t.Errorf("status %q", out)
	}
	// A failing account keeps its last reading, display-grade.
	b := newApp(t)
	b.run(t, "", "list")
	delete(b.usage, "bob")
	b.b.Now = func() time.Time { return t0.Add(2 * time.Hour) }
	_, out, _ := b.run(t, "", "list", "--json")
	if !strings.Contains(out, `"lastGoodUsage":{"fiveHour":{"pct":10`) || !strings.Contains(out, `"lastGoodAgeSeconds":7200`) || !strings.Contains(out, `"usageRetryAt"`) {
		t.Errorf("lastGood %s", out)
	}
}

func TestServiceDisabled(t *testing.T) {
	goos = "darwin"
	output = func(string, ...string) (string, error) {
		return "disabled services = {\n\t\"" + label + "\" => disabled\n\t\"other\" => enabled\n}", nil
	}
	t.Cleanup(func() { output = func(string, ...string) (string, error) { return "", nil } })
	if !serviceDisabled() {
		t.Error("disabled missed")
	}
	output = func(string, ...string) (string, error) { return "\"" + label + "\" => enabled", nil }
	if serviceDisabled() {
		t.Error("enabled taken for disabled")
	}
}

// switch --strategy best stays, said and not failed, when nothing has
// more room than the account in use (cswap's already-best).
func TestSwitchBestStays(t *testing.T) {
	a := newApp(t)
	a.usage["alice"], a.usage["bob"] = 10, 60
	if code, out, errs := a.run(t, "", "switch", "--strategy", "best"); code != ok || !strings.Contains(out, "Already on the account with the most room") {
		t.Errorf("best: %d %q %s", code, out, errs)
	}
	if _, out, _ := a.run(t, "", "switch", "--strategy", "best", "--json"); !strings.Contains(out, `"reason":"already-best"`) || !strings.Contains(out, `"switched":false`) {
		t.Errorf("best --json: %s", out)
	}
	// cswap's _switch_noop: from and to are both the account in use
	ref := `{"email":"alice@example.com","number":2}`
	if _, out, _ := a.run(t, "", "switch", "--strategy", "best", "--json"); !strings.Contains(out, `"from":`+ref) || !strings.Contains(out, `"to":`+ref) {
		t.Errorf("no-op from/to: %s", out)
	}
	a = newApp(t)
	a.usage["alice"], a.usage["bob"] = 90, 60
	if code, out, _ := a.run(t, "", "switch", "--strategy", "best"); code != ok || !strings.Contains(out, "bob@example.com") {
		t.Errorf("best onto more room: %d %s", code, out)
	}
}

// claude-swap's _next_delay: +-10% jitter on the interval; when every
// account is spent, until the earliest recovery plus 60 s, at least the
// interval and at most 10 minutes; 5 minutes when no recovery is known.
func TestNextDelay(t *testing.T) {
	spent := func(resets time.Duration) account.Account {
		return account.Account{Limits: []account.Limit{{Kind: "session", Percent: 100, ResetsAt: t0.Add(resets)}}}
	}
	min := time.Minute
	for _, c := range []struct {
		name     string
		blocked  bool
		accts    []account.Account
		rnd      float64
		interval time.Duration
		want     time.Duration
	}{
		{"jitter low", false, nil, 0, 100 * time.Second, 90 * time.Second},
		{"jitter mid", false, nil, 0.5, 100 * time.Second, 100 * time.Second},
		{"jitter high", false, nil, 1, 100 * time.Second, 110 * time.Second},
		{"in use, read failed: the retry is the next poll, NextPoll is stale", false, []account.Account{{InUse: true, NextPoll: t0.Add(-5 * min), Retry: t0.Add(10 * min)}}, 0.5, 10 * min, 10 * min},
		{"in use, rate limited: WaitUntil is the next poll", false, []account.Account{{InUse: true, NextPoll: t0.Add(-5 * min), WaitUntil: t0.Add(3 * min)}}, 0.5, 10 * min, 3 * min},
		{"blocked until the earliest reset and a minute", true, []account.Account{spent(20 * min), spent(8 * min)}, 0.5, min, 9 * min},
		{"blocked, soon: at least the interval", true, []account.Account{spent(30 * time.Second)}, 0.5, 2 * min, 2 * min},
		{"blocked, far: ten minutes", true, []account.Account{spent(3 * 60 * min)}, 0.5, min, 10 * min},
		{"blocked, latest window of an account", true, []account.Account{{Limits: []account.Limit{{Kind: "session", Percent: 100, ResetsAt: t0.Add(5 * min)}, {Kind: "weekly_all", Percent: 100, ResetsAt: t0.Add(30 * min)}}}}, 0.5, min, 10 * min},
		{"blocked, a reset unknown", true, []account.Account{spent(8 * min), {Limits: []account.Limit{{Kind: "session", Percent: 100}}}}, 0.5, min, 5 * min},
		{"blocked, already past reset: unprovable", true, []account.Account{spent(0)}, 0.5, min, 5 * min},
		{"blocked, none known", true, nil, 0.5, min, 5 * min},
		{"blocked, none known, interval longer", true, nil, 0.5, 8 * min, 8 * min},
	} {
		if got := nextDelay(c.interval, c.blocked, false, c.accts, account.Auto{}, t0, c.rnd); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// The wait for a recovery goes by the windows auto-switch weighs
// (account.FreesUp): a spent per-model window counts only when --model
// names it, and a full window already past its reset is a recovery that
// can't be proven, as a spent one with no reset.
func TestNextDelayWindowsAutoWeighs(t *testing.T) {
	min := time.Minute
	week := account.Account{Limits: []account.Limit{{Kind: "weekly_all", Percent: 100, ResetsAt: t0.Add(20 * min)}}}
	fable := account.Account{Limits: []account.Limit{{Kind: "weekly_scoped", Scope: "Fable", Percent: 100, ResetsAt: t0.Add(8 * min)}}}
	passed := account.Account{Limits: []account.Limit{{Kind: "session", Percent: 100, ResetsAt: t0.Add(-min)}}}
	for _, c := range []struct {
		name  string
		auto  account.Auto
		accts []account.Account
		want  time.Duration
	}{
		{"Fable not weighed", account.Auto{}, []account.Account{week, fable}, 10 * min},
		{"Fable weighed", account.Auto{Model: "Fable"}, []account.Account{week, fable}, 9 * min},
		{"a spent window already past: unprovable", account.Auto{}, []account.Account{week, passed}, 5 * min},
	} {
		if got := nextDelay(min, true, false, c.accts, c.auto, t0, 0.5); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// claude-swap's _next_delay for an idle hold (a crawl of at least 300 s) and
// _respect_poll_plan (a normal wait shortened to the account in use's next
// poll, never below 60 s, never lengthened).
func TestNextDelayHoldAndPlan(t *testing.T) {
	inUse := func(due time.Duration) []account.Account {
		a := account.Account{InUse: true}
		if due != 0 {
			a.NextPoll = t0.Add(due)
		}
		return []account.Account{{NextPoll: t0.Add(time.Second)}, a} // another account's plan is not the one in use's
	}
	s := time.Second
	for _, c := range []struct {
		name     string
		blocked  bool
		held     bool
		accts    []account.Account
		interval time.Duration
		want     time.Duration
	}{
		{"hold crawls at 300 s", false, true, nil, time.Minute, 300 * s},
		{"hold, longer interval", false, true, nil, 400 * s, 400 * s},
		{"hold is not shortened by the plan", false, true, inUse(10 * s), time.Minute, 300 * s},
		{"blocked is not shortened by the plan", true, false, inUse(10 * s), time.Minute, 5 * time.Minute},
		{"next poll sooner than the wait", false, false, inUse(80 * s), 100 * s, 80 * s},
		{"next poll sooner than the floor: 60 s", false, false, inUse(30 * s), 100 * s, 60 * s},
		{"next poll overdue: 60 s", false, false, inUse(-5 * time.Minute), 100 * s, 60 * s},
		{"next poll later: the wait stands", false, false, inUse(10 * time.Minute), 100 * s, 100 * s},
		{"no plan: the wait stands", false, false, inUse(0), 100 * s, 100 * s},
		{"no account in use: the wait stands", false, false, []account.Account{{NextPoll: t0.Add(s)}}, 100 * s, 100 * s},
		{"a wait under the floor is never raised", false, false, inUse(5 * s), 15 * s, 15 * s},
	} {
		if got := nextDelay(c.interval, c.blocked, c.held, c.accts, account.Auto{}, t0, 0.5); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// The loop's waits go by the interval to the second in tests: no jitter.
func init() { jitter = func() float64 { return 0.5 } }

// Collided transcripts parked in history-conflicts may be the only copy: purge says so, as cswap does.
func TestPurgeWarnsOfParkedTranscripts(t *testing.T) {
	a := newApp(t)
	fakeService(t)
	dir := filepath.Join(a.b.Dir, "history-conflicts", "p")
	must(t, os.MkdirAll(dir, 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte("x"), 0o644))
	_, _, errs := a.run(t, "", "purge", "--yes")
	if !strings.Contains(errs, "1 quarantined conversation transcript(s) in "+filepath.Join(a.b.Dir, "history-conflicts")) || !strings.Contains(errs, "Copy them somewhere else first") {
		t.Errorf("--yes stderr: %q", errs)
	}
	b := newApp(t)
	fakeService(t)
	must(t, os.MkdirAll(filepath.Join(b.b.Dir, "history-conflicts"), 0o755))
	if _, out, _ := b.run(t, "", "purge"); strings.Contains(out, "quarantined") {
		t.Errorf("an empty folder warned: %q", out)
	}
	must(t, os.WriteFile(filepath.Join(b.b.Dir, "history-conflicts", "s.jsonl"), []byte("x"), 0o644))
	if _, out, _ := b.run(t, "", "purge"); !strings.Contains(out, "ONLY remaining copy") {
		t.Errorf("prompt: %q", out)
	}
}

// claude-swap d276cdb: rc and remote-control are run with remote-control in
// front of what goes to claude: NAME or -n, -c and -w as shortcuts, and any
// other option forwarded as typed.
func TestRemoteControl(t *testing.T) {
	for _, c := range []struct {
		args []string
		want []string
		fail string
	}{
		{[]string{"rc", "bob@example.com"}, []string{"remote-control"}, ""},
		{[]string{"rc", "bob@example.com", "laptop", "-w", "-c"}, []string{"remote-control", "--name", "laptop", "--continue", "--spawn", "worktree"}, ""},
		{[]string{"remote-control", "-n", "laptop", "bob@example.com", "--worktree", "--continue"}, []string{"remote-control", "--name", "laptop", "--continue", "--spawn", "worktree"}, ""},
		{[]string{"rc", "bob@example.com", "--name=x"}, []string{"remote-control", "--name", "x"}, ""},
		{[]string{"rc", "bob@example.com", "--capacity", "4", "-w"}, []string{"remote-control", "--spawn", "worktree", "--capacity", "4"}, ""},
		{[]string{"rc", "bob@example.com", "laptop", "--", "-d", "api"}, []string{"remote-control", "--name", "laptop", "-d", "api"}, ""},
		{[]string{"rc", "bob@example.com", "--no-share", "--", "--x"}, []string{"remote-control", "--x"}, ""},
		{[]string{"rc", "bob@example.com", "laptop", "-n", "again"}, nil, "the name is given twice"},
		{[]string{"rc", "bob@example.com", "laptop", "extra"}, nil, "unexpected argument: extra"},
		{[]string{"rc", "bob@example.com", "-n"}, nil, "-n takes a name"},
	} {
		a := newApp(t)
		var got []string
		a.b.Launch = func(f, p string, args ...string) error { got = args; return nil }
		a.b.Running = func(string) (bool, error) { return false, nil }
		code, out, errs := a.run(t, "", c.args...)
		switch {
		case c.fail != "" && (code != failed || !strings.Contains(errs, c.fail) || got != nil):
			t.Errorf("%v: %d %q %q", c.args, code, errs, got)
		case c.fail == "" && (code != ok || !slices.Equal(got, c.want) || !strings.Contains(out, "as bob@example.com")):
			t.Errorf("%v: %d %q %q, want %q", c.args, code, errs, got, c.want)
		}
	}
}

// With no account named, rc goes by the folder's mapping, as run does; a
// lone argument is the account, so the name takes -n.
func TestRemoteControlMapped(t *testing.T) {
	a := newApp(t)
	dir := t.TempDir()
	if code, _, errs := a.run(t, "", "map", "bob@example.com", dir); code != ok {
		t.Fatalf("map: %d %s", code, errs)
	}
	t.Chdir(dir)
	var got []string
	a.b.Launch = func(f, p string, args ...string) error { got = args; return nil }
	a.b.Running = func(string) (bool, error) { return false, nil }
	if code, out, errs := a.run(t, "", "rc", "-n", "laptop"); code != ok || !strings.Contains(out, "as bob@example.com") || !slices.Equal(got, []string{"remote-control", "--name", "laptop"}) {
		t.Errorf("rc -n: %d %q %q %q", code, out, errs, got)
	}
}

// loginApp is newApp with a claude that signs in as bob ("bob-new-rt"), the
// account added already, and the code "good" to type.
func loginApp(t *testing.T) *app {
	t.Helper()
	a := newApp(t)
	file := filepath.Join(t.TempDir(), "login.json")
	must(t, os.WriteFile(file, []byte(strings.Replace(string(login("bob")), "bob-rt", "bob-new-rt", 1)), 0o600))
	bin := fixture.FakeClaude(t, fixture.Claude{Link: "https://claude.ai/oauth/x", Login: file,
		OAuthAccount: `{"accountUuid":"bob","emailAddress":"bob@example.com","organizationUuid":"org"}`})
	a.b.Claude = func() (string, error) { return bin, nil }
	return a
}

func savedRefresh(t *testing.T, a *app) string {
	t.Helper()
	raw, err := a.v.Get(account.ParkService, "bob/org")
	must(t, err)
	var l struct {
		O struct {
			R string `json:"refreshToken"`
		} `json:"claudeAiOauth"`
	}
	must(t, json.Unmarshal(raw, &l))
	return l.O.R
}

// claude-swap 6d25026: login signs in through claude in a scratch profile and
// asks for the code; a healthy stored login is kept unless the account was
// named, in which case it is replaced.
func TestLogin(t *testing.T) {
	a := loginApp(t)
	code, out, errs := a.run(t, "good\n", "login")
	if code != ok || !strings.Contains(out, "https://claude.ai/oauth/x") || !strings.Contains(out, "Open the link") || !strings.Contains(out, "Already saved") ||
		!strings.Contains(out, "bob@example.com") || savedRefresh(t, a) != "bob-rt" {
		t.Fatalf("bare: %d %q %q saved %s", code, out, errs, savedRefresh(t, a))
	}
	code, out, errs = a.run(t, "good\n", "login", "bob@example.com", "--alias", "Home")
	if code != ok || !strings.Contains(out, "Updated credentials") || savedRefresh(t, a) != "bob-new-rt" {
		t.Fatalf("named: %d %q %q", code, out, errs)
	}
	if accts, _ := a.b.Blocks(); !slices.ContainsFunc(accts, func(x account.Account) bool { return x.Alias == "home" }) {
		t.Error("no alias set")
	}
	// An account not added yet is added, in the next slot.
	b := loginApp(t)
	must(t, b.b.Remove("bob/org"))
	if code, out, errs := b.run(t, "good\n", "login"); code != ok || !strings.Contains(out, "Added Account") || !strings.Contains(out, "claude-manager switch") || savedRefresh(t, b) != "bob-new-rt" {
		t.Errorf("added: %d %q %q", code, out, errs)
	}
}

func TestLoginRefusals(t *testing.T) {
	a := loginApp(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"login", "--email", "carol@example.com"}, "not carol@example.com"},
		{[]string{"login", "bob@example.com", "--email", "bob@example.com"}, "can't be given with an account"},
		{[]string{"login", "nobody@example.com"}, "no account"},
		{[]string{"list", "--sso"}, "--sso can only be used with login"},
		{[]string{"status", "--browser"}, "--browser can only be used with login"},
	} {
		code, _, errs := a.run(t, "good\n", c.args...)
		if code != failed || !strings.Contains(errs, c.want) || savedRefresh(t, a) != "bob-rt" {
			t.Errorf("%v: %d %q", c.args, code, errs)
		}
	}
	// No code typed: the sign-in is cancelled, nothing changes.
	if code, out, _ := a.run(t, "", "login", "bob@example.com"); code != ok || !strings.Contains(out, "cancelled") || savedRefresh(t, a) != "bob-rt" {
		t.Errorf("cancel: %d %q", code, out)
	}
}

// claude-swap fa6c4cb: a Fable window kept spent carries its "ask again
// after" through list --json, and config says the Fable probe does nothing
// until the header probe is on.
func TestFableProbeCLI(t *testing.T) {
	a := newApp(t)
	file := filepath.Join(t.TempDir(), "list.json")
	must(t, os.WriteFile(file, []byte(`{"schemaVersion":1,"accounts":[{"email":"bob@example.com","organizationUuid":"org","usageStatus":"ok","usageAgeSeconds":1,`+
		`"usage":{"fiveHour":{"pct":4},"scoped":[{"name":"Fable","pct":100,"resetsAt":"2026-10-30T00:00:00Z","probeAfter":"2026-10-28T00:00:00Z"}]}}]}`), 0o600))
	if code, out, _ := a.run(t, "", "import-usage", file); code != ok {
		t.Fatalf("import: %d %s", code, out)
	}
	_, out, _ := a.run(t, "", "list", "--json")
	if !strings.Contains(out, `"probeAfter": "2026-10-28T00:00:00Z"`) && !strings.Contains(out, `"probeAfter":"2026-10-28T00:00:00Z"`) {
		t.Errorf("list --json: %s", out)
	}
	code, out, errs := a.run(t, "", "config", "set", "usage.fableProbe", "true")
	if code != ok || out != "usage.fableProbe = true\n" || !strings.Contains(errs, "usage.fableProbe does nothing until usage.headerProbe is true") {
		t.Errorf("hint: %d %q %q", code, out, errs)
	}
	a.run(t, "", "config", "set", "usage.headerProbe", "true")
	if _, _, errs := a.run(t, "", "config", "set", "usage.fableProbe", "true"); errs != "" {
		t.Errorf("hint with the header probe on: %q", errs)
	}
}
