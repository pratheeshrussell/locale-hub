<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { Tag, Rocket, RotateCcw, GitCompare, Eye, Download, X, AlertTriangle } from '@lucide/vue'
import { importExportApi, releasesApi } from '@/api/localehub'
import { useProjectsStore } from '@/stores/projects'
import { useToastStore } from '@/stores/toast'
import { ApiError } from '@/api/client'
import type { PublishPreview, Release, ReleaseDetail, ReleaseDiff } from '@/types/api'
import { downloadTextFile, formatBytes, formatDateTime, formatLeafDisplay } from '@/utils/format'

const route = useRoute()
const projectsStore = useProjectsStore()
const toast = useToastStore()

const slug = computed(() => String(route.params.slug))
const releases = ref<Release[]>([])
const loading = ref(false)

// Publish modal
const showPublish = ref(false)
const publishPreview = ref<PublishPreview | null>(null)
const publishDesc = ref('')
const publishChangelog = ref('')
const publishing = ref(false)

// Inspect modal
const inspectedDetail = ref<ReleaseDetail | null>(null)
const inspectedLocale = ref('')
const inspectedJson = ref('')

// Compare modal
const showCompare = ref(false)
const compareFrom = ref(1)
const compareTo = ref(2)
const compareLocale = ref('')
const compareDiff = ref<ReleaseDiff | null>(null)
const comparing = ref(false)

// Restore modal
const restoreTarget = ref<Release | null>(null)
const restoreDesc = ref('')
const restoreSyncDraft = ref(true)
const restoring = ref(false)

async function loadReleases() {
  loading.value = true
  try {
    const res = await releasesApi.list(slug.value, 1, 50)
    releases.value = res.items
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  loadReleases().catch(() => {})
})
watch(slug, () => {
  loadReleases().catch(() => {})
})

async function openPublishModal() {
  showPublish.value = true
  publishPreview.value = null
  publishDesc.value = ''
  publishChangelog.value = ''
  try {
    publishPreview.value = await releasesApi.preview(slug.value)
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to load publish preview')
  }
}

async function handlePublish() {
  publishing.value = true
  try {
    const rel = await releasesApi.publish(slug.value, {
      description: publishDesc.value,
      changelog: publishChangelog.value,
    })
    toast.success(`Published immutable release v${rel.version}`)
    showPublish.value = false
    await Promise.all([loadReleases(), projectsStore.loadProjectContext(slug.value)])
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Publish failed')
  } finally {
    publishing.value = false
  }
}

async function openInspect(version: number) {
  try {
    const detail = await releasesApi.detail(slug.value, version)
    inspectedDetail.value = detail
    inspectedLocale.value = detail.snapshots[0]?.localeCode ?? ''
    if (inspectedLocale.value) {
      await loadInspectedSnapshot(version, inspectedLocale.value)
    }
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to load release')
  }
}

async function loadInspectedSnapshot(version: number, locale: string) {
  inspectedLocale.value = locale
  try {
    const snap = await releasesApi.snapshot(slug.value, version, locale)
    inspectedJson.value = JSON.stringify(JSON.parse(snap.jsonContent), null, 2)
  } catch {
    inspectedJson.value = '// Failed to load snapshot'
  }
}

async function openCompare() {
  if (releases.value.length < 2) return
  compareTo.value = releases.value[0]!.version
  compareFrom.value = releases.value[1]!.version
  compareLocale.value = ''
  showCompare.value = true
  await runCompare()
}

async function runCompare() {
  comparing.value = true
  try {
    compareDiff.value = await releasesApi.compare(
      slug.value,
      compareFrom.value,
      compareTo.value,
      compareLocale.value,
    )
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Comparison failed')
  } finally {
    comparing.value = false
  }
}

function openRestore(rel: Release) {
  restoreTarget.value = rel
  restoreDesc.value = `Rollback to v${rel.version}`
  restoreSyncDraft.value = true
}

async function handleRestore() {
  if (!restoreTarget.value) return
  restoring.value = true
  try {
    const created = await releasesApi.restore(slug.value, restoreTarget.value.version, {
      description: restoreDesc.value,
      syncDraft: restoreSyncDraft.value,
    })
    toast.success(`Created v${created.version} restored from v${restoreTarget.value.version}`)
    restoreTarget.value = null
    await Promise.all([loadReleases(), projectsStore.loadProjectContext(slug.value)])
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Restore failed')
  } finally {
    restoring.value = false
  }
}

