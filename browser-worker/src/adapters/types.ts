import type { Page } from 'playwright';
import type { ATSType, DetectedField } from '../types.js';

export interface ATSAdapter {
  readonly atsType: ATSType;
  matches(url: string, page: Page): Promise<boolean>;
  getFormRootSelector(): string;
  getNextButtonSelectors(): string[];
  getSubmitButtonSelectors(): string[];
  getConfirmationSelectors(): string[];
  resolveCanonicalKey(field: DetectedField): string | null;
}

export function normalizeFieldToken(input: string): string {
  return input
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '_')
    .replace(/^_+|_+$/g, '');
}
