package tui

import (
	"testing"

	"sakura/internal/sessions"
)

func releaseSessionLocksUnder(t *testing.T, root string) {
	t.Helper()
	t.Cleanup(func() {
		sessions.ReleaseSessionLocksUnderForTest(root)
	})
}
