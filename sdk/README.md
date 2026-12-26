# Sakura SDKs

Thin clients that run the `sakura` coding agent from your own code. They spawn
`sakura exec --output-format stream-json` and turn the
[stream-json protocol](../docs/STREAM_JSON_PROTOCOL.md) into typed events and a
final result. No dependencies, no network code of their own: login, models,
sandboxing and permissions all stay in the `sakura` binary.

| Language | Package | Docs |
| --- | --- | --- |
| TypeScript / Node ≥ 18 | `@sakura/sdk` | [typescript](typescript/README.md) |
| Python ≥ 3.9 | `sakura-sdk` | [python](python/README.md) |

Both need `sakura` installed with a provider connected (`sakura providers connect <provider>`).

Design rules shared by both SDKs:

- The prompt goes on stdin and the API key in `SAKURA_API_KEY`, never on the command line.
- A run that does not end in `status: success` raises `SakuraRunError`; a process that
  dies without `run_end` raises `SakuraProtocolError`; cancelling raises `SakuraAbortError`.
- Breaking out of an event loop stops the process.
- An unknown `schemaVersion` fails fast instead of mis-parsing events.
- Headless runs cannot answer permission prompts. Blocked calls are reported in
  `permissionDenials` / `permission_denials`; widen access with `auto` or
  `permissionMode`, or restrict tools with `enabledTools` / `disabledTools`.

Protocol changes (a `schemaVersion` bump) must update both SDKs.
