// Package updatecheck answers one question: is the sakura branch on
// GitHub ahead of the commit this binary was built from?
//
// The repository is private, so the unauthenticated GitHub API cannot
// be used (it returns 404). Instead the check shells out to
// `git ls-remote`, which reuses whatever credentials the user already
// has configured for git. Every failure mode — no git, no network, no
// credentials, timeout — is silent: callers simply get no result and
// show no notice.
package updatecheck

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"sakura/internal/config"
)

const (
	// RemoteURL is the canonical repository the check compares against.
	RemoteURL = "https://github.com/danjour/sakura.git"
	// Branch is the release-tracking branch whose tip means "latest".
	Branch = "sakura"
	// OptOutEnv disables the automatic check when set to a truthy value.
	OptOutEnv = "SAKURA_NO_UPDATE_CHECK"

	defaultInterval = 24 * time.Hour
	defaultTimeout  = 5 * time.Second
)

// Runner executes a git command and returns its stdout. It is a seam
// for tests; the production implementation is RunGit.
type Runner func(ctx context.Context, dir string, args ...string) ([]byte, error)

// RunGit runs git with every credential prompt disabled — terminal,
// GUI credential manager and ssh passphrase/hostkey — so a missing
// credential fails fast instead of popping a window over the TUI.
func RunGit(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	env := append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0",
		"GCM_INTERACTIVE=never",
		"GIT_ASKPASS=true",
		"SSH_ASKPASS=true",
	)
	if os.Getenv("GIT_SSH_COMMAND") == "" {
		env = append(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	cmd.Env = env
	// A credential helper or ssh child holding the pipe must not keep
	// Output() blocked past the context deadline.
	cmd.WaitDelay = 2 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if detail := sanitizeGitError(stderr.String()); detail != "" {
			return out, fmt.Errorf("%w: %s", err, detail)
		}
	}
	return out, err
}

// sanitizeGitError keeps the first stderr line for diagnostics,
// stripping any credentials embedded in a remote URL.
func sanitizeGitError(stderr string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(stderr), "\n")
	line = strings.TrimSpace(line)
	for {
		start := strings.Index(line, "://")
		if start < 0 {
			break
		}
		rest := line[start+3:]
		at := strings.Index(rest, "@")
		slash := strings.Index(rest, "/")
		if at < 0 || (slash >= 0 && slash < at) {
			break
		}
		line = line[:start+3] + rest[at+1:]
	}
	if len(line) > 300 {
		line = line[:300] + "…"
	}
	return line
}

// Result is the outcome of a check. Available is true only when both
// commits are known and differ.
type Result struct {
	Current   string
	Remote    string
	CheckedAt time.Time
	FromCache bool
	Available bool
}

// Checker compares Current against the remote branch tip, caching the
// remote tip on disk so the network is touched at most once per
// Interval.
type Checker struct {
	Current   string
	CachePath string
	Runner    Runner
	Now       func() time.Time
	Getenv    func(string) string
	Interval  time.Duration
	Timeout   time.Duration
}

func (c Checker) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c Checker) getenv(key string) string {
	if c.Getenv != nil {
		return c.Getenv(key)
	}
	return os.Getenv(key)
}

func (c Checker) runner() Runner {
	if c.Runner != nil {
		return c.Runner
	}
	return RunGit
}

// OptedOut reports whether the automatic check is disabled by env.
func (c Checker) OptedOut() bool {
	return Truthy(c.getenv(OptOutEnv))
}

// Truthy interprets an env-style boolean. Empty, "0", "false", "no"
// and "off" are false; anything else is true.
func Truthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

type cacheFile struct {
	CheckedAt    time.Time `json:"checked_at"`
	RemoteCommit string    `json:"remote_commit"`
	// Failed marks a negative cache entry: the last check could not
	// reach GitHub, so automatic checks stay quiet until it expires
	// instead of retrying (and possibly prompting) every startup.
	Failed bool `json:"failed,omitempty"`
}

// Check returns the comparison result. ok is false when no result
// could be determined (opted out, unknown current commit, git/network
// failure) — callers must stay silent in that case. With force, the
// cache and the opt-out are bypassed (explicit user request via
// /update), but failures still return ok=false.
func (c Checker) Check(ctx context.Context, force bool) (Result, bool) {
	current := NormalizeCommit(c.Current)
	if current == "" && !force {
		// Dev/dirty build: no automatic notice. An explicit check
		// still reports the remote tip so /update can show it.
		return Result{}, false
	}
	if !force && c.OptedOut() {
		return Result{}, false
	}
	interval := c.Interval
	if interval <= 0 {
		interval = defaultInterval
	}
	now := c.now()
	if !force && c.CachePath != "" {
		if cached, err := readCache(c.CachePath); err == nil &&
			now.Sub(cached.CheckedAt) < interval && !cached.CheckedAt.After(now) {
			if cached.Failed {
				return Result{}, false
			}
			remote := NormalizeCommit(cached.RemoteCommit)
			if remote != "" {
				return Result{
					Current:   current,
					Remote:    remote,
					CheckedAt: cached.CheckedAt,
					FromCache: true,
					Available: Available(current, remote),
				}, true
			}
		}
	}

	timeout := c.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// Neutral directory: running inside the user's current repo would
	// let its local git config (url.insteadOf, credential.helper)
	// redirect or execute during an automatic check.
	out, err := c.runner()(runCtx, os.TempDir(), "ls-remote", RemoteURL, "refs/heads/"+Branch)
	if err != nil {
		c.cacheFailure(now)
		return Result{}, false
	}
	remote := ParseLsRemote(string(out), Branch)
	if remote == "" {
		c.cacheFailure(now)
		return Result{}, false
	}
	if c.CachePath != "" {
		// Best effort: a cache write failure must not lose the result.
		_ = writeCache(c.CachePath, cacheFile{CheckedAt: now, RemoteCommit: remote})
	}
	return Result{
		Current:   current,
		Remote:    remote,
		CheckedAt: now,
		Available: Available(current, remote),
	}, true
}

