export type ExecutionMode = 'MONITOR' | 'ASSISTED' | 'AUTO';

export type BrowserTaskStatus =
  | 'PAUSED_ASSISTED'
  | 'COMPLETED'
  | 'NEEDS_INTERVENTION'
  | 'FAILED'
  | 'EXPIRED';

export type InterventionReason =
  | 'CAPTCHA_DETECTED'
  | 'MFA_REQUIRED'
  | 'LOGIN_REQUIRED'
  | 'BOT_DETECTION'
  | 'UNKNOWN_REQUIRED_FIELD'
  | 'LEGAL_DECLARATION'
  | 'UNEXPECTED_REDIRECT'
  | 'UNSUPPORTED_FORM'
  | 'PAYMENT_REQUEST';

export type ATSType = 'greenhouse' | 'lever' | 'ashby' | 'generic';

export type QuestionClassification =
  | 'KNOWN'
  | 'APPROVED'
  | 'DRAFT'
  | 'UNKNOWN'
  | 'SENSITIVE'
  | 'LEGAL'
  | 'MANUAL';

export interface BrowserApprovedAnswer {
  question_key: string;
  question_text: string;
  answer_text: string;
  classification: QuestionClassification;
}

export interface BrowserResumeRef {
  resume_version_id: string;
  file_name: string;
  file_path: string;
  sha256_hash: string;
}

export interface BrowserSubmissionAuth {
  authorization_id: string;
  token: string;
  expires_at: string;
}

export interface BrowserTaskRequest {
  task_id: string;
  application_id: string;
  idempotency_key: string;
  expected_company: string;
  position: string;
  official_application_url: string;
  allowed_domains: string[];
  execution_mode: ExecutionMode;
  expires_at: string;
  candidate_fields: Record<string, string>;
  approved_answers: BrowserApprovedAnswer[];
  resume: BrowserResumeRef;
  submission_authorization?: BrowserSubmissionAuth | null;
}

export interface UnknownField {
  field_label: string;
  field_type: string;
  required: boolean;
}

export interface ConfirmationEvidence {
  final_url: string;
  page_title: string;
  confirmation_text: string;
}

export interface ExecutionLogEntry {
  ts: string;
  level: 'info' | 'warn' | 'error';
  step: string;
  message: string;
}

export interface BrowserTaskResult {
  task_id: string;
  application_id: string;
  status: BrowserTaskStatus;
  intervention_reason: InterventionReason | null;
  ats_detected: ATSType;
  filled_fields: string[];
  unknown_fields: UnknownField[];
  resume_uploaded: boolean;
  uploaded_filename_verified: string;
  submitted: boolean;
  confirmation_ref: string | null;
  confirmation_evidence: ConfirmationEvidence | null;
  screenshot_paths: string[];
  logs: ExecutionLogEntry[];
  error: string | null;
  duration_ms: number;
}

export interface DetectedField {
  selector: string;
  tag: 'input' | 'textarea' | 'select';
  type: string;
  name: string;
  id: string;
  label: string;
  placeholder: string;
  required: boolean;
  isLegalOrSensitive: boolean;
  options: Array<{ value: string; label: string }>;
  currentValue: string;
}

export interface MappedAction {
  field: DetectedField;
  sourceKey: string;
  value: string;
}

export interface MappingPlan {
  actions: MappedAction[];
  unknownRequiredFields: UnknownField[];
  legalDeclarations: UnknownField[];
}
