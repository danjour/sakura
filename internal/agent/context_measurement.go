package agent

import (
	"encoding/json"

	"sakura/internal/sakuraruntime"
)

type ContextBreakdown struct {
	SystemTokens             int     // leading system messages (prompt + injected context)
	ToolTokens               int     // advertised tool definitions
	MessageTokens            int     // non-system conversation messages
	TotalTokens              int     // SystemTokens + ToolTokens + MessageTokens
	ContextWindow            int     // model context window; 0 when unknown
	UsedFraction             float64 // TotalTokens / ContextWindow; 0 when window unknown
	Blocks                   []ContextBlock
	CompletePrefixHash       string
	PrefixInvalidationReason string
	PrefixSystemHash         string
	PrefixToolsHash          string
}

type ContextBlock struct {
	Kind        string
	Tokens      int
	CacheClass  string
	Authority   string
	Recoverable bool
	Reason      string
}

func MeasureContext(messages []sakuraruntime.Message, tools []sakuraruntime.ToolDefinition, contextWindow int) ContextBreakdown {
	systemEnd := 0
	for systemEnd < len(messages) && messages[systemEnd].Role == sakuraruntime.MessageRoleSystem {
		systemEnd++
	}

	breakdown := ContextBreakdown{
		SystemTokens:  estimateTokens(messages[:systemEnd]),
		MessageTokens: estimateTokens(messages[systemEnd:]),
		ToolTokens:    estimateToolTokens(tools),
		ContextWindow: contextWindow,
	}
	breakdown.TotalTokens = breakdown.SystemTokens + breakdown.ToolTokens + breakdown.MessageTokens
	if breakdown.SystemTokens > 0 {
		breakdown.Blocks = append(breakdown.Blocks, ContextBlock{
			Kind: "system", Tokens: breakdown.SystemTokens, CacheClass: "stable_prefix",
			Authority: "required", Reason: "instructions, workspace policy, and safety policy",
		})
	}
	if breakdown.ToolTokens > 0 {
		breakdown.Blocks = append(breakdown.Blocks, ContextBlock{
			Kind: "tools", Tokens: breakdown.ToolTokens, CacheClass: "stable_prefix",
			Authority: "capability", Reason: "currently permitted and selected tool definitions",
		})
	}
	if breakdown.MessageTokens > 0 {
		breakdown.Blocks = append(breakdown.Blocks, ContextBlock{
			Kind: "conversation", Tokens: breakdown.MessageTokens, CacheClass: "dynamic_tail",
			Authority: "transcript", Reason: "valid provider replay history and current task context",
		})
	}
	if contextWindow > 0 {
		breakdown.UsedFraction = float64(breakdown.TotalTokens) / float64(contextWindow)
	}
	return breakdown
}

func estimateToolTokens(tools []sakuraruntime.ToolDefinition) int {
	total := 0
	for _, tool := range tools {
		total += ApproxTextTokens(tool.Name)
		total += ApproxTextTokens(tool.Description)
		if len(tool.Parameters) > 0 {
			if encoded, err := json.Marshal(tool.Parameters); err == nil {
				total += ApproxTextTokens(string(encoded))
			}
		}
		total += 4 // per-tool overhead
	}
	return total
}
