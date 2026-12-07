# Roadmap

Work deferred from v1 (see the
[v1 design](superpowers/specs/2026-10-26-claude-manager-design.md)).
Each item gets its own design before it is built.

## v1.x — polish

- [x] UI/UX polish of every screen with the `impeccable` skill.
- [ ] Build and sign a `.app` / `.dmg` with `mygo build`.

## v2 — search and insight

- [x] Full-text search of `history.jsonl` (every prompt typed), filtered by project and date.
- [ ] Full-text search across session transcripts.
- [x] Token and cost statistics per session, project and day (from `message.usage`).
- [x] Watch `~/.claude` for changes and refresh live instead of manual Rescan.
- [x] Limits of each Claude Code account: the five-hour, weekly and per-model weekly limits, for the account in use and accounts added through Claude Code's own sign-in (after [Pitboard](https://github.com/datlechin/pitboard)'s approach). Pitboard is no longer read: accounts come from Add Account (2026-11-23).
- [ ] Export a session to Markdown.

## claude-swap port — account switching without Pitboard

Claude-swap's macOS features (github.com/realiti4/claude-swap, MIT), rewritten
in Go, one PR each. Design: `superpowers/specs/2026-11-21-claude-swap-port-design.md`.
The upstream commit followed so far, and how to sync: [upstream.md](upstream.md).

