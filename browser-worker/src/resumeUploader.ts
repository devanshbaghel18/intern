import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import path from 'node:path';
import type { Page } from 'playwright';
import type { ExecutionLogger } from './logger.js';
import type { BrowserResumeRef } from './types.js';

export interface ResumeUploadResult {
  uploaded: boolean;
  verifiedFilename: string;
  error?: string;
}

export class ResumeUploader {
  constructor(private readonly resumeStorageDir: string) {}

  async uploadAndVerify(
    page: Page,
    resume: BrowserResumeRef,
    logger: ExecutionLogger
  ): Promise<ResumeUploadResult> {
    const fileInput = page.locator('input[type="file"]').first();
    const count = await fileInput.count();
    if (count === 0) {
      return { uploaded: false, verifiedFilename: '' };
    }

    if (!resume.file_path) {
      return {
        uploaded: false,
        verifiedFilename: '',
        error: 'Form has file upload input but resume.file_path was not provided',
      };
    }

    const verifiedPath = await this.verifyResumeFile(resume);
    await fileInput.setInputFiles(verifiedPath);

    const attachedNames = await fileInput.evaluate((el) => {
      const input = el as HTMLInputElement;
      return Array.from(input.files ?? []).map((f) => f.name);
    });

    const expectedBase = path.basename(verifiedPath);
    const verified = attachedNames.find(
      (n) => n === expectedBase || (resume.file_name && n === path.basename(resume.file_name))
    );

    if (!verified) {
      return {
        uploaded: false,
        verifiedFilename: '',
        error: `Uploaded file verification failed (expected ${expectedBase}, got ${attachedNames.join(',') || 'none'})`,
      };
    }

    logger.info('resume_upload', `Uploaded and verified resume file "${verified}"`);
    return { uploaded: true, verifiedFilename: verified };
  }

  async verifyResumeFile(resume: BrowserResumeRef): Promise<string> {
    const storageReal = await fs.realpath(this.resumeStorageDir);
    const candidateReal = await fs.realpath(resume.file_path);

    if (!candidateReal.startsWith(storageReal + path.sep)) {
      throw new Error('Resume path is outside RESUME_STORAGE_DIR');
    }

    const stat = await fs.stat(candidateReal);
    if (!stat.isFile() || stat.size === 0) {
      throw new Error('Resume file does not exist or is empty');
    }

    const contents = await fs.readFile(candidateReal);
    if (contents.subarray(0, 5).toString('ascii') !== '%PDF-') {
      throw new Error('Resume file failed %PDF- magic byte check');
    }

    if (resume.sha256_hash) {
      const digest = crypto.createHash('sha256').update(contents).digest('hex');
      if (digest !== resume.sha256_hash.toLowerCase()) {
        throw new Error('Resume file SHA-256 hash mismatch');
      }
    }

    return candidateReal;
  }
}
