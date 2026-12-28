<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { FolderKanban, Key, AlertTriangle, Tag, ArrowRight, Plus } from '@lucide/vue'
import { useProjectsStore } from '@/stores/projects'
import { formatDateTime } from '@/utils/format'

const projectsStore = useProjectsStore()

onMounted(() => {
  projectsStore.fetchProjects().catch(() => {})
})

const totalKeys = computed(() => projectsStore.projects.reduce((acc, p) => acc + p.keyCount, 0))
const totalMissing = computed(() =>
  projectsStore.projects.reduce((acc, p) => acc + p.missingTranslationCount, 0),
)
const publishedProjects = computed(
  () => projectsStore.projects.filter((p) => p.latestReleaseVersion > 0).length,
)
</script>

<template>
  <div class="max-w-6xl mx-auto space-y-6">
    <div class="flex items-center justify-between">
      <div>
        <h1 class="text-xl font-semibold text-white">Dashboard</h1>
        <p class="text-sm text-slate-400">Overview of localization projects, translation coverage, and releases</p>
      </div>
      <RouterLink
        to="/projects"
        class="inline-flex items-center gap-1.5 rounded-md bg-indigo-600 hover:bg-indigo-500 px-3.5 py-2 text-sm font-medium text-white transition-colors"
      >
        <Plus class="w-4 h-4" />
        New Project
      </RouterLink>
    </div>

    <!-- Metric Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <div class="rounded-lg border border-slate-800 bg-[#0e1422] p-4">
        <div class="flex items-center justify-between text-xs text-slate-400 mb-2">
          <span>Projects</span>
          <FolderKanban class="w-4 h-4 text-indigo-400" />
        </div>
        <div class="text-2xl font-semibold text-white">{{ projectsStore.projects.length }}</div>
      </div>

      <div class="rounded-lg border border-slate-800 bg-[#0e1422] p-4">
        <div class="flex items-center justify-between text-xs text-slate-400 mb-2">
          <span>Total Translation Keys</span>
          <Key class="w-4 h-4 text-sky-400" />
        </div>
        <div class="text-2xl font-semibold text-white">{{ totalKeys }}</div>
      </div>

      <div class="rounded-lg border border-slate-800 bg-[#0e1422] p-4">
        <div class="flex items-center justify-between text-xs text-slate-400 mb-2">
          <span>Missing Translations</span>
          <AlertTriangle class="w-4 h-4 text-amber-400" />
        </div>
        <div class="text-2xl font-semibold" :class="totalMissing > 0 ? 'text-amber-300' : 'text-emerald-300'">
          {{ totalMissing }}
        </div>
      </div>

      <div class="rounded-lg border border-slate-800 bg-[#0e1422] p-4">
        <div class="flex items-center justify-between text-xs text-slate-400 mb-2">
          <span>Published Projects</span>
          <Tag class="w-4 h-4 text-emerald-400" />
        </div>
        <div class="text-2xl font-semibold text-white">{{ publishedProjects }}</div>
      </div>
    </div>

    <!-- Projects List -->
    <div class="rounded-lg border border-slate-800 bg-[#0e1422] overflow-hidden">
      <div class="px-4 py-3 border-b border-slate-800 flex items-center justify-between">
        <h2 class="text-sm font-medium text-white">Your Projects</h2>
        <RouterLink to="/projects" class="text-xs text-indigo-400 hover:text-indigo-300">
          Manage all
        </RouterLink>
      </div>

      <div v-if="projectsStore.projects.length === 0" class="p-10 text-center">
        <p class="text-sm text-slate-400 mb-3">No projects created yet.</p>
        <RouterLink
          to="/projects"
          class="inline-flex items-center gap-1.5 rounded-md bg-indigo-600 hover:bg-indigo-500 px-3.5 py-2 text-xs font-medium text-white"
        >
          <Plus class="w-3.5 h-3.5" />
          Create your first project
        </RouterLink>
      </div>

      <div v-else class="divide-y divide-slate-800/70">
        <div
          v-for="p in projectsStore.projects"
          :key="p.id"
          class="px-4 py-3.5 flex items-center justify-between gap-4 hover:bg-slate-800/30 transition-colors"
        >
          <div class="min-w-0">
            <div class="flex items-center gap-2">
              <RouterLink
                :to="`/projects/${p.slug}/translations`"
                class="text-sm font-medium text-white hover:text-indigo-300 truncate"
              >
                {{ p.name }}
              </RouterLink>
              <span class="font-mono-code text-[11px] text-slate-400 bg-slate-800/80 px-1.5 py-0.5 rounded">
                {{ p.slug }}
              </span>
              <span
                class="font-mono-code text-[11px] px-1.5 py-0.5 rounded border"
                :class="
                  p.latestReleaseVersion > 0
                    ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300'
                    : 'border-slate-700 bg-slate-800/60 text-slate-400'
                "
              >
                {{ p.latestReleaseVersion > 0 ? `v${p.latestReleaseVersion}` : 'unpublished' }}
              </span>
            </div>
            <p class="text-xs text-slate-400 mt-0.5 truncate">
              {{ p.description || 'No description' }} · Updated {{ formatDateTime(p.updatedAt) }}
            </p>
          </div>

          <div class="flex items-center gap-5 shrink-0 text-xs">
            <div class="text-right">
              <div class="text-slate-200 font-medium">{{ p.localeCount }} langs · {{ p.keyCount }} keys</div>
              <div :class="p.missingTranslationCount > 0 ? 'text-amber-400' : 'text-emerald-400'">
                {{ p.missingTranslationCount }} missing
              </div>
            </div>
            <RouterLink
              :to="`/projects/${p.slug}/translations`"
              class="inline-flex items-center gap-1 rounded-md border border-slate-700 bg-slate-900 hover:border-indigo-500 px-2.5 py-1.5 text-xs text-slate-200 transition-colors"
            >
              Open Editor
              <ArrowRight class="w-3.5 h-3.5" />
            </RouterLink>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
