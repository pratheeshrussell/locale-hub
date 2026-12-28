<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { Globe2, ShieldCheck } from '@lucide/vue'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import { ApiError } from '@/api/client'

const router = useRouter()
const auth = useAuthStore()
const toast = useToastStore()

const name = ref('Admin')
const email = ref('')
const password = ref('')
const confirmPassword = ref('')
const submitting = ref(false)
const errorMsg = ref('')

async function handleSubmit() {
  errorMsg.value = ''
  if (password.value !== confirmPassword.value) {
    errorMsg.value = 'Passwords do not match'
    return
  }
  submitting.value = true
  try {
    await auth.setup(email.value, name.value, password.value)
    toast.success('Initial administrator created')
    router.push('/dashboard')
  } catch (err) {
    errorMsg.value = err instanceof ApiError ? err.message : 'Setup failed'
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="min-h-screen flex items-center justify-center bg-[#090d16] p-4">
    <div class="w-full max-w-md rounded-xl border border-slate-800 bg-[#0e1422] p-7 shadow-2xl">
      <div class="flex items-center gap-3 mb-6">
        <div class="w-10 h-10 rounded-lg bg-indigo-500/15 border border-indigo-400/30 flex items-center justify-center text-indigo-400">
          <Globe2 class="w-5 h-5" />
        </div>
        <div>
          <h1 class="text-lg font-semibold text-white">Initialize LocaleHub</h1>
          <p class="text-xs text-slate-400">Create the initial super administrator account</p>
        </div>
      </div>

      <form class="space-y-4" @submit.prevent="handleSubmit">
        <div v-if="errorMsg" class="rounded-md border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
          {{ errorMsg }}
        </div>

        <div>
          <label class="block text-xs font-medium text-slate-300 mb-1">Full Name</label>
          <input
            v-model="name"
            type="text"
            required
            class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white focus:border-indigo-500 focus:outline-none"
          />
        </div>

        <div>
          <label class="block text-xs font-medium text-slate-300 mb-1">Admin Email</label>
          <input
            v-model="email"
            type="email"
            required
            placeholder="admin@company.com"
            class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white focus:border-indigo-500 focus:outline-none"
          />
        </div>

        <div>
          <label class="block text-xs font-medium text-slate-300 mb-1">Password (min 8 characters)</label>
          <input
            v-model="password"
            type="password"
            required
            minlength="8"
            class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white focus:border-indigo-500 focus:outline-none"
          />
        </div>

        <div>
          <label class="block text-xs font-medium text-slate-300 mb-1">Confirm Password</label>
          <input
            v-model="confirmPassword"
            type="password"
            required
            minlength="8"
            class="w-full rounded-md border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white focus:border-indigo-500 focus:outline-none"
          />
        </div>

        <button
          type="submit"
          :disabled="submitting"
          class="w-full flex items-center justify-center gap-2 rounded-md bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50 px-4 py-2 text-sm font-medium text-white transition-colors"
        >
          <ShieldCheck class="w-4 h-4" />
          {{ submitting ? 'Creating account...' : 'Create Super Admin' }}
        </button>
      </form>
    </div>
  </div>
</template>
