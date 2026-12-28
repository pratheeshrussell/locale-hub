import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { localesApi, projectsApi } from '@/api/localehub'
import type { LocaleWithStats, ProjectSummary } from '@/types/api'

export const useProjectsStore = defineStore('projects', () => {
  const projects = ref<ProjectSummary[]>([])
  const activeProject = ref<ProjectSummary | null>(null)
  const activeLocales = ref<LocaleWithStats[]>([])
  const loading = ref(false)

  const canEdit = computed(
    () => activeProject.value?.role === 'owner' || activeProject.value?.role === 'editor',
  )
  const isOwner = computed(() => activeProject.value?.role === 'owner')

  async function fetchProjects() {
    loading.value = true
    try {
      const res = await projectsApi.list()
      projects.value = res.items
    } finally {
      loading.value = false
    }
  }

  async function loadProjectContext(slug: string) {
    const [proj, locRes] = await Promise.all([projectsApi.get(slug), localesApi.list(slug)])
    activeProject.value = proj
    activeLocales.value = locRes.items
    // Keep project list synchronized if loaded
    const idx = projects.value.findIndex((p) => p.slug === slug)
    if (idx >= 0) {
      projects.value[idx] = proj
    }
    return proj
  }

  async function refreshLocales(slug: string) {
    const locRes = await localesApi.list(slug)
    activeLocales.value = locRes.items
  }

  function clearActive() {
    activeProject.value = null
    activeLocales.value = []
  }

  return {
    projects,
    activeProject,
    activeLocales,
    loading,
    canEdit,
    isOwner,
    fetchProjects,
    loadProjectContext,
    refreshLocales,
    clearActive,
  }
})
