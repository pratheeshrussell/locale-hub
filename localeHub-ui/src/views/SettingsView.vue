<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { KeyRound, Users, Activity, UserPlus, Trash2 } from '@lucide/vue'
import { auditApi, authApi, usersApi } from '@/api/localehub'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import { ApiError } from '@/api/client'
import type { AuditLog, User } from '@/types/api'
import { formatDateTime } from '@/utils/format'

const auth = useAuthStore()
const toast = useToastStore()

// Password change
const currentPassword = ref('')
const newPassword = ref('')
const savingPw = ref(false)

// Super-admin users & global audit
const users = ref<User[]>([])
const audits = ref<AuditLog[]>([])
const newEmail = ref('')
const newName = ref('')
const newUserPassword = ref('')
const newRole = ref<'user' | 'super_admin'>('user')

async function loadAdminData() {
  if (!auth.isSuperAdmin) return
  const [uRes, aRes] = await Promise.all([usersApi.list(), auditApi.listGlobal(1, 30)])
  users.value = uRes.items
  audits.value = aRes.items
}

onMounted(() => {
  loadAdminData().catch(() => {})
})

async function handleChangePassword() {
  savingPw.value = true
  try {
    await authApi.changePassword({
      currentPassword: currentPassword.value,
      newPassword: newPassword.value,
    })
    currentPassword.value = ''
    newPassword.value = ''
    toast.success('Password updated')
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to change password')
  } finally {
    savingPw.value = false
  }
}

async function handleCreateUser() {
  try {
    await usersApi.create({
      email: newEmail.value,
      name: newName.value,
      password: newUserPassword.value,
      globalRole: newRole.value,
    })
    newEmail.value = ''
    newName.value = ''
    newUserPassword.value = ''
    newRole.value = 'user'
    toast.success('User created')
    await loadAdminData()
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Failed to create user')
  }
}

async function handleToggleActive(u: User) {
  try {
    await usersApi.update(u.id, {
      name: u.name,
      globalRole: u.globalRole,
      isActive: !u.isActive,
    })
    toast.success(`${u.email} ${u.isActive ? 'deactivated' : 'activated'}`)
    await loadAdminData()
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Update failed')
  }
}

async function handleDeleteUser(u: User) {
  if (!confirm(`Permanently delete user "${u.email}"?`)) return
  try {
    await usersApi.delete(u.id)
    toast.success(`Deleted ${u.email}`)
    await loadAdminData()
  } catch (err) {
    toast.error(err instanceof ApiError ? err.message : 'Delete failed')
  }
}
</script>

<template>
  <div class="max-w-5xl mx-auto space-y-6">
    <div>
      <h1 class="text-xl font-semibold text-white">Settings</h1>
      <p class="text-sm text-slate-400">Account security, user directory, and system audit trail</p>
    </div>

    <!-- Change Password -->
    <form class="rounded-lg border border-slate-800 bg-[#0e1422] p-5 space-y-4 max-w-lg" @submit.prevent="handleChangePassword">
      <div class="flex items-center gap-2">
        <KeyRound class="w-4 h-4 text-indigo-400" />
        <h2 class="text-sm font-semibold text-white">Change Password</h2>
      </div>
      <div>
        <label class="block text-xs text-slate-400 mb-1">Current Password</label>
        <input
          v-model="currentPassword"
          type="password"
          required
          class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white"
        />
      </div>
      <div>
        <label class="block text-xs text-slate-400 mb-1">New Password (min 8 characters)</label>
        <input
          v-model="newPassword"
          type="password"
          required
          minlength="8"
          class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-white"
        />
      </div>
      <button
        type="submit"
        :disabled="savingPw"
        class="rounded-md bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50 px-4 py-1.5 text-xs font-medium text-white"
      >
        {{ savingPw ? 'Updating...' : 'Update Password' }}
      </button>
    </form>

    <!-- Super Admin User Management -->
    <div v-if="auth.isSuperAdmin" class="rounded-lg border border-slate-800 bg-[#0e1422] p-5 space-y-4">
      <div class="flex items-center gap-2">
        <Users class="w-4 h-4 text-indigo-400" />
        <h2 class="text-sm font-semibold text-white">User Management</h2>
      </div>

      <form class="grid grid-cols-1 sm:grid-cols-5 gap-2" @submit.prevent="handleCreateUser">
        <input
          v-model="newName"
          required
          placeholder="Name"
          class="rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white"
        />
        <input
          v-model="newEmail"
          type="email"
          required
          placeholder="Email"
          class="rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white"
        />
        <input
          v-model="newUserPassword"
          type="password"
          required
          minlength="8"
          placeholder="Initial Password"
          class="rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white"
        />
        <select v-model="newRole" class="rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-white">
          <option value="user">User</option>
          <option value="super_admin">Super Admin</option>
        </select>
        <button
          type="submit"
          class="inline-flex items-center justify-center gap-1 rounded-md bg-indigo-600 hover:bg-indigo-500 px-3 py-1.5 text-xs font-medium text-white"
        >
          <UserPlus class="w-3.5 h-3.5" />
          Add User
        </button>
      </form>

      <div class="border border-slate-800 rounded-md overflow-hidden">
        <table class="w-full text-left text-xs">
          <thead class="bg-slate-900/70 border-b border-slate-800 text-slate-400">
            <tr>
              <th class="px-3 py-2 font-medium">User</th>
              <th class="px-3 py-2 font-medium">Role</th>
              <th class="px-3 py-2 font-medium">Status</th>
              <th class="px-3 py-2 font-medium text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-800/70">
            <tr v-for="u in users" :key="u.id">
              <td class="px-3 py-2.5">
                <div class="text-slate-200 font-medium">{{ u.name }}</div>
                <div class="text-slate-500">{{ u.email }}</div>
              </td>
              <td class="px-3 py-2.5 font-mono-code text-slate-300">{{ u.globalRole }}</td>
              <td class="px-3 py-2.5">
                <span
                  class="px-2 py-0.5 rounded text-[10px]"
                  :class="u.isActive ? 'bg-emerald-500/15 text-emerald-300' : 'bg-rose-500/15 text-rose-300'"
                >
                  {{ u.isActive ? 'Active' : 'Disabled' }}
                </span>
              </td>
              <td class="px-3 py-2.5 text-right space-x-2">
                <button
                  v-if="u.id !== auth.user?.id"
                  class="rounded border border-slate-700 px-2 py-0.5 text-slate-300 hover:bg-slate-800"
                  @click="handleToggleActive(u)"
                >
                  {{ u.isActive ? 'Disable' : 'Enable' }}
                </button>
                <button
                  v-if="u.id !== auth.user?.id"
                  class="p-1 text-slate-500 hover:text-rose-400 align-middle"
                  @click="handleDeleteUser(u)"
                >
                  <Trash2 class="w-3.5 h-3.5 inline" />
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Super Admin Global Audit Log -->
    <div v-if="auth.isSuperAdmin" class="rounded-lg border border-slate-800 bg-[#0e1422] overflow-hidden">
      <div class="px-4 py-3 border-b border-slate-800 flex items-center gap-2">
        <Activity class="w-4 h-4 text-indigo-400" />
        <h2 class="text-sm font-semibold text-white">System Audit Log</h2>
      </div>
      <div class="divide-y divide-slate-800/70">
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
