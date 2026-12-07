# Upstream: claude-swap

Claude Manager's account switching is a Go rewrite of claude-swap's ideas.
This file says where they come from and how far they have been followed.

| | |
|---|---|
| Upstream | [realiti4/claude-swap](https://github.com/realiti4/claude-swap) (Python, MIT, © 2026 Onur Cetinkol) |
| Fork | [lang315/claude-swap](https://github.com/lang315/claude-swap), synced with upstream on GitHub |
| Local copy | `example/` in this repo, a read-only clone of the fork, ignored by git |
| Synced to | `773b585` (2026-11-12) |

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
   git -C example log --no-merges --format='%h %ad %s' --date=short 773b585..origin/main -- src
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
