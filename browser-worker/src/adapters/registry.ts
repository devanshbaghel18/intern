import type { Page } from 'playwright';
import { AshbyAdapter } from './ashby.js';
import { GenericAdapter } from './generic.js';
import { GreenhouseAdapter } from './greenhouse.js';
import { LeverAdapter } from './lever.js';
import type { ATSAdapter } from './types.js';

export class ATSAdapterRegistry {
  private readonly adapters: ATSAdapter[];
  private readonly fallback: ATSAdapter;

  constructor(adapters?: ATSAdapter[]) {
    this.fallback = new GenericAdapter();
    this.adapters = adapters ?? [
      new GreenhouseAdapter(),
      new LeverAdapter(),
      new AshbyAdapter(),
      this.fallback,
    ];
  }

  async resolve(url: string, page: Page): Promise<ATSAdapter> {
    for (const adapter of this.adapters) {
      if (await adapter.matches(url, page)) {
        return adapter;
      }
    }
    return this.fallback;
  }
}
