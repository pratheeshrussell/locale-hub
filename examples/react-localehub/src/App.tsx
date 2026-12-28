import { useTranslation } from 'react-i18next'
import { env } from './config/env'
import { useLocaleHub } from './hooks/useLocaleHub'
import { formatLocaleLabel } from './i18n/localeHub'

export default function App() {
  const { t } = useTranslation()
  const { locales, activeLocale, version, loading, status, selectLocale, refresh } = useLocaleHub()

  const rawSteps = t('common.steps', { returnObjects: true })
  const steps = Array.isArray(rawSteps) ? rawSteps.map(String) : []
  const banner = t('common.promoBanner', { defaultValue: '' })

  return (
    <main className="page">
      <header className="card header">
        <div>
          <p className="eyebrow">
            {env.appName} · <code>{env.projectSlug}</code>
            {version ? ` · v${version}` : ''}
          </p>
          <h1>{t('common.appName')}</h1>
        </div>

        <div className="controls">
          <label className="select-label">
            <span>Language</span>
            <select
              value={activeLocale}
              disabled={loading}
              onChange={(e) => void selectLocale(e.target.value)}
            >
              {locales.map((code) => (
                <option key={code} value={code}>
                  {formatLocaleLabel(code)}
                </option>
              ))}
            </select>
          </label>

          <button type="button" className="btn secondary" disabled={loading} onClick={() => void refresh()}>
            {loading ? 'Syncing...' : 'Refresh'}
          </button>
        </div>
      </header>

      <section className="card">
        {banner && <div className="banner">{banner}</div>}

        <h2>Sample Translated UI</h2>
        <p className="muted">
          Base <code>en.json</code> is bundled locally. Additional languages and updates are fetched dynamically from{' '}
          <code>{env.localeHubUrl}</code>.
        </p>

        {steps.length > 0 && (
          <ol className="steps">
            {steps.map((step, i) => (
              <li key={i}>{step}</li>
            ))}
          </ol>
        )}

        <div className="actions">
          <button type="button" className="btn primary">
            {t('common.save')}
          </button>
          <button type="button" className="btn secondary">
            {t('common.cancel')}
          </button>
          <button type="button" className="btn secondary">
            {t('authentication.login')}
          </button>
          <button type="button" className="btn secondary">
            {t('authentication.logout')}
          </button>
        </div>
      </section>

      <footer className="card status-bar">
        <span>
          <strong>Status:</strong> {status ? status.message : 'Using bundled en.json'}
        </span>
        <span className="badges">
          <span className="badge">HTTP: {status?.status ?? 'bundled'}</span>
          <span className="badge">Source: {status?.source ?? 'bundled'}</span>
        </span>
      </footer>
    </main>
  )
}
