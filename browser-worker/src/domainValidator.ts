import dns from 'node:dns/promises';
import net from 'node:net';

export const APPROVED_ATS_DOMAINS = [
  'boards.greenhouse.io',
  'job-boards.greenhouse.io',
  'jobs.lever.co',
  'jobs.ashbyhq.com',
] as const;

export type DnsLookupFn = (hostname: string) => Promise<string[]>;

export interface DomainValidationResult {
  valid: boolean;
  reason?: string;
  hostname?: string;
  resolvedIps?: string[];
}

const defaultDnsLookup: DnsLookupFn = async (hostname: string): Promise<string[]> => {
  const records = await dns.lookup(hostname, { all: true, verbatim: true });
  return records.map((r) => r.address);
};

export class DomainValidator {
  constructor(
    private readonly allowLocalTestFixtures: boolean = false,
    private readonly dnsLookup: DnsLookupFn = defaultDnsLookup
  ) {}

  async validateUrl(rawUrl: string, allowedDomains: string[]): Promise<DomainValidationResult> {
    let parsed: URL;
    try {
      parsed = new URL(rawUrl);
    } catch {
      return { valid: false, reason: 'Malformed URL' };
    }

    if (parsed.username || parsed.password) {
      return { valid: false, reason: 'Credentials in URL are forbidden' };
    }

    const hostname = normalizeHostname(parsed.hostname);
    if (!hostname) {
      return { valid: false, reason: 'Missing URL hostname' };
    }

    const isLoopbackHost = isLoopbackHostnameOrIp(hostname);

    if (parsed.protocol === 'http:') {
      if (!(this.allowLocalTestFixtures && isLoopbackHost)) {
        return { valid: false, reason: 'Only HTTPS URLs are permitted outside local fixture mode' };
      }
    } else if (parsed.protocol !== 'https:') {
      return { valid: false, reason: `Unsupported protocol: ${parsed.protocol}` };
    }

    if (!this.isHostAllowlisted(hostname, allowedDomains, isLoopbackHost)) {
      return { valid: false, reason: `Host "${hostname}" is not in allowed_domains` };
    }

    if (net.isIP(hostname) !== 0) {
      if (isBlockedIp(hostname) && !(this.allowLocalTestFixtures && isLoopbackIp(hostname))) {
        return { valid: false, reason: `Blocked IP address: ${hostname}` };
      }
      return { valid: true, hostname, resolvedIps: [hostname] };
    }

    if (this.allowLocalTestFixtures && isLoopbackHost) {
      return { valid: true, hostname, resolvedIps: ['127.0.0.1'] };
    }

    let resolvedIps: string[];
    try {
      resolvedIps = await this.dnsLookup(hostname);
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      return { valid: false, reason: `DNS resolution failed for "${hostname}": ${msg}` };
    }

    if (resolvedIps.length === 0) {
      return { valid: false, reason: `DNS returned no records for "${hostname}"` };
    }

    for (const ip of resolvedIps) {
      if (isBlockedIp(ip)) {
        return {
          valid: false,
          reason: `DNS for "${hostname}" resolved to blocked IP ${ip}`,
        };
      }
    }

    return { valid: true, hostname, resolvedIps };
  }

  private isHostAllowlisted(
    hostname: string,
    allowedDomains: string[],
    isLoopbackHost: boolean
  ): boolean {
    const normalizedAllowed = allowedDomains
      .map((d) => normalizeHostname(d))
      .filter((d) => d.length > 0);

    if (normalizedAllowed.length > 0) {
      return normalizedAllowed.some((allowed) => matchesDomainOrSubdomain(hostname, allowed));
    }

    if (this.allowLocalTestFixtures && isLoopbackHost) {
      return true;
    }

    return APPROVED_ATS_DOMAINS.some((ats) => matchesDomainOrSubdomain(hostname, ats));
  }
}

export function normalizeHostname(host: string): string {
  let clean = host.trim().toLowerCase();
  if (clean.startsWith('[') && clean.endsWith(']')) {
    clean = clean.slice(1, -1);
  }
  if (clean.endsWith('.')) {
    clean = clean.slice(0, -1);
  }
  return clean;
}

export function matchesDomainOrSubdomain(hostname: string, allowedDomain: string): boolean {
  if (net.isIP(hostname) !== 0 || net.isIP(allowedDomain) !== 0) {
    return hostname === allowedDomain;
  }
  return hostname === allowedDomain || hostname.endsWith(`.${allowedDomain}`);
}

export function isLoopbackHostnameOrIp(hostname: string): boolean {
  return hostname === 'localhost' || isLoopbackIp(hostname);
}

export function isLoopbackIp(ip: string): boolean {
  const clean = normalizeHostname(ip);
  if (clean === '::1') return true;
  if (net.isIPv4(clean)) {
    return (ipv4ToInt(clean) >>> 24) === 127;
  }
  const mapped = extractIpv4FromMappedIpv6(clean);
  if (mapped) {
    return (ipv4ToInt(mapped) >>> 24) === 127;
  }
  return false;
}

