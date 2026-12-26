package cli

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"sakura/internal/i18n"
	"sakura/internal/modelregistry"
	"sakura/internal/sakuragit"
	"sakura/internal/sessions"
	"sakura/internal/usage"
)

type usageOptions struct {
	json      bool
	days      int
	since     string
	sessionID string
}

type usageEventSet struct {
	events  []sessions.Event
	meta    []sessions.Metadata
	skipped int
}

func collectUsageData(store *sessions.Store, sessionFilter string) (usageEventSet, error) {
	metadata, err := store.List()
	if err != nil {
		return usageEventSet{}, err
	}
	set := usageEventSet{}
	for _, meta := range metadata {
		if sessionFilter != "" && meta.SessionID != sessionFilter {
			continue
		}
		sessionEvents, err := store.ReadEvents(meta.SessionID)
		if err != nil {
			set.skipped++
			continue
		}
		set.meta = append(set.meta, meta)
		set.events = append(set.events, sessionEvents...)
	}
	return set, nil
}

func filterEventsSince(events []sessions.Event, since string) []sessions.Event {
	if since == "" {
		return events
	}
	filtered := make([]sessions.Event, 0, len(events))
	for _, event := range events {
		if eventUTCDate(event.CreatedAt) >= since {
			filtered = append(filtered, event)
		}
	}
	return filtered
}

func eventUTCDate(createdAt string) string {
	if parsed, err := time.Parse(time.RFC3339, createdAt); err == nil {
		return parsed.UTC().Format("2006-01-02")
	}
	if len(createdAt) >= 10 {
		return createdAt[:10]
	}
	return createdAt
}

func runUsage(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		subcommand := strings.ToLower(strings.TrimSpace(args[0]))
		if subcommand == "help" {
			if err := writeUsageHelp(stdout); err != nil {
				return exitCrash
			}
			return exitSuccess
		}
		if subcommand == "report" {
			return runUsageReport(args[1:], stdout, stderr, deps)
		}
		return writeExecUsageError(stderr, helpText(i18n.CLIErrorUsageUnknown, subcommand))
	}
	return runUsageReport(args, stdout, stderr, deps)
}

func runUsageReport(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseUsageArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeUsageHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}

	set, err := collectUsageData(deps.newSessionStore(), options.sessionID)
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	since := usageSinceCutoff(options, deps)
	events := filterEventsSince(set.events, since)

	diff := sakuragit.DiffStat{}
	if workspaceRoot, err := resolveWorkspaceRoot("", deps); err == nil {
		if summary, err := deps.inspectChanges(context.Background(), sakuragit.InspectOptions{Cwd: workspaceRoot}); err == nil {
			diff = sakuragit.ParseDiffStat(summary.DiffStat)
		}
	}

	registry, err := modelregistry.DefaultRegistry()
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	report, err := usage.BuildReport(events, set.meta, &registry, diff.NetLOC())
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}

	if options.json {
		if err := writePrettyJSON(stdout, report); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, FormatReport(report, diff.Insertions, diff.Deletions)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func usageSinceCutoff(options usageOptions, deps appDeps) string {
	if strings.TrimSpace(options.since) != "" {
		return options.since
	}
	if options.days > 0 {
		cutoff := deps.now().UTC().AddDate(0, 0, -(options.days - 1))
		return cutoff.Format("2006-01-02")
	}
	return ""
}

func parseUsageArgs(args []string) (usageOptions, bool, error) {
	options := usageOptions{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			return options, true, nil
		case arg == "--json":
			options.json = true
		case arg == "--days":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			days, err := parsePositiveOrZeroInt(value, "--days")
			if err != nil {
				return options, false, err
			}
			options.days = days
			index = next
		case strings.HasPrefix(arg, "--days="):
			days, err := parsePositiveOrZeroInt(strings.TrimSpace(strings.TrimPrefix(arg, "--days=")), "--days")
			if err != nil {
				return options, false, err
			}
			options.days = days
		case arg == "--since":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			if _, parseErr := time.Parse("2006-01-02", value); parseErr != nil {
				return options, false, execUsageError{helpText(i18n.CLIErrorUsageSinceInvalid, value)}
			}
			options.since = value
			index = next
		case strings.HasPrefix(arg, "--since="):
			value := strings.TrimSpace(strings.TrimPrefix(arg, "--since="))
			if _, parseErr := time.Parse("2006-01-02", value); parseErr != nil {
				return options, false, execUsageError{helpText(i18n.CLIErrorUsageSinceInvalid, value)}
			}
			options.since = value
		case arg == "--session" || arg == "--session-id":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			if strings.TrimSpace(value) == "" {
				return options, false, execUsageError{helpText(i18n.CLIErrorFlagNeedsValue, arg)}
			}
			options.sessionID = strings.TrimSpace(value)
			index = next
		case strings.HasPrefix(arg, "--session="):
			value := strings.TrimSpace(strings.TrimPrefix(arg, "--session="))
			if value == "" {
				return options, false, execUsageError{helpText(i18n.CLIErrorFlagNeedsValue, "--session")}
			}
			options.sessionID = value
		case strings.HasPrefix(arg, "--session-id="):
			value := strings.TrimSpace(strings.TrimPrefix(arg, "--session-id="))
			if value == "" {
				return options, false, execUsageError{helpText(i18n.CLIErrorFlagNeedsValue, "--session-id")}
			}
			options.sessionID = value
		default:
			return options, false, execUsageError{helpText(i18n.CLIErrorUnknownAreaFlag, "usage", arg)}
		}
	}
	return options, false, nil
}

func FormatReport(report usage.Report, insertions int, deletions int) string {
	var builder strings.Builder
	builder.WriteString(helpText(i18n.CLIOutputUsageReportTitle))
	fmt.Fprintf(&builder, "%-12s %11s %14s %14s\n", helpText(i18n.CLIOutputUsageHeaderDate), helpText(i18n.CLIOutputUsageHeaderRequests), helpText(i18n.CLIOutputUsageHeaderTokens), helpText(i18n.CLIOutputUsageHeaderCost))
	for _, bucket := range report.Buckets {
		fmt.Fprintf(&builder, "%-12s %11d %14s %14s\n",
			bucket.Date, bucket.Requests, i18n.FormatInt(int64(bucket.TotalTokens)), formatUSD(bucket.TotalCost))
	}
	fmt.Fprintf(&builder, "\n%-12s %11d %14s %14s\n",
		"total", report.Total.Requests, i18n.FormatInt(int64(report.Total.TotalTokens)), formatUSD(report.Total.TotalCost))

	fmt.Fprint(&builder, helpText(i18n.CLIOutputUsageNetLOC, insertions, deletions, report.NetLOC))
	if report.NetLOCPositive {
		fmt.Fprint(&builder, helpText(i18n.CLIOutputUsageTokensPerNetLOC, report.TokensPerNetLOC))
		fmt.Fprint(&builder, helpText(i18n.CLIOutputUsageCostPerNetLOC, formatUSD(report.CostPerNetLOC)))
	} else {
		builder.WriteString(helpText(i18n.CLIOutputUsageTokensPerNetLOCNA))
		builder.WriteString(helpText(i18n.CLIOutputUsageCostPerNetLOCNA))
	}
	return strings.TrimRight(builder.String(), "\n")
}

func formatUSD(value float64) string {
	formatted, err := modelregistry.FormatCostUSD(value)
	if err != nil {
		return "$0.0000"
	}
	return formatted
}

func writeUsageHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, helpText(i18n.CLIHelpUsage))
	return err
}
