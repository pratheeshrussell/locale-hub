import { env } from './config/env'
import baseEn from './locales/en.json'
import {
  formatLocaleLabel,
  StandardLocaleConsumer,
  t,
  type SyncStatus,
  type TranslationTree,
} from './localeClient'
import './style.css'

const client = new StandardLocaleConsumer({
  baseUrl: env.localeHubUrl,
  projectSlug: env.projectSlug,
  apiKey: env.apiKey,
  bundled: { en: baseEn },
  storage: window.localStorage,
})

const state = {
  locales: [env.defaultLocale],
  activeLocale: env.defaultLocale,
  version: null as number | null,
  offline: false,
  loading: false,
  effective: client.getInitialTranslations(env.defaultLocale).effective as TranslationTree,
  status: {
    httpStatus: 'bundled',
    etag: null,
    version: null,
    source: 'bundled',
    message: 'Initialized immediately from bundled en.json',
  } as Omit<SyncStatus, 'httpStatus'> & { httpStatus: SyncStatus['httpStatus'] | 'bundled' },
}

async function selectLocale(code: string) {
  state.activeLocale = code
  state.loading = true
  const initial = client.getInitialTranslations(code)
  state.effective = initial.effective
  render()

  try {
    const res = await client.syncLocale(code, state.offline)
    state.effective = res.effective
    state.status = res.status
    if (res.status.version) state.version = res.status.version
  } finally {
    state.loading = false
    render()
  }
}

async function syncAll() {
  state.loading = true
  render()
  try {
    const meta = await client.fetchMetadata(state.offline)
    if (meta && meta.locales.length > 0) {
      state.locales = Array.from(new Set([env.defaultLocale, ...meta.locales]))
      state.version = meta.version
    }
    const res = await client.syncLocale(state.activeLocale, state.offline)
    state.effective = res.effective
    state.status = res.status
    if (res.status.version) state.version = res.status.version
  } finally {
    state.loading = false
    render()
  }
}

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

function render() {
  const root = document.getElementById('app')
  if (!root) return

  const rawSteps = t(state.effective, 'common.steps')
  const steps = Array.isArray(rawSteps) ? rawSteps.map(String) : []
  const rawBanner = t(state.effective, 'common.promoBanner')
  const banner = typeof rawBanner === 'string' && rawBanner.length > 0 ? rawBanner : ''

  root.innerHTML = `
    <main class="page">
      <header class="card header">
        <div>
          <p class="eyebrow">
            ${escapeHtml(env.appName)} · <code>${escapeHtml(env.projectSlug)}</code>${state.version ? ` · v${state.version}` : ''}
          </p>
          <h1>${escapeHtml(String(t(state.effective, 'common.appName')))}</h1>
        </div>

        <div class="controls">
          <label class="select-label">
            <span>Language</span>
            <select id="localeSelect" ${state.loading ? 'disabled' : ''}>
              ${state.locales
                .map(
                  (code) =>
                    `<option value="${escapeHtml(code)}" ${code === state.activeLocale ? 'selected' : ''}>${escapeHtml(formatLocaleLabel(code))}</option>`,
                )
                .join('')}
            </select>
          </label>

          <label class="offline-toggle">
            <input id="offlineToggle" type="checkbox" ${state.offline ? 'checked' : ''} />
            <span>Offline</span>
          </label>

          <button id="refreshBtn" type="button" class="btn secondary" ${state.loading ? 'disabled' : ''}>
            ${state.loading ? 'Syncing...' : 'Refresh'}
          </button>
        </div>
      </header>

      <section class="card">
        ${banner ? `<div class="banner">${escapeHtml(banner)}</div>` : ''}

        <h2>Sample Translated UI</h2>
        <p class="muted">
          Zero-SDK TypeScript example. Base <code>en.json</code> is bundled locally; additional languages and updates are fetched dynamically from
          <code>${escapeHtml(env.localeHubUrl)}</code>.
        </p>

        ${
          steps.length > 0
            ? `<ol class="steps">${steps.map((s) => `<li>${escapeHtml(s)}</li>`).join('')}</ol>`
            : ''
        }

        <div class="actions">
          <button type="button" class="btn primary">${escapeHtml(String(t(state.effective, 'common.save')))}</button>
          <button type="button" class="btn secondary">${escapeHtml(String(t(state.effective, 'common.cancel')))}</button>
          <button type="button" class="btn secondary">${escapeHtml(String(t(state.effective, 'authentication.login')))}</button>
          <button type="button" class="btn secondary">${escapeHtml(String(t(state.effective, 'authentication.logout')))}</button>
        </div>
      </section>

      <footer class="card status-bar">
        <span><strong>Status:</strong> ${escapeHtml(state.status.message)}</span>
        <span class="badges">
          <span class="badge">HTTP: ${escapeHtml(String(state.status.httpStatus))}</span>
          <span class="badge">Source: ${escapeHtml(state.status.source)}</span>
        </span>
      </footer>
    </main>
  `

  document.getElementById('localeSelect')?.addEventListener('change', (ev) => {
    void selectLocale((ev.target as HTMLSelectElement).value)
  })
  document.getElementById('offlineToggle')?.addEventListener('change', (ev) => {
    state.offline = (ev.target as HTMLInputElement).checked
    void syncAll()
  })
  document.getElementById('refreshBtn')?.addEventListener('click', () => {
    void syncAll()
  })
}

render()
void syncAll()
