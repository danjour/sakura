package background

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"sakura/internal/fsutil"
	"sakura/internal/userdirs"
)

type Status string

const (
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusError     Status = "error"
	StatusKilled    Status = "killed"
)

func (s Status) String() string { return string(s) }

type taskPhase int

const (
	phaseRunning taskPhase = iota
	phaseKilling
	phaseCompleted
	phaseError
	phaseKilled
)

func (p taskPhase) String() string {
	switch p {
	case phaseRunning:
		return "running"
	case phaseKilling:
		return "killing"
	case phaseCompleted:
		return "completed"
	case phaseError:
		return "error"
	case phaseKilled:
		return "killed"
	default:
		return "unknown"
	}
}

func (p taskPhase) status() Status {
	switch p {
	case phaseRunning, phaseKilling:
		return StatusRunning
	case phaseCompleted:
		return StatusCompleted
	case phaseError:
		return StatusError
	case phaseKilled:
		return StatusKilled
	default:
		return ""
	}
}

type taskEvent int

const (
	taskEventUpdate taskEvent = iota
	taskEventExit
	taskEventBeginKill
	taskEventCommitKill
	taskEventAbortKill
	taskEventSetPID
)

func (e taskEvent) String() string {
	switch e {
	case taskEventUpdate:
		return "update"
	case taskEventExit:
		return "exit"
	case taskEventBeginKill:
		return "beginKill"
	case taskEventCommitKill:
		return "commitKill"
	case taskEventAbortKill:
		return "abortKill"
	case taskEventSetPID:
		return "setpid"
	default:
		return "unknown"
	}
}

func legalTaskTransition(from taskPhase, event taskEvent, to Status) bool {
	switch from {
	case phaseRunning:
		switch event {
		case taskEventUpdate:
			return to == StatusCompleted || to == StatusError || to == StatusRunning
		case taskEventExit:
			return to == StatusCompleted || to == StatusError
		case taskEventBeginKill:
			return to == StatusRunning
		case taskEventSetPID:
			return to == StatusRunning
		}
	case phaseKilling:
		switch event {
		case taskEventUpdate:
			return to == StatusCompleted || to == StatusError || to == StatusRunning
		case taskEventExit:
			return to == StatusCompleted || to == StatusError
		case taskEventCommitKill:
			return to == StatusKilled
		case taskEventAbortKill:
			return to == StatusRunning || to == StatusCompleted || to == StatusError
		}
	case phaseCompleted, phaseError, phaseKilled:
		switch event {
		case taskEventUpdate:
			return to == from.status()
		case taskEventExit:
			return to == StatusCompleted || to == StatusError
		}
	}
	return false
}

type pendingExit struct {
	status   Status
	exitCode int
}

type killClaim struct {
	pid  int
	exit *pendingExit
	done chan struct{}
}

type Task struct {
	ID             string    `json:"id"`
	Type           string    `json:"type"`
	SpecialistName string    `json:"specialistName,omitempty"`
	Description    string    `json:"description,omitempty"`
	ParentID       string    `json:"parentId,omitempty"`
	PID            int       `json:"pid,omitempty"`
	Status         Status    `json:"status"`
	OutputFile     string    `json:"outputFile"`
	StartedAt      time.Time `json:"startedAt"`
	CompletedAt    time.Time `json:"completedAt,omitempty"`
	ExitCode       int       `json:"exitCode,omitempty"`
}

type RegisterInput struct {
	TaskID         string
	Type           string
	SpecialistName string
	Description    string
	ParentID       string
	PID            int
	OutputFile     string
}

type ManagerOptions struct {
	RootDir     string
	Env         map[string]string
	Now         func() time.Time
	KillProcess func(pid int) error
	// MaxTerminalTasks bounds how many finished (completed/error/killed)
	// tasks are retained in memory and on disk; older finished tasks are
	// pruned first. Zero selects defaultMaxTerminalTasks. Running tasks
	// are never pruned, so the total may exceed this while many run.
	MaxTerminalTasks int
	// TerminalRetention bounds how long a finished task (metadata and
	// output file) is kept after it completes, regardless of count.
	// Zero selects defaultTerminalRetention.
	TerminalRetention time.Duration
}