async function downloadReleaseLocale(version: number, locale: string) {
  try {
    const content = await importExportApi.exportLocale(slug.value, locale, version)
    downloadTextFile(`${slug.value}-${locale}-v${version}.json`, content)
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Download failed')
  }
}
</script>

<template>
  <div class="max-w-6xl mx-auto space-y-6">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-semibold text-white">Releases</h1>
        <p class="text-sm text-slate-400">
          Immutable, monotonically versioned snapshots of all supported languages
        </p>
      </div>
      <div class="flex items-center gap-2">
        <button
          v-if="releases.length >= 2"
          class="inline-flex items-center gap-1.5 rounded-md border border-slate-700 bg-slate-900 hover:border-indigo-500 px-3 py-2 text-xs font-medium text-slate-200"
          @click="openCompare"
        >
          <GitCompare class="w-3.5 h-3.5" />
          Compare Releases
        </button>
        <button
          v-if="projectsStore.canEdit"
          class="inline-flex items-center gap-1.5 rounded-md bg-emerald-600 hover:bg-emerald-500 px-3.5 py-2 text-xs font-medium text-white"
          @click="openPublishModal"
        >
          <Rocket class="w-3.5 h-3.5" />
          Publish New Release
        </button>
      </div>
    </div>

    <!-- Release History Table -->
    <div class="rounded-lg border border-slate-800 bg-[#0e1422] overflow-hidden">
      <div v-if="!loading && releases.length === 0" class="p-12 text-center space-y-3">
        <Tag class="w-8 h-8 text-slate-600 mx-auto" />
        <p class="text-sm text-slate-400">No releases published yet. Consuming apps receive 404 until v1 is published.</p>
        <button
          v-if="projectsStore.canEdit"
          class="inline-flex items-center gap-1.5 rounded-md bg-emerald-600 hover:bg-emerald-500 px-3.5 py-2 text-xs font-medium text-white"
          @click="openPublishModal"
        >
          <Rocket class="w-3.5 h-3.5" />
          Publish v1
        </button>
      </div>

      <table v-else class="w-full text-left text-xs">
        <thead class="bg-slate-900/70 border-b border-slate-800 text-slate-400">
          <tr>
            <th class="px-4 py-2.5 font-medium">Version</th>
            <th class="px-4 py-2.5 font-medium">Description</th>
            <th class="px-4 py-2.5 font-medium">Changes</th>
            <th class="px-4 py-2.5 font-medium">Languages</th>
            <th class="px-4 py-2.5 font-medium">Publisher</th>
            <th class="px-4 py-2.5 font-medium">Published</th>
            <th class="px-4 py-2.5 font-medium text-right">Actions</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-800/70">
          <tr v-for="(rel, idx) in releases" :key="rel.id" class="hover:bg-slate-800/25">
            <td class="px-4 py-3 whitespace-nowrap">
              <div class="flex items-center gap-1.5">
                <span class="font-mono-code font-semibold text-white">v{{ rel.version }}</span>
                <span
                  v-if="idx === 0"
                  class="text-[10px] px-1.5 py-0.5 rounded bg-emerald-500/15 text-emerald-300 border border-emerald-500/30"
                >
                  latest
                </span>
                <span
                  v-if="rel.restoredFromVersion"
                  class="text-[10px] font-mono-code px-1.5 py-0.5 rounded bg-indigo-500/15 text-indigo-300"
                >
                  from v{{ rel.restoredFromVersion }}
                </span>
              </div>
            </td>
            <td class="px-4 py-3 text-slate-200 max-w-xs truncate">
              {{ rel.description || '—' }}
            </td>
            <td class="px-4 py-3 whitespace-nowrap font-mono-code">
              <span class="text-slate-300">{{ rel.changedKeysCount }} keys</span>
              <span class="text-slate-500 ml-1">
                (+{{ rel.addedKeysCount }} / ~{{ rel.modifiedKeysCount }} / -{{ rel.removedKeysCount }})
              </span>
            </td>
            <td class="px-4 py-3">
              <div class="flex flex-wrap gap-1">
                <span
                  v-for="lc in rel.locales"
                  :key="lc"
                  class="font-mono-code text-[10px] px-1.5 py-0.5 rounded bg-slate-800 text-slate-300"
                >
                  {{ lc }}
                </span>
              </div>
            </td>
            <td class="px-4 py-3 text-slate-300">{{ rel.publishedByName }}</td>
            <td class="px-4 py-3 text-slate-400 whitespace-nowrap">{{ formatDateTime(rel.publishedAt) }}</td>
            <td class="px-4 py-3 text-right whitespace-nowrap">
              <div class="inline-flex items-center gap-1.5">
                <button
                  class="inline-flex items-center gap-1 rounded border border-slate-700 hover:border-indigo-500 px-2 py-1 text-slate-300"
                  @click="openInspect(rel.version)"
                >
                  <Eye class="w-3 h-3" />
                  Inspect
                </button>
                <button
                  v-if="projectsStore.canEdit && idx > 0"
                  class="inline-flex items-center gap-1 rounded border border-amber-500/40 bg-amber-500/10 hover:bg-amber-500/20 px-2 py-1 text-amber-300"
                  @click="openRestore(rel)"
                >
                  <RotateCcw class="w-3 h-3" />
                  Restore
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Publish Preview Modal -->
    <div v-if="showPublish" class="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4">
      <form
        class="w-full max-w-2xl rounded-xl border border-slate-700 bg-[#0e1422] p-5 space-y-4 shadow-2xl max-h-[90vh] overflow-y-auto"
        @submit.prevent="handlePublish"
      >
        <div class="flex items-center justify-between">
          <h2 class="text-base font-semibold text-white">
            Publish Immutable Release
            <span v-if="publishPreview" class="font-mono-code text-emerald-300 ml-1">v{{ publishPreview.nextVersion }}</span>
          </h2>
          <button type="button" class="text-slate-400 hover:text-white" @click="showPublish = false">
            <X class="w-4 h-4" />
          </button>
        </div>

        <div v-if="!publishPreview" class="py-8 text-center text-xs text-slate-400">
          Computing diff against latest release...
        </div>

        <template v-else>
          <div class="rounded-lg border border-slate-800 bg-[#090d16] p-3.5 space-y-3 text-xs">
            <div class="flex flex-wrap items-center gap-3">
              <span class="px-2 py-0.5 rounded bg-emerald-500/15 text-emerald-300 font-medium">
                +{{ publishPreview.diff.totalAdded }} Added
              </span>
              <span class="px-2 py-0.5 rounded bg-amber-500/15 text-amber-300 font-medium">
                ~{{ publishPreview.diff.totalModified }} Modified
              </span>
              <span class="px-2 py-0.5 rounded bg-rose-500/15 text-rose-300 font-medium">
                -{{ publishPreview.diff.totalRemoved }} Removed
              </span>
              <span class="text-slate-400">({{ publishPreview.diff.changedKeysCount }} unique keys changed)</span>
            </div>

            <div class="space-y-1">
              <div
                v-for="lc in publishPreview.localeCompleteness"
                :key="lc.code"
                class="flex items-center justify-between text-[11px]"
              >
                <span class="font-mono-code text-slate-300">{{ lc.code }} ({{ lc.displayName }})</span>
                <span :class="lc.missingKeys > 0 ? 'text-amber-300' : 'text-emerald-300'">
                  {{ lc.translatedKeys }}/{{ lc.totalKeys }} translated
                  <span v-if="lc.missingKeys > 0">({{ lc.missingKeys }} missing)</span>
                </span>
              </div>
            </div>
          </div>

          <div>
            <label class="block text-xs text-slate-300 mb-1">Release Description</label>
            <input
              v-model="publishDesc"
              required
              placeholder="Q4 checkout localization update"
              class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white"
            />
          </div>

          <div>
            <label class="block text-xs text-slate-300 mb-1">Changelog (Optional)</label>
            <textarea
              v-model="publishChangelog"
              rows="3"
              placeholder="Summary of added/updated keys..."
              class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs text-white"
            />
          </div>

          <div class="flex justify-end gap-2 pt-2">
            <button
              type="button"
              class="rounded-md border border-slate-700 px-3 py-1.5 text-xs text-slate-300"
              @click="showPublish = false"
            >
              Cancel
            </button>
            <button
              type="submit"
              :disabled="publishing"
              class="inline-flex items-center gap-1.5 rounded-md bg-emerald-600 hover:bg-emerald-500 disabled:opacity-50 px-4 py-1.5 text-xs font-medium text-white"
            >
              <Rocket class="w-3.5 h-3.5" />
              {{ publishing ? 'Publishing...' : `Publish v${publishPreview.nextVersion}` }}
            </button>
          </div>
        </template>
      </form>
    </div>

    <!-- Inspect Release Snapshot Modal -->
    <div v-if="inspectedDetail" class="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4">
      <div class="w-full max-w-3xl rounded-xl border border-slate-700 bg-[#0e1422] p-5 space-y-4 shadow-2xl max-h-[90vh] flex flex-col">
        <div class="flex items-center justify-between">
          <div>
            <h2 class="text-base font-semibold text-white font-mono-code">Release v{{ inspectedDetail.version }}</h2>
            <p class="text-xs text-slate-400">
              {{ inspectedDetail.description || 'No description' }} · Published {{ formatDateTime(inspectedDetail.publishedAt) }}
            </p>
          </div>
          <button class="text-slate-400 hover:text-white" @click="inspectedDetail = null">
            <X class="w-4 h-4" />
          </button>
        </div>

        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex flex-wrap gap-1.5">
            <button
              v-for="sn in inspectedDetail.snapshots"
              :key="sn.localeCode"
              class="font-mono-code text-xs px-2.5 py-1 rounded border"
              :class="
                inspectedLocale === sn.localeCode
                  ? 'border-indigo-500 bg-indigo-500/15 text-indigo-300'
                  : 'border-slate-700 bg-slate-900 text-slate-400 hover:text-white'
              "
              @click="loadInspectedSnapshot(inspectedDetail.version, sn.localeCode)"
            >
              {{ sn.localeCode }} ({{ sn.keyCount }} keys · {{ formatBytes(sn.contentSize) }})
            </button>
          </div>
          <button
            v-if="inspectedLocale"
            class="inline-flex items-center gap-1 rounded border border-slate-700 px-2.5 py-1 text-xs text-slate-300 hover:bg-slate-800"
            @click="downloadReleaseLocale(inspectedDetail.version, inspectedLocale)"
          >
            <Download class="w-3.5 h-3.5" />
            Download {{ inspectedLocale }}.json
          </button>
        </div>

        <pre class="flex-1 overflow-auto rounded-lg border border-slate-800 bg-[#090d16] p-4 font-mono-code text-xs text-slate-200">{{ inspectedJson }}</pre>
      </div>
    </div>

    <!-- Compare Releases Modal -->
    <div v-if="showCompare" class="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4">
      <div class="w-full max-w-4xl rounded-xl border border-slate-700 bg-[#0e1422] p-5 space-y-4 shadow-2xl max-h-[90vh] flex flex-col">
        <div class="flex items-center justify-between">
          <h2 class="text-base font-semibold text-white">Compare Releases</h2>
          <button class="text-slate-400 hover:text-white" @click="showCompare = false">
            <X class="w-4 h-4" />
          </button>
        </div>

        <div class="flex flex-wrap items-center gap-3 text-xs">
          <label class="text-slate-400">From:</label>
          <select v-model.number="compareFrom" class="font-mono-code rounded border border-slate-700 bg-slate-900 px-2.5 py-1 text-white" @change="runCompare">
            <option v-for="r in releases" :key="r.id" :value="r.version">v{{ r.version }}</option>
          </select>
          <label class="text-slate-400">To:</label>
          <select v-model.number="compareTo" class="font-mono-code rounded border border-slate-700 bg-slate-900 px-2.5 py-1 text-white" @change="runCompare">
            <option v-for="r in releases" :key="r.id" :value="r.version">v{{ r.version }}</option>
          </select>
          <label class="text-slate-400">Language:</label>
          <select v-model="compareLocale" class="font-mono-code rounded border border-slate-700 bg-slate-900 px-2.5 py-1 text-white" @change="runCompare">
            <option value="">All languages</option>
            <option v-for="l in projectsStore.activeLocales" :key="l.code" :value="l.code">{{ l.code }}</option>
          </select>
        </div>

        <div v-if="comparing" class="py-8 text-center text-xs text-slate-400">Computing diff...</div>
        <div v-else-if="compareDiff" class="flex-1 overflow-y-auto space-y-4">
          <div class="flex items-center gap-3 text-xs">
            <span class="px-2 py-0.5 rounded bg-emerald-500/15 text-emerald-300">+{{ compareDiff.totalAdded }} Added</span>
            <span class="px-2 py-0.5 rounded bg-amber-500/15 text-amber-300">~{{ compareDiff.totalModified }} Modified</span>
            <span class="px-2 py-0.5 rounded bg-rose-500/15 text-rose-300">-{{ compareDiff.totalRemoved }} Removed</span>
          </div>

          <div v-for="ld in compareDiff.locales" :key="ld.locale" class="rounded-lg border border-slate-800 bg-[#090d16] p-3 space-y-1.5">
            <div class="font-mono-code text-xs font-semibold text-indigo-300 mb-1">
              {{ ld.locale }} ({{ ld.added.length }} added, {{ ld.modified.length }} modified, {{ ld.removed.length }} removed)
            </div>
            <div v-for="e in ld.added" :key="'ca-' + e.key" class="font-mono-code text-[11px] px-2 py-1 rounded bg-emerald-500/10 text-emerald-200">
              + {{ e.key }} = {{ formatLeafDisplay(e.after) }}
            </div>
            <div v-for="e in ld.modified" :key="'cm-' + e.key" class="font-mono-code text-[11px] px-2 py-1 rounded bg-amber-500/10 text-amber-200">
              ~ {{ e.key }}: {{ formatLeafDisplay(e.before) }} → {{ formatLeafDisplay(e.after) }}
            </div>
            <div v-for="e in ld.removed" :key="'cr-' + e.key" class="font-mono-code text-[11px] px-2 py-1 rounded bg-rose-500/10 text-rose-200">
              - {{ e.key }} ({{ formatLeafDisplay(e.before) }})
            </div>
            <div
              v-if="ld.added.length === 0 && ld.modified.length === 0 && ld.removed.length === 0"
              class="text-xs text-slate-500"
            >
              No changes for {{ ld.locale }}.
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Restore Release Modal -->
    <div v-if="restoreTarget" class="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4">
      <form
        class="w-full max-w-md rounded-xl border border-amber-500/40 bg-[#0e1422] p-5 space-y-4 shadow-2xl"
        @submit.prevent="handleRestore"
      >
        <div class="flex items-center gap-2 text-amber-300">
          <AlertTriangle class="w-5 h-5" />
          <h2 class="text-sm font-semibold">Restore Release v{{ restoreTarget.version }}</h2>
        </div>
        <p class="text-xs text-slate-300 leading-relaxed">
          Restoring creates a <strong>brand-new monotonically increasing release</strong>
          (<code class="font-mono-code text-emerald-300">v{{ (projectsStore.activeProject?.latestReleaseVersion ?? 0) + 1 }}</code>)
          using the exact immutable snapshots of <code class="font-mono-code">v{{ restoreTarget.version }}</code>.
          Historical releases are never modified.
        </p>

        <div>
          <label class="block text-xs text-slate-300 mb-1">New Release Description</label>
          <input
            v-model="restoreDesc"
            required
            class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white"
          />
        </div>

        <label class="flex items-start gap-2 text-xs text-slate-300">
          <input v-model="restoreSyncDraft" type="checkbox" class="mt-0.5 rounded border-slate-600 bg-slate-900" />
          <span>Also synchronize current draft translations to match v{{ restoreTarget.version }} (recommended)</span>
        </label>

        <div class="flex justify-end gap-2 pt-2">
          <button
            type="button"
            class="rounded-md border border-slate-700 px-3 py-1.5 text-xs text-slate-300"
            @click="restoreTarget = null"
          >
            Cancel
          </button>
          <button
            type="submit"
            :disabled="restoring"
            class="inline-flex items-center gap-1.5 rounded-md bg-amber-600 hover:bg-amber-500 disabled:opacity-50 px-4 py-1.5 text-xs font-medium text-white"
          >
            <RotateCcw class="w-3.5 h-3.5" />
            {{ restoring ? 'Restoring...' : 'Create Restored Release' }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
