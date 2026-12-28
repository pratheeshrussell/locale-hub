<script setup lang="ts">
import { computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  LayoutDashboard,
  FolderKanban,
  Settings,
  Globe2,
  Languages,
  FileCode2,
  ArrowUpDown,
  Tag,
  KeyRound,
  LogOut,
  BookOpen,
  ChevronRight,
  Layers,
} from '@lucide/vue'
import { useAuthStore } from '@/stores/auth'
import { useProjectsStore } from '@/stores/projects'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const projectsStore = useProjectsStore()

const currentSlug = computed(() =>
  typeof route.params.slug === 'string' ? route.params.slug : null,
)

onMounted(async () => {
  await projectsStore.fetchProjects().catch(() => {})
  if (currentSlug.value) {
    await projectsStore.loadProjectContext(currentSlug.value).catch(() => {})
  }
})

watch(currentSlug, async (slug) => {
  if (slug) {
    await projectsStore.loadProjectContext(slug).catch(() => {})
  } else {
    projectsStore.clearActive()
  }
})

function switchProject(slug: string) {
  if (!slug) {
    router.push('/projects')
    return
  }
  router.push(`/projects/${slug}/translations`)
}

async function handleLogout() {
  await auth.logout()
  router.push('/login')
}

const projectNav = computed(() => {
  if (!currentSlug.value) return []
  const base = `/projects/${currentSlug.value}`
  return [
    { label: 'Overview', to: `${base}/overview`, icon: Layers },
    { label: 'Languages', to: `${base}/languages`, icon: Languages },
    { label: 'Translations', to: `${base}/translations`, icon: FileCode2 },
    { label: 'Import / Export', to: `${base}/import-export`, icon: ArrowUpDown },
    { label: 'Releases', to: `${base}/releases`, icon: Tag },
    { label: 'API Access', to: `${base}/api-access`, icon: KeyRound },
  ]
})
</script>

