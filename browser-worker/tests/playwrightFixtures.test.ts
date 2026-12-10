import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { afterAll, beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { BrowserManager } from '../src/browserManager.js';
import type { WorkerConfig } from '../src/config.js';
import { createWorkerServer } from '../src/server.js';
import { TaskRunner } from '../src/taskRunner.js';
import type { BrowserTaskRequest, BrowserTaskResult } from '../src/types.js';

let fixtureServer: http.Server;
let fixtureBaseUrl = '';
let blockedServer: http.Server;
let blockedBaseUrl = '';
let tempDir = '';
let resumeDir = '';
let screenshotDir = '';
let resumePath = '';
let resumeSha256 = '';
let submitCalls = 0;

let browserManager: BrowserManager;
let config: WorkerConfig;

function buildRequest(
  urlPath: string,
  overrides: Partial<BrowserTaskRequest> = {}
): BrowserTaskRequest {
  const id = crypto.randomUUID();
  return {
    task_id: id,
    application_id: `app-${id}`,
    idempotency_key: `idem-${id}`,
    expected_company: 'Fixture Corp',
    position: 'Backend Engineering Intern',
    official_application_url: `${fixtureBaseUrl}${urlPath}`,
    allowed_domains: ['127.0.0.1'],
    execution_mode: 'ASSISTED',
    expires_at: new Date(Date.now() + 300_000).toISOString(),
    candidate_fields: {
      full_name: 'Aarav Sharma',
      email: 'aarav@example.edu',
      phone: '+919999999999',
      university: 'IIIT Example',
      graduation_year: '2029',
      linkedin_url: 'https://linkedin.com/in/aarav',
      github_url: 'https://github.com/aarav',
    },
    approved_answers: [
      {
        question_key: 'why_company',
        question_text: 'Why do you want to join?',
        answer_text: 'Interested in distributed backend systems.',
        classification: 'APPROVED',
      },
    ],
    resume: {
      resume_version_id: 'res-1',
      file_name: 'backend_resume.pdf',
      file_path: resumePath,
      sha256_hash: resumeSha256,
    },
    submission_authorization: null,
    ...overrides,
  };
}

function validAuth(): BrowserTaskRequest['submission_authorization'] {
  return {
    authorization_id: crypto.randomUUID(),
    token: 'one-time-auth-token-value',
    expires_at: new Date(Date.now() + 120_000).toISOString(),
  };
}

beforeAll(async () => {
  tempDir = await fs.mkdtemp(path.join(os.tmpdir(), 'internpilot-bw-test-'));
  resumeDir = path.join(tempDir, 'resumes');
  screenshotDir = path.join(tempDir, 'screenshots');
  await fs.mkdir(resumeDir, { recursive: true });
  await fs.mkdir(screenshotDir, { recursive: true });

  const pdfBytes = Buffer.from('%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n', 'ascii');
  resumePath = path.join(resumeDir, 'backend_resume.pdf');
  await fs.writeFile(resumePath, pdfBytes);
  resumeSha256 = crypto.createHash('sha256').update(pdfBytes).digest('hex');

  blockedServer = http.createServer((_req, res) => {
    res.writeHead(200, { 'Content-Type': 'text/html' });
    res.end('<html><body><h1>Blocked External Host</h1></body></html>');
  });
  await new Promise<void>((resolve) => blockedServer.listen(0, 'localhost', () => resolve()));
  const blockedAddr = blockedServer.address() as { port: number };
  blockedBaseUrl = `http://localhost:${blockedAddr.port}`;

  fixtureServer = http.createServer((req, res) => {
    const url = req.url || '/';

    if (req.method === 'POST' && url === '/submit') {
      submitCalls += 1;
      let body = '';
      req.on('data', (c) => {
        body += c;
      });
      req.on('end', () => {
        res.writeHead(200, { 'Content-Type': 'text/html' });
        res.end(`
          <html>
            <head><title>Application Submitted - Fixture Corp</title></head>
            <body>
              <div class="confirmation">
                <h1>Thank you for applying!</h1>
                <p>Your application has been submitted. Confirmation ID: CONF-88421</p>
              </div>
            </body>
          </html>
        `);
      });
      return;
    }

    if (req.method === 'POST' && url === '/submit-hang') {
      submitCalls += 1;
      // Intentionally hang longer than submitTimeoutMs to verify no duplicate retry occurs
      setTimeout(() => {
        if (!res.writableEnded) {
          res.writeHead(504, { 'Content-Type': 'text/plain' });
          res.end('Gateway Timeout');
        }
      }, 2500);
      return;
    }

    if (url === '/simple') {
      res.writeHead(200, { 'Content-Type': 'text/html' });
      res.end(`
        <html>
          <head><title>Backend Intern - Fixture Corp</title></head>
          <body>
            <form id="application_form" method="POST" action="/submit" enctype="multipart/form-data">
              <label for="first_name">First Name *</label>
              <input id="first_name" name="job_application[first_name]" type="text" required />
              <label for="last_name">Last Name *</label>
              <input id="last_name" name="job_application[last_name]" type="text" required />
              <label for="email">Email *</label>
              <input id="email" name="job_application[email]" type="email" required />
              <label for="resume">Resume *</label>
              <input id="resume" name="resume" type="file" required />
              <button id="submit_app" type="submit">Submit Application</button>
            </form>
          </body>
        </html>
      `);
      return;
    }

    if (url === '/multi-step') {
      res.writeHead(200, { 'Content-Type': 'text/html' });
      res.end(`
        <html>
          <head><title>Multi-Step Application</title></head>
          <body>
            <form id="multi_form" method="POST" action="/submit" enctype="multipart/form-data">
              <div id="step-1">
                <label for="full_name">Full Name *</label>
                <input id="full_name" name="full_name" type="text" required />
                <label for="email">Email *</label>
                <input id="email" name="email" type="email" required />
                <label for="grad_year">Graduation Year *</label>
                <select id="grad_year" name="graduation_year" required>
                  <option value="">Select</option>
                  <option value="2028">2028</option>
                  <option value="2029">2029</option>
                </select>
                <button type="button" id="next-btn" onclick="document.getElementById('step-1').style.display='none'; document.getElementById('step-2').style.display='block';">Next</button>
              </div>
              <div id="step-2" style="display:none">
                <label for="university">University *</label>
                <input id="university" name="university" type="text" required />
                <label for="why">Why do you want to join? *</label>
                <textarea id="why" name="why_company" required></textarea>
                <label for="resume">Resume *</label>
                <input id="resume" name="resume" type="file" required />
                <button type="submit" id="final-submit">Submit Application</button>
              </div>
            </form>
          </body>
        </html>
      `);
      return;
    }

    if (url === '/unknown-required') {
      res.writeHead(200, { 'Content-Type': 'text/html' });
      res.end(`
        <html>
          <body>
            <form method="POST" action="/submit">
              <label for="email">Email *</label>
              <input id="email" name="email" type="email" required />
              <label for="clearance">Security Clearance Level *</label>
              <input id="clearance" name="security_clearance" type="text" required />
              <button type="submit">Submit Application</button>
            </form>
          </body>
        </html>
      `);
      return;
    }

    if (url === '/legal-checkbox') {
      res.writeHead(200, { 'Content-Type': 'text/html' });
      res.end(`
        <html>
          <body>
            <form method="POST" action="/submit">
              <label for="email">Email *</label>
              <input id="email" name="email" type="email" required />
              <label>
                <input type="checkbox" name="legal_certify" required />
                I certify under penalty of perjury that all information is true *
              </label>
              <button type="submit">Submit Application</button>
            </form>
          </body>
        </html>
      `);
      return;
    }

    if (url === '/captcha') {
      res.writeHead(200, { 'Content-Type': 'text/html' });
      res.end(`
        <html>
          <body>
            <form method="POST" action="/submit">
              <div class="g-recaptcha" data-sitekey="test-key"></div>
              <p>Please verify you are human to continue.</p>
              <button type="submit">Submit Application</button>
            </form>
          </body>
        </html>
      `);
      return;
    }

    if (url === '/redirect-outside') {
      res.writeHead(302, { Location: `${blockedBaseUrl}/evil` });
      res.end();
      return;
    }

    if (url === '/timeout-form') {
      res.writeHead(200, { 'Content-Type': 'text/html' });
      res.end(`
        <html>
          <head><title>Slow Form</title></head>
          <body>
            <form method="POST" action="/submit-hang">
              <label for="email">Email *</label>
              <input id="email" name="email" type="email" required />
              <button type="submit">Submit Application</button>
            </form>
          </body>
        </html>
      `);
      return;
    }

    res.writeHead(404);
    res.end('Not found');
  });

  await new Promise<void>((resolve) => fixtureServer.listen(0, '127.0.0.1', () => resolve()));
  const addr = fixtureServer.address() as { port: number };
  fixtureBaseUrl = `http://127.0.0.1:${addr.port}`;

  config = {
    port: 0,
    host: '127.0.0.1',
    authSecret: 'test-worker-secret-123456',
    resumeStorageDir: resumeDir,
    screenshotStorageDir: screenshotDir,
    allowLocalTestFixtures: true,
    headless: true,
    taskTimeoutMs: 15_000,
  };
  browserManager = new BrowserManager(config);
});

afterAll(async () => {
  await browserManager?.close();
  await new Promise<void>((resolve) => fixtureServer?.close(() => resolve()));
  await new Promise<void>((resolve) => blockedServer?.close(() => resolve()));
  if (tempDir) {
    await fs.rm(tempDir, { recursive: true, force: true });
  }
});

beforeEach(() => {
  submitCalls = 0;
});

describe('Playwright Local Fixture E2E', () => {
  it('MONITOR mode inspects posting and captures screenshot without filling or submitting', async () => {
    const runner = new TaskRunner(config, browserManager);
    const outcome = await runner.run(buildRequest('/simple', { execution_mode: 'MONITOR' }));
    expect(outcome.httpStatus).toBe(200);
    expect(outcome.result.status).toBe('COMPLETED');
    expect(outcome.result.submitted).toBe(false);
    expect(outcome.result.filled_fields).toEqual([]);
    expect(outcome.result.screenshot_paths.length).toBeGreaterThan(0);
    expect(submitCalls).toBe(0);
  }, 20_000);

  it('ASSISTED mode fills Greenhouse-like simple form, verifies resume upload, and pauses before submit', async () => {
    const runner = new TaskRunner(config, browserManager);
    const outcome = await runner.run(buildRequest('/simple', { execution_mode: 'ASSISTED' }));
    expect(outcome.httpStatus).toBe(200);
    expect(outcome.result.status).toBe('PAUSED_ASSISTED');
    expect(outcome.result.ats_detected).toBe('greenhouse');
    expect(outcome.result.submitted).toBe(false);
    expect(outcome.result.resume_uploaded).toBe(true);
    expect(outcome.result.uploaded_filename_verified).toBe('backend_resume.pdf');
    expect(outcome.result.filled_fields).toEqual(
      expect.arrayContaining(['first_name', 'last_name', 'email'])
    );
    expect(outcome.result.screenshot_paths.length).toBe(1);
    expect(submitCalls).toBe(0);
  }, 20_000);

  it('AUTO mode executes multi-step form with dropdown + file upload, confirms submission, and blocks duplicate idempotency_key', async () => {
    const sharedKeys = new Set<string>();
    const runner = new TaskRunner(config, browserManager, { executedAutoKeys: sharedKeys });
    const req = buildRequest('/multi-step', {
      execution_mode: 'AUTO',
      submission_authorization: validAuth(),
    });

    const first = await runner.run(req);
    expect(first.httpStatus).toBe(200);
    expect(first.result.status).toBe('COMPLETED');
    expect(first.result.submitted).toBe(true);
    expect(first.result.resume_uploaded).toBe(true);
    expect(first.result.confirmation_ref).toBe('CONF-88421');
    expect(first.result.confirmation_evidence?.confirmation_text).toMatch(/Thank you for applying/i);
    expect(first.result.filled_fields).toEqual(
      expect.arrayContaining(['full_name', 'email', 'graduation_year', 'university', 'answer:why_company'])
    );
    expect(submitCalls).toBe(1);

    // Duplicate delivery with same idempotency_key must NOT submit again
    const duplicate = await runner.run({ ...req, task_id: crypto.randomUUID() });
    expect(duplicate.result.status).toBe('NEEDS_INTERVENTION');
    expect(duplicate.result.submitted).toBe(false);
    expect(duplicate.result.error).toMatch(/Duplicate AUTO execution blocked/i);
    expect(submitCalls).toBe(1);
  }, 20_000);

  it('stops on unknown required fields without guessing or submitting', async () => {
    const runner = new TaskRunner(config, browserManager);
    const outcome = await runner.run(
      buildRequest('/unknown-required', {
        execution_mode: 'AUTO',
        submission_authorization: validAuth(),
      })
    );
    expect(outcome.result.status).toBe('NEEDS_INTERVENTION');
    expect(outcome.result.intervention_reason).toBe('UNKNOWN_REQUIRED_FIELD');
    expect(outcome.result.unknown_fields).toEqual([
      { field_label: 'Security Clearance Level', field_type: 'text', required: true },
    ]);
    expect(outcome.result.submitted).toBe(false);
    expect(submitCalls).toBe(0);
  }, 20_000);

  it('stops on legal declaration checkboxes without auto-checking', async () => {
    const runner = new TaskRunner(config, browserManager);
    const outcome = await runner.run(
      buildRequest('/legal-checkbox', {
        execution_mode: 'AUTO',
        submission_authorization: validAuth(),
      })
    );
    expect(outcome.result.status).toBe('NEEDS_INTERVENTION');
    expect(outcome.result.intervention_reason).toBe('LEGAL_DECLARATION');
    expect(outcome.result.submitted).toBe(false);
    expect(submitCalls).toBe(0);
  }, 20_000);

  it('stops immediately on CAPTCHA detection', async () => {
    const runner = new TaskRunner(config, browserManager);
    const outcome = await runner.run(
      buildRequest('/captcha', {
        execution_mode: 'AUTO',
        submission_authorization: validAuth(),
      })
    );
    expect(outcome.result.status).toBe('NEEDS_INTERVENTION');
    expect(outcome.result.intervention_reason).toBe('CAPTCHA_DETECTED');
    expect(outcome.result.submitted).toBe(false);
    expect(submitCalls).toBe(0);
  }, 20_000);

  it('blocks unexpected redirects to non-allowlisted hosts', async () => {
    const runner = new TaskRunner(config, browserManager);
    const outcome = await runner.run(buildRequest('/redirect-outside'));
    expect(outcome.result.status).toBe('NEEDS_INTERVENTION');
    expect(outcome.result.intervention_reason).toBe('UNEXPECTED_REDIRECT');
    expect(outcome.result.submitted).toBe(false);
  }, 20_000);

  it('never retries submission on timeout without confirmation evidence', async () => {
    const runner = new TaskRunner(config, browserManager, { submitTimeoutMs: 400 });
    const outcome = await runner.run(
      buildRequest('/timeout-form', {
        execution_mode: 'AUTO',
        submission_authorization: validAuth(),
      })
    );
    expect(outcome.result.status).toBe('NEEDS_INTERVENTION');
    expect(outcome.result.submitted).toBe(false);
    expect(outcome.result.error).toMatch(/SUBMIT_TIMEOUT_NO_CONFIRMATION|SUBMIT_UNCONFIRMED/i);
    expect(submitCalls).toBe(1);
  }, 20_000);

  it('serves /healthz and authenticates /v1/tasks/execute via HTTP', async () => {
    const runner = new TaskRunner(config, browserManager);
    const server = createWorkerServer(config, browserManager, runner);
    await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', () => resolve()));
    const addr = server.address() as { port: number };
    const apiBase = `http://127.0.0.1:${addr.port}`;

    try {
      const healthResp = await fetch(`${apiBase}/healthz`);
      expect(healthResp.status).toBe(200);
      const healthBody = (await healthResp.json()) as { status: string };
      expect(healthBody.status).toBe('ok');

      const unauthResp = await fetch(`${apiBase}/v1/tasks/execute`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(buildRequest('/simple')),
      });
      expect(unauthResp.status).toBe(401);

      const missingAutoAuthPayload = JSON.stringify(
        buildRequest('/simple', { execution_mode: 'AUTO', submission_authorization: null })
      );
      const ts = String(Math.floor(Date.now() / 1000));
      const sig = crypto
        .createHmac('sha256', config.authSecret)
        .update(`${ts}.${missingAutoAuthPayload}`)
        .digest('hex');

      const authRequiredResp = await fetch(`${apiBase}/v1/tasks/execute`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-Worker-Signature': `sha256=${sig}`,
          'X-Worker-Timestamp': ts,
        },
        body: missingAutoAuthPayload,
      });
      expect(authRequiredResp.status).toBe(403);
      const authRequiredJson = (await authRequiredResp.json()) as BrowserTaskResult;
      expect(authRequiredJson.error).toMatch(/AUTHORIZATION_REQUIRED/);

      const okResp = await fetch(`${apiBase}/v1/tasks/execute`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-Worker-Auth': config.authSecret,
        },
        body: JSON.stringify(buildRequest('/simple', { execution_mode: 'ASSISTED' })),
      });
      expect(okResp.status).toBe(200);
      const okJson = (await okResp.json()) as BrowserTaskResult;
      expect(okJson.status).toBe('PAUSED_ASSISTED');
      expect(okJson.submitted).toBe(false);
    } finally {
      await new Promise<void>((resolve) => server.close(() => resolve()));
    }
  }, 20_000);
});
