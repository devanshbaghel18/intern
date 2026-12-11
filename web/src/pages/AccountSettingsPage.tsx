import { useEffect, useState, type FormEvent } from 'react';
import { Download, ShieldAlert, Trash2 } from 'lucide-react';
import { ApiError, api } from '../api/client';
import { useAuth } from '../auth/useAuth';
import { ErrorState, LoadingState } from '../components/StateNotice';
import type { AccountResponse } from '../types/api';

export function AccountSettingsPage() {
  const { logout } = useAuth();
  const [account, setAccount] = useState<AccountResponse | null>(null);
  const [fullName, setFullName] = useState('');
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [deleteConfirm, setDeleteConfirm] = useState('');
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    api
      .getAccount()
      .then((res) => {
        if (!active) return;
        setAccount(res);
        setFullName(res.user.full_name ?? '');
      })
      .catch((err) => {
        if (!active) return;
        setError(err instanceof ApiError ? err.message : 'Unable to load account settings.');
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  async function handleSave(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError(null);
    setNotice(null);
    try {
      const updated = await api.updateAccount({
        full_name: fullName.trim() || undefined,
        current_password: currentPassword || undefined,
        new_password: newPassword || undefined,
      });
      setAccount(updated);
      setCurrentPassword('');
      setNewPassword('');
      setNotice('Account settings updated.');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to update account.');
    } finally {
      setSaving(false);
    }
  }

  async function handleExport() {
    setExporting(true);
    setError(null);
    try {
      const data = await api.exportAccountData();
      const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `internpilot-export-${new Date().toISOString().slice(0, 10)}.json`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to export account data.');
    } finally {
      setExporting(false);
    }
  }

  async function handleDeleteAccount() {
    if (deleteConfirm !== 'DELETE') return;
    setDeleting(true);
    setError(null);
    try {
      await api.deleteAccount();
      await logout();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to delete account.');
      setDeleting(false);
    }
  }

  if (loading) return <LoadingState label="Loading account settings..." />;
  if (error && !account) return <ErrorState message={error} />;

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <div>
        <h1 className="text-2xl font-semibold text-slate-900">Account &amp; Privacy Controls</h1>
        <p className="mt-1 text-sm text-slate-600">
          Manage your personal workspace, credentials, data export, and account deletion.
        </p>
      </div>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">
          {error}
        </div>
      )}
      {notice && (
        <div className="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-900">
          {notice}
        </div>
      )}

      {account && (
        <section className="rounded-xl border border-slate-200 bg-white p-6 shadow-xs">
          <h2 className="text-base font-semibold text-slate-900">Workspace &amp; Onboarding</h2>
          <dl className="mt-4 grid gap-3 text-sm sm:grid-cols-2">
            <div>
              <dt className="text-slate-500">Email</dt>
              <dd className="font-medium text-slate-900">{account.user.email}</dd>
            </div>
            <div>
              <dt className="text-slate-500">Workspace</dt>
              <dd className="font-medium text-slate-900">{account.tenant.name} ({account.tenant.plan})</dd>
            </div>
            <div>
              <dt className="text-slate-500">Email Verification</dt>
              <dd className="font-medium text-slate-900">
                {account.user.email_verified_at ? 'Verified' : 'Pending verification'}
              </dd>
            </div>
            <div>
              <dt className="text-slate-500">Onboarding Progress</dt>
              <dd className="font-medium text-slate-900">
                Resume: {account.onboarding.has_resume ? 'Yes' : 'No'} · Profile:{' '}
                {account.onboarding.profile_confirmed ? 'Confirmed' : 'Pending'}
              </dd>
            </div>
          </dl>
        </section>
      )}

      <section className="rounded-xl border border-slate-200 bg-white p-6 shadow-xs">
        <h2 className="text-base font-semibold text-slate-900">Profile &amp; Password</h2>
        <form onSubmit={handleSave} className="mt-4 space-y-4">
          <div>
            <label htmlFor="settings-full-name" className="block text-sm font-medium text-slate-700">
              Full Name
            </label>
            <input
              id="settings-full-name"
              type="text"
              value={fullName}
              onChange={(e) => setFullName(e.target.value)}
              className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label htmlFor="settings-current-pw" className="block text-sm font-medium text-slate-700">
                Current Password
              </label>
              <input
                id="settings-current-pw"
                type="password"
                value={currentPassword}
                onChange={(e) => setCurrentPassword(e.target.value)}
                className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div>
              <label htmlFor="settings-new-pw" className="block text-sm font-medium text-slate-700">
                New Password
              </label>
              <input
                id="settings-new-pw"
                type="password"
                minLength={8}
                value={newPassword}
                onChange={(e) => setNewPassword(e.target.value)}
                className="mt-1 block w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
          </div>
          <button
            type="submit"
            disabled={saving}
            className="rounded-lg bg-indigo-600 px-4 py-2 text-sm font-semibold text-white hover:bg-indigo-700 disabled:opacity-60"
          >
            {saving ? 'Saving...' : 'Save changes'}
          </button>
        </form>
      </section>

      <section className="rounded-xl border border-slate-200 bg-white p-6 shadow-xs">
        <h2 className="text-base font-semibold text-slate-900">Data Portability</h2>
        <p className="mt-1 text-sm text-slate-600">
          Download a complete JSON export of your profile, skills, projects, education, experience, preferences, and applications.
        </p>
        <button
          type="button"
          onClick={() => void handleExport()}
          disabled={exporting}
          className="mt-4 inline-flex items-center gap-2 rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-medium text-slate-800 hover:bg-slate-50"
        >
          <Download className="h-4 w-4" aria-hidden="true" />
          {exporting ? 'Preparing export...' : 'Export My Data (JSON)'}
        </button>
      </section>

      <section className="rounded-xl border border-rose-200 bg-rose-50/50 p-6">
        <div className="flex items-center gap-2 text-base font-semibold text-rose-900">
          <ShieldAlert className="h-5 w-5" aria-hidden="true" />
          Delete Account &amp; All Data
        </div>
        <p className="mt-1 text-sm text-rose-800">
          Permanently deletes your user account, personal workspace, stored resume files, extracted profile, and application history. This action cannot be undone.
        </p>
        <div className="mt-4 flex flex-wrap items-center gap-3">
          <input
            type="text"
            value={deleteConfirm}
            onChange={(e) => setDeleteConfirm(e.target.value)}
            placeholder="Type DELETE to confirm"
            aria-label="Type DELETE to confirm account deletion"
            className="rounded-lg border border-rose-300 bg-white px-3 py-2 text-sm"
          />
          <button
            type="button"
            disabled={deleting || deleteConfirm !== 'DELETE'}
            onClick={() => void handleDeleteAccount()}
            className="inline-flex items-center gap-2 rounded-lg bg-rose-600 px-4 py-2 text-sm font-semibold text-white hover:bg-rose-700 disabled:cursor-not-allowed disabled:opacity-50"
          >
            <Trash2 className="h-4 w-4" aria-hidden="true" />
            {deleting ? 'Deleting...' : 'Permanently Delete Account'}
          </button>
        </div>
      </section>
    </div>
  );
}
