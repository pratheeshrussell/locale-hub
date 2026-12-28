<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  Search,
  Plus,
  Trash2,
  Pencil,
  Check,
  AlertTriangle,
  Code2,
  Table2,
  FolderTree,
  RefreshCw,
  Loader2,
  Tag,
  X,
} from '@lucide/vue'
import { importExportApi, translationsApi } from '@/api/localehub'
import { useProjectsStore } from '@/stores/projects'
import { useToastStore } from '@/stores/toast'
import { ApiError } from '@/api/client'
import type {
  JsonLeafValue,
  NamespaceSummary,
  TranslationKeyRow,
  TranslationValue,
} from '@/types/api'
import {
  detectLeafKind,
  formatLeafDisplay,
  formatLeafForInput,
  parseLeafInput,
  type LeafValueKind,
} from '@/utils/format'

const route = useRoute()
const projectsStore = useProjectsStore()
const toast = useToastStore()

const slug = computed(() => String(route.params.slug))
const mode = ref<'table' | 'raw'>('table')

// Filters & Pagination
const search = ref('')
const activeNamespace = ref('')
const missingOnly = ref(false)
const page = ref(1)
const limit = ref(50)
const selectedLocales = ref<string[]>([])

// Data
const keys = ref<TranslationKeyRow[]>([])
const totalKeys = ref(0)
const totalPages = ref(1)
const namespaces = ref<NamespaceSummary[]>([])
const loading = ref(false)

// Inline editing state
interface EditingCell {
  keyId: string
  locale: string
  rawInput: string
  kind: LeafValueKind
  expectedVersion: number
}
const editingCell = ref<EditingCell | null>(null)
const cellStatus = ref<Record<string, 'saving' | 'saved' | 'error'>>({})

// Conflict modal state (409 optimistic lock)
interface ConflictState {
  keyId: string
  keyPath: string
  locale: string
  yourValue: JsonLeafValue
  serverCurrent: TranslationValue | null
}
const conflictState = ref<ConflictState | null>(null)

// New Key Modal
const showNewKey = ref(false)
const newKeyPath = ref('')
const newKeyDesc = ref('')
const newKeyValues = ref<Record<string, string>>({})

// Rename / Edit Key Modal
const editingKeyMeta = ref<{ id: string; key: string; description: string; version: number } | null>(null)

// Bulk selection
const selectedKeyIds = ref<Set<string>>(new Set())

// Raw JSON Editor state
const rawLocale = ref('')
const rawContent = ref('{\n}\n')
const rawLoading = ref(false)
const rawSaving = ref(false)
const rawError = ref('')

let searchTimer: ReturnType<typeof setTimeout> | null = null

const visibleLocales = computed(() => {
  const all = projectsStore.activeLocales
  if (selectedLocales.value.length === 0) return all.slice(0, 3)
  return all.filter((l) => selectedLocales.value.includes(l.code))
})

function cellKey(keyId: string, locale: string) {
  return `${keyId}::${locale}`
}

async function initLocales() {
  if (projectsStore.activeLocales.length === 0) {
    await projectsStore.loadProjectContext(slug.value)
  }
  const codes = projectsStore.activeLocales.map((l) => l.code)
  selectedLocales.value = codes.slice(0, Math.min(3, codes.length))
  if (!rawLocale.value && codes.length > 0) {
    rawLocale.value = codes[0]!
  }
}

async function fetchTableData() {
  loading.value = true
  try {
    const [kRes, nsRes] = await Promise.all([
      translationsApi.listKeys(slug.value, {
        search: search.value,
        namespace: activeNamespace.value,
        missingOnly: missingOnly.value,
        page: page.value,
        limit: limit.value,
      }),
      translationsApi.namespaces(slug.value),
    ])
    keys.value = kRes.items
    totalKeys.value = kRes.total
    totalPages.value = kRes.totalPages
    namespaces.value = nsRes.items
    selectedKeyIds.value = new Set()
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to load translations')
  } finally {
    loading.value = false
  }
}

async function loadRawJson() {
  if (!rawLocale.value) return
  rawLoading.value = true
  rawError.value = ''
  try {
    rawContent.value = await importExportApi.exportLocale(slug.value, rawLocale.value)
  } catch (err) {
    rawError.value = err instanceof ApiError ? err.message : 'Failed to load JSON'
  } finally {
    rawLoading.value = false
  }
}

