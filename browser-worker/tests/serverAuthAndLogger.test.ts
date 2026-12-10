import crypto from 'node:crypto';
import { describe, expect, it } from 'vitest';
import { ExecutionLogger } from '../src/logger.js';
import { verifyWorkerAuth } from '../src/server.js';

describe('ExecutionLogger', () => {
  it('redacts secrets, tokens, and candidate PII values from logs', () => {
    const logger = new ExecutionLogger('task-1', ['super-secret-token', 'Aarav Sharma'], false);
    logger.info('auth', 'Using Bearer topsecret123 and super-secret-token for Aarav Sharma');
    const entries = logger.getEntries();
    expect(entries).toHaveLength(1);
    const msg = entries[0]!.message;
    expect(msg).not.toContain('topsecret123');
    expect(msg).not.toContain('super-secret-token');
    expect(msg).not.toContain('Aarav Sharma');
    expect(msg).toContain('[REDACTED]');
  });
});

describe('verifyWorkerAuth', () => {
  const secret = 'worker-shared-secret-value';
  const body = '{"task_id":"123"}';

  it('authenticates valid X-Worker-Auth and rejects invalid/missing headers', () => {
    expect(verifyWorkerAuth({ 'x-worker-auth': secret }, body, secret)).toBe(true);
    expect(verifyWorkerAuth({ 'x-worker-auth': 'wrong-secret' }, body, secret)).toBe(false);
    expect(verifyWorkerAuth({}, body, secret)).toBe(false);
    expect(verifyWorkerAuth({ 'x-worker-auth': secret }, body, '')).toBe(false);
  });

  it('authenticates valid HMAC-SHA256 signature within replay window and rejects stale ones', () => {
    const nowMs = 1_700_000_000_000;
    const ts = String(Math.floor(nowMs / 1000));
    const sig = crypto.createHmac('sha256', secret).update(`${ts}.${body}`).digest('hex');

    expect(
      verifyWorkerAuth(
        { 'x-worker-signature': `sha256=${sig}`, 'x-worker-timestamp': ts },
        body,
        secret,
        nowMs
      )
    ).toBe(true);

    expect(
      verifyWorkerAuth(
        { 'x-worker-signature': `sha256=${sig}`, 'x-worker-timestamp': ts },
        body,
        secret,
        nowMs + 400_000
      )
    ).toBe(false);
  });
});
