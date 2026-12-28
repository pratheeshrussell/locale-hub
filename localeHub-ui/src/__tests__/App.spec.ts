import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ToastContainer from '@/components/ToastContainer.vue'
import { useToastStore } from '@/stores/toast'

describe('ToastContainer', () => {
  it('renders and dismisses toast messages', async () => {
    const pinia = createPinia()
    setActivePinia(pinia)
    const toast = useToastStore()

    const wrapper = mount(ToastContainer, {
      global: { plugins: [pinia] },
    })

    toast.success('Published release v1')
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).toContain('Published release v1')

    await wrapper.find('button').trigger('click')
    expect(wrapper.text()).not.toContain('Published release v1')
  })
})
