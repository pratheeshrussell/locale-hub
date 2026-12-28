export type TranslationTree = Record<string, unknown>

export interface ReleaseMetadata {
  project: string
  version: number
  defaultLocale: string
  locales: string[]
  publishedAt: string
}

export interface CachedLocaleEntry {
  version: number | null
  etag: string | null
  data: TranslationTree
  updatedAt: string
}

export interface SyncStatus {
  httpStatus: number | 'offline' | 'error'
  etag: string | null
  version: number | null
  source: 'remote' | 'cache' | 'bundled'
  message: string
}

export interface StorageLike {
  getItem(key: string): string | null
  setItem(key: string, value: string): void
  removeItem(key: string): void
}

function isPlainObject(val: unknown): val is TranslationTree {
  return typeof val === 'object' && val !== null && !Array.isArray(val)
}

/**
 * Recursively merges remote translations onto bundled baseline translations:
 * - Nested plain objects merge recursively.
 * - Arrays are replaced wholesale (never merged by index).
 * - Explicit `null` values in remote are preserved as `null` (not treated as missing).
 * - Keys omitted in remote retain their bundled baseline values.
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

/** Lookup a dotted key path (e.g. "common.save") from a nested translation tree. */
export function t(tree: TranslationTree, dottedKey: string): unknown {
  const segments = dottedKey.split('.')
  let cur: unknown = tree
  for (const seg of segments) {
    if (!isPlainObject(cur) || !(seg in cur)) return dottedKey
    cur = cur[seg]
  }
  return cur
}

export interface ClientConfig {
  baseUrl: string
  projectSlug: string
  apiKey?: string
  bundled: Record<string, TranslationTree>
  storage?: StorageLike
  fetchImpl?: typeof fetch
}

/**
 * Standard HTTP translation consumer (zero LocaleHub SDK):
 * 1. Initializes immediately from bundled baseline + valid cached remote override.
 * 2. Asynchronously checks LocaleHub HTTP endpoints using If-None-Match (ETag).
 * 3. Validates downloaded JSON before atomically replacing the cache entry.
 * 4. Fails gracefully offline without overwriting existing cached or bundled translations.
 */
export class StandardLocaleConsumer {
  private readonly cfg: ClientConfig
  private readonly fetchFn: typeof fetch

  constructor(cfg: ClientConfig) {
    this.cfg = cfg
    this.fetchFn = cfg.fetchImpl ?? ((...args) => fetch(...args))
  }

  private cacheKey(locale: string): string {
    return `localehub_cache::${this.cfg.projectSlug}::${locale}`
  }

  readCache(locale: string): CachedLocaleEntry | null {
    if (!this.cfg.storage) return null
    try {
      const raw = this.cfg.storage.getItem(this.cacheKey(locale))
      if (!raw) return null
      const parsed = JSON.parse(raw) as Partial<CachedLocaleEntry>
      if (!isPlainObject(parsed.data)) return null
      return {
        version: typeof parsed.version === 'number' ? parsed.version : null,
        etag: typeof parsed.etag === 'string' ? parsed.etag : null,
        data: parsed.data,
        updatedAt: typeof parsed.updatedAt === 'string' ? parsed.updatedAt : '',
      }
    } catch {
      return null
    }
  }

  private metaCacheKey(): string {
    return `localehub_meta::${this.cfg.projectSlug}`
  }

  /** Fetches available locales and latest release version from GET /api/v1/{project}/latest.json */
  async fetchMetadata(simulateOffline = false): Promise<ReleaseMetadata | null> {
    let cached: { etag: string | null; data: ReleaseMetadata } | null = null
    try {
      const raw = this.cfg.storage?.getItem(this.metaCacheKey())
      if (raw) cached = JSON.parse(raw) as { etag: string | null; data: ReleaseMetadata }
    } catch {
      cached = null
    }

    if (simulateOffline) return cached?.data ?? null

    const headers: Record<string, string> = { Accept: 'application/json' }
    if (cached?.etag) headers['If-None-Match'] = cached.etag
    if (this.cfg.apiKey?.trim()) headers['X-API-Key'] = this.cfg.apiKey.trim()

    const url = `${this.cfg.baseUrl.replace(/\/$/, '')}/api/v1/${encodeURIComponent(this.cfg.projectSlug)}/latest.json`
    try {
      const resp = await this.fetchFn(url, { method: 'GET', headers })
      if (resp.status === 304 && cached) return cached.data
      if (!resp.ok) return cached?.data ?? null

      const parsed = (await resp.json()) as ReleaseMetadata
      if (!parsed || !Array.isArray(parsed.locales)) return cached?.data ?? null

      this.cfg.storage?.setItem(
        this.metaCacheKey(),
        JSON.stringify({ etag: resp.headers.get('ETag'), data: parsed }),
      )
      return parsed
    } catch {
      return cached?.data ?? null
    }
  }

