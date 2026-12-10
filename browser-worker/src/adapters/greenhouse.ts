import type { Page } from 'playwright';
import type { DetectedField } from '../types.js';
import { normalizeFieldToken, type ATSAdapter } from './types.js';

export class GreenhouseAdapter implements ATSAdapter {
  readonly atsType = 'greenhouse' as const;

  async matches(url: string, page: Page): Promise<boolean> {
    if (/greenhouse\.io/i.test(url)) return true;
    return page.evaluate(() =>
      Boolean(
        document.querySelector(
          '#application_form, form[action*="greenhouse"], input[name^="job_application["], .application--form'
        )
      )
    );
  }

  getFormRootSelector(): string {
    return '#application_form, .application--form, form';
  }

  getNextButtonSelectors(): string[] {
    return ['button[data-next-step]', 'button:has-text("Next")', 'button:has-text("Continue")'];
  }

  getSubmitButtonSelectors(): string[] {
    return [
      '#submit_app',
      'button[type="submit"]',
      'input[type="submit"]',
      'button:has-text("Submit Application")',
    ];
  }

  getConfirmationSelectors(): string[] {
    return ['#application_confirmation', '.confirmation-message', '[data-qa="confirmation"]'];
  }

  resolveCanonicalKey(field: DetectedField): string | null {
    const raw = `${field.name} ${field.id} ${field.label}`.toLowerCase();
    if (raw.includes('first_name') || raw.includes('first name')) return 'first_name';
    if (raw.includes('last_name') || raw.includes('last name')) return 'last_name';
    if (raw.includes('job_application[email]') || normalizeFieldToken(field.name) === 'email') {
      return 'email';
    }
    if (raw.includes('job_application[phone]') || normalizeFieldToken(field.name) === 'phone') {
      return 'phone';
    }
    if (raw.includes('linkedin')) return 'linkedin_url';
    if (raw.includes('github')) return 'github_url';
    if (raw.includes('portfolio') || raw.includes('website')) return 'portfolio_url';
    return null;
  }
}
