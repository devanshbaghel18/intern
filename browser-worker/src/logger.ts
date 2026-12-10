import type { ExecutionLogEntry } from './types.js';

const REDACT_PATTERNS: Array<[RegExp, string]> = [
  [/Bearer\s+[A-Za-z0-9\-._~+/]+=*/gi, 'Bearer [REDACTED]'],
  [/([a-z0-9_]*?(?:token|secret|password|api_key|authorization)[a-z0-9_]*\s*[:=]\s*)([^\s,;]+)/gi, '$1[REDACTED]'],
  [/-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z ]*PRIVATE KEY-----/g, '[REDACTED_PRIVATE_KEY]'],
];

export function sanitizeLogMessage(message: string, secrets: string[] = []): string {
  let clean = message;
  for (const secret of secrets) {
    if (secret && secret.length >= 6) {
      clean = clean.split(secret).join('[REDACTED]');
    }
  }
  for (const [pattern, replacement] of REDACT_PATTERNS) {
    clean = clean.replace(pattern, replacement);
  }
  return clean;
}

export class ExecutionLogger {
  private readonly entries: ExecutionLogEntry[] = [];
  private readonly sensitiveValues: string[];

  constructor(
    private readonly taskId: string,
    sensitiveValues: string[] = [],
    private readonly emitStdout: boolean = process.env.NODE_ENV !== 'test'
  ) {
    this.sensitiveValues = sensitiveValues.filter((v) => Boolean(v && v.length >= 4));
  }

  info(step: string, message: string): void {
    this.record('info', step, message);
  }

  warn(step: string, message: string): void {
    this.record('warn', step, message);
  }

  error(step: string, message: string): void {
    this.record('error', step, message);
  }

  getEntries(): ExecutionLogEntry[] {
    return [...this.entries];
  }

  private record(level: ExecutionLogEntry['level'], step: string, message: string): void {
    const sanitized = sanitizeLogMessage(message, this.sensitiveValues);
    const entry: ExecutionLogEntry = {
      ts: new Date().toISOString(),
      level,
      step,
      message: sanitized,
    };
    this.entries.push(entry);
    if (this.emitStdout) {
      console.log(
        JSON.stringify({
          ts: entry.ts,
          level: entry.level,
          task_id: this.taskId,
          step: entry.step,
          message: entry.message,
        })
      );
    }
  }
}
