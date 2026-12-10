import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import { api } from '../api/client';
import { OpportunitiesPage } from '../pages/OpportunitiesPage';
import { OpportunityDetailPage } from '../pages/OpportunityDetailPage';
import type { JobWithAssessment } from '../types/api';

const SAMPLE_JOB: JobWithAssessment = {
  job: {
    id: 'job-1',
    company_id: 'comp-1',
    company_name: 'Acme Cloud',
    dedupe_key: 'acme-backend-1',
    title: 'Backend Engineering Intern',
    description: 'Build distributed Go services and PostgreSQL pipelines.',
    official_job_url: 'https://boards.greenhouse.io/acme/jobs/1',
    application_url: 'https://boards.greenhouse.io/acme/jobs/1',
    location_raw: 'Bengaluru, India',
    normalized_locations: ['Bengaluru'],
    work_mode: 'hybrid',
    job_type: 'internship',
    stipend_amount: 45000,
    stipend_currency: 'INR',
    stipend_period: 'monthly',
    eligible_academic_years: [2, 3],
    eligible_graduation_years: [2028, 2029],
    required_experience_months: 0,
    required_skills: ['Go', 'PostgreSQL'],
    preferred_skills: ['Docker'],
    publication_status: 'active',
    verification_status: 'verified',
    last_verified_at: '2026-12-10T10:00:00Z',
    content_hash: 'abc',
    created_at: '2026-12-10T09:00:00Z',
    updated_at: '2026-12-10T10:00:00Z',
  },
  assessment: {
    id: 'assess-1',
    job_id: 'job-1',
    candidate_id: 'cand-1',
    assessment_version: 'v1',
    input_hash: 'hash-1',
    eligibility_outcome: 'PASS',
    requirement_checks: [
      {
        rule: 'graduation_year',
        outcome: 'PASS',
        reason: 'Expected graduation 2029 is eligible',
        evidence: 'JD states 2028/2029 batch',
      },
    ],
    match_score: 86,
    score_breakdown: {
      technical_skills: 27,
      responsibility: 22,
      education_experience: 18,
      preferred_role: 12,
      company_preference: 7,
    },
    priority: 'HIGH',
    matched_skills: ['Go', 'PostgreSQL'],
    missing_skills: ['Kubernetes'],
    candidate_strengths: ['Strong Go API project experience'],
    rejection_reasons: [],
    unknown_conditions: ['Duration of internship unspecified'],
    confidence: 0.91,
    is_current: true,
    created_at: '2026-12-10T10:00:00Z',
    updated_at: '2026-12-10T10:00:00Z',
  },
};

describe('Opportunity Explorer & Detail View', () => {
  it('filters opportunities and passes filter parameters to /api/v1/jobs', async () => {
    vi.spyOn(api, 'listCompanies').mockResolvedValueOnce([
      {
        id: 'comp-1',
        name: 'Acme Cloud',
        slug: 'acme-cloud',
        ats_type: 'greenhouse',
        company_tier: 'credible_startup',
        enabled: true,
        scan_interval_minutes: 180,
        consecutive_failures: 0,
        created_at: '2026-12-10T00:00:00Z',
        updated_at: '2026-12-10T00:00:00Z',
      },
    ]);
    const listJobsSpy = vi.spyOn(api, 'listJobs').mockResolvedValue({
      items: [SAMPLE_JOB],
      total: 1,
      limit: 20,
      offset: 0,
    });

    render(
      <MemoryRouter>
        <OpportunitiesPage />
      </MemoryRouter>,
    );

    expect(
      await screen.findByText('Backend Engineering Intern'),
    ).toBeInTheDocument();
    expect(screen.getByText('86/100')).toBeInTheDocument();

    await userEvent.type(screen.getByLabelText(/^search$/i), 'Go');
    await userEvent.selectOptions(screen.getByLabelText(/work mode/i), 'hybrid');
    await userEvent.selectOptions(screen.getByLabelText(/eligibility/i), 'PASS');
    await userEvent.click(screen.getByRole('button', { name: /apply filters/i }));

    await waitFor(() => {
      expect(listJobsSpy).toHaveBeenLastCalledWith(
        expect.objectContaining({
          q: 'Go',
          work_mode: 'hybrid',
          eligibility: 'PASS',
        }),
      );
    });
  });

  it('displays 30/25/20/15/10 score breakdown, requirement checks, and prepares application', async () => {
    vi.spyOn(api, 'getJob').mockResolvedValueOnce(SAMPLE_JOB);
    const prepareSpy = vi.spyOn(api, 'prepareApplication').mockResolvedValueOnce({
      id: 'app-99',
      job_id: 'job-1',
      candidate_id: 'cand-1',
      status: 'AWAITING_APPROVAL',
      execution_mode: 'ASSISTED',
      warnings: [],
      created_at: '2026-12-10T10:00:00Z',
      updated_at: '2026-12-10T10:00:00Z',
    });

    render(
      <MemoryRouter initialEntries={['/opportunities/job-1']}>
        <Routes>
          <Route path="/opportunities/:id" element={<OpportunityDetailPage />} />
          <Route path="/review" element={<div>Review Queue Target</div>} />
        </Routes>
      </MemoryRouter>,
    );

    expect(
      await screen.findByText('Backend Engineering Intern'),
    ).toBeInTheDocument();
    expect(screen.getByText('27 / 30')).toBeInTheDocument();
    expect(screen.getByText('22 / 25')).toBeInTheDocument();
    expect(screen.getByText('18 / 20')).toBeInTheDocument();
    expect(screen.getByText('12 / 15')).toBeInTheDocument();
    expect(screen.getByText('7 / 10')).toBeInTheDocument();
    expect(screen.getByText('Kubernetes')).toBeInTheDocument();
    expect(
      screen.getByText('Duration of internship unspecified'),
    ).toBeInTheDocument();
    expect(
      screen.getByText('Expected graduation 2029 is eligible'),
    ).toBeInTheDocument();

    await userEvent.click(
      screen.getByRole('button', { name: /prepare application/i }),
    );
    expect(prepareSpy).toHaveBeenCalledWith('job-1');
    expect(await screen.findByText('Review Queue Target')).toBeInTheDocument();
  });
});
