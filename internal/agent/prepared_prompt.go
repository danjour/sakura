package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"sort"
	"sync/atomic"
)

// preparedSystemPrompt carries system prompt parts built ahead of Run
// (currently by CheckContinuationFitsContext, which must build the prompt
// to size a resumed continuation) so Run does not rebuild them — the
// build scans the workspace and reads guideline/memory files.
//
// The parts are single-use: the first Run to resolve them consumes them,
// so a retry or a later turn always rebuilds and observes filesystem or
// grant changes made since. Copies of Options share the pointer, and the
// atomic consume makes concurrent Runs safe: exactly one reuses the
// parts, the rest rebuild.
type preparedSystemPrompt struct {
	parts       systemPromptParts
	fingerprint string
	consumed    atomic.Bool
}

// withPreparedSystemPrompt returns options carrying parts for the next
// Run. fingerprint must be systemPromptFingerprint(options) captured
// before parts were built, so a prompt-affecting change during or after
// the build is detected at resolve time and forces a rebuild.
func (options Options) withPreparedSystemPrompt(parts systemPromptParts, fingerprint string) Options {
	options.preparedPrompt = &preparedSystemPrompt{parts: parts, fingerprint: fingerprint}
	return options
}

// claimPreparedSystemPrompt consumes the prepared parts, reporting them
// only when they were still unused and every prompt-affecting input is
// unchanged. Run claims at entry so even a run that fails before the
// prompt is needed cannot leave stale parts for a retry.
func (options Options) claimPreparedSystemPrompt() (systemPromptParts, bool) {
	prepared := options.preparedPrompt
	if prepared == nil || !prepared.consumed.CompareAndSwap(false, true) {
		return systemPromptParts{}, false
	}
	if prepared.fingerprint != systemPromptFingerprint(options) {
		return systemPromptParts{}, false
	}
	return prepared.parts, true
}

// resolveSystemPromptParts returns the claimed prepared parts, or builds
// fresh parts exactly as Run always has.
func (options Options) resolveSystemPromptParts() systemPromptParts {
	if parts, ok := options.claimPreparedSystemPrompt(); ok {
		return parts
	}
	return buildSystemPromptParts(options)
}

// systemPromptFingerprint hashes every input buildSystemPromptParts
// reads from Options, the environment, and package-level state, so a
// mismatch reliably means the prepared parts may no longer match what a
// fresh build would produce. Workspace file contents (guidelines,
// memory, repo map, git branch) are not hashed: prepared parts are for
// the Run immediately following the check, with no tool execution or
// user input in between, and single-use consumption bounds their age.
func systemPromptFingerprint(options Options) string {
	h := sha256.New()
	// Length-prefixed raw writes: unambiguous without %q escaping cost.
	field := func(value string) {
		fmt.Fprintf(h, "%d:", len(value))
		io.WriteString(h, value)
		h.Write([]byte{0})
	}

	field(options.SystemPrompt)
	field(options.TransientSystemPrompt)
	field(options.AppendSystemPrompt)
	field(options.Model)
	field(options.ProviderName)
	field(options.ProviderLabel)
	field(options.Cwd)
	field(string(options.PermissionMode))
	field(options.ResponseStyle)
	field(options.OutputSchema)
	fmt.Fprintf(h, "%d\x00", options.Depth)

	for _, name := range ProjectContextFiles {
		field(name)
	}
	h.Write([]byte{0})

	if configDir, err := userConfigDirForPrompt(); err != nil {
		field("config-dir-error: " + err.Error())
	} else {
		field(configDir)
	}

	// Environment drives orchestrator detection, host-shell guidance,
	// and config-dir resolution. Hashing all of it is cheap and errs
	// toward rebuilding on any unrelated change.
	env := os.Environ()
	sort.Strings(env)
	for _, entry := range env {
		field(entry)
	}
	h.Write([]byte{0})

	for _, skill := range options.Skills {
		field(skill.Name)
		field(skill.Description)
		for _, environment := range skill.Environments {
			field(environment)
		}
		h.Write([]byte{0})
	}
	for _, specialist := range options.Specialists {
		field(specialist.Name)
		field(specialist.WhenToUse)
	}
	h.Write([]byte{0})

	roleNames := make([]string, 0, len(options.ModelRoles))
	for name := range options.ModelRoles {
		roleNames = append(roleNames, name)
	}
	sort.Strings(roleNames)
	for _, name := range roleNames {
		field(name)
		field(options.ModelRoles[name])
	}
	h.Write([]byte{0})

	if options.Sandbox != nil {
		for _, grant := range options.Sandbox.ApprovedCommandPrefixes() {
			field(grant.ToolName)
			for _, prefix := range grant.Prefix {
				field(prefix)
			}
			h.Write([]byte{0})
		}
	}

	return hex.EncodeToString(h.Sum(nil))
}
