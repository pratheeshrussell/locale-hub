import { useCallback, useEffect, useState } from 'react'
import { env } from '../config/env'
import i18n, { bundledBaseTranslations } from '../i18n'
import {
  deepMergeTranslations,
  fetchLocaleBundle,
  fetchReleaseMetadata,
  getCachedLocaleBundle,
  type FetchOutcome,
  type TranslationTree,
} from '../i18n/localeHub'

export interface UseLocaleHubResult {
  locales: string[]
  activeLocale: string
  version: number | null
  loading: boolean
  status: FetchOutcome<TranslationTree> | null
  selectLocale: (code: string) => Promise<void>
  refresh: () => Promise<void>
}

function applyLocaleBundle(code: string, remote: TranslationTree | null) {
  // For the base language ('en'), merge remote overrides onto bundled en.json.
  // For other languages, register remote strings directly so missing keys fall back to i18next's fallbackLng ('en').
  const bundle =
    code === 'en'
      ? remote
        ? deepMergeTranslations(bundledBaseTranslations, remote)
        : bundledBaseTranslations
      : (remote ?? {})

  i18n.addResourceBundle(code, 'translation', bundle, true, true)
}

export function useLocaleHub(): UseLocaleHubResult {
  const [locales, setLocales] = useState<string[]>([env.defaultLocale])
  const [activeLocale, setActiveLocale] = useState<string>(i18n.language || env.defaultLocale)
  const [version, setVersion] = useState<number | null>(null)
  const [loading, setLoading] = useState<boolean>(true)
  const [status, setStatus] = useState<FetchOutcome<TranslationTree> | null>(null)

  useEffect(() => {
    let cancelled = false

    async function init() {
      const meta = await fetchReleaseMetadata(env)
      if (cancelled) return

      if (meta.data && meta.data.locales.length > 0) {
        setLocales(Array.from(new Set([env.defaultLocale, ...meta.data.locales])))
        setVersion(meta.data.version)
      }

      const initialLocale = env.defaultLocale
      const outcome = await fetchLocaleBundle(env, initialLocale)
      if (cancelled) return

      applyLocaleBundle(initialLocale, outcome.data)
      await i18n.changeLanguage(initialLocale)
      if (cancelled) return

      setActiveLocale(initialLocale)
      if (outcome.version) setVersion(outcome.version)
      setStatus(outcome)
      setLoading(false)
    }

    void init()
    return () => {
      cancelled = true
    }
  }, [])

  const selectLocale = useCallback(async (code: string) => {
    setLoading(true)
    try {
      const cached = getCachedLocaleBundle(env, code)
      if (cached) {
        applyLocaleBundle(code, cached)
        await i18n.changeLanguage(code)
        setActiveLocale(code)
      }

      const outcome = await fetchLocaleBundle(env, code)
      applyLocaleBundle(code, outcome.data)
      await i18n.changeLanguage(code)
      setActiveLocale(code)
      if (outcome.version) setVersion(outcome.version)
      setStatus(outcome)
    } finally {
      setLoading(false)
    }
  }, [])

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      const meta = await fetchReleaseMetadata(env)
      if (meta.data && meta.data.locales.length > 0) {
        setLocales(Array.from(new Set([env.defaultLocale, ...meta.data.locales])))
        setVersion(meta.data.version)
      }
      const outcome = await fetchLocaleBundle(env, activeLocale)
      applyLocaleBundle(activeLocale, outcome.data)
      await i18n.changeLanguage(activeLocale)
      if (outcome.version) setVersion(outcome.version)
      setStatus(outcome)
    } finally {
      setLoading(false)
    }
  }, [activeLocale])

  return {
    locales,
    activeLocale,
    version,
    loading,
    status,
    selectLocale,
    refresh,
  }
}
