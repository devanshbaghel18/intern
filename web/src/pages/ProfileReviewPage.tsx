import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { AlertTriangle, Check, Plus, Trash2 } from 'lucide-react';
import { ApiError, api } from '../api/client';
import { ErrorState, LoadingState } from '../components/StateNotice';
import type {
  CandidateEducation,
  CandidateExperience,
  CandidateProject,
  CandidateSkill,
  ExtractedProfileResponse,
  SkillVerificationStatus,
} from '../types/api';

export function ProfileReviewPage() {
  const navigate = useNavigate();
  const [data, setData] = useState<ExtractedProfileResponse | null>(null);
  const [skills, setSkills] = useState<CandidateSkill[]>([]);
  const [projects, setProjects] = useState<CandidateProject[]>([]);
  const [education, setEducation] = useState<CandidateEducation[]>([]);
  const [experience, setExperience] = useState<CandidateExperience[]>([]);
  const [fullName, setFullName] = useState('');
  const [email, setEmail] = useState('');
  const [newSkillName, setNewSkillName] = useState('');
  const [newSkillCategory, setNewSkillCategory] = useState('Programming Language');
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [savedNotice, setSavedNotice] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    api
      .getExtractedProfile()
      .then((res) => {
        if (!active) return;
        setData(res);
        setSkills(res.skills ?? []);
        setProjects(res.projects ?? []);
        setEducation(res.education ?? []);
        setExperience(res.experience ?? []);
        setFullName(res.profile?.full_name ?? '');
        setEmail(res.profile?.email ?? '');
      })
      .catch((err) => {
        if (!active) return;
        setError(err instanceof ApiError ? err.message : 'Unable to load extracted profile.');
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  function updateSkillStatus(id: string, verification_status: SkillVerificationStatus) {
    setSkills((prev) =>
      prev.map((s) => (s.id === id ? { ...s, verification_status } : s)),
    );
  }

  function updateSkillProficiency(id: string, proficiency: string) {
    setSkills((prev) => prev.map((s) => (s.id === id ? { ...s, proficiency } : s)));
  }

  function handleAddMissingSkill() {
    const trimmed = newSkillName.trim();
    if (!trimmed) return;
    setSkills((prev) => [
      ...prev,
      {
        id: `temp-${Date.now()}`,
        tenant_id: '',
        candidate_id: '',
        skill_name: trimmed,
        category: newSkillCategory,
        evidence: 'Added manually during profile confirmation',
        source_section: 'User Confirmation',
        evidence_type: 'EXPLICIT_MENTION',
        proficiency: 'FAMILIAR',
        confidence: 1,
        verification_status: 'CONFIRMED',
        created_at: new Date().toISOString(),
        updated_at: new Date().toISOString(),
      },
    ]);
    setNewSkillName('');
  }

  async function handleConfirmAll() {
    setSaving(true);
    setError(null);
    setSavedNotice(null);
    try {
      await api.confirmExtractedProfile({
        profile: { full_name: fullName.trim(), email: email.trim() },
        skills: skills.map((s) => ({
          ...s,
          verification_status:
            s.verification_status === 'PENDING_CONFIRMATION'
              ? 'CONFIRMED'
              : s.verification_status,
        })),
        projects: projects.map((p) => ({
          ...p,
          verification_status:
            p.verification_status === 'PENDING_CONFIRMATION'
              ? 'CONFIRMED'
              : p.verification_status,
        })),
        education: education.map((ed) => ({
          ...ed,
          verification_status:
            ed.verification_status === 'PENDING_CONFIRMATION'
              ? 'CONFIRMED'
              : ed.verification_status,
        })),
        experience: experience.map((ex) => ({
          ...ex,
          verification_status:
            ex.verification_status === 'PENDING_CONFIRMATION'
              ? 'CONFIRMED'
              : ex.verification_status,
        })),
      });
      setSavedNotice('Profile confirmed! Redirecting to preferences...');
      navigate('/preferences');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to confirm profile.');
    } finally {
      setSaving(false);
    }
  }

  if (loading) return <LoadingState label="Loading AI-extracted profile..." />;
  if (error && !data) return <ErrorState message={error} />;

  return (
    <div className="mx-auto max-w-4xl space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold text-slate-900">Review Extracted Profile</h1>
          <p className="mt-1 text-sm text-slate-600">
            Verify AI-extracted facts before InternPilot uses them for job matching or applications. Unconfirmed items are never treated as verified facts.
          </p>
        </div>
        <button
          type="button"
          onClick={() => void handleConfirmAll()}
          disabled={saving}
          className="inline-flex items-center gap-2 rounded-lg bg-indigo-600 px-4 py-2.5 text-sm font-semibold text-white hover:bg-indigo-700 disabled:opacity-60"
        >
          <Check className="h-4 w-4" aria-hidden="true" />
          {saving ? 'Confirming...' : 'Confirm & Continue to Preferences'}
        </button>
      </div>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">
          {error}
        </div>
      )}
      {savedNotice && (
        <div className="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-900">
          {savedNotice}
        </div>
      )}

      {data?.uncertainties && data.uncertainties.length > 0 && (
        <section className="rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-900">
          <div className="flex items-center gap-2 font-semibold">
            <AlertTriangle className="h-4 w-4" aria-hidden="true" />
            Items needing your attention
          </div>
          <ul className="mt-2 list-disc space-y-1 pl-5">
            {data.uncertainties.map((u, idx) => (
              <li key={idx}>{u}</li>
            ))}
          </ul>
        </section>
      )}

      <section className="rounded-xl border border-slate-200 bg-white p-6 shadow-xs">
        <h2 className="text-base font-semibold text-slate-900">Personal Details</h2>
        <div className="mt-4 grid gap-4 sm:grid-cols-2">
          <div>
            <label htmlFor="review-full-name" className="block text-sm font-medium text-slate-700">
              Full Name
            </label>
            <input
              id="review-full-name"
              type="text"
              value={fullName}
              onChange={(e) => setFullName(e.target.value)}
              className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>
          <div>
            <label htmlFor="review-email" className="block text-sm font-medium text-slate-700">
              Email
            </label>
            <input
              id="review-email"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>
        </div>
      </section>

      <section className="rounded-xl border border-slate-200 bg-white p-6 shadow-xs">
        <h2 className="text-base font-semibold text-slate-900">Extracted Technical Skills</h2>
        <div className="mt-4 space-y-3">
          {skills.length === 0 ? (
            <p className="text-sm text-slate-600">No skills extracted yet. Add any missing skills below.</p>
          ) : (
            skills.map((skill) => (
              <div
                key={skill.id}
                className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-slate-200 p-3.5"
              >
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-semibold text-slate-900">{skill.skill_name}</span>
                    <span className="rounded-full bg-slate-100 px-2 py-0.5 text-xs text-slate-700">
                      {skill.category}
                    </span>
                    <span className="rounded-full bg-indigo-50 px-2 py-0.5 text-xs text-indigo-700">
                      {skill.evidence_type} ({Math.round((skill.confidence ?? 0) * 100)}%)
                    </span>
                    <span
                      className={`rounded-full px-2 py-0.5 text-xs font-medium ${
                        skill.verification_status === 'CONFIRMED'
                          ? 'bg-emerald-50 text-emerald-700'
                          : skill.verification_status === 'REJECTED'
                            ? 'bg-rose-50 text-rose-700'
                            : 'bg-amber-50 text-amber-800'
                      }`}
                    >
                      {skill.verification_status}
                    </span>
                  </div>
                  {skill.evidence && (
                    <p className="mt-1 text-xs text-slate-600">
                      Evidence ({skill.source_section || 'Resume'}): &ldquo;{skill.evidence}&rdquo;
                    </p>
                  )}
                </div>

                <div className="flex items-center gap-2">
                  <select
                    aria-label={`Proficiency for ${skill.skill_name}`}
                    value={skill.proficiency}
                    onChange={(e) => updateSkillProficiency(skill.id, e.target.value)}
                    className="rounded-lg border border-slate-300 px-2 py-1 text-xs"
                  >
                    <option value="FAMILIAR">Familiar</option>
                    <option value="USED_IN_PROJECT">Used in Project</option>
                    <option value="CURRENTLY_LEARNING">Currently Learning</option>
                    <option value="STRONG_WORKING_KNOWLEDGE">Strong Working Knowledge</option>
                    <option value="PROFESSIONAL_EXPERIENCE">Professional Experience</option>
                  </select>
                  <button
                    type="button"
                    onClick={() => updateSkillStatus(skill.id, 'CONFIRMED')}
                    className="rounded-lg border border-emerald-300 bg-emerald-50 px-2.5 py-1 text-xs font-medium text-emerald-800 hover:bg-emerald-100"
                  >
                    Confirm
                  </button>
                  <button
                    type="button"
                    onClick={() => updateSkillStatus(skill.id, 'REJECTED')}
                    aria-label={`Reject ${skill.skill_name}`}
                    className="rounded-lg border border-rose-200 bg-rose-50 p-1.5 text-rose-700 hover:bg-rose-100"
                  >
                    <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                  </button>
                </div>
              </div>
            ))
          )}
        </div>

        <div className="mt-4 flex flex-wrap gap-2 border-t border-slate-200 pt-4">
          <input
            type="text"
            value={newSkillName}
            onChange={(e) => setNewSkillName(e.target.value)}
            placeholder="Add missing skill (e.g. PostgreSQL)"
            className="flex-1 rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
          />
          <select
            value={newSkillCategory}
            onChange={(e) => setNewSkillCategory(e.target.value)}
            className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
          >
            <option value="Programming Language">Programming Language</option>
            <option value="Framework">Framework</option>
            <option value="Database">Database</option>
            <option value="Cloud Platform">Cloud Platform</option>
            <option value="Infrastructure">Infrastructure</option>
          </select>
          <button
            type="button"
            onClick={handleAddMissingSkill}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm font-medium text-slate-700 hover:bg-slate-50"
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            Add skill
          </button>
        </div>
      </section>

      <div className="grid gap-6 md:grid-cols-2">
        <section className="rounded-xl border border-slate-200 bg-white p-6 shadow-xs">
          <h2 className="text-base font-semibold text-slate-900">Education ({education.length})</h2>
          <div className="mt-3 space-y-3 text-sm">
            {education.map((ed) => (
              <div key={ed.id} className="rounded-lg border border-slate-200 p-3">
                <div className="font-medium text-slate-900">{ed.university}</div>
                <div className="text-slate-600">
                  {ed.degree} {ed.specialization ? `— ${ed.specialization}` : ''}
                </div>
                <div className="mt-1 text-xs text-slate-500">
                  {ed.dates || (ed.graduation_year ? `Class of ${ed.graduation_year}` : 'Dates not specified')}
                </div>
              </div>
            ))}
            {education.length === 0 && <p className="text-slate-500">No education records extracted.</p>}
          </div>
        </section>

        <section className="rounded-xl border border-slate-200 bg-white p-6 shadow-xs">
          <h2 className="text-base font-semibold text-slate-900">Projects ({projects.length})</h2>
          <div className="mt-3 space-y-3 text-sm">
            {projects.map((p) => (
              <div key={p.id} className="rounded-lg border border-slate-200 p-3">
                <div className="font-medium text-slate-900">{p.name}</div>
                {p.description && <p className="mt-1 text-xs text-slate-600">{p.description}</p>}
              </div>
            ))}
            {projects.length === 0 && <p className="text-slate-500">No projects extracted.</p>}
          </div>
        </section>
      </div>
    </div>
  );
}
