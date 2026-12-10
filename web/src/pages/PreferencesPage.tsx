import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { api, ApiError } from '../api/client';
import { ErrorState, LoadingState } from '../components/StateNotice';
import type {
  CompanyTier,
  ExecutionMode,
  Preferences,
  WorkMode,
} from '../types/api';
import {
  formatEnumLabel,
  parseCsvList,
  parseNumberList,
} from '../utils/format';

const WORK_MODES: WorkMode[] = ['remote', 'hybrid', 'onsite', 'unknown'];
const COMPANY_TIERS: CompanyTier[] = [
  'established_tech',
  'mid_sized',
  'credible_startup',
  'other',
];
const EXECUTION_MODES: ExecutionMode[] = ['MONITOR', 'ASSISTED', 'AUTO'];

interface PrefsFormState {
  min_stipend_unset: boolean;
  min_stipend_monthly: string;
  stipend_currency: string;
  allow_undisclosed_stipend: boolean;
  allow_unpaid: boolean;
  currency_conversion_rates: string;
  preferred_cities: string;
  allowed_work_modes: WorkMode[];
  preferred_roles: string;
  preferred_company_tiers: CompanyTier[];
  accepted_graduation_years: string;
  current_academic_year: string;
  min_relevance_score: string;
  max_daily_applications: string;
  application_mode: ExecutionMode;
}

function prefsToForm(p: Preferences): PrefsFormState {
  const ratesEntries = Object.entries(p.currency_conversion_rates ?? {}).map(
    ([k, v]) => `${k}:${v}`,
  );
  return {
    min_stipend_unset:
      p.min_stipend_monthly === null || p.min_stipend_monthly === undefined,
    min_stipend_monthly:
      p.min_stipend_monthly === null || p.min_stipend_monthly === undefined
        ? ''
        : String(p.min_stipend_monthly),
    stipend_currency: p.stipend_currency || 'INR',
    allow_undisclosed_stipend: Boolean(p.allow_undisclosed_stipend),
    allow_unpaid: Boolean(p.allow_unpaid),
    currency_conversion_rates: ratesEntries.join(', '),
    preferred_cities: (p.preferred_cities ?? []).join(', '),
    allowed_work_modes: p.allowed_work_modes ?? [],
    preferred_roles: (p.preferred_roles ?? []).join(', '),
    preferred_company_tiers: p.preferred_company_tiers ?? [],
    accepted_graduation_years: (p.accepted_graduation_years ?? []).join(', '),
    current_academic_year: String(p.current_academic_year ?? 2),
    min_relevance_score: String(p.min_relevance_score ?? 60),
    max_daily_applications: String(p.max_daily_applications ?? 5),
    application_mode: p.application_mode || 'ASSISTED',
  };
}

function parseConversionRates(input: string): Record<string, number> {
  const out: Record<string, number> = {};
  for (const part of input.split(',')) {
    const trimmed = part.trim();
    if (!trimmed) continue;
    const [curr, rawRate] = trimmed.split(':').map((s) => s.trim());
    const rate = Number(rawRate);
    if (curr && Number.isFinite(rate) && rate > 0) {
      out[curr.toUpperCase()] = rate;
    }
  }
  return out;
}

