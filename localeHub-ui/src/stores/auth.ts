import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { authApi } from '@/api/localehub'
import { registerAuthClearedHandler, setAccessToken } from '@/api/client'
import type { User } from '@/types/api'

export const useAuthStore = defineStore('auth', () => {
  const user = ref<User | null>(null)
  const needsSetup = ref(false)
  const initialized = ref(false)

  const isAuthenticated = computed(() => user.value !== null)
  const isSuperAdmin = computed(() => user.value?.globalRole === 'super_admin')

  registerAuthClearedHandler(() => {
    user.value = null
  })

  async function init() {
    if (initialized.value) return
    try {
      const status = await authApi.setupStatus()
      needsSetup.value = status.needsSetup
      if (!status.needsSetup) {
        try {
          const refreshed = await authApi.refresh()
          setAccessToken(refreshed.accessToken)
          user.value = refreshed.user
        } catch {
          setAccessToken(null)
          user.value = null
        }
      }
    } catch {
      // Backend unreachable; leave unauthenticated
    } finally {
      initialized.value = true
    }
  }

  async function setup(email: string, name: string, password: string) {
    const res = await authApi.setup({ email, name, password })
    setAccessToken(res.accessToken)
    user.value = res.user
    needsSetup.value = false
    return res.user
  }

  async function login(email: string, password: string) {
    const res = await authApi.login({ email, password })
    setAccessToken(res.accessToken)
    user.value = res.user
    return res.user
  }

  async function logout() {
    try {
      await authApi.logout()
    } finally {
      setAccessToken(null)
      user.value = null
    }
  }

  return {
    user,
    needsSetup,
    initialized,
    isAuthenticated,
    isSuperAdmin,
    init,
    setup,
    login,
    logout,
  }
})
