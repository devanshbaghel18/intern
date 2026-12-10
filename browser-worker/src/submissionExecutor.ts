import type { Page } from 'playwright';
import type { ATSAdapter } from './adapters/types.js';
import type { BrowserSession } from './browserSession.js';
import { ConfirmationVerifier } from './confirmationVerifier.js';
import { FieldMapper } from './fieldMapper.js';
import { FormDetector } from './formDetector.js';
import { FormValidator } from './formValidator.js';
import type { ExecutionLogger } from './logger.js';
import { ResumeUploader } from './resumeUploader.js';
import type { ScreenshotManager } from './screenshotManager.js';
import type {
  ATSType,
  BrowserTaskRequest,
  BrowserTaskResult,
  MappedAction,
  UnknownField,
} from './types.js';

const MAX_FORM_STEPS = 8;

export interface ExecutorDependencies {
  formDetector: FormDetector;
  fieldMapper: FieldMapper;
  resumeUploader: ResumeUploader;
  formValidator: FormValidator;
  confirmationVerifier: ConfirmationVerifier;
  screenshotManager: ScreenshotManager;
  executedAutoKeys: Set<string>;
  submitTimeoutMs?: number;
}

export class SubmissionExecutor {
  private readonly submitTimeoutMs: number;

  constructor(private readonly deps: ExecutorDependencies) {
    this.submitTimeoutMs = deps.submitTimeoutMs ?? 15_000;
  }