onMounted(async () => {
  await initLocales()
  await fetchTableData()
})

watch(slug, async () => {
  activeNamespace.value = ''
  search.value = ''
  page.value = 1
  rawLocale.value = ''
  await initLocales()
  await fetchTableData()
  if (mode.value === 'raw') await loadRawJson()
})

watch(search, () => {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    page.value = 1
    fetchTableData()
  }, 250)
})

watch([activeNamespace, missingOnly, page], () => {
  fetchTableData()
})

watch(mode, (m) => {
  if (m === 'raw') loadRawJson()
})

watch(rawLocale, () => {
  if (mode.value === 'raw') loadRawJson()
})

function toggleLocaleColumn(code: string) {
  if (selectedLocales.value.includes(code)) {
    if (selectedLocales.value.length > 1) {
      selectedLocales.value = selectedLocales.value.filter((c) => c !== code)
    }
  } else {
    selectedLocales.value = [...selectedLocales.value, code]
  }
}

function startEditCell(row: TranslationKeyRow, locale: string) {
  if (!projectsStore.canEdit) return
  const existing = row.translations[locale]
  editingCell.value = {
    keyId: row.id,
    locale,
    rawInput: existing ? formatLeafForInput(existing.value) : '',
    kind: existing ? detectLeafKind(existing.value) : 'string',
    expectedVersion: existing ? existing.version : 0,
  }
}

function cancelEditCell() {
  editingCell.value = null
}

async function saveEditCell(row: TranslationKeyRow) {
  const cell = editingCell.value
  if (!cell || cell.keyId !== row.id) return

  const parsed = parseLeafInput(cell.rawInput, cell.kind)
  if (!parsed.ok) {
    toast.error(parsed.error)
    return
  }

  const ck = cellKey(cell.keyId, cell.locale)
  cellStatus.value[ck] = 'saving'
  editingCell.value = null

  try {
    const saved = await translationsApi.upsertValue(slug.value, cell.keyId, cell.locale, {
      value: parsed.value,
      expectedVersion: cell.expectedVersion,
    })
    row.translations[cell.locale] = saved
    cellStatus.value[ck] = 'saved'
    setTimeout(() => {
      if (cellStatus.value[ck] === 'saved') delete cellStatus.value[ck]
    }, 1800)
    projectsStore.refreshLocales(slug.value).catch(() => {})
  } catch (err) {
    cellStatus.value[ck] = 'error'
    if (err instanceof ApiError && err.status === 409 && err.code === 'version_conflict') {
      conflictState.value = {
        keyId: row.id,
        keyPath: row.key,
        locale: cell.locale,
        yourValue: parsed.value,
        serverCurrent: (err.current as TranslationValue | null) ?? null,
      }
      return
    }
    toast.error(err instanceof ApiError ? err.message : 'Save failed')
  }
}

async function clearCellValue(row: TranslationKeyRow, locale: string) {
  const existing = row.translations[locale]
  if (!existing) return
  try {
    await translationsApi.deleteValue(slug.value, row.id, locale, existing.version)
    delete row.translations[locale]
    toast.info(`Cleared ${locale} value for ${row.key}`)
    projectsStore.refreshLocales(slug.value).catch(() => {})
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to clear value')
  }
}

async function resolveConflictUseServer() {
  if (!conflictState.value) return
  const c = conflictState.value
  const row = keys.value.find((k) => k.id === c.keyId)
  if (row) {
    if (c.serverCurrent) {
      row.translations[c.locale] = c.serverCurrent
    } else {
      delete row.translations[c.locale]
    }
  }
  delete cellStatus.value[cellKey(c.keyId, c.locale)]
  conflictState.value = null
  toast.info('Synced latest value from server')
}

async function resolveConflictOverwrite() {
  if (!conflictState.value) return
  const c = conflictState.value
  const row = keys.value.find((k) => k.id === c.keyId)
  try {
    const saved = await translationsApi.upsertValue(slug.value, c.keyId, c.locale, {
      value: c.yourValue,
      expectedVersion: c.serverCurrent ? c.serverCurrent.version : 0,
    })
    if (row) row.translations[c.locale] = saved
    delete cellStatus.value[cellKey(c.keyId, c.locale)]
    conflictState.value = null
    toast.success('Saved your value over newer revision')
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to save override')
  }
}

