import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { SidebarProvider } from '~/components/ui/sidebar'
import SidebarToggle from './SidebarToggle.vue'

const screen = vi.hoisted(() => ({ narrow: false }))

vi.mock('@vueuse/core', async (original) => {
  const module = await original<typeof import('@vueuse/core')>()
  return { ...module, useMediaQuery: () => ref(screen.narrow) }
})

const toggle = () => mount(defineComponent({ render: () => h(SidebarProvider, null, { default: () => h(SidebarToggle) }) })).find('button')

beforeEach(() => {
  screen.narrow = false
})

afterEach(() => {
  document.body.replaceChildren()
})

describe('sidebarToggle', () => {
  it('names what its next press does on a wide screen, and says whether the sidebar is shown', async () => {
    const button = toggle()
    expect(button.attributes('aria-label')).toBe('Hide the sidebar')
    expect(button.attributes('aria-expanded')).toBe('true')

    await button.trigger('click')

    expect(button.attributes('aria-label')).toBe('Show the sidebar')
    expect(button.attributes('aria-expanded')).toBe('false')
  })

  it('opens the menu on a narrow screen', async () => {
    screen.narrow = true
    const button = toggle()
    expect(button.attributes('aria-label')).toBe('Open the menu')
    expect(button.attributes('aria-expanded')).toBe('false')

    await button.trigger('click')

    expect(button.attributes('aria-expanded')).toBe('true')
    expect(localStorage.getItem('qp-sidebar')).toBeNull()
  })

  it('draws a different icon on a narrow screen, hidden from a screen reader', () => {
    const wide = toggle().find('svg')
    screen.narrow = true
    const narrow = toggle().find('svg')

    expect(wide.attributes('aria-hidden')).toBe('true')
    expect(narrow.attributes('aria-hidden')).toBe('true')
    expect(wide.classes().join(' ')).not.toBe(narrow.classes().join(' '))
  })
})
