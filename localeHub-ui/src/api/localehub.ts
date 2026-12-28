import { apiRequest } from './client'
import type {
  AuditLog,
  AuthResponse,
  CreatedAPIKey,
  ImportMode,
  ImportPreview,
  ImportResult,
  JsonLeafValue,
  KeyListResult,
  LocaleWithStats,
  NamespaceSummary,
  Project,
  ProjectAPIKey,
  ProjectMember,
  ProjectRole,
  ProjectSummary,
  PublishPreview,
  Release,
  ReleaseDetail,
  ReleaseDiff,
  ReleaseTranslation,
  TranslationKey,
  TranslationKeyRow,
  TranslationValue,
  User,
} from '@/types/api'

export const authApi = {
  setupStatus: () => apiRequest<{ needsSetup: boolean }>('/api/admin/auth/setup-status', { skipAuth: true }),
  setup: (payload: { email: string; name: string; password: string }) =>
    apiRequest<AuthResponse>('/api/admin/auth/setup', { method: 'POST', body: payload, skipAuth: true }),
  login: (payload: { email: string; password: string }) =>
    apiRequest<AuthResponse>('/api/admin/auth/login', { method: 'POST', body: payload, skipAuth: true }),
  refresh: () => apiRequest<AuthResponse>('/api/admin/auth/refresh', { method: 'POST', skipAuth: true }),
  logout: () => apiRequest<void>('/api/admin/auth/logout', { method: 'POST', skipAuth: true }),
  me: () => apiRequest<User>('/api/admin/auth/me'),
  changePassword: (payload: { currentPassword: string; newPassword: string }) =>
    apiRequest<void>('/api/admin/auth/me/password', { method: 'PATCH', body: payload }),
}

export const usersApi = {
  list: () => apiRequest<{ items: User[] }>('/api/admin/users'),
  create: (payload: { email: string; name: string; password: string; globalRole: string }) =>
    apiRequest<User>('/api/admin/users', { method: 'POST', body: payload }),
  update: (userId: string, payload: { name: string; globalRole: string; isActive: boolean }) =>
    apiRequest<User>(`/api/admin/users/${userId}`, { method: 'PATCH', body: payload }),
  delete: (userId: string) => apiRequest<void>(`/api/admin/users/${userId}`, { method: 'DELETE' }),
}

export const projectsApi = {
  list: () => apiRequest<{ items: ProjectSummary[] }>('/api/admin/projects'),
  get: (slug: string) => apiRequest<ProjectSummary>(`/api/admin/projects/${slug}`),
  create: (payload: {
    name: string
    slug: string
    description: string
    defaultLocale: string
    defaultLocaleName: string
    isPublicDelivery: boolean
  }) => apiRequest<Project>('/api/admin/projects', { method: 'POST', body: payload }),
  update: (slug: string, payload: { name: string; description: string; isPublicDelivery: boolean }) =>
    apiRequest<Project>(`/api/admin/projects/${slug}`, { method: 'PATCH', body: payload }),
  delete: (slug: string) => apiRequest<void>(`/api/admin/projects/${slug}`, { method: 'DELETE' }),
  listMembers: (slug: string) => apiRequest<{ items: ProjectMember[] }>(`/api/admin/projects/${slug}/members`),
  upsertMember: (slug: string, payload: { email: string; role: ProjectRole }) =>
    apiRequest<ProjectMember>(`/api/admin/projects/${slug}/members`, { method: 'POST', body: payload }),
  removeMember: (slug: string, userId: string) =>
    apiRequest<void>(`/api/admin/projects/${slug}/members/${userId}`, { method: 'DELETE' }),
}

export const localesApi = {
  list: (slug: string) => apiRequest<{ items: LocaleWithStats[] }>(`/api/admin/projects/${slug}/locales`),
  add: (
    slug: string,
    payload: { code: string; displayName: string; bcp47Tag?: string; isDefault?: boolean },
  ) => apiRequest<LocaleWithStats>(`/api/admin/projects/${slug}/locales`, { method: 'POST', body: payload }),
  update: (
    slug: string,
    code: string,
    payload: { displayName: string; bcp47Tag?: string; isDefault?: boolean },
  ) =>
    apiRequest<LocaleWithStats>(`/api/admin/projects/${slug}/locales/${encodeURIComponent(code)}`, {
      method: 'PATCH',
      body: payload,
    }),
  delete: (slug: string, code: string) =>
    apiRequest<void>(`/api/admin/projects/${slug}/locales/${encodeURIComponent(code)}`, { method: 'DELETE' }),
}

