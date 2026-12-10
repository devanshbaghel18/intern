import type { Page } from 'playwright';
import type { DetectedField } from '../types.js';
import type { ATSAdapter } from './types.js';

export class LeverAdapter implements ATSAdapter {
  readonly atsType = 'lever' as const;

  async matches(url: string, page: Page): Promise<boolean> {
    if (/jobs\.lever\.co|lever\.co/i.test(url)) return true;
    return page.evaluate(() =>
      Boolean(
        document.querySelector(
          '.application-form, form[action*="lever.co"], input[name^="urls["], input[name^="cards["]'
        )
      )
    );
  }

  getFormRootSelector(): string {
    return '.application-form, form[action*="lever"], form';
  }

  getNextButtonSelectors(): string[] {
    return ['button:has-text("Next")', 'button:has-text("Continue")'];
  }

  getSubmitButtonSelectors(): string[] {
    return [
      'button.postings-btn[type="submit"]',
      '#btn-submit',
      'button[type="submit"]',
      'button:has-text("Submit application")',
    ];
  }

  getConfirmationSelectors(): string[] {
    return ['.application-confirmation', '[data-qa="application-confirmation"]'];
  }

  resolveCanonicalKey(field: DetectedField): string | null {
    const name = field.name.toLowerCase();
    if (name === 'name') return 'full_name';
    if (name === 'email') return 'email';
    if (name === 'phone') return 'phone';
    if (name === 'org' || name === 'university') return 'university';
    if (name.includes('urls[linkedin]') || name.includes('linkedin')) return 'linkedin_url';
    if (name.includes('urls[github]') || name.includes('github')) return 'github_url';
    if (name.includes('urls[portfolio]') || name.includes('urls[other]')) return 'portfolio_url';
    return null;
  }
}