// Retention limits for finished tasks. Finished tasks are only consulted
// after the fact (status/output polling, accounting, listing a parent
// session's children), normally within the conversation that spawned them,
// so keeping the newest few hundred for a month is far beyond legitimate
// lookups while still bounding memory and disk. The count matches the
// daemon session cap (internal/daemon defaultMaxSessions).
const (
	defaultMaxTerminalTasks  = 256
	defaultTerminalRetention = 30 * 24 * time.Hour
	// Age-based pruning scans every task, so it runs at most this often
	// outside of load; count-based pruning is checked whenever the task
	// count exceeds the cap and is O(1) otherwise.
	agePruneInterval = time.Hour
)

type Manager struct {
	mu          sync.Mutex
	tasks       map[string]Task
	killing     map[string]*killClaim
	warnings    []string
	rootDir     string
	now         func() time.Time
	killProcess func(pid int) error

	maxTerminalTasks  int
	terminalRetention time.Duration
	lastAgePrune      time.Time
}

var taskIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

func NewManager(rootDir string) (*Manager, error) {
	return NewManagerWithOptions(ManagerOptions{RootDir: rootDir})
}

func NewManagerWithOptions(options ManagerOptions) (*Manager, error) {
	rootDir := strings.TrimSpace(options.RootDir)
	if rootDir == "" {
		rootDir = DefaultRoot(options.Env)
	}
	rootDir = filepath.Clean(rootDir)
	if err := os.MkdirAll(rootDir, 0o700); err != nil {
		return nil, fmt.Errorf("create background task directory: %w", err)
	}

	now := options.Now
	if now == nil {
		now = time.Now
	}
	killProcess := options.KillProcess
	if killProcess == nil {
		killProcess = terminateProcess
	}
	maxTerminalTasks := options.MaxTerminalTasks
	if maxTerminalTasks <= 0 {
		maxTerminalTasks = defaultMaxTerminalTasks
	}
	terminalRetention := options.TerminalRetention
	if terminalRetention <= 0 {
		terminalRetention = defaultTerminalRetention
	}
	manager := &Manager{
		tasks:             map[string]Task{},
		killing:           map[string]*killClaim{},
		rootDir:           rootDir,
		now:               now,
		killProcess:       killProcess,
		maxTerminalTasks:  maxTerminalTasks,
		terminalRetention: terminalRetention,
	}
	if err := manager.loadTasks(); err != nil {
		return nil, err
	}
	// Bound what a long-lived root directory accumulated across restarts:
	// without this, every task ever finished is reloaded and retained.
	manager.mu.Lock()
	manager.maybePruneLocked("", true)
	manager.mu.Unlock()
	return manager, nil
}

func DefaultRoot(env map[string]string) string {
	dataHome, _ := userdirs.DataHome(userdirs.MapEnvironment(env), userdirs.DataModeXDGUnvalidated)
	return filepath.Join(dataHome, "sakura", "background")
}

func (manager *Manager) RootDir() string {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	return manager.rootDir
}

func (manager *Manager) LoadWarnings() []string {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	return append([]string(nil), manager.warnings...)
}

