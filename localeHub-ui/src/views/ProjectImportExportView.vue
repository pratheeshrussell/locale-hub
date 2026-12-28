<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { Upload, Download, Eye, CheckCircle2, FileJson } from '@lucide/vue'
import { importExportApi, releasesApi } from '@/api/localehub'
import { useProjectsStore } from '@/stores/projects'
import { useToastStore } from '@/stores/toast'
import { ApiError } from '@/api/client'
import type { ImportMode, ImportPreview, Release } from '@/types/api'
import { downloadTextFile, formatLeafDisplay } from '@/utils/format'

const route = useRoute()
const projectsStore = useProjectsStore()
const toast = useToastStore()

const slug = computed(() => String(route.params.slug))

// Import state
const importLocale = ref('')
const importMode = ref<ImportMode>('merge')
const importJson = ref('')
const importFilename = ref('')
const preview = ref<ImportPreview | null>(null)
const previewing = ref(false)
const applying = ref(false)
const importError = ref('')

// Export state
const exportLocale = ref('')
const exportReleaseVersion = ref<number>(0) // 0 = draft
const exportFormat = ref<'nested' | 'flat'>('nested')
const releases = ref<Release[]>([])
const exporting = ref(false)

async function init() {
  if (projectsStore.activeLocales.length === 0) {
    await projectsStore.loadProjectContext(slug.value)
  }
  const first = projectsStore.activeLocales[0]?.code ?? ''
  if (!importLocale.value) importLocale.value = first
  if (!exportLocale.value) exportLocale.value = first
  const rRes = await releasesApi.list(slug.value, 1, 50)
  releases.value = rRes.items
}

onMounted(() => {
  init().catch(() => {})
})
watch(slug, () => {
  preview.value = null
  importLocale.value = ''
  exportLocale.value = ''
  init().catch(() => {})
})

function handleFileSelect(ev: Event) {
  const input = ev.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  importFilename.value = file.name
  preview.value = null
  importError.value = ''
  const reader = new FileReader()
  reader.onload = () => {
    importJson.value = String(reader.result ?? '')
  }
  reader.readAsText(file)
}

async function runPreview() {
  importError.value = ''
  preview.value = null
  previewing.value = true
  try {
    preview.value = await importExportApi.preview(slug.value, {
      locale: importLocale.value,
      mode: importMode.value,
      content: importJson.value,
    })
  } catch (err) {
    importError.value = err instanceof ApiError ? err.message : 'Preview failed'
  } finally {
    previewing.value = false
  }
}

async function applyImport() {
  importError.value = ''
  applying.value = true
  try {
    const res = await importExportApi.apply(slug.value, {
      locale: importLocale.value,
      mode: importMode.value,
      content: importJson.value,
    })
    toast.success(
      `Imported ${res.locale}: +${res.addedCount} added, ~${res.modifiedCount} modified, -${res.removedCount} removed`,
    )
    preview.value = null
    await projectsStore.loadProjectContext(slug.value)
  } catch (err) {
    importError.value = err instanceof ApiError ? err.message : 'Import failed'
  } finally {
    applying.value = false
  }
}

async function handleExport() {
  exporting.value = true
  try {
    const content = await importExportApi.exportLocale(
      slug.value,
      exportLocale.value,
      exportReleaseVersion.value > 0 ? exportReleaseVersion.value : undefined,
      exportFormat.value,
    )
    const suffix = exportReleaseVersion.value > 0 ? `v${exportReleaseVersion.value}` : 'draft'
    const fmtSuffix = exportFormat.value === 'flat' ? '-flat' : ''
    downloadTextFile(`${slug.value}-${exportLocale.value}-${suffix}${fmtSuffix}.json`, content)
    toast.success(`Exported ${exportFormat.value} JSON file`)
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Export failed')
  } finally {
    exporting.value = false
  }
}
</script>

