import type { Page } from 'playwright';
import type { DetectedField } from '../types.js';
import type { ATSAdapter } from './types.js';

export class GenericAdapter implements ATSAdapter {
  readonly atsType = 'generic' as const;

  async matches(): Promise<boolean> {
    return true;
  }

  getFormRootSelector(): string {
    return 'form, [role="form"], body';
  }

  getNextButtonSelectors(): string[] {
    return [
      'button[data-step="next"]',
      'button:has-text("Next")',
      'button:has-text("Continue")',
      'input[type="button"][value*="Next" i]',
    ];
  }

  getSubmitButtonSelectors(): string[] {
    return [
      'button[type="submit"]',
      'input[type="submit"]',
      'button:has-text("Submit Application")',
      'button:has-text("Submit")',
      'button:has-text("Apply Now")',
    ];
  }

  getConfirmationSelectors(): string[] {
    return [
      '[data-confirmation]',
      '.confirmation',
      '.application-confirmation',
      '#confirmation',
      '[role="status"]',
    ];
  }

  resolveCanonicalKey(_field: DetectedField): string | null {
    return null;
  }
}
