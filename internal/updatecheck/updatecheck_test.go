package updatecheck

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	commitA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	commitB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func fakeRunner(remote string, calls *int) Runner {
	return func(_ context.Context, _ string, args ...string) ([]byte, error) {
		*calls++
		if len(args) > 0 && args[0] == "ls-remote" {
			return []byte(remote + "\trefs/heads/sakura\n"), nil
		}
		return nil, errors.New("unexpected args")
	}
}

func TestCheckAvailableAndUpToDate(t *testing.T) {
	now := time.Date(2026, 12, 26, 22, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		remote string
		want   bool
	}{
		{commitB, true},
		{commitA, false},
	} {
		calls := 0
		checker := Checker{
			Current:   commitA,
			CachePath: filepath.Join(t.TempDir(), "update-check.json"),
			Runner:    fakeRunner(tc.remote, &calls),
			Now:       func() time.Time { return now },
			Getenv:    func(string) string { return "" },
		}
		result, ok := checker.Check(context.Background(), false)
		if !ok {
			t.Fatalf("remote %s: check not ok", tc.remote)
		}
		if result.Available != tc.want || result.Remote != tc.remote || result.FromCache {
			t.Fatalf("remote %s: result = %+v, want available=%v", tc.remote, result, tc.want)
		}
		if calls != 1 {
			t.Fatalf("runner calls = %d, want 1", calls)
		}
	}
}

func TestCheckUsesFreshCacheAndRechecksStale(t *testing.T) {
	now := time.Date(2026, 12, 26, 22, 0, 0, 0, time.UTC)
	cachePath := filepath.Join(t.TempDir(), "update-check.json")
	calls := 0
	checker := Checker{
		Current:   commitA,
		CachePath: cachePath,
		Runner:    fakeRunner(commitB, &calls),
		Now:       func() time.Time { return now },
		Getenv:    func(string) string { return "" },
	}
	if _, ok := checker.Check(context.Background(), false); !ok {
		t.Fatal("first check not ok")
	}
	now = now.Add(time.Hour)
	result, ok := checker.Check(context.Background(), false)
	if !ok || !result.FromCache || !result.Available {
		t.Fatalf("cached result = %+v ok=%v", result, ok)
	}
	if calls != 1 {
		t.Fatalf("fresh cache still hit the network: calls = %d", calls)
	}
	now = now.Add(24 * time.Hour)
	result, ok = checker.Check(context.Background(), false)
	if !ok || result.FromCache {
		t.Fatalf("stale result = %+v ok=%v", result, ok)
	}
	if calls != 2 {
		t.Fatalf("stale cache did not recheck: calls = %d", calls)
	}
	// Force bypasses even a fresh cache.
	if _, ok := checker.Check(context.Background(), true); !ok || calls != 3 {
		t.Fatalf("forced check: ok=%v calls=%d", ok, calls)
	}
}

func TestCheckOptOutAndUnknownCurrent(t *testing.T) {
	calls := 0
	base := Checker{
		Current: commitA,
		Runner:  fakeRunner(commitB, &calls),
		Getenv:  func(key string) string { return map[string]string{OptOutEnv: "1"}[key] },
	}
	if _, ok := base.Check(context.Background(), false); ok {
		t.Fatal("opted-out check returned a result")
	}
	if calls != 0 {
		t.Fatalf("opted-out check ran git %d times", calls)
	}
	// Explicit /update (force) bypasses the opt-out.
	if _, ok := base.Check(context.Background(), true); !ok {
		t.Fatal("forced check should bypass opt-out")
	}

	dev := base
	dev.Current = "dev"
	dev.Getenv = func(string) string { return "" }
	if _, ok := dev.Check(context.Background(), false); ok {
		t.Fatal("dev build without a commit must not report updates automatically")
	}
	result, ok := dev.Check(context.Background(), true)
	if !ok || result.Available || result.Remote != commitB {
		t.Fatalf("explicit dev check = %+v ok=%v, want remote tip without Available", result, ok)
	}
}

func TestCheckSilentOnGitFailure(t *testing.T) {
	checker := Checker{
		Current: commitA,
		Runner: func(context.Context, string, ...string) ([]byte, error) {
			return nil, errors.New("no credentials")
		},
		Getenv: func(string) string { return "" },
	}
	if _, ok := checker.Check(context.Background(), false); ok {
		t.Fatal("git failure must be silent (ok=false)")
	}
}

func TestParseLsRemote(t *testing.T) {
	output := commitA + "\tHEAD\n" + commitB + "\trefs/heads/sakura\n" +
		commitA + "\trefs/heads/main\n"
	if got := ParseLsRemote(output, "sakura"); got != commitB {
		t.Fatalf("ParseLsRemote = %q, want %q", got, commitB)
	}
	if got := ParseLsRemote("garbage\n", "sakura"); got != "" {
		t.Fatalf("ParseLsRemote garbage = %q", got)
	}
	if got := ParseLsRemote(commitB+" refs/heads/other\n", "sakura"); got != "" {
		t.Fatalf("ParseLsRemote wrong branch = %q", got)
	}
}

