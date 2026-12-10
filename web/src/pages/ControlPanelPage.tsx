import {
  CheckCircle2,
  Pause,
  Pencil,
  Play,
  Plus,
  Radar,
  RefreshCw,
  Trash2,
  XCircle,
} from 'lucide-react';
import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { api, ApiError } from '../api/client';
import { ModalDialog } from '../components/ModalDialog';
import { EmptyState, ErrorState, LoadingState } from '../components/StateNotice';
import { StatusBadge } from '../components/StatusBadge';
import type {
  ATSType,
  Company,
  CompanyInput,
  CompanyTier,
  ControlStatus,
} from '../types/api';
import { formatDateTime, formatEnumLabel } from '../utils/format';

const ATS_TYPES: ATSType[] = [
  'greenhouse',
  'lever',
  'ashby',
  'generic',
  'unsupported',
];
const COMPANY_TIERS: CompanyTier[] = [
  'established_tech',
  'mid_sized',
  'credible_startup',
  'other',
];

interface CompanyFormState {
  name: string;
  slug: string;
  website_url: string;
  careers_url: string;
  ats_type: ATSType;
  board_identifier: string;
  company_tier: CompanyTier;
  enabled: boolean;
  scan_interval_minutes: string;
}

const EMPTY_COMPANY_FORM: CompanyFormState = {
  name: '',
  slug: '',
  website_url: '',
  careers_url: '',
  ats_type: 'greenhouse',
  board_identifier: '',
  company_tier: 'credible_startup',
  enabled: true,
  scan_interval_minutes: '180',
};

