package termimage

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeFrameCacheFile(t *testing.T, dir string, seed, size int, mtime time.Time) string {
	t.Helper()
	path := filepath.Join(dir, fmt.Sprintf("%064x.png", seed))
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), size), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertFrameCacheExists(t *testing.T, path string, want bool) {
	t.Helper()
	_, err := os.Stat(path)
	if want && err != nil {
		t.Fatalf("%s should exist: %v", filepath.Base(path), err)
	}
	if !want && !os.IsNotExist(err) {
		t.Fatalf("%s should have been pruned, stat err = %v", filepath.Base(path), err)
	}
}

func TestPruneFrameCacheRespectsSizeLimitOldestFirst(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	var paths []string
	for i := 0; i < 5; i++ {
		// Seed 0 is the oldest, seed 4 the newest; all past the grace period.
		paths = append(paths, writeFrameCacheFile(t, dir, i, 100, now.Add(-time.Duration(10-i)*time.Hour)))
	}
	// Files that are not cache entries must neither be removed nor count
	// against the cap: an unrelated file, an in-progress atomic-write temp
	// file, and a directory that happens to match the naming scheme.
	unrelated := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(unrelated, bytes.Repeat([]byte("y"), 10_000), 0o600); err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(dir, ".sakura-lockfile-123456")
	if err := os.WriteFile(temp, bytes.Repeat([]byte("y"), 10_000), 0o600); err != nil {
		t.Fatal(err)
	}
	subdir := filepath.Join(dir, fmt.Sprintf("%064x.png", 99))
	if err := os.Mkdir(subdir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := now.Add(-24 * time.Hour)
	for _, path := range []string{unrelated, temp, subdir} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}

	pruneFrameCache(dir, "", frameCacheLimits{maxBytes: 250, maxFiles: 100, grace: time.Hour}, now)

	for i, path := range paths {
		assertFrameCacheExists(t, path, i >= 3)
	}
	for _, path := range []string{unrelated, temp, subdir} {
		assertFrameCacheExists(t, path, true)
	}
}

func TestPruneFrameCacheRespectsFileCountLimit(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	var paths []string
	for i := 0; i < 4; i++ {
		paths = append(paths, writeFrameCacheFile(t, dir, i, 10, now.Add(-time.Duration(10-i)*time.Hour)))
	}

	pruneFrameCache(dir, "", frameCacheLimits{maxBytes: 1 << 30, maxFiles: 2, grace: time.Hour}, now)

	for i, path := range paths {
		assertFrameCacheExists(t, path, i >= 2)
	}
}

func TestPruneFrameCachePreservesKeptAndRecentFiles(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	kept := writeFrameCacheFile(t, dir, 0, 100, now.Add(-10*time.Hour))
	recent := writeFrameCacheFile(t, dir, 1, 100, now.Add(-time.Minute))
	stale := writeFrameCacheFile(t, dir, 2, 100, now.Add(-9*time.Hour))

	// Cap is below the kept+recent total, so the cache stays over it: the
	// exemptions win over the limit.
	pruneFrameCache(dir, kept, frameCacheLimits{maxBytes: 50, maxFiles: 100, grace: time.Hour}, now)

	assertFrameCacheExists(t, kept, true)
	assertFrameCacheExists(t, recent, true)
	assertFrameCacheExists(t, stale, false)
}

func TestPruneFrameCacheContinuesPastRemovalFailure(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	oldest := writeFrameCacheFile(t, dir, 0, 100, now.Add(-10*time.Hour))
	next := writeFrameCacheFile(t, dir, 1, 100, now.Add(-9*time.Hour))

	original := removeFrameCacheFile
	removeFrameCacheFile = func(path string) error {
		if path == oldest {
			return errors.New("file is in use")
		}
		return original(path)
	}
	t.Cleanup(func() { removeFrameCacheFile = original })

	pruneFrameCache(dir, "", frameCacheLimits{maxBytes: 50, maxFiles: 100, grace: time.Hour}, now)

	assertFrameCacheExists(t, oldest, true)
	assertFrameCacheExists(t, next, false)
}

func TestPruneFrameCacheToleratesMissingDirectory(t *testing.T) {
	pruneFrameCache(filepath.Join(t.TempDir(), "does-not-exist"), "", defaultFrameCacheLimits, time.Now())
}

// runFrameCachePruningSynchronously makes background pruning run inline so
// tests can assert its effects (and restore swapped globals) deterministically.
func runFrameCachePruningSynchronously(t *testing.T) {
	t.Helper()
	original := pruneFrameCacheInBackground
	pruneFrameCacheInBackground = func(prune func()) { prune() }
	t.Cleanup(func() { pruneFrameCacheInBackground = original })
}

func swapFrameCacheLimits(t *testing.T, limits frameCacheLimits) {
	t.Helper()
	original := defaultFrameCacheLimits
	defaultFrameCacheLimits = limits
	t.Cleanup(func() { defaultFrameCacheLimits = original })
}

