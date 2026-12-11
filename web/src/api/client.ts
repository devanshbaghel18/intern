import type {
  AccountResponse,
  AccountUpdateInput,
  ActivityItem,
  ApiErrorBody,
  ApiErrorEnvelope,
  Application,
  ApplicationDetail,
  ApplicationDraftUpdate,
  ApplicationEvent,
  ApplicationStats,
  ApplicationStatus,
  ApproveApplicationResponse,
  CandidateFact,
  CandidateFactInput,
  CandidateProfile,
  CandidateProfileUpdateInput,
  CandidateSkill,
  CandidateSkillInput,
  Company,
  CompanyInput,
  ControlStatus,
  ExtractedProfileResponse,
  FactCategory,
  FactVerificationStatus,
  JobAssessment,
  JobFilter,
  JobStats,
  JobWithAssessment,
  LoginRequest,
  LoginResponse,
  Paginated,
  Preferences,
  PreferencesUpdateInput,
  PrepareApplicationResponse,
  ProfileConfirmRequest,
  RegisterRequest,
  RegisterResponse,
  ResumeDocument,
  ResumeSpecialization,
  ResumeStatusResponse,
  ResumeUpdateInput,
  ResumeVersion,
  User,
} from '../types/api';

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details?: Record<string, unknown>;
  readonly requestId?: string;

  constructor(status: number, body: ApiErrorBody) {
    super(body.message || `Request failed with status ${status}`);
    this.name = 'ApiError';
    this.status = status;
    this.code = body.code || 'API_ERROR';
    this.details = body.details;
    this.requestId = body.request_id;
  }
}

let unauthorizedHandler: (() => void) | null = null;
let inMemoryToken: string | null = null;

export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler;
}

export function getStoredToken(): string | null {
  return inMemoryToken;
}

export function setStoredToken(token: string | null): void {
  inMemoryToken = token || null;
}

function buildQuery(params: Record<string, unknown>): string {
  const sp = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null || value === '') {
      continue;
    }
    sp.set(key, String(value));
  }
  const qs = sp.toString();
  return qs ? `?${qs}` : '';
}

function unwrapItems<T>(payload: T[] | { items: T[] } | null | undefined): T[] {
  if (!payload) return [];
  if (Array.isArray(payload)) return payload;
  if (Array.isArray(payload.items)) return payload.items;
  return [];
}

async function parseErrorResponse(res: Response): Promise<ApiError> {
  const headerReqId = res.headers.get('X-Request-ID') ?? undefined;
  try {
    const data = (await res.json()) as Partial<ApiErrorEnvelope> & {
      message?: string;
      code?: string;
    };
    if (data && typeof data === 'object' && data.error) {
      return new ApiError(res.status, {
        code: data.error.code || `HTTP_${res.status}`,
        message: data.error.message || res.statusText || 'Request failed',
        details: data.error.details,
        request_id: data.error.request_id ?? headerReqId,
      });
    }
    if (data && typeof data.message === 'string') {
      return new ApiError(res.status, {
        code: data.code || `HTTP_${res.status}`,
        message: data.message,
        request_id: headerReqId,
      });
    }
  } catch {
    // Non-JSON error response
  }
  return new ApiError(res.status, {
    code: `HTTP_${res.status}`,
    message: res.statusText || `HTTP ${res.status}`,
    request_id: headerReqId,
  });
}

