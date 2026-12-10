import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import { api } from '../api/client';
import { ApplicationsPage } from '../pages/ApplicationsPage';
import { ControlPanelPage } from '../pages/ControlPanelPage';
import { ReviewQueuePage } from '../pages/ReviewQueuePage';

describe('Review Queue, Application Tracker, and Control Panel', () => {
  it('edits draft cover letter & answers, shows unknown fields, and approves application', async () => {
    vi.spyOn(api, 'listApplications').mockResolvedValue({
      items: [
        {
          id: 'app-1',
          job_id: 'job-1',
          candidate_id: 'c1',
          status: 'AWAITING_APPROVAL',
          execution_mode: 'ASSISTED',
          warnings: ['Missing work authorization answer'],
          unknown_fields: [
            { field_label: 'Work authorization', field_type: 'select', required: true },
          ],
          created_at: '2026-12-10T00:00:00Z',
          updated_at: '2026-12-10T00:00:00Z',
        },
      ],
      total: 1,
      limit: 50,
      offset: 0,
    });
    vi.spyOn(api, 'getApplication').mockResolvedValue({
      application: {
        id: 'app-1',
        job_id: 'job-1',
        candidate_id: 'c1',
        status: 'AWAITING_APPROVAL',
        execution_mode: 'ASSISTED',
        cover_letter: 'Initial draft',
        warnings: ['Missing work authorization answer'],
        unknown_fields: [
          { field_label: 'Work authorization', field_type: 'select', required: true },
        ],
        created_at: '2026-12-10T00:00:00Z',
        updated_at: '2026-12-10T00:00:00Z',
      },
      job: {
        id: 'job-1',
        company_id: 'comp-1',
        company_name: 'Acme',
        dedupe_key: 'acme-1',
        title: 'Backend Intern',
        description: 'JD',
        official_job_url: 'https://boards.greenhouse.io/acme/jobs/1',
        application_url: 'https://boards.greenhouse.io/acme/jobs/1',
        normalized_locations: ['Bengaluru'],
        work_mode: 'hybrid',
        job_type: 'internship',
        stipend_amount: 30000,
        stipend_currency: 'INR',
        stipend_period: 'monthly',
        eligible_academic_years: [2],
        eligible_graduation_years: [2029],
        required_experience_months: 0,
        required_skills: ['Go'],
        preferred_skills: [],
        publication_status: 'active',
        verification_status: 'verified',
        last_verified_at: '2026-12-10T00:00:00Z',
        content_hash: 'h1',
        created_at: '2026-12-10T00:00:00Z',
        updated_at: '2026-12-10T00:00:00Z',
      },
      resume: null,
      answers: [
        {
          id: 'ans-1',
          candidate_id: 'c1',
          question_key: 'why_acme',
          question_text: 'Why Acme?',
          answer_text: 'Interested in distributed systems',
          classification: 'DRAFT',
          supporting_fact_ids: ['f1'],
          source: 'llm',
          confidence: 0.85,
          human_approved: false,
          is_bank_entry: false,
          created_at: '2026-12-10T00:00:00Z',
          updated_at: '2026-12-10T00:00:00Z',
        },
      ],
      latest_browser_task: null,
    });
    const saveSpy = vi
      .spyOn(api, 'updateApplicationDraft')
      .mockImplementationOnce(async (_id, payload) => ({
        id: 'app-1',
        job_id: 'job-1',
        candidate_id: 'c1',
        status: 'AWAITING_APPROVAL',
        execution_mode: 'ASSISTED',
        cover_letter: payload.cover_letter ?? '',
        warnings: [],
        created_at: '2026-12-10T00:00:00Z',
        updated_at: '2026-12-10T00:00:00Z',
      }));
    const approveSpy = vi.spyOn(api, 'approveApplication').mockResolvedValueOnce({
      application: {
        id: 'app-1',
        job_id: 'job-1',
        candidate_id: 'c1',
        status: 'APPROVED',
        execution_mode: 'ASSISTED',
        warnings: [],
        created_at: '2026-12-10T00:00:00Z',
        updated_at: '2026-12-10T00:00:00Z',
      },
      authorization_issued: false,
    });

    render(
      <MemoryRouter>
        <ReviewQueuePage />
      </MemoryRouter>,
    );

    expect(await screen.findByText('Backend Intern')).toBeInTheDocument();
    expect(
      screen.getByText('Missing work authorization answer'),
    ).toBeInTheDocument();
    expect(screen.getByText('Work authorization')).toBeInTheDocument();

    const coverLetterBox = screen.getByLabelText(/cover letter/i);
    await userEvent.clear(coverLetterBox);
    await userEvent.type(coverLetterBox, 'Updated tailored letter');
    await userEvent.click(screen.getByRole('button', { name: /save draft/i }));

    await waitFor(() => {
      expect(saveSpy).toHaveBeenCalledWith(
        'app-1',
        expect.objectContaining({ cover_letter: 'Updated tailored letter' }),
      );
    });

    await userEvent.click(screen.getByRole('button', { name: /^approve$/i }));
    expect(approveSpy).toHaveBeenCalledWith('app-1');
  });

  it('displays timeline events and allows valid manual status updates in Tracker', async () => {
    vi.spyOn(api, 'listCompanies').mockResolvedValueOnce([]);
    vi.spyOn(api, 'listApplications').mockResolvedValue({
      items: [
        {
          id: 'app-2',
          job_id: 'job-2',
          candidate_id: 'c1',
          status: 'SUBMITTED',
          execution_mode: 'ASSISTED',
          warnings: [],
          confirmation_ref: 'CONF-777',
          created_at: '2026-12-10T00:00:00Z',
          updated_at: '2026-12-10T00:00:00Z',
        },
      ],
      total: 1,
      limit: 20,
      offset: 0,
    });
    vi.spyOn(api, 'getApplication').mockResolvedValue({
      application: {
        id: 'app-2',
        job_id: 'job-2',
        candidate_id: 'c1',
        status: 'SUBMITTED',
        execution_mode: 'ASSISTED',
        warnings: [],
        confirmation_ref: 'CONF-777',
        created_at: '2026-12-10T00:00:00Z',
        updated_at: '2026-12-10T00:00:00Z',
      },
      answers: [],
    });
    vi.spyOn(api, 'getApplicationEvents').mockResolvedValue([
      {
        id: 'ev-1',
        application_id: 'app-2',
        event_type: 'APPLICATION_SUBMITTED',
        from_status: 'BROWSER_RUNNING',
        to_status: 'SUBMITTED',
        actor_type: 'worker',
        message: 'Confirmed submission DOM receipt',
        created_at: '2026-12-10T12:00:00Z',
      },
    ]);
    const updateStatusSpy = vi
      .spyOn(api, 'updateApplicationStatus')
      .mockResolvedValueOnce({
        id: 'app-2',
        job_id: 'job-2',
        candidate_id: 'c1',
        status: 'INTERVIEW',
        execution_mode: 'ASSISTED',
        warnings: [],
        created_at: '2026-12-10T00:00:00Z',
        updated_at: '2026-12-10T13:00:00Z',
      });

    render(
      <MemoryRouter>
        <ApplicationsPage />
      </MemoryRouter>,
    );

    expect(
      await screen.findByText(/confirmed submission dom receipt/i),
    ).toBeInTheDocument();
    expect(screen.getByText(/conf-777/i)).toBeInTheDocument();

    await userEvent.selectOptions(
      screen.getByLabelText(/new status/i),
      'INTERVIEW',
    );
    await userEvent.click(screen.getByRole('button', { name: /update status/i }));

    await waitFor(() => {
      expect(updateStatusSpy).toHaveBeenCalledWith('app-2', {
        status: 'INTERVIEW',
        message: undefined,
      });
    });
  });

  it('toggles pause flags and manages companies in Control Panel', async () => {
    vi.spyOn(api, 'getControlStatus').mockResolvedValueOnce({
      database_healthy: true,
      redis_healthy: true,
      browser_worker_ready: false,
      discovery_paused: false,
      applications_paused: false,
      application_mode: 'ASSISTED',
      daily_submitted: 0,
      daily_limit: 5,
      alerts: [],
    });
    vi.spyOn(api, 'listCompanies').mockResolvedValue([
      {
        id: 'comp-1',
        name: 'Stripe',
        slug: 'stripe',
        ats_type: 'greenhouse',
        board_identifier: 'stripe',
        company_tier: 'established_tech',
        enabled: true,
        scan_interval_minutes: 180,
        consecutive_failures: 0,
        created_at: '2026-12-10T00:00:00Z',
        updated_at: '2026-12-10T00:00:00Z',
      },
    ]);
    const pauseSpy = vi.spyOn(api, 'pauseDiscovery').mockResolvedValueOnce({
      database_healthy: true,
      redis_healthy: true,
      browser_worker_ready: false,
      discovery_paused: true,
      applications_paused: false,
      application_mode: 'ASSISTED',
      daily_submitted: 0,
      daily_limit: 5,
      alerts: [],
    });
    const scanCompanySpy = vi
      .spyOn(api, 'scanCompany')
      .mockResolvedValueOnce({ status: 'queued' });

    render(
      <MemoryRouter>
        <ControlPanelPage />
      </MemoryRouter>,
    );

    expect(await screen.findByText('Stripe')).toBeInTheDocument();

    await userEvent.click(
      screen.getByRole('button', { name: /pause discovery/i }),
    );
    expect(pauseSpy).toHaveBeenCalledWith(true);

    await userEvent.click(screen.getByRole('button', { name: /^scan$/i }));
    expect(scanCompanySpy).toHaveBeenCalledWith('comp-1');
  });
});
