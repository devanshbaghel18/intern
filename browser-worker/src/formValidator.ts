import type { Page } from 'playwright';
import type { MappedAction, MappingPlan } from './types.js';

export interface FormValidationResult {
  valid: boolean;
  reason?: string;
}

export class FormValidator {
  async validateStep(
    page: Page,
    plan: MappingPlan,
    hasFileInput: boolean,
    resumeUploaded: boolean
  ): Promise<FormValidationResult> {
    if (plan.legalDeclarations.length > 0) {
      return {
        valid: false,
        reason: `Unapproved legal/sensitive declaration(s): ${plan.legalDeclarations.map((f) => f.field_label).join(', ')}`,
      };
    }

    if (plan.unknownRequiredFields.length > 0) {
      return {
        valid: false,
        reason: `Unmapped required field(s): ${plan.unknownRequiredFields.map((f) => f.field_label).join(', ')}`,
      };
    }

    for (const action of plan.actions) {
      const ok = await verifyActionPersisted(page, action);
      if (!ok) {
        return {
          valid: false,
          reason: `Field "${action.field.label || action.sourceKey}" did not retain expected value`,
        };
      }
    }

    if (hasFileInput) {
      const fileRequired = await page
        .locator('input[type="file"]')
        .first()
        .evaluate((el) => {
          const inp = el as HTMLInputElement;
          return inp.required || inp.getAttribute('aria-required') === 'true';
        })
        .catch(() => false);
      if (fileRequired && !resumeUploaded) {
        return { valid: false, reason: 'Required resume file input was not uploaded and verified' };
      }
    }

    return { valid: true };
  }
}

async function verifyActionPersisted(page: Page, action: MappedAction): Promise<boolean> {
  const loc = page.locator(action.field.selector).first();
  if ((await loc.count()) === 0) return false;

  if (action.field.type === 'checkbox') {
    const checked = await loc.isChecked();
    return checked === (action.value === 'true');
  }

  const current = await loc.inputValue().catch(() => '');
  return current.trim() === action.value.trim();
}
