# Vanilla TypeScript (Zero-SDK) LocaleHub Example

Minimal framework-independent TypeScript example consuming LocaleHub over standard HTTP with **zero dependencies**:

- Ships only a bundled base [`src/locales/en.json`](src/locales/en.json) for instant offline-safe rendering and missing-key fallback.
- Reads configuration from `.env` (`VITE_APP_NAME`, `VITE_LOCALEHUB_URL`, `VITE_LOCALEHUB_PROJECT`, optional `VITE_LOCALEHUB_API_KEY`).
- Fetches available languages dynamically from `GET /api/v1/{project}/latest.json`.
- Loads and caches selected language bundles via `GET /api/v1/{project}/latest/{locale}.json` with `If-None-Match` (`ETag` / `304 Not Modified`), recursive merging (arrays replaced wholesale, explicit `null` preserved), and `localStorage` fallback.

## Structure

- `src/config/env.ts` — typed Vite environment config
- `src/locales/en.json` — bundled base English fallback translations
- `src/localeClient.ts` — framework-agnostic HTTP fetch client, ETag cache, recursive merge, and locale labels
- `src/localeClient.test.ts` — Vitest unit tests covering merge semantics, `304`, invalid JSON protection, and offline fallback
- `src/main.ts` — simple translated UI with dynamic language selector and offline toggle

## Run

```bash
cp .env.example .env
npm install
npm test -- --run
npm run dev
```
