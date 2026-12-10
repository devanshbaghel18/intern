import fs from 'node:fs';
import { chromium, type Browser, type BrowserContext } from 'playwright';
import type { WorkerConfig } from './config.js';

const LOCAL_FALLBACK_CHROMIUM = '/home/devansh/.local/bin/chromium';

export class BrowserManager {
  private browser: Browser | null = null;
  private launchPromise: Promise<Browser> | null = null;

  constructor(private readonly config: WorkerConfig) {}

  async getBrowser(): Promise<Browser> {
    if (this.browser && this.browser.isConnected()) {
      return this.browser;
    }
    if (!this.launchPromise) {
      this.launchPromise = this.launch().finally(() => {
        this.launchPromise = null;
      });
    }
    return this.launchPromise;
  }

  async newIsolatedContext(): Promise<BrowserContext> {
    const browser = await this.getBrowser();
    return browser.newContext({
      viewport: { width: 1280, height: 800 },
      acceptDownloads: false,
      ignoreHTTPSErrors: false,
      javaScriptEnabled: true,
    });
  }

  isReady(): boolean {
    return this.browser !== null && this.browser.isConnected();
  }

  async close(): Promise<void> {
    if (this.browser) {
      const target = this.browser;
      this.browser = null;
      await target.close();
    }
  }

  private async launch(): Promise<Browser> {
    const executablePath = this.resolveExecutablePath();
    const browser = await chromium.launch({
      headless: this.config.headless,
      executablePath,
      args: [
        '--disable-dev-shm-usage',
        '--no-sandbox',
        '--disable-setuid-sandbox',
        '--disable-gpu',
      ],
    });
    this.browser = browser;
    return browser;
  }

  private resolveExecutablePath(): string | undefined {
    if (this.config.chromiumExecutablePath) {
      return this.config.chromiumExecutablePath;
    }
    const playwrightDefault = chromium.executablePath();
    if (playwrightDefault && fs.existsSync(playwrightDefault)) {
      return playwrightDefault;
    }
    if (fs.existsSync(LOCAL_FALLBACK_CHROMIUM)) {
      return LOCAL_FALLBACK_CHROMIUM;
    }
    return undefined;
  }
}
