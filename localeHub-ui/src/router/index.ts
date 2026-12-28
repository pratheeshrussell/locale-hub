import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: '/setup',
      name: 'setup',
      component: () => import('@/views/SetupView.vue'),
      meta: { public: true },
    },
    {
      path: '/login',
      name: 'login',
      component: () => import('@/views/LoginView.vue'),
      meta: { public: true },
    },
    {
      path: '/',
      component: () => import('@/layouts/AppShell.vue'),
      redirect: '/dashboard',
      children: [
        {
          path: 'dashboard',
          name: 'dashboard',
          component: () => import('@/views/DashboardView.vue'),
        },
        {
          path: 'projects',
          name: 'projects',
          component: () => import('@/views/ProjectsView.vue'),
        },
        {
          path: 'projects/:slug',
          redirect: (to) => `/projects/${to.params.slug}/overview`,
        },
        {
          path: 'projects/:slug/overview',
          name: 'project-overview',
          component: () => import('@/views/ProjectOverviewView.vue'),
        },
        {
          path: 'projects/:slug/languages',
          name: 'project-languages',
          component: () => import('@/views/ProjectLanguagesView.vue'),
        },
        {
          path: 'projects/:slug/translations',
          name: 'project-translations',
          component: () => import('@/views/ProjectTranslationsView.vue'),
        },
        {
          path: 'projects/:slug/import-export',
          name: 'project-import-export',
          component: () => import('@/views/ProjectImportExportView.vue'),
        },
        {
          path: 'projects/:slug/releases',
          name: 'project-releases',
          component: () => import('@/views/ProjectReleasesView.vue'),
        },
        {
          path: 'projects/:slug/api-access',
          name: 'project-api-access',
          component: () => import('@/views/ProjectApiAccessView.vue'),
        },
        {
          path: 'settings',
          name: 'settings',
          component: () => import('@/views/SettingsView.vue'),
        },
      ],
    },
  ],
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  if (!auth.initialized) {
    await auth.init()
  }

  if (auth.needsSetup) {
    if (to.name !== 'setup') return { name: 'setup' }
    return true
  }

  if (to.name === 'setup') {
    return auth.isAuthenticated ? { name: 'dashboard' } : { name: 'login' }
  }

  if (to.meta.public) {
    if (auth.isAuthenticated) return { name: 'dashboard' }
    return true
  }

  if (!auth.isAuthenticated) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  return true
})

export default router
