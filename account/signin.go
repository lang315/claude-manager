package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// ErrCanceled ends a sign-in the user canceled.
var ErrCanceled = errors.New("The sign-in was canceled.")

var (
	errTooLong = errors.New("The sign-in took too long.")
	errNoLogin = errors.New("The sign-in left no login.")
	// The terminal's escapes around claude's words: OSC 8 links and colours.
	escapes = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b\[[0-9;?]*[A-Za-z]`)
	linkRe  = regexp.MustCompile(`https://\S+`)
)

// Event is what a sign-in reports: its link, that it asks for a code, and
// how it ended. Account is the account added when Done and Err is nil;
// Outcome, with Rules, says what became of it.
type Event struct {
	Link     string
	AsksCode bool
	Done     bool
	Account  Account
	Outcome  string // Rules only: "added", "updated", "kept" or "unmanaged"
	Live     bool   // Rules, updated: the login Claude Code holds was rewritten too
	Err      error
}

// SignInOptions are claude-swap's `cswap login` (6d25026 and its fixes). The
// zero value is the app's Add Account: whichever account comes back is kept,
// replacing its saved login.
type SignInOptions struct {
	// Rules applies claude-swap's rules for where a sign-in belongs: an added
	// account's healthy saved login is kept (Outcome "kept") unless Target
	// names it or it is dead; the account in use that isn't added is left to
	// `add` ("unmanaged"); and an account that doesn't match Email or Target
	// is stored nowhere. Nothing is stored unless the outcome is "added" or
	// "updated".
	Rules bool
	Email string // pre-fills the sign-in page; the account that comes back must have it
	SSO   bool
	// NoBrowser stops claude opening the link itself: the person opens it
	// where the right account can sign in, a private window for one.
	NoBrowser bool
	Alias     string
	// Target is the added account to sign in again, as it was when the
	// command started: the account that comes back must be it, and still hold
	// its slot.
	Target *Account
}

// What became of a sign-in with Rules.
// check refuses what claude need not be asked about.
func (o SignInOptions) check() error {
	if o.Alias != "" {
		if _, err := normalizeAlias(o.Alias); err != nil {
			return err
		}
	}
	switch t := o.Target; {
	case t != nil && o.Email != "":
		return errors.New("An address can't be given with an account: its own address is used.")
	case t != nil && t.APIKey:
		return fmt.Errorf("Account %d is an API key, which has no sign-in. Replace the key with: claude-manager add-token --slot %d", t.Slot, t.Slot)
	case t != nil && t.Token:
		return fmt.Errorf("Account %d was added from a token and records no account to sign in as. Add the account itself with: claude-manager login", t.Slot)
	case o.Email != "" && !isEmail(o.Email):
		return fmt.Errorf("%s isn't an email address.", o.Email)
	}
	return nil
}

const (
	LoginAdded     = "added"
	LoginUpdated   = "updated"
	LoginKept      = "kept"
	LoginUnmanaged = "unmanaged"
)

// OtherAccountHint is said whenever a sign-in came back as another account.
const OtherAccountHint = "A browser signs in the claude.ai account it already holds. To choose another, open the sign-in link in a private window or a different browser profile."

// SignIn is a sign-in under way.
type SignIn struct {
	cancel context.CancelFunc
	mu     sync.Mutex
	stdin  io.WriteCloser
}

// Code types the code the browser shows back to claude.
func (s *SignIn) Code(code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := io.WriteString(s.stdin, strings.TrimSpace(code)+"\n")
	return err
}

// Cancel stops the sign-in, which ends with ErrCanceled.
func (s *SignIn) Cancel() { s.cancel() }

// SignIn runs Claude Code's own sign-in, `claude auth login --claudeai`, in
// a private folder, so the account Claude Code uses stays signed in. on
// gets each event, from another goroutine. The login it ends with is kept
// as an added account. The folder, and the keychain item claude made for
// it, are removed however it ends.
func (b *Book) SignIn(ctx context.Context, on func(Event)) (*SignIn, error) {
	return b.SignInWith(ctx, SignInOptions{}, on)
}

// SignInWith is SignIn with o: claude-swap's `cswap login`. Its folder is
// new for each sign-in, so, unlike claude-swap's fixed one, what an earlier
// sign-in left can't be mistaken for this one's login, and none has to be
// cleared before this one starts.
func (b *Book) SignInWith(ctx context.Context, o SignInOptions, on func(Event)) (*SignIn, error) {
	if o.Rules {
		if err := o.check(); err != nil {
			return nil, err
		}
	}
	b.mu.Lock()
	_ = b.load() // clears leftovers first, so they can't be taken for this one
	b.mu.Unlock()
	bin, err := b.Claude()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(b.Dir, 0o700); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(b.Dir, "signin-")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, b.signInTimeout())
	args := []string{"auth", "login", "--claudeai"}
	email := o.Email
	if o.Target != nil {
		email = o.Target.Email // pre-filled with the account's own address
	}
	if email != "" {
		args = append(args, "--email", email)
	}
	if o.SSO {
		args = append(args, "--sso")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.Env = dir, signInEnv(dir, bin, o.NoBrowser)
	ownGroup(cmd)
	r, w, err := os.Pipe()
	if err != nil {
		cancel()
		b.forget(dir)
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = w, w
	stdin, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	w.Close()
	if err != nil {
		r.Close()
		cancel()
		b.forget(dir)
		return nil, err
	}
	go func() {
		last := watch(r, on)
		err := cmd.Wait()
		r.Close()
		ev := Event{Done: true}
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			ev.Err = ErrCanceled
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			ev.Err = errTooLong
		case err != nil && last != "":
			ev.Err = errors.New(last)
		case err != nil:
			ev.Err = errors.New("Claude Code's sign-in failed.")
		default:
			ev.Account, ev.Outcome, ev.Live, ev.Err = b.adopt(ctx, dir, o)
		}
		b.forget(dir)
		cancel()
		on(ev)
	}()
	return &SignIn{cancel: cancel, stdin: stdin}, nil
}

// watch reads claude's output until it ends, reports its link and its
// request for a code once each, and returns the last line it wrote. The
// request ends with no newline: claude waits on that line.
func watch(r io.Reader, on func(Event)) (last string) {
	var linked, asked bool
	see := func(s string, whole bool) {
		s = strings.TrimSpace(escapes.ReplaceAllString(s, ""))
		if s == "" {
			return
		}
		if whole {
			last = s
			if m := linkRe.FindString(s); m != "" && !linked {
				linked = true
				on(Event{Link: m})
			}
		}
		if strings.Contains(s, "Paste code here") && !asked {
			asked = true
			on(Event{AsksCode: true})
		}
	}
	buf := make([]byte, 4096)
	var pending string
	for {
		n, err := r.Read(buf)
		pending += string(buf[:n])
		for {
			i := strings.IndexByte(pending, '\n')
			if i < 0 {
				break
			}
			see(pending[:i], true)
			pending = pending[i+1:]
		}
		see(pending, false)
		if strings.Contains(pending, "Paste code here") {
			pending = "" // the prompt is read; what claude writes next starts its own line
		}
		if err != nil {
			break
		}
	}
	see(pending, true)
	return last
}

// signInEnv is all claude gets: its folder and the user's basics. claude's
// own folder leads PATH, for a claude that runs on a node installed beside
// it. Its sign-in's logout step deletes a login from Anthropic's profile
// store, which CLAUDE_CONFIG_DIR doesn't move: that goes in dir too. With
// noBrowser, BROWSER=true is how claude is told there is none to open.
func signInEnv(dir, bin string, noBrowser bool) []string {
	env := []string{"CLAUDE_CONFIG_DIR=" + dir, "ANTHROPIC_CONFIG_DIR=" + filepath.Join(dir, "anthropic"),
		"PATH=" + filepath.Dir(bin) + string(os.PathListSeparator) + os.Getenv("PATH")}
	if noBrowser {
		env = append(env, "BROWSER=true")
	}
	for _, k := range []string{"HOME", "USER", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// adopt keeps the login claude left for dir: in the keychain item it named
// after dir, or in dir's .credentials.json; and the oauthAccount claude
// wrote in dir's .claude.json. With o.Rules, only where they say.
func (b *Book) adopt(ctx context.Context, dir string, o SignInOptions) (Account, string, bool, error) {
	var blob []byte
	err := ErrNotFound
	for _, s := range services(dir) {
		if blob, err = b.Vault.Get(s, ""); !errors.Is(err, ErrNotFound) {
			break
		}
	}
	if errors.Is(err, ErrNotFound) {
		blob, err = os.ReadFile(filepath.Join(dir, ".credentials.json"))
	}
	if err != nil {
		return Account{}, "", false, errNoLogin
	}
	l, err := parseLogin(blob)
	if err != nil {
		return Account{}, "", false, errNoLogin
	}
	p, err := b.API.Profile(context.Background(), l.AccessToken)
	if err != nil {
		return Account{}, "", false, err
	}
	conf, _ := os.ReadFile(filepath.Join(dir, ".claude.json"))
	acct := oauthAccountOf(conf)
	if keyOf(acct) != p.Key() {
		acct = nil
	}
	if o.Rules {
		return b.keepByRules(ctx, blob, p, acct, o)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.load(); err != nil {
		return Account{}, "", false, err
	}
	// Asked of the login in use before the new one is saved: a lapsed or
	// refused login is the usual reason to sign in again, and once the saved
	// copy is the newer one, asking Anthropic or matching tokens finds nothing.
	inUse := b.Home != nil && b.loginKey() == p.Key()
	a, err := b.keepLocked(blob, p, acct)
	if err != nil {
		return Account{}, "", false, err
	}
	// The account in use: Claude Code's login is rewritten with the new one,
	// under the locks a switch takes, else the next switch away would save the
	// older login over it (claude-swap's a0bc8b8). Not a switch: the cooldown
	// and count stay.
	if inUse {
		last, n := b.lastSwitch, b.switched
		err = b.switchLocked(context.Background(), p.Key(), true)
		b.lastSwitch, b.switched = last, n
		if err != nil {
			err = fmt.Errorf("The sign-in was kept, but the login Claude Code uses was not rewritten: %w", err)
		}
	}
	return a, "", inUse && err == nil, errors.Join(err, b.save())
}

// who names p in a message: its address, and its organization when it has one.
func who(p Profile) string {
	if p.OrgName != "" {
		return p.Email + " [" + p.OrgName + "]"
	}
	return p.Email
}

// keepByRules is claude-swap's login_account and _store_sign_in: where a
// completed sign-in belongs. The roster, the account in use and the dead
// mark are read under the book's lock, so a slot removed, moved or repaired
// and a switch made while the browser was open are seen as they are now.
// A saved login is never touched unless the outcome is "added" or "updated".
// Dead is the quarantine of the saved refresh token, or no saved login.
func (b *Book) keepByRules(ctx context.Context, blob []byte, p Profile, acct json.RawMessage, o SignInOptions) (Account, string, bool, error) {
	if o.Email != "" && !strings.EqualFold(p.Email, o.Email) {
		return Account{}, "", false, fmt.Errorf("You signed in as %s, not %s. Nothing was changed. %s", who(p), o.Email, OtherAccountHint)
	}
	if t := o.Target; t != nil && p.Key() != t.Key() {
		return Account{}, "", false, fmt.Errorf("You signed in as %s, but Account %d is %s. Nothing was changed. %s", who(p), t.Slot, t.Email, OtherAccountHint)
	}
	alias := ""
	if o.Alias != "" {
		var err error
		if alias, err = normalizeAlias(o.Alias); err != nil {
			return Account{}, "", false, err
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.load(); err != nil {
		return Account{}, "", false, err
	}
	if t := o.Target; t != nil && !slices.ContainsFunc(b.added, func(a Account) bool { return a.Key() == t.Key() && a.Slot == t.Slot }) {
		return Account{}, "", false, fmt.Errorf("Account %d was removed or moved while the sign-in was open. Nothing was changed.", t.Slot)
	}
	at := slices.IndexFunc(b.added, func(a Account) bool { return a.Key() == p.Key() })
	inUse := ""
	if b.Home != nil {
		if inUse = b.keyInUse(); inUse == "" {
			inUse = b.loginKey()
		}
	}
	switch {
	case at < 0 && inUse == p.Key():
		return Account{AccountUUID: p.AccountUUID, OrgUUID: p.OrgUUID, Email: p.Email, OrgName: p.OrgName}, LoginUnmanaged, false, nil
	case at >= 0 && o.Target == nil:
		saved, err := b.savedLogin(p.Key())
		if err != nil && !errors.Is(err, ErrNotFound) {
			return Account{}, "", false, err // a locked keychain: can't condemn it
		}
		if err == nil && !b.isDead(p.Key(), saved) {
			a := b.added[at]
			a.Added = true
			return a, LoginKept, false, nil
		}
	}
	if j := slices.IndexFunc(b.added, func(a Account) bool { return alias != "" && a.Alias == alias }); j >= 0 && j != at {
		return Account{}, "", false, fmt.Errorf("%s already has the alias %q.", b.added[j].Email, alias)
	}
	a, err := b.keepLocked(blob, p, acct)
	if err != nil {
		return Account{}, "", false, err
	}
	outcome := LoginAdded
	if at >= 0 {
		outcome = LoginUpdated
	}
	if alias != "" {
		i := slices.IndexFunc(b.added, func(x Account) bool { return x.Key() == p.Key() })
		b.added[i].Alias = alias
		a.Alias = alias
	}
	if err := b.save(); err != nil {
		return a, outcome, false, err
	}
	live := false
	if outcome == LoginUpdated && inUse == p.Key() && b.Home != nil {
		// The login Claude Code holds is the old one: write the new over it,
		// before any switch can back it up over the slot's.
		if err := b.switchRecorded(ctx, p.Key(), true, "by hand, signed in again"); err != nil {
			return a, outcome, false, fmt.Errorf("%s's saved login was updated, but the login Claude Code is using was not rewritten: %w Once that is resolved, run: claude-manager switch %s --force", p.Email, err, p.Email)
		}
		live = true
	}
	return a, outcome, live, nil
}

// services are the names claude may give dir's keychain item: from the
// path as given, and from it with symlinks resolved.
func services(dir string) []string {
	s := []string{liveService(dir)}
	if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
		s = append(s, liveService(real))
	}
	return s
}

// forget removes a sign-in's folder and the keychain item claude made for it.
func (b *Book) forget(dir string) {
	for _, s := range services(dir) {
		_ = b.Vault.Delete(s, "")
	}
	_ = os.RemoveAll(dir)
}

func (b *Book) signInTimeout() time.Duration {
	if b.SignInTimeout == 0 {
		return 10 * time.Minute
	}
	return b.SignInTimeout
}

// cleanLeftovers removes what a sign-in the app did not finish left: one
// older than a sign-in may run, so not another process's still going.
func (b *Book) cleanLeftovers() {
	dirs, _ := filepath.Glob(filepath.Join(b.Dir, "signin-*"))
	for _, d := range dirs {
		if fi, err := os.Stat(d); err == nil && time.Since(fi.ModTime()) > b.signInTimeout() {
			b.forget(d)
		}
	}
}

// FindClaude finds the claude binary as a login shell would, else where its
// installers put it.
func FindClaude() (string, error) {
	home, _ := os.UserHomeDir()
	return findTool("claude", "Claude Code not found.",
		filepath.Join(home, ".local", "bin", "claude"), "/opt/homebrew/bin/claude", "/usr/local/bin/claude")
}

// findTool finds name as a login shell would, else at the first of places
// that is a file.
func findTool(name, notFound string, places ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/zsh", "-lc", "command -v "+name)
	cmd.WaitDelay = time.Second // a child the profile leaves may hold stdout open
	if out, err := cmd.Output(); err == nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if p := strings.TrimSpace(lines[len(lines)-1]); filepath.IsAbs(p) {
			return p, nil
		}
	}
	if p, err := exec.LookPath(name); err == nil && filepath.IsAbs(p) { // no zsh (Windows, some Linux): PATH, as claude-swap's shutil.which
		return p, nil
	}
	for _, p := range places {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p, nil
		}
	}
	return "", errors.New(notFound)
}
