<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { env } from './config/env'
import { useLocaleHub } from './composables/useLocaleHub'
import { formatLocaleLabel } from './i18n/localeHub'

const { t, tm, rt, te } = useI18n()
const { locales, activeLocale, version, loading, status, selectLocale, refresh } = useLocaleHub()

const steps = computed<string[]>(() => {
  const raw = tm('common.steps')
  if (!Array.isArray(raw)) return []
  return raw.map((item) => (typeof item === 'string' ? item : rt(item)))
})

const banner = computed<string>(() => {
  if (!te('common.promoBanner')) return ''
  const raw = tm('common.promoBanner')
  if (raw === null || raw === undefined) return ''
  return t('common.promoBanner')
})

function onLocaleChange(ev: Event) {
  const code = (ev.target as HTMLSelectElement).value
  void selectLocale(code)
}
</script>

<template>
  <main class="page">
    <header class="card header">
      <div>
        <p class="eyebrow">
          {{ env.appName }} · <code>{{ env.projectSlug }}</code>
          <template v-if="version"> · v{{ version }}</template>
        </p>
        <h1>{{ t('common.appName') }}</h1>
      </div>

      <div class="controls">
        <label class="select-label">
          <span>Language</span>
          <select :value="activeLocale" :disabled="loading" @change="onLocaleChange">
            <option v-for="code in locales" :key="code" :value="code">
              {{ formatLocaleLabel(code) }}
            </option>
          </select>
        </label>

        <button type="button" class="btn secondary" :disabled="loading" @click="refresh">
          {{ loading ? 'Syncing...' : 'Refresh' }}
        </button>
      </div>
    </header>

    <section class="card">
      <div v-if="banner" class="banner">{{ banner }}</div>

      <h2>Sample Translated UI</h2>
      <p class="muted">
        Base <code>en.json</code> is bundled locally. Additional languages and updates are fetched dynamically from
        <code>{{ env.localeHubUrl }}</code>.
      </p>

      <ol v-if="steps.length > 0" class="steps">
        <li v-for="(step, idx) in steps" :key="idx">{{ step }}</li>
      </ol>

      <div class="actions">
        <button type="button" class="btn primary">{{ t('common.save') }}</button>
        <button type="button" class="btn secondary">{{ t('common.cancel') }}</button>
        <button type="button" class="btn secondary">{{ t('authentication.login') }}</button>
        <button type="button" class="btn secondary">{{ t('authentication.logout') }}</button>
      </div>
    </section>

    <footer class="card status-bar">
      <span>
        <strong>Status:</strong> {{ status ? status.message : 'Using bundled en.json' }}
      </span>
      <span class="badges">
        <span class="badge">HTTP: {{ status?.status ?? 'bundled' }}</span>
        <span class="badge">Source: {{ status?.source ?? 'bundled' }}</span>
      </span>
    </footer>
  </main>
</template>
