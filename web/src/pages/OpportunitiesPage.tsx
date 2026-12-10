import { ArrowUpDown, ExternalLink, Search, SlidersHorizontal } from 'lucide-react';
import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { api, ApiError } from '../api/client';
import { EmptyState, ErrorState, LoadingState } from '../components/StateNotice';
import { StatusBadge } from '../components/StatusBadge';
import {
  toneForApplicationStatus,
  toneForEligibility,
  toneForPriority,
} from '../components/badgeTones';
import type {
  Company,
  EligibilityOutcome,
  JobFilter,
  JobWithAssessment,
  PublicationStatus,
  WorkMode,
} from '../types/api';
import { formatDate, formatEnumLabel, formatStipend, safeExternalUrl } from '../utils/format';

const PAGE_SIZE = 20;

interface FilterFormState {
  q: string;
  location: string;
  work_mode: WorkMode | '';
  role: string;
  company_id: string;
  min_stipend: string;
  min_score: string;
  eligibility: EligibilityOutcome | '';
  publication_status: PublicationStatus | '';
  sort: 'match_score' | 'posting_date' | 'stipend';
  order: 'asc' | 'desc';
}

const DEFAULT_FORM: FilterFormState = {
  q: '',
  location: '',
  work_mode: '',
  role: '',
  company_id: '',
  min_stipend: '',
  min_score: '',
  eligibility: '',
  publication_status: '',
  sort: 'match_score',
  order: 'desc',
};

