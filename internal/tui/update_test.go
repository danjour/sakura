package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"sakura/internal/updatecheck"
)

const (
	updateCommitA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	updateCommitB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func TestUpdateCommandParsingAndHelp(t *testing.T) {
	parsed := parseCommand("/update")
	if parsed.kind != commandUpdate || parsed.name != "/update" {
		t.Fatalf("parse = %+v", parsed)
	}
	if help := formatGroupedCommandHelp(); !strings.Contains(help, "/update") {
		t.Fatalf("help missing /update:\n%s", help)
	}
}

func TestUpdateBannerShowsAndHides(t *testing.T) {
	m := newModel(context.Background(), Options{Version: "0.0.33", Commit: updateCommitA})
	m.width, m.height = 100, 40
	if banner := m.updateBannerLine(100); banner != "" {
		t.Fatalf("banner before check = %q", banner)
	}
	m = m.handleUpdateCheckMsg(updateCheckMsg{
		ok:     true,
		result: updatecheck.Result{Current: updateCommitA, Remote: updateCommitB, Available: true},
	})
	banner := m.updateBannerLine(100)
	if !strings.Contains(banner, "aaaaaaa") || !strings.Contains(banner, "bbbbbbb") ||
		!strings.Contains(banner, "/update") {
		t.Fatalf("banner = %q", banner)
	}
	if footer := m.footerView(100); !strings.Contains(footer, "/update") {
		t.Fatalf("footer missing banner:\n%s", footer)
	}
	// Narrow terminals truncate instead of overflowing.
	if narrow := m.updateBannerLine(20); lipgloss.Width(narrow) > 20 {
		t.Fatalf("narrow banner too wide: %q", narrow)
	}
	// Up to date clears the banner; a failed check leaves it alone.
	m = m.handleUpdateCheckMsg(updateCheckMsg{ok: false})
	if m.updateBannerLine(100) == "" {
		t.Fatal("failed check cleared the banner")
	}
	m = m.handleUpdateCheckMsg(updateCheckMsg{
		ok:     true,
		result: updatecheck.Result{Current: updateCommitB, Remote: updateCommitB},
	})
	if banner := m.updateBannerLine(100); banner != "" {
		t.Fatalf("banner after catching up = %q", banner)
	}
}

func TestUpdateCheckCmdSilentForDevBuild(t *testing.T) {
	if cmd := (model{}).updateCheckCmd(); cmd != nil {
		t.Fatal("dev build must not run the startup check")
	}
	m := model{appCommit: updateCommitA}
	m.updateCheck = func(_ context.Context, force bool) (updatecheck.Result, bool) {
		if force {
			t.Error("startup check must not force")
		}
		return updatecheck.Result{Current: updateCommitA, Remote: updateCommitB, Available: true}, true
	}
	msg := m.updateCheckCmd()()
	check, ok := msg.(updateCheckMsg)
	if !ok || !check.ok || !check.result.Available {
		t.Fatalf("startup msg = %#v", msg)
	}
}

func TestFormatUpdateReportScenarios(t *testing.T) {
	m := model{appVersion: "0.0.33", appCommit: updateCommitA}
	behind := updatecheck.Result{Current: updateCommitA, Remote: updateCommitB, Available: true}
	cases := []struct {
		name string
		msg  updateCommandMsg
		want string
	}{
		{"up to date", updateCommandMsg{ok: true, result: updatecheck.Result{Current: updateCommitA, Remote: updateCommitA}}, "mais recente"},
		{"check failed", updateCommandMsg{ok: false}, "não consegui verificar"},
		{"pulled", updateCommandMsg{ok: true, result: behind, isClone: true, pulled: true}, "pull feito"},
		{"pull failed", updateCommandMsg{ok: true, result: behind, isClone: true, pullErr: errors.New("boom")}, "boom"},
		{"dirty", updateCommandMsg{ok: true, result: behind, isClone: true, clone: updatecheck.Clone{Dirty: true, Branch: "sakura"}}, "não commitadas"},
		{"wrong branch", updateCommandMsg{ok: true, result: behind, isClone: true, clone: updatecheck.Clone{Branch: "feat/x"}}, "feat/x"},
		{"not clone", updateCommandMsg{ok: true, result: behind}, "git clone"},
	}
	for _, tc := range cases {
		if report := m.formatUpdateReport(tc.msg); !strings.Contains(report, tc.want) {
			t.Fatalf("%s: report missing %q:\n%s", tc.name, tc.want, report)
		}
	}
	dev := model{appVersion: "dev"}
	report := dev.formatUpdateReport(updateCommandMsg{
		ok:     true,
		result: updatecheck.Result{Remote: updateCommitB},
	})
	if !strings.Contains(report, "sem commit embutido") && !strings.Contains(report, "não tem commit embutido") {
		t.Fatalf("dev report:\n%s", report)
	}
}

func TestDispatchUpdatePullsOnlyCleanSakuraClone(t *testing.T) {
	run := func(t *testing.T, dirty bool) (updateCommandMsg, []string) {
		t.Helper()
		var gitCalls []string
		m := model{appVersion: "0.0.33", appCommit: updateCommitA, cwd: "/repo"}
		m.updateCheck = func(context.Context, bool) (updatecheck.Result, bool) {
			return updatecheck.Result{Current: updateCommitA, Remote: updateCommitB, Available: true}, true
		}
		m.updateRunner = func(_ context.Context, _ string, args ...string) ([]byte, error) {
			gitCalls = append(gitCalls, strings.Join(args, " "))
			switch strings.Join(args, " ") {
			case "rev-parse --show-toplevel":
				return []byte("/repo\n"), nil
			case "remote get-url origin":
				return []byte("https://github.com/danjour/sakura.git\n"), nil
			case "branch --show-current":
				return []byte("sakura\n"), nil
			case "rev-parse HEAD":
				return []byte(updateCommitA + "\n"), nil
			case "status --porcelain":
				if dirty {
					return []byte(" M file.go\n"), nil
				}
				return nil, nil
			case "pull --ff-only origin sakura":
				return []byte("Fast-forward\n"), nil
			default:
				return nil, errors.New("unexpected git call")
			}
		}
		_, cmd := m.dispatchUpdateCommand(parsedCommand{kind: commandUpdate})
		if cmd == nil {
			t.Fatal("dispatch returned no command")
		}
		msg, ok := cmd().(updateCommandMsg)
		if !ok {
			t.Fatalf("cmd msg = %#v", cmd())
		}
		return msg, gitCalls
	}

	msg, calls := run(t, false)
	if !msg.pulled || msg.pullErr != nil {
		t.Fatalf("clean clone msg = %+v calls=%v", msg, calls)
	}
	msg, calls = run(t, true)
	if msg.pulled {
		t.Fatalf("dirty clone was pulled: %+v", msg)
	}
	for _, call := range calls {
		if strings.HasPrefix(call, "pull") {
			t.Fatalf("dirty clone ran pull: %v", calls)
		}
	}
}
