export type GlobalRole = 'super_admin' | 'user'
export type ProjectRole = 'owner' | 'editor' | 'viewer'
export type JsonLeafValue = string | number | boolean | null | unknown[]

export interface User {
  id: string
  email: string
  name: string
  globalRole: GlobalRole
  isActive: boolean
  createdAt: string
  updatedAt: string
}

export interface AuthResponse {
  accessToken: string
  expiresAt: string
  user: User
}

export interface Project {
  id: string
  name: string
  slug: string
  description: string
  defaultLocale: string
  isPublicDelivery: boolean
  latestReleaseVersion: number
  createdAt: string
  updatedAt: string
}

export interface ProjectSummary extends Project {
  role: ProjectRole
  localeCount: number
  keyCount: number
  missingTranslationCount: number
}

export interface ProjectMember {
  id: string
  projectId: string
  userId: string
  email: string
  name: string
  role: ProjectRole
  createdAt: string
  updatedAt: string
}

export interface LocaleWithStats {
  id: string
  projectId: string
  code: string
  displayName: string
  bcp47Tag: string
  isDefault: boolean
  createdAt: string
  totalKeys: number
  translatedKeys: number
  missingKeys: number
  completionRatio: number
}

export interface TranslationValue {
  id: string
  projectId: string
  translationKeyId: string
  localeCode: string
  value: JsonLeafValue
  version: number
  updatedBy?: string
  updatedAt: string
}

export interface TranslationKey {
  id: string
  projectId: string
  key: string
  namespace: string
  description: string
  version: number
  createdAt: string
  updatedAt: string
}

export interface TranslationKeyRow extends TranslationKey {
  translations: Record<string, TranslationValue>
}

export interface NamespaceSummary {
  namespace: string
  keyCount: number
  missingKeys: number
}

export interface KeyListResult {
  items: TranslationKeyRow[]
  total: number
  page: number
  limit: number
  totalPages: number
}

export type ImportMode = 'merge' | 'replace'

export interface ImportDiffItem {
  key: string
  oldValue?: JsonLeafValue
  newValue?: JsonLeafValue
}

export interface ImportPreview {
  locale: string
  mode: ImportMode
  totalUploadedKeys: number
  added: ImportDiffItem[]
  modified: ImportDiffItem[]
  removed: ImportDiffItem[]
  unchangedCount: number
  missingInUploadCount: number
}

export interface ImportResult {
  locale: string
  mode: ImportMode
  addedCount: number
  modifiedCount: number
  removedCount: number
  unchangedCount: number
}

export interface Release {
  id: string
  projectId: string
  version: number
  description: string
  changelog: string
  publishedBy?: string
  publishedByName: string
  restoredFromVersion?: number | null
  locales: string[]
  totalKeysCount: number
  changedKeysCount: number
  addedKeysCount: number
  modifiedKeysCount: number
  removedKeysCount: number
  metadataHash: string
  createdAt: string
  publishedAt: string
}

export interface ReleaseLocaleSummary {
  localeCode: string
  contentHash: string
  contentSize: number
  keyCount: number
}

export interface ReleaseDetail extends Release {
  snapshots: ReleaseLocaleSummary[]
}

export interface ReleaseTranslation {
  id: string
  releaseId: string
  localeCode: string
  jsonContent: string
  contentHash: string
  contentSize: number
  keyCount: number
  createdAt: string
}

export interface DiffEntry {
  key: string
  before?: JsonLeafValue
  after?: JsonLeafValue
}

export interface LocaleDiff {
  locale: string
  added: DiffEntry[]
  modified: DiffEntry[]
  removed: DiffEntry[]
  unchangedCount: number
}

export interface ReleaseDiff {
  fromVersion: number
  toVersion: number
  totalAdded: number
  totalModified: number
  totalRemoved: number
  changedKeysCount: number
  locales: LocaleDiff[]
}

export interface PublishPreview {
  currentLatestVersion: number
  nextVersion: number
  totalKeys: number
  hasChanges: boolean
  diff: ReleaseDiff
  localeCompleteness: LocaleWithStats[]
}

export interface ProjectAPIKey {
  id: string
  projectId: string
  name: string
  keyPrefix: string
  createdBy?: string
  lastUsedAt?: string | null
  expiresAt?: string | null
  revokedAt?: string | null
  createdAt: string
}

export interface CreatedAPIKey extends ProjectAPIKey {
  secret: string
}

export interface AuditLog {
  id: number
  projectId?: string
  actorType: 'user' | 'system'
  actorId?: string
  actorLabel: string
  action: string
  resourceType: string
  resourceId: string
  metadata: Record<string, unknown>
  ipAddress: string
  createdAt: string
}
