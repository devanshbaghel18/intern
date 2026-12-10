import {
  AlertTriangle,
  CheckCircle2,
  Clock,
  PauseCircle,
  RefreshCw,
  XCircle,
} from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, ApiError } from '../api/client';
import { EmptyState, ErrorState, LoadingState } from '../components/StateNotice';
import { StatusBadge } from '../components/StatusBadge';
import type {
  ActivityItem,
  ApplicationStats,
  ControlStatus,
  JobStats,
} from '../types/api';
import { formatDateTime } from '../utils/format';

interface OverviewData {
  jobStats: JobStats;
  appStats: ApplicationStats;
  controlStatus: ControlStatus;
  activity: ActivityItem[];
}

function HealthPill({ label, healthy }: { label: string; healthy: boolean }) {
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium ${
        healthy
          ? 'border-emerald-200 bg-emerald-50 text-emerald-800'
          : 'border-rose-200 bg-rose-50 text-rose-800'
      }`}
    >
      {healthy ? (
        <CheckCircle2 className="h-3.5 w-3.5 text-emerald-600" aria-hidden="true" />
      ) : (
        <XCircle className="h-3.5 w-3.5 text-rose-600" aria-hidden="true" />
      )}
      {label}: {healthy ? 'Healthy' : 'Unavailable'}
    </span>
  );
}

function StatCard({
  label,
  value,
  subtext,
  accentClass = 'text-slate-900',
}: {
  label: string;
  value: number | string;
  subtext?: string;
  accentClass?: string;
}) {
  return (
    <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-2xs">
      <p className="text-xs font-medium text-slate-500">{label}</p>
      <p className={`mt-1.5 text-2xl font-semibold tabular-nums ${accentClass}`}>
        {value}
      </p>
      {subtext && <p className="mt-1 text-xs text-slate-500">{subtext}</p>}
    </div>
  );
}

export function OverviewPage() {
  const [data, setData] = useState<OverviewData | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const loadOverview = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [jobStats, appStats, controlStatus, activity] = await Promise.all([
        api.getJobStats(),
        api.getApplicationStats(),
        api.getControlStatus(),
        api.getActivity(),
      ]);
      setData({ jobStats, appStats, controlStatus, activity });
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err.message
          : 'Failed to load live dashboard metrics from backend.',
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    let active = true;
    Promise.all([
      api.getJobStats(),
      api.getApplicationStats(),
      api.getControlStatus(),
      api.getActivity(),
    ])
      .then(([jobStats, appStats, controlStatus, activity]) => {
        if (!active) return;
        setData({ jobStats, appStats, controlStatus, activity });
        setError(null);
      })
      .catch((err) => {
        if (!active) return;
        setError(
          err instanceof ApiError
            ? err.message
            : 'Failed to load live dashboard metrics from backend.',
        );
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight text-slate-900">
            Overview
          </h1>
          <p className="mt-1 text-sm text-slate-600">
            Live discovery, eligibility evaluation, and application pipeline status.
          </p>
        </div>
        <button
          type="button"
          onClick={() => void loadOverview()}
          disabled={loading}
          className="inline-flex items-center gap-2 rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-60"
        >
          <RefreshCw
            className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`}
            aria-hidden="true"
          />
          Refresh
        </button>
      </div>

      {loading && !data && <LoadingState label="Loading live dashboard stats..." />}

      {error && !data && (
        <ErrorState
          title="Could not load dashboard metrics"
          message={error}
          onRetry={() => void loadOverview()}
        />
      )}

      {data && (
        <>
          {error && (
            <ErrorState
              title="Refresh failed"
              message={error}
              onRetry={() => void loadOverview()}
            />
          )}

          {data.controlStatus.alerts.length > 0 && (
            <section
              aria-label="System alerts"
              className="rounded-xl border border-amber-200 bg-amber-50 px-5 py-4 text-amber-900"
            >
              <div className="flex items-start gap-3">
                <AlertTriangle
                  className="mt-0.5 h-5 w-5 shrink-0 text-amber-600"
                  aria-hidden="true"
                />
                <div className="space-y-1">
                  <h2 className="text-sm font-semibold">Active Control Alerts</h2>
                  <ul className="list-disc space-y-0.5 pl-4 text-sm">
                    {data.controlStatus.alerts.map((alert, i) => (
                      <li key={i}>{alert}</li>
                    ))}
                  </ul>
                </div>
              </div>
            </section>
          )}

          {/* Control Plane Summary */}
          <section
            aria-labelledby="system-health-heading"
            className="rounded-xl border border-slate-200 bg-white p-5"
          >
            <div className="flex flex-wrap items-center justify-between gap-3">
              <h2
                id="system-health-heading"
                className="text-sm font-semibold text-slate-900"
              >
                Control Plane &amp; System Health
              </h2>
              <Link
                to="/control"
                className="text-xs font-medium text-indigo-600 hover:text-indigo-700"
              >
                Manage controls &rarr;
              </Link>
            </div>

            <div className="mt-4 flex flex-wrap gap-2.5">
              <HealthPill
                label="PostgreSQL"
                healthy={data.controlStatus.database_healthy}
              />
              <HealthPill label="Redis" healthy={data.controlStatus.redis_healthy} />
              <HealthPill
                label="Browser Worker"
                healthy={data.controlStatus.browser_worker_ready}
              />
              <StatusBadge tone="indigo">
                Mode: {data.controlStatus.application_mode}
              </StatusBadge>
              <StatusBadge
                tone={data.controlStatus.discovery_paused ? 'amber' : 'emerald'}
              >
                {data.controlStatus.discovery_paused ? (
                  <PauseCircle className="h-3.5 w-3.5" aria-hidden="true" />
                ) : null}
                Discovery: {data.controlStatus.discovery_paused ? 'Paused' : 'Active'}
              </StatusBadge>
              <StatusBadge
                tone={data.controlStatus.applications_paused ? 'amber' : 'emerald'}
              >
                {data.controlStatus.applications_paused ? (
                  <PauseCircle className="h-3.5 w-3.5" aria-hidden="true" />
                ) : null}
                Applications:{' '}
                {data.controlStatus.applications_paused ? 'Paused' : 'Active'}
              </StatusBadge>
            </div>

            <div className="mt-4 grid gap-4 border-t border-slate-100 pt-4 text-sm sm:grid-cols-2">
              <div className="flex items-center gap-2 text-slate-600">
                <Clock className="h-4 w-4 text-slate-400" aria-hidden="true" />
                <span>
                  Last discovery scan:{' '}
                  <strong className="font-medium text-slate-900">
                    {formatDateTime(data.controlStatus.last_scan_at)}
                  </strong>
                </span>
              </div>
              <div className="text-slate-600">
                Daily submission quota:{' '}
                <strong className="font-medium text-slate-900 tabular-nums">
                  {data.controlStatus.daily_submitted} /{' '}
                  {data.controlStatus.daily_limit}
                </strong>
              </div>
            </div>
          </section>

          {/* Jobs Stats */}
          <section aria-labelledby="jobs-stats-heading">
            <div className="mb-3 flex items-center justify-between">
              <h2
                id="jobs-stats-heading"
                className="text-sm font-semibold text-slate-900"
              >
                Discovered Opportunities
              </h2>
              <Link
                to="/opportunities"
                className="text-xs font-medium text-indigo-600 hover:text-indigo-700"
              >
                Explore all &rarr;
              </Link>
            </div>
            <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-6">
              <StatCard label="Total Jobs" value={data.jobStats.total} />
              <StatCard
                label="New (24h)"
                value={data.jobStats.new_24h}
                accentClass="text-sky-700"
              />
              <StatCard
                label="Eligible (PASS)"
                value={data.jobStats.eligible}
                accentClass="text-emerald-700"
              />
              <StatCard
                label="High Priority"
                value={data.jobStats.high_priority}
                accentClass="text-indigo-700"
              />
              <StatCard
                label="Needs Review"
                value={data.jobStats.needs_review}
                accentClass="text-amber-700"
              />
              <StatCard
                label="Excluded / Failed"
                value={data.jobStats.rejected}
                accentClass="text-rose-700"
              />
            </div>
          </section>

          {/* Application Stats */}
          <section aria-labelledby="app-stats-heading">
            <div className="mb-3 flex items-center justify-between">
              <h2
                id="app-stats-heading"
                className="text-sm font-semibold text-slate-900"
              >
                Application Pipeline
              </h2>
              <Link
                to="/review"
                className="text-xs font-medium text-indigo-600 hover:text-indigo-700"
              >
                Open review queue &rarr;
              </Link>
            </div>
            <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-5">
              <StatCard label="Total Applications" value={data.appStats.total} />
              <StatCard
                label="Awaiting Approval"
                value={data.appStats.awaiting_approval}
                subtext={`${data.appStats.prepared} prepared`}
                accentClass="text-indigo-700"
              />
              <StatCard
                label="Human Intervention"
                value={data.appStats.needs_human_intervention}
                subtext={`${data.appStats.submission_failed} failed`}
                accentClass="text-amber-700"
              />
              <StatCard
                label="Submitted"
                value={data.appStats.submitted}
                subtext={`${data.appStats.submitted_today} today`}
                accentClass="text-emerald-700"
              />
              <StatCard
                label="Interviews & Offers"
                value={`${data.appStats.interview} / ${data.appStats.offer}`}
                subtext={`${data.appStats.rejected} rejected`}
                accentClass="text-emerald-700"
              />
            </div>
          </section>

          {/* Activity Feed */}
          <section
            aria-labelledby="activity-heading"
            className="rounded-xl border border-slate-200 bg-white p-5"
          >
            <h2
              id="activity-heading"
              className="text-sm font-semibold text-slate-900"
            >
              Recent Activity
            </h2>
            {data.activity.length === 0 ? (
              <div className="mt-4">
                <EmptyState
                  title="No recent activity"
                  description="Events from discovery scans, evaluations, approvals, and browser executions will appear here."
                />
              </div>
            ) : (
              <ul className="mt-4 divide-y divide-slate-100">
                {data.activity.map((item) => (
                  <li
                    key={item.id}
                    className="flex flex-wrap items-start justify-between gap-3 py-3 first:pt-0 last:pb-0"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <StatusBadge
                          tone={
                            item.kind === 'application_event' ? 'indigo' : 'neutral'
                          }
                        >
                          {item.kind === 'application_event' ? 'Application' : 'Audit'}
                        </StatusBadge>
                        <span className="text-sm font-medium text-slate-900">
                          {item.title}
                        </span>
                      </div>
                      <p className="mt-1 text-sm text-slate-600">{item.message}</p>
                    </div>
                    <time
                      dateTime={item.created_at}
                      className="shrink-0 text-xs text-slate-500"
                    >
                      {formatDateTime(item.created_at)}
                    </time>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </>
      )}
    </div>
  );
}
