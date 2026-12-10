import {
  ArrowLeft,
  CheckCircle2,
  ExternalLink,
  FilePlus2,
  HelpCircle,
  RefreshCw,
  XCircle,
} from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { api, ApiError } from '../api/client';
import { ErrorState, LoadingState } from '../components/StateNotice';
import { StatusBadge } from '../components/StatusBadge';
import {
  toneForApplicationStatus,
  toneForEligibility,
  toneForPriority,
} from '../components/badgeTones';
import type { JobAssessment, JobWithAssessment } from '../types/api';
import { formatDate, formatDateTime, formatStipend, safeExternalUrl } from '../utils/format';

interface BreakdownBarProps {
  label: string;
  score: number;
  max: number;
}

function BreakdownBar({ label, score, max }: BreakdownBarProps) {
  const pct = Math.min(100, Math.max(0, Math.round((score / max) * 100)));
  return (
    <div>
      <div className="flex items-center justify-between text-xs">
        <span className="font-medium text-slate-700">{label}</span>
        <span className="font-semibold text-slate-900 tabular-nums">
          {score} / {max}
        </span>
      </div>
      <div className="mt-1.5 h-2 w-full overflow-hidden rounded-full bg-slate-100">
        <div
          className="h-full rounded-full bg-indigo-600 transition-all"
          style={{ width: `${pct}%` }}
        />
      </div>
    </div>
  );
}

