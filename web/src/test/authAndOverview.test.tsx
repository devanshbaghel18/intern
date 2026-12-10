import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import { AuthenticatedRoutes } from '../App';
import { api } from '../api/client';
import { AuthProvider } from '../auth/AuthContext';
import { OverviewPage } from '../pages/OverviewPage';

describe('Auth & Overview Dashboard', () => {
  it('renders login page when session check fails and signs in to dashboard', async () => {
    vi.spyOn(api, 'me').mockRejectedValueOnce(new Error('Unauthorized'));
    vi.spyOn(api, 'login').mockResolvedValueOnce({
      token: 'tok-1',
      expires_at: '2026-12-12T00:00:00Z',
      user: {
        id: 'u-1',
        email: 'devansh@example.edu',
        role: 'candidate',
        created_at: '2026-12-10T00:00:00Z',
        updated_at: '2026-12-10T00:00:00Z',
      },
    });
    vi.spyOn(api, 'getJobStats').mockResolvedValue({
      total: 12,
      new_24h: 3,
      eligible: 7,
      high_priority: 2,
      needs_review: 3,
      rejected: 2,
    });
    vi.spyOn(api, 'getApplicationStats').mockResolvedValue({
      total: 5,
      prepared: 1,
      awaiting_approval: 2,
      approved: 0,
      submitted: 1,
      submission_failed: 0,
      needs_human_intervention: 1,
      interview: 0,
      offer: 0,
      rejected: 0,
      submitted_today: 1,
    });
    vi.spyOn(api, 'getControlStatus').mockResolvedValue({
      database_healthy: true,
      redis_healthy: true,
      browser_worker_ready: true,
      discovery_paused: false,
      applications_paused: false,
      application_mode: 'ASSISTED',
      daily_submitted: 1,
      daily_limit: 5,
      last_scan_at: '2026-12-10T18:00:00Z',
      alerts: [],
    });
    vi.spyOn(api, 'getActivity').mockResolvedValue([
      {
        id: 'act-1',
        kind: 'application_event',
        title: 'Application prepared',
        message: 'Prepared application for Backend Intern at Acme',
        created_at: '2026-12-10T19:00:00Z',
      },
    ]);

    render(
      <MemoryRouter>
        <AuthProvider>
          <AuthenticatedRoutes />
        </AuthProvider>
      </MemoryRouter>,
    );

    const emailInput = await screen.findByLabelText(/email address/i);
    await userEvent.type(emailInput, 'devansh@example.edu');
    await userEvent.type(screen.getByLabelText(/password/i), 'supersecret');
    await userEvent.click(screen.getByRole('button', { name: /sign in/i }));

    expect(
      await screen.findByRole('heading', { name: /overview/i }),
    ).toBeInTheDocument();
    expect(screen.getByText('12')).toBeInTheDocument();
    expect(screen.getByText(/mode: assisted/i)).toBeInTheDocument();
    expect(
      screen.getByText(/prepared application for backend intern at acme/i),
    ).toBeInTheDocument();
  });

  it('shows explicit error state rather than mock data when backend fails', async () => {
    vi.spyOn(api, 'getJobStats').mockRejectedValueOnce(new Error('DB offline'));
    vi.spyOn(api, 'getApplicationStats').mockRejectedValueOnce(
      new Error('DB offline'),
    );
    vi.spyOn(api, 'getControlStatus').mockRejectedValueOnce(
      new Error('DB offline'),
    );
    vi.spyOn(api, 'getActivity').mockRejectedValueOnce(new Error('DB offline'));

    render(
      <MemoryRouter>
        <OverviewPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent(
        /could not load dashboard metrics/i,
      );
    });
  });
});
