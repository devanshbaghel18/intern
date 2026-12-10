import {
  CheckCircle2,
  Pencil,
  Plus,
  Sparkles,
  Trash2,
} from 'lucide-react';
import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { api, ApiError } from '../api/client';
import { ModalDialog } from '../components/ModalDialog';
import { EmptyState, ErrorState, LoadingState } from '../components/StateNotice';
import { StatusBadge } from '../components/StatusBadge';
import type {
  CandidateFact,
  CandidateFactInput,
  CandidateProfile,
  FactCategory,
  FactVerificationStatus,
  SkillProficiency,
} from '../types/api';
import { formatEnumLabel, parseCsvList } from '../utils/format';

const FACT_CATEGORIES: FactCategory[] = [
  'education',
  'degree',
  'graduation_year',
  'skill',
  'technical_experience',
  'project',
  'employment',
  'certification',
  'achievement',
  'personal_info',
  'answer_bank',
];

const PROFICIENCIES: SkillProficiency[] = [
  'used_in_project',
  'familiar',
  'currently_learning',
  'strong_working_knowledge',
  'professional_experience',
];

interface ProfileFormState {
  full_name: string;
  email: string;
  phone: string;
  location: string;
  university: string;
  degree: string;
  major: string;
  current_academic_year: string;
  expected_graduation_year: string;
  graduation_date: string;
  linkedin_url: string;
  github_url: string;
  portfolio_url: string;
  summary: string;
  skills: string;
  technical_interests: string;
}

function profileToForm(p: CandidateProfile): ProfileFormState {
  return {
    full_name: p.full_name || '',
    email: p.email || '',
    phone: p.phone || '',
    location: p.location || '',
    university: p.university || '',
    degree: p.degree || '',
    major: p.major || '',
    current_academic_year: String(p.current_academic_year ?? 2),
    expected_graduation_year: String(p.expected_graduation_year ?? 2029),
    graduation_date: p.graduation_date ? p.graduation_date.slice(0, 10) : '',
    linkedin_url: p.linkedin_url || '',
    github_url: p.github_url || '',
    portfolio_url: p.portfolio_url || '',
    summary: p.summary || '',
    skills: (p.skills ?? []).join(', '),
    technical_interests: (p.technical_interests ?? []).join(', '),
  };
}

interface FactFormState {
  category: FactCategory;
  fact_key: string;
  fact_value: string;
  proficiency: SkillProficiency | '';
  verification_status: FactVerificationStatus;
  source: string;
  evidence_ref: string;
}

const EMPTY_FACT_FORM: FactFormState = {
  category: 'skill',
  fact_key: '',
  fact_value: '',
  proficiency: '',
  verification_status: 'verified',
  source: 'manual',
  evidence_ref: '',
};

