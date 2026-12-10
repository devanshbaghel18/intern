import type { BrowserTaskRequest, ExecutionMode, QuestionClassification } from './types.js';

const VALID_MODES = new Set<ExecutionMode>(['MONITOR', 'ASSISTED', 'AUTO']);
const VALID_CLASSIFICATIONS = new Set<QuestionClassification>([
  'KNOWN',
  'APPROVED',
  'DRAFT',
  'UNKNOWN',
  'SENSITIVE',
  'LEGAL',
  'MANUAL',
]);

export interface RequestValidationResult {
  valid: boolean;
  code?: 'INVALID_TASK' | 'EXPIRED' | 'AUTHORIZATION_REQUIRED';
  reason?: string;
  request?: BrowserTaskRequest;
}

export function validateTaskRequest(
  raw: unknown,
  now: Date = new Date()
): RequestValidationResult {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) {
    return { valid: false, code: 'INVALID_TASK', reason: 'Request body must be a JSON object' };
  }

  const obj = raw as Record<string, unknown>;

  const requiredStrings: Array<[string, unknown]> = [
    ['task_id', obj.task_id],
    ['application_id', obj.application_id],
    ['idempotency_key', obj.idempotency_key],
    ['expected_company', obj.expected_company],
    ['position', obj.position],
    ['official_application_url', obj.official_application_url],
    ['expires_at', obj.expires_at],
  ];

  for (const [field, val] of requiredStrings) {
    if (typeof val !== 'string' || val.trim().length === 0) {
      return {
        valid: false,
        code: 'INVALID_TASK',
        reason: `Missing or empty required field: ${field}`,
      };
    }
  }

  if (typeof obj.execution_mode !== 'string' || !VALID_MODES.has(obj.execution_mode as ExecutionMode)) {
    return {
      valid: false,
      code: 'INVALID_TASK',
      reason: 'execution_mode must be MONITOR, ASSISTED, or AUTO',
    };
  }

  const expiresAtMs = Date.parse(obj.expires_at as string);
  if (!Number.isFinite(expiresAtMs)) {
    return {
      valid: false,
      code: 'INVALID_TASK',
      reason: 'expires_at must be a valid ISO-8601 timestamp',
    };
  }
  if (expiresAtMs <= now.getTime()) {
    return {
      valid: false,
      code: 'EXPIRED',
      reason: 'Task expires_at is in the past',
    };
  }

  if (obj.allowed_domains !== undefined && !Array.isArray(obj.allowed_domains)) {
    return { valid: false, code: 'INVALID_TASK', reason: 'allowed_domains must be an array' };
  }
  const allowedDomains = ((obj.allowed_domains as unknown[]) ?? []).filter(
    (d): d is string => typeof d === 'string' && d.trim().length > 0
  );

  if (
    obj.candidate_fields !== undefined &&
    (typeof obj.candidate_fields !== 'object' || obj.candidate_fields === null || Array.isArray(obj.candidate_fields))
  ) {
    return { valid: false, code: 'INVALID_TASK', reason: 'candidate_fields must be a string map' };
  }
  const candidateFields: Record<string, string> = {};
  if (obj.candidate_fields && typeof obj.candidate_fields === 'object') {
    for (const [k, v] of Object.entries(obj.candidate_fields as Record<string, unknown>)) {
      if (typeof v === 'string') {
        candidateFields[k] = v;
      }
    }
  }

  if (obj.approved_answers !== undefined && !Array.isArray(obj.approved_answers)) {
    return { valid: false, code: 'INVALID_TASK', reason: 'approved_answers must be an array' };
  }
  const approvedAnswers = [];
  for (const item of (obj.approved_answers as unknown[]) ?? []) {
    if (!item || typeof item !== 'object') {
      return { valid: false, code: 'INVALID_TASK', reason: 'Invalid approved_answers entry' };
    }
    const ans = item as Record<string, unknown>;
    if (
      typeof ans.question_key !== 'string' ||
      typeof ans.question_text !== 'string' ||
      typeof ans.answer_text !== 'string' ||
      typeof ans.classification !== 'string' ||
      !VALID_CLASSIFICATIONS.has(ans.classification as QuestionClassification)
    ) {
      return { valid: false, code: 'INVALID_TASK', reason: 'Malformed approved_answers entry' };
    }
    approvedAnswers.push({
      question_key: ans.question_key,
      question_text: ans.question_text,
      answer_text: ans.answer_text,
      classification: ans.classification as QuestionClassification,
    });
  }

  const mode = obj.execution_mode as ExecutionMode;

  let resume = {
    resume_version_id: '',
    file_name: '',
    file_path: '',
    sha256_hash: '',
  };
  if (obj.resume && typeof obj.resume === 'object' && !Array.isArray(obj.resume)) {
    const r = obj.resume as Record<string, unknown>;
    resume = {
      resume_version_id: typeof r.resume_version_id === 'string' ? r.resume_version_id : '',
      file_name: typeof r.file_name === 'string' ? r.file_name : '',
      file_path: typeof r.file_path === 'string' ? r.file_path : '',
      sha256_hash: typeof r.sha256_hash === 'string' ? r.sha256_hash : '',
    };
  } else if (mode !== 'MONITOR') {
    return { valid: false, code: 'INVALID_TASK', reason: 'resume metadata is required for ASSISTED/AUTO mode' };
  }

  let submissionAuth: BrowserTaskRequest['submission_authorization'] = null;
  if (obj.submission_authorization && typeof obj.submission_authorization === 'object') {
    const sa = obj.submission_authorization as Record<string, unknown>;
    if (
      typeof sa.authorization_id === 'string' &&
      sa.authorization_id.trim() &&
      typeof sa.token === 'string' &&
      sa.token.trim() &&
      typeof sa.expires_at === 'string'
    ) {
      submissionAuth = {
        authorization_id: sa.authorization_id,
        token: sa.token,
        expires_at: sa.expires_at,
      };
    }
  }

  if (mode === 'AUTO') {
    if (!submissionAuth) {
      return {
        valid: false,
        code: 'AUTHORIZATION_REQUIRED',
        reason: 'AUTO mode requires a valid submission_authorization',
      };
    }
    const authExpMs = Date.parse(submissionAuth.expires_at);
    if (!Number.isFinite(authExpMs) || authExpMs <= now.getTime()) {
      return {
        valid: false,
        code: 'AUTHORIZATION_REQUIRED',
        reason: 'submission_authorization is expired or has invalid expires_at',
      };
    }
  }

  return {
    valid: true,
    request: {
      task_id: obj.task_id as string,
      application_id: obj.application_id as string,
      idempotency_key: obj.idempotency_key as string,
      expected_company: obj.expected_company as string,
      position: obj.position as string,
      official_application_url: obj.official_application_url as string,
      allowed_domains: allowedDomains,
      execution_mode: mode,
      expires_at: obj.expires_at as string,
      candidate_fields: candidateFields,
      approved_answers: approvedAnswers,
      resume,
      submission_authorization: submissionAuth,
    },
  };
}
