package background

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type pruneClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *pruneClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *pruneClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func newPruneManager(t *testing.T, clock *pruneClock, options ManagerOptions) *Manager {
	t.Helper()
	options.RootDir = t.TempDir()
	options.Now = clock.Now
	manager, err := NewManagerWithOptions(options)
	if err != nil {
		t.Fatalf("NewManagerWithOptions: %v", err)
	}
	return manager
}

func registerAndComplete(t *testing.T, manager *Manager, id string) {
	t.Helper()
	if _, err := manager.Register(RegisterInput{TaskID: id, Type: "specialist"}); err != nil {
		t.Fatalf("Register %s: %v", id, err)
	}
	if err := manager.MarkExited(id, StatusCompleted, 0); err != nil {
		t.Fatalf("MarkExited %s: %v", id, err)
	}
}

func TestPruneCapsTerminalTasksOldestFirst(t *testing.T) {
	clock := &pruneClock{now: time.Date(2026, 6, 7, 9, 0, 0, 0, time.UTC)}
	manager := newPruneManager(t, clock, ManagerOptions{MaxTerminalTasks: 3})

	if _, err := manager.Register(RegisterInput{TaskID: "running", Type: "specialist"}); err != nil {
		t.Fatalf("Register running: %v", err)
	}
	for i := 1; i <= 5; i++ {
		clock.Advance(time.Minute)
		registerAndComplete(t, manager, fmt.Sprintf("task_%d", i))
	}

	if got := len(manager.List()); got != 4 {
		t.Fatalf("retained tasks = %d, want 3 terminal + 1 running", got)
	}
	if _, ok := manager.Get("running"); !ok {
		t.Fatal("running task was pruned")
	}
	for _, id := range []string{"task_1", "task_2"} {
		if _, ok := manager.Get(id); ok {
			t.Fatalf("%s retained, want pruned (oldest first)", id)
		}
		if got := manager.OutputPath(id); got != "" {
			t.Fatalf("OutputPath(%s) = %q, want empty for pruned task", id, got)
		}
		for _, name := range []string{id + ".json", id + ".ndjson"} {
			if _, err := os.Stat(filepath.Join(manager.RootDir(), name)); !os.IsNotExist(err) {
				t.Fatalf("pruned file %s still present (err=%v)", name, err)
			}
		}
	}
	for _, id := range []string{"task_3", "task_4", "task_5"} {
		if _, ok := manager.Get(id); !ok {
			t.Fatalf("%s pruned, want retained", id)
		}
		if _, err := os.Stat(filepath.Join(manager.RootDir(), id+".ndjson")); err != nil {
			t.Fatalf("retained output %s: %v", id, err)
		}
	}
	// A pruned task behaves like an unknown one, not a panic.
	if err := manager.UpdateStatus("task_1", StatusCompleted, 0); err == nil ||
		!strings.Contains(err.Error(), "not found") {
		t.Fatalf("UpdateStatus pruned = %v, want not found", err)
	}
	if err := manager.Kill("task_1"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("Kill pruned = %v, want not found", err)
	}
}

func TestPruneNeverEvictsJustCompletedTask(t *testing.T) {
	// Fixed clock: every task finishes at the same instant, so ordering
	// falls back to ID. The just-completed task sorts first here and
	// would be the victim without the exclusion; a completion callback
	// polling Get immediately after MarkExited must still find it.
	clock := &pruneClock{now: time.Date(2026, 6, 7, 9, 0, 0, 0, time.UTC)}
	manager := newPruneManager(t, clock, ManagerOptions{MaxTerminalTasks: 2})
	registerAndComplete(t, manager, "z1")
	registerAndComplete(t, manager, "z2")
	registerAndComplete(t, manager, "a0")

	if _, ok := manager.Get("a0"); !ok {
		t.Fatal("just-completed task a0 was pruned")
	}
	if _, ok := manager.Get("z1"); ok {
		t.Fatal("z1 retained, want pruned")
	}
	if _, ok := manager.Get("z2"); !ok {
		t.Fatal("z2 pruned, want retained")
	}
}

func TestPruneTerminalRetentionAge(t *testing.T) {
	clock := &pruneClock{now: time.Date(2026, 6, 7, 9, 0, 0, 0, time.UTC)}
	manager := newPruneManager(t, clock, ManagerOptions{
		MaxTerminalTasks:  100,
		TerminalRetention: 24 * time.Hour,
	})
	if _, err := manager.Register(RegisterInput{TaskID: "old_running", Type: "specialist"}); err != nil {
		t.Fatalf("Register old_running: %v", err)
	}
	registerAndComplete(t, manager, "old_done")
	clock.Advance(23 * time.Hour)
	registerAndComplete(t, manager, "recent_done")
	clock.Advance(2 * time.Hour)
	// Registration opportunistically runs the (hourly) age prune.
	if _, err := manager.Register(RegisterInput{TaskID: "trigger", Type: "specialist"}); err != nil {
		t.Fatalf("Register trigger: %v", err)
	}

	if _, ok := manager.Get("old_done"); ok {
		t.Fatal("old_done retained past retention age")
	}
	if _, err := os.Stat(filepath.Join(manager.RootDir(), "old_done.ndjson")); !os.IsNotExist(err) {
		t.Fatalf("old_done output still present (err=%v)", err)
	}
	if _, ok := manager.Get("recent_done"); !ok {
		t.Fatal("recent_done pruned before retention age")
	}
	if _, ok := manager.Get("old_running"); !ok {
		t.Fatal("running task pruned by age")
	}
}

