<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Plus, Trash2, Globe, Lock, ArrowUpRight } from '@lucide/vue'
import { projectsApi } from '@/api/localehub'
import { useProjectsStore } from '@/stores/projects'
import { useToastStore } from '@/stores/toast'
import { ApiError } from '@/api/client'
import { slugify } from '@/utils/format'

const router = useRouter()
const projectsStore = useProjectsStore()
const toast = useToastStore()

const showCreate = ref(false)
const name = ref('')
const slug = ref('')
const slugTouched = ref(false)
const description = ref('')
const defaultLocale = ref('en')
const defaultLocaleName = ref('English')
const isPublicDelivery = ref(true)
const submitting = ref(false)

onMounted(() => {
  projectsStore.fetchProjects().catch(() => {})
})

watch(name, (val) => {
  if (!slugTouched.value) {
    slug.value = slugify(val)
  }
})

async function handleCreate() {
  submitting.value = true
  try {
    const created = await projectsApi.create({
      name: name.value,
      slug: slug.value,
      description: description.value,
      defaultLocale: defaultLocale.value,
      defaultLocaleName: defaultLocaleName.value,
      isPublicDelivery: isPublicDelivery.value,
    })
    toast.success(`Project "${created.name}" created`)
    showCreate.value = false
    name.value = ''
    slug.value = ''
    slugTouched.value = false
    description.value = ''
    await projectsStore.fetchProjects()
    router.push(`/projects/${created.slug}/overview`)
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to create project')
  } finally {
    submitting.value = false
  }
}

async function handleDelete(projectSlug: string, projectName: string) {
  if (!confirm(`Permanently delete project "${projectName}" and all its translations and releases?`)) {
    return
  }
  try {
    await projectsApi.delete(projectSlug)
    toast.success(`Deleted "${projectName}"`)
    await projectsStore.fetchProjects()
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to delete project')
  }
}
</script>

