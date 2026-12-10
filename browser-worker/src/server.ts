import crypto from 'node:crypto';
import http, { type IncomingMessage, type ServerResponse } from 'node:http';
import type { BrowserManager } from './browserManager.js';
import type { WorkerConfig } from './config.js';
import type { TaskRunner } from './taskRunner.js';

const MAX_BODY_BYTES = 2 * 1024 * 1024;
const SIGNATURE_MAX_SKEW_SECONDS = 300;

export function createWorkerServer(
  config: WorkerConfig,
  browserManager: BrowserManager,
  taskRunner: TaskRunner
): http.Server {
  return http.createServer(async (req: IncomingMessage, res: ServerResponse) => {
    try {
      const url = new URL(req.url || '/', 'http://127.0.0.1');

      if (req.method === 'GET' && url.pathname === '/healthz') {
        sendJson(res, 200, {
          status: 'ok',
          browser_ready: browserManager.isReady(),
        });
        return;
      }

      if (req.method === 'POST' && url.pathname === '/v1/tasks/execute') {
        const rawBody = await readBody(req, MAX_BODY_BYTES);
        if (!verifyWorkerAuth(req.headers, rawBody, config.authSecret)) {
          sendJson(res, 401, {
            error: 'UNAUTHORIZED: invalid or missing worker authentication',
          });
          return;
        }

        let payload: unknown;
        try {
          payload = JSON.parse(rawBody);
        } catch {
          sendJson(res, 400, {
            error: 'INVALID_TASK: malformed JSON body',
          });
          return;
        }

        const outcome = await taskRunner.run(payload);
        sendJson(res, outcome.httpStatus, outcome.result);
        return;
      }

      sendJson(res, 404, { error: 'NOT_FOUND' });
    } catch (err) {
      if (err instanceof BodyTooLargeError) {
        sendJson(res, 413, { error: 'PAYLOAD_TOO_LARGE' });
        return;
      }
      sendJson(res, 500, { error: 'INTERNAL_SERVER_ERROR' });
    }
  });
}

export function verifyWorkerAuth(
  headers: http.IncomingHttpHeaders,
  rawBody: string,
  expectedSecret: string,
  nowMs: number = Date.now()
): boolean {
  if (!expectedSecret) {
    return false;
  }

  const bearerHeader = headerString(headers['x-worker-auth']);
  if (bearerHeader) {
    return constantTimeEqual(bearerHeader, expectedSecret);
  }

  const signatureHeader = headerString(headers['x-worker-signature']);
  const timestampHeader = headerString(headers['x-worker-timestamp']);
  if (!signatureHeader || !timestampHeader) {
    return false;
  }

  const tsSec = Number.parseInt(timestampHeader, 10);
  const tsMs = Number.isFinite(tsSec) && /^\d+$/.test(timestampHeader)
    ? tsSec * 1000
    : Date.parse(timestampHeader);
  if (!Number.isFinite(tsMs)) {
    return false;
  }

  if (Math.abs(nowMs - tsMs) > SIGNATURE_MAX_SKEW_SECONDS * 1000) {
    return false;
  }

  const providedHex = signatureHeader.replace(/^sha256=/i, '').toLowerCase();
  const expectedHex = crypto
    .createHmac('sha256', expectedSecret)
    .update(`${timestampHeader}.${rawBody}`)
    .digest('hex');

  return constantTimeEqual(providedHex, expectedHex);
}

function constantTimeEqual(a: string, b: string): boolean {
  const bufA = Buffer.from(a, 'utf8');
  const bufB = Buffer.from(b, 'utf8');
  if (bufA.length !== bufB.length) return false;
  return crypto.timingSafeEqual(bufA, bufB);
}

function headerString(val: string | string[] | undefined): string {
  if (Array.isArray(val)) return val[0] ?? '';
  return val ?? '';
}

function readBody(req: IncomingMessage, maxBytes: number): Promise<string> {
  return new Promise((resolve, reject) => {
    const chunks: Buffer[] = [];
    let total = 0;
    req.on('data', (chunk: Buffer) => {
      total += chunk.length;
      if (total > maxBytes) {
        req.destroy();
        reject(new BodyTooLargeError());
        return;
      }
      chunks.push(chunk);
    });
    req.on('end', () => resolve(Buffer.concat(chunks).toString('utf8')));
    req.on('error', reject);
  });
}

function sendJson(res: ServerResponse, status: number, body: unknown): void {
  const encoded = JSON.stringify(body);
  res.writeHead(status, {
    'Content-Type': 'application/json; charset=utf-8',
    'Content-Length': Buffer.byteLength(encoded),
  });
  res.end(encoded);
}

class BodyTooLargeError extends Error {}