func TestCachePNGFramePrunesOldFilesAndPreservesJustWritten(t *testing.T) {
	runFrameCachePruningSynchronously(t)
	swapFrameCacheLimits(t, frameCacheLimits{maxBytes: 50, maxFiles: 100, grace: time.Hour})
	dir := t.TempDir()
	now := time.Now()
	stale := writeFrameCacheFile(t, dir, 0, 100, now.Add(-10*time.Hour))

	pngBytes := []byte("fake-png-bytes")
	path, err := cachePNGFrame(dir, pngBytes)
	if err != nil {
		t.Fatal(err)
	}
	assertFrameCacheExists(t, stale, false)
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("just-written frame missing: %v", err)
	}
	if !bytes.Equal(got, pngBytes) {
		t.Fatalf("just-written frame = %q, want %q", got, pngBytes)
	}
}

func TestCachePNGFrameSucceedsWhenPruningFails(t *testing.T) {
	runFrameCachePruningSynchronously(t)
	swapFrameCacheLimits(t, frameCacheLimits{maxBytes: 50, maxFiles: 100, grace: time.Hour})
	original := removeFrameCacheFile
	removeFrameCacheFile = func(string) error { return errors.New("file is in use") }
	t.Cleanup(func() { removeFrameCacheFile = original })

	dir := t.TempDir()
	stale := writeFrameCacheFile(t, dir, 0, 100, time.Now().Add(-10*time.Hour))

	path, err := cachePNGFrame(dir, []byte("fake-png-bytes"))
	if err != nil {
		t.Fatalf("cachePNGFrame failed when pruning could not remove a file: %v", err)
	}
	assertFrameCacheExists(t, path, true)
	assertFrameCacheExists(t, stale, true)
}

func TestCachePNGFrameHitRefreshesMtime(t *testing.T) {
	runFrameCachePruningSynchronously(t)
	dir := t.TempDir()
	pngBytes := []byte("fake-png-bytes")
	path, err := cachePNGFrame(dir, pngBytes)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}

	if _, err := cachePNGFrame(dir, pngBytes); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.ModTime().Before(time.Now().Add(-time.Minute)) {
		t.Fatalf("hit did not refresh mtime: %v", info.ModTime())
	}
}

func TestMaybePruneFrameCacheThrottlesScans(t *testing.T) {
	runFrameCachePruningSynchronously(t)
	swapFrameCacheLimits(t, frameCacheLimits{maxBytes: 50, maxFiles: 100, grace: time.Hour})
	dir := t.TempDir()
	now := time.Now()
	first := writeFrameCacheFile(t, dir, 0, 100, now.Add(-10*time.Hour))

	maybePruneFrameCache(dir, "", now)
	assertFrameCacheExists(t, first, false)

	second := writeFrameCacheFile(t, dir, 1, 100, now.Add(-10*time.Hour))
	maybePruneFrameCache(dir, "", now.Add(30*time.Second))
	assertFrameCacheExists(t, second, true)

	maybePruneFrameCache(dir, "", now.Add(2*time.Minute))
	assertFrameCacheExists(t, second, false)
}

// seedFrameCacheBench creates count cache files of size bytes each with
// distinct old mtimes, oldest first.
func seedFrameCacheBench(b *testing.B, dir string, count, size int, now time.Time) {
	b.Helper()
	for i := 0; i < count; i++ {
		path := filepath.Join(dir, fmt.Sprintf("%064x.png", i))
		file, err := os.Create(path)
		if err != nil {
			b.Fatal(err)
		}
		if err := file.Truncate(int64(size)); err != nil {
			b.Fatal(err)
		}
		if err := file.Close(); err != nil {
			b.Fatal(err)
		}
		mtime := now.Add(-time.Duration(count-i) * time.Minute).Add(-2 * time.Hour)
		if err := os.Chtimes(path, mtime, mtime); err != nil {
			b.Fatal(err)
		}
	}
}

// Steady state at the file-count cap: a throttled scan that finds the cache
// within limits and removes nothing.
func BenchmarkPruneFrameCacheScanWithinLimits(b *testing.B) {
	dir := b.TempDir()
	now := time.Now()
	seedFrameCacheBench(b, dir, defaultFrameCacheLimits.maxFiles, 8<<10, now)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pruneFrameCache(dir, "", defaultFrameCacheLimits, now)
	}
}

// Legacy bloat far past the caps, as left by a version without pruning:
// one scan removes everything down to the file-count cap. Run with a small
// -benchtime; reseeding dominates wall time.
func BenchmarkPruneFrameCacheLegacyBloat(b *testing.B) {
	dir := b.TempDir()
	now := time.Now()
	const count = 20_000
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		seedFrameCacheBench(b, dir, count, 8<<10, now)
		b.StartTimer()
		pruneFrameCache(dir, "", defaultFrameCacheLimits, now)
	}
}