func (manager *Manager) Register(input RegisterInput) (string, error) {
	taskID := strings.TrimSpace(input.TaskID)
	if !validTaskID(taskID) {
		return "", fmt.Errorf("invalid background task id %q", input.TaskID)
	}
	taskType := strings.TrimSpace(input.Type)
	if taskType == "" {
		return "", fmt.Errorf("background task %s requires a type", taskID)
	}
	if input.PID < 0 {
		return "", fmt.Errorf("invalid background task pid %d", input.PID)
	}
	outputFile, err := manager.outputFile(taskID, input.OutputFile)
	if err != nil {
		return "", err
	}

	manager.mu.Lock()
	defer manager.mu.Unlock()
	if _, exists := manager.tasks[taskID]; exists {
		return "", fmt.Errorf("background task already registered: %s", taskID)
	}
	if err := os.MkdirAll(filepath.Dir(outputFile), 0o700); err != nil {
		return "", fmt.Errorf("create background task output directory: %w", err)
	}
	file, err := os.OpenFile(outputFile, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("background task output already exists: %s", outputFile)
		}
		return "", fmt.Errorf("create background task output file: %w", err)
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("close background task output file: %w", err)
	}

	task := Task{
		ID:             taskID,
		Type:           taskType,
		SpecialistName: strings.TrimSpace(input.SpecialistName),
		Description:    strings.TrimSpace(input.Description),
		ParentID:       strings.TrimSpace(input.ParentID),
		PID:            input.PID,
		Status:         StatusRunning,
		OutputFile:     outputFile,
		StartedAt:      manager.now(),
	}
	manager.tasks[taskID] = task
	if err := manager.persistTaskLocked(task); err != nil {
		delete(manager.tasks, taskID)
		_ = os.Remove(outputFile)
		return "", err
	}
	manager.maybePruneLocked(taskID, false)
	return outputFile, nil
}

func (manager *Manager) SetPID(taskID string, pid int) error {
	taskID = strings.TrimSpace(taskID)
	if pid <= 0 {
		return fmt.Errorf("invalid background task pid %d", pid)
	}

	manager.mu.Lock()
	defer manager.mu.Unlock()
	task, ok := manager.tasks[taskID]
	if !ok {
		return fmt.Errorf("background task not found: %s", taskID)
	}
	if manager.phaseLocked(task) != phaseRunning {
		return nil
	}
	_, err := manager.transitionLocked(taskID, taskEventSetPID, StatusRunning, 0, pid)
	return err
}

func (manager *Manager) phaseLocked(task Task) taskPhase {
	switch task.Status {
	case StatusRunning:
		if manager.killing[task.ID] != nil {
			return phaseKilling
		}
		return phaseRunning
	case StatusCompleted:
		return phaseCompleted
	case StatusError:
		return phaseError
	case StatusKilled:
		return phaseKilled
	default:
		return phaseError
	}
}