<template>
  <div class="max-w-6xl mx-auto space-y-6">
    <div>
      <h1 class="text-xl font-semibold text-white">Import / Export JSON</h1>
      <p class="text-sm text-slate-400">
        Validate, preview, and transactionally import nested language JSON files, or export drafts and published releases
      </p>
    </div>

    <div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
      <!-- Import Panel -->
      <div class="lg:col-span-2 rounded-lg border border-slate-800 bg-[#0e1422] p-5 space-y-4">
        <div class="flex items-center gap-2">
          <Upload class="w-4 h-4 text-indigo-400" />
          <h2 class="text-sm font-semibold text-white">Import Language JSON</h2>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label class="block text-xs text-slate-400 mb-1">Target Language</label>
            <select
              v-model="importLocale"
              class="w-full font-mono-code rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs text-white"
              @change="preview = null"
            >
              <option v-for="l in projectsStore.activeLocales" :key="l.code" :value="l.code">
                {{ l.displayName }} ({{ l.code }})
              </option>
            </select>
          </div>
          <div>
            <label class="block text-xs text-slate-400 mb-1">Missing Keys Handling</label>
            <select
              v-model="importMode"
              class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs text-white"
              @change="preview = null"
            >
              <option value="merge">Retain missing keys (Merge)</option>
              <option value="replace">Remove missing keys (Replace)</option>
            </select>
          </div>
        </div>

        <!-- File Picker -->
        <label class="flex flex-col items-center justify-center rounded-lg border border-dashed border-slate-700 hover:border-indigo-500/70 bg-slate-900/40 p-5 cursor-pointer transition-colors">
          <FileJson class="w-6 h-6 text-indigo-400 mb-1.5" />
          <span class="text-xs text-slate-300 font-medium">
            {{ importFilename || 'Choose a .json file to upload' }}
          </span>
          <span class="text-[11px] text-slate-500 mt-0.5">or paste JSON directly below (max 5 MB, depth 16)</span>
          <input type="file" accept=".json,application/json" class="hidden" @change="handleFileSelect" />
        </label>

        <textarea
          v-model="importJson"
          rows="8"
          spellcheck="false"
          placeholder='{"common": {"save": "Save", "cancel": "Cancel"}}'
          class="w-full font-mono-code text-xs rounded-md border border-slate-800 bg-[#090d16] p-3 text-slate-100 focus:border-indigo-500 focus:outline-none"
          @input="preview = null"
        />

        <div v-if="importError" class="rounded-md border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
          {{ importError }}
        </div>

        <div class="flex items-center justify-end gap-2">
          <button
            :disabled="!importJson.trim() || previewing"
            class="inline-flex items-center gap-1.5 rounded-md border border-slate-700 bg-slate-900 hover:border-indigo-500 disabled:opacity-40 px-3.5 py-1.5 text-xs font-medium text-slate-200"
            @click="runPreview"
          >
            <Eye class="w-3.5 h-3.5" />
            {{ previewing ? 'Validating...' : 'Preview Changes' }}
          </button>
          <button
            v-if="projectsStore.canEdit"
            :disabled="!preview || applying"
            class="inline-flex items-center gap-1.5 rounded-md bg-indigo-600 hover:bg-indigo-500 disabled:opacity-40 px-4 py-1.5 text-xs font-medium text-white"
            @click="applyImport"
          >
            <CheckCircle2 class="w-3.5 h-3.5" />
            {{ applying ? 'Applying...' : 'Apply Import Transactionally' }}
          </button>
        </div>

        <!-- Import Diff Preview -->
        <div v-if="preview" class="rounded-lg border border-slate-700 bg-[#090d16] p-4 space-y-3">
          <div class="flex flex-wrap items-center gap-3 text-xs">
            <span class="px-2 py-0.5 rounded bg-emerald-500/15 text-emerald-300 font-medium">
              +{{ preview.added.length }} Added
            </span>
            <span class="px-2 py-0.5 rounded bg-amber-500/15 text-amber-300 font-medium">
              ~{{ preview.modified.length }} Modified
            </span>
            <span class="px-2 py-0.5 rounded bg-rose-500/15 text-rose-300 font-medium">
              -{{ preview.removed.length }} Removed
            </span>
            <span class="text-slate-500">{{ preview.unchangedCount }} unchanged</span>
            <span v-if="preview.mode === 'merge' && preview.missingInUploadCount > 0" class="text-slate-400">
              ({{ preview.missingInUploadCount }} existing keys retained)
            </span>
          </div>

          <div class="max-h-64 overflow-y-auto space-y-1 font-mono-code text-[11px]">
            <div v-for="item in preview.added" :key="'a-' + item.key" class="px-2 py-1 rounded bg-emerald-500/10 text-emerald-200">
              + {{ item.key }} = {{ formatLeafDisplay(item.newValue) }}
            </div>
            <div v-for="item in preview.modified" :key="'m-' + item.key" class="px-2 py-1 rounded bg-amber-500/10 text-amber-200">
              ~ {{ item.key }}: {{ formatLeafDisplay(item.oldValue) }} → {{ formatLeafDisplay(item.newValue) }}
            </div>
            <div v-for="item in preview.removed" :key="'r-' + item.key" class="px-2 py-1 rounded bg-rose-500/10 text-rose-200">
              - {{ item.key }} ({{ formatLeafDisplay(item.oldValue) }})
            </div>
            <div
              v-if="preview.added.length === 0 && preview.modified.length === 0 && preview.removed.length === 0"
              class="text-slate-500 py-2 text-center font-sans"
            >
              No changes detected compared to current drafts.
            </div>
          </div>
        </div>
      </div>

      <!-- Export Panel -->
      <div class="rounded-lg border border-slate-800 bg-[#0e1422] p-5 space-y-4 h-fit">
        <div class="flex items-center gap-2">
          <Download class="w-4 h-4 text-emerald-400" />
          <h2 class="text-sm font-semibold text-white">Export Nested JSON</h2>
        </div>

        <div>
          <label class="block text-xs text-slate-400 mb-1">Language</label>
          <select
            v-model="exportLocale"
            class="w-full font-mono-code rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs text-white"
          >
            <option v-for="l in projectsStore.activeLocales" :key="l.code" :value="l.code">
              {{ l.displayName }} ({{ l.code }})
            </option>
          </select>
        </div>

        <div>
          <label class="block text-xs text-slate-400 mb-1">Source</label>
          <select
            v-model.number="exportReleaseVersion"
            class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs text-white"
          >
            <option :value="0">Current Draft Translations</option>
            <option v-for="r in releases" :key="r.id" :value="r.version">
              Published Release v{{ r.version }} {{ r.description ? `— ${r.description}` : '' }}
            </option>
          </select>
        </div>

        <div>
          <label class="block text-xs text-slate-400 mb-1">JSON Format</label>
          <select
            v-model="exportFormat"
            class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs text-white"
          >
            <option value="nested">Nested JSON ({"common": {"save": "Save"}})</option>
            <option value="flat">Flattened JSON ({"common.save": "Save"})</option>
          </select>
        </div>

        <button
          :disabled="!exportLocale || exporting"
          class="w-full inline-flex items-center justify-center gap-1.5 rounded-md bg-emerald-600 hover:bg-emerald-500 disabled:opacity-40 px-4 py-2 text-xs font-medium text-white"
          @click="handleExport"
        >
          <Download class="w-3.5 h-3.5" />
          {{ exporting ? 'Preparing...' : 'Download JSON File' }}
        </button>
      </div>
    </div>
  </div>
</template>