<template>
  <div class="max-w-6xl mx-auto space-y-6">
    <div class="flex items-center justify-between">
      <div>
        <h1 class="text-xl font-semibold text-white">Projects</h1>
        <p class="text-sm text-slate-400">Each project represents an isolated application consuming translations</p>
      </div>
      <button
        class="inline-flex items-center gap-1.5 rounded-md bg-indigo-600 hover:bg-indigo-500 px-3.5 py-2 text-sm font-medium text-white transition-colors"
        @click="showCreate = !showCreate"
      >
        <Plus class="w-4 h-4" />
        Create Project
      </button>
    </div>

    <!-- Create Form -->
    <form
      v-if="showCreate"
      class="rounded-lg border border-indigo-500/30 bg-[#0e1422] p-5 space-y-4"
      @submit.prevent="handleCreate"
    >
      <h2 class="text-sm font-semibold text-white">New Project</h2>
      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <div>
          <label class="block text-xs font-medium text-slate-300 mb-1">Project Name</label>
          <input
            v-model="name"
            required
            placeholder="Banking Portal"
            class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white focus:border-indigo-500 focus:outline-none"
          />
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-300 mb-1">URL Slug</label>
          <input
            v-model="slug"
            required
            placeholder="banking"
            class="w-full font-mono-code rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white focus:border-indigo-500 focus:outline-none"
            @input="slugTouched = true"
          />
          <p class="text-[11px] text-slate-500 mt-1">
            Delivery URL: <code class="font-mono-code">/api/v1/{{ slug || 'slug' }}/latest/en.json</code>
          </p>
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-300 mb-1">Default Language Code (BCP 47)</label>
          <input
            v-model="defaultLocale"
            required
            placeholder="en"
            class="w-full font-mono-code rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white focus:border-indigo-500 focus:outline-none"
          />
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-300 mb-1">Default Language Display Name</label>
          <input
            v-model="defaultLocaleName"
            required
            placeholder="English"
            class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white focus:border-indigo-500 focus:outline-none"
          />
        </div>
      </div>

      <div>
        <label class="block text-xs font-medium text-slate-300 mb-1">Description</label>
        <input
          v-model="description"
          placeholder="Optional description of the application"
          class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white focus:border-indigo-500 focus:outline-none"
        />
      </div>

      <div class="flex items-center gap-3 pt-1">
        <input id="pub-toggle" v-model="isPublicDelivery" type="checkbox" class="rounded border-slate-600 bg-slate-900" />
        <label for="pub-toggle" class="text-xs text-slate-300">
          Public Delivery API (no authentication required to fetch published JSON; uncheck to require a project API key header)
        </label>
      </div>

      <div class="flex items-center justify-end gap-2 pt-2">
        <button
          type="button"
          class="rounded-md border border-slate-700 px-3 py-1.5 text-xs text-slate-300 hover:bg-slate-800"
          @click="showCreate = false"
        >
          Cancel
        </button>
        <button
          type="submit"
          :disabled="submitting"
          class="rounded-md bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50 px-4 py-1.5 text-xs font-medium text-white"
        >
          {{ submitting ? 'Creating...' : 'Create Project' }}
        </button>
      </div>
    </form>

    <!-- Project Cards -->
    <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
      <div
        v-for="p in projectsStore.projects"
        :key="p.id"
        class="rounded-lg border border-slate-800 bg-[#0e1422] p-5 flex flex-col justify-between hover:border-slate-700 transition-colors"
      >
        <div>
          <div class="flex items-start justify-between gap-2">
            <div>
              <h3 class="text-base font-semibold text-white">{{ p.name }}</h3>
              <div class="font-mono-code text-xs text-slate-400">{{ p.slug }}</div>
            </div>
            <span
              class="inline-flex items-center gap-1 text-[11px] px-2 py-0.5 rounded-full border"
              :class="
                p.isPublicDelivery
                  ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300'
                  : 'border-amber-500/30 bg-amber-500/10 text-amber-300'
              "
            >
              <Globe v-if="p.isPublicDelivery" class="w-3 h-3" />
              <Lock v-else class="w-3 h-3" />
              {{ p.isPublicDelivery ? 'Public' : 'API Key' }}
            </span>
          </div>

          <p class="text-xs text-slate-400 mt-2 line-clamp-2 min-h-[2rem]">
            {{ p.description || 'No description provided.' }}
          </p>

          <div class="grid grid-cols-3 gap-2 mt-4 pt-3 border-t border-slate-800/80 text-center">
            <div>
              <div class="text-sm font-semibold text-white">{{ p.localeCount }}</div>
              <div class="text-[11px] text-slate-500">Languages</div>
            </div>
            <div>
              <div class="text-sm font-semibold text-white">{{ p.keyCount }}</div>
              <div class="text-[11px] text-slate-500">Keys</div>
            </div>
            <div>
              <div class="font-mono-code text-sm font-semibold text-emerald-300">
                {{ p.latestReleaseVersion > 0 ? `v${p.latestReleaseVersion}` : '—' }}
              </div>
              <div class="text-[11px] text-slate-500">Latest</div>
            </div>
          </div>
        </div>

        <div class="flex items-center justify-between gap-2 mt-5 pt-3 border-t border-slate-800/80">
          <div class="flex items-center gap-2">
            <RouterLink
              :to="`/projects/${p.slug}/translations`"
              class="inline-flex items-center gap-1 rounded-md bg-indigo-600/90 hover:bg-indigo-500 px-3 py-1.5 text-xs font-medium text-white"
            >
              Translations
              <ArrowUpRight class="w-3.5 h-3.5" />
            </RouterLink>
            <RouterLink
              :to="`/projects/${p.slug}/overview`"
              class="rounded-md border border-slate-700 hover:bg-slate-800 px-2.5 py-1.5 text-xs text-slate-300"
            >
              Overview
            </RouterLink>
          </div>
          <button
            v-if="p.role === 'owner'"
            title="Delete project"
            class="p-1.5 rounded-md text-slate-500 hover:text-rose-400 hover:bg-rose-500/10"
            @click="handleDelete(p.slug, p.name)"
          >
            <Trash2 class="w-4 h-4" />
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
