import {
  AlertTriangle,
  Check,
  RefreshCw,
  Save,
  ShieldAlert,
  XCircle,
} from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { api, ApiError } from '../api/client';
import { ModalDialog } from '../components/ModalDialog';
import { EmptyState, ErrorState, LoadingState } from '../components/StateNotice';
import { StatusBadge } from '../components/StatusBadge';
import {
  toneForApplicationStatus,
  toneForClassification,
} from '../components/badgeTones';
import type {
  Application,
  ApplicationAnswer,
  ApplicationDetail,
  ApplicationStatus,
  UnknownFormField,
} from '../types/api';
import { formatDateTime, formatEnumLabel } from '../utils/format';

const QUEUE_STATUS_OPTIONS: Array<{ value: ApplicationStatus | ''; label: string }> = [
  { value: 'AWAITING_APPROVAL', label: 'Awaiting Approval' },
  { value: 'PREPARED', label: 'Prepared' },
  { value: 'NEEDS_HUMAN_INTERVENTION', label: 'Needs Human Intervention' },
  { value: 'SUBMISSION_FAILED', label: 'Submission Failed' },
  { value: '', label: 'All Queue Statuses' },
];

function normalizeUnknownFields(raw: unknown): UnknownFormField[] {
  if (!raw) return [];
  if (Array.isArray(raw)) {
    return raw.filter((x): x is UnknownFormField => Boolean(x && typeof x === 'object'));
  }
  if (typeof raw === 'object') {
    const entries = Object.entries(raw as Record<string, unknown>);
    return entries.map(([k, v]) =>
      typeof v === 'object' && v !== null
        ? { field_name: k, ...(v as Record<string, unknown>) }
        : { field_name: k, reason: String(v) },
    );
  }
  return [];
}