func TestNormalizeAndAvailable(t *testing.T) {
	if got := NormalizeCommit(strings.ToUpper(commitA)); got != commitA {
		t.Fatalf("NormalizeCommit uppercase = %q", got)
	}
	for _, bad := range []string{"", "dev", "abc1234", strings.Repeat("z", 40)} {
		if got := NormalizeCommit(bad); got != "" {
			t.Fatalf("NormalizeCommit(%q) = %q, want empty", bad, got)
		}
	}
	if !Available(commitA, commitB) || Available(commitA, commitA) || Available("dev", commitB) {
		t.Fatal("Available comparison wrong")
	}
	if Short(commitA) != "aaaaaaa" {
		t.Fatalf("Short = %q", Short(commitA))
	}
}

func TestTruthy(t *testing.T) {
	for value, want := range map[string]bool{
		"": false, "0": false, "false": false, "No": false, "off": false,
		"1": true, "true": true, "yes": true, "anything": true,
	} {
		if got := Truthy(value); got != want {
			t.Fatalf("Truthy(%q) = %v, want %v", value, got, want)
		}
	}
}

func TestInspectClone(t *testing.T) {
	runner := func(_ context.Context, _ string, args ...string) ([]byte, error) {
		switch strings.Join(args, " ") {
		case "rev-parse --show-toplevel":
			return []byte("/repo\n"), nil
		case "remote get-url origin":
			return []byte("git@github.com:danjour/sakura.git\n"), nil
		case "branch --show-current":
			return []byte("sakura\n"), nil
		case "status --porcelain":
			return []byte(" M file.go\n"), nil
		default:
			return nil, errors.New("unexpected")
		}
	}
	clone, ok := InspectClone(context.Background(), runner, "/repo/sub")
	if !ok || clone.Root != "/repo" || clone.Branch != "sakura" || !clone.Dirty {
		t.Fatalf("clone = %+v ok=%v", clone, ok)
	}

	other := func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if args[0] == "rev-parse" {
			return []byte("/repo\n"), nil
		}
		return []byte("https://github.com/someone/else.git\n"), nil
	}
	if _, ok := InspectClone(context.Background(), other, "/repo"); ok {
		t.Fatal("foreign remote must not count as a sakura clone")
	}
}

func TestIsSakuraRemote(t *testing.T) {
	for _, url := range []string{
		"https://github.com/danjour/sakura.git",
		"https://github.com/danjour/sakura",
		"git@github.com:danjour/sakura.git",
		"ssh://git@github.com/danjour/sakura.git",
	} {
		if !IsSakuraRemote(url) {
			t.Fatalf("IsSakuraRemote(%q) = false", url)
		}
	}
	for _, url := range []string{
		"https://github.com/danjour/sakura-fork.git",
		"https://example.com/danjour/sakura.git",
		"",
	} {
		if IsSakuraRemote(url) {
			t.Fatalf("IsSakuraRemote(%q) = true", url)
		}
	}
}

func TestCacheFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "update-check.json")
	want := cacheFile{CheckedAt: time.Unix(123, 0).UTC(), RemoteCommit: commitB}
	if err := writeCache(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := readCache(path)
	if err != nil || !got.CheckedAt.Equal(want.CheckedAt) || got.RemoteCommit != want.RemoteCommit {
		t.Fatalf("cache = %+v err=%v", got, err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("cache dir entries = %v err=%v, want only the cache file", entries, err)
	}
}

func TestCheckNegativeCache(t *testing.T) {
	now := time.Date(2026, 12, 26, 22, 0, 0, 0, time.UTC)
	calls := 0
	checker := Checker{
		Current:   commitA,
		CachePath: filepath.Join(t.TempDir(), "update-check.json"),
		Runner: func(context.Context, string, ...string) ([]byte, error) {
			calls++
			return nil, errors.New("no credentials")
		},
		Now:    func() time.Time { return now },
		Getenv: func(string) string { return "" },
	}
	if _, ok := checker.Check(context.Background(), false); ok || calls != 1 {
		t.Fatalf("first failing check ok=%v calls=%d", ok, calls)
	}
	now = now.Add(time.Hour)
	if _, ok := checker.Check(context.Background(), false); ok || calls != 1 {
		t.Fatalf("negative cache must suppress retries: ok=%v calls=%d", ok, calls)
	}
	// Explicit check still retries.
	if _, ok := checker.Check(context.Background(), true); ok || calls != 2 {
		t.Fatalf("forced check ok=%v calls=%d", ok, calls)
	}
}

func TestSanitizeGitError(t *testing.T) {
	got := sanitizeGitError("fatal: Authentication failed for 'https://user:secret@github.com/danjour/sakura.git/'\nmore")
	if strings.Contains(got, "secret") || strings.Contains(got, "user:") {
		t.Fatalf("credentials leaked: %q", got)
	}
	if !strings.Contains(got, "github.com/danjour/sakura") {
		t.Fatalf("detail lost: %q", got)
	}
}
