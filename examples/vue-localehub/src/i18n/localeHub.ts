import type { AppEnv } from '../config/env'

export type TranslationTree = Record<string, unknown>

export interface ReleaseMetadata {
  project: string
  version: number
  defaultLocale: string
  locales: string[]
  publishedAt: string
}

interface CachedItem<T> {
  etag: string | null
  version: number | null
  data: T
}

export interface FetchOutcome<T> {
  data: T | null
  status: number | 'offline' | 'error'
  source: 'remote' | 'cache' | 'bundled'
  version: number | null
  etag: string | null
  message: string
}

function isPlainObject(val: unknown): val is TranslationTree {
  return typeof val === 'object' && val !== null && !Array.isArray(val)
}

/**
 * Recursively merges remote translations onto a bundled baseline:
 * - Nested plain objects merge recursively
 * - Arrays are replaced wholesale
 * - Explicit `null` values are preserved as `null`
 * - Keys missing from remote retain bundled baseline values
 */
export function deepMergeTranslations(base: TranslationTree, remote: TranslationTree): TranslationTree {
  const result: TranslationTree = { ...base }
  for (const key of Object.keys(remote)) {
    const remoteVal = remote[key]
    const baseVal = result[key]

    if (remoteVal === null) {
      result[key] = null
    } else if (Array.isArray(remoteVal)) {
      result[key] = [...remoteVal]
    } else if (isPlainObject(remoteVal) && isPlainObject(baseVal)) {
      result[key] = deepMergeTranslations(baseVal, remoteVal)
    } else if (isPlainObject(remoteVal)) {
      result[key] = deepMergeTranslations({}, remoteVal)
    } else {
      result[key] = remoteVal
    }
  }
  return result
}

function buildHeaders(apiKey: string, etag: string | null): Record<string, string> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (etag) headers['If-None-Match'] = etag
  if (apiKey) headers['X-API-Key'] = apiKey
  return headers
}

function readCache<T>(key: string): CachedItem<T> | null {
  try {
    const raw = window.localStorage.getItem(key)
    if (!raw) return null
    return JSON.parse(raw) as CachedItem<T>
  } catch {
    return null
  }
}

function writeCache<T>(key: string, entry: CachedItem<T>): void {
  try {
    window.localStorage.setItem(key, JSON.stringify(entry))
  } catch {
    // Ignore storage quota or private-mode failures
  }
}

function parseVersion(raw: string | null): number | null {
  if (!raw) return null
  const n = Number(raw)
  return Number.isInteger(n) && n > 0 ? n : null
}

function metaCacheKey(cfg: AppEnv): string {
  return `lh_vue_meta::${cfg.projectSlug}`
}

function localeCacheKey(cfg: AppEnv, locale: string): string {
  return `lh_vue_locale::${cfg.projectSlug}::${locale}`
}

export function getCachedLocaleBundle(cfg: AppEnv, locale: string): TranslationTree | null {
  const cached = readCache<TranslationTree>(localeCacheKey(cfg, locale))
  return cached && isPlainObject(cached.data) ? cached.data : null
}

export async function fetchReleaseMetadata(cfg: AppEnv): Promise<FetchOutcome<ReleaseMetadata>> {
  const key = metaCacheKey(cfg)
  const cached = readCache<ReleaseMetadata>(key)
  const url = `${cfg.localeHubUrl}/api/v1/${encodeURIComponent(cfg.projectSlug)}/latest.json`

  try {
    const resp = await fetch(url, {
      method: 'GET',
      headers: buildHeaders(cfg.apiKey, cached?.etag ?? null),
    })

    if (resp.status === 304 && cached) {
      return {
        data: cached.data,
        status: 304,
        source: 'cache',
        version: cached.data.version,
        etag: resp.headers.get('ETag') ?? cached.etag,
        message: 'Metadata unchanged (304 Not Modified)',
      }
    }

    if (!resp.ok) {
      return {
        data: cached?.data ?? null,
        status: resp.status,
        source: cached ? 'cache' : 'bundled',
        version: cached?.data.version ?? null,
        etag: cached?.etag ?? null,
        message: `Metadata request returned HTTP ${resp.status}`,
      }
    }

    const parsed = (await resp.json()) as ReleaseMetadata
    if (!parsed || !Array.isArray(parsed.locales)) {
      throw new Error('Invalid release metadata format')
    }

    const etag = resp.headers.get('ETag')
    writeCache(key, { etag, version: parsed.version, data: parsed })

    return {
      data: parsed,
      status: 200,
      source: 'remote',
      version: parsed.version,
      etag,
      message: `Loaded v${parsed.version} metadata (${parsed.locales.length} languages)`,
    }
  } catch (err) {
    return {
      data: cached?.data ?? null,
      status: 'offline',
      source: cached ? 'cache' : 'bundled',
      version: cached?.data.version ?? null,
      etag: cached?.etag ?? null,
      message: err instanceof Error ? err.message : 'LocaleHub unreachable',
    }
  }
}

export async function fetchLocaleBundle(
  cfg: AppEnv,
  locale: string,
): Promise<FetchOutcome<TranslationTree>> {
  const key = localeCacheKey(cfg, locale)
  const cached = readCache<TranslationTree>(key)
  const url = `${cfg.localeHubUrl}/api/v1/${encodeURIComponent(cfg.projectSlug)}/latest/${encodeURIComponent(locale)}.json`

  try {
    const resp = await fetch(url, {
      method: 'GET',
      headers: buildHeaders(cfg.apiKey, cached?.etag ?? null),
    })

    if (resp.status === 304 && cached) {
      return {
        data: cached.data,
        status: 304,
        source: 'cache',
        version: parseVersion(resp.headers.get('X-LocaleHub-Version')) ?? cached.version,
        etag: resp.headers.get('ETag') ?? cached.etag,
        message: `Up to date (${locale} · 304 Not Modified)`,
      }
    }

    if (!resp.ok) {
      return {
        data: cached?.data ?? null,
        status: resp.status,
        source: cached ? 'cache' : 'bundled',
        version: cached?.version ?? null,
        etag: cached?.etag ?? null,
        message: `HTTP ${resp.status} for ${locale} — using ${cached ? 'cached' : 'bundled'} fallback`,
      }
    }

    const parsed: unknown = await resp.json()
    if (!isPlainObject(parsed)) {
      throw new Error('Downloaded translation payload must be a JSON object')
    }

    const etag = resp.headers.get('ETag')
    const version = parseVersion(resp.headers.get('X-LocaleHub-Version'))
    writeCache(key, { etag, version, data: parsed })

    return {
      data: parsed,
      status: 200,
      source: 'remote',
      version,
      etag,
      message: `Loaded ${locale}${version ? ` (v${version})` : ''} from LocaleHub`,
    }
  } catch (err) {
    return {
      data: cached?.data ?? null,
      status: 'offline',
      source: cached ? 'cache' : 'bundled',
      version: cached?.version ?? null,
      etag: cached?.etag ?? null,
      message: `${err instanceof Error ? err.message : 'Network error'} — using ${cached ? 'cached' : 'bundled'} fallback`,
    }
  }
}

export function formatLocaleLabel(code: string): string {
  try {
    const dn = new Intl.DisplayNames(['en'], { type: 'language' })
    const name = dn.of(code)
    return name ? `${name} (${code})` : code
  } catch {
    return code
  }
}