  /** Synchronously returns effective translations from bundled + cache (instant, offline-safe). */
  getInitialTranslations(locale: string): {
    bundled: TranslationTree
    remote: TranslationTree
    effective: TranslationTree
    cache: CachedLocaleEntry | null
  } {
    const bundled = this.cfg.bundled[locale] ?? this.cfg.bundled.en ?? {}
    const cache = this.readCache(locale)
    const remote = cache?.data ?? {}
    return {
      bundled,
      remote,
      effective: deepMergeTranslations(bundled, remote),
      cache,
    }
  }

  /** Asynchronously fetches latest published translations using standard HTTP + ETag caching. */
  async syncLocale(
    locale: string,
    simulateOffline = false,
  ): Promise<{ effective: TranslationTree; remote: TranslationTree; status: SyncStatus }> {
    const initial = this.getInitialTranslations(locale)
    if (simulateOffline) {
      return {
        effective: initial.effective,
        remote: initial.remote,
        status: {
          httpStatus: 'offline',
          etag: initial.cache?.etag ?? null,
          version: initial.cache?.version ?? null,
          source: initial.cache ? 'cache' : 'bundled',
          message: 'Offline mode active — serving cached/bundled fallback without error',
        },
      }
    }

    const headers: Record<string, string> = { Accept: 'application/json' }
    if (initial.cache?.etag) {
      headers['If-None-Match'] = initial.cache.etag
    }
    if (this.cfg.apiKey?.trim()) {
      headers['X-API-Key'] = this.cfg.apiKey.trim()
    }

    const url = `${this.cfg.baseUrl.replace(/\/$/, '')}/api/v1/${encodeURIComponent(this.cfg.projectSlug)}/latest/${encodeURIComponent(locale)}.json`

    try {
      const resp = await this.fetchFn(url, { method: 'GET', headers })

      if (resp.status === 304) {
        return {
          effective: initial.effective,
          remote: initial.remote,
          status: {
            httpStatus: 304,
            etag: resp.headers.get('ETag') ?? initial.cache?.etag ?? null,
            version: parseVersionHeader(resp.headers.get('X-LocaleHub-Version')) ?? initial.cache?.version ?? null,
            source: 'cache',
            message: '304 Not Modified — cached translation is up to date',
          },
        }
      }

      if (!resp.ok) {
        return {
          effective: initial.effective,
          remote: initial.remote,
          status: {
            httpStatus: resp.status,
            etag: initial.cache?.etag ?? null,
            version: initial.cache?.version ?? null,
            source: initial.cache ? 'cache' : 'bundled',
            message: `HTTP ${resp.status} — kept existing ${initial.cache ? 'cached' : 'bundled'} translations`,
          },
        }
      }

      const rawText = await resp.text()
      let parsed: unknown
      try {
        parsed = JSON.parse(rawText)
      } catch {
        throw new Error('Downloaded response was not valid JSON')
      }
      if (!isPlainObject(parsed)) {
        throw new Error('Downloaded translation root must be a JSON object')
      }

      const etag = resp.headers.get('ETag')
      const version = parseVersionHeader(resp.headers.get('X-LocaleHub-Version'))
      const nextEntry: CachedLocaleEntry = {
        version,
        etag,
        data: parsed,
        updatedAt: new Date().toISOString(),
      }

      // Atomic cache write after validation succeeds
      this.cfg.storage?.setItem(this.cacheKey(locale), JSON.stringify(nextEntry))

      return {
        effective: deepMergeTranslations(initial.bundled, parsed),
        remote: parsed,
        status: {
          httpStatus: 200,
          etag,
          version,
          source: 'remote',
          message: `200 OK — downloaded release ${version ? `v${version}` : ''} and merged over baseline`,
        },
      }
    } catch (err) {
      return {
        effective: initial.effective,
        remote: initial.remote,
        status: {
          httpStatus: 'error',
          etag: initial.cache?.etag ?? null,
          version: initial.cache?.version ?? null,
          source: initial.cache ? 'cache' : 'bundled',
          message: `${err instanceof Error ? err.message : 'Network error'} — retained ${initial.cache ? 'cached' : 'bundled'} fallback`,
        },
      }
    }
  }
}

function parseVersionHeader(raw: string | null): number | null {
  if (!raw) return null
  const n = Number(raw)
  return Number.isInteger(n) && n > 0 ? n : null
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