func (manager *Manager) transitionLocked(taskID string, event taskEvent, to Status, exitCode int, pid int) (bool, error) {
	task, ok := manager.tasks[taskID]
	if !ok {
		return false, fmt.Errorf("background task not found: %s", taskID)
	}
	from := manager.phaseLocked(task)
	if !legalTaskTransition(from, event, to) {
		if event == taskEventExit && validStatus(to) {
			return false, nil
		}
		if from != phaseRunning && from != phaseKilling {
			return false, fmt.Errorf("background task %s is %s", taskID, task.Status)
		}
		return false, fmt.Errorf("background task %s cannot transition from %s to %s", taskID, from, to)
	}
	switch {
	case from == phaseRunning && (event == taskEventUpdate || event == taskEventExit) &&
		(to == StatusCompleted || to == StatusError):
		task.Status = to
		task.ExitCode = exitCode
		if task.CompletedAt.IsZero() {
			task.CompletedAt = manager.now()
		}
	case from == phaseRunning && event == taskEventUpdate && to == StatusRunning:
		if task.ExitCode == 0 && task.CompletedAt.IsZero() {
			return false, nil
		}
		task.ExitCode = 0
		task.CompletedAt = time.Time{}
	case from == phaseRunning && event == taskEventBeginKill && to == StatusRunning:
		if pid <= 0 || task.PID != pid {
			return false, fmt.Errorf("background task %s has no pid", taskID)
		}
		if manager.killing == nil {
			manager.killing = map[string]*killClaim{}
		}
		manager.killing[taskID] = &killClaim{pid: pid, done: make(chan struct{})}
		return true, nil
	case from == phaseKilling && (event == taskEventExit || event == taskEventUpdate):
		if to == StatusRunning {
			return false, nil
		}
		claim := manager.killing[taskID]
		if claim != nil && claim.exit == nil {
			claim.exit = &pendingExit{status: to, exitCode: exitCode}
		}
		return false, nil
	case from == phaseKilling && event == taskEventCommitKill && to == StatusKilled:
		claim := manager.killing[taskID]
		delete(manager.killing, taskID)
		if claim != nil {
			defer close(claim.done)
		}
		task.Status = StatusKilled
		task.ExitCode = -1
		if task.CompletedAt.IsZero() {
			task.CompletedAt = manager.now()
		}
	case from == phaseKilling && event == taskEventAbortKill:
		claim := manager.killing[taskID]
		delete(manager.killing, taskID)
		if claim != nil {
			defer close(claim.done)
		}
		if claim != nil && claim.exit != nil {
			task.Status = claim.exit.status
			task.ExitCode = claim.exit.exitCode
			if task.CompletedAt.IsZero() {
				task.CompletedAt = manager.now()
			}
			break
		}
		task.Status = StatusRunning
		task.ExitCode = 0
		task.CompletedAt = time.Time{}
		manager.tasks[taskID] = task
		return true, nil
	case from == phaseRunning && event == taskEventSetPID && to == StatusRunning:
		if task.PID == pid {
			return false, nil
		}
		task.PID = pid
	case event == taskEventUpdate && from != phaseRunning && to == from.status():
		return false, nil
	case event == taskEventExit:
		return false, nil
	default:
		return false, fmt.Errorf("background task %s cannot transition from %s to %s", taskID, from, to)
	}
	if err := manager.persistTaskLocked(task); err != nil {
		return false, err
	}
	manager.tasks[taskID] = task
	if task.Status != StatusRunning {
		// The just-finished task is excluded so a completion callback
		// polling Get/output right after this transition always finds it,
		// even if timestamps tie with older tasks.
		manager.maybePruneLocked(taskID, false)
	}
	return true, nil
}

