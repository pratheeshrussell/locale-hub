import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import { env } from '../config/env'
import baseEn from '../locales/en.json'
import { deepMergeTranslations, getCachedLocaleBundle, type TranslationTree } from './localeHub'

export const bundledBaseTranslations: TranslationTree = baseEn

// Start immediately with bundled English + any previously cached override (instant, offline-safe).
const cachedDefault = getCachedLocaleBundle(env, env.defaultLocale)
const initialDefaultBundle = cachedDefault
  ? deepMergeTranslations(bundledBaseTranslations, cachedDefault)
  : bundledBaseTranslations

void i18n.use(initReactI18next).init({
  lng: env.defaultLocale,
  fallbackLng: 'en',
  interpolation: {
    escapeValue: false, // React already escapes values
  },
  resources: {
    en: {
      translation: env.defaultLocale === 'en' ? initialDefaultBundle : bundledBaseTranslations,
    },
    ...(env.defaultLocale !== 'en'
      ? {
          [env.defaultLocale]: {
            translation: initialDefaultBundle,
          },
        }
      : {}),
  },
})

export default i18n
