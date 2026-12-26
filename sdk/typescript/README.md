# @sakura/sdk

Run the Sakura coding agent from TypeScript. Requires Node ≥ 18 and the `sakura` binary.

```ts
import { Sakura } from "@sakura/sdk";

const sakura = new Sakura({ cwd: "/path/to/repo" });

// One shot
const result = await sakura.run("Explain what this repo does", { model: "kimi-k3", plan: true });
console.log(result.text, result.usage.totalTokens);

// Streaming
const run = sakura.stream("Fix the failing test", { auto: "medium" });
for await (const event of run) {
  if (event.type === "text") process.stdout.write(event.delta);
  if (event.type === "tool_call") console.error(`> ${event.name}`);
}
const done = await run.result(); // { text, status, usage, changedFiles, sessionId, ... }
```

## API

- `new Sakura({ binary?, apiKey?, cwd?, env?, defaults? })` — `binary` defaults to `$SAKURA_BIN`, then `sakura` on PATH. `apiKey` is sent as `SAKURA_API_KEY`; omit it to use the stored login.
- `sakura.run(prompt, options?)` → `Promise<RunResult>`; rejects with `SakuraRunError` on a non-success status.
- `sakura.stream(prompt, options?)` → `Run`: async-iterable of typed `SakuraEvent`s, plus `result()`, `abort()` and `pid`.
- `prompt` is a string or `{ text, images: [{ mediaType, data }] }`.
- Options: `model`, `cwd`, `mode`, `plan`, `auto`, `permissionMode`, `maxTurns`, `reasoningEffort`, `mcpConfig`, `permissionJudge`, `selfCorrect`, `allowEscalation`, `noCompletionGate`, `enabledTools`, `disabledTools`, `addDirs`, `resume` (id or `true`), `fork`, `sessionTitle`, `worktree`, `dangerouslySkipPermissions`, `extraArgs`, `signal` (`AbortSignal`).
- `mcpConfig` takes a file path or inline JSON. Inline JSON goes to `sakura` in `SAKURA_MCP_SERVERS`, never on the command line, so credentials in it stay out of the process list; an existing `SAKURA_MCP_SERVERS` is kept (a path moves to `--mcp-config`, JSON is merged).
- If you call `buildArgs` yourself and spawn `sakura` on your own, also call the exported `mcpEnv(mcpConfig, env)` and append the flags it returns; otherwise inline JSON is dropped from argv and never reaches `sakura`:

```ts
import { spawn } from "node:child_process";
import { buildArgs, mcpEnv } from "@sakura/sdk";

const mcpConfig = '{"mcpServers": {"gh": {"command": "..."}}}';
const env = { ...process.env };
const mcpArgs = mcpEnv(mcpConfig, env);
// env.SAKURA_MCP_SERVERS now carries the inline JSON; buildArgs omits it from argv.
const child = spawn("sakura", [...buildArgs({ mcpConfig }), ...mcpArgs], { env });
```
- Continue a conversation with `resume: result.sessionId`.

Errors: `SakuraRunError` (has `exitCode`, `code`, `result`, `stderr`), `SakuraProtocolError`, `SakuraAbortError`, `SakuraBinaryNotFoundError`, all extending `SakuraError`.

`usage.costBrl` / `usage.costUsd` sum the per-call prices from the Sakura catalog. They are `undefined` when no call could be priced (for example, a `sakura` older than the field, or a model missing from the catalog).

## Permissions

A headless run cannot answer approval prompts. By default (`auto` mode) sandboxed shell work, including writing files in the workspace, is allowed; actions such as network access are not. The blocked calls come back as `result.permissionDenials` (`{ id, tool, reason, riskLevel, categories }`), and the model usually explains the failure in `result.text`. To allow more, pass `permissionMode` or `auto: "high"` (which enables unsafe tools), or hand the model a narrower task. `enabledTools` / `disabledTools` restrict what it can try.
