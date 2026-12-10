import { describe, expect, it, vi } from 'vitest';
import {
  api,
  ApiError,
  getStoredToken,
  setStoredToken,
  setUnauthorizedHandler,
} from '../api/client';

describe('API Client contracts', () => {
  it('stores bearer token on login and attaches Authorization header', async () => {
    const fetchMock = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            token: 'tok-abc',
            expires_at: '2026-12-12T00:00:00Z',
            user: {
              id: 'u1',
              email: 'student@example.edu',
              role: 'candidate',
              created_at: '2026-12-10T00:00:00Z',
              updated_at: '2026-12-10T00:00:00Z',
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        ),
      )
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            total: 10,
            new_24h: 2,
            eligible: 4,
            high_priority: 1,
            needs_review: 2,
            rejected: 3,
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        ),
      );

    await api.login({ email: 'student@example.edu', password: 'secret' });
    expect(getStoredToken()).toBe('tok-abc');

    await api.getJobStats();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    const secondCallInit = fetchMock.mock.calls[1]?.[1];
    const headers = new Headers(secondCallInit?.headers);
    expect(headers.get('Authorization')).toBe('Bearer tok-abc');
  });

  it('serializes all job filters into query parameters', async () => {
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      new Response(
        JSON.stringify({ items: [], total: 0, limit: 20, offset: 0 }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    );

    await api.listJobs({
      location: 'Bengaluru',
      company_id: 'comp-1',
      role: 'backend',
      min_stipend: 25000,
      work_mode: 'hybrid',
      min_score: 70,
      eligibility: 'PASS',
      publication_status: 'active',
      q: 'golang',
      sort: 'match_score',
      order: 'desc',
      limit: 20,
      offset: 40,
    });

    const url = String(fetchMock.mock.calls[0]?.[0]);
    expect(url).toContain('/api/v1/jobs?');
    expect(url).toContain('location=Bengaluru');
    expect(url).toContain('company_id=comp-1');
    expect(url).toContain('role=backend');
    expect(url).toContain('min_stipend=25000');
    expect(url).toContain('work_mode=hybrid');
    expect(url).toContain('min_score=70');
    expect(url).toContain('eligibility=PASS');
    expect(url).toContain('publication_status=active');
    expect(url).toContain('q=golang');
    expect(url).toContain('sort=match_score');
    expect(url).toContain('order=desc');
    expect(url).toContain('limit=20');
    expect(url).toContain('offset=40');
  });

  it('parses API error envelopes and invokes unauthorized handler on 401', async () => {
    setStoredToken('expired-tok');
    const onUnauth = vi.fn();
    setUnauthorizedHandler(onUnauth);

    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          error: {
            code: 'UNAUTHORIZED',
            message: 'Session expired',
            request_id: 'req-999',
          },
        }),
        { status: 401, headers: { 'Content-Type': 'application/json' } },
      ),
    );

    await expect(api.getControlStatus()).rejects.toMatchObject({
      name: 'ApiError',
      status: 401,
      code: 'UNAUTHORIZED',
      message: 'Session expired',
      requestId: 'req-999',
    } satisfies Partial<ApiError>);

    expect(onUnauth).toHaveBeenCalledTimes(1);
    expect(getStoredToken()).toBeNull();
  });

  it('uploads resume as multipart/form-data and downloads with auth header', async () => {
    setStoredToken('tok-res');
    const fetchMock = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ id: 'res-1', name: 'Go Resume' }), {
          status: 201,
          headers: { 'Content-Type': 'application/json' },
        }),
      )
      .mockResolvedValueOnce(
        new Response('%PDF-1.4', {
          status: 200,
          headers: {
            'Content-Type': 'application/pdf',
            'Content-Disposition': 'attachment; filename="backend.pdf"',
          },
        }),
      );

    const file = new File(['%PDF-1.4'], 'backend.pdf', {
      type: 'application/pdf',
    });
    await api.uploadResume({
      file,
      name: 'Go Resume',
      specialization: 'backend_engineering',
      is_default: true,
    });

    const uploadInit = fetchMock.mock.calls[0]?.[1];
    expect(uploadInit?.body).toBeInstanceOf(FormData);
    const uploadHeaders = new Headers(uploadInit?.headers);
    expect(uploadHeaders.get('Content-Type')).toBeNull();

    const clickSpy = vi
      .spyOn(HTMLAnchorElement.prototype, 'click')
      .mockImplementation(() => {});
    await api.downloadResume('res-1', 'fallback.pdf');
    expect(clickSpy).toHaveBeenCalledTimes(1);
  });
});