export const translationsApi = {
  namespaces: (slug: string) =>
    apiRequest<{ items: NamespaceSummary[] }>(`/api/admin/projects/${slug}/namespaces`),
  listKeys: (
    slug: string,
    params: {
      search?: string
      namespace?: string
      missingOnly?: boolean
      missingLocale?: string
      page?: number
      limit?: number
    },
  ) => {
    const qs = new URLSearchParams()
    if (params.search) qs.set('search', params.search)
    if (params.namespace) qs.set('namespace', params.namespace)
    if (params.missingOnly) qs.set('missingOnly', 'true')
    if (params.missingLocale) qs.set('missingLocale', params.missingLocale)
    if (params.page) qs.set('page', String(params.page))
    if (params.limit) qs.set('limit', String(params.limit))
    return apiRequest<KeyListResult>(`/api/admin/projects/${slug}/keys?${qs.toString()}`)
  },
  createKey: (
    slug: string,
    payload: { key: string; description?: string; values?: Record<string, JsonLeafValue> },
  ) => apiRequest<TranslationKeyRow>(`/api/admin/projects/${slug}/keys`, { method: 'POST', body: payload }),
  updateKey: (
    slug: string,
    keyId: string,
    payload: { key?: string; description?: string; expectedVersion: number },
  ) => apiRequest<TranslationKey>(`/api/admin/projects/${slug}/keys/${keyId}`, { method: 'PATCH', body: payload }),
  deleteKey: (slug: string, keyId: string) =>
    apiRequest<void>(`/api/admin/projects/${slug}/keys/${keyId}`, { method: 'DELETE' }),
  upsertValue: (
    slug: string,
    keyId: string,
    locale: string,
    payload: { value: JsonLeafValue; expectedVersion: number },
  ) =>
    apiRequest<TranslationValue>(
      `/api/admin/projects/${slug}/keys/${keyId}/translations/${encodeURIComponent(locale)}`,
      { method: 'PUT', body: payload },
    ),
  deleteValue: (slug: string, keyId: string, locale: string, expectedVersion: number) =>
    apiRequest<void>(
      `/api/admin/projects/${slug}/keys/${keyId}/translations/${encodeURIComponent(locale)}?expectedVersion=${expectedVersion}`,
      { method: 'DELETE' },
    ),
  bulkSave: (
    slug: string,
    items: Array<{
      keyId: string
      localeCode: string
      value?: JsonLeafValue
      expectedVersion: number
      delete?: boolean
    }>,
  ) =>
    apiRequest<{ items: TranslationValue[] }>(`/api/admin/projects/${slug}/translations/bulk`, {
      method: 'POST',
      body: { items },
    }),
}

export const importExportApi = {
  preview: (slug: string, payload: { locale: string; mode: ImportMode; content: string }) =>
    apiRequest<ImportPreview>(`/api/admin/projects/${slug}/import/preview`, { method: 'POST', body: payload }),
  apply: (slug: string, payload: { locale: string; mode: ImportMode; content: string }) =>
    apiRequest<ImportResult>(`/api/admin/projects/${slug}/import/apply`, { method: 'POST', body: payload }),
  saveRaw: (slug: string, locale: string, rawJson: string, mode: ImportMode = 'replace') =>
    apiRequest<ImportResult>(
      `/api/admin/projects/${slug}/raw/${encodeURIComponent(locale)}?mode=${mode}`,
      { method: 'PUT', rawBody: rawJson },
    ),
  exportLocale: (slug: string, locale: string, release?: number, format: 'nested' | 'flat' = 'nested') => {
    const qs = new URLSearchParams({ download: 'false', format })
    if (release && release > 0) qs.set('release', String(release))
    return apiRequest<string>(
      `/api/admin/projects/${slug}/export/${encodeURIComponent(locale)}.json?${qs.toString()}`,
      { responseType: 'text' },
    )
  },
}

export const releasesApi = {
  list: (slug: string, page = 1, limit = 25) =>
    apiRequest<{ items: Release[]; total: number; page: number; limit: number }>(
      `/api/admin/projects/${slug}/releases?page=${page}&limit=${limit}`,
    ),
  preview: (slug: string) => apiRequest<PublishPreview>(`/api/admin/projects/${slug}/releases/preview`),
  publish: (slug: string, payload: { description: string; changelog: string }) =>
    apiRequest<Release>(`/api/admin/projects/${slug}/releases`, { method: 'POST', body: payload }),
  detail: (slug: string, version: number) =>
    apiRequest<ReleaseDetail>(`/api/admin/projects/${slug}/releases/${version}`),
  snapshot: (slug: string, version: number, locale: string) =>
    apiRequest<ReleaseTranslation>(
      `/api/admin/projects/${slug}/releases/${version}/translations/${encodeURIComponent(locale)}`,
    ),
  compare: (slug: string, from: number, to: number, locale = '') => {
    const qs = new URLSearchParams({ from: String(from), to: String(to) })
    if (locale) qs.set('locale', locale)
    return apiRequest<ReleaseDiff>(`/api/admin/projects/${slug}/releases/compare?${qs.toString()}`)
  },
  restore: (slug: string, version: number, payload: { description: string; syncDraft: boolean }) =>
    apiRequest<Release>(`/api/admin/projects/${slug}/releases/${version}/restore`, {
      method: 'POST',
      body: payload,
    }),
}

export const apiKeysApi = {
  list: (slug: string) => apiRequest<{ items: ProjectAPIKey[] }>(`/api/admin/projects/${slug}/api-keys`),
  create: (slug: string, payload: { name: string; expiresAt?: string | null }) =>
    apiRequest<CreatedAPIKey>(`/api/admin/projects/${slug}/api-keys`, { method: 'POST', body: payload }),
  revoke: (slug: string, keyId: string) =>
    apiRequest<void>(`/api/admin/projects/${slug}/api-keys/${keyId}`, { method: 'DELETE' }),
}

export const auditApi = {
  listProject: (slug: string, page = 1, limit = 50, action = '') => {
    const qs = new URLSearchParams({ page: String(page), limit: String(limit) })
    if (action) qs.set('action', action)
    return apiRequest<{ items: AuditLog[]; total: number }>(`/api/admin/projects/${slug}/audit-logs?${qs.toString()}`)
  },
  listGlobal: (page = 1, limit = 50, action = '') => {
    const qs = new URLSearchParams({ page: String(page), limit: String(limit) })
    if (action) qs.set('action', action)
    return apiRequest<{ items: AuditLog[]; total: number }>(`/api/admin/audit-logs?${qs.toString()}`)
  },
}