- [x] **1. Native switch.** (#12, draft) Switch to an added account from the Limits page;
  the login in use is saved first, under Claude Code's own locks. Replaces the
  `pitboard use` path. Owed: a real switch A → B → A on this Mac, together
  with the real Add Account check from PR #9.
- [x] **2. Auto-switch.** (#13, draft) Switch before the account in use reaches its
  five-hour or weekly line, while the app is open; strategies, cooldown,
  margin, per-account off / line / priority.
- [x] **1b. Follow the login in use.** (#14, draft) The account in use is added by itself,
  and its saved login follows Claude Code's renewals, so a change of account
  outside the app doesn't leave it spent. Done once Pitboard was no longer
  used for switching.
- [x] **3. Export / import.** (#15, draft) Move added accounts to another Mac in one
  private (0600, unencrypted) JSON file, in claude-swap's export format; the
  app reads claude-swap's exports. Owed: a real export and import between two
  Macs.
- [x] **4. Run as account.** (#16, #19, draft) Open Claude Code in Terminal as one account
  (its own `CLAUDE_CONFIG_DIR`), the rest of the Mac staying on the default;
  its renewed login is taken back once it exits.
- [x] **2b. The rest of auto-switch.** (#20, draft) The no-return bar, failover, the idle
  hold, trust in a failing account's last reading, adaptive polling, and the
  unknown-model-name warning.
- [x] **5. Weekly pace and per-model windows.** (#17, draft) Mark a weekly window used
  ahead of the week's pace (`pace.py`); let auto-switch also weigh one
  model's weekly window, as `cswap auto --model Fable`.
- [x] **7. Extra usage.** (#21, draft) Each account's pay-as-you-go spend of its monthly
  cap, as claude-swap's spend line.
- [x] **6. Menu bar and start at login.** (#18, draft) A menu bar item with each account's
  limits, Switch and Auto-switch, that keeps running with the window closed;
  Start at login (`menubar.py`, `launch_agent.py`, done with MyGo's tray and
  open-at-login instead of a LaunchAgent).
- [x] **2c. Tick interval and unhealthy ticks** as settings (#22, draft).
- [x] **3b. Full backup export** (`export --full`) (#23, draft).
- [x] **3c. Readings from another Mac** (`import-usage`, `--hold`) (#24, draft).
- [x] **8. Setup-token accounts and the header probe** (#25, draft).
- [x] **8b. Console API key accounts** (#26, draft).
- [x] **9b. Aliases, folder mappings, version** on the command line (#28, draft).
- [x] **10. Settings, appearance, updates, --debug, docs** (#29, draft).
- [x] **11. Slot numbers, move, swap** (#30, draft).
- [x] **12. Unclaimed logins** (#31, draft).
- [x] **13. Linux, WSL and Windows** (#32, draft).
- [x] **14. Command line on par with cswap's "Other commands"** (#33, draft).
- [x] **15. Terminal identity check and history merge** (#34, draft).
- [x] **16. Plan labels, lapsed subscriptions, error notes** (#35, draft).
- [x] **17. Notifications, switch history, log, running instances, JSON pace and last-good** (#36, draft).
- [x] **18. switcher.py's prompts, notices and refusals** (#37, draft).
- [x] **19. The TUI's actions in the app** (#38, draft).
- [x] **20. End to end on macOS's keychain tool; the TUI's output dialog and keys** (#39, draft).
- [x] **21. Audit fixes: races, data loss, import, CLI and view bugs** (#40, draft). Decisions left open are listed in the PR.
- [x] **22. The app and the command line share accounts.json** (#41, draft): a lock across processes, and a re-read when the other wrote it.
- [x] **23. Auto-switch freshens its target's login** (#42, draft), as claude-swap's _freshen_target.
- [x] **24. cswap's verb aliases and auto --cooldown** (#43, draft): `ls`, `rm`, `update`; every other flag in cswap's cli.py was already here.
- [x] **25. A failing read's back-off is shared between processes** (#44, draft), as cswap's usage store: saved in accounts.json, so a command line run every few seconds doesn't ask Anthropic again inside it.
- [x] **26. Gaps from a file-by-file comparison: terminal, history, logins on disk, renewal, keychain** (#45, draft).
- [x] **27. Gaps: switch best, auto-switch's memory and quarantine for every process, leaving a key, 429 waits and trust, exhausted, purge** (#46, draft).
- [x] **28. Gaps: run fast path, pid reuse, claude check, onboarding, MCP mirror, .config.json, setup-token transfer, locks, swap, hint** (#47, draft).
- [x] **29. Gaps: list and status detail, JSON kinds and shapes, config, update notice, menu bar service** (#48, draft).
- [x] **30. Gaps: the no-return bar's release, the plan's own retry, the menu bar (health, title, rows, picks, log, live refresh), notifications, slot and alias in the window** (#49, draft).
- [x] **31. Gaps: claude-swap's poll plan, auto --json events, config --json, usage log lines, the menu bar's submenus and settings, session-only auto settings** (#50, draft).
- [x] **32. Verification fixes: the menu bar row's note for an unread account, unsaved logins kept in `unsaved.json`, no renewal without a refresh token, only transcripts win a history merge, the API key fallback past the line, purge and `--hold`, the menu bar's thresholds and history** (draft).
- [x] **33. Reviewer gaps, auto-switch and credentials: identity check on freshen, "unreadable since" tied to the account, keychain read tried twice, polls capped at a reset, the auto loop's wait, the export envelope** (draft).
- [x] **34. Reviewer gaps, run: a signed-out login in use opens from its profile, history on the fast path, the resolved claude path, a profile's theme, claude found on PATH** (draft).
- [x] **35. Reviewer gaps, command line: purge asks and removes all app data and the menu bar agent (`--yes` for scripts), lockstep within 5 s, move/swap by email or alias, switch/status/config JSON as cswap's, import checks** (draft).
- [x] **36. Reviewer gaps, menu bar: account name and per-model limits in the title, Open Log reveals, menubar.err, the health row ages the account in use's reading** (draft).
- [x] **37. The partials: `isSet` from the keys stored, the auto loop's idle crawl and next-poll wait; the blank-uuid backfill is not portable (it would re-key the account)** (draft).
- [x] **9. Command line.** `claude-manager list|status|switch|auto --once|add-token|remove|purge|export|import|run`, as cswap's (#27, draft).
- Owed for all: the real runs (Add Account, switch A → B → A, export and
  import between two Macs, Open in Terminal, the menu bar, a setup-token, an
  API key). Auto-switch stays off until the switch check passes.

### claude-swap features, ported or not

Every feature in claude-swap's README and `src/`, and where it went: each
subcommand of `cli.py` (`add`, `add-token`, `disable`, `enable`, `export`,
`import`, `import-usage`, `list`, `menubar`, `purge`, `remove`, `status`,
`tui`, `update`/`upgrade`, `watch`, and the verbs `switch`, `auto`, `run`,
`map`, `alias`, `move`, `swap`, `threshold`, `priority`, `config`,
`unclaimed`, `login`, `rc`/`remote-control`), its flags, and the settings of `settings.py`.

| Feature | Here |
|---|---|
| `add` (capture the live login), `remove`, `list`, `status` | Ported: Add Account, follow (1b), Remove, the Limits page; `remove`, `list [--json]`, `status [--json]` on the command line (9) |
| `switch` | Ported: 1 |
| `auto`: strategies, lines, weekly line, cooldown, margin, `disable`/`enable`, `threshold`, `priority` | Ported: 2 |
| `auto --model` per-model windows | 5 (Model windows in Auto-Switch Settings) |
| `auto`: no-return bar, failover on failed reads, idle hold, trust in the last reading, adaptive polling, unknown model names | 2b |
| `auto --once`, `--dry-run`, `--json`, exit codes | 9: `claude-manager auto --once [--dry-run] [--json]`, exit 0/1/2/3 as cswap's; `list --json` is cswap's schema, so either app's `import-usage` takes it |
| Dead-token quarantine | 2b: a refused refresh token is never an auto-switch candidate and is not posted again until the saved login changes; Sign In Again replaces it |
| `export` / `import` | Ported: 3; `claude-manager export|import` (9) |
| Plan from the profile every 6 hours: Max 5x / 20x, Team, Pro, the server's name; a lapsed subscription; plan age; `list --json` `plan` | 16 |
| switcher.py's prompts and notices: remove confirm and in-use warning, `--slot` overwrite, empty roster, "Already on", ambiguous email chooser, unclaimed notice, restart hint, `[org]`/`[personal]` tags, aliases and instances in `list`, duplicate logins, cross-kind email, inert model names, the session-shell refusal | 18 |
| Menu bar notifications (auto-switched, quarantined, all exhausted, auto-switch failed), recent switch history, `claude-swap.log` | 17: MyGo notifications, "Recent switches" in the menu bar and `claude-manager history`, `claude-manager.log` (1 MB × 3) |
| `status`'s running instances (sessions, IDEs, entrypoint labels); start at login turned off in System Settings | 17 |
| `--json` pace (`expectedPct`, `aheadOfPace`, `projectedExhaustionAt`, `willLastToReset`), `lastGoodUsage`, `usageRetryAt` | 17 |
| Error notes: an organization barring OAuth, a refused TLS certificate, `CLAUDE_SECURESTORAGE_CONFIG_DIR` | 16 |
| `run`: a terminal signed in to another account (identity drift); a profile's own history merged into `~/.claude` | 15 |
| `run` (session mode), history and setup sharing, MCP mirror | 4; `claude-manager run <email> [folder] [--no-share] [--no-share-history]` (9); `--no-share` / `--no-share-history` as the dialog's two checkboxes (4b) |
| `map` / `unmap` (directory to account) | 9b: `claude-manager map|unmap`, and `run` with no account opens the one mapped to the folder |
| Weekly pace marker | 5 |
| Menu bar, LaunchAgent, Start at login | 6 (the app itself stays in the menu bar; MyGo's open-at-login, no LaunchAgent) |
| `alias` | 9b: `claude-manager alias`, usable wherever an email is; exported and imported |
| Slot numbers, `move`, `swap` | 11: each added account has a number from 1; `claude-manager switch 2`, `move`, `swap`; `list` by number; export and import keep it |
| `unclaimed` stash | 12: a lapsed login in use that names no added account is kept (`claude-manager-unclaimed`) before a switch replaces it; `claude-manager unclaimed [--purge ID]` |
| API-key accounts | 8b: added, switched to (Claude Code's managed key), exported and imported; no limits are read |
| `config` | Auto-Switch Settings, and `claude-manager config` (10) |
| TUI, `watch` | 14: `claude-manager tui` opens the app, `watch` on Limits; 19: its actions in the app (add the login in use, token slot, best pick, dry run with "Go live?", next best, event log, line ticks, refused rows, keys). 20: its output dialog ("Couldn't Finish", the whole error, Copy) and j/k/s keys |
| `add [--slot] [--alias]`, `disable`/`enable`, `threshold`, `priority` (command line) | 14 |
| `switch` with no account, `--strategy best|next-available` | 14 |
| `auto` in the foreground, `--threshold`, `--weekly-threshold`, `--model`, `--strategy`, `--interval`, `--include-api-key-accounts` | 14: for that run only, never saved |
| `list --token-status` | 14 |
| `run <account> -- <args>`, `--require-session` | 14 |
| `export -`, `import -` | 14 |
| `export --account`, `import --force`, `switch N --force` | 14 |
| `menubar --install-service`, `--uninstall-service`, `--service-status`, `--auto-switch`, `--no-auto-switch`, `--foreground` | 14: a LaunchAgent on macOS (as cswap's), an autostart entry on Linux, a Run key on Windows |
| `purge` | 9: `claude-manager purge --yes` |
| `upgrade`, update check (`updates.check`) | 10: a daily check and "Update to X…" in the menu bar, `claude-manager upgrade`, through MyGo's updates; they work once the app is built with an update feed (`mygo.config.ts`), which needs its signing key |
| Linux, Windows, WSL | 13: builds for all three; without a keychain Claude Code's login is `.credentials.json` and its API key `primaryApiKey`, the app's items a 0600 `vault.json`; Open in Terminal opens the system's terminal (Windows Terminal under WSL, a console on Windows) |
| Spend (extra usage) on each account | 7: an "Extra usage" row, and "extra N%" in the menu bar |
| `switch <account>` | 1; `claude-manager switch <email> [--json]` (9) |
| `add-token` with a setup-token; `usage.headerProbe` | 8: Add Token…, and "Read setup-token usage"; `claude-manager add-token <token|->` (9) |
| `add-token` with a Console API key | 8b: Add Token… takes either kind |
| `import-usage`, `--hold` | 3c: Import takes a `cswap list --json` file too, with "Don't read those accounts here for N minutes" |
| `export --full` (a same-Mac backup) | 3b: the Export dialog's "Full backup for this Mac" |
| `run --require-session` | Covered: Open in Terminal is never offered for the account in use |
| `auto --interval` | 2c (the setting) |
| `ui.theme` | 10: Appearance in the menu bar, `config set ui.theme` |
| `help` | 9: `claude-manager help` |
| `--version` | 9b: `claude-manager version` |
| `--debug` | 10: `claude-manager <command> --debug` prints each request (method, path, status, time) |
| Setting `autoswitch.threshold`, `weeklyThreshold`, `cooldownSeconds`, `hysteresisPct`, `strategy`, `model` | Ported: Auto-Switch Settings (2, 5) |
| Settings `autoswitch.intervalSeconds`, `unhealthyTicks` | 2c: Auto-Switch Settings, "Check every (seconds)" (15–3600, 60) and "Unreadable ticks before moving on" (1–100, 3) |
| Setting `autoswitch.includeApiKeyAccounts` | 8b: "Fall back on an API key account when no account has room" |
| Setting `run.shareHistory` | Covered: the Open in Terminal dialog's history checkbox (4b), asked each time |
| Settings `updates.check`, `ui.theme`, `run.shareHistory`; `config` get/set/unset/list | 10: `claude-manager config` |
| Setting `usage.headerProbe` | 8: "Read setup-token usage" in Add Token |
| README "How it works": a target's token freshened before a switch | 23: a target whose saved login lapses within 10 minutes is renewed before the switch; a refused one is quarantined and not switched to |
| README "How it works": plan refreshed every six hours | Covered: the plan comes with each login (its `subscriptionType`) |
| README "JSON output" | 9: `list`, `status`, `switch` take `--json` (cswap's schema 1); `auto --once --json` prints one event |
| A window past its reset shows `?` and its reset clock; a reading that failed to refresh is headed "last read X ago (why)" | `list`, `status`, the menu bar title, rows and tooltip, the icon (an empty bar) and the Limits page (`Limit.Passed`); `--json` is unchanged, as cswap's |
| `list --usable-first`, `usableAt` in `list --json` | `claude-manager list --usable-first`: usable now first, then those at a limit by when they free up (header "usable in 40m"), then unknown; `account.FreesUp` also times the auto loop's wait for a recovery |
| `rc` / `remote-control [NUM|EMAIL] [NAME]` | `claude-manager rc`: `run` with `remote-control` before the arguments for claude; NAME or `-n`, `-c` (`--continue`), `-w` (`--spawn worktree`), other options forwarded as typed |
| `ui.orgTag` (auto/on/off) | `claude-manager config set ui.orgTag`: the `[org]` tag in `list` and `status` shows only where another account shares the email (auto, the default), always (on) or never (off); `--json`, the ambiguity chooser and the Limits page are unchanged (`map` and the app print no tag) |
| `usage.requestLog` (opt-in) | `claude-manager config set usage.requestLog true`: one line in `claude-manager.log` per usage request: outcome, a 12-hex hash of the token, the slot, `request-id` and `cf-ray`, and `retry-after` on a 429; no email, never the token |
| `usage.fableProbe` (opt-in, with `usage.headerProbe`) | "Also read Fable usage" in Add Token, `claude-manager config set usage.fableProbe true`: the 1-token Fable request that reads Fable's weekly window is its own opt-in, as it spends Fable quota. A window read as spent (rejected, 100%) is not asked about again until its reset (`ProbeAfter`, kept in the reading, in `list --json` as `probeAfter` and taken by `import-usage`): the server's Retry-After, else the reset, else an hour, never more than a week. A refusal counts for Fable only if its representative claim is absent or `seven_day_overage_included`; no Fable request follows a rejected main probe. `config set` says when the header probe is off |
| `login [NUM|EMAIL] [--email --sso --browser --alias]` | `claude-manager login`: the Add Account sign-in from the command line (`account.Book.SignInWith`): a healthy stored login is kept unless the account was named or it is dead; a named account is checked against the one it held when the command started; the account that comes back must match the named one and `--email`; the account in use that is not added is left to `add`; a signed-in account in use has its live login rewritten. Each sign-in has its own folder, so claude-swap's "leftover that can't be cleared" check (54c19ef) and its account-id check (a0bc8b8; accounts here are keyed by id and organization) don't arise. The app's Add Account is unchanged: it replaces |
| README "Tips", "Data locations", "Uninstall" | 10: `docs/accounts.md`, for this app |

## v3 — editing configuration

- [ ] Edit `settings.json` safely (backup first, validate JSON, show a diff before saving).
- [ ] Add, edit and remove hooks.
- [ ] Add, edit and remove MCP servers.
- [ ] Enable and disable plugins and skills. Left to Claude Code: `/plugin` (`enabledPlugins`) and `/skills` (`skillOverrides`); Config stays read-only.
- [x] Edit `CLAUDE.md` and memory files: Open (its default app) and Show in Finder beside each skill, command and memory file, not an editor in the app.
- [x] Restore a `settings.json.bak*`: Show in Finder on Backups, where the user copies it over `settings.json`.

## Known limitations (v1)

Found in review and left for later.

- ~~Two encoded project dirs that share a `cwd` get the same project label.~~ Fixed: see docs/superpowers/specs/2026-10-27-debt-design.md.
- ~~Untitled sessions are rescanned up to 8 MB on each rescan.~~ Fixed: see docs/superpowers/specs/2026-10-27-debt-design.md.
- ~~Credential masking is over-broad: `basic …` and any query parameter, `--flag=` or `Name: value` string whose name holds key, token, secret, pass, auth, cookie, sig or credential (as `author: Jane`, `hotkey: ctrl+k` or `--design=x`) also hide ordinary config strings (fails safe: hides, never reveals).~~ Fixed for names: see docs/superpowers/specs/2026-10-27-debt-design.md. The `basic …` shape rule stays.
- ~~Each days-stepper click rescans all sessions (correct, but costly on rapid clicks).~~ Fixed: see docs/superpowers/specs/2026-10-27-debt-design.md.
