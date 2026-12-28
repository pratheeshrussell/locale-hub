<script setup lang="ts">
import { useToastStore } from '@/stores/toast'
import { CheckCircle2, AlertCircle, Info, X } from '@lucide/vue'

const toast = useToastStore()
</script>

<template>
  <div class="fixed bottom-4 right-4 z-50 flex flex-col gap-2 max-w-sm w-full pointer-events-none">
    <div
      v-for="item in toast.items"
      :key="item.id"
      class="pointer-events-auto flex items-start gap-2.5 rounded-lg border px-3.5 py-2.5 text-sm shadow-xl backdrop-blur"
      :class="{
        'border-emerald-500/30 bg-slate-900/95 text-emerald-200': item.type === 'success',
        'border-rose-500/40 bg-slate-900/95 text-rose-200': item.type === 'error',
        'border-indigo-500/30 bg-slate-900/95 text-slate-200': item.type === 'info',
      }"
    >
      <CheckCircle2 v-if="item.type === 'success'" class="w-4 h-4 mt-0.5 text-emerald-400 shrink-0" />
      <AlertCircle v-else-if="item.type === 'error'" class="w-4 h-4 mt-0.5 text-rose-400 shrink-0" />
      <Info v-else class="w-4 h-4 mt-0.5 text-indigo-400 shrink-0" />
      <span class="flex-1 leading-snug">{{ item.text }}</span>
      <button
        class="text-slate-400 hover:text-slate-200 transition-colors"
        @click="toast.dismiss(item.id)"
      >
        <X class="w-4 h-4" />
      </button>
    </div>
  </div>
</template>
