<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { Plus, Star, Trash2, Languages } from '@lucide/vue'
import { localesApi } from '@/api/localehub'
import { useProjectsStore } from '@/stores/projects'
import { useToastStore } from '@/stores/toast'
import { ApiError } from '@/api/client'

const route = useRoute()
const projectsStore = useProjectsStore()
const toast = useToastStore()

const slug = computed(() => String(route.params.slug))
const code = ref('')
const displayName = ref('')
const bcp47Tag = ref('')
const isDefault = ref(false)
const submitting = ref(false)

const presets = [
  { code: 'en', name: 'English', tag: 'en-US' },
  { code: 'ta', name: 'Tamil', tag: 'ta-IN' },
  { code: 'de', name: 'German', tag: 'de-DE' },
  { code: 'fr', name: 'French', tag: 'fr-FR' },
  { code: 'es', name: 'Spanish', tag: 'es-ES' },
  { code: 'ja', name: 'Japanese', tag: 'ja-JP' },
  { code: 'hi', name: 'Hindi', tag: 'hi-IN' },
  { code: 'pt-BR', name: 'Portuguese (Brazil)', tag: 'pt-BR' },
]

function applyPreset(p: { code: string; name: string; tag: string }) {
  code.value = p.code
  displayName.value = p.name
  bcp47Tag.value = p.tag
}

async function handleAdd() {
  submitting.value = true
  try {
    await localesApi.add(slug.value, {
      code: code.value,
      displayName: displayName.value,
      bcp47Tag: bcp47Tag.value || code.value,
      isDefault: isDefault.value,
    })
    toast.success(`Added language "${code.value}"`)
    code.value = ''
    displayName.value = ''
    bcp47Tag.value = ''
    isDefault.value = false
    await projectsStore.loadProjectContext(slug.value)
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to add language')
  } finally {
    submitting.value = false
  }
}

async function handleMakeDefault(localeCode: string, currentName: string, currentTag: string) {
  try {
    await localesApi.update(slug.value, localeCode, {
      displayName: currentName,
      bcp47Tag: currentTag,
      isDefault: true,
    })
    toast.success(`"${localeCode}" is now the default language`)
    await projectsStore.loadProjectContext(slug.value)
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to update default language')
  }
}

async function handleDelete(localeCode: string) {
  if (!confirm(`Remove language "${localeCode}" and all its draft translations?`)) return
  try {
    await localesApi.delete(slug.value, localeCode)
    toast.success(`Removed language "${localeCode}"`)
    await projectsStore.loadProjectContext(slug.value)
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to remove language')
  }
}
</script>

<template>
  <div class="max-w-5xl mx-auto space-y-6">
    <div>
      <h1 class="text-xl font-semibold text-white">Languages</h1>
      <p class="text-sm text-slate-400">Configure BCP 47 supported languages and track draft translation completeness</p>
    </div>

    <!-- Add Language -->
    <form
      v-if="projectsStore.canEdit"
      class="rounded-lg border border-slate-800 bg-[#0e1422] p-5 space-y-4"
      @submit.prevent="handleAdd"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="text-sm font-semibold text-white">Add Language</h2>
        <div class="flex flex-wrap gap-1.5">
          <button
            v-for="p in presets"
            :key="p.code"
            type="button"
            class="font-mono-code text-[11px] px-2 py-0.5 rounded border border-slate-700 bg-slate-900 hover:border-indigo-500 text-slate-300"
            @click="applyPreset(p)"
          >
            {{ p.code }} · {{ p.name }}
          </button>
        </div>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
        <div>
          <label class="block text-xs text-slate-400 mb-1">Language Code (URL segment)</label>
          <input
            v-model="code"
            required
            placeholder="ta"
            class="w-full font-mono-code rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white focus:border-indigo-500 focus:outline-none"
          />
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">Display Name</label>
          <input
            v-model="displayName"
            required
            placeholder="Tamil"
            class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white focus:border-indigo-500 focus:outline-none"
          />
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">Optional BCP 47 Locale Tag</label>
          <input
            v-model="bcp47Tag"
            placeholder="ta-IN"
            class="w-full font-mono-code rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white focus:border-indigo-500 focus:outline-none"
          />
        </div>
      </div>

      <div class="flex items-center justify-between">
        <label class="flex items-center gap-2 text-xs text-slate-300">
          <input v-model="isDefault" type="checkbox" class="rounded border-slate-600 bg-slate-900" />
          Set as project default language
        </label>
        <button
          type="submit"
          :disabled="submitting"
          class="inline-flex items-center gap-1.5 rounded-md bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50 px-3.5 py-1.5 text-xs font-medium text-white"
        >
          <Plus class="w-3.5 h-3.5" />
          Add Language
        </button>
      </div>
    </form>

    <!-- Locales Table -->
    <div class="rounded-lg border border-slate-800 bg-[#0e1422] overflow-hidden">
      <table class="w-full text-left text-sm">
        <thead class="bg-slate-900/70 border-b border-slate-800 text-xs text-slate-400">
          <tr>
            <th class="px-4 py-2.5 font-medium">Language</th>
            <th class="px-4 py-2.5 font-medium">Code / BCP 47</th>
            <th class="px-4 py-2.5 font-medium w-64">Completion</th>
            <th class="px-4 py-2.5 font-medium text-right">Actions</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-800/70">
          <tr v-for="l in projectsStore.activeLocales" :key="l.id" class="hover:bg-slate-800/25">
            <td class="px-4 py-3">
              <div class="flex items-center gap-2">
                <Languages class="w-4 h-4 text-slate-500" />
                <span class="font-medium text-white">{{ l.displayName }}</span>
                <span
                  v-if="l.isDefault"
                  class="text-[10px] font-medium px-1.5 py-0.5 rounded bg-indigo-500/15 text-indigo-300 border border-indigo-500/30"
                >
                  Default
                </span>
              </div>
            </td>
            <td class="px-4 py-3 font-mono-code text-xs text-slate-300">
              {{ l.code }}
              <span v-if="l.bcp47Tag && l.bcp47Tag !== l.code" class="text-slate-500">({{ l.bcp47Tag }})</span>
            </td>
            <td class="px-4 py-3">
              <div class="flex items-center gap-3">
                <div class="flex-1 h-2 rounded-full bg-slate-800 overflow-hidden">
                  <div
                    class="h-full rounded-full transition-all"
                    :class="l.missingKeys === 0 ? 'bg-emerald-500' : 'bg-indigo-500'"
                    :style="{ width: `${Math.round(l.completionRatio * 100)}%` }"
                  />
                </div>
                <span class="font-mono-code text-xs text-slate-300 w-24 text-right">
                  {{ l.translatedKeys }}/{{ l.totalKeys }} ({{ Math.round(l.completionRatio * 100) }}%)
                </span>
              </div>
            </td>
            <td class="px-4 py-3 text-right">
              <div class="inline-flex items-center gap-1.5">
                <button
                  v-if="projectsStore.canEdit && !l.isDefault"
                  title="Make default language"
                  class="inline-flex items-center gap-1 rounded border border-slate-700 hover:border-indigo-500 px-2 py-1 text-xs text-slate-300"
                  @click="handleMakeDefault(l.code, l.displayName, l.bcp47Tag)"
                >
                  <Star class="w-3 h-3" />
                  Set Default
                </button>
                <button
                  v-if="projectsStore.isOwner && !l.isDefault"
                  title="Remove language"
                  class="p-1.5 rounded text-slate-500 hover:text-rose-400 hover:bg-rose-500/10"
                  @click="handleDelete(l.code)"
                >
                  <Trash2 class="w-4 h-4" />
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
