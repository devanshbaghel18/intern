import path from 'node:path';

export interface WorkerConfig {
  port: number;
  host: string;
  authSecret: string;
  resumeStorageDir: string;
  screenshotStorageDir: string;
  allowLocalTestFixtures: boolean;
  headless: boolean;
  taskTimeoutMs: number;
  chromiumExecutablePath?: string;
}

export function loadConfig(env: NodeJS.ProcessEnv = process.env): WorkerConfig {
  const port = parseIntOrDefault(env.PORT ?? env.BROWSER_WORKER_PORT, 9090);
  const timeoutSec = parseIntOrDefault(env.BROWSER_WORKER_TIMEOUT_SECONDS, 120);
  const allowLocalTestFixtures = parseBoolean(env.ALLOW_LOCAL_TEST_FIXTURES, false);
  const headless = parseBoolean(env.PLAYWRIGHT_HEADLESS, true);

  return {
    port,
    host: env.BROWSER_WORKER_HOST || '0.0.0.0',
    authSecret: env.BROWSER_WORKER_AUTH_SECRET || '',
    resumeStorageDir: path.resolve(env.RESUME_STORAGE_DIR || '/data/resumes'),
    screenshotStorageDir: path.resolve(env.SCREENSHOT_STORAGE_DIR || '/data/screenshots'),
    allowLocalTestFixtures,
    headless,
    taskTimeoutMs: Math.max(5_000, timeoutSec * 1000),
    chromiumExecutablePath: env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || undefined,
  };
}

function parseIntOrDefault(raw: string | undefined, fallback: number): number {
  if (!raw) return fallback;
  const parsed = Number.parseInt(raw, 10);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : fallback;
}

function parseBoolean(raw: string | undefined, fallback: number | boolean): boolean {
  if (raw === undefined || raw === '') return Boolean(fallback);
  return raw.toLowerCase() === 'true' || raw === '1';
}
