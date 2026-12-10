import { ATSAdapterRegistry } from './adapters/registry.js';
import type { BrowserManager } from './browserManager.js';
import { BlockedRedirectError, BrowserSession } from './browserSession.js';
import type { WorkerConfig } from './config.js';
import { ConfirmationVerifier } from './confirmationVerifier.js';
import { DomainValidator } from './domainValidator.js';
import { FieldMapper } from './fieldMapper.js';
import { FormDetector } from './formDetector.js';
import { FormValidator } from './formValidator.js';
import { ExecutionLogger } from './logger.js';
import { ResumeUploader } from './resumeUploader.js';
import { ScreenshotManager } from './screenshotManager.js';
import { SubmissionExecutor } from './submissionExecutor.js';
import type { BrowserTaskRequest, BrowserTaskResult } from './types.js';
import { validateTaskRequest } from './validator.js';

export interface TaskRunOutcome {
  httpStatus: number;
  result: BrowserTaskResult;
}

export class TaskRunner {
  private readonly domainValidator: DomainValidator;
  private readonly adapterRegistry: ATSAdapterRegistry;
  private readonly executor: SubmissionExecutor;

  constructor(
    private readonly config: WorkerConfig,
    private readonly browserManager: BrowserManager,
    options?: {
      domainValidator?: DomainValidator;
      executedAutoKeys?: Set<string>;
      submitTimeoutMs?: number;
    }
  ) {
    this.domainValidator =
      options?.domainValidator ?? new DomainValidator(config.allowLocalTestFixtures);
    this.adapterRegistry = new ATSAdapterRegistry();
    this.executor = new SubmissionExecutor({
      formDetector: new FormDetector(),
      fieldMapper: new FieldMapper(),
      resumeUploader: new ResumeUploader(config.resumeStorageDir),
      formValidator: new FormValidator(),
      confirmationVerifier: new ConfirmationVerifier(),
      screenshotManager: new ScreenshotManager(config.screenshotStorageDir),
      executedAutoKeys: options?.executedAutoKeys ?? new Set<string>(),
      submitTimeoutMs: options?.submitTimeoutMs,
    });
  }

  async run(rawPayload: unknown, now: Date = new Date()): Promise<TaskRunOutcome> {
    const startedAtMs = Date.now();
    const fallbackIds = extractFallbackIds(rawPayload);
    const sensitiveValues = collectSensitiveValues(rawPayload, this.config.authSecret);
    const logger = new ExecutionLogger(fallbackIds.task_id, sensitiveValues);

    const validation = validateTaskRequest(rawPayload, now);
    if (!validation.valid || !validation.request) {
      const status =
        validation.code === 'EXPIRED'
          ? 'EXPIRED'
          : validation.code === 'AUTHORIZATION_REQUIRED'
            ? 'NEEDS_INTERVENTION'
            : 'FAILED';
      const prefix = validation.code ?? 'INVALID_TASK';
      const msg = `${prefix}: ${validation.reason ?? 'Invalid task request'}`;
      logger.warn('validate_request', msg);

      return {
        httpStatus: validation.code === 'AUTHORIZATION_REQUIRED' ? 403 : 400,
        result: emptyResult(fallbackIds.task_id, fallbackIds.application_id, status, msg, logger, startedAtMs),
      };
    }

    const request = validation.request;
    const domainVerdict = await this.domainValidator.validateUrl(
      request.official_application_url,
      request.allowed_domains
    );
    if (!domainVerdict.valid) {
      const msg = `INVALID_TASK: ${domainVerdict.reason ?? 'URL failed DomainValidator'}`;
      logger.warn('domain_validator', msg);
      return {
        httpStatus: 400,
        result: emptyResult(request.task_id, request.application_id, 'FAILED', msg, logger, startedAtMs),
      };
    }

    const session = new BrowserSession(
      () => this.browserManager.newIsolatedContext(),
      this.domainValidator,
      request.allowed_domains,
      logger,
      this.config.taskTimeoutMs
    );

    try {
      const page = await session.open(request.official_application_url);
      const adapter = await this.adapterRegistry.resolve(page.url(), page);
      logger.info('ats_detect', `Detected ATS adapter: ${adapter.atsType}`);

      const result = await this.executor.execute(request, session, adapter, logger, startedAtMs);
      return { httpStatus: 200, result };
    } catch (err) {
      if (err instanceof BlockedRedirectError) {
        logger.warn('redirect_guard', err.message);
        const result = emptyResult(
          request.task_id,
          request.application_id,
          'NEEDS_INTERVENTION',
          err.message,
          logger,
          startedAtMs
        );
        result.intervention_reason = 'UNEXPECTED_REDIRECT';
        return { httpStatus: 200, result };
      }

      const msg = err instanceof Error ? err.message : String(err);
      logger.error('execute_error', msg);
      return {
        httpStatus: 500,
        result: emptyResult(request.task_id, request.application_id, 'FAILED', msg, logger, startedAtMs),
      };
    } finally {
      await session.close();
    }
  }
}

function emptyResult(
  taskId: string,
  applicationId: string,
  status: BrowserTaskResult['status'],
  error: string,
  logger: ExecutionLogger,
  startedAtMs: number
): BrowserTaskResult {
  return {
    task_id: taskId,
    application_id: applicationId,
    status,
    intervention_reason: null,
    ats_detected: 'generic',
    filled_fields: [],
    unknown_fields: [],
    resume_uploaded: false,
    uploaded_filename_verified: '',
    submitted: false,
    confirmation_ref: null,
    confirmation_evidence: null,
    screenshot_paths: [],
    logs: logger.getEntries(),
    error,
    duration_ms: Math.max(0, Date.now() - startedAtMs),
  };
}

function extractFallbackIds(raw: unknown): { task_id: string; application_id: string } {
  if (!raw || typeof raw !== 'object') {
    return { task_id: 'unknown', application_id: 'unknown' };
  }
  const obj = raw as Record<string, unknown>;
  return {
    task_id: typeof obj.task_id === 'string' && obj.task_id ? obj.task_id : 'unknown',
    application_id:
      typeof obj.application_id === 'string' && obj.application_id ? obj.application_id : 'unknown',
  };
}

function collectSensitiveValues(raw: unknown, authSecret: string): string[] {
  const secrets: string[] = [];
  if (authSecret) secrets.push(authSecret);
  if (!raw || typeof raw !== 'object') return secrets;
  const obj = raw as Partial<BrowserTaskRequest>;
  if (obj.submission_authorization?.token) {
    secrets.push(obj.submission_authorization.token);
  }
  if (obj.candidate_fields && typeof obj.candidate_fields === 'object') {
    for (const val of Object.values(obj.candidate_fields)) {
      if (typeof val === 'string' && val.length >= 4) secrets.push(val);
    }
  }
  if (Array.isArray(obj.approved_answers)) {
    for (const ans of obj.approved_answers) {
      if (ans && typeof ans.answer_text === 'string' && ans.answer_text.length >= 6) {
        secrets.push(ans.answer_text);
      }
    }
  }
  return secrets;
}
