package cli

import (
	"fmt"
	"io"
	"strings"

	"sakura/internal/hooks"
	"sakura/internal/i18n"
	"sakura/internal/mcp"
	"sakura/internal/plugins"
	"sakura/internal/redaction"
	"sakura/internal/sakuracommands"
)

type backendStatusOptions struct {
	json bool
}

func runBackends(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	if len(args) > 0 {
		switch args[0] {
		case "doctor":
			return runBackendsDoctor(args[1:], stdout, stderr, deps)
		}
	}

	options, help, err := parseBackendsArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeBackendsHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}

	snapshot, err := backendLifecycleSnapshot(deps)
	if err != nil {
		return writeAppError(stderr, redaction.ErrorMessage(err, redaction.Options{}), exitCrash)
	}
	if options.json {
		if err := writePrettyJSON(stdout, snapshot); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, redaction.RedactString(formatBackendLifecycleSnapshot(snapshot), redaction.Options{})); err != nil {
		return exitCrash
	}
	return exitSuccess
}

type backendDoctorOptions struct {
	json bool
}

func runBackendsDoctor(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseBackendsDoctorArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeBackendsDoctorHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}

	report, err := backendDoctorReport(deps)
	if err != nil {
		return writeAppError(stderr, redaction.ErrorMessage(err, redaction.Options{}), exitCrash)
	}
	if options.json {
		if err := writePrettyJSON(stdout, report); err != nil {
			return exitCrash
		}
		if !report.OK {
			return exitProvider
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, redaction.RedactString(formatBackendDoctorReport(report), redaction.Options{})); err != nil {
		return exitCrash
	}
	if !report.OK {
		return exitProvider
	}
	return exitSuccess
}

func parseBackendsArgs(args []string) (backendStatusOptions, bool, error) {
	options := backendStatusOptions{}
	for _, arg := range args {
		switch arg {
		case "-h", "--help", "help":
			return options, true, nil
		case "--json":
			options.json = true
		default:
			return options, false, execUsageError{helpText(i18n.CLIErrorBackendsFlag, arg)}
		}
	}
	return options, false, nil
}

func parseBackendsDoctorArgs(args []string) (backendDoctorOptions, bool, error) {
	options := backendDoctorOptions{}
	for _, arg := range args {
		switch arg {
		case "-h", "--help", "help":
			return options, true, nil
		case "--json":
			options.json = true
		default:
			return options, false, execUsageError{helpText(i18n.CLIErrorBackendsDoctorFlag, arg)}
		}
	}
	return options, false, nil
}

func backendLifecycleSnapshot(deps appDeps) (sakuracommands.BackendLifecycleSnapshot, error) {
	cwd, err := deps.getwd()
	if err != nil {
		return sakuracommands.BackendLifecycleSnapshot{}, fmt.Errorf(helpText(i18n.CLIErrorResolveWorkspaceErr), err)
	}

	cfg, err := deps.resolveMCPConfig(cwd, false)
	if err != nil {
		return sakuracommands.BackendLifecycleSnapshot{}, err
	}
	servers, err := mcp.NormalizeConfig(cfg)
	if err != nil {
		return sakuracommands.BackendLifecycleSnapshot{}, err
	}

	hookResult, err := deps.loadHooks(hooks.LoadOptions{Cwd: cwd})
	if err != nil {
		return sakuracommands.BackendLifecycleSnapshot{}, err
	}
	pluginResult, err := deps.loadPlugins(plugins.LoadOptions{Cwd: cwd})
	if err != nil {
		return sakuracommands.BackendLifecycleSnapshot{}, err
	}

	return sakuracommands.NewBackendLifecycleSnapshot(servers, hookResult.Config.Hooks, pluginResult.Plugins), nil
}

func backendDoctorReport(deps appDeps) (sakuracommands.BackendDoctorReport, error) {
	cwd, err := deps.getwd()
	if err != nil {
		return sakuracommands.BackendDoctorReport{}, fmt.Errorf(helpText(i18n.CLIErrorResolveWorkspaceErr), err)
	}

	cfg, err := deps.resolveMCPConfig(cwd, false)
	if err != nil {
		return sakuracommands.BackendDoctorReport{}, err
	}
	hookResult, err := deps.loadHooks(hooks.LoadOptions{Cwd: cwd})
	if err != nil {
		return sakuracommands.BackendDoctorReport{}, err
	}
	pluginResult, err := deps.loadPlugins(plugins.LoadOptions{Cwd: cwd})
	if err != nil {
		return sakuracommands.BackendDoctorReport{}, err
	}

	return sakuracommands.NewBackendDoctorReport(sakuracommands.BackendDoctorInput{
		MCP:     cfg,
		Hooks:   hookResult,
		Plugins: pluginResult,
	}), nil
}