export function OpportunityDetailPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();

  const [detail, setDetail] = useState<JobWithAssessment | null>(null);
  const [assessment, setAssessment] = useState<JobAssessment | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [actionBusy, setActionBusy] = useState<'prepare' | 'reassess' | null>(null);
  const [actionBanner, setActionBanner] = useState<{
    tone: 'success' | 'error';
    text: string;
  } | null>(null);

  const loadJob = useCallback(async () => {
    if (!id) return;
    setLoading(true);
    setError(null);
    try {
      const jobRes = await api.getJob(id);
      setDetail(jobRes);
      if (jobRes.assessment) {
        setAssessment(jobRes.assessment);
      } else {
        try {
          const assessRes = await api.getJobAssessment(id);
          setAssessment(assessRes);
        } catch {
          setAssessment(null);
        }
      }
    } catch (err) {
      setError(
        err instanceof ApiError ? err.message : 'Failed to load job details.',
      );
    } finally {
      setLoading(false);
    }
  }, [id]);

  useEffect(() => {
    if (!id) return;
    let active = true;
    api
      .getJob(id)
      .then(async (jobRes) => {
        if (!active) return;
        setDetail(jobRes);
        setError(null);
        if (jobRes.assessment) {
          setAssessment(jobRes.assessment);
        } else {
          try {
            const assessRes = await api.getJobAssessment(id);
            if (active) setAssessment(assessRes);
          } catch {
            if (active) setAssessment(null);
          }
        }
      })
      .catch((err) => {
        if (!active) return;
        setError(
          err instanceof ApiError ? err.message : 'Failed to load job details.',
        );
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [id]);

  async function handlePrepare() {
    if (!id) return;
    setActionBusy('prepare');
    setActionBanner(null);
    try {
      const res = await api.prepareApplication(id);
      const appId =
        'id' in res && typeof res.id === 'string'
          ? res.id
          : 'application' in res && res.application?.id
            ? res.application.id
            : null;
      if (appId) {
        setActionBanner({
          tone: 'success',
          text: 'Application prepared. Redirecting to review queue...',
        });
        navigate(`/review?selected=${encodeURIComponent(appId)}`);
      } else {
        setActionBanner({
          tone: 'success',
          text: 'Application preparation queued. Check the Review Queue shortly.',
        });
      }
    } catch (err) {
      setActionBanner({
        tone: 'error',
        text:
          err instanceof ApiError
            ? err.message
            : 'Failed to prepare application.',
      });
    } finally {
      setActionBusy(null);
    }
  }

  async function handleReassess() {
    if (!id) return;
    setActionBusy('reassess');
    setActionBanner(null);
    try {
      const res = await api.reassessJob(id);
      if (res.assessment) {
        setAssessment(res.assessment);
      } else {
        await loadJob();
      }
      setActionBanner({
        tone: 'success',
        text: 'Reassessment completed/queued.',
      });
    } catch (err) {
      setActionBanner({
        tone: 'error',
        text:
          err instanceof ApiError ? err.message : 'Failed to reassess job.',
      });
    } finally {
      setActionBusy(null);
    }
  }

  if (loading) return <LoadingState label="Loading opportunity details..." />;
  if (error || !detail) {
    return (
      <ErrorState
        title="Opportunity not available"
        message={error ?? 'Job record not found.'}
        onRetry={() => void loadJob()}
      />
    );
  }

  const { job, application_status } = detail;

  return (
    <div className="space-y-6">
      <div>
        <Link
          to="/opportunities"
          className="inline-flex items-center gap-1.5 text-xs font-medium text-slate-600 hover:text-slate-900"
        >
          <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
          Back to Opportunity Explorer
        </Link>

        <div className="mt-3 flex flex-wrap items-start justify-between gap-4">
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="text-2xl font-semibold tracking-tight text-slate-900">
                {job.title}
              </h1>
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
                <StatusBadge tone={toneForApplicationStatus(application_status)}>
                  Application: {application_status}
                </StatusBadge>
              )}
            </div>
            <p className="mt-1 text-sm text-slate-600">
              {job.company_name || 'Company'} &middot;{' '}
              {job.normalized_locations?.length
                ? job.normalized_locations.join(', ')
                : job.location_raw || 'Location unspecified'}{' '}
              &middot; <span className="capitalize">{job.work_mode}</span> &middot;{' '}
              {formatStipend(
                job.stipend_amount,
                job.stipend_currency,
                job.stipend_period,
              )}
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {safeExternalUrl(job.official_job_url) && (
              <a
                href={safeExternalUrl(job.official_job_url)}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50"
              >
                Official posting
                <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
              </a>
            )}
            <button
              type="button"
              onClick={() => void handleReassess()}
              disabled={actionBusy !== null}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
            >
              <RefreshCw
                className={`h-3.5 w-3.5 ${actionBusy === 'reassess' ? 'animate-spin' : ''}`}
                aria-hidden="true"
              />
              Reassess
            </button>
            <button
              type="button"
              onClick={() => void handlePrepare()}
              disabled={actionBusy !== null}
              className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-700 disabled:opacity-50"
            >
              <FilePlus2 className="h-3.5 w-3.5" aria-hidden="true" />
              {actionBusy === 'prepare' ? 'Preparing...' : 'Prepare Application'}
            </button>
          </div>
        </div>
      </div>

      {actionBanner && (
        <div
          role={actionBanner.tone === 'error' ? 'alert' : 'status'}
          aria-live="polite"
          className={`rounded-xl border px-4 py-3 text-sm ${
            actionBanner.tone === 'error'
              ? 'border-rose-200 bg-rose-50 text-rose-800'
              : 'border-emerald-200 bg-emerald-50 text-emerald-800'
          }`}
        >
          {actionBanner.text}
        </div>
      )}

      {/* Assessment & Scoring Grid */}
      {assessment ? (
        <div className="grid gap-6 lg:grid-cols-3">
          {/* 30/25/20/15/10 Score Breakdown */}
          <section
            aria-labelledby="score-breakdown-heading"
            className="rounded-xl border border-slate-200 bg-white p-5"
          >
            <div className="flex items-baseline justify-between">
              <h2
                id="score-breakdown-heading"
                className="text-sm font-semibold text-slate-900"
              >
                Score Breakdown
              </h2>
              <span className="text-xl font-bold text-indigo-700 tabular-nums">
                {assessment.match_score} / 100
              </span>
            </div>
            <p className="mt-1 text-xs text-slate-500">
              Confidence: {Math.round(assessment.confidence * 100)}%
              {assessment.model_version ? ` · ${assessment.model_version}` : ''}
            </p>

            <div className="mt-4 space-y-3.5">
              <BreakdownBar
                label="Technical Skills"
                score={assessment.score_breakdown.technical_skills}
                max={30}
              />
              <BreakdownBar
                label="Responsibility Alignment"
                score={assessment.score_breakdown.responsibility}
                max={25}
              />
              <BreakdownBar
                label="Education & Experience"
                score={assessment.score_breakdown.education_experience}
                max={20}
              />
              <BreakdownBar
                label="Preferred Role Fit"
                score={assessment.score_breakdown.preferred_role}
                max={15}
              />
              <BreakdownBar
                label="Company Preference"
                score={assessment.score_breakdown.company_preference}
                max={10}
              />
            </div>
          </section>

          {/* Strengths, Missing Skills, Rejection Reasons, Unknown Conditions */}
          <section
            aria-labelledby="assessment-signals-heading"
            className="space-y-4 rounded-xl border border-slate-200 bg-white p-5 lg:col-span-2"
          >
            <h2
              id="assessment-signals-heading"
              className="text-sm font-semibold text-slate-900"
            >
              Evaluation Signals
            </h2>

            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <h3 className="text-xs font-semibold tracking-wide text-emerald-700 uppercase">
                  Candidate Strengths
                </h3>
                {assessment.candidate_strengths?.length ? (
                  <ul className="mt-2 list-disc space-y-1 pl-4 text-sm text-slate-700">
                    {assessment.candidate_strengths.map((s, i) => (
                      <li key={i}>{s}</li>
                    ))}
                  </ul>
                ) : (
                  <p className="mt-1 text-xs text-slate-500">None recorded.</p>
                )}
              </div>

              <div>
                <h3 className="text-xs font-semibold tracking-wide text-amber-700 uppercase">
                  Missing Skills
                </h3>
                {assessment.missing_skills?.length ? (
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {assessment.missing_skills.map((s) => (
                      <StatusBadge key={s} tone="amber">
                        {s}
                      </StatusBadge>
                    ))}
                  </div>
                ) : (
                  <p className="mt-1 text-xs text-slate-500">None detected.</p>
                )}
              </div>

              <div>
                <h3 className="text-xs font-semibold tracking-wide text-rose-700 uppercase">
                  Rejection Reasons
                </h3>
                {assessment.rejection_reasons?.length ? (
                  <ul className="mt-2 list-disc space-y-1 pl-4 text-sm text-rose-800">
                    {assessment.rejection_reasons.map((r, i) => (
                      <li key={i}>{r}</li>
                    ))}
                  </ul>
                ) : (
                  <p className="mt-1 text-xs text-slate-500">
                    No hard eligibility failures.
                  </p>
                )}
              </div>

              <div>
                <h3 className="text-xs font-semibold tracking-wide text-slate-700 uppercase">
                  Unknown Conditions
                </h3>
                {assessment.unknown_conditions?.length ? (
                  <ul className="mt-2 list-disc space-y-1 pl-4 text-sm text-amber-900">
                    {assessment.unknown_conditions.map((u, i) => (
                      <li key={i}>{u}</li>
                    ))}
                  </ul>
                ) : (
                  <p className="mt-1 text-xs text-slate-500">
                    All checked conditions resolved.
                  </p>
                )}
              </div>
            </div>

            {assessment.matched_skills?.length > 0 && (
              <div className="border-t border-slate-100 pt-3">
                <h3 className="text-xs font-semibold tracking-wide text-slate-600 uppercase">
                  Matched Skills
                </h3>
                <div className="mt-2 flex flex-wrap gap-1.5">
                  {assessment.matched_skills.map((skill) => (
                    <StatusBadge key={skill} tone="emerald">
                      {skill}
                    </StatusBadge>
                  ))}
                </div>
              </div>
            )}
          </section>
        </div>
      ) : (
        <div className="rounded-xl border border-slate-200 bg-white p-5 text-sm text-slate-600">
          No current assessment is stored for this opportunity yet. Click{' '}
          <strong>Reassess</strong> to run deterministic + LLM evaluation.
        </div>
      )}

      {/* Requirement Checks */}
      {assessment && assessment.requirement_checks?.length > 0 && (
        <section
          aria-labelledby="req-checks-heading"
          className="rounded-xl border border-slate-200 bg-white p-5"
        >
          <h2
            id="req-checks-heading"
            className="text-sm font-semibold text-slate-900"
          >
            Deterministic Requirement Checks
          </h2>
          <div className="mt-3 overflow-x-auto">
            <table className="w-full border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-slate-200 text-xs font-medium text-slate-500 uppercase">
                  <th className="py-2 pr-4">Rule</th>
                  <th className="py-2 pr-4">Outcome</th>
                  <th className="py-2 pr-4">Reason</th>
                  <th className="py-2">Evidence</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {assessment.requirement_checks.map((chk, idx) => (
                  <tr key={`${chk.rule}-${idx}`}>
                    <td className="py-2.5 pr-4 font-medium text-slate-900">
                      {chk.rule}
                    </td>
                    <td className="py-2.5 pr-4">
                      <StatusBadge tone={toneForEligibility(chk.outcome)}>
                        {chk.outcome === 'PASS' && (
                          <CheckCircle2 className="h-3 w-3" aria-hidden="true" />
                        )}
                        {chk.outcome === 'FAIL' && (
                          <XCircle className="h-3 w-3" aria-hidden="true" />
                        )}
                        {(chk.outcome === 'UNKNOWN' ||
                          chk.outcome === 'NEEDS_REVIEW') && (
                          <HelpCircle className="h-3 w-3" aria-hidden="true" />
                        )}
                        {chk.outcome}
                      </StatusBadge>
                    </td>
                    <td className="py-2.5 pr-4 text-slate-700">{chk.reason}</td>
                    <td className="py-2.5 text-xs text-slate-500">
                      {chk.evidence || '—'}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* Job Metadata & Description */}
      <div className="grid gap-6 lg:grid-cols-3">
        <section
          aria-labelledby="job-meta-heading"
          className="rounded-xl border border-slate-200 bg-white p-5"
        >
          <h2 id="job-meta-heading" className="text-sm font-semibold text-slate-900">
            Posting Metadata
          </h2>
          <dl className="mt-3 space-y-2.5 text-sm">
            <div className="flex justify-between gap-2">
              <dt className="text-slate-500">Publication</dt>
              <dd className="font-medium text-slate-900 capitalize">
                {job.publication_status}
              </dd>
            </div>
            <div className="flex justify-between gap-2">
              <dt className="text-slate-500">Verification</dt>
              <dd className="font-medium text-slate-900 capitalize">
                {job.verification_status}
              </dd>
            </div>
            <div className="flex justify-between gap-2">
              <dt className="text-slate-500">Last Verified</dt>
              <dd className="text-slate-900">{formatDateTime(job.last_verified_at)}</dd>
            </div>
            <div className="flex justify-between gap-2">
              <dt className="text-slate-500">Posted</dt>
              <dd className="text-slate-900">{formatDate(job.posting_date)}</dd>
            </div>
            <div className="flex justify-between gap-2">
              <dt className="text-slate-500">Deadline</dt>
              <dd className="text-slate-900">{formatDate(job.deadline)}</dd>
            </div>
            <div className="flex justify-between gap-2">
              <dt className="text-slate-500">Academic Years</dt>
              <dd className="text-slate-900">
                {job.eligible_academic_years?.length
                  ? job.eligible_academic_years.join(', ')
                  : 'Unspecified'}
              </dd>
            </div>
            <div className="flex justify-between gap-2">
              <dt className="text-slate-500">Graduation Years</dt>
              <dd className="text-slate-900">
                {job.eligible_graduation_years?.length
                  ? job.eligible_graduation_years.join(', ')
                  : 'Unspecified'}
              </dd>
            </div>
          </dl>
        </section>

        <section
          aria-labelledby="job-desc-heading"
          className="rounded-xl border border-slate-200 bg-white p-5 lg:col-span-2"
        >
          <h2 id="job-desc-heading" className="text-sm font-semibold text-slate-900">
            Job Description
          </h2>
          <div className="mt-3 max-h-[32rem] overflow-y-auto whitespace-pre-wrap text-sm leading-relaxed text-slate-700">
            {job.description || 'No description captured.'}
          </div>
        </section>
      </div>
    </div>
  );
}
