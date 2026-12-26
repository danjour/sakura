import type { RunResult } from "./types.ts";

export class SakuraError extends Error {
  constructor(message: string, options?: { cause?: unknown }) {
    super(message, options);
    this.name = new.target.name;
  }
}

/** The sakura binary could not be started. */
export class SakuraBinaryNotFoundError extends SakuraError {
  readonly binary: string;
  constructor(binary: string, cause?: unknown) {
    super(
      `sakura binary not found: "${binary}". Add it to PATH, pass { binary } / set SAKURA_BIN.`,
      { cause },
    );
    this.binary = binary;
  }
}

/** The process produced output that is not valid stream-json, or ended without run_end. */
export class SakuraProtocolError extends SakuraError {
  readonly stderr: string;
  constructor(message: string, stderr = "") {
    super(stderr ? `${message}\n${stderr.trim()}` : message);
    this.stderr = stderr;
  }
}

/** The run was cancelled through AbortSignal or Run.abort(). */
export class SakuraAbortError extends SakuraError {
  constructor() {
    super("sakura run aborted");
  }
}

/** sakura finished but reported a non-success status. */
export class SakuraRunError extends SakuraError {
  readonly exitCode: number;
  readonly status: string;
  readonly code?: string;
  readonly result: RunResult;
  readonly stderr: string;
  constructor(result: RunResult, detail: { code?: string; message?: string }, stderr: string) {
    super(detail.message || `sakura run ended with status "${result.status}" (exit ${result.exitCode})`);
    this.exitCode = result.exitCode;
    this.status = result.status;
    this.code = detail.code;
    this.result = result;
    this.stderr = stderr;
  }
}