func formatBackendLifecycleSnapshot(snapshot sakuracommands.BackendLifecycleSnapshot) string {
	lines := []string{"Backends Sakura:"}
	lines = append(lines, helpText(i18n.CLIOutputBackendsMCPServers, len(snapshot.MCPServers)))
	for _, server := range snapshot.MCPServers {
		detail := server.Command
		if detail == "" {
			detail = server.URL
		}
		counts := []string{}
		if server.ArgCount > 0 {
			counts = append(counts, fmt.Sprintf("%d args", server.ArgCount))
		}
		if server.EnvKeyCount > 0 {
			counts = append(counts, fmt.Sprintf("%d env", server.EnvKeyCount))
		}
		if server.HeaderCount > 0 {
			counts = append(counts, fmt.Sprintf("%d headers", server.HeaderCount))
		}
		suffix := ""
		if len(counts) > 0 {
			suffix = " (" + strings.Join(counts, ", ") + ")"
		}
		lines = append(lines, fmt.Sprintf("    - %s [%s] %s%s", server.Name, server.Type, detail, suffix))
	}

	lines = append(lines, fmt.Sprintf("  Hooks: %d", len(snapshot.Hooks)))
	for _, hook := range snapshot.Hooks {
		label := hook.Name
		if label == "" {
			label = hook.ID
		}
		state := helpText(i18n.CLIOutputStateDisabled)
		if hook.Enabled {
			state = helpText(i18n.CLIOutputStateEnabled)
		}
		lines = append(lines, fmt.Sprintf("    - %s [%s] %s %s", label, hook.Event, state, hook.Command))
	}

	lines = append(lines, fmt.Sprintf("  Plugins: %d", len(snapshot.Plugins)))
	for _, plugin := range snapshot.Plugins {
		state := helpText(i18n.CLIOutputStateDisabled)
		if plugin.Enabled {
			state = helpText(i18n.CLIOutputStateEnabled)
		}
		lines = append(lines, fmt.Sprintf("    - %s [%s] %s tools=%d prompts=%d skills=%d hooks=%d", plugin.ID, plugin.Source, state, plugin.ToolCount, plugin.PromptCount, plugin.SkillCount, plugin.HookCount))
	}
	return strings.Join(lines, "\n")
}

func formatBackendDoctorReport(report sakuracommands.BackendDoctorReport) string {
	lines := []string{
		helpText(i18n.CLIOutputBackendsDoctorTitle),
		helpText(i18n.CLIOutputBackendsDoctorOverall, backendDoctorStatusDisplay(report.Status)),
	}
	for _, check := range report.Checks {
		target := ""
		if check.Target != "" {
			target = " " + check.Target
		}
		lines = append(lines, fmt.Sprintf("[%s] %s%s - %s", backendDoctorStatusDisplay(check.Status), check.ID, target, check.Message))
		if check.Action != "" {
			lines = append(lines, helpText(i18n.CLIOutputBackendsDoctorAction, check.Action))
		}
	}
	return strings.Join(lines, "\n")
}

func backendDoctorStatusDisplay(status sakuracommands.BackendDoctorStatus) string {
	switch status {
	case sakuracommands.BackendDoctorStatusPass:
		return helpText(i18n.CLIOutputBackendsStatusPass)
	case sakuracommands.BackendDoctorStatusWarn:
		return helpText(i18n.CLIOutputBackendsStatusWarn)
	case sakuracommands.BackendDoctorStatusFail:
		return helpText(i18n.CLIOutputBackendsStatusFail)
	default:
		return string(status)
	}
}

func writeBackendsHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, helpText(i18n.CLIHelpBackends))
	return err
}

func writeBackendsDoctorHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, helpText(i18n.CLIHelpBackendsDoctor))
	return err
}
