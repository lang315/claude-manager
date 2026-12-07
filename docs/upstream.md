# Upstream: claude-swap

Claude Manager's account switching is a Go rewrite of claude-swap's ideas.
This file says where they come from and how far they have been followed.

| | |
|---|---|
| Upstream | [realiti4/claude-swap](https://github.com/realiti4/claude-swap) (Python, MIT, © 2026 Onur Cetinkol) |
| Fork | [lang315/claude-swap](https://github.com/lang315/claude-swap), synced with upstream on GitHub |
| Local copy | `example/` in this repo, a read-only clone of the fork, ignored by git |
| Synced to | `c679d64` (2026-12-07) |

"Synced to" is the last upstream commit whose changes were weighed for
this app: ported, found already done, or left out on purpose. Move it
forward in the same pull request that ports the changes.

## Sync

1. Sync the fork with upstream on GitHub (Sync fork), then fetch:

   ```sh
   git clone git@github.com:lang315/claude-swap.git example   # first time only
   git -C example fetch origin
   ```

2. List what changed since "Synced to". Changes outside `src/` (CI,
   packaging, Python versions) rarely bear on this app:

   ```sh
   git -C example log --no-merges --format='%h %ad %s' --date=short c679d64..origin/main -- src
   git -C example show <sha> -- src
   ```

3. For each commit, decide: port, already done, or not applicable (a
   Python-only, Windows-only or cswap-only matter). Record the left-out
   ones below, with the reason, so the next sync does not weigh them again.

4. Port in a pull request, update "Synced to" and the commands above, then
   `git -C example checkout origin/main`.

## Left out on purpose

Upstream changes weighed and not ported, newest first.

| Upstream | What | Why not |
|---|---|---|
| `7980fd2`, `f731a4a`, `e53e0c3` | `cswap desktop`: a Claude Desktop window per account, and purge waiting on its starts | Not chosen for this app yet (experimental upstream) |
| `6339daf` | Usage bars coloured by severity in `list`/`status` on a terminal | Cosmetic; the CLI prints no ANSI |
| `bb519a8`, `5779284` | Warnings for ignored `settings.json` keys; `settings.local.json` overlay | Settings live in `accounts.json` (`Prefs`), not in cswap's settings files |
| `9bc2e1a`, `fc0039b` | Migration from the legacy `claude-swap` keyring service | No legacy service to migrate from |
| `e943c1b` | `cswap run` notices to stderr | `run` opens its own Terminal window; stdout never carries claude's output |
| `af13d26` | A switch under `CLAUDE_CONFIG_DIR=~/.claude` keeps the unsuffixed login | No switch happens while `CLAUDE_CONFIG_DIR` is set |
| `bb4e41c`, `9fecc99`, `3c662d0` | Slot renumbering races in swap/move/run | Logins are keyed by account, not by slot number |
| `5a57dbc`, `df883fd`, `d77d5f5` | A session profile's STALE marker; a cached scan of quarantined profiles | No STALE marker and no per-pass scan here |
| `eaa9151` | Refresh the live login by the ids it carries | The app never renews the login in use |
| `34e9482` | `cswap add`'s org-mismatch message | `add` identifies the account through the profile endpoint |
| `7494bf7`, `390c504` | A refactor; an early step of #208 | Ported as the series' final state |
