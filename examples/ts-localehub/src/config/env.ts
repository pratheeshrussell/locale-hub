export interface AppEnv {
  appName: string
  localeHubUrl: string
  projectSlug: string
  apiKey: string
  defaultLocale: string
}

export const env: AppEnv = {
  appName: import.meta.env.VITE_APP_NAME?.trim() || 'LocaleHub TypeScript Demo',
  localeHubUrl: (import.meta.env.VITE_LOCALEHUB_URL?.trim() || 'http://localhost:8088').replace(/\/+$/, ''),
  projectSlug: import.meta.env.VITE_LOCALEHUB_PROJECT?.trim() || 'banking',
  apiKey: import.meta.env.VITE_LOCALEHUB_API_KEY?.trim() || '',
  defaultLocale: import.meta.env.VITE_DEFAULT_LOCALE?.trim() || 'en',
}