async function request<T>(
  path: string,
  options: RequestInit & { skipAuthRedirect?: boolean } = {},
): Promise<T> {
  const { skipAuthRedirect, headers: customHeaders, body, ...rest } = options;
  const headers = new Headers(customHeaders);

  const token = getStoredToken();
  if (token && !headers.has('Authorization')) {
    headers.set('Authorization', `Bearer ${token}`);
  }

  if (body && !(body instanceof FormData) && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  const res = await fetch(path, {
    ...rest,
    headers,
    body,
    credentials: 'include',
  });

  if (!res.ok) {
    const err = await parseErrorResponse(res);
    if (res.status === 401 && !skipAuthRedirect) {
      setStoredToken(null);
      unauthorizedHandler?.();
    }
    throw err;
  }

  if (res.status === 204) {
    return undefined as T;
  }

  const contentType = res.headers.get('content-type') || '';
  if (!contentType.includes('application/json')) {
    const text = await res.text();
    if (!text) return undefined as T;
    try {
      return JSON.parse(text) as T;
    } catch {
      return text as unknown as T;
    }
  }

  return (await res.json()) as T;
}

function extractFilenameFromDisposition(
  header: string | null,
  fallback: string,
): string {
  if (!header) return fallback;
  const utf8Match = /filename\*=UTF-8''([^;]+)/i.exec(header);
  if (utf8Match?.[1]) {
    try {
      return decodeURIComponent(utf8Match[1].replace(/['"]/g, ''));
    } catch {
      return utf8Match[1];
    }
  }
  const match = /filename="?([^";]+)"?/i.exec(header);
  return match?.[1]?.trim() || fallback;
}

export const api = {
  // Health
  healthz: () => request<{ status: string }>('/healthz', { skipAuthRedirect: true }),
  readyz: () => request<{ status: string }>('/readyz', { skipAuthRedirect: true }),

  // Auth
  login: async (payload: LoginRequest): Promise<LoginResponse> => {
    const res = await request<LoginResponse>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify(payload),
      skipAuthRedirect: true,
    });
    if (res.token) {
      setStoredToken(res.token);
    }
    return res;
  },
  logout: async (): Promise<void> => {
    try {
      await request<void>('/api/v1/auth/logout', {
        method: 'POST',
        skipAuthRedirect: true,
      });
    } finally {
      setStoredToken(null);
    }
  },
  me: () =>
    request<User | { user: User }>('/api/v1/auth/me', {
      skipAuthRedirect: true,
    }).then((res) => ('user' in res ? res.user : res)),

  // Profile & Preferences & Facts
  getProfile: () => request<CandidateProfile>('/api/v1/profile'),
  updateProfile: (payload: CandidateProfileUpdateInput) =>
    request<CandidateProfile>('/api/v1/profile', {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  seedDefaultProfile: () =>
    request<CandidateProfile>('/api/v1/profile/seed-default', {
      method: 'POST',
    }),

  getPreferences: () => request<Preferences>('/api/v1/preferences'),
  updatePreferences: (payload: PreferencesUpdateInput) =>
    request<Preferences>('/api/v1/preferences', {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),

  listFacts: async (filters?: {
    category?: FactCategory | '';
    verification_status?: FactVerificationStatus | '';
  }): Promise<CandidateFact[]> => {
    const qs = buildQuery({
      category: filters?.category,
      verification_status: filters?.verification_status,
    });
    const res = await request<CandidateFact[] | { items: CandidateFact[] }>(
      `/api/v1/profile/facts${qs}`,
    );
    return unwrapItems(res);
  },
  createFact: (payload: CandidateFactInput) =>
    request<CandidateFact>('/api/v1/profile/facts', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateFact: (id: string, payload: CandidateFactInput) =>
    request<CandidateFact>(`/api/v1/profile/facts/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteFact: (id: string) =>
    request<void>(`/api/v1/profile/facts/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),

  // Resumes
  listResumes: async (): Promise<ResumeVersion[]> => {
    const res = await request<ResumeVersion[] | { items: ResumeVersion[] }>(
      '/api/v1/resumes',
    );
    return unwrapItems(res);
  },
  uploadResume: (payload: {
    file: File;
    name: string;
    specialization: ResumeSpecialization;
    is_default: boolean;
  }) => {
    const form = new FormData();
    form.append('file', payload.file);
    form.append('name', payload.name);
    form.append('specialization', payload.specialization);
    form.append('is_default', String(payload.is_default));
    return request<ResumeVersion>('/api/v1/resumes', {
      method: 'POST',
      body: form,
    });
  },
  getResume: (id: string) =>
    request<ResumeVersion>(`/api/v1/resumes/${encodeURIComponent(id)}`),
  updateResume: (id: string, payload: ResumeUpdateInput) =>
    request<ResumeVersion>(`/api/v1/resumes/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteResume: (id: string) =>
    request<void>(`/api/v1/resumes/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  downloadResume: async (id: string, fallbackFileName: string): Promise<void> => {
    const headers = new Headers();
    const token = getStoredToken();
    if (token) {
      headers.set('Authorization', `Bearer ${token}`);
    }
    const res = await fetch(
      `/api/v1/resumes/${encodeURIComponent(id)}/download`,
      {
        headers,
        credentials: 'include',
      },
    );
    if (!res.ok) {
      const err = await parseErrorResponse(res);
      if (res.status === 401) {
        setStoredToken(null);
        unauthorizedHandler?.();
      }
      throw err;
    }
    const blob = await res.blob();
    const filename = extractFilenameFromDisposition(
      res.headers.get('Content-Disposition'),
      fallbackFileName || 'resume.pdf',
    );
    const url = URL.createObjectURL(blob);
    try {
      const link = document.createElement('a');
      link.href = url;
      link.download = filename;
      document.body.appendChild(link);
      link.click();
      link.remove();
    } finally {
      URL.revokeObjectURL(url);
    }
  },

  // Companies
  listCompanies: async (): Promise<Company[]> => {
    const res = await request<Company[] | { items: Company[] }>(
      '/api/v1/companies',
    );
    return unwrapItems(res);
  },
  createCompany: (payload: CompanyInput) =>
    request<Company>('/api/v1/companies', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateCompany: (id: string, payload: CompanyInput) =>
    request<Company>(`/api/v1/companies/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteCompany: (id: string) =>
    request<void>(`/api/v1/companies/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  scanCompany: (id: string) =>
    request<{ status?: string; message?: string }>(
      `/api/v1/companies/${encodeURIComponent(id)}/scan`,
      { method: 'POST' },
    ),

  // Jobs & Assessments
  listJobs: (filter: JobFilter) => {
    const qs = buildQuery({ ...filter });
    return request<Paginated<JobWithAssessment>>(`/api/v1/jobs${qs}`);
  },
  getJobStats: () => request<JobStats>('/api/v1/jobs/stats'),
  getJob: (id: string) =>
    request<JobWithAssessment>(`/api/v1/jobs/${encodeURIComponent(id)}`),
  getJobAssessment: (id: string) =>
    request<JobAssessment>(`/api/v1/jobs/${encodeURIComponent(id)}/assessment`),
  reassessJob: (id: string) =>
    request<{ status?: string; assessment?: JobAssessment }>(
      `/api/v1/jobs/${encodeURIComponent(id)}/reassess`,
      { method: 'POST' },
    ),
  prepareApplication: (id: string) =>
    request<PrepareApplicationResponse>(
      `/api/v1/jobs/${encodeURIComponent(id)}/prepare`,
      { method: 'POST' },
    ),

  // Applications & Review Queue
  listApplications: (filter?: {
    status?: ApplicationStatus | '';
    company_id?: string;
    limit?: number;
    offset?: number;
  }) => {
    const qs = buildQuery({
      status: filter?.status,
      company_id: filter?.company_id,
      limit: filter?.limit,
      offset: filter?.offset,
    });
    return request<Paginated<Application>>(`/api/v1/applications${qs}`);
  },
  getApplicationStats: () =>
    request<ApplicationStats>('/api/v1/applications/stats'),
  getApplication: (id: string) =>
    request<ApplicationDetail>(
      `/api/v1/applications/${encodeURIComponent(id)}`,
    ),
  updateApplicationDraft: (id: string, payload: ApplicationDraftUpdate) =>
    request<Application | ApplicationDetail>(
      `/api/v1/applications/${encodeURIComponent(id)}/draft`,
      {
        method: 'PUT',
        body: JSON.stringify(payload),
      },
    ),
  approveApplication: (id: string) =>
    request<ApproveApplicationResponse | Application>(
      `/api/v1/applications/${encodeURIComponent(id)}/approve`,
      { method: 'POST' },
    ),
  rejectApplication: (id: string, reason: string) =>
    request<Application>(
      `/api/v1/applications/${encodeURIComponent(id)}/reject`,
      {
        method: 'POST',
        body: JSON.stringify({ reason }),
      },
    ),
  regenerateApplication: (id: string) =>
    request<ApplicationDetail | Application>(
      `/api/v1/applications/${encodeURIComponent(id)}/regenerate`,
      { method: 'POST' },
    ),
  updateApplicationStatus: (
    id: string,
    payload: { status: ApplicationStatus; message?: string },
  ) =>
    request<Application>(
      `/api/v1/applications/${encodeURIComponent(id)}/status`,
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
    ),
  getApplicationEvents: async (id: string): Promise<ApplicationEvent[]> => {
    const res = await request<
      ApplicationEvent[] | { items: ApplicationEvent[] }
    >(`/api/v1/applications/${encodeURIComponent(id)}/events`);
    return unwrapItems(res);
  },

  // Control Plane & Activity
  triggerDiscoveryScan: () =>
    request<{ status?: string; message?: string }>(
      '/api/v1/control/discovery/scan',
      { method: 'POST' },
    ),
  pauseDiscovery: (paused: boolean) =>
    request<ControlStatus>('/api/v1/control/discovery/pause', {
      method: 'POST',
      body: JSON.stringify({ paused }),
    }),
  pauseApplications: (paused: boolean) =>
    request<ControlStatus>('/api/v1/control/applications/pause', {
      method: 'POST',
      body: JSON.stringify({ paused }),
    }),
  getControlStatus: () => request<ControlStatus>('/api/v1/control/status'),
  getActivity: async (): Promise<ActivityItem[]> => {
    const res = await request<ActivityItem[] | { items: ActivityItem[] }>(
      '/api/v1/activity',
    );
    return unwrapItems(res);
  },

  // Multi-Tenant Auth, Onboarding & Account (Milestone 1+)
  register: async (payload: RegisterRequest): Promise<RegisterResponse> => {
    const res = await request<RegisterResponse>('/api/v1/auth/register', {
      method: 'POST',
      body: JSON.stringify(payload),
      skipAuthRedirect: true,
    });
    if (res.token) {
      setStoredToken(res.token);
    }
    return res;
  },
  verifyEmail: (token: string) =>
    request<{ status?: string; message?: string }>('/api/v1/auth/verify-email', {
      method: 'POST',
      body: JSON.stringify({ token }),
      skipAuthRedirect: true,
    }),
  forgotPassword: (email: string) =>
    request<{ status?: string; message?: string }>('/api/v1/auth/forgot-password', {
      method: 'POST',
      body: JSON.stringify({ email }),
      skipAuthRedirect: true,
    }),
  resetPassword: (token: string, newPassword: string) =>
    request<{ status?: string; message?: string }>('/api/v1/auth/reset-password', {
      method: 'POST',
      body: JSON.stringify({ token, new_password: newPassword }),
      skipAuthRedirect: true,
    }),
  getAccount: () => request<AccountResponse>('/api/v1/account'),
  updateAccount: (payload: AccountUpdateInput) =>
    request<AccountResponse>('/api/v1/account', {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  exportAccountData: () => request<Record<string, unknown>>('/api/v1/account/export'),
  deleteAccount: async (): Promise<void> => {
    await request<void>('/api/v1/account', { method: 'DELETE' });
    setStoredToken(null);
  },

  uploadOnboardingResume: (formData: FormData) =>
    request<{ resume_document: ResumeDocument; resume_version?: ResumeVersion }>(
      '/api/v1/resumes/upload',
      {
        method: 'POST',
        body: formData,
      },
    ),
  getResumeStatus: (id: string) =>
    request<ResumeStatusResponse>(
      `/api/v1/resumes/${encodeURIComponent(id)}/status`,
    ),
  getExtractedProfile: () =>
    request<ExtractedProfileResponse>('/api/v1/profile/extracted'),
  confirmExtractedProfile: (payload: ProfileConfirmRequest) =>
    request<{ status?: string; profile?: CandidateProfile }>(
      '/api/v1/profile/confirm',
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
    ),
  listSkills: async (): Promise<CandidateSkill[]> => {
    const res = await request<CandidateSkill[] | { items: CandidateSkill[] }>(
      '/api/v1/profile/skills',
    );
    return unwrapItems(res);
  },
  createSkill: (payload: CandidateSkillInput) =>
    request<CandidateSkill>('/api/v1/profile/skills', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateSkill: (id: string, payload: Partial<CandidateSkillInput>) =>
    request<CandidateSkill>(`/api/v1/profile/skills/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteSkill: (id: string) =>
    request<void>(`/api/v1/profile/skills/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
};
