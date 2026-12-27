package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func newEvictionAgent(maxSessions int) *Agent {
	return &Agent{sessions: make(map[string]*acpSession), maxSessions: maxSessions}
}

func registerIdle(t *testing.T, a *Agent, id string) *acpSession {
	t.Helper()
	sess, existed := a.registerSession(id, "/tmp", nil, "model", nil, false, effortCatalog{})
	if existed {
		t.Fatalf("registerSession %s: existed, want new", id)
	}
	a.releaseSession(sess)
	return sess
}

func assertSessionPresent(t *testing.T, a *Agent, id string, want bool) {
	t.Helper()
	sess := a.session(id)
	if want && sess == nil {
		t.Fatalf("session %s missing, want present", id)
	}
	if !want && sess != nil {
		a.releaseSession(sess)
		t.Fatalf("session %s present, want evicted", id)
	}
	if sess != nil {
		a.releaseSession(sess)
	}
}

func TestEvictsLeastRecentlyUsedIdleSession(t *testing.T) {
	a := newEvictionAgent(3)
	registerIdle(t, a, "s1")
	registerIdle(t, a, "s2")
	registerIdle(t, a, "s3")
	// Touch s1 so s2 becomes least recently used.
	assertSessionPresent(t, a, "s1", true)

	registerIdle(t, a, "s4")

	if got := len(a.sessions); got != 3 {
		t.Fatalf("sessions = %d, want cap 3", got)
	}
	assertSessionPresent(t, a, "s2", false)
	assertSessionPresent(t, a, "s1", true)
	assertSessionPresent(t, a, "s3", true)
	assertSessionPresent(t, a, "s4", true)
}

func TestEvictionNeverTakesSessionInUse(t *testing.T) {
	a := newEvictionAgent(2)
	held, _ := a.registerSession("s1", "/tmp", nil, "model", nil, false, effortCatalog{})
	registerIdle(t, a, "s2")
	// s1 is oldest but in use; idle s2 must go instead.
	registerIdle(t, a, "s3")
	assertSessionPresent(t, a, "s2", false)
	assertSessionPresent(t, a, "s3", true)
	if a.sessions["s1"] != held {
		t.Fatal("in-use session s1 was evicted")
	}
	a.releaseSession(held)

	// All sessions in use: cap is exceeded rather than evicting active
	// work, and releasing back down prunes to the cap.
	b := newEvictionAgent(1)
	first, _ := b.registerSession("a", "/tmp", nil, "model", nil, false, effortCatalog{})
	second, _ := b.registerSession("b", "/tmp", nil, "model", nil, false, effortCatalog{})
	if got := len(b.sessions); got != 2 {
		t.Fatalf("sessions with all in use = %d, want 2 (cap exceeded, none evicted)", got)
	}
	b.releaseSession(second)
	if got := len(b.sessions); got != 1 {
		t.Fatalf("sessions after release = %d, want cap 1", got)
	}
	if b.sessions["a"] != first {
		t.Fatal("in-use session a was evicted on release of b")
	}
	b.releaseSession(first)
}

func TestEvictedSessionClosesWorkspaceAndPromptIsUnknown(t *testing.T) {
	a := newEvictionAgent(1)
	sess := registerIdle(t, a, "s1")
	closed := 0
	sess.workspace = &Workspace{Cleanup: func() error { closed++; return nil }}

	registerIdle(t, a, "s2")

	if closed != 1 {
		t.Fatalf("workspace Cleanup called %d times, want 1 on eviction", closed)
	}
	params, err := json.Marshal(PromptParams{SessionID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.handleSessionPrompt(context.Background(), params); err == nil ||
		!strings.Contains(err.Error(), "unknown session: s1") {
		t.Fatalf("prompt to evicted session = %v, want unknown session", err)
	}
}

func TestSessionEvictionConcurrent(t *testing.T) {
	a := newEvictionAgent(16)
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("s%02d", i)
			sess, _ := a.registerSession(id, "/tmp", nil, "model", nil, false, effortCatalog{})
			a.releaseSession(sess)
			if got := a.session(id); got != nil {
				a.releaseSession(got)
			}
		}(i)
	}
	wg.Wait()
	if got := len(a.sessions); got > 16 {
		t.Fatalf("sessions = %d, want <= cap 16", got)
	}
	for _, sess := range a.sessions {
		if sess.refs != 0 {
			t.Fatalf("session %s refs = %d, want 0", sess.id, sess.refs)
		}
	}
}

// BenchmarkRegisterSessionAtCap measures steady-state register+release
// with eviction at the default cap (LRU scan over the session map).
func BenchmarkRegisterSessionAtCap(b *testing.B) { benchmarkRegisterSession(b, defaultMaxACPSessions) }

// BenchmarkRegisterSessionNoEviction is the same workload with the cap
// effectively disabled, isolating the eviction overhead above.
func BenchmarkRegisterSessionNoEviction(b *testing.B) { benchmarkRegisterSession(b, 1<<30) }

func benchmarkRegisterSession(b *testing.B, maxSessions int) {
	a := newEvictionAgent(maxSessions)
	for i := 0; i < defaultMaxACPSessions; i++ {
		sess, _ := a.registerSession(fmt.Sprintf("seed%03d", i), "/tmp", nil, "model", nil, false, effortCatalog{})
		a.releaseSession(sess)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sess, _ := a.registerSession(fmt.Sprintf("bench%d", i), "/tmp", nil, "model", nil, false, effortCatalog{})
		a.releaseSession(sess)
	}
	if maxSessions == defaultMaxACPSessions {
		if got := len(a.sessions); got != defaultMaxACPSessions {
			b.Fatalf("sessions = %d, want %d", got, defaultMaxACPSessions)
		}
	}
}
