import type { VueWrapper } from '@vue/test-utils'
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { h, nextTick } from 'vue'
import KeysDialog from '~/components/KeysDialog.vue'
import { Select } from '~/components/ui/select'
import { Toast } from '~/components/ui/toast'
import DefaultLayout from './DefaultLayout.vue'

const mounted: VueWrapper[] = []

function layout() {
  const wrapper = mount(DefaultLayout, { slots: { default: () => h('p', 'the page') }, attachTo: document.body })
  mounted.push(wrapper)
  return wrapper
}

function press(key: string, target: EventTarget = document.body): void {
  target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
}

afterEach(() => {
  vi.restoreAllMocks()
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
  delete document.documentElement.dataset.theme
  delete document.documentElement.dataset.contrast
})

describe('defaultLayout', () => {
  it('frames the page with the platform\'s name, the role and the two controls', () => {
    const wrapper = layout()

    expect(wrapper.find('header').text()).toContain('quorum-platform')
    expect(wrapper.find('header').text()).toContain('not signed in')
    expect(wrapper.find('main').text()).toBe('the page')
    const selects = wrapper.findAllComponents(Select)
    expect(selects.map(s => [s.props('label'), s.props('modelValue'), s.props('options')])).toEqual([
      ['Theme', 'system', ['system', 'light', 'dark']],
      ['Contrast', 'standard', ['standard', 'more']],
    ])
    expect(wrapper.findAll('[role="combobox"]').map(c => c.attributes('aria-label'))).toEqual(['Theme: system', 'Contrast: standard'])
  })

  it('sets the theme and the contrast on a choice, and says so in a toast', async () => {
    const wrapper = layout()
    const [theme, contrast] = wrapper.findAllComponents(Select)
    expect(wrapper.findComponent(Toast).props('open')).toBe(false)

    theme!.vm.$emit('update:modelValue', 'dark')
    await nextTick()

    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(localStorage.getItem('qp-theme')).toBe('dark')
    expect(wrapper.findComponent(Toast).props()).toMatchObject({ open: true, text: 'Theme is now dark.' })
    expect(wrapper.findAll('[role="combobox"]')[0]!.attributes('aria-label')).toBe('Theme: dark')

    contrast!.vm.$emit('update:modelValue', 'more')
    await nextTick()

    expect(document.documentElement.dataset.contrast).toBe('more')
    expect(localStorage.getItem('qp-contrast')).toBe('more')
    expect(wrapper.findComponent(Toast).props('text')).toBe('Contrast is now more.')
  })

  it('opens the keys on ? and from its button, and never while typing', async () => {
    const wrapper = layout()
    const dialog = () => wrapper.findComponent(KeysDialog).props('open')
    expect(dialog()).toBe(false)

    const field = document.createElement('input')
    document.body.append(field)
    press('?', field)
    await nextTick()
    expect(dialog()).toBe(false)

    press('?')
    await nextTick()
    expect(dialog()).toBe(true)

    wrapper.findComponent(KeysDialog).vm.$emit('update:open', false)
    await nextTick()
    expect(dialog()).toBe(false)

    await wrapper.find('button[aria-keyshortcuts="?"]').trigger('click')
    expect(dialog()).toBe(true)
  })

  it('removes the key listeners it added to the window once it is gone', () => {
    const added = vi.spyOn(window, 'addEventListener')
    const removed = vi.spyOn(window, 'removeEventListener')
    const keydowns = (spy: typeof added) => spy.mock.calls.filter(([type]) => type === 'keydown').map(([, listener]) => listener)

    // Not through layout(): this one unmounts itself.
    const wrapper = mount(DefaultLayout, { slots: { default: () => h('p', 'the page') }, attachTo: document.body })
    const listening = keydowns(added)
    expect(listening.length).toBeGreaterThan(0)
    wrapper.unmount()

    for (const listener of listening) {
      expect(keydowns(removed)).toContain(listener)
    }
  })
})