  async execute(
    request: BrowserTaskRequest,
    session: BrowserSession,
    adapter: ATSAdapter,
    logger: ExecutionLogger,
    startedAtMs: number
  ): Promise<BrowserTaskResult> {
    const page = session.getPage();
    const screenshotPaths: string[] = [];
    const filledFields: string[] = [];
    let resumeUploaded = false;
    let uploadedFilenameVerified = '';

    const stopAtStart = await session.detectStopConditions();
    if (stopAtStart) {
      logger.warn('stop_condition', stopAtStart.detail);
      await this.tryCapture(page, request.task_id, 'intervention', screenshotPaths, logger);
      return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
        status: 'NEEDS_INTERVENTION',
        intervention_reason: stopAtStart.reason,
        filled_fields: filledFields,
        unknown_fields: [],
        resume_uploaded: false,
        uploaded_filename_verified: '',
        submitted: false,
        screenshot_paths: screenshotPaths,
        error: stopAtStart.detail,
      });
    }

    if (request.execution_mode === 'MONITOR') {
      logger.info('monitor', 'Posting accessible and verified open in MONITOR mode');
      await this.tryCapture(page, request.task_id, 'monitor', screenshotPaths, logger);
      return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
        status: 'COMPLETED',
        intervention_reason: null,
        filled_fields: [],
        unknown_fields: [],
        resume_uploaded: false,
        uploaded_filename_verified: '',
        submitted: false,
        screenshot_paths: screenshotPaths,
        error: null,
      });
    }

    let stepUnknownFields: UnknownField[] = [];

    for (let step = 1; step <= MAX_FORM_STEPS; step += 1) {
      const stopCheck = await session.detectStopConditions();
      if (stopCheck) {
        logger.warn('stop_condition', stopCheck.detail);
        await this.tryCapture(page, request.task_id, `intervention-step-${step}`, screenshotPaths, logger);
        return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
          status: 'NEEDS_INTERVENTION',
          intervention_reason: stopCheck.reason,
          filled_fields: filledFields,
          unknown_fields: stepUnknownFields,
          resume_uploaded: resumeUploaded,
          uploaded_filename_verified: uploadedFilenameVerified,
          submitted: false,
          screenshot_paths: screenshotPaths,
          error: stopCheck.detail,
        });
      }

      const detected = await this.deps.formDetector.detect(page, adapter);
      if (step === 1 && !detected.hasForm && detected.fields.length === 0 && !detected.hasFileInput) {
        logger.warn('form_detect', 'No supported application form detected on target page');
        await this.tryCapture(page, request.task_id, 'unsupported-form', screenshotPaths, logger);
        return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
          status: 'NEEDS_INTERVENTION',
          intervention_reason: 'UNSUPPORTED_FORM',
          filled_fields: filledFields,
          unknown_fields: [],
          resume_uploaded: false,
          uploaded_filename_verified: '',
          submitted: false,
          screenshot_paths: screenshotPaths,
          error: 'No supported application form detected',
        });
      }

      const plan = this.deps.fieldMapper.plan(
        detected.fields,
        request.candidate_fields,
        request.approved_answers,
        adapter
      );

      await this.applyActions(page, plan.actions, filledFields, logger);

      if (detected.hasFileInput && !resumeUploaded) {
        const uploadRes = await this.deps.resumeUploader.uploadAndVerify(page, request.resume, logger);
        if (uploadRes.error) {
          logger.error('resume_upload', uploadRes.error);
          await this.tryCapture(page, request.task_id, 'resume-upload-error', screenshotPaths, logger);
          return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
            status: 'FAILED',
            intervention_reason: null,
            filled_fields: filledFields,
            unknown_fields: plan.unknownRequiredFields,
            resume_uploaded: false,
            uploaded_filename_verified: '',
            submitted: false,
            screenshot_paths: screenshotPaths,
            error: uploadRes.error,
          });
        }
        if (uploadRes.uploaded) {
          resumeUploaded = true;
          uploadedFilenameVerified = uploadRes.verifiedFilename;
        }
      }

      if (plan.legalDeclarations.length > 0) {
        stepUnknownFields = [...plan.legalDeclarations, ...plan.unknownRequiredFields];
        const msg = `Legal/sensitive declaration requires human review: ${plan.legalDeclarations
          .map((f) => f.field_label)
          .join(', ')}`;
        logger.warn('legal_declaration', msg);
        await this.tryCapture(page, request.task_id, `legal-step-${step}`, screenshotPaths, logger);
        return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
          status: 'NEEDS_INTERVENTION',
          intervention_reason: 'LEGAL_DECLARATION',
          filled_fields: filledFields,
          unknown_fields: stepUnknownFields,
          resume_uploaded: resumeUploaded,
          uploaded_filename_verified: uploadedFilenameVerified,
          submitted: false,
          screenshot_paths: screenshotPaths,
          error: msg,
        });
      }

      if (plan.unknownRequiredFields.length > 0) {
        stepUnknownFields = plan.unknownRequiredFields;
        const msg = `Unknown required field(s) encountered: ${plan.unknownRequiredFields
          .map((f) => f.field_label)
          .join(', ')}`;
        logger.warn('unknown_required_field', msg);
        await this.tryCapture(page, request.task_id, `unknown-step-${step}`, screenshotPaths, logger);
        return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
          status: 'NEEDS_INTERVENTION',
          intervention_reason: 'UNKNOWN_REQUIRED_FIELD',
          filled_fields: filledFields,
          unknown_fields: stepUnknownFields,
          resume_uploaded: resumeUploaded,
          uploaded_filename_verified: uploadedFilenameVerified,
          submitted: false,
          screenshot_paths: screenshotPaths,
          error: msg,
        });
      }

      const validation = await this.deps.formValidator.validateStep(
        page,
        plan,
        detected.hasFileInput,
        resumeUploaded
      );
      if (!validation.valid) {
        logger.warn('form_validate', validation.reason ?? 'Form step validation failed');
        await this.tryCapture(page, request.task_id, `validation-fail-${step}`, screenshotPaths, logger);
        return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
          status: 'NEEDS_INTERVENTION',
          intervention_reason: 'UNSUPPORTED_FORM',
          filled_fields: filledFields,
          unknown_fields: [],
          resume_uploaded: resumeUploaded,
          uploaded_filename_verified: uploadedFilenameVerified,
          submitted: false,
          screenshot_paths: screenshotPaths,
          error: validation.reason ?? 'Form validation failed',
        });
      }

      const nextBtn = await this.deps.formDetector.findVisibleButton(
        page,
        adapter.getNextButtonSelectors()
      );
      if (nextBtn) {
        logger.info('multi_step', `Advancing form step ${step} -> ${step + 1}`);
        await nextBtn.click();
        await page.waitForTimeout(150);
        const urlOk = await session.verifyCurrentUrlAllowed();
        if (!urlOk.valid) {
          await this.tryCapture(page, request.task_id, 'redirect-blocked', screenshotPaths, logger);
          return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
            status: 'NEEDS_INTERVENTION',
            intervention_reason: 'UNEXPECTED_REDIRECT',
            filled_fields: filledFields,
            unknown_fields: [],
            resume_uploaded: resumeUploaded,
            uploaded_filename_verified: uploadedFilenameVerified,
            submitted: false,
            screenshot_paths: screenshotPaths,
            error: urlOk.reason ?? 'Unexpected redirect after step transition',
          });
        }
        continue;
      }

      break;
    }

    if (request.execution_mode === 'ASSISTED') {
      logger.info('assisted_pause', 'Filled approved fields and paused before final submit');
      await this.tryCapture(page, request.task_id, 'paused-assisted', screenshotPaths, logger);
      return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
        status: 'PAUSED_ASSISTED',
        intervention_reason: null,
        filled_fields: filledFields,
        unknown_fields: [],
        resume_uploaded: resumeUploaded,
        uploaded_filename_verified: uploadedFilenameVerified,
        submitted: false,
        screenshot_paths: screenshotPaths,
        error: null,
      });
    }

    // AUTO mode: re-check unexpired authorization and single-attempt idempotency guard
    const auth = request.submission_authorization;
    if (!auth || !auth.token || Date.parse(auth.expires_at) <= Date.now()) {
      const msg = 'AUTHORIZATION_REQUIRED: valid unexpired submission_authorization missing before submit';
      logger.error('auth_check', msg);
      await this.tryCapture(page, request.task_id, 'auth-required', screenshotPaths, logger);
      return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
        status: 'NEEDS_INTERVENTION',
        intervention_reason: null,
        filled_fields: filledFields,
        unknown_fields: [],
        resume_uploaded: resumeUploaded,
        uploaded_filename_verified: uploadedFilenameVerified,
        submitted: false,
        screenshot_paths: screenshotPaths,
        error: msg,
      });
    }

    if (this.deps.executedAutoKeys.has(request.idempotency_key)) {
      const msg = `Duplicate AUTO execution blocked for idempotency_key "${request.idempotency_key}"`;
      logger.warn('idempotency_guard', msg);
      return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
        status: 'NEEDS_INTERVENTION',
        intervention_reason: null,
        filled_fields: filledFields,
        unknown_fields: [],
        resume_uploaded: resumeUploaded,
        uploaded_filename_verified: uploadedFilenameVerified,
        submitted: false,
        screenshot_paths: screenshotPaths,
        error: msg,
      });
    }

    const submitBtn = await this.deps.formDetector.findVisibleButton(
      page,
      adapter.getSubmitButtonSelectors()
    );
    if (!submitBtn) {
      const msg = 'Submit button not found for AUTO submission';
      logger.warn('submit', msg);
      await this.tryCapture(page, request.task_id, 'no-submit-btn', screenshotPaths, logger);
      return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
        status: 'NEEDS_INTERVENTION',
        intervention_reason: 'UNSUPPORTED_FORM',
        filled_fields: filledFields,
        unknown_fields: [],
        resume_uploaded: resumeUploaded,
        uploaded_filename_verified: uploadedFilenameVerified,
        submitted: false,
        screenshot_paths: screenshotPaths,
        error: msg,
      });
    }

    // Mark idempotency key BEFORE clicking submit so timeout never triggers a duplicate submission.
    this.deps.executedAutoKeys.add(request.idempotency_key);
    logger.info('submit', 'Clicking final submit button once in AUTO mode');

    try {
      await submitBtn.click({ timeout: this.submitTimeoutMs });
      await Promise.any([
        page.waitForNavigation({ waitUntil: 'domcontentloaded', timeout: this.submitTimeoutMs }),
        page.waitForFunction(
          () =>
            /\b(application\s+(?:has\s+been\s+)?submitted|thank\s+you\s+for\s+(?:your\s+)?applying|we\s+(?:have\s+)?received\s+your\s+application|application\s+received|successfully\s+submitted)\b/i.test(
              document.body?.innerText || ''
            ),
          undefined,
          { timeout: this.submitTimeoutMs }
        ),
      ]).catch(() => null);
      await page.waitForTimeout(100);
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      logger.warn('submit_timeout', `Submission click/navigation timed out; automatic retry disabled: ${msg}`);
      await this.tryCapture(page, request.task_id, 'submit-timeout', screenshotPaths, logger);
      return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
        status: 'NEEDS_INTERVENTION',
        intervention_reason: null,
        filled_fields: filledFields,
        unknown_fields: [],
        resume_uploaded: resumeUploaded,
        uploaded_filename_verified: uploadedFilenameVerified,
        submitted: false,
        screenshot_paths: screenshotPaths,
        error: `SUBMIT_TIMEOUT_NO_CONFIRMATION: ${msg}`,
      });
    }

    const redirectCheck = await session.verifyCurrentUrlAllowed();
    if (!redirectCheck.valid) {
      await this.tryCapture(page, request.task_id, 'post-submit-redirect-blocked', screenshotPaths, logger);
      return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
        status: 'NEEDS_INTERVENTION',
        intervention_reason: 'UNEXPECTED_REDIRECT',
        filled_fields: filledFields,
        unknown_fields: [],
        resume_uploaded: resumeUploaded,
        uploaded_filename_verified: uploadedFilenameVerified,
        submitted: false,
        screenshot_paths: screenshotPaths,
        error: redirectCheck.reason ?? 'Unexpected redirect after submit',
      });
    }

    const confirmation = await this.deps.confirmationVerifier.verify(page, adapter);
    await this.tryCapture(page, request.task_id, 'post-submit', screenshotPaths, logger);

    if (!confirmation.confirmed) {
      const msg = 'SUBMIT_UNCONFIRMED: confirmation evidence not detected after submit';
      logger.warn('confirm_verify', msg);
      return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
        status: 'NEEDS_INTERVENTION',
        intervention_reason: null,
        filled_fields: filledFields,
        unknown_fields: [],
        resume_uploaded: resumeUploaded,
        uploaded_filename_verified: uploadedFilenameVerified,
        submitted: false,
        confirmation_ref: null,
        confirmation_evidence: confirmation.evidence,
        screenshot_paths: screenshotPaths,
        error: msg,
      });
    }

    logger.info('confirm_verify', 'Application submission confirmed with DOM/URL evidence');
    return this.buildResult(request, adapter.atsType, startedAtMs, logger, {
      status: 'COMPLETED',
      intervention_reason: null,
      filled_fields: filledFields,
      unknown_fields: [],
      resume_uploaded: resumeUploaded,
      uploaded_filename_verified: uploadedFilenameVerified,
      submitted: true,
      confirmation_ref: confirmation.confirmationRef,
      confirmation_evidence: confirmation.evidence,
      screenshot_paths: screenshotPaths,
      error: null,
    });
  }

  private async applyActions(
    page: Page,
    actions: MappedAction[],
    filledFields: string[],
    logger: ExecutionLogger
  ): Promise<void> {
    for (const action of actions) {
      const loc = page.locator(action.field.selector).first();
      if (action.field.tag === 'select') {
        await loc.selectOption(action.value);
      } else if (action.field.type === 'checkbox') {
        if (action.value === 'true') {
          await loc.check();
        } else {
          await loc.uncheck();
        }
      } else {
        await loc.fill(action.value);
      }
      if (!filledFields.includes(action.sourceKey)) {
        filledFields.push(action.sourceKey);
      }
    }
    if (actions.length > 0) {
      logger.info('fill_fields', `Filled ${actions.length} approved field(s)`);
    }
  }

  private async tryCapture(
    page: Page,
    taskId: string,
    label: string,
    screenshotPaths: string[],
    logger: ExecutionLogger
  ): Promise<void> {
    try {
      const saved = await this.deps.screenshotManager.capture(page, taskId, label);
      screenshotPaths.push(saved);
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      logger.warn('screenshot', `Failed to capture screenshot: ${msg}`);
    }
  }

  private buildResult(
    request: BrowserTaskRequest,
    ats: ATSType,
    startedAtMs: number,
    logger: ExecutionLogger,
    partial: Omit<
      BrowserTaskResult,
      | 'task_id'
      | 'application_id'
      | 'ats_detected'
      | 'logs'
      | 'duration_ms'
      | 'confirmation_ref'
      | 'confirmation_evidence'
    > & {
      confirmation_ref?: string | null;
      confirmation_evidence?: BrowserTaskResult['confirmation_evidence'];
    }
  ): BrowserTaskResult {
    return {
      task_id: request.task_id,
      application_id: request.application_id,
      status: partial.status,
      intervention_reason: partial.intervention_reason,
      ats_detected: ats,
      filled_fields: partial.filled_fields,
      unknown_fields: partial.unknown_fields,
      resume_uploaded: partial.resume_uploaded,
      uploaded_filename_verified: partial.uploaded_filename_verified,
      submitted: partial.submitted,
      confirmation_ref: partial.confirmation_ref ?? null,
      confirmation_evidence: partial.confirmation_evidence ?? null,
      screenshot_paths: partial.screenshot_paths,
      logs: logger.getEntries(),
      error: partial.error,
      duration_ms: Math.max(0, Date.now() - startedAtMs),
    };
  }
}