// maybePruneLocked evicts finished tasks beyond the retention limits,
// oldest first, removing their metadata and output files. Running tasks,
// tasks with a kill in flight, and excludeID are never evicted; a pruned
// task behaves exactly like an unknown one (Get reports not found).
// Callers must hold manager.mu. File removal happens under the lock, as
// with Register/persist; the victim count per call is normally one.
func (manager *Manager) maybePruneLocked(excludeID string, forceAge bool) {
	now := manager.now()
	ageDue := forceAge || manager.lastAgePrune.IsZero() ||
		!now.Before(manager.lastAgePrune.Add(agePruneInterval))
	if len(manager.tasks) <= manager.maxTerminalTasks && !ageDue {
		return
	}
	if ageDue {
		manager.lastAgePrune = now
	}
	terminal := make([]Task, 0, len(manager.tasks))
	for _, task := range manager.tasks {
		if task.Status == StatusRunning || task.ID == excludeID {
			continue
		}
		if manager.killing[task.ID] != nil {
			continue
		}
		terminal = append(terminal, task)
	}
	// The excluded task still occupies a retention slot.
	retained := len(terminal)
	if excluded, ok := manager.tasks[excludeID]; ok && excluded.Status != StatusRunning {
		retained++
	}
	victims := retained - manager.maxTerminalTasks
	if victims < 0 {
		victims = 0
	}
	if victims == 0 && !ageDue {
		return
	}
	older := func(left int, right int) bool {
		leftAt, rightAt := taskFinishedAt(terminal[left]), taskFinishedAt(terminal[right])
		if leftAt.Equal(rightAt) {
			return terminal[left].ID < terminal[right].ID
		}
		return leftAt.Before(rightAt)
	}
	if ageDue {
		// Full sort: the aged prefix can be large. Runs at most hourly
		// outside load.
		sort.Slice(terminal, older)
		cutoff := now.Add(-manager.terminalRetention)
		for victims < len(terminal) && taskFinishedAt(terminal[victims]).Before(cutoff) {
			victims++
		}
	} else {
		// Steady state evicts one task per completion; select the
		// oldest victims with a linear scan instead of sorting all
		// retained tasks on every completion.
		for i := 0; i < victims && i < len(terminal); i++ {
			oldest := i
			for j := i + 1; j < len(terminal); j++ {
				if older(j, oldest) {
					oldest = j
				}
			}
			terminal[i], terminal[oldest] = terminal[oldest], terminal[i]
		}
	}
	if victims == 0 {
		return
	}
	if victims > len(terminal) {
		victims = len(terminal)
	}
	evicted := terminal[:victims]
	// Never delete an output file a retained task still points at
	// (possible only with hand-edited or legacy metadata).
	retainedOutputs := map[string]bool{}
	evictedIDs := make(map[string]bool, len(evicted))
	for _, task := range evicted {
		evictedIDs[task.ID] = true
	}
	for _, task := range manager.tasks {
		if !evictedIDs[task.ID] && task.OutputFile != "" {
			retainedOutputs[task.OutputFile] = true
		}
	}
	for _, task := range evicted {
		delete(manager.tasks, task.ID)
		if err := os.Remove(manager.metadataFile(task.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
			manager.warnf("failed to prune background task metadata %s: %s", task.ID, err)
		}
		if task.OutputFile != "" && !retainedOutputs[task.OutputFile] {
			if err := os.Remove(task.OutputFile); err != nil && !errors.Is(err, os.ErrNotExist) {
				manager.warnf("failed to prune background task output %s: %s", task.OutputFile, err)
			}
		}
	}
}

func taskFinishedAt(task Task) time.Time {
	if !task.CompletedAt.IsZero() {
		return task.CompletedAt
	}
	return task.StartedAt
}

func (manager *Manager) UpdateStatus(taskID string, status Status, exitCode int) error {
	taskID = strings.TrimSpace(taskID)
	if !validStatus(status) {
		return fmt.Errorf("invalid background task status %q", status)
	}

	manager.mu.Lock()
	defer manager.mu.Unlock()
	_, err := manager.transitionLocked(taskID, taskEventUpdate, status, exitCode, 0)
	return err
}

func (manager *Manager) MarkExited(taskID string, status Status, exitCode int) error {
	taskID = strings.TrimSpace(taskID)
	if status != StatusCompleted && status != StatusError {
		return fmt.Errorf("invalid background task exit status %q", status)
	}

	manager.mu.Lock()
	defer manager.mu.Unlock()
	_, err := manager.transitionLocked(taskID, taskEventExit, status, exitCode, 0)
	return err
}

func (manager *Manager) Get(taskID string) (Task, bool) {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	task, ok := manager.tasks[strings.TrimSpace(taskID)]
	return task, ok
}

func (manager *Manager) Kill(taskID string) error {
	taskID = strings.TrimSpace(taskID)

	pid, err := manager.beginKill(taskID)
	if err != nil {
		return err
	}
	if err := manager.killProcess(pid); err != nil {
		killErr := fmt.Errorf("kill background task %s: %w", taskID, err)
		settled, abortErr := manager.abortKill(taskID)
		if abortErr != nil {
			return errors.Join(killErr, fmt.Errorf("settle failed kill for %s: %w", taskID, abortErr))
		}
		if settled != StatusRunning {
			return fmt.Errorf("background task %s is %s", taskID, settled)
		}
		return killErr
	}
	_, err = manager.commitKill(taskID)
	return err
}

func (manager *Manager) WaitKill(taskID string) {
	taskID = strings.TrimSpace(taskID)
	manager.mu.Lock()
	claim := manager.killing[taskID]
	manager.mu.Unlock()
	if claim != nil {
		<-claim.done
	}
}

func (manager *Manager) KillRunning() error {
	var errs []error
	for _, task := range manager.List() {
		if task.Status != StatusRunning {
			continue
		}
		if err := manager.Kill(task.ID); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (manager *Manager) beginKill(taskID string) (int, error) {
	for {
		manager.mu.Lock()
		task, ok := manager.tasks[taskID]
		if !ok {
			manager.mu.Unlock()
			return 0, fmt.Errorf("background task not found: %s", taskID)
		}
		if claim := manager.killing[taskID]; claim != nil {
			done := claim.done
			manager.mu.Unlock()
			<-done
			continue
		}
		if task.Status != StatusRunning {
			manager.mu.Unlock()
			return 0, fmt.Errorf("background task %s is %s", taskID, task.Status)
		}
		if task.PID <= 0 {
			manager.mu.Unlock()
			return 0, fmt.Errorf("background task %s has no pid", taskID)
		}
		pid := task.PID
		_, err := manager.transitionLocked(taskID, taskEventBeginKill, StatusRunning, 0, pid)
		manager.mu.Unlock()
		if err != nil {
			return 0, err
		}
		return pid, nil
	}
}

func (manager *Manager) commitKill(taskID string) (bool, error) {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	return manager.transitionLocked(taskID, taskEventCommitKill, StatusKilled, -1, 0)
}

func (manager *Manager) abortKill(taskID string) (Status, error) {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	task, ok := manager.tasks[taskID]
	if !ok {
		return "", nil
	}
	if manager.phaseLocked(task) != phaseKilling {
		return task.Status, nil
	}
	target := StatusRunning
	exitCode := 0
	if claim := manager.killing[taskID]; claim != nil && claim.exit != nil {
		target = claim.exit.status
		exitCode = claim.exit.exitCode
	}
	_, err := manager.transitionLocked(taskID, taskEventAbortKill, target, exitCode, 0)
	if err != nil {
		return "", err
	}
	return manager.tasks[taskID].Status, nil
}

func (manager *Manager) loadTasks() error {
	entries, err := os.ReadDir(manager.rootDir)
	if err != nil {
		return fmt.Errorf("read background task directory: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			manager.warnf("skipped symlink background task metadata: %s", filepath.Join(manager.rootDir, entry.Name()))
			continue
		}
		taskID := strings.TrimSuffix(entry.Name(), ".json")
		if !validTaskID(taskID) {
			manager.warnf("skipped invalid background task metadata file %q", entry.Name())
			continue
		}
		path := manager.metadataFile(taskID)
		data, err := os.ReadFile(path)
		if err != nil {
			manager.warnf("skipped unreadable background task metadata %s: %s", path, err)
			continue
		}
		var task Task
		if err := json.Unmarshal(data, &task); err != nil {
			manager.warnf("skipped invalid background task metadata %s: %s", path, err)
			continue
		}
		task, changed, err := manager.normalizeLoadedTask(taskID, task)
		if err != nil {
			manager.warnf("skipped invalid background task metadata %s: %s", path, err)
			continue
		}
		if changed {
			if err := manager.persistTaskLocked(task); err != nil {
				manager.warnf("failed to repair background task metadata %s: %s", path, err)
			}
		}
		manager.tasks[task.ID] = task
	}
	return nil
}

func (manager *Manager) normalizeLoadedTask(fileTaskID string, task Task) (Task, bool, error) {
	changed := false
	task.ID = strings.TrimSpace(task.ID)
	if task.ID == "" {
		task.ID = fileTaskID
		changed = true
	}
	if task.ID != fileTaskID {
		return Task{}, false, fmt.Errorf("metadata id %q does not match file id %q", task.ID, fileTaskID)
	}
	if !validTaskID(task.ID) {
		return Task{}, false, fmt.Errorf("invalid task id %q", task.ID)
	}
	if trimmed := strings.TrimSpace(task.Type); trimmed != task.Type {
		task.Type = trimmed
		changed = true
	}
	if task.Type == "" {
		return Task{}, false, fmt.Errorf("background task %s requires a type", task.ID)
	}
	if !validStatus(task.Status) {
		return Task{}, false, fmt.Errorf("invalid background task status %q", task.Status)
	}
	if task.PID < 0 {
		return Task{}, false, fmt.Errorf("invalid background task pid %d", task.PID)
	}
	outputFile, err := manager.outputFile(task.ID, task.OutputFile)
	if err != nil {
		var migrated bool
		outputFile, migrated = manager.migrateLegacyOutputFile(task.ID, task.OutputFile)
		if !migrated {
			return Task{}, false, err
		}
		changed = true
	}
	if outputFile != task.OutputFile {
		changed = true
	}
	task.OutputFile = outputFile
	if task.Status == StatusRunning {
		task.Status = StatusError
		task.PID = 0
		task.ExitCode = -1
		if task.CompletedAt.IsZero() {
			task.CompletedAt = manager.now()
		}
		changed = true
		manager.warnf("marked reloaded running background task %s as error; original process ownership was lost", task.ID)
	}
	return task, changed, nil
}

func (manager *Manager) persistTaskLocked(task Task) error {
	data, err := json.MarshalIndent(task, "", "  ")
	if err != nil {
		return fmt.Errorf("encode background task metadata: %w", err)
	}
	path := manager.metadataFile(task.ID)
	if err := fsutil.WriteFileAtomically(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("replace background task metadata: %w", err)
	}
	return nil
}

func (manager *Manager) metadataFile(taskID string) string {
	return filepath.Join(manager.rootDir, taskID+".json")
}

func (manager *Manager) warnf(format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	manager.warnings = append(manager.warnings, message)
	log.Printf("sakura background: %s", message)
}

func (manager *Manager) OutputPath(taskID string) string {
	task, ok := manager.Get(taskID)
	if !ok {
		return ""
	}
	return task.OutputFile
}

func (manager *Manager) ListByParent(parentID string) []Task {
	parentID = strings.TrimSpace(parentID)
	manager.mu.Lock()
	defer manager.mu.Unlock()
	tasks := []Task{}
	for _, task := range manager.tasks {
		if task.ParentID == parentID {
			tasks = append(tasks, task)
		}
	}
	sortTasks(tasks)
	return tasks
}

func (manager *Manager) List() []Task {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	tasks := make([]Task, 0, len(manager.tasks))
	for _, task := range manager.tasks {
		tasks = append(tasks, task)
	}
	sortTasks(tasks)
	return tasks
}

func (manager *Manager) outputFile(taskID string, requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return filepath.Join(manager.rootDir, taskID+".ndjson"), nil
	}
	path := requested
	if !filepath.IsAbs(path) {
		path = filepath.Join(manager.rootDir, path)
	}
	path = filepath.Clean(path)
	rel, err := filepath.Rel(manager.rootDir, path)
	if err != nil {
		return "", fmt.Errorf("resolve background task output file: %w", err)
	}
	if rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." || filepath.IsAbs(rel) {
		return "", fmt.Errorf("background task output file must be inside %s", manager.rootDir)
	}
	return path, nil
}

func (manager *Manager) migrateLegacyOutputFile(taskID string, requested string) (string, bool) {
	requested = strings.TrimSpace(requested)
	if !filepath.IsAbs(requested) {
		return "", false
	}
	requested = filepath.Clean(requested)
	expectedName := taskID + ".ndjson"
	if filepath.Base(requested) != expectedName {
		return "", false
	}
	legacyRoot := filepath.Dir(requested)
	if filepath.Base(legacyRoot) != "background" || filepath.Base(filepath.Dir(legacyRoot)) != "sakura" {
		return "", false
	}
	canonical := filepath.Join(manager.rootDir, expectedName)
	info, err := os.Lstat(canonical)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	return canonical, true
}

func validTaskID(taskID string) bool {
	return taskIDPattern.MatchString(strings.TrimSpace(taskID))
}

func validStatus(status Status) bool {
	switch status {
	case StatusRunning, StatusCompleted, StatusError, StatusKilled:
		return true
	default:
		return false
	}
}

func sortTasks(tasks []Task) {
	sort.SliceStable(tasks, func(left int, right int) bool {
		if tasks[left].StartedAt.Equal(tasks[right].StartedAt) {
			return tasks[left].ID < tasks[right].ID
		}
		return tasks[left].StartedAt.After(tasks[right].StartedAt)
	})
}
