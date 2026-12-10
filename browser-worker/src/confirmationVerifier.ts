import type { Page } from 'playwright';
import type { ATSAdapter } from './adapters/types.js';
import type { ConfirmationEvidence } from './types.js';

export interface ConfirmationCheckResult {
  confirmed: boolean;
  confirmationRef: string | null;
  evidence: ConfirmationEvidence;
}

const CONFIRMATION_RX =
  /\b(application\s+(?:has\s+been\s+)?submitted|thank\s+you\s+for\s+(?:your\s+)?applying|we\s+(?:have\s+)?received\s+your\s+application|application\s+received|successfully\s+submitted)\b/i;

const REF_RX =
  /\b(?:confirmation|reference|application)\s*(?:id|number|code|ref|#)\s*[:#]?\s*([A-Z0-9-]{4,32})\b/i;

export class ConfirmationVerifier {
  async verify(page: Page, adapter: ATSAdapter): Promise<ConfirmationCheckResult> {
    const finalUrl = page.url();
    const pageTitle = await page.title().catch(() => '');

    let confirmationText = '';
    for (const sel of adapter.getConfirmationSelectors()) {
      const loc = page.locator(sel).first();
      if ((await loc.count()) > 0 && (await loc.isVisible().catch(() => false))) {
        const txt = (await loc.innerText().catch(() => '')).trim();
        if (txt) {
          confirmationText = txt;
          break;
        }
      }
    }

    const bodyText = await page.evaluate(() => (document.body?.innerText || '').trim());
    const textToInspect = confirmationText || bodyText;
    const confirmed = CONFIRMATION_RX.test(textToInspect) || /confirmation|thank-you|submitted/i.test(finalUrl);

    const refMatch = REF_RX.exec(textToInspect);
    const confirmationRef = refMatch?.[1] ?? null;

    return {
      confirmed,
      confirmationRef,
      evidence: {
        final_url: finalUrl,
        page_title: pageTitle,
        confirmation_text: textToInspect.slice(0, 500),
      },
    };
  }
}
