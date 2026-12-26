# sakura-sdk

Run the Sakura coding agent from Python. Requires Python ≥ 3.9 and the `sakura` binary. No dependencies.

```python
from sakura import Sakura

sakura = Sakura(cwd="/path/to/repo")

# One shot
result = sakura.run("Explain what this repo does", model="kimi-k3", plan=True)
print(result.text, result.usage.total_tokens)

# Streaming
with sakura.stream("Fix the failing test", auto="medium") as run:
    for event in run:
        if event["type"] == "text":
            print(event["delta"], end="")
    done = run.result()  # RunResult

# asyncio
result = await sakura.arun("...")
run = await sakura.astream("...")
async for event in run: ...
```

## API

- `Sakura(binary=None, api_key=None, cwd=None, env=None, **defaults)` — `binary` defaults to `$SAKURA_BIN`, then `sakura` on PATH. `api_key` is sent as `SAKURA_API_KEY`; omit it to use the stored login. Extra keyword arguments become default run options.
- `sakura.run(prompt, **options)` → `RunResult`; raises `SakuraRunError` on a non-success status. `sakura.arun` is the asyncio version.
- `sakura.stream(prompt, **options)` → `Run`: iterable of event dicts (as in the protocol doc), plus `result()`, `abort()`, `close()`. `sakura.astream` returns an `AsyncRun`.
- `prompt` is a string or `{"text": ..., "images": [{"mediaType": ..., "data": bytes}]}`.
- Options: `model`, `cwd`, `mode`, `plan`, `auto`, `permission_mode`, `max_turns`, `reasoning_effort`, `mcp_config`, `permission_judge`, `self_correct`, `allow_escalation`, `no_completion_gate`, `enabled_tools`, `disabled_tools`, `add_dirs`, `resume` (id or `True`), `fork`, `session_title`, `worktree`, `dangerously_skip_permissions`, `extra_args`. Unknown names raise `TypeError`.
- `mcp_config` takes a file path or inline JSON as a string (a dict raises `TypeError`; pass `json.dumps(...)`). Inline JSON goes to `sakura` in `SAKURA_MCP_SERVERS`, never on the command line, so credentials in it stay out of the process list; an existing `SAKURA_MCP_SERVERS` is kept (a path moves to `--mcp-config`, JSON is merged).
- If you call `build_args` yourself and spawn `sakura` on your own, also call the exported `mcp_env(mcp_config, env)` and append the flags it returns; otherwise inline JSON is dropped from argv and never reaches `sakura`:

```python
import os, subprocess
from sakura import build_args, mcp_env

mcp_config = '{"mcpServers": {"gh": {"command": "..."}}}'
env, mcp_args = mcp_env(mcp_config, dict(os.environ))
# env["SAKURA_MCP_SERVERS"] now carries the inline JSON; build_args omits it from argv.
proc = subprocess.Popen(["sakura", *build_args(mcp_config=mcp_config), *mcp_args], env=env)
```
- Continue a conversation with `resume=result.session_id`.

Errors: `SakuraRunError` (`exit_code`, `code`, `result`, `stderr`), `SakuraProtocolError`, `SakuraAbortError`, `SakuraBinaryNotFoundError`, all extending `SakuraError`.

`usage.cost_brl` / `usage.cost_usd` sum the per-call prices from the Sakura catalog. They are `None` when no call could be priced (for example, a `sakura` older than the field, or a model missing from the catalog).

## Permissions

A headless run cannot answer approval prompts. By default (`auto` mode) sandboxed shell work, including writing files in the workspace, is allowed; actions such as network access are not. The blocked calls come back as `result.permission_denials` (`PermissionDenial`: `id`, `tool`, `reason`, `risk_level`, `categories`), and the model usually explains the failure in `result.text`. To allow more, pass `permission_mode` or `auto="high"` (which enables unsafe tools), or hand the model a narrower task. `enabled_tools` / `disabled_tools` restrict what it can try.
