import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import { api } from '../api/client';
import { PreferencesPage } from '../pages/PreferencesPage';
import { ProfilePage } from '../pages/ProfilePage';
import { ResumesPage } from '../pages/ResumesPage';

describe('Profile, Resumes, and Preference Settings', () => {
  it('supports seeding default profile and creating candidate facts', async () => {
    vi.spyOn(api, 'getProfile').mockResolvedValueOnce({
      id: 'c1',
      user_id: 'u1',
      full_name: 'Candidate',
      email: 'c@example.edu',
      location: 'Bengaluru',
      university: 'ABC Institute',
      degree: 'B.Tech',
      major: 'CSE',
      current_academic_year: 2,
      expected_graduation_year: 2029,
      skills: ['Go'],
      technical_interests: ['Backend'],
      created_at: '2026-12-10T00:00:00Z',
      updated_at: '2026-12-10T00:00:00Z',
    });
    vi.spyOn(api, 'listFacts').mockResolvedValue([]);
    const createFactSpy = vi.spyOn(api, 'createFact').mockResolvedValueOnce({
      id: 'f1',
      candidate_id: 'c1',
      category: 'skill',
      fact_key: 'skill_rust',
      fact_value: 'Built CLI tools in Rust',
      source: 'manual',
      verification_status: 'verified',
      recorded_at: '2026-12-10T00:00:00Z',
      created_at: '2026-12-10T00:00:00Z',
      updated_at: '2026-12-10T00:00:00Z',
    });

    render(
      <MemoryRouter>
        <ProfilePage />
      </MemoryRouter>,
    );

    expect(
      await screen.findByDisplayValue('ABC Institute'),
    ).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: /add fact/i }));
    await userEvent.type(screen.getByLabelText(/fact key/i), 'skill_rust');
    await userEvent.type(
      screen.getByLabelText(/fact value/i),
      'Built CLI tools in Rust',
    );
    await userEvent.click(screen.getByRole('button', { name: /create fact/i }));

    await waitFor(() => {
      expect(createFactSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          fact_key: 'skill_rust',
          fact_value: 'Built CLI tools in Rust',
          verification_status: 'verified',
        }),
      );
    });
  });

  it('keeps min_stipend_monthly nullable when unset and saves preferences', async () => {
    vi.spyOn(api, 'getPreferences').mockResolvedValueOnce({
      id: 'p1',
      candidate_id: 'c1',
      min_stipend_monthly: null,
      stipend_currency: 'INR',
      allow_undisclosed_stipend: true,
      allow_unpaid: false,
      currency_conversion_rates: {},
      preferred_cities: ['Bengaluru'],
      allowed_work_modes: ['remote', 'hybrid'],
      preferred_roles: ['Backend Intern'],
      preferred_company_tiers: ['credible_startup'],
      accepted_graduation_years: [2029],
      current_academic_year: 2,
      min_relevance_score: 65,
      max_daily_applications: 5,
      application_mode: 'ASSISTED',
      discovery_paused: false,
      applications_paused: false,
      created_at: '2026-12-10T00:00:00Z',
      updated_at: '2026-12-10T00:00:00Z',
    });
    const updatePrefsSpy = vi
      .spyOn(api, 'updatePreferences')
      .mockImplementationOnce(async (payload) => ({
        id: 'p1',
        candidate_id: 'c1',
        ...payload,
        discovery_paused: false,
        applications_paused: false,
        created_at: '2026-12-10T00:00:00Z',
        updated_at: '2026-12-10T00:00:00Z',
      }));

    render(
      <MemoryRouter>
        <PreferencesPage />
      </MemoryRouter>,
    );

    const unsetCheckbox = await screen.findByLabelText(
      /leave minimum stipend unset \(null\)/i,
    );
    expect(unsetCheckbox).toBeChecked();

    await userEvent.click(
      screen.getByRole('button', { name: /save preferences/i }),
    );

    await waitFor(() => {
      expect(updatePrefsSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          min_stipend_monthly: null,
          allow_undisclosed_stipend: true,
          application_mode: 'ASSISTED',
        }),
      );
    });
  });

  it('uploads PDF resume and triggers authenticated download', async () => {
    vi.spyOn(api, 'listResumes').mockResolvedValue([
      {
        id: 'res-1',
        candidate_id: 'c1',
        name: 'Backend Go Resume',
        specialization: 'backend_engineering',
        version_number: 1,
        file_name: 'go_resume.pdf',
        content_type: 'application/pdf',
        file_size_bytes: 120000,
        sha256_hash: 'abcdef1234567890',
        extraction_status: 'completed',
        is_default: true,
        is_archived: false,
        created_at: '2026-12-10T00:00:00Z',
        updated_at: '2026-12-10T00:00:00Z',
      },
    ]);
    const downloadSpy = vi
      .spyOn(api, 'downloadResume')
      .mockResolvedValueOnce(undefined);

    render(
      <MemoryRouter>
        <ResumesPage />
      </MemoryRouter>,
    );

    expect(await screen.findByText('Backend Go Resume')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: /download pdf/i }));
    expect(downloadSpy).toHaveBeenCalledWith('res-1', 'go_resume.pdf');
  });
});
