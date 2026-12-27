package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"sakura/internal/i18n"
	"sakura/internal/updatecheck"
)

// Update notice: on startup the TUI quietly compares the commit this
// binary was built from against the sakura branch tip on GitHub (via
// `git ls-remote`, cached for a day, SAKURA_NO_UPDATE_CHECK opts out).
// When the branch moved, a one-line banner sits in the footer until
// the user updates. /update shows the state and, inside a clean clone
// on the sakura branch, fast-forwards it. See docs/UPDATES.md.

type updateCheckMsg struct {
	result updatecheck.Result
	ok     bool
}

type updateCommandMsg struct {
	result  updatecheck.Result
	ok      bool
	clone   updatecheck.Clone
	isClone bool
	pulled  bool
	pullErr error
}

// updateChecker builds the default checker for this model. Tests
// inject Options.UpdateCheck / Options.UpdateGitRunner instead.
func (m model) updateChecker() updatecheck.Checker {
	cachePath, _ := updatecheck.DefaultCachePath()
	return updatecheck.Checker{
		Current:   m.appCommit,
		CachePath: cachePath,
		Now:       m.now,
	}
}

func (m model) runUpdateCheck(ctx context.Context, force bool) (updatecheck.Result, bool) {
	if m.updateCheck != nil {
		return m.updateCheck(ctx, force)
	}
	return m.updateChecker().Check(ctx, force)
}

func (m model) updateGitRunner() updatecheck.Runner {
	if m.updateRunner != nil {
		return m.updateRunner
	}
	return updatecheck.RunGit
}

// updateCheckCmd is the startup check. It only runs when the binary
// knows its build commit; dev/dirty builds stay silent.
func (m model) updateCheckCmd() tea.Cmd {
	if updatecheck.NormalizeCommit(m.appCommit) == "" {
		return nil
	}
	ctx := m.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return func() tea.Msg {
		result, ok := m.runUpdateCheck(ctx, false)
		return updateCheckMsg{result: result, ok: ok}
	}
}

func (m model) handleUpdateCheckMsg(msg updateCheckMsg) model {
	if msg.ok && msg.result.Available {
		result := msg.result
		m.updateNotice = &result
	} else if msg.ok {
		m.updateNotice = nil
	}
	return m
}

// updateBannerLine is the persistent footer notice, empty when the
// binary is current (or the check never produced a result).
func (m model) updateBannerLine(width int) string {
	if m.updateNotice == nil || !m.updateNotice.Available {
		return ""
	}
	text := i18n.T("tui.update.banner",
		updatecheck.Short(m.updateNotice.Current),
		updatecheck.Short(m.updateNotice.Remote))
	return fitStyledLine("  "+sakuraTheme.accent.Render(text), width)
}

func (m model) dispatchUpdateCommand(_ parsedCommand) (tea.Model, tea.Cmd) {
	if m.updateInFlight {
		return m.appendSystemNotice(i18n.T("tui.update.checking")), nil
	}
	m.updateInFlight = true
	m = m.appendSystemNotice(i18n.T("tui.update.checking"))
	ctx := m.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	cwd := m.cwd
	return m, func() tea.Msg {
		result, ok := m.runUpdateCheck(ctx, true)
		inspectCtx, cancelInspect := context.WithTimeout(ctx, 10*time.Second)
		clone, isClone := updatecheck.InspectClone(inspectCtx, m.updateGitRunner(), cwd)
		cancelInspect()
		msg := updateCommandMsg{result: result, ok: ok, clone: clone, isClone: isClone}
		// Pull when the clone itself is behind the remote tip. That
		// covers dev/dirty-tree binaries (no embedded commit) running
		// from a clean clone, not just release builds.
		behind := ok && result.Remote != "" && isClone && clone.Head != "" &&
			clone.Head != result.Remote
		if (result.Available || behind) && isClone && !clone.Dirty && clone.Branch == updatecheck.Branch {
			pullCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			msg.pullErr = updatecheck.PullFastForward(pullCtx, m.updateGitRunner(), clone.Root)
			msg.pulled = msg.pullErr == nil
		}
		return msg
	}
}

func (m model) handleUpdateCommandMsg(msg updateCommandMsg) model {
	m.updateInFlight = false
	if msg.ok && msg.result.Available {
		result := msg.result
		m.updateNotice = &result
	} else if msg.ok {
		m.updateNotice = nil
	}
	return m.appendSystemNotice(m.formatUpdateReport(msg))
}

// formatUpdateReport renders the /update outcome. Pure given the
// model version/commit, so every scenario is unit-testable.
func (m model) formatUpdateReport(msg updateCommandMsg) string {
	version := strings.TrimSpace(m.appVersion)
	if version == "" {
		version = "dev"
	}
	current := updatecheck.Short(m.appCommit)
	if current == "" {
		current = "dev"
	}
	lines := []string{i18n.T("tui.update.current", version, current)}
	if msg.ok && msg.result.Remote != "" {
		lines = append(lines, i18n.T("tui.update.remote", updatecheck.Short(msg.result.Remote)))
	}

	switch {
	case !msg.ok:
		lines = append(lines, i18n.T("tui.update.checkFailed"))
		return strings.Join(lines, "\n")
	case msg.pulled || msg.pullErr != nil:
		// Reported below; the binary commit may be unknown (dev
		// build in a clean clone) and that no longer matters.
	case updatecheck.NormalizeCommit(m.appCommit) == "":
		lines = append(lines, i18n.T("tui.update.unknownCommit"))
	case !msg.result.Available:
		lines = append(lines, i18n.T("tui.update.upToDate"))
		return strings.Join(lines, "\n")
	default:
		lines = append(lines, i18n.T("tui.update.available",
			updatecheck.Short(msg.result.Current), updatecheck.Short(msg.result.Remote)))
	}

	switch {
	case msg.pulled:
		lines = append(lines, i18n.T("tui.update.pulled", updatecheck.Short(msg.result.Remote)))
	case msg.pullErr != nil:
		lines = append(lines, i18n.T("tui.update.pullFailed", msg.pullErr.Error()))
	case msg.isClone && msg.clone.Dirty:
		lines = append(lines, i18n.T("tui.update.dirty"))
	case msg.isClone && msg.clone.Branch != updatecheck.Branch:
		branch := msg.clone.Branch
		if branch == "" {
			branch = "detached HEAD"
		}
		lines = append(lines, i18n.T("tui.update.wrongBranch", branch))
	case msg.isClone:
		lines = append(lines, i18n.T("tui.update.cloneClean", msg.clone.Root))
	default:
		lines = append(lines, i18n.T("tui.update.notClone"))
	}
	return strings.Join(lines, "\n")
}
