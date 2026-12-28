import { defineStore } from 'pinia'
import { ref } from 'vue'

export interface ToastMessage {
  id: number
  type: 'success' | 'error' | 'info'
  text: string
}

export const useToastStore = defineStore('toast', () => {
  const items = ref<ToastMessage[]>([])
  let nextId = 1

  function push(type: ToastMessage['type'], text: string, durationMs = 4000) {
    const id = nextId++
    items.value.push({ id, type, text })
    if (durationMs > 0) {
      setTimeout(() => dismiss(id), durationMs)
    }
  }

  function dismiss(id: number) {
    items.value = items.value.filter((t) => t.id !== id)
  }

  return {
    items,
    success: (text: string) => push('success', text),
    error: (text: string) => push('error', text, 6000),
    info: (text: string) => push('info', text),
    dismiss,
  }
})