<template>
  <div class="min-h-screen flex bg-[#090d16] text-slate-100">
    <!-- Sidebar -->
    <aside class="w-64 shrink-0 border-r border-slate-800/80 bg-[#0c111d] flex flex-col">
      <!-- Brand -->
      <div class="h-14 px-4 flex items-center gap-2.5 border-b border-slate-800/80">
        <div
          class="w-7 h-7 rounded-md bg-indigo-500/15 border border-indigo-400/30 flex items-center justify-center text-indigo-400"
        >
          <Globe2 class="w-4 h-4" />
        </div>
        <div class="leading-tight">
          <div class="font-semibold text-sm tracking-tight text-white">LocaleHub</div>
          <div class="text-[11px] text-slate-400">Localization Control Plane</div>
        </div>
      </div>

      <!-- Quick Project Switcher -->
      <div class="px-3 pt-3 pb-2">
        <label class="block text-[10px] font-medium uppercase tracking-wider text-slate-500 mb-1.5 px-1">
          Project Workspace
        </label>
        <select
          :value="currentSlug ?? ''"
          class="w-full rounded-md border border-slate-700/80 bg-slate-900/90 px-2.5 py-1.5 text-xs text-slate-200 focus:border-indigo-500 focus:outline-none"
          @change="switchProject(($event.target as HTMLSelectElement).value)"
        >
          <option value="">All Projects</option>
          <option v-for="p in projectsStore.projects" :key="p.id" :value="p.slug">
            {{ p.name }} ({{ p.slug }})
          </option>
        </select>
      </div>

      <!-- Main Navigation -->
      <nav class="flex-1 overflow-y-auto px-3 py-2 space-y-5">
        <div class="space-y-0.5">
          <RouterLink
            to="/dashboard"
            class="flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-sm transition-colors"
            :class="
              route.name === 'dashboard'
                ? 'bg-indigo-500/15 text-indigo-300 font-medium'
                : 'text-slate-400 hover:bg-slate-800/60 hover:text-slate-200'
            "
          >
            <LayoutDashboard class="w-4 h-4" />
            Dashboard
          </RouterLink>
          <RouterLink
            to="/projects"
            class="flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-sm transition-colors"
            :class="
              route.name === 'projects'
                ? 'bg-indigo-500/15 text-indigo-300 font-medium'
                : 'text-slate-400 hover:bg-slate-800/60 hover:text-slate-200'
            "
          >
            <FolderKanban class="w-4 h-4" />
            Projects
          </RouterLink>
        </div>

        <!-- Contextual Project Navigation -->
        <div v-if="currentSlug" class="space-y-1">
          <div class="px-2.5 flex items-center justify-between">
            <span class="text-[11px] font-semibold uppercase tracking-wider text-slate-500 truncate">
              {{ projectsStore.activeProject?.name ?? currentSlug }}
            </span>
            <span
              v-if="projectsStore.activeProject?.latestReleaseVersion"
              class="font-mono-code text-[10px] px-1.5 py-0.5 rounded bg-emerald-500/15 text-emerald-300 border border-emerald-500/20"
            >
              v{{ projectsStore.activeProject.latestReleaseVersion }}
            </span>
          </div>
          <div class="space-y-0.5 pt-0.5">
            <RouterLink
              v-for="item in projectNav"
              :key="item.to"
              :to="item.to"
              class="flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-sm transition-colors"
              :class="
                route.path === item.to
                  ? 'bg-indigo-500/15 text-indigo-300 font-medium'
                  : 'text-slate-400 hover:bg-slate-800/60 hover:text-slate-200'
              "
            >
              <component :is="item.icon" class="w-4 h-4 shrink-0" />
              <span>{{ item.label }}</span>
            </RouterLink>
          </div>
        </div>

        <!-- System -->
        <div class="space-y-0.5 pt-2 border-t border-slate-800/70">
          <RouterLink
            to="/settings"
            class="flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-sm transition-colors"
            :class="
              route.name === 'settings'
                ? 'bg-indigo-500/15 text-indigo-300 font-medium'
                : 'text-slate-400 hover:bg-slate-800/60 hover:text-slate-200'
            "
          >
            <Settings class="w-4 h-4" />
            Settings
          </RouterLink>
          <a
            href="/api/docs"
            target="_blank"
            rel="noopener"
            class="flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-sm text-slate-400 hover:bg-slate-800/60 hover:text-slate-200 transition-colors"
          >
            <BookOpen class="w-4 h-4" />
            <span>OpenAPI Docs</span>
          </a>
        </div>
      </nav>

      <!-- User Footer -->
      <div class="p-3 border-t border-slate-800/80 flex items-center justify-between gap-2">
        <div class="min-w-0">
          <div class="text-xs font-medium text-slate-200 truncate">{{ auth.user?.name }}</div>
          <div class="text-[11px] text-slate-500 truncate">{{ auth.user?.email }}</div>
        </div>
        <button
          title="Sign out"
          class="p-1.5 rounded-md text-slate-400 hover:text-rose-300 hover:bg-slate-800/80 transition-colors"
          @click="handleLogout"
        >
          <LogOut class="w-4 h-4" />
        </button>
      </div>
    </aside>

    <!-- Main Area -->
    <div class="flex-1 min-w-0 flex flex-col">
      <!-- Breadcrumb Top Bar -->
      <header class="h-14 shrink-0 border-b border-slate-800/80 bg-[#0b101b]/80 backdrop-blur px-6 flex items-center justify-between">
        <div class="flex items-center gap-1.5 text-xs text-slate-400">
          <RouterLink to="/dashboard" class="hover:text-slate-200">LocaleHub</RouterLink>
          <template v-if="currentSlug">
            <ChevronRight class="w-3.5 h-3.5 text-slate-600" />
            <RouterLink :to="`/projects/${currentSlug}/overview`" class="hover:text-slate-200 font-mono-code">
              {{ currentSlug }}
            </RouterLink>
          </template>
          <ChevronRight class="w-3.5 h-3.5 text-slate-600" />
          <span class="text-slate-200 font-medium capitalize">
            {{ String(route.name ?? '').replace(/^project-/, '').replace(/-/g, ' ') }}
          </span>
        </div>

        <div class="flex items-center gap-3">
          <span
            v-if="projectsStore.activeProject && currentSlug"
            class="text-[11px] px-2 py-0.5 rounded-full border"
            :class="
              projectsStore.activeProject.isPublicDelivery
                ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300'
                : 'border-amber-500/30 bg-amber-500/10 text-amber-300'
            "
          >
            {{ projectsStore.activeProject.isPublicDelivery ? 'Public Delivery' : 'API Key Protected' }}
          </span>
          <span
            v-if="auth.isSuperAdmin"
            class="text-[11px] px-2 py-0.5 rounded bg-indigo-500/15 text-indigo-300 border border-indigo-500/30 font-medium"
          >
            Super Admin
          </span>
        </div>
      </header>

      <main class="flex-1 overflow-y-auto p-6">
        <RouterView />
      </main>
    </div>
  </div>
</template>
