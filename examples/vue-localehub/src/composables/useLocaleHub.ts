import { onMounted, ref } from 'vue'
import { env } from '../config/env'
import { bundledBaseTranslations, i18n } from '../i18n'
import baseEn from '../locales/en.json'
import {
  deepMergeTranslations,
  fetchLocaleBundle,
  fetchReleaseMetadata,
  getCachedLocaleBundle,
  type FetchOutcome,
  type TranslationTree,
} from '../i18n/localeHub'

function applyLocaleBundle(code: string, remote: TranslationTree | null) {
  // For the base language ('en'), merge remote overrides onto bundled en.json.
  // For other languages, register remote strings directly so missing keys fall back to fallbackLocale ('en').
  const bundle =
    code === 'en'
      ? remote
        ? deepMergeTranslations(bundledBaseTranslations, remote)
        : bundledBaseTranslations
      : (remote ?? {})

  i18n.global.setLocaleMessage(code, bundle as typeof baseEn)
}

export function useLocaleHub() {
  const locales = ref<string[]>([env.defaultLocale])
  const activeLocale = ref<string>(String(i18n.global.locale.value || env.defaultLocale))
  const version = ref<number | null>(null)
  const loading = ref<boolean>(true)
  const status = ref<FetchOutcome<TranslationTree> | null>(null)

  async function selectLocale(code: string) {
    loading.value = true
    try {
      const cached = getCachedLocaleBundle(env, code)
      if (cached) {
        applyLocaleBundle(code, cached)
        i18n.global.locale.value = code
        activeLocale.value = code
      }

      const outcome = await fetchLocaleBundle(env, code)
      applyLocaleBundle(code, outcome.data)
      i18n.global.locale.value = code
      activeLocale.value = code
      if (outcome.version) version.value = outcome.version
      status.value = outcome
    } finally {
      loading.value = false
    }
  }

  async function syncMetadataAndLocale(targetLocale: string) {
    loading.value = true
    try {
      const meta = await fetchReleaseMetadata(env)
      if (meta.data && meta.data.locales.length > 0) {
        locales.value = Array.from(new Set([env.defaultLocale, ...meta.data.locales]))
        version.value = meta.data.version
      }

      const outcome = await fetchLocaleBundle(env, targetLocale)
      applyLocaleBundle(targetLocale, outcome.data)
      i18n.global.locale.value = targetLocale
      activeLocale.value = targetLocale
      if (outcome.version) version.value = outcome.version
      status.value = outcome
    } finally {
      loading.value = false
    }
  }

  async function refresh() {
    await syncMetadataAndLocale(activeLocale.value)
  }

  onMounted(() => {
    void syncMetadataAndLocale(env.defaultLocale)
  })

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
