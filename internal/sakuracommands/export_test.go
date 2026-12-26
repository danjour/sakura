package sakuracommands

import (
	"sakura/internal/hooks"
	"sakura/internal/mcp"
)

func HookSnapshotsWithSource(definitions []hooks.Definition, source hooks.ConfigSource) []HookSnapshot {
	return hookSnapshotsWithSource(definitions, source)
}

func MCPServerSnapshotWithCounts(server mcp.Server, counts *MCPServerCounts) MCPServerSnapshot {
	snapshot := MCPServerSnapshotFromServer(server)
	if counts == nil {
		return snapshot
	}
	snapshot.ToolCount = counts.ToolCount
	snapshot.AllowGranted = counts.AllowGranted
	snapshot.DenyGranted = counts.DenyGranted
	return snapshot
}
