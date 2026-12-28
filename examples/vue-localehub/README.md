# Vue 3 + `vue-i18n@11` LocaleHub Example

Minimal Vue 3 + TypeScript example showing how to consume LocaleHub with `vue-i18n@11` and **no LocaleHub SDK**:

- Ships only a bundled base [`src/locales/en.json`](src/locales/en.json) for instant offline-safe rendering and missing-key fallback.
- Reads configuration from `.env` (`VITE_APP_NAME`, `VITE_LOCALEHUB_URL`, `VITE_LOCALEHUB_PROJECT`, optional `VITE_LOCALEHUB_API_KEY`).
- Fetches available languages dynamically from `GET /api/v1/{project}/latest.json`.
- Loads and caches selected language bundles via `GET /api/v1/{project}/latest/{locale}.json` with `If-None-Match` (`ETag` / `304 Not Modified`) and `localStorage` fallback.

## Structure

- `src/config/env.ts` — typed Vite environment config
- `src/locales/en.json` — bundled base English fallback translations
- `src/i18n/localeHub.ts` — HTTP fetch helpers, ETag cache, recursive merge, and locale labels
- `src/i18n/index.ts` — `vue-i18n@11` (`legacy: false`) initialization
- `src/composables/useLocaleHub.ts` — Vue composable managing available locales, language switching, and sync state
- `src/App.vue` — simple translated UI with dynamic language selector

## Run

```bash
cp .env.example .env
npm install
npm run dev
```
