<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { Copy, Check, Users, UserPlus, Trash2, Activity, Save } from '@lucide/vue'
import { auditApi, projectsApi } from '@/api/localehub'
import { useProjectsStore } from '@/stores/projects'
import { useToastStore } from '@/stores/toast'
import { ApiError } from '@/api/client'
import type { AuditLog, ProjectMember, ProjectRole } from '@/types/api'
import { copyToClipboard, formatDateTime } from '@/utils/format'

const route = useRoute()
const projectsStore = useProjectsStore()
const toast = useToastStore()

const slug = computed(() => String(route.params.slug))
const members = ref<ProjectMember[]>([])
const audits = ref<AuditLog[]>([])

const editName = ref('')
const editDesc = ref('')
const editPublic = ref(true)
const savingMeta = ref(false)

const newMemberEmail = ref('')
const newMemberRole = ref<ProjectRole>('editor')
const copiedUrl = ref(false)

const deliveryMetaUrl = computed(() => `${window.location.origin}/api/v1/${slug.value}/latest.json`)

async function loadAll() {
  const proj = await projectsStore.loadProjectContext(slug.value)
  editName.value = proj.name
  editDesc.value = proj.description
  editPublic.value = proj.isPublicDelivery

  const [mRes, aRes] = await Promise.all([
    projectsApi.listMembers(slug.value),
    auditApi.listProject(slug.value, 1, 15),
  ])
  members.value = mRes.items
  audits.value = aRes.items
}

onMounted(() => {
  loadAll().catch(() => {})
})
watch(slug, () => {
  loadAll().catch(() => {})
})

async function handleSaveProject() {
  savingMeta.value = true
  try {
    await projectsApi.update(slug.value, {
      name: editName.value,
      description: editDesc.value,
      isPublicDelivery: editPublic.value,
    })
    await projectsStore.loadProjectContext(slug.value)
    toast.success('Project settings updated')
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Update failed')
  } finally {
    savingMeta.value = false
  }
}

async function handleAddMember() {
  try {
    await projectsApi.upsertMember(slug.value, {
      email: newMemberEmail.value,
      role: newMemberRole.value,
    })
    newMemberEmail.value = ''
    toast.success('Project member updated')
    const mRes = await projectsApi.listMembers(slug.value)
    members.value = mRes.items
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to add member')
  }
}

async function handleRemoveMember(userId: string) {
  try {
    await projectsApi.removeMember(slug.value, userId)
    toast.success('Member removed')
    const mRes = await projectsApi.listMembers(slug.value)
    members.value = mRes.items
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to remove member')
  }
}

async function copyEndpoint() {
  if (await copyToClipboard(deliveryMetaUrl.value)) {
    copiedUrl.value = true
    setTimeout(() => (copiedUrl.value = false), 1500)
  }
}
</script>