export function PreferencesPage() {
  const [form, setForm] = useState<PrefsFormState | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ tone: 'success' | 'error'; text: string } | null>(
    null,
  );

  const loadPreferences = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const prefs = await api.getPreferences();
      setForm(prefsToForm(prefs));
    } catch (err) {
      setError(
        err instanceof ApiError ? err.message : 'Failed to load preferences.',
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    let active = true;
    api
      .getPreferences()
      .then((prefs) => {
        if (!active) return;
        setForm(prefsToForm(prefs));
        setError(null);
      })
      .catch((err) => {
        if (!active) return;
        setError(
          err instanceof ApiError ? err.message : 'Failed to load preferences.',
        );
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  function toggleWorkMode(mode: WorkMode) {
    setForm((f) => {
      if (!f) return f;
      const exists = f.allowed_work_modes.includes(mode);
      return {
        ...f,
        allowed_work_modes: exists
          ? f.allowed_work_modes.filter((m) => m !== mode)
          : [...f.allowed_work_modes, mode],
      };
    });
  }

  function toggleTier(tier: CompanyTier) {
    setForm((f) => {
      if (!f) return f;
      const exists = f.preferred_company_tiers.includes(tier);
      return {
        ...f,
        preferred_company_tiers: exists
          ? f.preferred_company_tiers.filter((t) => t !== tier)
          : [...f.preferred_company_tiers, tier],
      };
    });
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (!form) return;
    setSaving(true);
    setNotice(null);

    const parsedStipend =
      form.min_stipend_unset || form.min_stipend_monthly.trim() === ''
        ? null
        : Number(form.min_stipend_monthly);

    if (parsedStipend !== null && (!Number.isFinite(parsedStipend) || parsedStipend < 0)) {
      setSaving(false);
      setNotice({
        tone: 'error',
        text: 'Minimum monthly stipend must be a non-negative number or unset.',
      });
      return;
    }

    try {
      const updated = await api.updatePreferences({
        min_stipend_monthly: parsedStipend,
        stipend_currency: form.stipend_currency.trim().toUpperCase() || 'INR',
        allow_undisclosed_stipend: form.allow_undisclosed_stipend,
        allow_unpaid: form.allow_unpaid,
        currency_conversion_rates: parseConversionRates(
          form.currency_conversion_rates,
        ),
        preferred_cities: parseCsvList(form.preferred_cities),
        allowed_work_modes: form.allowed_work_modes,
        preferred_roles: parseCsvList(form.preferred_roles),
        preferred_company_tiers: form.preferred_company_tiers,
        accepted_graduation_years: parseNumberList(form.accepted_graduation_years),
        current_academic_year: Number(form.current_academic_year) || 1,
        min_relevance_score: Number(form.min_relevance_score) || 0,
        max_daily_applications: Number(form.max_daily_applications) || 1,
        application_mode: form.application_mode,
      });
      setForm(prefsToForm(updated));
      setNotice({ tone: 'success', text: 'Preferences saved.' });
    } catch (err) {
      setNotice({
        tone: 'error',
        text:
          err instanceof ApiError ? err.message : 'Failed to update preferences.',
      });
    } finally {
      setSaving(false);
    }
  }

  if (loading && !form) return <LoadingState label="Loading preferences..." />;
  if (error || !form) {
    return (
      <ErrorState
        title="Could not load preferences"
        message={error ?? 'Preferences unavailable.'}
        onRetry={() => void loadPreferences()}
      />
    );
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight text-slate-900">
          Preference &amp; Policy Settings
        </h1>
        <p className="mt-1 text-sm text-slate-600">
          Configure eligibility floors, compensation rules, target roles, and
          automation execution mode.
        </p>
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

      <form onSubmit={handleSubmit} className="space-y-6">
        {/* Stipend & Compensation */}
        <section className="rounded-xl border border-slate-200 bg-white p-6">
          <h2 className="text-base font-semibold text-slate-900">
            Compensation &amp; Stipend Policy
          </h2>

          <div className="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <div>
              <label
                htmlFor="pref-min-stipend"
                className="block text-xs font-medium text-slate-700"
              >
                Minimum Monthly Stipend
              </label>
              <input
                id="pref-min-stipend"
                type="number"
                min={0}
                disabled={form.min_stipend_unset}
                value={form.min_stipend_unset ? '' : form.min_stipend_monthly}
                onChange={(e) =>
                  setForm((f) => f && { ...f, min_stipend_monthly: e.target.value })
                }
                placeholder={form.min_stipend_unset ? 'Unset (null)' : 'Enter amount'}
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm disabled:bg-slate-100 disabled:text-slate-500"
              />
              <label className="mt-2 inline-flex items-center gap-2 text-xs text-slate-700">
                <input
                  type="checkbox"
                  checked={form.min_stipend_unset}
                  onChange={(e) =>
                    setForm(
                      (f) =>
                        f && {
                          ...f,
                          min_stipend_unset: e.target.checked,
                          min_stipend_monthly: e.target.checked
                            ? ''
                            : f.min_stipend_monthly,
                        },
                    )
                  }
                  className="h-4 w-4 rounded border-slate-300 text-indigo-600"
                />
                Leave minimum stipend unset (null)
              </label>
            </div>

            <div>
              <label
                htmlFor="pref-currency"
                className="block text-xs font-medium text-slate-700"
              >
                Stipend Currency
              </label>
              <input
                id="pref-currency"
                type="text"
                maxLength={8}
                value={form.stipend_currency}
                onChange={(e) =>
                  setForm((f) => f && { ...f, stipend_currency: e.target.value })
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm uppercase"
              />
            </div>

            <div>
              <label
                htmlFor="pref-fx-rates"
                className="block text-xs font-medium text-slate-700"
              >
                Explicit Conversion Rates (CODE:RATE)
              </label>
              <input
                id="pref-fx-rates"
                type="text"
                value={form.currency_conversion_rates}
                onChange={(e) =>
                  setForm(
                    (f) =>
                      f && { ...f, currency_conversion_rates: e.target.value },
                  )
                }
                placeholder="USD:84, EUR:91"
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
              <p className="mt-1 text-xs text-slate-500">
                Optional user-defined rates only; foreign stipends without rates
                stay NEEDS_REVIEW.
              </p>
            </div>
          </div>

          <div className="mt-4 flex flex-wrap gap-6">
            <label className="inline-flex items-center gap-2 text-sm text-slate-800">
              <input
                type="checkbox"
                checked={form.allow_undisclosed_stipend}
                onChange={(e) =>
                  setForm(
                    (f) =>
                      f && { ...f, allow_undisclosed_stipend: e.target.checked },
                  )
                }
                className="h-4 w-4 rounded border-slate-300 text-indigo-600"
              />
              Allow undisclosed stipend postings
            </label>

            <label className="inline-flex items-center gap-2 text-sm text-slate-800">
              <input
                type="checkbox"
                checked={form.allow_unpaid}
                onChange={(e) =>
                  setForm((f) => f && { ...f, allow_unpaid: e.target.checked })
                }
                className="h-4 w-4 rounded border-slate-300 text-indigo-600"
              />
              Allow unpaid internships
            </label>
          </div>
        </section>

        {/* Location, Roles & Academic Criteria */}
        <section className="rounded-xl border border-slate-200 bg-white p-6">
          <h2 className="text-base font-semibold text-slate-900">
            Location, Roles &amp; Eligibility Criteria
          </h2>

          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            <div>
              <label
                htmlFor="pref-cities"
                className="block text-xs font-medium text-slate-700"
              >
                Preferred Cities (comma-separated)
              </label>
              <input
                id="pref-cities"
                type="text"
                value={form.preferred_cities}
                onChange={(e) =>
                  setForm((f) => f && { ...f, preferred_cities: e.target.value })
                }
                placeholder="Bengaluru, Hyderabad, Remote"
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label
                htmlFor="pref-roles"
                className="block text-xs font-medium text-slate-700"
              >
                Preferred Roles (comma-separated)
              </label>
              <input
                id="pref-roles"
                type="text"
                value={form.preferred_roles}
                onChange={(e) =>
                  setForm((f) => f && { ...f, preferred_roles: e.target.value })
                }
                placeholder="Software Engineering Intern, Backend Intern"
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label
                htmlFor="pref-grad-years"
                className="block text-xs font-medium text-slate-700"
              >
                Accepted Graduation Years (comma-separated)
              </label>
              <input
                id="pref-grad-years"
                type="text"
                value={form.accepted_graduation_years}
                onChange={(e) =>
                  setForm(
                    (f) =>
                      f && { ...f, accepted_graduation_years: e.target.value },
                  )
                }
                placeholder="2028, 2029"
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label
                htmlFor="pref-acad-year"
                className="block text-xs font-medium text-slate-700"
              >
                Current Academic Year
              </label>
              <input
                id="pref-acad-year"
                type="number"
                min={1}
                max={6}
                required
                value={form.current_academic_year}
                onChange={(e) =>
                  setForm(
                    (f) => f && { ...f, current_academic_year: e.target.value },
                  )
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>
          </div>

          <fieldset className="mt-5">
            <legend className="text-xs font-medium text-slate-700">
              Allowed Work Modes
            </legend>
            <div className="mt-2 flex flex-wrap gap-4">
              {WORK_MODES.map((mode) => (
                <label
                  key={mode}
                  className="inline-flex items-center gap-2 text-sm text-slate-800"
                >
                  <input
                    type="checkbox"
                    checked={form.allowed_work_modes.includes(mode)}
                    onChange={() => toggleWorkMode(mode)}
                    className="h-4 w-4 rounded border-slate-300 text-indigo-600"
                  />
                  <span className="capitalize">{mode}</span>
                </label>
              ))}
            </div>
          </fieldset>

          <fieldset className="mt-5">
            <legend className="text-xs font-medium text-slate-700">
              Preferred Company Tiers
            </legend>
            <div className="mt-2 flex flex-wrap gap-4">
              {COMPANY_TIERS.map((tier) => (
                <label
                  key={tier}
                  className="inline-flex items-center gap-2 text-sm text-slate-800"
                >
                  <input
                    type="checkbox"
                    checked={form.preferred_company_tiers.includes(tier)}
                    onChange={() => toggleTier(tier)}
                    className="h-4 w-4 rounded border-slate-300 text-indigo-600"
                  />
                  <span>{formatEnumLabel(tier)}</span>
                </label>
              ))}
            </div>
          </fieldset>
        </section>

        {/* Thresholds & Execution Mode */}
        <section className="rounded-xl border border-slate-200 bg-white p-6">
          <h2 className="text-base font-semibold text-slate-900">
            Automation Thresholds &amp; Mode
          </h2>

          <div className="mt-4 grid gap-4 sm:grid-cols-3">
            <div>
              <label
                htmlFor="pref-min-score"
                className="block text-xs font-medium text-slate-700"
              >
                Minimum Relevance Score (0–100)
              </label>
              <input
                id="pref-min-score"
                type="number"
                min={0}
                max={100}
                required
                value={form.min_relevance_score}
                onChange={(e) =>
                  setForm(
                    (f) => f && { ...f, min_relevance_score: e.target.value },
                  )
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label
                htmlFor="pref-daily-limit"
                className="block text-xs font-medium text-slate-700"
              >
                Max Daily Applications
              </label>
              <input
                id="pref-daily-limit"
                type="number"
                min={1}
                max={50}
                required
                value={form.max_daily_applications}
                onChange={(e) =>
                  setForm(
                    (f) => f && { ...f, max_daily_applications: e.target.value },
                  )
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label
                htmlFor="pref-exec-mode"
                className="block text-xs font-medium text-slate-700"
              >
                Application Execution Mode
              </label>
              <select
                id="pref-exec-mode"
                value={form.application_mode}
                onChange={(e) =>
                  setForm(
                    (f) =>
                      f && {
                        ...f,
                        application_mode: e.target.value as ExecutionMode,
                      },
                  )
                }
                className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm"
              >
                {EXECUTION_MODES.map((m) => (
                  <option key={m} value={m}>
                    {m}
                  </option>
                ))}
              </select>
            </div>
          </div>
        </section>

        <div className="flex justify-end">
          <button
            type="submit"
            disabled={saving}
            className="rounded-lg bg-indigo-600 px-5 py-2.5 text-sm font-semibold text-white hover:bg-indigo-700 disabled:opacity-50"
          >
            {saving ? 'Saving...' : 'Save Preferences'}
          </button>
        </div>
      </form>
    </div>
  );
}