func (c Checker) cacheFailure(now time.Time) {
	if c.CachePath != "" {
		_ = writeCache(c.CachePath, cacheFile{CheckedAt: now, Failed: true})
	}
}

func readCache(path string) (cacheFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return cacheFile{}, err
	}
	var cached cacheFile
	if err := json.Unmarshal(data, &cached); err != nil {
		return cacheFile{}, err
	}
	return cached, nil
}

func writeCache(path string, cached cacheFile) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(cached)
	if err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(filepath.Dir(path), ".update-check-*.tmp")
	if err != nil {
		return err
	}
	tmp := tmpFile.Name()
	defer func() { _ = os.Remove(tmp) }()
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// DefaultCachePath is <config>/sakura/update-check.json, following the
// same config directory convention as the rest of sakura.
func DefaultCachePath() (string, error) {
	configDir, err := config.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "sakura", "update-check.json"), nil
}

// ParseLsRemote extracts the commit for refs/heads/<branch> from
// `git ls-remote` output ("<sha>\t<ref>" per line).
func ParseLsRemote(output, branch string) string {
	want := "refs/heads/" + branch
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == want {
			return NormalizeCommit(fields[0])
		}
	}
	return ""
}

// NormalizeCommit lowercases and validates a full hex commit SHA
// (40 chars for SHA-1 repos, 64 for SHA-256). Anything else — "dev",
// short SHAs, empty — normalizes to "" (unknown).
func NormalizeCommit(commit string) string {
	commit = strings.ToLower(strings.TrimSpace(commit))
	if len(commit) != 40 && len(commit) != 64 {
		return ""
	}
	for _, r := range commit {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return ""
		}
	}
	return commit
}

// Available reports whether remote is a different known commit than
// current. ls-remote alone cannot prove ancestry, so for binaries
// built from the tracked branch "different" means the branch moved.
func Available(current, remote string) bool {
	current, remote = NormalizeCommit(current), NormalizeCommit(remote)
	return current != "" && remote != "" && current != remote
}

// Short abbreviates a commit for display.
func Short(commit string) string {
	commit = strings.TrimSpace(commit)
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// Clone describes a local checkout of the sakura repository.
type Clone struct {
	Root   string
	Branch string
	Head   string
	Dirty  bool
}

// InspectClone reports whether cwd is inside a clone whose origin is
// the sakura repository. ok is false for any other directory.
func InspectClone(ctx context.Context, runner Runner, cwd string) (Clone, bool) {
	if runner == nil {
		runner = RunGit
	}
	if strings.TrimSpace(cwd) == "" {
		return Clone{}, false
	}
	rootOut, err := runner(ctx, cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return Clone{}, false
	}
	root := strings.TrimSpace(string(rootOut))
	if root == "" {
		return Clone{}, false
	}
	originOut, err := runner(ctx, root, "remote", "get-url", "origin")
	if err != nil || !IsSakuraRemote(string(originOut)) {
		return Clone{}, false
	}
	clone := Clone{Root: root}
	if branchOut, err := runner(ctx, root, "branch", "--show-current"); err == nil {
		clone.Branch = strings.TrimSpace(string(branchOut))
	}
	if headOut, err := runner(ctx, root, "rev-parse", "HEAD"); err == nil {
		clone.Head = NormalizeCommit(string(headOut))
	}
	if statusOut, err := runner(ctx, root, "status", "--porcelain"); err == nil {
		clone.Dirty = strings.TrimSpace(string(statusOut)) != ""
	} else {
		// Unknown tree state: treat as dirty so nothing pulls over it.
		clone.Dirty = true
	}
	return clone, true
}

// IsSakuraRemote matches the https and ssh spellings of the canonical
// repository URL, with or without the .git suffix.
func IsSakuraRemote(rawURL string) bool {
	url := strings.ToLower(strings.TrimSpace(rawURL))
	url = strings.TrimSuffix(url, "/")
	url = strings.TrimSuffix(url, ".git")
	// Drop any userinfo/port so https://user@github.com/... and
	// ssh://git@github.com:22/... match the canonical forms.
	if scheme, rest, ok := strings.Cut(url, "://"); ok {
		if at := strings.LastIndex(rest, "@"); at >= 0 {
			rest = rest[at+1:]
		}
		if host, path, ok := strings.Cut(rest, "/"); ok {
			if colon := strings.Index(host, ":"); colon >= 0 {
				host = host[:colon]
			}
			url = scheme + "://" + host + "/" + path
		}
	}
	switch url {
	case "https://github.com/danjour/sakura",
		"http://github.com/danjour/sakura",
		"git@github.com:danjour/sakura",
		"git@ssh.github.com:danjour/sakura",
		"ssh://git@github.com/danjour/sakura",
		"ssh://git@ssh.github.com/danjour/sakura",
		"ssh://github.com/danjour/sakura",
		"ssh://ssh.github.com/danjour/sakura":
		return true
	default:
		return false
	}
}

// PullFastForward updates the clone's sakura branch. Callers must have
// verified the tree is clean and the branch is checked out; this only
// ever fast-forwards, never merges or forces.
func PullFastForward(ctx context.Context, runner Runner, root string) error {
	if runner == nil {
		runner = RunGit
	}
	_, err := runner(ctx, root, "pull", "--ff-only", "origin", Branch)
	return err
}