export function OpportunitiesPage() {
  const [form, setForm] = useState<FilterFormState>(DEFAULT_FORM);
  const [applied, setApplied] = useState<FilterFormState>(DEFAULT_FORM);
  const [offset, setOffset] = useState(0);

  const [companies, setCompanies] = useState<Company[]>([]);
  const [items, setItems] = useState<JobWithAssessment[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    void api
      .listCompanies()
      .then(setCompanies)
      .catch(() => {
        // Non-fatal: company dropdown remains empty if companies endpoint fails
      });
  }, []);

  const loadJobs = useCallback(async () => {
    setLoading(true);
    setError(null);
    const filter: JobFilter = {
      q: applied.q.trim() || undefined,
      location: applied.location.trim() || undefined,
      work_mode: applied.work_mode || undefined,
      role: applied.role.trim() || undefined,
      company_id: applied.company_id || undefined,
      min_stipend:
        applied.min_stipend.trim() !== '' && !Number.isNaN(Number(applied.min_stipend))
          ? Number(applied.min_stipend)
          : undefined,
      min_score:
        applied.min_score.trim() !== '' && !Number.isNaN(Number(applied.min_score))
          ? Number(applied.min_score)
          : undefined,
      eligibility: applied.eligibility || undefined,
      publication_status: applied.publication_status || undefined,
      sort: applied.sort,
      order: applied.order,
      limit: PAGE_SIZE,
      offset,
    };

    try {
      const res = await api.listJobs(filter);
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(
        err instanceof ApiError ? err.message : 'Failed to load opportunities.',
      );
    } finally {
      setLoading(false);
    }
  }, [applied, offset]);

  useEffect(() => {
    let active = true;
    const filter: JobFilter = {
      q: applied.q.trim() || undefined,
      location: applied.location.trim() || undefined,
      work_mode: applied.work_mode || undefined,
      role: applied.role.trim() || undefined,
      company_id: applied.company_id || undefined,
      min_stipend:
        applied.min_stipend.trim() !== '' && !Number.isNaN(Number(applied.min_stipend))
          ? Number(applied.min_stipend)
          : undefined,
      min_score:
        applied.min_score.trim() !== '' && !Number.isNaN(Number(applied.min_score))
          ? Number(applied.min_score)
          : undefined,
      eligibility: applied.eligibility || undefined,
      publication_status: applied.publication_status || undefined,
      sort: applied.sort,
      order: applied.order,
      limit: PAGE_SIZE,
      offset,
    };

    api
      .listJobs(filter)
      .then((res) => {
        if (!active) return;
        setItems(res.items ?? []);
        setTotal(res.total ?? 0);
        setError(null);
      })
      .catch((err) => {
        if (!active) return;
        setError(
          err instanceof ApiError ? err.message : 'Failed to load opportunities.',
        );
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
    };
  }, [applied, offset]);

  function handleApply(e: FormEvent) {
    e.preventDefault();
    setLoading(true);
    setOffset(0);
    setApplied(form);
  }

  function handleReset() {
    setLoading(true);
    setForm(DEFAULT_FORM);
    setApplied(DEFAULT_FORM);
    setOffset(0);
  }

  const currentPage = Math.floor(offset / PAGE_SIZE) + 1;
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight text-slate-900">
            Opportunity Explorer
          </h1>
          <p className="mt-1 text-sm text-slate-600">
            Filter discovered internships by eligibility, match score, work mode,
            and compensation.
          </p>
        </div>
        <p className="text-sm text-slate-600 tabular-nums" aria-live="polite">
          {total} {total === 1 ? 'opportunity' : 'opportunities'} found
        </p>
      </div>

      {/* Filters */}
      <form
        onSubmit={handleApply}
        aria-label="Filter opportunities"
        className="rounded-xl border border-slate-200 bg-white p-4 shadow-2xs"
      >
        <div className="mb-3 flex items-center gap-2 text-xs font-semibold tracking-wide text-slate-500 uppercase">
          <SlidersHorizontal className="h-3.5 w-3.5" aria-hidden="true" />
          Filters &amp; Sorting
        </div>

        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <div>
            <label htmlFor="filter-q" className="block text-xs font-medium text-slate-700">
              Search
            </label>
            <div className="relative mt-1">
              <Search
                className="pointer-events-none absolute top-2.5 left-2.5 h-4 w-4 text-slate-400"
                aria-hidden="true"
              />
              <input
                id="filter-q"
                type="search"
                value={form.q}
                onChange={(e) => setForm((f) => ({ ...f, q: e.target.value }))}
                placeholder="Title, skill, keyword..."
                className="w-full rounded-lg border border-slate-300 py-1.5 pr-3 pl-8 text-sm text-slate-900"
              />
            </div>
          </div>

          <div>
            <label
              htmlFor="filter-company"
              className="block text-xs font-medium text-slate-700"
            >
              Company
            </label>
            <select
              id="filter-company"
              value={form.company_id}
              onChange={(e) =>
                setForm((f) => ({ ...f, company_id: e.target.value }))
              }
              className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm text-slate-900"
            >
              <option value="">All companies</option>
              {companies.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
          </div>

          <div>
            <label
              htmlFor="filter-location"
              className="block text-xs font-medium text-slate-700"
            >
              Location
            </label>
            <input
              id="filter-location"
              type="text"
              value={form.location}
              onChange={(e) =>
                setForm((f) => ({ ...f, location: e.target.value }))
              }
              placeholder="e.g. Bengaluru, Remote"
              className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm text-slate-900"
            />
          </div>

          <div>
            <label
              htmlFor="filter-role"
              className="block text-xs font-medium text-slate-700"
            >
              Role category
            </label>
            <input
              id="filter-role"
              type="text"
              value={form.role}
              onChange={(e) => setForm((f) => ({ ...f, role: e.target.value }))}
              placeholder="e.g. backend, software"
              className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm text-slate-900"
            />
          </div>

          <div>
            <label
              htmlFor="filter-work-mode"
              className="block text-xs font-medium text-slate-700"
            >
              Work mode
            </label>
            <select
              id="filter-work-mode"
              value={form.work_mode}
              onChange={(e) =>
                setForm((f) => ({
                  ...f,
                  work_mode: e.target.value as WorkMode | '',
                }))
              }
              className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm text-slate-900"
            >
              <option value="">Any work mode</option>
              <option value="remote">Remote</option>
              <option value="hybrid">Hybrid</option>
              <option value="onsite">Onsite</option>
              <option value="unknown">Unknown</option>
            </select>
          </div>

          <div>
            <label
              htmlFor="filter-eligibility"
              className="block text-xs font-medium text-slate-700"
            >
              Eligibility
            </label>
            <select
              id="filter-eligibility"
              value={form.eligibility}
              onChange={(e) =>
                setForm((f) => ({
                  ...f,
                  eligibility: e.target.value as EligibilityOutcome | '',
                }))
              }
              className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm text-slate-900"
            >
              <option value="">All outcomes</option>
              <option value="PASS">PASS</option>
              <option value="NEEDS_REVIEW">NEEDS_REVIEW</option>
              <option value="UNKNOWN">UNKNOWN</option>
              <option value="FAIL">FAIL</option>
            </select>
          </div>

          <div>
            <label
              htmlFor="filter-min-stipend"
              className="block text-xs font-medium text-slate-700"
            >
              Min stipend
            </label>
            <input
              id="filter-min-stipend"
              type="number"
              min={0}
              value={form.min_stipend}
              onChange={(e) =>
                setForm((f) => ({ ...f, min_stipend: e.target.value }))
              }
              placeholder="No minimum"
              className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm text-slate-900"
            />
          </div>

          <div>
            <label
              htmlFor="filter-min-score"
              className="block text-xs font-medium text-slate-700"
            >
              Min match score
            </label>
            <input
              id="filter-min-score"
              type="number"
              min={0}
              max={100}
              value={form.min_score}
              onChange={(e) =>
                setForm((f) => ({ ...f, min_score: e.target.value }))
              }
              placeholder="0 – 100"
              className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm text-slate-900"
            />
          </div>

          <div>
            <label
              htmlFor="filter-pub-status"
              className="block text-xs font-medium text-slate-700"
            >
              Publication status
            </label>
            <select
              id="filter-pub-status"
              value={form.publication_status}
              onChange={(e) =>
                setForm((f) => ({
                  ...f,
                  publication_status: e.target.value as PublicationStatus | '',
                }))
              }
              className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm text-slate-900"
            >
              <option value="">All statuses</option>
              <option value="active">Active</option>
              <option value="closed">Closed</option>
              <option value="expired">Expired</option>
              <option value="removed">Removed</option>
              <option value="unknown">Unknown</option>
            </select>
          </div>

          <div>
            <label
              htmlFor="filter-sort"
              className="block text-xs font-medium text-slate-700"
            >
              Sort by
            </label>
            <select
              id="filter-sort"
              value={form.sort}
              onChange={(e) =>
                setForm((f) => ({
                  ...f,
                  sort: e.target.value as FilterFormState['sort'],
                }))
              }
              className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm text-slate-900"
            >
              <option value="match_score">Match Score</option>
              <option value="posting_date">Posting Date</option>
              <option value="stipend">Stipend</option>
            </select>
          </div>

          <div>
            <label
              htmlFor="filter-order"
              className="block text-xs font-medium text-slate-700"
            >
              Order
            </label>
            <button
              id="filter-order"
              type="button"
              onClick={() =>
                setForm((f) => ({
                  ...f,
                  order: f.order === 'desc' ? 'asc' : 'desc',
                }))
              }
              className="mt-1 inline-flex w-full items-center justify-between rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm text-slate-900 hover:bg-slate-50"
            >
              <span>{form.order === 'desc' ? 'Descending' : 'Ascending'}</span>
              <ArrowUpDown className="h-4 w-4 text-slate-500" aria-hidden="true" />
            </button>
          </div>

          <div className="flex items-end gap-2">
            <button
              type="submit"
              className="flex-1 rounded-lg bg-indigo-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-indigo-700"
            >
              Apply filters
            </button>
            <button
              type="button"
              onClick={handleReset}
              className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              Reset
            </button>
          </div>
        </div>
      </form>

      {loading && <LoadingState label="Loading opportunities..." />}

      {!loading && error && (
        <ErrorState
          title="Could not load opportunities"
          message={error}
          onRetry={() => void loadJobs()}
        />
      )}

      {!loading && !error && items.length === 0 && (
        <EmptyState
          title="No matching opportunities"
          description="Try broadening your filters or triggering a company discovery scan from Control & Companies."
          action={
            <button
              type="button"
              onClick={handleReset}
              className="rounded-lg border border-slate-300 bg-white px-3.5 py-1.5 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              Clear filters
            </button>
          }
        />
      )}

      {!loading && !error && items.length > 0 && (
        <div className="space-y-3">
          {items.map(({ job, assessment, application_status }) => (
            <article
              key={job.id}
              className="rounded-xl border border-slate-200 bg-white p-5 transition-colors hover:border-slate-300"
            >
              <div className="flex flex-wrap items-start justify-between gap-4">
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <Link
                      to={`/opportunities/${job.id}`}
                      className="text-base font-semibold text-slate-900 hover:text-indigo-600"
                    >
                      {job.title}
                    </Link>
                    {assessment && (
                      <>
                        <StatusBadge
                          tone={toneForEligibility(assessment.eligibility_outcome)}
                        >
                          {assessment.eligibility_outcome}
                        </StatusBadge>
                        <StatusBadge tone={toneForPriority(assessment.priority)}>
                          {assessment.priority}
                        </StatusBadge>
                      </>
                    )}
                    {application_status && (
                      <StatusBadge
                        tone={toneForApplicationStatus(application_status)}
                      >
                        App: {formatEnumLabel(application_status)}
                      </StatusBadge>
                    )}
                  </div>

                  <div className="mt-1.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-slate-600">
                    <span className="font-medium text-slate-800">
                      {job.company_name || 'Company'}
                    </span>
                    <span>
                      {job.normalized_locations?.length
                        ? job.normalized_locations.join(', ')
                        : job.location_raw || 'Location unspecified'}
                    </span>
                    <span className="capitalize">{job.work_mode}</span>
                    <span>
                      {formatStipend(
                        job.stipend_amount,
                        job.stipend_currency,
                        job.stipend_period,
                      )}
                    </span>
                    {job.posting_date && (
                      <span>Posted {formatDate(job.posting_date)}</span>
                    )}
                  </div>
                </div>

                <div className="flex items-center gap-3">
                  {assessment ? (
                    <div className="text-right">
                      <span className="block text-xs text-slate-500">Match Score</span>
                      <span className="text-lg font-semibold text-indigo-700 tabular-nums">
                        {assessment.match_score}/100
                      </span>
                    </div>
                  ) : (
                    <StatusBadge tone="neutral">Unassessed</StatusBadge>
                  )}

                  <Link
                    to={`/opportunities/${job.id}`}
                    className="rounded-lg bg-slate-900 px-3.5 py-2 text-xs font-medium text-white hover:bg-slate-800"
                  >
                    Inspect
                  </Link>
                  {safeExternalUrl(job.official_job_url) && (
                    <a
                      href={safeExternalUrl(job.official_job_url)}
                      target="_blank"
                      rel="noopener noreferrer"
                      aria-label={`Open official posting for ${job.title}`}
                      className="rounded-lg border border-slate-200 p-2 text-slate-600 hover:bg-slate-100"
                    >
                      <ExternalLink className="h-4 w-4" aria-hidden="true" />
                    </a>
                  )}
                </div>
              </div>

              {job.required_skills?.length > 0 && (
                <div className="mt-3 flex flex-wrap gap-1.5">
                  {job.required_skills.slice(0, 8).map((skill) => (
                    <span
                      key={skill}
                      className="rounded-md bg-slate-100 px-2 py-0.5 text-xs text-slate-700"
                    >
                      {skill}
                    </span>
                  ))}
                </div>
              )}
            </article>
          ))}

          {/* Pagination */}
          <div className="flex items-center justify-between rounded-xl border border-slate-200 bg-white px-4 py-3 text-sm">
            <span className="text-slate-600 tabular-nums">
              Page {currentPage} of {totalPages}
            </span>
            <div className="flex gap-2">
              <button
                type="button"
                disabled={offset === 0}
                onClick={() => setOffset((o) => Math.max(0, o - PAGE_SIZE))}
                className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50"
              >
                Previous
              </button>
              <button
                type="button"
                disabled={offset + PAGE_SIZE >= total}
                onClick={() => setOffset((o) => o + PAGE_SIZE)}
                className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50"
              >
                Next
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
