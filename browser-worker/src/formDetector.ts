import type { Locator, Page } from 'playwright';
import type { ATSAdapter } from './adapters/types.js';
import type { DetectedField } from './types.js';

export interface DetectedFormState {
  hasForm: boolean;
  hasFileInput: boolean;
  fields: DetectedField[];
}

export class FormDetector {
  async detect(page: Page, adapter: ATSAdapter): Promise<DetectedFormState> {
    const rootSelector = adapter.getFormRootSelector();
    return page.evaluate((selector) => {
      for (const prev of Array.from(document.querySelectorAll('[data-internpilot-id]'))) {
        prev.removeAttribute('data-internpilot-id');
      }
      const root = document.querySelector(selector) ?? document.body;
      const hasForm = Boolean(document.querySelector('form, [role="form"], #application_form, .application-form'));
      const hasFileInput = Boolean(root.querySelector('input[type="file"]'));

      const isVisible = (el: Element): boolean => {
        const htmlEl = el as HTMLElement;
        if (htmlEl.closest('[hidden], [aria-hidden="true"]')) return false;
        const style = window.getComputedStyle(htmlEl);
        if (style.display === 'none' || style.visibility === 'hidden' || style.opacity === '0') {
          return false;
        }
        const rect = htmlEl.getBoundingClientRect();
        return rect.width > 0 && rect.height > 0;
      };

      const resolveLabel = (el: Element): string => {
        const htmlEl = el as HTMLElement;
        const ariaLabel = htmlEl.getAttribute('aria-label');
        if (ariaLabel && ariaLabel.trim()) return ariaLabel.trim();

        const labelledBy = htmlEl.getAttribute('aria-labelledby');
        if (labelledBy) {
          const texts = labelledBy
            .split(/\s+/)
            .map((id) => document.getElementById(id)?.textContent?.trim() ?? '')
            .filter(Boolean);
          if (texts.length > 0) return texts.join(' ');
        }

        const id = htmlEl.getAttribute('id');
        if (id) {
          const explicit = document.querySelector(`label[for="${CSS.escape(id)}"]`);
          if (explicit?.textContent?.trim()) return explicit.textContent.trim();
        }

        const wrappingLabel = htmlEl.closest('label');
        if (wrappingLabel?.textContent?.trim()) {
          return wrappingLabel.textContent.trim();
        }

        const container = htmlEl.closest('.field, .form-group, .application-question, fieldset, div');
        if (container) {
          const nearby = container.querySelector('label, legend, .field-label, .question-label');
          if (nearby?.textContent?.trim()) return nearby.textContent.trim();
        }

        const placeholder = htmlEl.getAttribute('placeholder');
        if (placeholder && placeholder.trim()) return placeholder.trim();

        return htmlEl.getAttribute('name') || id || '';
      };

      const legalSensitiveRx =
        /\b(certify|attest|acknowledge|terms|privacy\s*policy|background\s*check|consent|declare|work\s*authorization|authorized\s*to\s*work|sponsorship|visa|citizenship|veteran|disability|gender|race|ethnicity|equal\s*opportunity|ssn|social\s*security|salary\s*expectation|compensation\s*expectation)\b/i;

      const controls = Array.from(root.querySelectorAll('input, textarea, select'));
      const fields: DetectedField[] = [];
      let idx = 0;

      for (const control of controls) {
        const tag = control.tagName.toLowerCase() as 'input' | 'textarea' | 'select';
        const inputEl = control as HTMLInputElement;
        const type = tag === 'input' ? (inputEl.type || 'text').toLowerCase() : tag;

        if (['hidden', 'submit', 'button', 'reset', 'image', 'file'].includes(type)) {
          continue;
        }
        if ((control as HTMLInputElement).disabled) continue;
        if (!isVisible(control)) continue;

        idx += 1;
        const marker = `ip-field-${idx}`;
        control.setAttribute('data-internpilot-id', marker);

        const label = resolveLabel(control);
        const name = control.getAttribute('name') || '';
        const id = control.getAttribute('id') || '';
        const placeholder = control.getAttribute('placeholder') || '';
        const required =
          (control as HTMLInputElement).required ||
          control.getAttribute('aria-required') === 'true' ||
          /\*\s*$/.test(label) ||
          /\(required\)/i.test(label);

        const options: Array<{ value: string; label: string }> = [];
        if (tag === 'select') {
          const selectEl = control as HTMLSelectElement;
          for (const opt of Array.from(selectEl.options)) {
            options.push({
              value: opt.value,
              label: (opt.textContent || '').trim(),
            });
          }
        }

        let currentValue = '';
        if (tag === 'select') {
          currentValue = (control as HTMLSelectElement).value;
        } else if (type === 'checkbox' || type === 'radio') {
          currentValue = (control as HTMLInputElement).checked ? 'true' : '';
        } else {
          currentValue = (control as HTMLInputElement | HTMLTextAreaElement).value || '';
        }

        const isLegalOrSensitive =
          legalSensitiveRx.test(`${label} ${name} ${id}`) ||
          (type === 'checkbox' && required);

        fields.push({
          selector: `[data-internpilot-id="${marker}"]`,
          tag,
          type,
          name,
          id,
          label,
          placeholder,
          required,
          isLegalOrSensitive,
          options,
          currentValue,
        });
      }

      return { hasForm, hasFileInput, fields };
    }, rootSelector);
  }

  async findVisibleButton(page: Page, selectors: string[]): Promise<Locator | null> {
    for (const sel of selectors) {
      const group = page.locator(sel);
      const count = await group.count();
      for (let i = 0; i < count; i += 1) {
        const loc = group.nth(i);
        if (await loc.isVisible().catch(() => false)) {
          const disabled = await loc.isDisabled().catch(() => false);
          if (!disabled) return loc;
        }
      }
    }
    return null;
  }
}
