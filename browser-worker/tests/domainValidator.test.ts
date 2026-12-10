import { describe, expect, it } from 'vitest';
import { DomainValidator, isBlockedIp } from '../src/domainValidator.js';

describe('DomainValidator', () => {
  it('blocks private, loopback, link-local, CGNAT, and mapped IPv6 addresses', () => {
    expect(isBlockedIp('127.0.0.1')).toBe(true);
    expect(isBlockedIp('10.0.0.5')).toBe(true);
    expect(isBlockedIp('172.16.4.10')).toBe(true);
    expect(isBlockedIp('192.168.1.50')).toBe(true);
    expect(isBlockedIp('169.254.169.254')).toBe(true);
    expect(isBlockedIp('100.64.0.1')).toBe(true);
    expect(isBlockedIp('::1')).toBe(true);
    expect(isBlockedIp('fe80::1')).toBe(true);
    expect(isBlockedIp('fc00::1')).toBe(true);
    expect(isBlockedIp('::ffff:127.0.0.1')).toBe(true);
    expect(isBlockedIp('::ffff:169.254.169.254')).toBe(true);
    expect(isBlockedIp('93.184.216.34')).toBe(false);
  });

  it('rejects HTTP URLs when ALLOW_LOCAL_TEST_FIXTURES=false', async () => {
    const validator = new DomainValidator(false, async () => ['93.184.216.34']);
    const res = await validator.validateUrl('http://127.0.0.1:8080/apply', ['127.0.0.1']);
    expect(res.valid).toBe(false);
    expect(res.reason).toMatch(/HTTPS/i);
  });

  it('permits loopback HTTP only when ALLOW_LOCAL_TEST_FIXTURES=true and allowlisted', async () => {
    const validator = new DomainValidator(true);
    const ok = await validator.validateUrl('http://127.0.0.1:41234/job', ['127.0.0.1']);
    expect(ok.valid).toBe(true);

    const badHost = await validator.validateUrl('http://10.0.0.5:8080/job', ['10.0.0.5']);
    expect(badHost.valid).toBe(false);
  });

  it('rejects credentials in URL and unsupported schemes', async () => {
    const validator = new DomainValidator(false, async () => ['93.184.216.34']);
    const withCreds = await validator.validateUrl(
      'https://user:pass@boards.greenhouse.io/acme/jobs/1',
      ['boards.greenhouse.io']
    );
    expect(withCreds.valid).toBe(false);

    const fileUrl = await validator.validateUrl('file:///etc/passwd', ['localhost']);
    expect(fileUrl.valid).toBe(false);
  });

  it('blocks DNS rebinding to private/metadata IPs', async () => {
    const validator = new DomainValidator(false, async () => ['169.254.169.254']);
    const res = await validator.validateUrl(
      'https://boards.greenhouse.io/acme/jobs/1',
      ['boards.greenhouse.io']
    );
    expect(res.valid).toBe(false);
    expect(res.reason).toMatch(/blocked IP/i);
  });

  it('enforces allowed_domains and supports subdomains', async () => {
    const validator = new DomainValidator(false, async () => ['151.101.1.140']);
    const ok = await validator.validateUrl('https://jobs.acme.com/intern', ['acme.com']);
    expect(ok.valid).toBe(true);

    const blocked = await validator.validateUrl('https://evil.example/phish', ['acme.com']);
    expect(blocked.valid).toBe(false);
    expect(blocked.reason).toMatch(/not in allowed_domains/i);
  });
});