export function ReviewQueuePage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const initialSelected = searchParams.get('selected') ?? '';

  const [statusFilter, setStatusFilter] = useState<ApplicationStatus | ''>(
    initialSelected ? '' : 'AWAITING_APPROVAL',
  );
  const [apps, setApps] = useState<Application[]>([]);
  const [selectedId, setSelectedId] = useState<string>(initialSelected);
  const [detail, setDetail] = useState<ApplicationDetail | null>(null);

  const [coverLetter, setCoverLetter] = useState('');
  const [draftAnswers, setDraftAnswers] = useState<
    Record<string, { answer_text: string; human_approved: boolean }>
  >({});

  const [loadingList, setLoadingList] = useState(true);
  const [loadingDetail, setLoadingDetail] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ tone: 'success' | 'error'; text: string } | null>(
    null,
  );

  // Reject dialog
  const [rejectModalOpen, setRejectModalOpen] = useState(false);
  const [rejectReason, setRejectReason] = useState('');

  const loadQueue = useCallback(async () => {
    setLoadingList(true);
    setError(null);
    try {
      const res = await api.listApplications({
        status: statusFilter || undefined,
        limit: 50,
        offset: 0,
      });
      const list = res.items ?? [];
      setApps(list);
      if (list.length > 0 && (!selectedId || !list.some((a) => a.id === selectedId))) {
        setSelectedId(list[0].id);
      } else if (list.length === 0) {
        setSelectedId('');
        setDetail(null);
      }
    } catch (err) {
      setError(
        err instanceof ApiError ? err.message : 'Failed to load review queue.',
      );
    } finally {
      setLoadingList(false);
    }
  }, [statusFilter, selectedId]);

  useEffect(() => {
    let active = true;
    api
      .listApplications({
        status: statusFilter || undefined,
        limit: 50,
        offset: 0,
      })
      .then((res) => {
        if (!active) return;
        const list = res.items ?? [];
        setApps(list);
        setError(null);
        setSelectedId((prev) => {
          if (list.length === 0) return '';
          if (prev && list.some((a) => a.id === prev)) return prev;
          return list[0].id;
        });
        if (list.length === 0) {
          setDetail(null);
        }
      })
      .catch((err) => {
        if (!active) return;
        setError(
          err instanceof ApiError ? err.message : 'Failed to load review queue.',
        );
      })
      .finally(() => {
        if (active) setLoadingList(false);
      });
    return () => {
      active = false;
    };
  }, [statusFilter]);

  const loadDetail = useCallback(async (appId: string) => {
    if (!appId) return;
    setLoadingDetail(true);
    try {
      const d = await api.getApplication(appId);
      setDetail(d);
      setCoverLetter(d.application.cover_letter ?? '');
      const map: Record<string, { answer_text: string; human_approved: boolean }> = {};
      for (const ans of d.answers ?? []) {
        map[ans.id] = {
          answer_text: ans.answer_text ?? '',
          human_approved: ans.human_approved,
        };
      }
      setDraftAnswers(map);
    } catch (err) {
      setNotice({
        tone: 'error',
        text:
          err instanceof ApiError
            ? err.message
            : 'Failed to load application details.',
      });
    } finally {
      setLoadingDetail(false);
    }
  }, []);

  useEffect(() => {
    if (!selectedId) return;
    let active = true;
    api
      .getApplication(selectedId)
      .then((d) => {
        if (!active) return;
        setDetail(d);
        setCoverLetter(d.application.cover_letter ?? '');
        const map: Record<string, { answer_text: string; human_approved: boolean }> =
          {};
        for (const ans of d.answers ?? []) {
          map[ans.id] = {
            answer_text: ans.answer_text ?? '',
            human_approved: ans.human_approved,
          };
        }
        setDraftAnswers(map);
      })
      .catch((err) => {
        if (!active) return;
        setNotice({
          tone: 'error',
          text:
            err instanceof ApiError
              ? err.message
              : 'Failed to load application details.',
        });
      })
      .finally(() => {
        if (active) setLoadingDetail(false);
      });
    return () => {
      active = false;
    };
  }, [selectedId]);

  useEffect(() => {
    if (selectedId && searchParams.get('selected') !== selectedId) {
      setSearchParams({ selected: selectedId }, { replace: true });
    }
  }, [selectedId, searchParams, setSearchParams]);

  function updateAnswerDraft(
    ans: ApplicationAnswer,
    patch: Partial<{ answer_text: string; human_approved: boolean }>,
  ) {
    setDraftAnswers((prev) => ({
      ...prev,
      [ans.id]: {
        answer_text: prev[ans.id]?.answer_text ?? ans.answer_text ?? '',
        human_approved: prev[ans.id]?.human_approved ?? ans.human_approved,
        ...patch,
      },
    }));
  }

  async function handleSaveDraft(): Promise<boolean> {
    if (!detail) return false;
    setBusyAction('save');
    setNotice(null);
    try {
      const updated = await api.updateApplicationDraft(detail.application.id, {
        cover_letter: coverLetter,
        answers: (detail.answers ?? []).map((ans) => ({
          id: ans.id,
          question_key: ans.question_key,
          question_text: ans.question_text,
          answer_text: draftAnswers[ans.id]?.answer_text ?? ans.answer_text ?? '',
          approve: draftAnswers[ans.id]?.human_approved ?? ans.human_approved,
        })),
      });
      if ('application' in updated) {
        setDetail(updated);
      } else {
        await loadDetail(detail.application.id);
      }
      setNotice({ tone: 'success', text: 'Draft cover letter and answers saved.' });
      return true;
    } catch (err) {
      setNotice({
        tone: 'error',
        text: err instanceof ApiError ? err.message : 'Failed to save draft.',
      });
      return false;
    } finally {
      setBusyAction(null);
    }
  }

  async function handleApprove() {
    if (!detail) return;
    setBusyAction('approve');
    setNotice(null);
    try {
      const res = await api.approveApplication(detail.application.id);
      const authIssued =
        'authorization_issued' in res ? res.authorization_issued : false;
      setNotice({
        tone: 'success',
        text: authIssued
          ? 'Application approved and submission authorization issued.'
          : 'Application approved. Policy engine updated queue state.',
      });
      await loadQueue();
      await loadDetail(detail.application.id);
    } catch (err) {
      setNotice({
        tone: 'error',
        text: err instanceof ApiError ? err.message : 'Approval failed.',
      });
    } finally {
      setBusyAction(null);
    }
  }

  async function handleReject() {
    if (!detail) return;
    setBusyAction('reject');
    setNotice(null);
    try {
      await api.rejectApplication(
        detail.application.id,
        rejectReason.trim() || 'Rejected by user during review',
      );
      setRejectModalOpen(false);
      setRejectReason('');
      setNotice({ tone: 'success', text: 'Application rejected.' });
      await loadQueue();
    } catch (err) {
      setNotice({
        tone: 'error',
        text: err instanceof ApiError ? err.message : 'Reject failed.',
      });
    } finally {
      setBusyAction(null);
    }
  }

  async function handleRegenerate() {
    if (!detail) return;
    setBusyAction('regenerate');
    setNotice(null);
    try {
      await api.regenerateApplication(detail.application.id);
      await loadDetail(detail.application.id);
      setNotice({
        tone: 'success',
        text: 'Draft cover letter and answers regenerated.',
      });
    } catch (err) {
      setNotice({
        tone: 'error',
        text: err instanceof ApiError ? err.message : 'Regeneration failed.',
      });
    } finally {
      setBusyAction(null);
    }
  }

  const unknownFields = detail
    ? [
        ...normalizeUnknownFields(detail.application.unknown_fields),
        ...normalizeUnknownFields(detail.latest_browser_task?.result?.unknown_fields),
      ]
    : [];

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight text-slate-900">
            Application Review Queue
          </h1>
          <p className="mt-1 text-sm text-slate-600">
            Inspect grounded drafts, resolve unknown fields, and approve or
            reject before browser execution.
          </p>
        </div>

        <div className="flex items-center gap-2">
          <label htmlFor="review-status-filter" className="sr-only">
            Filter queue by status
          </label>
          <select
            id="review-status-filter"
            value={statusFilter}
            onChange={(e) =>
              setStatusFilter(e.target.value as ApplicationStatus | '')
            }
            className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm"
          >
            {QUEUE_STATUS_OPTIONS.map((opt) => (
              <option key={opt.label} value={opt.value}>
                {opt.label}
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

      {loadingList && <LoadingState label="Loading application review queue..." />}
      {!loadingList && error && (
        <ErrorState
          title="Could not load review queue"
          message={error}
          onRetry={() => void loadQueue()}
        />
      )}

      {!loadingList && !error && apps.length === 0 && (
        <EmptyState
          title="Review queue is empty"
          description="Prepare an application from Opportunity Explorer or switch the status filter."
          action={
            <Link
              to="/opportunities"
              className="rounded-lg bg-indigo-600 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-700"
            >
              Browse Opportunities
            </Link>
          }
        />
      )}

      {!loadingList && !error && apps.length > 0 && (
        <div className="grid gap-6 lg:grid-cols-12">
          {/* Left Queue List */}
          <aside
            aria-label="Applications in queue"
            className="space-y-2 lg:col-span-4"
          >
            {apps.map((app) => {
              const selected = app.id === selectedId;
              return (
                <button
                  key={app.id}
                  type="button"
                  onClick={() => setSelectedId(app.id)}
                  className={`w-full rounded-xl border p-4 text-left transition-colors ${
                    selected
                      ? 'border-indigo-500 bg-indigo-50/50 ring-1 ring-indigo-500'
                      : 'border-slate-200 bg-white hover:border-slate-300'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <StatusBadge tone={toneForApplicationStatus(app.status)}>
                      {formatEnumLabel(app.status)}
                    </StatusBadge>
                    <span className="text-xs font-medium text-slate-500">
                      {app.execution_mode}
                    </span>
                  </div>
                  <p className="mt-2 truncate font-mono text-xs text-slate-700">
                    App #{app.id.slice(0, 8)}
                  </p>
                  <p className="mt-1 text-xs text-slate-500">
                    Updated {formatDateTime(app.updated_at)}
                  </p>
                  {app.warnings?.length > 0 && (
                    <p className="mt-1.5 flex items-center gap-1 text-xs font-medium text-amber-700">
                      <AlertTriangle className="h-3.5 w-3.5" aria-hidden="true" />
                      {app.warnings.length} warning(s)
                    </p>
                  )}
                </button>
              );
            })}
          </aside>

          {/* Right Detail Editor */}
          <section className="lg:col-span-8">
            {loadingDetail && <LoadingState label="Loading draft details..." />}

            {!loadingDetail && detail && (
              <div className="space-y-5 rounded-xl border border-slate-200 bg-white p-6">
                <div className="flex flex-wrap items-start justify-between gap-4 border-b border-slate-100 pb-4">
                  <div>
                    <div className="flex flex-wrap items-center gap-2">
                      <h2 className="text-lg font-semibold text-slate-900">
                        {detail.job?.title ?? `Application ${detail.application.id.slice(0, 8)}`}
                      </h2>
                      <StatusBadge
                        tone={toneForApplicationStatus(detail.application.status)}
                      >
                        {detail.application.status}
                      </StatusBadge>
                      <StatusBadge tone="indigo">
                        {detail.application.execution_mode}
                      </StatusBadge>
                    </div>
                    <p className="mt-1 text-sm text-slate-600">
                      {detail.job?.company_name ? `${detail.job.company_name} · ` : ''}
                      Resume:{' '}
                      {detail.resume
                        ? `${detail.resume.name} (${detail.resume.file_name})`
                        : 'No resume linked'}
                    </p>
                  </div>

                  <div className="flex flex-wrap gap-2">
                    <button
                      type="button"
                      disabled={busyAction !== null}
                      onClick={() => void handleRegenerate()}
                      className="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                    >
                      <RefreshCw
                        className={`h-3.5 w-3.5 ${busyAction === 'regenerate' ? 'animate-spin' : ''}`}
                        aria-hidden="true"
                      />
                      Regenerate
                    </button>
                    <button
                      type="button"
                      disabled={busyAction !== null}
                      onClick={() => void handleSaveDraft()}
                      className="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                    >
                      <Save className="h-3.5 w-3.5" aria-hidden="true" />
                      Save Draft
                    </button>
                    <button
                      type="button"
                      disabled={busyAction !== null}
                      onClick={() => setRejectModalOpen(true)}
                      className="inline-flex items-center gap-1.5 rounded-lg border border-rose-300 bg-white px-3 py-1.5 text-xs font-medium text-rose-700 hover:bg-rose-50 disabled:opacity-50"
                    >
                      <XCircle className="h-3.5 w-3.5" aria-hidden="true" />
                      Reject
                    </button>
                    <button
                      type="button"
                      disabled={busyAction !== null}
                      onClick={() => void handleApprove()}
                      className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-600 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-emerald-700 disabled:opacity-50"
                    >
                      <Check className="h-3.5 w-3.5" aria-hidden="true" />
                      {busyAction === 'approve' ? 'Approving...' : 'Approve'}
                    </button>
                  </div>
                </div>

                {/* Warnings & Unknown Fields */}
                {(detail.application.warnings?.length > 0 ||
                  unknownFields.length > 0 ||
                  detail.latest_browser_task?.intervention_reason) && (
                  <div className="space-y-3 rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-950">
                    {detail.latest_browser_task?.intervention_reason && (
                      <div className="flex items-start gap-2">
                        <ShieldAlert
                          className="mt-0.5 h-4 w-4 shrink-0 text-amber-700"
                          aria-hidden="true"
                        />
                        <div>
                          <p className="font-semibold">
                            Browser Intervention Required:{' '}
                            {detail.latest_browser_task.intervention_reason}
                          </p>
                          <p className="text-xs text-amber-800">
                            Task status: {detail.latest_browser_task.status}
                          </p>
                        </div>
                      </div>
                    )}

                    {detail.application.warnings?.length > 0 && (
                      <div>
                        <p className="text-xs font-semibold uppercase">Warnings</p>
                        <ul className="mt-1 list-disc space-y-0.5 pl-4 text-xs">
                          {detail.application.warnings.map((w, idx) => (
                            <li key={idx}>{w}</li>
                          ))}
                        </ul>
                      </div>
                    )}

                    {unknownFields.length > 0 && (
                      <div>
                        <p className="text-xs font-semibold uppercase">
                          Unknown / Unmapped Fields
                        </p>
                        <ul className="mt-1 space-y-1 text-xs">
                          {unknownFields.map((uf, idx) => (
                            <li
                              key={idx}
                              className="rounded-md bg-white/70 px-2.5 py-1.5 text-amber-950"
                            >
                              <strong>
                                {uf.field_label || uf.label || uf.field_name || 'Field'}
                              </strong>
                              {uf.field_type ? ` (${uf.field_type})` : ''}
                              {uf.required ? ' [Required]' : ''}
                              {uf.reason ? ` — ${uf.reason}` : ''}
                            </li>
                          ))}
                        </ul>
                      </div>
                    )}
                  </div>
                )}

                {/* Cover Letter */}
                <div>
                  <label
                    htmlFor="review-cover-letter"
                    className="block text-sm font-medium text-slate-900"
                  >
                    Cover Letter
                  </label>
                  <textarea
                    id="review-cover-letter"
                    rows={7}
                    value={coverLetter}
                    onChange={(e) => setCoverLetter(e.target.value)}
                    placeholder="No cover letter drafted yet."
                    className="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm leading-relaxed text-slate-900"
                  />
                </div>

                {/* Screening Answers */}
                <div>
                  <h3 className="text-sm font-semibold text-slate-900">
                    Application Questions &amp; Grounded Answers
                  </h3>
                  {(!detail.answers || detail.answers.length === 0) && (
                    <p className="mt-2 text-sm text-slate-500">
                      No custom screening questions attached to this application.
                    </p>
                  )}
                  <div className="mt-3 space-y-4">
                    {(detail.answers ?? []).map((ans) => {
                      const draft = draftAnswers[ans.id] ?? {
                        answer_text: ans.answer_text ?? '',
                        human_approved: ans.human_approved,
                      };
                      return (
                        <div
                          key={ans.id}
                          className="rounded-xl border border-slate-200 bg-slate-50/70 p-4"
                        >
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <span className="text-sm font-medium text-slate-900">
                              {ans.question_text}
                            </span>
                            <div className="flex items-center gap-2">
                              <StatusBadge
                                tone={toneForClassification(ans.classification)}
                              >
                                {ans.classification}
                              </StatusBadge>
                              <span className="text-xs text-slate-500">
                                {Math.round(ans.confidence * 100)}% conf
                              </span>
                            </div>
                          </div>

                          <label
                            htmlFor={`ans-${ans.id}`}
                            className="mt-1 block font-mono text-xs text-slate-500"
                          >
                            Key: {ans.question_key} · Facts:{' '}
                            {ans.supporting_fact_ids?.length ?? 0}
                          </label>
                          <textarea
                            id={`ans-${ans.id}`}
                            rows={3}
                            value={draft.answer_text}
                            onChange={(e) =>
                              updateAnswerDraft(ans, {
                                answer_text: e.target.value,
                              })
                            }
                            className="mt-2 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900"
                          />

                          <label className="mt-2 inline-flex items-center gap-2 text-xs font-medium text-slate-700">
                            <input
                              type="checkbox"
                              checked={draft.human_approved}
                              onChange={(e) =>
                                updateAnswerDraft(ans, {
                                  human_approved: e.target.checked,
                                })
                              }
                              className="h-4 w-4 rounded border-slate-300 text-indigo-600"
                            />
                            Human approved for submission
                          </label>
                        </div>
                      );
                    })}
                  </div>
                </div>
              </div>
            )}
          </section>
        </div>
      )}

      <ModalDialog
        open={rejectModalOpen}
        onClose={() => setRejectModalOpen(false)}
        title="Reject Application"
        description="Provide an optional reason for rejecting this drafted application."
      >
        <div className="space-y-4">
          <div>
            <label
              htmlFor="reject-reason"
              className="block text-xs font-medium text-slate-700"
            >
              Reason
            </label>
            <textarea
              id="reject-reason"
              rows={3}
              value={rejectReason}
              onChange={(e) => setRejectReason(e.target.value)}
              placeholder="e.g. Role scope mismatch or insufficient details"
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>
          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setRejectModalOpen(false)}
              className="rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              Cancel
            </button>
            <button
              type="button"
              disabled={busyAction === 'reject'}
              onClick={() => void handleReject()}
              className="rounded-lg bg-rose-600 px-4 py-2 text-sm font-semibold text-white hover:bg-rose-700 disabled:opacity-50"
            >
              {busyAction === 'reject' ? 'Rejecting...' : 'Confirm Reject'}
            </button>
          </div>
        </div>
      </ModalDialog>
    </div>
  );
}
