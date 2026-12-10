import { describe, expect, it } from 'vitest';
import { GenericAdapter } from '../src/adapters/generic.js';
import { FieldMapper } from '../src/fieldMapper.js';
import type { BrowserApprovedAnswer, DetectedField } from '../src/types.js';
import { validateTaskRequest } from '../src/validator.js';

function baseTaskPayload(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    task_id: 'task-111',
    application_id: 'app-222',
    idempotency_key: 'app-222-attempt-1',
    expected_company: 'Acme Corp',
    position: 'Backend Intern',
    official_application_url: 'https://boards.greenhouse.io/acme/jobs/1',
    allowed_domains: ['boards.greenhouse.io'],
    execution_mode: 'ASSISTED',
    expires_at: new Date(Date.now() + 300_000).toISOString(),
    candidate_fields: {
      full_name: 'Aarav Sharma',
      email: 'aarav@example.edu',
    },
    approved_answers: [],
    resume: {
      resume_version_id: 'res-1',
      file_name: 'resume.pdf',
      file_path: '/data/resumes/resume.pdf',
      sha256_hash: 'abc',
    },
    ...overrides,
  };
}

describe('validateTaskRequest', () => {
  it('rejects expired tasks with EXPIRED code', () => {
    const res = validateTaskRequest(
      baseTaskPayload({ expires_at: new Date(Date.now() - 10_000).toISOString() })
    );
    expect(res.valid).toBe(false);
    expect(res.code).toBe('EXPIRED');
  });

  it('requires valid unexpired submission_authorization in AUTO mode', () => {
    const missingAuth = validateTaskRequest(baseTaskPayload({ execution_mode: 'AUTO' }));
    expect(missingAuth.valid).toBe(false);
    expect(missingAuth.code).toBe('AUTHORIZATION_REQUIRED');

    const expiredAuth = validateTaskRequest(
      baseTaskPayload({
        execution_mode: 'AUTO',
        submission_authorization: {
          authorization_id: 'auth-1',
          token: 'raw-token',
          expires_at: new Date(Date.now() - 5_000).toISOString(),
        },
      })
    );
    expect(expiredAuth.valid).toBe(false);
    expect(expiredAuth.code).toBe('AUTHORIZATION_REQUIRED');

    const validAuto = validateTaskRequest(
      baseTaskPayload({
        execution_mode: 'AUTO',
        submission_authorization: {
          authorization_id: 'auth-1',
          token: 'raw-token',
          expires_at: new Date(Date.now() + 60_000).toISOString(),
        },
      })
    );
    expect(validAuto.valid).toBe(true);
  });
});

describe('FieldMapper', () => {
  const mapper = new FieldMapper();
  const adapter = new GenericAdapter();

  it('splits full_name and maps only KNOWN/APPROVED answers without guessing unknowns', () => {
    const fields: DetectedField[] = [
      {
        selector: '#first',
        tag: 'input',
        type: 'text',
        name: 'first_name',
        id: 'first',
        label: 'First Name',
        placeholder: '',
        required: true,
        isLegalOrSensitive: false,
        options: [],
        currentValue: '',
      },
      {
        selector: '#grad',
        tag: 'select',
        type: 'select',
        name: 'grad_year',
        id: 'grad',
        label: 'Graduation Year',
        placeholder: '',
        required: true,
        isLegalOrSensitive: false,
        options: [
          { value: '', label: 'Select...' },
          { value: '2029', label: '2029' },
        ],
        currentValue: '',
      },
      {
        selector: '#draft_q',
        tag: 'textarea',
        type: 'textarea',
        name: 'why_acme',
        id: 'draft_q',
        label: 'Why Acme?',
        placeholder: '',
        required: true,
        isLegalOrSensitive: false,
        options: [],
        currentValue: '',
      },
      {
        selector: '#legal_cb',
        tag: 'input',
        type: 'checkbox',
        name: 'certify',
        id: 'legal_cb',
        label: 'I certify all details are accurate',
        placeholder: '',
        required: true,
        isLegalOrSensitive: true,
        options: [],
        currentValue: '',
      },
    ];

    const answers: BrowserApprovedAnswer[] = [
      {
        question_key: 'why_acme',
        question_text: 'Why Acme?',
        answer_text: 'Unapproved draft text',
        classification: 'DRAFT',
      },
    ];

    const plan = mapper.plan(
      fields,
      { full_name: 'Aarav Sharma', graduation_year: '2029' },
      answers,
      adapter
    );

    expect(plan.actions.map((a) => [a.sourceKey, a.value])).toEqual([
      ['first_name', 'Aarav'],
      ['graduation_year', '2029'],
    ]);
    expect(plan.unknownRequiredFields).toEqual([
      { field_label: 'Why Acme?', field_type: 'textarea', required: true },
    ]);
    expect(plan.legalDeclarations).toEqual([
      {
        field_label: 'I certify all details are accurate',
        field_type: 'checkbox',
        required: true,
      },
    ]);
  });
});
