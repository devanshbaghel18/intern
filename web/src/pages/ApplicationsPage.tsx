import { Clock, ExternalLink } from 'lucide-react';
import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { api, ApiError } from '../api/client';
import { EmptyState, ErrorState, LoadingState } from '../components/StateNotice';
import { StatusBadge } from '../components/StatusBadge';
import { toneForApplicationStatus } from '../components/badgeTones';
import {
  getManualStatusTargets,
  type Application,
  type ApplicationDetail,
  type ApplicationEvent,
  type ApplicationStatus,
  type Company,
} from '../types/api';
import { formatDateTime, formatEnumLabel, safeExternalUrl } from '../utils/format';

const ALL_STATUSES: ApplicationStatus[] = [
  'PREPARED',
  'AWAITING_APPROVAL',
  'APPROVED',
  'REJECTED',
  'BROWSER_QUEUED',
  'BROWSER_RUNNING',
  'NEEDS_HUMAN_INTERVENTION',
  'SUBMITTED',
  'SUBMISSION_FAILED',
  'INTERVIEW',
  'OFFER',
  'OUTCOME_REJECTED',
  'WITHDRAWN',
];

const PAGE_SIZE = 20;

export function ApplicationsPage() {
  const [statusFilter, setStatusFilter] = useState<ApplicationStatus | ''>('');
  const [companyFilter, setCompanyFilter] = useState('');
  const [offset, setOffset] = useState(0);

  const [companies, setCompanies] = useState<Company[]>([]);
  const [apps, setApps] = useState<Application[]>([]);
  const [total, setTotal] = useState(0);
  const [selectedId, setSelectedId] = useState<string>('');
  const [detail, setDetail] = useState<ApplicationDetail | null>(null);
  const [events, setEvents] = useState<ApplicationEvent[]>([]);

  const [targetStatus, setTargetStatus] = useState<ApplicationStatus | ''>('');
  const [statusNote, setStatusNote] = useState('');
  const [updatingStatus, setUpdatingStatus] = useState(false);

  const [loading, setLoading] = useState(true);
  const [loadingDetail, setLoadingDetail] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ tone: 'success' | 'error'; text: string } | null>(
    null,
  );

  useEffect(() => {
    void api
      .listCompanies()
      .then(setCompanies)
      .catch(() => {});
  }, []);

  const loadList = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await api.listApplications({
        status: statusFilter || undefined,
        company_id: companyFilter || undefined,
        limit: PAGE_SIZE,
        offset,
      });
      const list = res.items ?? [];
      setApps(list);
      setTotal(res.total ?? 0);
      if (list.length > 0 && (!selectedId || !list.some((a) => a.id === selectedId))) {
        setSelectedId(list[0].id);
      } else if (list.length === 0) {
        setSelectedId('');
        setDetail(null);
        setEvents([]);
      }
    } catch (err) {
      setError(
        err instanceof ApiError ? err.message : 'Failed to load applications.',
      );
    } finally {
      setLoading(false);
    }
  }, [statusFilter, companyFilter, offset, selectedId]);

  useEffect(() => {
    let active = true;
    api
      .listApplications({
        status: statusFilter || undefined,
        company_id: companyFilter || undefined,
        limit: PAGE_SIZE,
        offset,
      })
      .then((res) => {
        if (!active) return;
        const list = res.items ?? [];
        setApps(list);
        setTotal(res.total ?? 0);
        setError(null);
        setSelectedId((prev) => {
          if (list.length === 0) return '';
          if (prev && list.some((a) => a.id === prev)) return prev;
          return list[0].id;
        });
        if (list.length === 0) {
          setDetail(null);
          setEvents([]);
        }
      })
      .catch((err) => {
        if (!active) return;
        setError(
          err instanceof ApiError ? err.message : 'Failed to load applications.',
        );
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [statusFilter, companyFilter, offset]);

  const loadDetailAndEvents = useCallback(async (id: string) => {
    if (!id) return;
    setLoadingDetail(true);
    try {
      const [d, ev] = await Promise.all([
        api.getApplication(id),
        api.getApplicationEvents(id),
      ]);
      setDetail(d);
      setEvents(ev);
      const validTargets = getManualStatusTargets(d.application.status);
      setTargetStatus(validTargets[0] ?? '');
      setStatusNote('');
    } catch (err) {
      setNotice({
        tone: 'error',
        text:
          err instanceof ApiError
            ? err.message
            : 'Failed to load application timeline.',
      });
    } finally {
      setLoadingDetail(false);
    }
  }, []);

  useEffect(() => {
    if (!selectedId) return;
    let active = true;
    Promise.all([
      api.getApplication(selectedId),
      api.getApplicationEvents(selectedId),
    ])
      .then(([d, ev]) => {
        if (!active) return;
        setDetail(d);
        setEvents(ev);
        const validTargets = getManualStatusTargets(d.application.status);
        setTargetStatus(validTargets[0] ?? '');
        setStatusNote('');
      })
      .catch((err) => {
        if (!active) return;
        setNotice({
          tone: 'error',
          text:
            err instanceof ApiError
              ? err.message
              : 'Failed to load application timeline.',
        });
      })
      .finally(() => {
        if (active) setLoadingDetail(false);
      });
    return () => {
      active = false;
    };
  }, [selectedId]);

  async function handleManualStatusUpdate(e: FormEvent) {
    e.preventDefault();
    if (!detail || !targetStatus) return;
    setUpdatingStatus(true);
    setNotice(null);
    try {
      await api.updateApplicationStatus(detail.application.id, {
        status: targetStatus,
        message: statusNote.trim() || undefined,
      });
      setNotice({
        tone: 'success',
        text: `Application status updated to ${targetStatus}.`,
      });
      await loadList();
      await loadDetailAndEvents(detail.application.id);
    } catch (err) {
      setNotice({
        tone: 'error',
        text:
          err instanceof ApiError ? err.message : 'Failed to update status.',
      });
    } finally {
      setUpdatingStatus(false);
    }
  }

  const validManualTargets = detail
    ? getManualStatusTargets(detail.application.status)
    : [];

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight text-slate-900">
            Application Tracker
          </h1>
          <p className="mt-1 text-sm text-slate-600">
            Audit immutable state transitions, confirmation evidence, and
            manual interview/offer outcomes.
          </p>
        </div>

        <div className="flex flex-wrap gap-2">
          <label htmlFor="tracker-status" className="sr-only">
            Filter by status
          </label>
          <select
            id="tracker-status"
            value={statusFilter}
            onChange={(e) => {
              setOffset(0);
              setStatusFilter(e.target.value as ApplicationStatus | '');
            }}
            className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm"
          >
            <option value="">All statuses</option>
            {ALL_STATUSES.map((st) => (
              <option key={st} value={st}>
                {formatEnumLabel(st)}
              </option>
            ))}
          </select>

          <label htmlFor="tracker-company" className="sr-only">
            Filter by company
          </label>
          <select
            id="tracker-company"
            value={companyFilter}
            onChange={(e) => {
              setOffset(0);
              setCompanyFilter(e.target.value);
            }}
            className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm"
          >
            <option value="">All companies</option>
            {companies.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>
        </div>
      </div>

      {notice && (
        <div
          role={notice.tone === 'error' ? 'alert' : 'status'}
          aria-live="polite"
          className={`rounded-xl border px-4 py-3 text-sm ${
            notice.tone === 'error'
              ? 'border-rose-200 bg-rose-50 text-rose-800'
              : 'border-emerald-200 bg-emerald-50 text-emerald-800'
          }`}
        >
          {notice.text}
        </div>
      )}

      {loading && <LoadingState label="Loading applications..." />}
      {!loading && error && (
        <ErrorState
          title="Could not load applications"
          message={error}
          onRetry={() => void loadList()}
        />
      )}

      {!loading && !error && apps.length === 0 && (
        <EmptyState
          title="No applications match this filter"
          description="Applications appear here after you prepare them from an opportunity."
        />
      )}

      {!loading && !error && apps.length > 0 && (
        <div className="grid gap-6 lg:grid-cols-12">
          <div className="space-y-3 lg:col-span-5">
            {apps.map((app) => (
              <button
                key={app.id}
                type="button"
                onClick={() => setSelectedId(app.id)}
                className={`w-full rounded-xl border p-4 text-left transition-colors ${
                  app.id === selectedId
                    ? 'border-indigo-500 bg-indigo-50/50 ring-1 ring-indigo-500'
                    : 'border-slate-200 bg-white hover:border-slate-300'
                }`}
              >
                <div className="flex items-center justify-between gap-2">
                  <StatusBadge tone={toneForApplicationStatus(app.status)}>
                    {app.status}
                  </StatusBadge>
                  <span className="text-xs text-slate-500">
                    {app.execution_mode}
                  </span>
                </div>
                <p className="mt-2 font-mono text-xs text-slate-700">
                  ID: {app.id.slice(0, 8)}
                </p>
                <div className="mt-1 flex items-center justify-between text-xs text-slate-500">
                  <span>Updated {formatDateTime(app.updated_at)}</span>
                  {app.submitted_at && (
                    <span>Submitted {formatDateTime(app.submitted_at)}</span>
                  )}
                </div>
              </button>
            ))}

            <div className="flex items-center justify-between rounded-xl border border-slate-200 bg-white px-4 py-2.5 text-xs">
              <span className="text-slate-600 tabular-nums">
                Showing {offset + 1}–{Math.min(offset + PAGE_SIZE, total)} of{' '}
                {total}
              </span>
              <div className="flex gap-2">
                <button
                  type="button"
                  disabled={offset === 0}
                  onClick={() => setOffset((o) => Math.max(0, o - PAGE_SIZE))}
                  className="rounded-md border border-slate-300 px-2.5 py-1 font-medium disabled:opacity-50"
                >
                  Prev
                </button>
                <button
                  type="button"
                  disabled={offset + PAGE_SIZE >= total}
                  onClick={() => setOffset((o) => o + PAGE_SIZE)}
                  className="rounded-md border border-slate-300 px-2.5 py-1 font-medium disabled:opacity-50"
                >
                  Next
                </button>
              </div>
            </div>
          </div>

          <section className="lg:col-span-7">
            {loadingDetail && <LoadingState label="Loading timeline..." />}

            {!loadingDetail && detail && (
              <div className="space-y-6 rounded-xl border border-slate-200 bg-white p-6">
                <div className="border-b border-slate-100 pb-4">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <h2 className="text-lg font-semibold text-slate-900">
                      {detail.job?.title ?? `Application ${detail.application.id.slice(0, 8)}`}
                    </h2>
                    <StatusBadge
                      tone={toneForApplicationStatus(detail.application.status)}
                    >
                      {detail.application.status}
                    </StatusBadge>
                  </div>
                  <p className="mt-1 text-sm text-slate-600">
                    {detail.job?.company_name || 'Company'}
                    {detail.application.confirmation_ref
                      ? ` · Confirmation Ref: ${detail.application.confirmation_ref}`
                      : ''}
                  </p>
                  {safeExternalUrl(detail.job?.application_url) && (
                    <a
                      href={safeExternalUrl(detail.job?.application_url)}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="mt-2 inline-flex items-center gap-1 text-xs font-medium text-indigo-600 hover:text-indigo-700"
                    >
                      Open application URL
                      <ExternalLink className="h-3 w-3" aria-hidden="true" />
                    </a>
                  )}
                </div>

                {/* Manual Status Update */}
                <div className="rounded-xl border border-slate-200 bg-slate-50 p-4">
                  <h3 className="text-sm font-semibold text-slate-900">
                    Update Outcome / Manual Status
                  </h3>
                  {validManualTargets.length === 0 ? (
                    <p className="mt-1 text-xs text-slate-600">
                      No manual outcome transitions are valid from{' '}
                      <strong>{detail.application.status}</strong>.
                    </p>
                  ) : (
                    <form
                      onSubmit={handleManualStatusUpdate}
                      className="mt-3 grid gap-3 sm:grid-cols-3"
                    >
                      <div>
                        <label
                          htmlFor="manual-status-select"
                          className="block text-xs font-medium text-slate-700"
                        >
                          New Status
                        </label>
                        <select
                          id="manual-status-select"
                          value={targetStatus}
                          onChange={(e) =>
                            setTargetStatus(e.target.value as ApplicationStatus)
                          }
                          className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm"
                        >
                          {validManualTargets.map((st) => (
                            <option key={st} value={st}>
                              {formatEnumLabel(st)}
                            </option>
                          ))}
                        </select>
                      </div>

                      <div>
                        <label
                          htmlFor="manual-status-note"
                          className="block text-xs font-medium text-slate-700"
                        >
                          Note (optional)
                        </label>
                        <input
                          id="manual-status-note"
                          type="text"
                          value={statusNote}
                          onChange={(e) => setStatusNote(e.target.value)}
                          placeholder="e.g. Technical phone screen scheduled"
                          className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm"
                        />
                      </div>

                      <div className="flex items-end">
                        <button
                          type="submit"
                          disabled={updatingStatus || !targetStatus}
                          className="w-full rounded-lg bg-slate-900 px-3.5 py-1.5 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-50"
                        >
                          {updatingStatus ? 'Updating...' : 'Update Status'}
                        </button>
                      </div>
                    </form>
                  )}
                </div>

                {/* Timeline Events */}
                <div>
                  <h3 className="text-sm font-semibold text-slate-900">
                    Audit Timeline ({events.length})
                  </h3>
                  {events.length === 0 ? (
                    <p className="mt-2 text-sm text-slate-500">
                      No timeline events recorded yet.
                    </p>
                  ) : (
                    <ol className="mt-3 space-y-3">
                      {events.map((ev) => (
                        <li
                          key={ev.id}
                          className="rounded-lg border border-slate-200 bg-slate-50/50 p-3.5"
                        >
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex flex-wrap items-center gap-2">
                              <Clock
                                className="h-3.5 w-3.5 text-slate-400"
                                aria-hidden="true"
                              />
                              <span className="text-xs font-semibold text-slate-900">
                                {ev.event_type}
                              </span>
                              {ev.from_status && ev.to_status && (
                                <span className="font-mono text-xs text-indigo-700">
                                  {ev.from_status} &rarr; {ev.to_status}
                                </span>
                              )}
                            </div>
                            <time
                              dateTime={ev.created_at}
                              className="text-xs text-slate-500"
                            >
                              {formatDateTime(ev.created_at)}
                            </time>
                          </div>
                          <p className="mt-1.5 text-sm text-slate-700">
                            {ev.message}
                          </p>
                          <p className="mt-1 text-xs text-slate-500">
                            Actor: {ev.actor_type}
                            {ev.actor_id ? ` (${ev.actor_id})` : ''}
                          </p>
                        </li>
                      ))}
                    </ol>
                  )}
                </div>
              </div>
            )}
          </section>
        </div>
      )}
    </div>
  );
}
