<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { Globe, Lock, KeyRound, Plus, Copy, Check, Trash2, ShieldAlert } from '@lucide/vue'
import { apiKeysApi, projectsApi } from '@/api/localehub'
import { useProjectsStore } from '@/stores/projects'
import { useToastStore } from '@/stores/toast'
import { ApiError } from '@/api/client'
import type { CreatedAPIKey, ProjectAPIKey } from '@/types/api'
import { copyToClipboard, formatDateTime } from '@/utils/format'

const route = useRoute()
const projectsStore = useProjectsStore()
const toast = useToastStore()

const slug = computed(() => String(route.params.slug))
const keys = ref<ProjectAPIKey[]>([])
const newKeyName = ref('')
const creating = ref(false)
const revealedKey = ref<CreatedAPIKey | null>(null)
const copiedKey = ref(false)
const copiedSnippet = ref<string>('')
const togglingPolicy = ref(false)

const origin = computed(() => window.location.origin)
const defaultLocale = computed(() => projectsStore.activeProject?.defaultLocale ?? 'en')
const latestVer = computed(() => projectsStore.activeProject?.latestReleaseVersion || 1)
const isPublic = computed(() => projectsStore.activeProject?.isPublicDelivery ?? true)

const endpoints = computed(() => [
  { label: 'Release Metadata', url: `${origin.value}/api/v1/${slug.value}/latest.json` },
  { label: 'Latest Locale JSON (Nested)', url: `${origin.value}/api/v1/${slug.value}/latest/${defaultLocale.value}.json` },
  { label: 'Latest Locale JSON (Flattened)', url: `${origin.value}/api/v1/${slug.value}/latest/${defaultLocale.value}.json?format=flat` },
  {
    label: 'Immutable Versioned JSON (Nested)',
    url: `${origin.value}/api/v1/${slug.value}/releases/${latestVer.value}/${defaultLocale.value}.json`,
  },
  {
    label: 'Immutable Versioned JSON (Flattened)',
    url: `${origin.value}/api/v1/${slug.value}/releases/${latestVer.value}/${defaultLocale.value}.json?format=flat`,
  },
])

const curlSnippet = computed(() => {
  const url = `${origin.value}/api/v1/${slug.value}/latest/${defaultLocale.value}.json`
  if (isPublic.value) {
    return `curl -i "${url}"`
  }
  return `curl -i -H "X-API-Key: lh_live_YOUR_PROJECT_KEY" "${url}"`
})

async function loadKeys() {
  if (!projectsStore.isOwner) return
  try {
    const res = await apiKeysApi.list(slug.value)
    keys.value = res.items
  } catch {
    keys.value = []
  }
}

onMounted(async () => {
  await projectsStore.loadProjectContext(slug.value)
  await loadKeys()
})
watch(slug, async () => {
  revealedKey.value = null
  await projectsStore.loadProjectContext(slug.value)
  await loadKeys()
})

async function setDeliveryMode(publicMode: boolean) {
  if (!projectsStore.activeProject || projectsStore.activeProject.isPublicDelivery === publicMode) return
  togglingPolicy.value = true
  try {
    await projectsApi.update(slug.value, {
      name: projectsStore.activeProject.name,
      description: projectsStore.activeProject.description,
      isPublicDelivery: publicMode,
    })
    await projectsStore.loadProjectContext(slug.value)
    toast.success(publicMode ? 'Delivery API set to Public' : 'Delivery API now requires a project API key')
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to update delivery policy')
  } finally {
    togglingPolicy.value = false
  }
}

async function handleCreateKey() {
  creating.value = true
  try {
    const created = await apiKeysApi.create(slug.value, { name: newKeyName.value })
    revealedKey.value = created
    newKeyName.value = ''
    toast.success('Delivery API key created')
    await loadKeys()
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to create API key')
  } finally {
    creating.value = false
  }
}

async function handleRevoke(id: string) {
  if (!confirm('Revoke this delivery API key immediately?')) return
  try {
    await apiKeysApi.revoke(slug.value, id)
    toast.success('API key revoked')
    await loadKeys()
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Revoke failed')
  }
}