async function handleCreateKey() {
  const vals: Record<string, JsonLeafValue> = {}
  for (const [lc, text] of Object.entries(newKeyValues.value)) {
    if (text !== '') vals[lc] = text
  }
  try {
    await translationsApi.createKey(slug.value, {
      key: newKeyPath.value,
      description: newKeyDesc.value,
      values: vals,
    })
    toast.success(`Created key "${newKeyPath.value}"`)
    showNewKey.value = false
    newKeyPath.value = ''
    newKeyDesc.value = ''
    newKeyValues.value = {}
    await fetchTableData()
    await projectsStore.loadProjectContext(slug.value)
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to create key')
  }
}

async function handleSaveKeyMeta() {
  if (!editingKeyMeta.value) return
  try {
    await translationsApi.updateKey(slug.value, editingKeyMeta.value.id, {
      key: editingKeyMeta.value.key,
      description: editingKeyMeta.value.description,
      expectedVersion: editingKeyMeta.value.version,
    })
    toast.success('Translation key updated')
    editingKeyMeta.value = null
    await fetchTableData()
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to update key')
  }
}

async function handleDeleteKey(row: TranslationKeyRow) {
  if (!confirm(`Delete translation key "${row.key}" across all languages?`)) return
  try {
    await translationsApi.deleteKey(slug.value, row.id)
    toast.success(`Deleted "${row.key}"`)
    await fetchTableData()
    await projectsStore.loadProjectContext(slug.value)
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Delete failed')
  }
}