export function isBlockedIp(rawIp: string): boolean {
  const ip = normalizeHostname(rawIp);
  const version = net.isIP(ip);
  if (version === 4) {
    return isBlockedIpv4(ip);
  }
  if (version === 6) {
    const mapped = extractIpv4FromMappedIpv6(ip);
    if (mapped) {
      return isBlockedIpv4(mapped);
    }
    return isBlockedIpv6(ip);
  }
  return true;
}

function isBlockedIpv4(ip: string): boolean {
  const n = ipv4ToInt(ip);
  // 0.0.0.0/8 (this network)
  if (inCidr(n, 0x00000000, 8)) return true;
  // 10.0.0.0/8 (RFC1918)
  if (inCidr(n, 0x0a000000, 8)) return true;
  // 100.64.0.0/10 (CGNAT)
  if (inCidr(n, 0x64400000, 10)) return true;
  // 127.0.0.0/8 (loopback)
  if (inCidr(n, 0x7f000000, 8)) return true;
  // 169.254.0.0/16 (link-local & cloud metadata)
  if (inCidr(n, 0xa9fe0000, 16)) return true;
  // 172.16.0.0/12 (RFC1918)
  if (inCidr(n, 0xac100000, 12)) return true;
  // 192.0.0.0/24 (IETF protocol assignments)
  if (inCidr(n, 0xc0000000, 24)) return true;
  // 192.0.2.0/24 (TEST-NET-1)
  if (inCidr(n, 0xc0000200, 24)) return true;
  // 192.168.0.0/16 (RFC1918)
  if (inCidr(n, 0xc0a80000, 16)) return true;
  // 198.18.0.0/15 (benchmarking)
  if (inCidr(n, 0xc6120000, 15)) return true;
  // 224.0.0.0/4 (multicast) & 240.0.0.0/4 (reserved/broadcast)
  if (inCidr(n, 0xe0000000, 4) || inCidr(n, 0xf0000000, 4)) return true;
  return false;
}

function isBlockedIpv6(ip: string): boolean {
  const noZone = ip.split('%')[0] ?? ip;
  if (noZone === '::' || noZone === '::1') return true;
  const groups = expandIpv6(noZone);
  if (!groups) return true;
  const first = groups[0] ?? 0;
  // ::/128 or ::1/128
  const allZeroExceptLast = groups.slice(0, 7).every((g) => g === 0);
  if (allZeroExceptLast && ((groups[7] ?? 0) === 0 || (groups[7] ?? 0) === 1)) return true;
  // fc00::/7 (Unique Local Addresses)
  if ((first & 0xfe00) === 0xfc00) return true;
  // fe80::/10 (Link-local)
  if ((first & 0xffc0) === 0xfe80) return true;
  // ff00::/8 (Multicast)
  if ((first & 0xff00) === 0xff00) return true;
  return false;
}

function extractIpv4FromMappedIpv6(ip: string): string | null {
  const lower = ip.toLowerCase();
  if (lower.startsWith('::ffff:')) {
    const rest = lower.slice('::ffff:'.length);
    if (net.isIPv4(rest)) return rest;
    const parts = rest.split(':');
    if (parts.length === 2) {
      const hi = Number.parseInt(parts[0] ?? '', 16);
      const lo = Number.parseInt(parts[1] ?? '', 16);
      if (Number.isFinite(hi) && Number.isFinite(lo) && hi <= 0xffff && lo <= 0xffff) {
        return `${(hi >> 8) & 0xff}.${hi & 0xff}.${(lo >> 8) & 0xff}.${lo & 0xff}`;
      }
    }
  }
  return null;
}

function expandIpv6(ip: string): number[] | null {
  const halves = ip.split('::');
  if (halves.length > 2) return null;
  const left = halves[0] ? halves[0].split(':') : [];
  const right = halves[1] ? halves[1].split(':') : [];
  if (halves.length === 1 && left.length !== 8) return null;
  const missing = 8 - (left.length + right.length);
  if (missing < 0) return null;
  const full = [
    ...left,
    ...Array.from({ length: halves.length === 2 ? missing : 0 }, () => '0'),
    ...right,
  ];
  if (full.length !== 8) return null;
  const out: number[] = [];
  for (const part of full) {
    const val = Number.parseInt(part, 16);
    if (!Number.isFinite(val) || val < 0 || val > 0xffff) return null;
    out.push(val);
  }
  return out;
}

function ipv4ToInt(ip: string): number {
  const octets = ip.split('.').map((o) => Number.parseInt(o, 10));
  return (((octets[0] ?? 0) << 24) | ((octets[1] ?? 0) << 16) | ((octets[2] ?? 0) << 8) | (octets[3] ?? 0)) >>> 0;
}

function inCidr(ipInt: number, networkInt: number, prefixBits: number): boolean {
  const mask = prefixBits === 0 ? 0 : (0xffffffff << (32 - prefixBits)) >>> 0;
  return (ipInt & mask) === (networkInt & mask);
}