export function ControlPanelPage() {
  const [status, setStatus] = useState<ControlStatus | null>(null);
  const [companies, setCompanies] = useState<Company[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ tone: 'success' | 'error'; text: string } | null>(
    null,
  );

  // Company modal
  const [modalOpen, setModalOpen] = useState(false);
  const [editingCompany, setEditingCompany] = useState<Company | null>(null);
  const [companyForm, setCompanyForm] =
    useState<CompanyFormState>(EMPTY_COMPANY_FORM);
  const [savingCompany, setSavingCompany] = useState(false);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [ctrl, compList] = await Promise.all([
        api.getControlStatus(),
        api.listCompanies(),
      ]);
      setStatus(ctrl);
      setCompanies(compList);
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err.message
          : 'Failed to load control plane status.',
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    let active = true;
    Promise.all([api.getControlStatus(), api.listCompanies()])
      .then(([ctrl, compList]) => {
        if (!active) return;
        setStatus(ctrl);
        setCompanies(compList);
        setError(null);
      })
      .catch((err) => {
        if (!active) return;
        setError(
          err instanceof ApiError
            ? err.message
            : 'Failed to load control plane status.',
        );
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  async function handleToggleDiscovery() {
    if (!status) return;
    setBusyAction('discovery-pause');
    setNotice(null);
    try {
      const next = await api.pauseDiscovery(!status.discovery_paused);
      setStatus(next);
      setNotice({
        tone: 'success',
        text: `Discovery ${next.discovery_paused ? 'paused' : 'resumed'}.`,
      });
    } catch (err) {
      setNotice({
        tone: 'error',
        text:
          err instanceof ApiError
            ? err.message
            : 'Failed to update discovery pause state.',
      });
    } finally {
      setBusyAction(null);
    }
  }

  async function handleToggleApplications() {
    if (!status) return;
    setBusyAction('apps-pause');
    setNotice(null);
    try {
      const next = await api.pauseApplications(!status.applications_paused);
      setStatus(next);
      setNotice({
        tone: 'success',
        text: `Applications ${next.applications_paused ? 'paused' : 'resumed'}.`,
      });
    } catch (err) {
      setNotice({
        tone: 'error',
        text:
          err instanceof ApiError
            ? err.message
            : 'Failed to update applications pause state.',
      });
    } finally {
      setBusyAction(null);
    }
  }

  async function handleGlobalScan() {
    setBusyAction('scan-all');
    setNotice(null);
    try {
      await api.triggerDiscoveryScan();
      setNotice({
        tone: 'success',
        text: 'Discovery scan enqueued for all enabled companies.',
      });
    } catch (err) {
      setNotice({
        tone: 'error',
        text:
          err instanceof ApiError
            ? err.message
            : 'Failed to enqueue discovery scan.',
      });
    } finally {
      setBusyAction(null);
    }
  }

  async function handleScanCompany(company: Company) {
    setBusyAction(`scan-${company.id}`);
    setNotice(null);
    try {
      await api.scanCompany(company.id);
      setNotice({
        tone: 'success',
        text: `Scan enqueued for ${company.name}.`,
      });
    } catch (err) {
      setNotice({
        tone: 'error',
        text:
          err instanceof ApiError
            ? err.message
            : `Failed to scan ${company.name}.`,
      });
    } finally {
      setBusyAction(null);
    }
  }

  function openCreateCompany() {
    setEditingCompany(null);
    setCompanyForm(EMPTY_COMPANY_FORM);
    setModalOpen(true);
  }

  function openEditCompany(company: Company) {
    setEditingCompany(company);
    setCompanyForm({
      name: company.name,
      slug: company.slug,
      website_url: company.website_url ?? '',
      careers_url: company.careers_url ?? '',
      ats_type: company.ats_type,
      board_identifier: company.board_identifier ?? '',
      company_tier: company.company_tier,
      enabled: company.enabled,
      scan_interval_minutes: String(company.scan_interval_minutes || 180),
    });
    setModalOpen(true);
  }

  async function handleSaveCompany(e: FormEvent) {
    e.preventDefault();
    setSavingCompany(true);
    setNotice(null);
    const payload: CompanyInput = {
      name: companyForm.name.trim(),
      slug:
        companyForm.slug.trim() ||
        companyForm.name
          .trim()
          .toLowerCase()
          .replace(/[^a-z0-9]+/g, '-')
          .replace(/(^-|-$)/g, ''),
      website_url: companyForm.website_url.trim() || null,
      careers_url: companyForm.careers_url.trim() || null,
      ats_type: companyForm.ats_type,
      board_identifier: companyForm.board_identifier.trim() || null,
      company_tier: companyForm.company_tier,
      enabled: companyForm.enabled,
      scan_interval_minutes: Number(companyForm.scan_interval_minutes) || 180,
    };

    try {
      if (editingCompany) {
        await api.updateCompany(editingCompany.id, payload);
        setNotice({ tone: 'success', text: `Updated ${payload.name}.` });
      } else {
        await api.createCompany(payload);
        setNotice({ tone: 'success', text: `Added ${payload.name}.` });
      }
      setModalOpen(false);
      const updated = await api.listCompanies();
      setCompanies(updated);
    } catch (err) {
      setNotice({
        tone: 'error',
        text: err instanceof ApiError ? err.message : 'Failed to save company.',
      });
    } finally {
      setSavingCompany(false);
    }
  }

  async function handleDeleteCompany(company: Company) {
    setBusyAction(`del-${company.id}`);
    setNotice(null);
    try {
      await api.deleteCompany(company.id);
      setCompanies((prev) => prev.filter((c) => c.id !== company.id));
      setNotice({ tone: 'success', text: `Deleted ${company.name}.` });
    } catch (err) {
      setNotice({
        tone: 'error',
        text:
          err instanceof ApiError ? err.message : 'Failed to delete company.',
      });
    } finally {
      setBusyAction(null);
    }
  }

  if (loading && !status) {
    return <LoadingState label="Loading control panel & companies..." />;
  }
  if (error && !status) {
    return (
      <ErrorState
        title="Could not load control panel"
        message={error}
        onRetry={() => void loadAll()}
      />
    );
  }

  return (
    <div className="space-y-8">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight text-slate-900">
            Control Panel &amp; Companies Registry
          </h1>
          <p className="mt-1 text-sm text-slate-600">
            Monitor infrastructure health, pause automation pipelines, and
            manage ATS discovery sources.
          </p>
        </div>

        <button
          type="button"
          onClick={() => void loadAll()}
          className="inline-flex items-center gap-2 rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
        >
          <RefreshCw className="h-4 w-4" aria-hidden="true" />
          Refresh
        </button>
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

      {/* Health & Control Plane */}
      {status && (
        <section className="rounded-xl border border-slate-200 bg-white p-6">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <h2 className="text-base font-semibold text-slate-900">
              Runtime Health &amp; Safety Controls
            </h2>
            <button
              type="button"
              disabled={busyAction === 'scan-all'}
              onClick={() => void handleGlobalScan()}
              className="inline-flex items-center gap-2 rounded-lg bg-indigo-600 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-700 disabled:opacity-50"
            >
              <Radar className="h-4 w-4" aria-hidden="true" />
              {busyAction === 'scan-all'
                ? 'Triggering Scan...'
                : 'Scan All Enabled Companies'}
            </button>
          </div>

          <div className="mt-4 grid gap-4 sm:grid-cols-3">
            {[
              { name: 'PostgreSQL Database', ok: status.database_healthy },
              { name: 'Redis / Asynq Queue', ok: status.redis_healthy },
              { name: 'Playwright Browser Worker', ok: status.browser_worker_ready },
            ].map((svc) => (
              <div
                key={svc.name}
                className="flex items-center justify-between rounded-xl border border-slate-200 bg-slate-50 p-4"
              >
                <span className="text-sm font-medium text-slate-800">
                  {svc.name}
                </span>
                {svc.ok ? (
                  <span className="inline-flex items-center gap-1 text-xs font-semibold text-emerald-700">
                    <CheckCircle2 className="h-4 w-4" aria-hidden="true" />
                    Healthy
                  </span>
                ) : (
                  <span className="inline-flex items-center gap-1 text-xs font-semibold text-rose-700">
                    <XCircle className="h-4 w-4" aria-hidden="true" />
                    Unhealthy
                  </span>
                )}
              </div>
            ))}
          </div>

          <div className="mt-5 grid gap-4 sm:grid-cols-2">
            <div className="flex items-center justify-between rounded-xl border border-slate-200 p-4">
              <div>
                <p className="text-sm font-semibold text-slate-900">
                  Discovery Pipeline
                </p>
                <p className="text-xs text-slate-600">
                  Last scan: {formatDateTime(status.last_scan_at)}
                </p>
              </div>
              <button
                type="button"
                disabled={busyAction === 'discovery-pause'}
                onClick={() => void handleToggleDiscovery()}
                className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-2 text-xs font-semibold ${
                  status.discovery_paused
                    ? 'bg-emerald-600 text-white hover:bg-emerald-700'
                    : 'border border-amber-300 bg-amber-50 text-amber-900 hover:bg-amber-100'
                }`}
              >
                {status.discovery_paused ? (
                  <>
                    <Play className="h-3.5 w-3.5" aria-hidden="true" />
                    Resume Discovery
                  </>
                ) : (
                  <>
                    <Pause className="h-3.5 w-3.5" aria-hidden="true" />
                    Pause Discovery
                  </>
                )}
              </button>
            </div>

            <div className="flex items-center justify-between rounded-xl border border-slate-200 p-4">
              <div>
                <p className="text-sm font-semibold text-slate-900">
                  Application Execution ({status.application_mode})
                </p>
                <p className="text-xs text-slate-600">
                  Daily quota: {status.daily_submitted} / {status.daily_limit}
                </p>
              </div>
              <button
                type="button"
                disabled={busyAction === 'apps-pause'}
                onClick={() => void handleToggleApplications()}
                className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-2 text-xs font-semibold ${
                  status.applications_paused
                    ? 'bg-emerald-600 text-white hover:bg-emerald-700'
                    : 'border border-amber-300 bg-amber-50 text-amber-900 hover:bg-amber-100'
                }`}
              >
                {status.applications_paused ? (
                  <>
                    <Play className="h-3.5 w-3.5" aria-hidden="true" />
                    Resume Applications
                  </>
                ) : (
                  <>
                    <Pause className="h-3.5 w-3.5" aria-hidden="true" />
                    Pause Applications
                  </>
                )}
              </button>
            </div>
          </div>
        </section>
      )}

      {/* Companies Registry */}
      <section className="rounded-xl border border-slate-200 bg-white p-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-base font-semibold text-slate-900">
              Companies Registry ({companies.length})
            </h2>
            <p className="mt-0.5 text-xs text-slate-600">
              Configure Greenhouse, Lever, Ashby, and generic careers boards to
              monitor.
            </p>
          </div>
          <button
            type="button"
            onClick={openCreateCompany}
            className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-3.5 py-2 text-xs font-semibold text-white hover:bg-slate-800"
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            Add Company
          </button>
        </div>

        {companies.length === 0 ? (
          <div className="mt-4">
            <EmptyState
              title="No companies configured"
              description="Add target companies with their Greenhouse, Lever, or Ashby board identifiers to start discovering internships."
            />
          </div>
        ) : (
          <div className="mt-4 overflow-x-auto">
            <table className="w-full border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-slate-200 text-xs font-medium text-slate-500 uppercase">
                  <th className="py-2.5 pr-4">Company</th>
                  <th className="py-2.5 pr-4">ATS</th>
                  <th className="py-2.5 pr-4">Tier</th>
                  <th className="py-2.5 pr-4">Status</th>
                  <th className="py-2.5 pr-4">Last Scanned</th>
                  <th className="py-2.5 text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {companies.map((company) => (
                  <tr key={company.id}>
                    <td className="py-3 pr-4">
                      <p className="font-medium text-slate-900">{company.name}</p>
                      <p className="text-xs text-slate-500">
                        {company.board_identifier || company.careers_url || company.slug}
                      </p>
                      {company.last_error && (
                        <p className="mt-1 text-xs text-rose-700">
                          Error ({company.consecutive_failures}):{' '}
                          {company.last_error}
                        </p>
                      )}
                    </td>
                    <td className="py-3 pr-4">
                      <StatusBadge tone="indigo">{company.ats_type}</StatusBadge>
                    </td>
                    <td className="py-3 pr-4 text-xs text-slate-700">
                      {formatEnumLabel(company.company_tier)}
                    </td>
                    <td className="py-3 pr-4">
                      <StatusBadge tone={company.enabled ? 'emerald' : 'neutral'}>
                        {company.enabled ? 'Enabled' : 'Disabled'}
                      </StatusBadge>
                    </td>
                    <td className="py-3 pr-4 text-xs text-slate-600">
                      {formatDateTime(company.last_scanned_at)}
                    </td>
                    <td className="py-3 text-right">
                      <div className="inline-flex items-center gap-1.5">
                        <button
                          type="button"
                          disabled={busyAction === `scan-${company.id}`}
                          onClick={() => void handleScanCompany(company)}
                          className="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                        >
                          <Radar className="h-3.5 w-3.5" aria-hidden="true" />
                          Scan
                        </button>
                        <button
                          type="button"
                          onClick={() => openEditCompany(company)}
                          aria-label={`Edit ${company.name}`}
                          className="rounded-lg border border-slate-300 bg-white p-1.5 text-slate-600 hover:bg-slate-50"
                        >
                          <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                        </button>
                        <button
                          type="button"
                          disabled={busyAction === `del-${company.id}`}
                          onClick={() => void handleDeleteCompany(company)}
                          aria-label={`Delete ${company.name}`}
                          className="rounded-lg border border-rose-200 bg-white p-1.5 text-rose-600 hover:bg-rose-50 disabled:opacity-50"
                        >
                          <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <ModalDialog
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        title={editingCompany ? `Edit ${editingCompany.name}` : 'Add Company'}
      >
        <form onSubmit={handleSaveCompany} className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="comp-name" className="block text-xs font-medium text-slate-700">
                Company Name
              </label>
              <input
                id="comp-name"
                type="text"
                required
                value={companyForm.name}
                onChange={(e) =>
                  setCompanyForm((f) => ({ ...f, name: e.target.value }))
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label htmlFor="comp-slug" className="block text-xs font-medium text-slate-700">
                Slug
              </label>
              <input
                id="comp-slug"
                type="text"
                value={companyForm.slug}
                onChange={(e) =>
                  setCompanyForm((f) => ({ ...f, slug: e.target.value }))
                }
                placeholder="auto-generated if blank"
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="comp-ats" className="block text-xs font-medium text-slate-700">
                ATS Type
              </label>
              <select
                id="comp-ats"
                value={companyForm.ats_type}
                onChange={(e) =>
                  setCompanyForm((f) => ({
                    ...f,
                    ats_type: e.target.value as ATSType,
                  }))
                }
                className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm"
              >
                {ATS_TYPES.map((t) => (
                  <option key={t} value={t}>
                    {t}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label htmlFor="comp-board" className="block text-xs font-medium text-slate-700">
                Board Identifier
              </label>
              <input
                id="comp-board"
                type="text"
                value={companyForm.board_identifier}
                onChange={(e) =>
                  setCompanyForm((f) => ({
                    ...f,
                    board_identifier: e.target.value,
                  }))
                }
                placeholder="e.g. stripe or acmecorp"
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="comp-website" className="block text-xs font-medium text-slate-700">
                Website URL
              </label>
              <input
                id="comp-website"
                type="url"
                value={companyForm.website_url}
                onChange={(e) =>
                  setCompanyForm((f) => ({ ...f, website_url: e.target.value }))
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label htmlFor="comp-careers" className="block text-xs font-medium text-slate-700">
                Careers URL
              </label>
              <input
                id="comp-careers"
                type="url"
                value={companyForm.careers_url}
                onChange={(e) =>
                  setCompanyForm((f) => ({ ...f, careers_url: e.target.value }))
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="comp-tier" className="block text-xs font-medium text-slate-700">
                Company Tier
              </label>
              <select
                id="comp-tier"
                value={companyForm.company_tier}
                onChange={(e) =>
                  setCompanyForm((f) => ({
                    ...f,
                    company_tier: e.target.value as CompanyTier,
                  }))
                }
                className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm"
              >
                {COMPANY_TIERS.map((tier) => (
                  <option key={tier} value={tier}>
                    {formatEnumLabel(tier)}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label htmlFor="comp-interval" className="block text-xs font-medium text-slate-700">
                Scan Interval (minutes)
              </label>
              <input
                id="comp-interval"
                type="number"
                min={15}
                required
                value={companyForm.scan_interval_minutes}
                onChange={(e) =>
                  setCompanyForm((f) => ({
                    ...f,
                    scan_interval_minutes: e.target.value,
                  }))
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>
          </div>

          <label className="inline-flex items-center gap-2 text-sm text-slate-800">
            <input
              type="checkbox"
              checked={companyForm.enabled}
              onChange={(e) =>
                setCompanyForm((f) => ({ ...f, enabled: e.target.checked }))
              }
              className="h-4 w-4 rounded border-slate-300 text-indigo-600"
            />
            Enabled for scheduled discovery scans
          </label>

          <div className="flex justify-end gap-2 pt-2">
            <button
              type="button"
              onClick={() => setModalOpen(false)}
              className="rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={savingCompany}
              className="rounded-lg bg-indigo-600 px-4 py-2 text-sm font-semibold text-white hover:bg-indigo-700 disabled:opacity-50"
            >
              {savingCompany
                ? 'Saving...'
                : editingCompany
                  ? 'Update Company'
                  : 'Create Company'}
            </button>
          </div>
        </form>
      </ModalDialog>
    </div>
  );
}