export function ProfilePage() {
  const [profile, setProfile] = useState<CandidateProfile | null>(null);
  const [profileForm, setProfileForm] = useState<ProfileFormState | null>(null);
  const [facts, setFacts] = useState<CandidateFact[]>([]);
  const [catFilter, setCatFilter] = useState<FactCategory | ''>('');
  const [statusFilter, setStatusFilter] = useState<FactVerificationStatus | ''>('');

  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [savingProfile, setSavingProfile] = useState(false);
  const [seeding, setSeeding] = useState(false);
  const [seedModalOpen, setSeedModalOpen] = useState(false);
  const [notice, setNotice] = useState<{ tone: 'success' | 'error'; text: string } | null>(
    null,
  );

  // Fact modal state
  const [factModalOpen, setFactModalOpen] = useState(false);
  const [editingFact, setEditingFact] = useState<CandidateFact | null>(null);
  const [factForm, setFactForm] = useState<FactFormState>(EMPTY_FACT_FORM);
  const [savingFact, setSavingFact] = useState(false);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [p, f] = await Promise.all([
        api.getProfile(),
        api.listFacts({
          category: catFilter || undefined,
          verification_status: statusFilter || undefined,
        }),
      ]);
      setProfile(p);
      setProfileForm(profileToForm(p));
      setFacts(f);
    } catch (err) {
      setError(
        err instanceof ApiError ? err.message : 'Failed to load candidate profile.',
      );
    } finally {
      setLoading(false);
    }
  }, [catFilter, statusFilter]);

  useEffect(() => {
    let active = true;
    Promise.all([
      api.getProfile(),
      api.listFacts({
        category: catFilter || undefined,
        verification_status: statusFilter || undefined,
      }),
    ])
      .then(([p, f]) => {
        if (!active) return;
        setProfile(p);
        setProfileForm(profileToForm(p));
        setFacts(f);
        setError(null);
      })
      .catch((err) => {
        if (!active) return;
        setError(
          err instanceof ApiError
            ? err.message
            : 'Failed to load candidate profile.',
        );
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [catFilter, statusFilter]);

  async function handleSaveProfile(e: FormEvent) {
    e.preventDefault();
    if (!profileForm) return;
    setSavingProfile(true);
    setNotice(null);
    try {
      const updated = await api.updateProfile({
        full_name: profileForm.full_name.trim(),
        email: profileForm.email.trim(),
        phone: profileForm.phone.trim() || null,
        location: profileForm.location.trim(),
        university: profileForm.university.trim(),
        degree: profileForm.degree.trim(),
        major: profileForm.major.trim(),
        current_academic_year: Number(profileForm.current_academic_year) || 1,
        expected_graduation_year:
          Number(profileForm.expected_graduation_year) || 2029,
        graduation_date: profileForm.graduation_date
          ? new Date(profileForm.graduation_date).toISOString()
          : null,
        linkedin_url: profileForm.linkedin_url.trim() || null,
        github_url: profileForm.github_url.trim() || null,
        portfolio_url: profileForm.portfolio_url.trim() || null,
        summary: profileForm.summary.trim() || null,
        skills: parseCsvList(profileForm.skills),
        technical_interests: parseCsvList(profileForm.technical_interests),
        default_resume_id: profile?.default_resume_id ?? null,
      });
      setProfile(updated);
      setProfileForm(profileToForm(updated));
      setNotice({ tone: 'success', text: 'Candidate profile saved.' });
    } catch (err) {
      setNotice({
        tone: 'error',
        text: err instanceof ApiError ? err.message : 'Failed to save profile.',
      });
    } finally {
      setSavingProfile(false);
    }
  }

  async function handleSeedDefault() {
    setSeeding(true);
    setNotice(null);
    try {
      const seeded = await api.seedDefaultProfile();
      setProfile(seeded);
      setProfileForm(profileToForm(seeded));
      const refreshedFacts = await api.listFacts({
        category: catFilter || undefined,
        verification_status: statusFilter || undefined,
      });
      setFacts(refreshedFacts);
      setSeedModalOpen(false);
      setNotice({
        tone: 'success',
        text: 'Starter profile initialized. Minimum stipend remains unset (null).',
      });
    } catch (err) {
      setNotice({
        tone: 'error',
        text:
          err instanceof ApiError ? err.message : 'Failed to seed default profile.',
      });
    } finally {
      setSeeding(false);
    }
  }

  function openCreateFact() {
    setEditingFact(null);
    setFactForm(EMPTY_FACT_FORM);
    setFactModalOpen(true);
  }

  function openEditFact(fact: CandidateFact) {
    setEditingFact(fact);
    setFactForm({
      category: fact.category,
      fact_key: fact.fact_key,
      fact_value: fact.fact_value,
      proficiency: fact.proficiency ?? '',
      verification_status: fact.verification_status,
      source: fact.source || 'manual',
      evidence_ref: fact.evidence_ref ?? '',
    });
    setFactModalOpen(true);
  }

  async function handleSaveFact(e: FormEvent) {
    e.preventDefault();
    setSavingFact(true);
    setNotice(null);
    const payload: CandidateFactInput = {
      category: factForm.category,
      fact_key: factForm.fact_key.trim(),
      fact_value: factForm.fact_value.trim(),
      proficiency: factForm.proficiency || null,
      verification_status: factForm.verification_status,
      source: factForm.source.trim() || 'manual',
      evidence_ref: factForm.evidence_ref.trim() || null,
    };

    try {
      if (editingFact) {
        await api.updateFact(editingFact.id, payload);
        setNotice({ tone: 'success', text: 'Candidate fact updated.' });
      } else {
        await api.createFact(payload);
        setNotice({ tone: 'success', text: 'Candidate fact created.' });
      }
      setFactModalOpen(false);
      const refreshed = await api.listFacts({
        category: catFilter || undefined,
        verification_status: statusFilter || undefined,
      });
      setFacts(refreshed);
    } catch (err) {
      setNotice({
        tone: 'error',
        text: err instanceof ApiError ? err.message : 'Failed to save fact.',
      });
    } finally {
      setSavingFact(false);
    }
  }

  async function handleToggleFactVerification(fact: CandidateFact) {
    const nextStatus: FactVerificationStatus =
      fact.verification_status === 'verified' ? 'unverified' : 'verified';
    try {
      const updated = await api.updateFact(fact.id, {
        category: fact.category,
        fact_key: fact.fact_key,
        fact_value: fact.fact_value,
        proficiency: fact.proficiency ?? null,
        verification_status: nextStatus,
        source: fact.source,
        evidence_ref: fact.evidence_ref ?? null,
      });
      setFacts((prev) => prev.map((f) => (f.id === fact.id ? updated : f)));
    } catch (err) {
      setNotice({
        tone: 'error',
        text:
          err instanceof ApiError
            ? err.message
            : 'Failed to update verification status.',
      });
    }
  }

  async function handleDeleteFact(factId: string) {
    setNotice(null);
    try {
      await api.deleteFact(factId);
      setFacts((prev) => prev.filter((f) => f.id !== factId));
      setNotice({ tone: 'success', text: 'Candidate fact deleted.' });
    } catch (err) {
      setNotice({
        tone: 'error',
        text: err instanceof ApiError ? err.message : 'Failed to delete fact.',
      });
    }
  }

  if (loading && !profileForm) {
    return <LoadingState label="Loading candidate profile and facts..." />;
  }

  if (error && !profileForm) {
    return (
      <ErrorState
        title="Could not load profile"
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
            Candidate Profile &amp; Verified Facts
          </h1>
          <p className="mt-1 text-sm text-slate-600">
            Canonical source of truth for eligibility rules and grounded answer
            generation. Facts are never fabricated.
          </p>
        </div>

        <button
          type="button"
          onClick={() => setSeedModalOpen(true)}
          className="inline-flex items-center gap-2 rounded-lg border border-indigo-200 bg-indigo-50 px-3.5 py-2 text-xs font-semibold text-indigo-700 hover:bg-indigo-100"
        >
          <Sparkles className="h-4 w-4" aria-hidden="true" />
          Seed Default Profile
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

      {/* Profile Form */}
      {profileForm && (
        <form
          onSubmit={handleSaveProfile}
          className="rounded-xl border border-slate-200 bg-white p-6"
        >
          <h2 className="text-base font-semibold text-slate-900">
            Candidate Profile
          </h2>
          <div className="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <div>
              <label htmlFor="prof-name" className="block text-xs font-medium text-slate-700">
                Full Name
              </label>
              <input
                id="prof-name"
                type="text"
                required
                value={profileForm.full_name}
                onChange={(e) =>
                  setProfileForm((f) => f && { ...f, full_name: e.target.value })
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label htmlFor="prof-email" className="block text-xs font-medium text-slate-700">
                Email
              </label>
              <input
                id="prof-email"
                type="email"
                required
                value={profileForm.email}
                onChange={(e) =>
                  setProfileForm((f) => f && { ...f, email: e.target.value })
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label htmlFor="prof-phone" className="block text-xs font-medium text-slate-700">
                Phone
              </label>
              <input
                id="prof-phone"
                type="text"
                value={profileForm.phone}
                onChange={(e) =>
                  setProfileForm((f) => f && { ...f, phone: e.target.value })
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label htmlFor="prof-location" className="block text-xs font-medium text-slate-700">
                Location
              </label>
              <input
                id="prof-location"
                type="text"
                required
                value={profileForm.location}
                onChange={(e) =>
                  setProfileForm((f) => f && { ...f, location: e.target.value })
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label htmlFor="prof-univ" className="block text-xs font-medium text-slate-700">
                University
              </label>
              <input
                id="prof-univ"
                type="text"
                required
                value={profileForm.university}
                onChange={(e) =>
                  setProfileForm((f) => f && { ...f, university: e.target.value })
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label htmlFor="prof-degree" className="block text-xs font-medium text-slate-700">
                Degree
              </label>
              <input
                id="prof-degree"
                type="text"
                required
                value={profileForm.degree}
                onChange={(e) =>
                  setProfileForm((f) => f && { ...f, degree: e.target.value })
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label htmlFor="prof-major" className="block text-xs font-medium text-slate-700">
                Major
              </label>
              <input
                id="prof-major"
                type="text"
                required
                value={profileForm.major}
                onChange={(e) =>
                  setProfileForm((f) => f && { ...f, major: e.target.value })
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label htmlFor="prof-acad-yr" className="block text-xs font-medium text-slate-700">
                Current Academic Year
              </label>
              <input
                id="prof-acad-yr"
                type="number"
                min={1}
                max={6}
                required
                value={profileForm.current_academic_year}
                onChange={(e) =>
                  setProfileForm(
                    (f) => f && { ...f, current_academic_year: e.target.value },
                  )
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label htmlFor="prof-grad-yr" className="block text-xs font-medium text-slate-700">
                Expected Graduation Year
              </label>
              <input
                id="prof-grad-yr"
                type="number"
                min={2024}
                max={2035}
                required
                value={profileForm.expected_graduation_year}
                onChange={(e) =>
                  setProfileForm(
                    (f) => f && { ...f, expected_graduation_year: e.target.value },
                  )
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label htmlFor="prof-grad-date" className="block text-xs font-medium text-slate-700">
                Graduation Date
              </label>
              <input
                id="prof-grad-date"
                type="date"
                value={profileForm.graduation_date}
                onChange={(e) =>
                  setProfileForm(
                    (f) => f && { ...f, graduation_date: e.target.value },
                  )
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label htmlFor="prof-linkedin" className="block text-xs font-medium text-slate-700">
                LinkedIn URL
              </label>
              <input
                id="prof-linkedin"
                type="url"
                value={profileForm.linkedin_url}
                onChange={(e) =>
                  setProfileForm((f) => f && { ...f, linkedin_url: e.target.value })
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label htmlFor="prof-github" className="block text-xs font-medium text-slate-700">
                GitHub URL
              </label>
              <input
                id="prof-github"
                type="url"
                value={profileForm.github_url}
                onChange={(e) =>
                  setProfileForm((f) => f && { ...f, github_url: e.target.value })
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div>
              <label htmlFor="prof-portfolio" className="block text-xs font-medium text-slate-700">
                Portfolio URL
              </label>
              <input
                id="prof-portfolio"
                type="url"
                value={profileForm.portfolio_url}
                onChange={(e) =>
                  setProfileForm(
                    (f) => f && { ...f, portfolio_url: e.target.value },
                  )
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div className="sm:col-span-2 lg:col-span-3">
              <label htmlFor="prof-skills" className="block text-xs font-medium text-slate-700">
                Skills (comma-separated)
              </label>
              <input
                id="prof-skills"
                type="text"
                value={profileForm.skills}
                onChange={(e) =>
                  setProfileForm((f) => f && { ...f, skills: e.target.value })
                }
                placeholder="Go, TypeScript, Python, PostgreSQL, Docker"
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div className="sm:col-span-2 lg:col-span-3">
              <label htmlFor="prof-interests" className="block text-xs font-medium text-slate-700">
                Technical Interests (comma-separated)
              </label>
              <input
                id="prof-interests"
                type="text"
                value={profileForm.technical_interests}
                onChange={(e) =>
                  setProfileForm(
                    (f) => f && { ...f, technical_interests: e.target.value },
                  )
                }
                placeholder="Backend Systems, Distributed Systems, Developer Tools"
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>

            <div className="sm:col-span-2 lg:col-span-3">
              <label htmlFor="prof-summary" className="block text-xs font-medium text-slate-700">
                Summary
              </label>
              <textarea
                id="prof-summary"
                rows={3}
                value={profileForm.summary}
                onChange={(e) =>
                  setProfileForm((f) => f && { ...f, summary: e.target.value })
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
          </div>

          <div className="mt-5 flex justify-end">
            <button
              type="submit"
              disabled={savingProfile}
              className="rounded-lg bg-indigo-600 px-4 py-2 text-sm font-semibold text-white hover:bg-indigo-700 disabled:opacity-50"
            >
              {savingProfile ? 'Saving...' : 'Save Profile'}
            </button>
          </div>
        </form>
      )}

      {/* Verified & Unverified Facts CRUD */}
      <section
        aria-labelledby="facts-heading"
        className="rounded-xl border border-slate-200 bg-white p-6"
      >
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 id="facts-heading" className="text-base font-semibold text-slate-900">
              Candidate Facts Bank
            </h2>
            <p className="mt-0.5 text-xs text-slate-600">
              Only <strong>verified</strong> facts are used as authoritative
              evidence during application preparation.
            </p>
          </div>
          <button
            type="button"
            onClick={openCreateFact}
            className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-3.5 py-2 text-xs font-semibold text-white hover:bg-slate-800"
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            Add Fact
          </button>
        </div>

        <div className="mt-4 flex flex-wrap gap-3">
          <div>
            <label htmlFor="facts-cat-filter" className="sr-only">
              Filter facts by category
            </label>
            <select
              id="facts-cat-filter"
              value={catFilter}
              onChange={(e) => setCatFilter(e.target.value as FactCategory | '')}
              className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm"
            >
              <option value="">All categories</option>
              {FACT_CATEGORIES.map((cat) => (
                <option key={cat} value={cat}>
                  {formatEnumLabel(cat)}
                </option>
              ))}
            </select>
          </div>

          <div>
            <label htmlFor="facts-status-filter" className="sr-only">
              Filter facts by verification status
            </label>
            <select
              id="facts-status-filter"
              value={statusFilter}
              onChange={(e) =>
                setStatusFilter(e.target.value as FactVerificationStatus | '')
              }
              className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm"
            >
              <option value="">All verification statuses</option>
              <option value="verified">Verified</option>
              <option value="unverified">Unverified</option>
              <option value="disputed">Disputed</option>
            </select>
          </div>
        </div>

        {facts.length === 0 ? (
          <div className="mt-4">
            <EmptyState
              title="No candidate facts found"
              description="Add verified skills, projects, education facts, or answer bank entries, or seed the starter profile."
            />
          </div>
        ) : (
          <div className="mt-4 divide-y divide-slate-100">
            {facts.map((fact) => (
              <div
                key={fact.id}
                className="flex flex-wrap items-start justify-between gap-4 py-3.5 first:pt-0 last:pb-0"
              >
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <StatusBadge
                      tone={
                        fact.verification_status === 'verified'
                          ? 'emerald'
                          : fact.verification_status === 'unverified'
                            ? 'amber'
                            : 'rose'
                      }
                    >
                      {fact.verification_status}
                    </StatusBadge>
                    <StatusBadge tone="neutral">
                      {formatEnumLabel(fact.category)}
                    </StatusBadge>
                    {fact.proficiency && (
                      <StatusBadge tone="sky">
                        {formatEnumLabel(fact.proficiency)}
                      </StatusBadge>
                    )}
                    <span className="font-mono text-xs font-semibold text-slate-800">
                      {fact.fact_key}
                    </span>
                  </div>
                  <p className="mt-1.5 text-sm text-slate-800">{fact.fact_value}</p>
                  <p className="mt-1 text-xs text-slate-500">
                    Source: {fact.source}
                    {fact.evidence_ref ? ` · Evidence: ${fact.evidence_ref}` : ''}
                  </p>
                </div>

                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={() => void handleToggleFactVerification(fact)}
                    className="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
                  >
                    <CheckCircle2 className="h-3.5 w-3.5" aria-hidden="true" />
                    {fact.verification_status === 'verified'
                      ? 'Mark unverified'
                      : 'Verify'}
                  </button>
                  <button
                    type="button"
                    onClick={() => openEditFact(fact)}
                    aria-label={`Edit fact ${fact.fact_key}`}
                    className="rounded-lg border border-slate-300 bg-white p-1.5 text-slate-600 hover:bg-slate-50"
                  >
                    <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                  </button>
                  <button
                    type="button"
                    onClick={() => void handleDeleteFact(fact.id)}
                    aria-label={`Delete fact ${fact.fact_key}`}
                    className="rounded-lg border border-rose-200 bg-white p-1.5 text-rose-600 hover:bg-rose-50"
                  >
                    <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Seed Default Confirmation Dialog */}
      <ModalDialog
        open={seedModalOpen}
        onClose={() => setSeedModalOpen(false)}
        title="Initialize Starter Profile?"
        description="This calls POST /api/v1/profile/seed-default to populate the second-year CSE starter profile and verified facts while keeping min_stipend_monthly unset (null)."
      >
        <div className="flex justify-end gap-2">
          <button
            type="button"
            onClick={() => setSeedModalOpen(false)}
            className="rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
          >
            Cancel
          </button>
          <button
            type="button"
            disabled={seeding}
            onClick={() => void handleSeedDefault()}
            className="rounded-lg bg-indigo-600 px-4 py-2 text-sm font-semibold text-white hover:bg-indigo-700 disabled:opacity-50"
          >
            {seeding ? 'Seeding...' : 'Confirm Seed Default'}
          </button>
        </div>
      </ModalDialog>

      {/* Create / Edit Fact Dialog */}
      <ModalDialog
        open={factModalOpen}
        onClose={() => setFactModalOpen(false)}
        title={editingFact ? 'Edit Candidate Fact' : 'Add Candidate Fact'}
      >
        <form onSubmit={handleSaveFact} className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="fact-category" className="block text-xs font-medium text-slate-700">
                Category
              </label>
              <select
                id="fact-category"
                value={factForm.category}
                onChange={(e) =>
                  setFactForm((f) => ({
                    ...f,
                    category: e.target.value as FactCategory,
                  }))
                }
                className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm"
              >
                {FACT_CATEGORIES.map((cat) => (
                  <option key={cat} value={cat}>
                    {formatEnumLabel(cat)}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label htmlFor="fact-verif" className="block text-xs font-medium text-slate-700">
                Verification Status
              </label>
              <select
                id="fact-verif"
                value={factForm.verification_status}
                onChange={(e) =>
                  setFactForm((f) => ({
                    ...f,
                    verification_status: e.target.value as FactVerificationStatus,
                  }))
                }
                className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm"
              >
                <option value="verified">Verified</option>
                <option value="unverified">Unverified</option>
                <option value="disputed">Disputed</option>
              </select>
            </div>
          </div>

          <div>
            <label htmlFor="fact-key" className="block text-xs font-medium text-slate-700">
              Fact Key
            </label>
            <input
              id="fact-key"
              type="text"
              required
              value={factForm.fact_key}
              onChange={(e) =>
                setFactForm((f) => ({ ...f, fact_key: e.target.value }))
              }
              placeholder="e.g. skill_go or project_internpilot"
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
            />
          </div>

          <div>
            <label htmlFor="fact-value" className="block text-xs font-medium text-slate-700">
              Fact Value
            </label>
            <textarea
              id="fact-value"
              rows={3}
              required
              value={factForm.fact_value}
              onChange={(e) =>
                setFactForm((f) => ({ ...f, fact_value: e.target.value }))
              }
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="fact-proficiency" className="block text-xs font-medium text-slate-700">
                Skill Proficiency (optional)
              </label>
              <select
                id="fact-proficiency"
                value={factForm.proficiency}
                onChange={(e) =>
                  setFactForm((f) => ({
                    ...f,
                    proficiency: e.target.value as SkillProficiency | '',
                  }))
                }
                className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm"
              >
                <option value="">None</option>
                {PROFICIENCIES.map((p) => (
                  <option key={p} value={p}>
                    {formatEnumLabel(p)}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label htmlFor="fact-source" className="block text-xs font-medium text-slate-700">
                Source
              </label>
              <input
                id="fact-source"
                type="text"
                value={factForm.source}
                onChange={(e) =>
                  setFactForm((f) => ({ ...f, source: e.target.value }))
                }
                className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
              />
            </div>
          </div>

          <div>
            <label htmlFor="fact-evidence" className="block text-xs font-medium text-slate-700">
              Evidence Reference (optional)
            </label>
            <input
              id="fact-evidence"
              type="text"
              value={factForm.evidence_ref}
              onChange={(e) =>
                setFactForm((f) => ({ ...f, evidence_ref: e.target.value }))
              }
              placeholder="e.g. GitHub repo URL or transcript ID"
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
            />
          </div>

          <div className="flex justify-end gap-2 pt-2">
            <button
              type="button"
              onClick={() => setFactModalOpen(false)}
              className="rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={savingFact}
              className="rounded-lg bg-indigo-600 px-4 py-2 text-sm font-semibold text-white hover:bg-indigo-700 disabled:opacity-50"
            >
              {savingFact ? 'Saving...' : editingFact ? 'Update Fact' : 'Create Fact'}
            </button>
          </div>
        </form>
      </ModalDialog>
    </div>
  );
}
