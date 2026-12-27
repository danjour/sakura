package cli

import (
	"runtime/debug"
	"strings"

	"sakura/internal/updatecheck"
)

// commit is stamped by the release build via ldflags
// (-X sakura/internal/cli.commit=<sha>). Plain `go build` from a
// clone leaves it empty and buildCommit falls back to the VCS stamp
// the Go toolchain embeds.
var commit = ""

// buildCommit returns the full commit this binary was built from, or
// "" when unknown (dev build outside a clone, or a dirty tree — a
// modified build is not any published commit, so update checks stay
// silent for it).
func buildCommit() string {
	if stamped := updatecheck.NormalizeCommit(commit); stamped != "" {
		return stamped
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	revision := ""
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			if strings.TrimSpace(setting.Value) == "true" {
				return ""
			}
		}
	}
	return updatecheck.NormalizeCommit(revision)
}

// versionLabel is what --version prints after "sakura": the version,
// plus the short build commit when one is known.
func versionLabel() string {
	if build := buildCommit(); build != "" {
		return version + " (" + updatecheck.Short(build) + ")"
	}
	return version
}