func TestPruneOnLoadBoundsReloadedTasks(t *testing.T) {
	clock := &pruneClock{now: time.Date(2026, 6, 7, 9, 0, 0, 0, time.UTC)}
	root := t.TempDir()
	manager, err := NewManagerWithOptions(ManagerOptions{
		RootDir: root, Now: clock.Now, MaxTerminalTasks: 100,
	})
	if err != nil {
		t.Fatalf("NewManagerWithOptions: %v", err)
	}
	for i := 1; i <= 5; i++ {
		clock.Advance(time.Minute)
		registerAndComplete(t, manager, fmt.Sprintf("task_%d", i))
	}

	reloaded, err := NewManagerWithOptions(ManagerOptions{
		RootDir: root, Now: clock.Now, MaxTerminalTasks: 2,
	})
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got := len(reloaded.List()); got != 2 {
		t.Fatalf("reloaded retained = %d, want 2", got)
	}
	for _, id := range []string{"task_1", "task_2", "task_3"} {
		if _, ok := reloaded.Get(id); ok {
			t.Fatalf("%s retained after load prune", id)
		}
		if _, err := os.Stat(filepath.Join(root, id+".json")); !os.IsNotExist(err) {
			t.Fatalf("pruned metadata %s still present (err=%v)", id, err)
		}
	}
	for _, id := range []string{"task_4", "task_5"} {
		if _, ok := reloaded.Get(id); !ok {
			t.Fatalf("%s pruned on load, want retained", id)
		}
	}
}

func TestPruneConcurrentRegisterComplete(t *testing.T) {
	clock := &pruneClock{now: time.Date(2026, 6, 7, 9, 0, 0, 0, time.UTC)}
	manager := newPruneManager(t, clock, ManagerOptions{MaxTerminalTasks: 16})

	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("task_%02d", i)
			if _, err := manager.Register(RegisterInput{TaskID: id, Type: "specialist"}); err != nil {
				t.Errorf("Register %s: %v", id, err)
				return
			}
			if err := manager.MarkExited(id, StatusCompleted, 0); err != nil {
				t.Errorf("MarkExited %s: %v", id, err)
			}
			_, _ = manager.Get(id)
			_ = manager.List()
		}(i)
	}
	wg.Wait()
	if got := len(manager.List()); got > 16 {
		t.Fatalf("retained = %d, want <= 16", got)
	}
}

func BenchmarkPruneGateUnderCap(b *testing.B) {
	clock := &pruneClock{now: time.Date(2026, 6, 7, 9, 0, 0, 0, time.UTC)}
	manager, err := NewManagerWithOptions(ManagerOptions{RootDir: b.TempDir(), Now: clock.Now})
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < defaultMaxTerminalTasks; i++ {
		id := fmt.Sprintf("task_%03d", i)
		if _, err := manager.Register(RegisterInput{TaskID: id, Type: "specialist"}); err != nil {
			b.Fatal(err)
		}
		if err := manager.MarkExited(id, StatusCompleted, 0); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		manager.mu.Lock()
		manager.maybePruneLocked("", false)
		manager.mu.Unlock()
	}
}

// BenchmarkRegisterCompleteAtCap measures the steady-state cost added
// per finished task once retention is full: register + complete +
// prune of the oldest (including metadata/output file creation and
// removal).
func BenchmarkRegisterCompleteAtCap(b *testing.B) { benchmarkRegisterComplete(b, 0) }

// BenchmarkRegisterCompleteNoPrune is the same workload with retention
// effectively disabled, isolating the prune overhead above.
func BenchmarkRegisterCompleteNoPrune(b *testing.B) { benchmarkRegisterComplete(b, 1<<30) }

func benchmarkRegisterComplete(b *testing.B, maxTerminal int) {
	clock := &pruneClock{now: time.Date(2026, 6, 7, 9, 0, 0, 0, time.UTC)}
	manager, err := NewManagerWithOptions(ManagerOptions{RootDir: b.TempDir(), Now: clock.Now, MaxTerminalTasks: maxTerminal})
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < defaultMaxTerminalTasks; i++ {
		id := fmt.Sprintf("seed_%03d", i)
		if _, err := manager.Register(RegisterInput{TaskID: id, Type: "specialist"}); err != nil {
			b.Fatal(err)
		}
		if err := manager.MarkExited(id, StatusCompleted, 0); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		clock.Advance(time.Second)
		id := fmt.Sprintf("bench_%d", i)
		if _, err := manager.Register(RegisterInput{TaskID: id, Type: "specialist"}); err != nil {
			b.Fatal(err)
		}
		if err := manager.MarkExited(id, StatusCompleted, 0); err != nil {
			b.Fatal(err)
		}
	}
	if maxTerminal == 0 {
		if got := len(manager.List()); got != defaultMaxTerminalTasks {
			b.Fatalf("retained = %d, want %d", got, defaultMaxTerminalTasks)
		}
	}
}