function toggleSelectKey(id: string) {
  const next = new Set(selectedKeyIds.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  selectedKeyIds.value = next
}

async function handleBulkDeleteSelected() {
  const ids = Array.from(selectedKeyIds.value)
  if (ids.length === 0) return
  if (!confirm(`Delete ${ids.length} selected translation keys across all languages?`)) return
  try {
    await Promise.all(ids.map((id) => translationsApi.deleteKey(slug.value, id)))
    toast.success(`Deleted ${ids.length} keys`)
    await fetchTableData()
    await projectsStore.loadProjectContext(slug.value)
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Bulk delete failed')
  }
}

function formatRawJson() {
  rawError.value = ''
  try {
    const parsed = JSON.parse(rawContent.value)
    rawContent.value = JSON.stringify(parsed, null, 2) + '\n'
  } catch (err) {
    rawError.value = err instanceof Error ? err.message : 'Invalid JSON syntax'
  }
}

async function saveRawJson() {
  rawError.value = ''
  rawSaving.value = true
  try {
    const res = await importExportApi.saveRaw(slug.value, rawLocale.value, rawContent.value, 'replace')
    toast.success(
      `Saved ${rawLocale.value}: +${res.addedCount} added, ~${res.modifiedCount} modified, -${res.removedCount} removed`,
    )
    await fetchTableData()
    await projectsStore.loadProjectContext(slug.value)
  } catch (err) {
    rawError.value = err instanceof ApiError ? err.message : 'Failed to save JSON'
  } finally {
    rawSaving.value = false
  }
}
</script>

<template>
  <div class="h-full flex flex-col gap-4 max-w-[1600px] mx-auto">
    <!-- Top Header & Mode Switch -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-semibold text-white">Translations</h1>
        <p class="text-xs text-slate-400">
          Draft workspace · Changes do not affect consuming apps until published as a release
        </p>
      </div>

      <div class="flex items-center gap-2">
        <!-- Mode toggle -->
        <div class="inline-flex rounded-md border border-slate-700 bg-slate-900 p-0.5 text-xs">
          <button
            class="inline-flex items-center gap-1.5 rounded px-2.5 py-1 transition-colors"
            :class="mode === 'table' ? 'bg-indigo-600 text-white font-medium' : 'text-slate-400 hover:text-slate-200'"
            @click="mode = 'table'"
          >
            <Table2 class="w-3.5 h-3.5" />
            Structured Editor
          </button>
          <button
            class="inline-flex items-center gap-1.5 rounded px-2.5 py-1 transition-colors"
            :class="mode === 'raw' ? 'bg-indigo-600 text-white font-medium' : 'text-slate-400 hover:text-slate-200'"
            @click="mode = 'raw'"
          >
            <Code2 class="w-3.5 h-3.5" />
            Raw JSON
          </button>
        </div>

        <button
          v-if="projectsStore.canEdit && mode === 'table'"
          class="inline-flex items-center gap-1.5 rounded-md bg-indigo-600 hover:bg-indigo-500 px-3 py-1.5 text-xs font-medium text-white"
          @click="showNewKey = true"
        >
          <Plus class="w-3.5 h-3.5" />
          New Key
        </button>

        <RouterLink
          :to="`/projects/${slug}/releases`"
          class="inline-flex items-center gap-1.5 rounded-md border border-emerald-500/40 bg-emerald-500/10 hover:bg-emerald-500/20 px-3 py-1.5 text-xs font-medium text-emerald-300"
        >
          <Tag class="w-3.5 h-3.5" />
          Publish Release
        </RouterLink>
      </div>
    </div>

    <!-- STRUCTURED EDITOR MODE -->
    <div v-if="mode === 'table'" class="flex-1 min-h-0 flex gap-4">
      <!-- Namespace Tree Sidebar -->
      <aside class="w-56 shrink-0 rounded-lg border border-slate-800 bg-[#0e1422] flex flex-col overflow-hidden">
        <div class="px-3 py-2.5 border-b border-slate-800 flex items-center gap-2 text-xs font-semibold text-slate-300">
          <FolderTree class="w-3.5 h-3.5 text-indigo-400" />
          Namespaces
        </div>
        <div class="flex-1 overflow-y-auto p-1.5 space-y-0.5 text-xs">
          <button
            class="w-full flex items-center justify-between rounded px-2.5 py-1.5 text-left transition-colors"
            :class="activeNamespace === '' ? 'bg-indigo-500/15 text-indigo-300 font-medium' : 'text-slate-400 hover:bg-slate-800/60 hover:text-slate-200'"
            @click="activeNamespace = ''; page = 1"
          >
            <span>All Keys</span>
            <span class="font-mono-code text-[11px] text-slate-500">{{ projectsStore.activeProject?.keyCount ?? totalKeys }}</span>
          </button>

          <button
            v-for="ns in namespaces"
            :key="ns.namespace || '__root__'"
            class="w-full flex items-center justify-between rounded px-2.5 py-1.5 text-left transition-colors"
            :class="
              activeNamespace === (ns.namespace || '__root__')
                ? 'bg-indigo-500/15 text-indigo-300 font-medium'
                : 'text-slate-400 hover:bg-slate-800/60 hover:text-slate-200'
            "
            @click="activeNamespace = ns.namespace || '__root__'; page = 1"
          >
            <span class="font-mono-code truncate">{{ ns.namespace || '(root)' }}</span>
            <span class="flex items-center gap-1.5 shrink-0">
              <span
                v-if="ns.missingKeys > 0"
                class="w-1.5 h-1.5 rounded-full bg-amber-400"
                :title="`${ns.missingKeys} keys have missing translations`"
              />
              <span class="font-mono-code text-[11px] text-slate-500">{{ ns.keyCount }}</span>
            </span>
          </button>
        </div>
      </aside>

      <!-- Main Table Panel -->
      <div class="flex-1 min-w-0 flex flex-col gap-3">
        <!-- Toolbar -->
        <div class="rounded-lg border border-slate-800 bg-[#0e1422] p-3 flex flex-wrap items-center justify-between gap-3">
          <div class="flex flex-wrap items-center gap-2.5 flex-1 min-w-[240px]">
            <div class="relative flex-1 max-w-sm">
              <Search class="w-3.5 h-3.5 text-slate-500 absolute left-2.5 top-1/2 -translate-y-1/2" />
              <input
                v-model="search"
                type="search"
                placeholder="Search keys, descriptions, or values..."
                class="w-full rounded-md border border-slate-700 bg-slate-900 pl-8 pr-3 py-1.5 text-xs text-white placeholder:text-slate-500 focus:border-indigo-500 focus:outline-none"
              />
            </div>

            <button
              class="inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1.5 text-xs transition-colors"
              :class="
                missingOnly
                  ? 'border-amber-500/50 bg-amber-500/15 text-amber-300'
                  : 'border-slate-700 bg-slate-900 text-slate-400 hover:text-slate-200'
              "
              @click="missingOnly = !missingOnly; page = 1"
            >
              <AlertTriangle class="w-3.5 h-3.5" />
              Missing Only
            </button>

            <button
              v-if="selectedKeyIds.size > 0 && projectsStore.canEdit"
              class="inline-flex items-center gap-1.5 rounded-md border border-rose-500/40 bg-rose-500/15 px-2.5 py-1.5 text-xs text-rose-300 hover:bg-rose-500/25"
              @click="handleBulkDeleteSelected"
            >
              <Trash2 class="w-3.5 h-3.5" />
              Delete Selected ({{ selectedKeyIds.size }})
            </button>
          </div>

          <!-- Language column pills -->
          <div class="flex flex-wrap items-center gap-1.5">
            <span class="text-[11px] text-slate-500 mr-1">Columns:</span>
            <button
              v-for="l in projectsStore.activeLocales"
              :key="l.code"
              class="font-mono-code text-[11px] px-2 py-1 rounded border transition-colors"
              :class="
                selectedLocales.includes(l.code)
                  ? 'border-indigo-500/50 bg-indigo-500/15 text-indigo-300'
                  : 'border-slate-800 bg-slate-900/60 text-slate-500 hover:text-slate-300'
              "
              @click="toggleLocaleColumn(l.code)"
            >
              {{ l.code }}
            </button>
            <button
              title="Refresh"
              class="p-1.5 rounded border border-slate-800 text-slate-400 hover:text-white hover:bg-slate-800"
              @click="fetchTableData"
            >
              <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
            </button>
          </div>
        </div>

        <!-- Translation Grid -->
        <div class="flex-1 rounded-lg border border-slate-800 bg-[#0e1422] overflow-auto">
          <table class="w-full text-left border-collapse">
            <thead class="sticky top-0 z-10 bg-[#111827] border-b border-slate-800 text-xs text-slate-400">
              <tr>
                <th v-if="projectsStore.canEdit" class="w-9 px-3 py-2.5"></th>
                <th class="px-3 py-2.5 font-medium min-w-[240px] w-72">Translation Key</th>
                <th
                  v-for="l in visibleLocales"
                  :key="l.code"
                  class="px-3 py-2.5 font-medium min-w-[220px]"
                >
                  <div class="flex items-center justify-between">
                    <span>
                      {{ l.displayName }}
                      <code class="font-mono-code text-[11px] text-indigo-300 ml-1">{{ l.code }}</code>
                    </span>
                    <span
                      v-if="l.missingKeys > 0"
                      class="text-[10px] font-mono-code text-amber-400"
                    >
                      {{ l.missingKeys }} missing
                    </span>
                  </div>
                </th>
                <th v-if="projectsStore.canEdit" class="w-20 px-3 py-2.5 text-right font-medium">Actions</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-800/70 text-xs">
              <tr v-if="!loading && keys.length === 0">
                <td :colspan="visibleLocales.length + 3" class="p-10 text-center text-slate-500">
                  No translation keys match your filter. Click <strong>New Key</strong> or use <strong>Import / Export</strong> to add strings.
                </td>
              </tr>

              <tr v-for="row in keys" :key="row.id" class="group hover:bg-slate-800/25 align-top">
                <td v-if="projectsStore.canEdit" class="px-3 py-2.5">
                  <input
                    type="checkbox"
                    :checked="selectedKeyIds.has(row.id)"
                    class="rounded border-slate-700 bg-slate-900"
                    @change="toggleSelectKey(row.id)"
                  />
                </td>

                <!-- Dotted Key Path -->
                <td class="px-3 py-2.5">
                  <div class="font-mono-code text-slate-100 break-all font-medium">{{ row.key }}</div>
                  <div v-if="row.description" class="text-[11px] text-slate-500 mt-0.5">
                    {{ row.description }}
                  </div>
                </td>

                <!-- Locale Value Cells -->
                <td
                  v-for="l in visibleLocales"
                  :key="l.code"
                  class="px-3 py-2 border-l border-slate-800/50"
                >
                  <!-- Active Inline Editor -->
                  <div
                    v-if="editingCell?.keyId === row.id && editingCell?.locale === l.code"
                    class="space-y-1.5"
                  >
                    <div class="flex items-center gap-1.5">
                      <select
                        v-model="editingCell.kind"
                        class="rounded border border-slate-700 bg-slate-950 px-1.5 py-0.5 text-[10px] text-slate-300"
                      >
                        <option value="string">String</option>
                        <option value="null">Null</option>
                        <option value="array">Array</option>
                        <option value="number">Number</option>
                        <option value="boolean">Boolean</option>
                      </select>
                      <span class="text-[10px] text-slate-500">Enter to save · Esc to cancel</span>
                    </div>
                    <textarea
                      v-if="editingCell.kind !== 'null'"
                      v-model="editingCell.rawInput"
                      rows="2"
                      autofocus
                      class="w-full rounded border border-indigo-500 bg-slate-950 px-2 py-1.5 text-xs text-white focus:outline-none font-sans"
                      @keydown.enter.exact.prevent="saveEditCell(row)"
                      @keydown.esc.prevent="cancelEditCell"
                    />
                    <div v-else class="font-mono-code text-xs text-amber-300 px-2 py-1 bg-slate-950 rounded border border-indigo-500">
                      null (explicit JSON null)
                    </div>
                    <div class="flex items-center justify-end gap-1.5">
                      <button
                        class="px-2 py-0.5 rounded border border-slate-700 text-[11px] text-slate-400 hover:text-white"
                        @click="cancelEditCell"
                      >
                        Cancel
                      </button>
                      <button
                        class="px-2 py-0.5 rounded bg-indigo-600 hover:bg-indigo-500 text-[11px] text-white font-medium"
                        @click="saveEditCell(row)"
                      >
                        Save
                      </button>
                    </div>
                  </div>

                  <!-- Display Mode -->
                  <div
                    v-else
                    class="min-h-[28px] rounded px-2 py-1 cursor-pointer transition-colors relative group/cell"
                    :class="
                      row.translations[l.code]
                        ? 'hover:bg-slate-800/70 text-slate-200'
                        : 'border border-dashed border-amber-500/35 bg-amber-500/5 hover:border-amber-400/60 text-amber-300/70'
                    "
                    @click="startEditCell(row, l.code)"
                  >
                    <template v-if="row.translations[l.code]">
                      <span
                        v-if="row.translations[l.code]!.value === null"
                        class="font-mono-code text-[11px] px-1.5 py-0.5 rounded bg-slate-800 text-amber-300"
                      >
                        null
                      </span>
                      <span
                        v-else-if="typeof row.translations[l.code]!.value !== 'string'"
                        class="font-mono-code text-[11px] text-sky-300 break-all"
                      >
                        {{ formatLeafDisplay(row.translations[l.code]!.value) }}
                      </span>
                      <span v-else class="whitespace-pre-wrap break-words">
                        {{ row.translations[l.code]!.value }}
                      </span>
                    </template>
                    <span v-else class="italic text-[11px]">Missing — click to translate</span>

                    <!-- Save indicator / Clear button -->
                    <span class="absolute top-1 right-1 flex items-center gap-1">
                      <Loader2
                        v-if="cellStatus[cellKey(row.id, l.code)] === 'saving'"
                        class="w-3 h-3 animate-spin text-indigo-400"
                      />
                      <Check
                        v-else-if="cellStatus[cellKey(row.id, l.code)] === 'saved'"
                        class="w-3 h-3 text-emerald-400"
                      />
                      <button
                        v-if="row.translations[l.code] && projectsStore.canEdit"
                        title="Clear translation"
                        class="opacity-0 group-hover/cell:opacity-100 p-0.5 rounded text-slate-500 hover:text-rose-400"
                        @click.stop="clearCellValue(row, l.code)"
                      >
                        <X class="w-3 h-3" />
                      </button>
                    </span>
                  </div>
                </td>

                <!-- Row Actions -->
                <td v-if="projectsStore.canEdit" class="px-3 py-2.5 text-right whitespace-nowrap">
                  <button
                    title="Rename / edit key description"
                    class="p-1 rounded text-slate-500 hover:text-indigo-300 hover:bg-slate-800"
                    @click="
                      editingKeyMeta = {
                        id: row.id,
                        key: row.key,
                        description: row.description,
                        version: row.version,
                      }
                    "
                  >
                    <Pencil class="w-3.5 h-3.5" />
                  </button>
                  <button
                    title="Delete key"
                    class="p-1 rounded text-slate-500 hover:text-rose-400 hover:bg-rose-500/10"
                    @click="handleDeleteKey(row)"
                  >
                    <Trash2 class="w-3.5 h-3.5" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- Pagination -->
        <div class="flex items-center justify-between text-xs text-slate-400 px-1">
          <span>Showing {{ keys.length }} of {{ totalKeys }} keys</span>
          <div class="flex items-center gap-2">
            <button
              :disabled="page <= 1"
              class="rounded border border-slate-700 px-2.5 py-1 disabled:opacity-40 hover:bg-slate-800"
              @click="page--"
            >
              Previous
            </button>
            <span class="font-mono-code">Page {{ page }} / {{ totalPages }}</span>
            <button
              :disabled="page >= totalPages"
              class="rounded border border-slate-700 px-2.5 py-1 disabled:opacity-40 hover:bg-slate-800"
              @click="page++"
            >
              Next
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- RAW JSON EDITOR MODE -->
    <div v-else class="flex-1 flex flex-col gap-3 rounded-lg border border-slate-800 bg-[#0e1422] p-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-3">
          <label class="text-xs text-slate-400">Language:</label>
          <select
            v-model="rawLocale"
            class="font-mono-code rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white"
          >
            <option v-for="l in projectsStore.activeLocales" :key="l.code" :value="l.code">
              {{ l.displayName }} ({{ l.code }})
            </option>
          </select>
          <span class="text-xs text-slate-500">Saving replaces draft values for this language transactionally.</span>
        </div>

        <div class="flex items-center gap-2">
          <button
            class="rounded-md border border-slate-700 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
            @click="formatRawJson"
          >
            Format JSON
          </button>
          <button
            v-if="projectsStore.canEdit"
            :disabled="rawSaving || rawLoading"
            class="rounded-md bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50 px-3.5 py-1.5 text-xs font-medium text-white"
            @click="saveRawJson"
          >
            {{ rawSaving ? 'Saving...' : 'Save JSON' }}
          </button>
        </div>
      </div>

      <div v-if="rawError" class="rounded-md border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
        {{ rawError }}
      </div>

      <textarea
        v-model="rawContent"
        :readonly="!projectsStore.canEdit"
        spellcheck="false"
        class="flex-1 min-h-[460px] w-full font-mono-code text-xs rounded-md border border-slate-800 bg-[#090d16] p-4 text-slate-100 focus:border-indigo-500 focus:outline-none leading-relaxed"
      />
    </div>

    <!-- New Key Modal -->
    <div v-if="showNewKey" class="fixed inset-0 z-50 bg-black/70 flex items-center justify-center p-4">
      <form
        class="w-full max-w-lg rounded-xl border border-slate-700 bg-[#0e1422] p-5 space-y-4 shadow-2xl"
        @submit.prevent="handleCreateKey"
      >
        <div class="flex items-center justify-between">
          <h2 class="text-sm font-semibold text-white">Create Translation Key</h2>
          <button type="button" class="text-slate-400 hover:text-white" @click="showNewKey = false">
            <X class="w-4 h-4" />
          </button>
        </div>

        <div>
          <label class="block text-xs text-slate-300 mb-1">Dotted Key Path</label>
          <input
            v-model="newKeyPath"
            required
            placeholder="common.save"
            class="w-full font-mono-code rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white focus:border-indigo-500 focus:outline-none"
          />
        </div>

        <div>
          <label class="block text-xs text-slate-300 mb-1">Developer Description (Optional)</label>
          <input
            v-model="newKeyDesc"
            placeholder="Primary save action label"
            class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white focus:border-indigo-500 focus:outline-none"
          />
        </div>

        <div class="space-y-2 max-h-56 overflow-y-auto pr-1">
          <div class="text-xs font-medium text-slate-400">Initial Translations (Optional)</div>
          <div v-for="l in projectsStore.activeLocales" :key="l.code">
            <label class="block text-[11px] text-slate-400 mb-0.5">
              {{ l.displayName }} <code class="font-mono-code text-indigo-300">({{ l.code }})</code>
            </label>
            <input
              v-model="newKeyValues[l.code]"
              class="w-full rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white focus:border-indigo-500 focus:outline-none"
            />
          </div>
        </div>

        <div class="flex justify-end gap-2 pt-2">
          <button
            type="button"
            class="rounded-md border border-slate-700 px-3 py-1.5 text-xs text-slate-300"
            @click="showNewKey = false"
          >
            Cancel
          </button>
          <button
            type="submit"
            class="rounded-md bg-indigo-600 hover:bg-indigo-500 px-4 py-1.5 text-xs font-medium text-white"
          >
            Create Key
          </button>
        </div>
      </form>
    </div>

    <!-- Rename / Edit Key Modal -->
    <div v-if="editingKeyMeta" class="fixed inset-0 z-50 bg-black/70 flex items-center justify-center p-4">
      <form
        class="w-full max-w-md rounded-xl border border-slate-700 bg-[#0e1422] p-5 space-y-4 shadow-2xl"
        @submit.prevent="handleSaveKeyMeta"
      >
        <h2 class="text-sm font-semibold text-white">Edit Key Metadata</h2>
        <div>
          <label class="block text-xs text-slate-300 mb-1">Key Path</label>
          <input
            v-model="editingKeyMeta.key"
            required
            class="w-full font-mono-code rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white"
          />
        </div>
        <div>
          <label class="block text-xs text-slate-300 mb-1">Description</label>
          <input
            v-model="editingKeyMeta.description"
            class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white"
          />
        </div>
        <div class="flex justify-end gap-2">
          <button
            type="button"
            class="rounded-md border border-slate-700 px-3 py-1.5 text-xs text-slate-300"
            @click="editingKeyMeta = null"
          >
            Cancel
          </button>
          <button
            type="submit"
            class="rounded-md bg-indigo-600 hover:bg-indigo-500 px-4 py-1.5 text-xs font-medium text-white"
          >
            Save
          </button>
        </div>
      </form>
    </div>

    <!-- Optimistic Concurrency 409 Conflict Modal -->
    <div v-if="conflictState" class="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4">
      <div class="w-full max-w-lg rounded-xl border border-amber-500/40 bg-[#0e1422] p-5 space-y-4 shadow-2xl">
        <div class="flex items-center gap-2 text-amber-300">
          <AlertTriangle class="w-5 h-5" />
          <h2 class="text-sm font-semibold">Concurrent Edit Conflict Detected</h2>
        </div>
        <p class="text-xs text-slate-300">
          Another user modified
          <code class="font-mono-code text-white">{{ conflictState.keyPath }}</code>
          (<code class="font-mono-code text-indigo-300">{{ conflictState.locale }}</code>) while you were editing.
          Choose which value to keep:
        </p>

        <div class="grid grid-cols-2 gap-3 text-xs">
          <div class="rounded-md border border-indigo-500/40 bg-indigo-500/10 p-3">
            <div class="text-[11px] font-medium text-indigo-300 mb-1">Your Value</div>
            <div class="font-mono-code text-white break-words">{{ formatLeafDisplay(conflictState.yourValue) }}</div>
          </div>
          <div class="rounded-md border border-emerald-500/40 bg-emerald-500/10 p-3">
            <div class="text-[11px] font-medium text-emerald-300 mb-1">
              Latest Server Value (v{{ conflictState.serverCurrent?.version ?? 0 }})
            </div>
            <div class="font-mono-code text-white break-words">
              {{ conflictState.serverCurrent ? formatLeafDisplay(conflictState.serverCurrent.value) : '(deleted)' }}
            </div>
          </div>
        </div>

        <div class="flex justify-end gap-2 pt-2">
          <button
            class="rounded-md border border-slate-700 hover:bg-slate-800 px-3 py-1.5 text-xs text-slate-200"
            @click="resolveConflictUseServer"
          >
            Use Server Value
          </button>
          <button
            class="rounded-md bg-amber-600 hover:bg-amber-500 px-3.5 py-1.5 text-xs font-medium text-white"
            @click="resolveConflictOverwrite"
          >
            Keep My Value (Overwrite)
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