async function copyText(id: string, text: string) {
  if (await copyToClipboard(text)) {
    copiedSnippet.value = id
    setTimeout(() => (copiedSnippet.value = ''), 1500)
  }
}

async function copySecret() {
  if (revealedKey.value && (await copyToClipboard(revealedKey.value.secret))) {
    copiedKey.value = true
    setTimeout(() => (copiedKey.value = false), 2000)
  }
}
</script>

<template>
  <div class="max-w-5xl mx-auto space-y-6">
    <div>
      <h1 class="text-xl font-semibold text-white">API Access & Delivery</h1>
      <p class="text-sm text-slate-400">
        Configure public or API-key-protected HTTP delivery for published translation releases
      </p>
    </div>

    <!-- Delivery Access Policy Toggle -->
    <div class="rounded-lg border border-slate-800 bg-[#0e1422] p-5 space-y-3">
      <div class="flex items-center justify-between">
        <div>
          <h2 class="text-sm font-semibold text-white">Delivery Access Mode</h2>
          <p class="text-xs text-slate-400 mt-0.5">
            Controls whether <code class="font-mono-code">/api/v1/{{ slug }}/*</code> is publicly readable or requires an <code class="font-mono-code">X-API-Key</code> header. Drafts are never exposed.
          </p>
        </div>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-1">
        <button
          :disabled="!projectsStore.isOwner || togglingPolicy"
          class="text-left rounded-lg border p-3.5 transition-colors"
          :class="
            isPublic
              ? 'border-emerald-500/60 bg-emerald-500/10'
              : 'border-slate-800 bg-slate-900/50 hover:border-slate-700'
          "
          @click="setDeliveryMode(true)"
        >
          <div class="flex items-center gap-2 text-sm font-medium text-white">
            <Globe class="w-4 h-4 text-emerald-400" />
            Public Delivery (Default)
          </div>
          <p class="text-xs text-slate-400 mt-1">
            Any application can fetch published JSON directly over HTTP with public CDN/browser caching.
          </p>
        </button>

        <button
          :disabled="!projectsStore.isOwner || togglingPolicy"
          class="text-left rounded-lg border p-3.5 transition-colors"
          :class="
            !isPublic
              ? 'border-amber-500/60 bg-amber-500/10'
              : 'border-slate-800 bg-slate-900/50 hover:border-slate-700'
          "
          @click="setDeliveryMode(false)"
        >
          <div class="flex items-center gap-2 text-sm font-medium text-white">
            <Lock class="w-4 h-4 text-amber-400" />
            API Key Required
          </div>
          <p class="text-xs text-slate-400 mt-1">
            Requires a project-scoped read-only API key in <code class="font-mono-code">X-API-Key</code> or <code class="font-mono-code">Authorization: Bearer</code> header.
          </p>
        </button>
      </div>
    </div>

    <!-- Delivery Endpoints -->
    <div class="rounded-lg border border-slate-800 bg-[#0e1422] p-5 space-y-3">
      <h2 class="text-sm font-semibold text-white">Standard HTTP Delivery Endpoints</h2>
      <div class="space-y-2">
        <div
          v-for="ep in endpoints"
          :key="ep.label"
          class="rounded-md border border-slate-800 bg-[#090d16] px-3 py-2 flex items-center justify-between gap-3"
        >
          <div class="min-w-0">
            <div class="text-[11px] text-slate-400">{{ ep.label }}</div>
            <code class="font-mono-code text-xs text-indigo-300 break-all">{{ ep.url }}</code>
          </div>
          <button
            class="shrink-0 p-1.5 rounded border border-slate-800 text-slate-400 hover:text-white"
            @click="copyText(ep.label, ep.url)"
          >
            <Check v-if="copiedSnippet === ep.label" class="w-3.5 h-3.5 text-emerald-400" />
            <Copy v-else class="w-3.5 h-3.5" />
          </button>
        </div>
      </div>

      <div class="pt-2">
        <div class="text-xs text-slate-400 mb-1">Example cURL</div>
        <div class="rounded-md border border-slate-800 bg-[#090d16] px-3 py-2 flex items-center justify-between gap-3">
          <code class="font-mono-code text-xs text-emerald-300 break-all">{{ curlSnippet }}</code>
          <button
            class="shrink-0 p-1.5 rounded border border-slate-800 text-slate-400 hover:text-white"
            @click="copyText('curl', curlSnippet)"
          >
            <Check v-if="copiedSnippet === 'curl'" class="w-3.5 h-3.5 text-emerald-400" />
            <Copy v-else class="w-3.5 h-3.5" />
          </button>
        </div>
      </div>
    </div>

    <!-- Project Delivery API Keys -->
    <div v-if="projectsStore.isOwner" class="rounded-lg border border-slate-800 bg-[#0e1422] p-5 space-y-4">
      <div class="flex items-center gap-2">
        <KeyRound class="w-4 h-4 text-indigo-400" />
        <h2 class="text-sm font-semibold text-white">Project Delivery API Keys (Read-Only)</h2>
      </div>

      <form class="flex gap-2" @submit.prevent="handleCreateKey">
        <input
          v-model="newKeyName"
          required
          placeholder="e.g. Mobile App Production Key"
          class="flex-1 rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs text-white focus:border-indigo-500 focus:outline-none"
        />
        <button
          type="submit"
          :disabled="creating"
          class="inline-flex items-center gap-1.5 rounded-md bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50 px-3.5 py-1.5 text-xs font-medium text-white"
        >
          <Plus class="w-3.5 h-3.5" />
          Generate Key
        </button>
      </form>

      <!-- One-time Secret Reveal -->
      <div v-if="revealedKey" class="rounded-lg border border-amber-500/50 bg-amber-500/10 p-4 space-y-2">
        <div class="flex items-center gap-2 text-xs font-semibold text-amber-300">
          <ShieldAlert class="w-4 h-4" />
          Copy this API key now — it will never be displayed again
        </div>
        <div class="flex items-center justify-between gap-2 rounded bg-[#090d16] border border-slate-800 px-3 py-2">
          <code class="font-mono-code text-xs text-white break-all">{{ revealedKey.secret }}</code>
          <button
            class="shrink-0 inline-flex items-center gap-1 rounded bg-indigo-600 hover:bg-indigo-500 px-2.5 py-1 text-xs text-white"
            @click="copySecret"
          >
            <Check v-if="copiedKey" class="w-3.5 h-3.5" />
            <Copy v-else class="w-3.5 h-3.5" />
            {{ copiedKey ? 'Copied' : 'Copy' }}
          </button>
        </div>
      </div>

      <!-- Existing Keys Table -->
      <div class="border border-slate-800 rounded-md overflow-hidden">
        <table class="w-full text-left text-xs">
          <thead class="bg-slate-900/70 border-b border-slate-800 text-slate-400">
            <tr>
              <th class="px-3 py-2 font-medium">Name</th>
              <th class="px-3 py-2 font-medium">Prefix</th>
              <th class="px-3 py-2 font-medium">Status</th>
              <th class="px-3 py-2 font-medium">Last Used</th>
              <th class="px-3 py-2 font-medium text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-800/70">
            <tr v-if="keys.length === 0">
              <td colspan="5" class="px-3 py-6 text-center text-slate-500">No API keys generated for this project.</td>
            </tr>
            <tr v-for="k in keys" :key="k.id">
              <td class="px-3 py-2.5 text-slate-200 font-medium">{{ k.name }}</td>
              <td class="px-3 py-2.5 font-mono-code text-slate-400">{{ k.keyPrefix }}_••••</td>
              <td class="px-3 py-2.5">
                <span
                  class="px-2 py-0.5 rounded text-[10px]"
                  :class="
                    k.revokedAt
                      ? 'bg-rose-500/15 text-rose-300'
                      : 'bg-emerald-500/15 text-emerald-300'
                  "
                >
                  {{ k.revokedAt ? 'Revoked' : 'Active' }}
                </span>
              </td>
              <td class="px-3 py-2.5 text-slate-400">{{ formatDateTime(k.lastUsedAt) }}</td>
              <td class="px-3 py-2.5 text-right">
                <button
                  v-if="!k.revokedAt"
                  class="inline-flex items-center gap-1 text-rose-400 hover:text-rose-300"
                  @click="handleRevoke(k.id)"
                >
                  <Trash2 class="w-3.5 h-3.5" />
                  Revoke
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>
