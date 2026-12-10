import type { Page } from 'playwright';
import type { DetectedField } from '../types.js';
import type { ATSAdapter } from './types.js';

export class AshbyAdapter implements ATSAdapter {
  readonly atsType = 'ashby' as const;

  async matches(url: string, page: Page): Promise<boolean> {
    if (/ashbyhq\.com/i.test(url)) return true;
    return page.evaluate(() =>
      Boolean(
        document.querySelector(
          '#ashby-application-form, [data-testid*="ashby"], input[name^="_systemfield_"]'
        )
      )
    );
  }

  getFormRootSelector(): string {
    return '#ashby-application-form, [data-testid="application-form"], form';
  }

  getNextButtonSelectors(): string[] {
    return ['button:has-text("Next")', 'button:has-text("Continue")'];
  }

  getSubmitButtonSelectors(): string[] {
    return [
      'button[data-testid="submit-application"]',
      'button[type="submit"]',
      'button:has-text("Submit Application")',
    ];
  }

  getConfirmationSelectors(): string[] {
    return ['[data-testid="application-submitted"]', '.ashby-application-confirmation'];
  }

  resolveCanonicalKey(field: DetectedField): string | null {
    const name = field.name.toLowerCase();
    if (name === '_systemfield_name') return 'full_name';
    if (name === '_systemfield_email') return 'email';
    if (name === '_systemfield_phone') return 'phone';
    if (name.includes('linkedin')) return 'linkedin_url';
    if (name.includes('github')) return 'github_url';
    return null;
  }
}
