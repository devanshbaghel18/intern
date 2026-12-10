import fs from 'node:fs/promises';
import path from 'node:path';
import type { Page } from 'playwright';

export class ScreenshotManager {
  constructor(private readonly storageDir: string) {}

  async capture(page: Page, taskId: string, label: string): Promise<string> {
    await fs.mkdir(this.storageDir, { recursive: true, mode: 0o700 });
    const safeTask = sanitizeFilenameSegment(taskId);
    const safeLabel = sanitizeFilenameSegment(label);
    const filename = `task-${safeTask}-${safeLabel}-${Date.now()}.png`;
    const targetPath = path.resolve(this.storageDir, filename);
    const rootResolved = path.resolve(this.storageDir);

    if (!targetPath.startsWith(rootResolved + path.sep)) {
      throw new Error('Invalid screenshot path outside storage directory');
    }

    await page.screenshot({ path: targetPath, fullPage: true });
    await fs.chmod(targetPath, 0o600).catch(() => undefined);
    return targetPath;
  }
}

function sanitizeFilenameSegment(input: string): string {
  const cleaned = input.replace(/[^a-zA-Z0-9_-]/g, '_').slice(0, 64);
  return cleaned || 'unknown';
}