<template>
  <div v-if="projectsStore.activeProject" class="max-w-6xl mx-auto space-y-6">
    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h1 class="text-xl font-semibold text-white">{{ projectsStore.activeProject.name }}</h1>
        <p class="text-sm text-slate-400">
          Slug: <code class="font-mono-code text-slate-300">{{ projectsStore.activeProject.slug }}</code> ·
          Default locale: <code class="font-mono-code text-slate-300">{{ projectsStore.activeProject.defaultLocale }}</code>
        </p>
      </div>
      <div class="flex items-center gap-2">
        <RouterLink
          :to="`/projects/${slug}/translations`"
          class="rounded-md bg-indigo-600 hover:bg-indigo-500 px-3.5 py-2 text-xs font-medium text-white"
        >
          Open Translation Editor
        </RouterLink>
        <RouterLink
          :to="`/projects/${slug}/releases`"
          class="rounded-md border border-slate-700 hover:bg-slate-800 px-3.5 py-2 text-xs font-medium text-slate-200"
        >
          Releases ({{ projectsStore.activeProject.latestReleaseVersion }})
        </RouterLink>
      </div>
    </div>

    <!-- Summary Metrics -->
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-4">
      <div class="rounded-lg border border-slate-800 bg-[#0e1422] p-4">
        <div class="text-xs text-slate-400">Languages</div>
        <div class="text-2xl font-semibold text-white mt-1">{{ projectsStore.activeProject.localeCount }}</div>
      </div>
      <div class="rounded-lg border border-slate-800 bg-[#0e1422] p-4">
        <div class="text-xs text-slate-400">Translation Keys</div>
        <div class="text-2xl font-semibold text-white mt-1">{{ projectsStore.activeProject.keyCount }}</div>
      </div>
      <div class="rounded-lg border border-slate-800 bg-[#0e1422] p-4">
        <div class="text-xs text-slate-400">Missing Translations</div>
        <div
          class="text-2xl font-semibold mt-1"
          :class="projectsStore.activeProject.missingTranslationCount > 0 ? 'text-amber-300' : 'text-emerald-300'"
        >
          {{ projectsStore.activeProject.missingTranslationCount }}
        </div>
      </div>
      <div class="rounded-lg border border-slate-800 bg-[#0e1422] p-4">
        <div class="text-xs text-slate-400">Latest Release</div>
        <div class="font-mono-code text-2xl font-semibold text-emerald-300 mt-1">
          {{ projectsStore.activeProject.latestReleaseVersion > 0 ? `v${projectsStore.activeProject.latestReleaseVersion}` : 'None' }}
        </div>
      </div>
    </div>

    <!-- Quick Delivery Endpoint -->
    <div class="rounded-lg border border-slate-800 bg-[#0e1422] p-4 flex flex-wrap items-center justify-between gap-3">
      <div>
        <div class="text-xs font-medium text-slate-300">Release Metadata Endpoint</div>
        <code class="font-mono-code text-xs text-indigo-300">{{ deliveryMetaUrl }}</code>
      </div>
      <button
        class="inline-flex items-center gap-1.5 rounded-md border border-slate-700 bg-slate-900 hover:border-indigo-500 px-3 py-1.5 text-xs text-slate-200"
        @click="copyEndpoint"
      >
        <Check v-if="copiedUrl" class="w-3.5 h-3.5 text-emerald-400" />
        <Copy v-else class="w-3.5 h-3.5" />
        {{ copiedUrl ? 'Copied' : 'Copy URL' }}
      </button>
    </div>

    <div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
      <!-- Project Settings -->
      <form
        v-if="projectsStore.isOwner"
        class="rounded-lg border border-slate-800 bg-[#0e1422] p-5 space-y-4"
        @submit.prevent="handleSaveProject"
      >
        <h2 class="text-sm font-semibold text-white">Project Settings</h2>
        <div>
          <label class="block text-xs text-slate-400 mb-1">Name</label>
          <input
            v-model="editName"
            required
            class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white focus:border-indigo-500 focus:outline-none"
          />
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">Description</label>
          <textarea
            v-model="editDesc"
            rows="2"
            class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white focus:border-indigo-500 focus:outline-none"
          />
        </div>
        <label class="flex items-center gap-2.5 text-xs text-slate-300">
          <input v-model="editPublic" type="checkbox" class="rounded border-slate-600 bg-slate-900" />
          Allow unauthenticated public access to published delivery endpoints
        </label>
        <button
          type="submit"
          :disabled="savingMeta"
          class="inline-flex items-center gap-1.5 rounded-md bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50 px-3.5 py-1.5 text-xs font-medium text-white"
        >
          <Save class="w-3.5 h-3.5" />
          {{ savingMeta ? 'Saving...' : 'Save Changes' }}
        </button>
      </form>

      <!-- Project Members -->
      <div class="rounded-lg border border-slate-800 bg-[#0e1422] p-5 space-y-4">
        <div class="flex items-center gap-2">
          <Users class="w-4 h-4 text-indigo-400" />
          <h2 class="text-sm font-semibold text-white">Team Access (RBAC)</h2>
        </div>

        <form v-if="projectsStore.isOwner" class="flex gap-2" @submit.prevent="handleAddMember">
          <input
            v-model="newMemberEmail"
            type="email"
            required
            placeholder="Existing user email..."
            class="flex-1 rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white focus:border-indigo-500 focus:outline-none"
          />
          <select
            v-model="newMemberRole"
            class="rounded-md border border-slate-700 bg-slate-900 px-2 py-1.5 text-xs text-white"
          >
            <option value="owner">Owner</option>
            <option value="editor">Editor</option>
            <option value="viewer">Viewer</option>
          </select>
          <button
            type="submit"
            class="inline-flex items-center gap-1 rounded-md bg-indigo-600 hover:bg-indigo-500 px-3 py-1.5 text-xs font-medium text-white"
          >
            <UserPlus class="w-3.5 h-3.5" />
            Assign
          </button>
        </form>

        <div class="divide-y divide-slate-800/70">
          <div v-for="m in members" :key="m.id" class="py-2 flex items-center justify-between gap-2 text-xs">
            <div>
              <div class="text-slate-200 font-medium">{{ m.name }}</div>
              <div class="text-slate-500">{{ m.email }}</div>
            </div>
            <div class="flex items-center gap-2">
              <span class="px-2 py-0.5 rounded bg-slate-800 text-slate-300 capitalize">{{ m.role }}</span>
              <button
                v-if="projectsStore.isOwner"
                class="p-1 text-slate-500 hover:text-rose-400"
                @click="handleRemoveMember(m.userId)"
              >
                <Trash2 class="w-3.5 h-3.5" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Recent Project Activity (Audit Log) -->
    <div class="rounded-lg border border-slate-800 bg-[#0e1422] overflow-hidden">
      <div class="px-4 py-3 border-b border-slate-800 flex items-center gap-2">
        <Activity class="w-4 h-4 text-indigo-400" />
        <h2 class="text-sm font-semibold text-white">Recent Project Activity</h2>
      </div>
      <div v-if="audits.length === 0" class="p-6 text-center text-xs text-slate-500">No events recorded yet.</div>
      <div v-else class="divide-y divide-slate-800/70">
        <div v-for="a in audits" :key="a.id" class="px-4 py-2.5 flex items-center justify-between gap-4 text-xs">
          <div class="flex items-center gap-2.5 min-w-0">
            <span class="font-mono-code px-1.5 py-0.5 rounded bg-slate-800 text-indigo-300">{{ a.action }}</span>
            <span class="text-slate-300 truncate">{{ a.actorLabel }}</span>
            <span class="text-slate-500 font-mono-code truncate">{{ a.resourceType }}/{{ a.resourceId }}</span>
          </div>
          <span class="text-slate-500 shrink-0">{{ formatDateTime(a.createdAt) }}</span>
        </div>
      </div>
    </div>
  </div>
</template>
