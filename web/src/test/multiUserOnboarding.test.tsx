import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import { AuthenticatedRoutes } from '../App';
import { api } from '../api/client';
import { AuthProvider } from '../auth/AuthContext';

describe('Multi-User SaaS Onboarding Flow', () => {
  it('registers a new user and navigates to resume onboarding', async () => {
    vi.spyOn(api, 'me').mockRejectedValueOnce(new Error('Unauthorized'));
    vi.spyOn(api, 'register').mockResolvedValueOnce({
      token: 'tok-reg-1',
      expires_at: '2026-12-12T00:00:00Z',
      user: {
        id: 'u-2',
        email: 'alex@university.edu',
        full_name: 'Alex Rivera',
        role: 'candidate',
        created_at: '2026-12-11T00:00:00Z',
        updated_at: '2026-12-11T00:00:00Z',
      },
      tenant: {
        id: 't-2',
        name: 'Alex Rivera Workspace',
        slug: 'alex-rivera',
        plan: 'personal',
        created_at: '2026-12-11T00:00:00Z',
        updated_at: '2026-12-11T00:00:00Z',
      },
    });

    render(
      <MemoryRouter initialEntries={['/register']}>
        <AuthProvider>
          <AuthenticatedRoutes />
        </AuthProvider>
      </MemoryRouter>,
    );

    await userEvent.type(await screen.findByLabelText(/full name/i), 'Alex Rivera');
    await userEvent.type(screen.getByLabelText(/email address/i), 'alex@university.edu');
    await userEvent.type(screen.getByLabelText(/^password/i), 'strongpassword123');
    await userEvent.type(screen.getByLabelText(/confirm password/i), 'strongpassword123');
    await userEvent.click(screen.getByRole('button', { name: /create account/i }));

    expect(
      await screen.findByRole('heading', { name: /resume onboarding/i }),
    ).toBeInTheDocument();
  });

  it('renders extracted skills with evidence and confirms profile', async () => {
    vi.spyOn(api, 'me').mockResolvedValueOnce({
      id: 'u-2',
      email: 'alex@university.edu',
      role: 'candidate',
      created_at: '2026-12-11T00:00:00Z',
      updated_at: '2026-12-11T00:00:00Z',
    });
    vi.spyOn(api, 'getExtractedProfile').mockResolvedValueOnce({
      extraction_id: 'ext-1',
      status: 'PENDING_CONFIRMATION',
      profile: {
        full_name: 'Alex Rivera',
        email: 'alex@university.edu',
      },
      skills: [
        {
          id: 'sk-1',
          tenant_id: 't-2',
          candidate_id: 'c-2',
          skill_name: 'Go',
          category: 'Programming Language',
          evidence: 'Implemented backend services using Go',
          source_section: 'Projects',
          evidence_type: 'PROJECT_EXPERIENCE',
          proficiency: 'USED_IN_PROJECT',
          confidence: 0.96,
          verification_status: 'PENDING_CONFIRMATION',
          created_at: '2026-12-11T00:00:00Z',
          updated_at: '2026-12-11T00:00:00Z',
        },
      ],
      projects: [],
      education: [],
      experience: [],
      uncertainties: ['Graduation month not specified'],
    });
    const confirmSpy = vi
      .spyOn(api, 'confirmExtractedProfile')
      .mockResolvedValueOnce({ status: 'confirmed' });
    vi.spyOn(api, 'getPreferences').mockResolvedValueOnce({
      id: 'pref-1',
      candidate_id: 'c-2',
      min_stipend_monthly: 30000,
      stipend_currency: 'INR',
      allow_undisclosed_stipend: true,
      allow_unpaid: false,
      currency_conversion_rates: {},
      preferred_cities: ['Bengaluru'],
      allowed_work_modes: ['remote'],
      preferred_roles: ['Backend Engineer'],
      preferred_company_tiers: ['established_tech'],
      accepted_graduation_years: [2027, 2028],
      current_academic_year: 2,
      min_relevance_score: 60,
      max_daily_applications: 5,
      application_mode: 'ASSISTED',
      discovery_paused: false,
      applications_paused: false,
      created_at: '2026-12-11T00:00:00Z',
      updated_at: '2026-12-11T00:00:00Z',
    });

    render(
      <MemoryRouter initialEntries={['/profile/review']}>
        <AuthProvider>
          <AuthenticatedRoutes />
        </AuthProvider>
      </MemoryRouter>,
    );

    expect(
      await screen.findByText(/implemented backend services using go/i),
    ).toBeInTheDocument();
    expect(screen.getByText(/graduation month not specified/i)).toBeInTheDocument();

    await userEvent.click(
      screen.getByRole('button', { name: /confirm & continue to preferences/i }),
    );
    expect(confirmSpy).toHaveBeenCalledTimes(1);
  });
});
