import { createI18n } from 'vue-i18n'
import { env } from '../config/env'
import baseEn from '../locales/en.json'
import { deepMergeTranslations, getCachedLocaleBundle, type TranslationTree } from './localeHub'

export const bundledBaseTranslations: TranslationTree = baseEn

// Initialize synchronously with bundled en.json (instant, offline-safe).
export const i18n = createI18n({
  legacy: false,
  locale: env.defaultLocale,
  fallbackLocale: 'en',
  missingWarn: false,
  fallbackWarn: false,
  messages: {
    en: baseEn,
  } as Record<string, typeof baseEn>,
})

// Apply any previously cached remote override before first render.
const cachedDefault = getCachedLocaleBundle(env, env.defaultLocale)
if (cachedDefault) {
  const merged = deepMergeTranslations(bundledBaseTranslations, cachedDefault)
  i18n.global.setLocaleMessage(env.defaultLocale, merged as typeof baseEn)
}

export default i18n
