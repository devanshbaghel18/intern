import { useEffect, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { CheckCircle2, FileUp, Loader2, AlertCircle } from 'lucide-react';
import { ApiError, api } from '../api/client';
import type { ResumeDocument, ResumeStatusResponse } from '../types/api';

const MAX_FILE_BYTES = 10 * 1024 * 1024;
const ALLOWED_EXTENSIONS = ['.pdf', '.docx'];

export function OnboardingPage() {
  const [file, setFile] = useState<File | null>(null);
  const [name, setName] = useState('');
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [uploadedDoc, setUploadedDoc] = useState<ResumeDocument | null>(null);
  const [statusData, setStatusData] = useState<ResumeStatusResponse | null>(null);

  useEffect(() => {
    if (!uploadedDoc) return;
    const currentStatus = statusData?.resume_document.parsing_status ?? uploadedDoc.parsing_status;
    if (currentStatus === 'EXTRACTED' || currentStatus === 'FAILED') return;

    let active = true;
    const timer = setInterval(() => {
      void api
        .getResumeStatus(uploadedDoc.id)
        .then((res) => {
          if (active) setStatusData(res);
        })
        .catch(() => {
          // Keep polling quietly on transient errors
        });
    }, 2000);

    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [uploadedDoc, statusData?.resume_document.parsing_status]);

  function handleFileChange(selected: File | null) {
    setError(null);
    if (!selected) {
      setFile(null);
      return;
    }
    const lower = selected.name.toLowerCase();
    if (!ALLOWED_EXTENSIONS.some((ext) => lower.endsWith(ext))) {
      setError('Only PDF (.pdf) and Word (.docx) resumes are supported.');
      setFile(null);
      return;
    }
    if (selected.size > MAX_FILE_BYTES) {
      setError('Resume file size must be 10 MiB or less.');
      setFile(null);
      return;
    }
    setFile(selected);
    if (!name) {
      setName(selected.name.replace(/\.(pdf|docx)$/i, ''));
    }
  }

  async function handleUpload(e: FormEvent) {
    e.preventDefault();
    if (!file) {
      setError('Please select a PDF or DOCX resume file.');
      return;
    }
    setError(null);
    setUploading(true);
    try {
      const formData = new FormData();
      formData.append('file', file);
      formData.append('name', name.trim() || file.name);
      formData.append('is_default', 'true');
      const res = await api.uploadOnboardingResume(formData);
      setUploadedDoc(res.resume_document);
      setStatusData({ resume_document: res.resume_document, extraction: null });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to upload resume.');
    } finally {
      setUploading(false);
    }
  }

  const activeDoc = statusData?.resume_document ?? uploadedDoc;
  const parsingStatus = activeDoc?.parsing_status;

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <div>
        <h1 className="text-2xl font-semibold text-slate-900">Resume Onboarding</h1>
        <p className="mt-1 text-sm text-slate-600">
          Upload your resume in PDF or DOCX format. InternPilot stores it privately and extracts your skills, projects, education, and experience for your review.
        </p>
      </div>

      <section className="rounded-xl border border-slate-200 bg-white p-6 shadow-xs">
        <h2 className="text-base font-semibold text-slate-900">Step 1: Upload your resume</h2>
        <form onSubmit={handleUpload} className="mt-4 space-y-4">
          {error && (
            <div role="alert" className="rounded-lg border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">
              {error}
            </div>
          )}

          <div>
            <label htmlFor="onboarding-resume-name" className="block text-sm font-medium text-slate-800">
              Resume label
            </label>
            <input
              id="onboarding-resume-name"
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g. Software Engineering Resume"
              className="mt-1.5 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-900"
            />
          </div>

          <div>
            <label htmlFor="onboarding-resume-file" className="block text-sm font-medium text-slate-800">
              Resume file (PDF or DOCX, max 10 MiB)
            </label>
            <input
              id="onboarding-resume-file"
              type="file"
              accept=".pdf,.docx,application/pdf,application/vnd.openxmlformats-officedocument.wordprocessingml.document"
              onChange={(e) => handleFileChange(e.target.files?.[0] ?? null)}
              className="mt-1.5 block w-full rounded-lg border border-slate-300 bg-slate-50 px-3 py-2 text-sm text-slate-700"
            />
          </div>

          <button
            type="submit"
            disabled={uploading || !file}
            className="inline-flex items-center gap-2 rounded-lg bg-indigo-600 px-4 py-2.5 text-sm font-semibold text-white hover:bg-indigo-700 disabled:cursor-not-allowed disabled:opacity-60"
          >
            <FileUp className="h-4 w-4" aria-hidden="true" />
            {uploading ? 'Uploading securely...' : 'Upload & Extract Profile'}
          </button>
        </form>
      </section>

      {activeDoc && (
        <section className="rounded-xl border border-slate-200 bg-white p-6 shadow-xs">
          <h2 className="text-base font-semibold text-slate-900">Step 2: Extraction status</h2>
          <div className="mt-4 flex items-start gap-3 rounded-lg border border-slate-200 bg-slate-50 p-4">
            {parsingStatus === 'EXTRACTED' ? (
              <CheckCircle2 className="mt-0.5 h-5 w-5 shrink-0 text-emerald-600" aria-hidden="true" />
            ) : parsingStatus === 'FAILED' ? (
              <AlertCircle className="mt-0.5 h-5 w-5 shrink-0 text-rose-600" aria-hidden="true" />
            ) : (
              <Loader2 className="mt-0.5 h-5 w-5 shrink-0 animate-spin text-indigo-600" aria-hidden="true" />
            )}
            <div className="flex-1 text-sm">
              <div className="font-medium text-slate-900">
                {activeDoc.original_filename} — Status: {parsingStatus}
              </div>
              {parsingStatus === 'PENDING' || parsingStatus === 'PROCESSING' ? (
                <p className="mt-1 text-slate-600">
                  Analyzing your resume structure, skills, projects, and education...
                </p>
              ) : null}
              {parsingStatus === 'FAILED' && (
                <p className="mt-1 text-rose-700">
                  {activeDoc.parsing_error || 'Extraction failed. Please try uploading a different file.'}
                </p>
              )}
              {parsingStatus === 'EXTRACTED' && (
                <div className="mt-3 flex flex-wrap gap-3">
                  <Link
                    to="/profile/review"
                    className="inline-flex items-center rounded-lg bg-indigo-600 px-4 py-2 text-sm font-semibold text-white hover:bg-indigo-700"
                  >
                    Review & Confirm Extracted Profile
                  </Link>
                </div>
              )}
            </div>
          </div>
        </section>
      )}
    </div>
  );
}
