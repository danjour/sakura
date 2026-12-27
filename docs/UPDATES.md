# Update notice

When a new commit lands on the `sakura` branch on GitHub, the TUI
shows a one-line banner in the footer:

```
⬆ atualização disponível abc1234 → def5678 · /update
```

The banner stays until the binary is rebuilt from the newer commit.
It never steals focus and disappears on its own once you are current.

## How it works

- The binary knows the commit it was built from: the release build
  stamps it via ldflags (`sakura --version` shows it, e.g.
  `sakura 0.0.33 (abc1234)`), and a plain `go build` from a clean
  clone uses the VCS stamp the Go toolchain embeds. Dev builds and
  dirty-tree builds have no trustworthy commit, so they never show
  the banner.
- On TUI startup, an asynchronous check compares that commit with
  the tip of the `sakura` branch. The repository is private, so the
  unauthenticated GitHub API cannot be used; instead the check runs
  `git ls-remote https://github.com/danjour/sakura.git refs/heads/sakura`,
  reusing whatever credentials your git already has. If git, network
  or credentials are missing, the check fails silently — no banner,
  no error.
- The remote tip is cached in `<config>/sakura/update-check.json`
  for 24 hours, so the network is touched at most once a day.
  Failures are cached too, and every credential prompt (terminal,
  GUI credential manager, ssh) is disabled for the check, so a
  missing credential never pops a window over the TUI.

## Opting out

Set `SAKURA_NO_UPDATE_CHECK=1` to disable the automatic startup
check. An explicit `/update` still checks.

## `/update`

`/update` forces a fresh check and reports the current version/commit
and the branch tip. Then:

- **Inside a clean clone of this repo on the `sakura` branch:** it
  runs `git pull --ff-only origin sakura` and tells you to rebuild
  (`go run ./cmd/sakura-release build`) and restart. It never merges,
  rebases or forces anything.
- **Dirty tree or another branch:** it refuses to pull over your
  work and prints the exact commands to run yourself.
- **Outside a clone:** it prints clone + build instructions.

Note the comparison is commit-based, not version-based: any new
commit on `sakura` counts as an update, even between releases.
