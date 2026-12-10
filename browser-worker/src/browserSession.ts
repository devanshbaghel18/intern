import type { BrowserContext, Page, Route } from 'playwright';
import type { DomainValidator } from './domainValidator.js';
import type { ExecutionLogger } from './logger.js';
import type { InterventionReason } from './types.js';

export interface StopConditionMatch {
  reason: InterventionReason;
  detail: string;
}

export class BrowserSession {
  private context: BrowserContext | null = null;
  private page: Page | null = null;
  private blockedNavigationReason: string | null = null;

  constructor(
    private readonly contextFactory: () => Promise<BrowserContext>,
    private readonly domainValidator: DomainValidator,
    private readonly allowedDomains: string[],
    private readonly logger: ExecutionLogger,
    private readonly timeoutMs: number
  ) {}

  async open(targetUrl: string): Promise<Page> {
    this.context = await this.contextFactory();
    this.context.setDefaultTimeout(this.timeoutMs);
    this.page = await this.context.newPage();

    await this.page.route('**/*', async (route: Route) => {
      const req = route.request();
      const url = req.url();
      const resourceType = req.resourceType();

      if (resourceType === 'document' || req.isNavigationRequest()) {
        const verdict = await this.domainValidator.validateUrl(url, this.allowedDomains);
        if (!verdict.valid) {
          this.blockedNavigationReason = verdict.reason ?? `Blocked navigation to ${url}`;
          this.logger.warn('navigation_guard', `Blocked navigation/redirect: ${this.blockedNavigationReason}`);
          await route.abort('blockedbyclient');
          return;
        }
      }
      await route.continue();
    });

    this.logger.info('navigate', `Navigating to ${safeUrlOriginPath(targetUrl)}`);
    try {
      const response = await this.page.goto(targetUrl, {
        waitUntil: 'domcontentloaded',
        timeout: this.timeoutMs,
      });

      if (this.blockedNavigationReason) {
        throw new BlockedRedirectError(this.blockedNavigationReason);
      }

      const finalUrl = this.page.url();
      const finalCheck = await this.domainValidator.validateUrl(finalUrl, this.allowedDomains);
      if (!finalCheck.valid) {
        throw new BlockedRedirectError(finalCheck.reason ?? `Final URL ${finalUrl} not allowlisted`);
      }

      if (response && response.status() >= 400) {
        this.logger.warn('navigate', `HTTP ${response.status()} returned from target page`);
      }
    } catch (err) {
      if (this.blockedNavigationReason && !(err instanceof BlockedRedirectError)) {
        throw new BlockedRedirectError(this.blockedNavigationReason);
      }
      throw err;
    }

    return this.page;
  }

  getPage(): Page {
    if (!this.page) {
      throw new Error('BrowserSession is not open');
    }
    return this.page;
  }

  getBlockedNavigationReason(): string | null {
    return this.blockedNavigationReason;
  }

  async verifyCurrentUrlAllowed(): Promise<{ valid: boolean; reason?: string }> {
    if (!this.page) return { valid: false, reason: 'Session not open' };
    if (this.blockedNavigationReason) {
      return { valid: false, reason: this.blockedNavigationReason };
    }
    const res = await this.domainValidator.validateUrl(this.page.url(), this.allowedDomains);
    return { valid: res.valid, reason: res.reason };
  }

  async detectStopConditions(): Promise<StopConditionMatch | null> {
    const page = this.getPage();

    if (this.blockedNavigationReason) {
      return { reason: 'UNEXPECTED_REDIRECT', detail: this.blockedNavigationReason };
    }

    const urlCheck = await this.verifyCurrentUrlAllowed();
    if (!urlCheck.valid) {
      return { reason: 'UNEXPECTED_REDIRECT', detail: urlCheck.reason ?? 'Disallowed redirect URL' };
    }

    const signals = await page.evaluate(() => {
      const bodyText = (document.body?.innerText || '').toLowerCase();
      const titleText = (document.title || '').toLowerCase();
      const hasRecaptcha = Boolean(
        document.querySelector(
          '.g-recaptcha, .h-captcha, .cf-turnstile, iframe[src*="recaptcha"], iframe[src*="hcaptcha"], iframe[src*="turnstile"], [data-sitekey]'
        )
      );
      const hasPasswordInput = Boolean(document.querySelector('input[type="password"]'));
      const hasApplicationForm = Boolean(
        document.querySelector('form, [data-application-form], #application_form, .application-form')
      );
      const hasPaymentInput = Boolean(
        document.querySelector(
          'input[name*="card_number" i], input[name*="cardnumber" i], input[autocomplete="cc-number"], iframe[src*="stripe"]'
        )
      );

      return {
        bodyText,
        titleText,
        hasRecaptcha,
        hasPasswordInput,
        hasApplicationForm,
        hasPaymentInput,
      };
    });

    if (
      signals.hasRecaptcha ||
      /verify you are human|complete the captcha|i am not a robot|captcha challenge/.test(
        signals.bodyText
      )
    ) {
      return { reason: 'CAPTCHA_DETECTED', detail: 'CAPTCHA / anti-bot verification detected' };
    }

    if (
      /checking your browser|attention required|ddos protection|bot detection|access denied/.test(
        signals.bodyText + ' ' + signals.titleText
      )
    ) {
      return { reason: 'BOT_DETECTION', detail: 'Anti-bot wall or access block detected' };
    }

    if (
      /two-factor|2fa|verification code|enter otp|authenticator app|multi-factor/.test(
        signals.bodyText
      )
    ) {
      return { reason: 'MFA_REQUIRED', detail: 'Multi-factor authentication challenge detected' };
    }

    if (
      signals.hasPasswordInput ||
      (!signals.hasApplicationForm &&
        /sign in to apply|log in to continue|create an account to apply/.test(signals.bodyText))
    ) {
      return { reason: 'LOGIN_REQUIRED', detail: 'Login or account wall required to continue' };
    }

    if (
      signals.hasPaymentInput ||
      /application fee|credit card|payment details/.test(signals.bodyText)
    ) {
      return { reason: 'PAYMENT_REQUEST', detail: 'Payment or credit card prompt detected' };
    }

    if (
      /no longer accepting applications|position has been filled|job is no longer open|posting has expired/.test(
        signals.bodyText
      )
    ) {
      return { reason: 'UNSUPPORTED_FORM', detail: 'Job posting appears closed or expired' };
    }

    return null;
  }

  async close(): Promise<void> {
    if (this.context) {
      const ctx = this.context;
      this.context = null;
      this.page = null;
      await ctx.close().catch(() => undefined);
    }
  }
}

export class BlockedRedirectError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'BlockedRedirectError';
  }
}

function safeUrlOriginPath(rawUrl: string): string {
  try {
    const u = new URL(rawUrl);
    return `${u.origin}${u.pathname}`;
  } catch {
    return '[invalid-url]';
  }
}
