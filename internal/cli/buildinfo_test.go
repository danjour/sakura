package cli

import "testing"

func TestVersionLabelWithStampedCommit(t *testing.T) {
	oldVersion, oldCommit := version, commit
	t.Cleanup(func() { version, commit = oldVersion, oldCommit })

	version, commit = "0.0.33", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if got := buildCommit(); got != commit {
		t.Fatalf("buildCommit = %q", got)
	}
	if got := versionLabel(); got != "0.0.33 (aaaaaaa)" {
		t.Fatalf("versionLabel = %q", got)
	}

	commit = "not-a-commit"
	if got := buildCommit(); got != "" {
		// Test binaries carry no VCS stamp, so an invalid ldflags
		// value means unknown.
		t.Fatalf("buildCommit invalid stamp = %q", got)
	}
}
