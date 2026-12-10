import {
  Archive,
  Download,
  FileText,
  Star,
  Upload,
} from 'lucide-react';
import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { api, ApiError } from '../api/client';
import { EmptyState, ErrorState, LoadingState } from '../components/StateNotice';
import { StatusBadge } from '../components/StatusBadge';
import type { ResumeSpecialization, ResumeVersion } from '../types/api';
import { formatBytes, formatDateTime, formatEnumLabel } from '../utils/format';

const SPECIALIZATIONS: ResumeSpecialization[] = [
  'software_engineering',
  'backend_engineering',
  'devops_sre_infra',
  'general',
];

export function ResumesPage() {
  const [resumes, setResumes] = useState<ResumeVersion[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ tone: 'success' | 'error'; text: string } | null>(
    null,
  );

  // Upload form
  const [file, setFile] = useState<File | null>(null);
  const [name, setName] = useState('');
  const [specialization, setSpecialization] =
    useState<ResumeSpecialization>('software_engineering');
  const [isDefault, setIsDefault] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);

  const loadResumes = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const list = await api.listResumes();
      setResumes(list);
    } catch (err) {
      setError(
        err instanceof ApiError ? err.message : 'Failed to load resumes.',
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    let active = true;
    api
      .listResumes()
      .then((list) => {
        if (!active) return;
        setResumes(list);
        setError(null);
      })
      .catch((err) => {
        if (!active) return;
        setError(
          err instanceof ApiError ? err.message : 'Failed to load resumes.',
        );
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  async function handleUpload(e: FormEvent) {
    e.preventDefault();
    if (!file) {
      setNotice({ tone: 'error', text: 'Please select a PDF file to upload.' });
      return;
    }
    if (
      file.type &&
      file.type !== 'application/pdf' &&
      !file.name.toLowerCase().endsWith('.pdf')
    ) {
      setNotice({ tone: 'error', text: 'Only PDF files are accepted.' });
      return;
    }
    setUploading(true);
    setNotice(null);
    try {
      await api.uploadResume({
        file,
        name: name.trim() || file.name.replace(/\.pdf$/i, ''),
        specialization,
        is_default: isDefault,
      });
      setFile(null);
      setName('');
      setIsDefault(false);
      await loadResumes();
      setNotice({ tone: 'success', text: 'Resume uploaded successfully.' });
    } catch (err) {
      setNotice({
        tone: 'error',
        text: err instanceof ApiError ? err.message : 'Resume upload failed.',
      });
    } finally {
      setUploading(false);
    }
  }

  async function handleSetDefault(resume: ResumeVersion) {
    setBusyId(resume.id);
    setNotice(null);
    try {
      await api.updateResume(resume.id, { is_default: true });
      await loadResumes();
      setNotice({
        tone: 'success',
        text: `"${resume.name}" is now the default resume.`,
      });
    } catch (err) {
      setNotice({
        tone: 'error',
        text:
          err instanceof ApiError
            ? err.message
            : 'Failed to update default resume.',
      });
    } finally {
      setBusyId(null);
    }
  }

  async function handleSpecializationChange(
    resume: ResumeVersion,
    nextSpec: ResumeSpecialization,
  ) {
    setBusyId(resume.id);
    setNotice(null);
    try {
      const updated = await api.updateResume(resume.id, {
        specialization: nextSpec,
      });
      setResumes((prev) => prev.map((r) => (r.id === resume.id ? updated : r)));
      setNotice({ tone: 'success', text: 'Resume specialization updated.' });
    } catch (err) {
      setNotice({
        tone: 'error',
        text:
          err instanceof ApiError
            ? err.message
            : 'Failed to update specialization.',
      });
    } finally {
      setBusyId(null);
    }
  }

  async function handleDownload(resume: ResumeVersion) {
    setBusyId(resume.id);
    setNotice(null);
    try {
      await api.downloadResume(resume.id, resume.file_name);
    } catch (err) {
      setNotice({
        tone: 'error',
        text: err instanceof ApiError ? err.message : 'Download failed.',
      });
    } finally {
      setBusyId(null);
    }
  }

  async function handleArchive(resume: ResumeVersion) {
    setBusyId(resume.id);
    setNotice(null);
    try {
      await api.deleteResume(resume.id);
      await loadResumes();
      setNotice({ tone: 'success', text: `Archived "${resume.name}".` });
    } catch (err) {
      setNotice({
        tone: 'error',
        text: err instanceof ApiError ? err.message : 'Failed to archive resume.',
      });
    } finally {
      setBusyId(null);
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight text-slate-900">
          Resume Manager
        </h1>
        <p className="mt-1 text-sm text-slate-600">
          Upload immutable PDF resume versions by specialization. InternPilot
          selects the best matching file without altering the PDF bytes.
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

      {/* Upload Form */}
      <form
        onSubmit={handleUpload}
        className="rounded-xl border border-slate-200 bg-white p-5"
      >
        <h2 className="text-base font-semibold text-slate-900">
          Upload New Resume Version
        </h2>
        <div className="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <div>
            <label htmlFor="res-file" className="block text-xs font-medium text-slate-700">
              PDF File
            </label>
            <input
              id="res-file"
              type="file"
              accept="application/pdf,.pdf"
              required
              onChange={(e) => {
                const selected = e.target.files?.[0] ?? null;
                setFile(selected);
                if (selected && !name) {
                  setName(selected.name.replace(/\.pdf$/i, ''));
                }
              }}
              className="mt-1 block w-full text-sm text-slate-700 file:mr-3 file:rounded-lg file:border-0 file:bg-indigo-50 file:px-3 file:py-1.5 file:text-xs file:font-semibold file:text-indigo-700 hover:file:bg-indigo-100"
            />
          </div>

          <div>
            <label htmlFor="res-name" className="block text-xs font-medium text-slate-700">
              Label / Name
            </label>
            <input
              id="res-name"
              type="text"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g. Backend Go Resume v2"
              className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
            />
          </div>

          <div>
            <label htmlFor="res-spec" className="block text-xs font-medium text-slate-700">
              Specialization
            </label>
            <select
              id="res-spec"
              value={specialization}
              onChange={(e) =>
                setSpecialization(e.target.value as ResumeSpecialization)
              }
              className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm"
            >
              {SPECIALIZATIONS.map((spec) => (
                <option key={spec} value={spec}>
                  {formatEnumLabel(spec)}
                </option>
              ))}
            </select>
          </div>

          <div className="flex items-end justify-between gap-3">
            <label className="inline-flex items-center gap-2 text-sm text-slate-700">
              <input
                type="checkbox"
                checked={isDefault}
                onChange={(e) => setIsDefault(e.target.checked)}
                className="h-4 w-4 rounded border-slate-300 text-indigo-600"
              />
              Set as default
            </label>

            <button
              type="submit"
              disabled={uploading}
              className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-700 disabled:opacity-50"
            >
              <Upload className="h-3.5 w-3.5" aria-hidden="true" />
              {uploading ? 'Uploading...' : 'Upload PDF'}
            </button>
          </div>
        </div>
      </form>

      {/* Version History */}
      {loading && <LoadingState label="Loading resume versions..." />}

      {!loading && error && (
        <ErrorState
          title="Could not load resumes"
          message={error}
          onRetry={() => void loadResumes()}
        />
      )}

      {!loading && !error && resumes.length === 0 && (
        <EmptyState
          title="No resumes uploaded"
          description="Upload at least one PDF resume so InternPilot can attach verified resumes to prepared applications."
        />
      )}

      {!loading && !error && resumes.length > 0 && (
        <div className="space-y-3">
          {resumes.map((resume) => (
            <article
              key={resume.id}
              className="rounded-xl border border-slate-200 bg-white p-5"
            >
              <div className="flex flex-wrap items-start justify-between gap-4">
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <FileText
                      className="h-4 w-4 text-indigo-600"
                      aria-hidden="true"
                    />
                    <h3 className="text-base font-semibold text-slate-900">
                      {resume.name}
                    </h3>
                    <StatusBadge tone="neutral">
                      v{resume.version_number}
                    </StatusBadge>
                    {resume.is_default && (
                      <StatusBadge tone="emerald">Default</StatusBadge>
                    )}
                    {resume.is_archived && (
                      <StatusBadge tone="amber">Archived</StatusBadge>
                    )}
                    <StatusBadge
                      tone={
                        resume.extraction_status === 'completed'
                          ? 'indigo'
                          : 'neutral'
                      }
                    >
                      Extraction: {resume.extraction_status}
                    </StatusBadge>
                  </div>

                  <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-slate-600">
                    <span>File: {resume.file_name}</span>
                    <span>Size: {formatBytes(resume.file_size_bytes)}</span>
                    <span className="font-mono">
                      SHA-256: {resume.sha256_hash.slice(0, 12)}&hellip;
                    </span>
                    <span>Uploaded: {formatDateTime(resume.created_at)}</span>
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  <label className="sr-only" htmlFor={`spec-${resume.id}`}>
                    Specialization for {resume.name}
                  </label>
                  <select
                    id={`spec-${resume.id}`}
                    value={resume.specialization}
                    disabled={busyId === resume.id || resume.is_archived}
                    onChange={(e) =>
                      void handleSpecializationChange(
                        resume,
                        e.target.value as ResumeSpecialization,
                      )
                    }
                    className="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs"
                  >
                    {SPECIALIZATIONS.map((spec) => (
                      <option key={spec} value={spec}>
                        {formatEnumLabel(spec)}
                      </option>
                    ))}
                  </select>

                  {!resume.is_default && !resume.is_archived && (
                    <button
                      type="button"
                      disabled={busyId === resume.id}
                      onClick={() => void handleSetDefault(resume)}
                      className="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                    >
                      <Star className="h-3.5 w-3.5" aria-hidden="true" />
                      Set default
                    </button>
                  )}

                  <button
                    type="button"
                    disabled={busyId === resume.id}
                    onClick={() => void handleDownload(resume)}
                    className="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                  >
                    <Download className="h-3.5 w-3.5" aria-hidden="true" />
                    Download PDF
                  </button>

                  {!resume.is_archived && (
                    <button
                      type="button"
                      disabled={busyId === resume.id}
                      onClick={() => void handleArchive(resume)}
                      className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-white px-3 py-1.5 text-xs font-medium text-rose-700 hover:bg-rose-50 disabled:opacity-50"
                    >
                      <Archive className="h-3.5 w-3.5" aria-hidden="true" />
                      Archive
                    </button>
                  )}
                </div>
              </div>
            </article>
          ))}
        </div>
      )}
    </div>
  );
}
