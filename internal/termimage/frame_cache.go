package termimage

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// The on-disk frame cache (iTerm2 local-file protocol only) is
// content-addressed: one "<sha256>.png" per distinct frame, in a directory
// shared by every renderer in this process and by every other Sakura
// process for the same user. Nothing used to remove files, so the directory
// grew with every distinct image ever shown. Pruning below bounds it.
//
// Frame sizes are small: attachment thumbnails are at most 180x144 and media
// previews at most 540x432, so a photo-like PNG is roughly 15-150 KiB (a
// worst-case noise frame is ~700 KiB). A 64 MiB cap therefore keeps on the
// order of hundreds of media frames or thousands of thumbnails, and the
// file-count cap bounds inode use and the cost of the prune scan itself
// when frames are tiny.
//
// Safety constraints, because the path is handed to the terminal, which
// opens the file asynchronously, possibly in another process:
//
//   - Only files matching the cache naming scheme are ever removed; temp
//     files from an in-progress atomic write and anything else in the
//     directory are left alone.
//   - A file used recently is never removed. cachePNGFrame refreshes the
//     mtime on a hit, so mtime is last-use time, and files younger than the
//     grace period are exempt. The file written/used by the current call is
//     additionally exempt by name. This makes the caps soft during a burst
//     of new images: the cache can exceed them until those files age past
//     the grace period, after which the next prune enforces the caps.
//   - Each candidate is re-stat'ed immediately before removal and skipped
//     if its mtime changed (another process just used it). A residual race
//     of a few microseconds between that check and the removal remains;
//     the worst case is one image failing to load in the other terminal,
//     and the frame is rewritten on its next transmit.
//   - All prune errors are tolerated: a file that vanished or cannot be
//     removed never fails rendering.
//
// Cost is amortized: pruning is attempted at most once per interval per
// cache directory per process, on the transmit path only (not per frame
// redraw or placement move), and runs in the background so a scan never
// stalls rendering. A scan under the caps is one ReadDir plus a stat per
// entry, with no sort. If the process exits mid-prune, the next run simply
// prunes again.
type frameCacheLimits struct {
	maxBytes int64
	maxFiles int
	grace    time.Duration
}

var defaultFrameCacheLimits = frameCacheLimits{
	maxBytes: 64 << 20,
	maxFiles: 4096,
	grace:    time.Hour,
}

const frameCachePruneInterval = time.Minute

var (
	frameCachePruneMu   sync.Mutex
	frameCacheLastPrune = make(map[string]time.Time)
)

// removeFrameCacheFile is a test seam for simulating removal failures.
var removeFrameCacheFile = os.Remove

// pruneFrameCacheInBackground runs a prune off the render path. It is a
// test seam so tests can run pruning synchronously instead.
var pruneFrameCacheInBackground = func(prune func()) { go prune() }

// maybePruneFrameCache prunes cacheDir unless this process already pruned it
// within frameCachePruneInterval. keepPath is the file the caller is about
// to hand to the terminal and is never removed.
func maybePruneFrameCache(cacheDir, keepPath string, now time.Time) {
	frameCachePruneMu.Lock()
	if last, ok := frameCacheLastPrune[cacheDir]; ok && now.Sub(last) < frameCachePruneInterval {
		frameCachePruneMu.Unlock()
		return
	}
	// Claim the slot before scanning so concurrent renderers in this
	// process do not scan at the same time.
	frameCacheLastPrune[cacheDir] = now
	frameCachePruneMu.Unlock()

	limits := defaultFrameCacheLimits
	pruneFrameCacheInBackground(func() {
		pruneFrameCache(cacheDir, keepPath, limits, now)
	})
}

type frameCacheEntry struct {
	name  string
	size  int64
	mtime time.Time
}

// pruneFrameCache removes oldest-used cache files until the directory is
// within limits, subject to the grace period and keepPath exemptions. It is
// best-effort and never reports an error.
func pruneFrameCache(cacheDir, keepPath string, limits frameCacheLimits, now time.Time) {
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	keepName := filepath.Base(keepPath)
	cutoff := now.Add(-limits.grace)

	var totalBytes int64
	var files []frameCacheEntry
	for _, entry := range entries {
		if !isFrameCacheName(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			// Vanished mid-scan, or not a plain file (e.g. a symlink):
			// not ours to remove.
			continue
		}
		files = append(files, frameCacheEntry{name: entry.Name(), size: info.Size(), mtime: info.ModTime()})
		totalBytes += info.Size()
	}
	if totalBytes <= limits.maxBytes && len(files) <= limits.maxFiles {
		return
	}

	sort.Slice(files, func(i, j int) bool {
		if !files[i].mtime.Equal(files[j].mtime) {
			return files[i].mtime.Before(files[j].mtime)
		}
		return files[i].name < files[j].name
	})

	remaining := len(files)
	for _, file := range files {
		if totalBytes <= limits.maxBytes && remaining <= limits.maxFiles {
			return
		}
		if file.name == keepName || file.mtime.After(cutoff) {
			continue
		}
		path := filepath.Join(cacheDir, file.name)
		info, err := os.Lstat(path)
		if err != nil {
			// Already gone (e.g. another process pruned it): it no
			// longer counts against the caps.
			totalBytes -= file.size
			remaining--
			continue
		}
		if !info.Mode().IsRegular() || info.Size() != file.size || !info.ModTime().Equal(file.mtime) {
			// Changed since the scan; another process is using it.
			continue
		}
		if err := removeFrameCacheFile(path); err != nil {
			continue
		}
		totalBytes -= file.size
		remaining--
	}
}

// isFrameCacheName reports whether name matches the "<sha256>.png" scheme
// written by cachePNGFrame.
func isFrameCacheName(name string) bool {
	const digestHexLen = 64
	if len(name) != digestHexLen+len(".png") || !strings.HasSuffix(name, ".png") {
		return false
	}
	for _, c := range name[:digestHexLen] {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
