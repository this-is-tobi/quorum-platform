import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { pagesAt } from '~/lib/nav'
import { createAppRouter } from '~/router'
import BarNav from './BarNav.vue'

const mounted: VueWrapper[] = []

// The app's routes without its guard, which asks the platform: a route is read where it lands.
const { routes } = createAppRouter(createMemoryHistory()).options

async function nav(path: string, props: { narrow?: boolean, undecided?: number } = {}) {
  const router = createRouter({ history: createMemoryHistory(), routes })
  await router.push(path)
  const wrapper = mount(BarNav, {
    props: { items: pagesAt(router.currentRoute.value, () => true, true), narrow: false, ...props },
    attachTo: document.body,
    global: { plugins: [router] },
  })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}

const menu = (wrapper: VueWrapper) => wrapper.find('button')
const popover = () => document.body.querySelector('[role="dialog"]')
const inPopover = () => [...document.body.querySelectorAll<HTMLElement>('[role="dialog"] a')]

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
})

describe('barNav', () => {
  it('draws the pages as words with no icon, in a nav named Main, with no button', async () => {
    const { wrapper } = await nav('/projects/acme-payments')

    expect(wrapper.find('nav').attributes('aria-label')).toBe('Main')
    expect(wrapper.findAll('nav a').map(link => link.text())).toEqual(['Dashboard', 'Findings', 'Runs', 'Blind labels', 'Upload', 'Settings'])
    expect(wrapper.find('svg').exists()).toBe(false)
    expect(wrapper.find('button').exists()).toBe(false)
  })

  it('links a project\'s pages to the project in the address, and the organization\'s to its own', async () => {
    const inside = await nav('/projects/acme-web/runs')

    expect(inside.wrapper.findAll('nav a').map(link => link.attributes('href'))).toEqual([
      '/projects/acme-web',
      '/projects/acme-web/findings',
      '/projects/acme-web/runs',
      '/projects/acme-web/labels',
      '/projects/acme-web/upload',
      '/projects/acme-web/settings',
    ])
    inside.wrapper.unmount()

    const outside = await nav('/')

    expect(outside.wrapper.findAll('nav a').map(link => link.attributes('href'))).toEqual(['/', '/projects', '/findings', '/settings/members', '/settings/teams', '/settings/platform', '/settings/audit'])
  })

  it.each([
    ['/projects/acme-payments', 'Dashboard'],
    ['/projects/acme-payments/findings', 'Findings'],
    ['/projects/acme-payments/findings/12', 'Findings'],
    ['/projects/acme-payments/runs/3', 'Runs'],
    ['/projects/acme-payments/settings/members', 'Settings'],
    ['/', 'Overview'],
    ['/projects', 'Projects'],
    ['/settings/teams/payments', 'Teams'],
    ['/settings/audit', 'Audit log'],
  ])('marks the item of %s as the current page, and no other', async (path, label) => {
    const { wrapper } = await nav(path)

    expect(wrapper.findAll('[aria-current="page"]').map(link => link.text())).toEqual([label])
  })

  it('fills the current item\'s pill, and tells it under forced colours by a system colour', async () => {
    const { wrapper } = await nav('/projects/acme-payments/runs')

    const [current, other] = [wrapper.find('[aria-current="page"]'), wrapper.find('nav a')]
    expect(current.classes()).toEqual(expect.arrayContaining(['bg-foreground', 'text-card', 'forced-colors:border-[Highlight]']))
    expect(other.classes()).toContain('forced-colors:border-[Canvas]')
    expect(other.classes()).not.toContain('bg-foreground')
  })

  it('says the figure beside Findings, and what it is to a screen reader alone', async () => {
    const { wrapper } = await nav('/projects/acme-payments', { undecided: 0 })

    const findings = wrapper.findAll('nav a')[1]!
    expect(findings.text()).toBe('Findings 0 undecided')
    expect(findings.find('.sr-only').element.textContent).toBe(' undecided')
  })

  describe('under 940 px', () => {
    it('keeps the pages behind a button named Menu, which opens them in a popover', async () => {
      const { wrapper } = await nav('/projects/acme-payments', { narrow: true })

      expect(wrapper.find('nav').exists()).toBe(false)
      expect(menu(wrapper).text()).toBe('Menu')
      expect(menu(wrapper).attributes('aria-expanded')).toBe('false')

      await menu(wrapper).trigger('click')
      await flushPromises()

      expect(menu(wrapper).attributes('aria-expanded')).toBe('true')
      expect(popover()!.querySelector('nav')!.getAttribute('aria-label')).toBe('Main')
      expect(inPopover().map(link => link.textContent?.trim())).toEqual(['Dashboard', 'Findings', 'Runs', 'Blind labels', 'Upload', 'Settings'])
    })

    it('closes on a page chosen', async () => {
      const { wrapper, router } = await nav('/projects/acme-payments', { narrow: true })
      await menu(wrapper).trigger('click')
      await flushPromises()

      inPopover()[2]!.click()
      await flushPromises()

      expect(router.currentRoute.value.path).toBe('/projects/acme-payments/runs')
      expect(popover()).toBeNull()
    })

    it('stays shut after the screen was widened past it and narrowed again', async () => {
      const { wrapper } = await nav('/projects/acme-payments', { narrow: true })
      await menu(wrapper).trigger('click')
      await flushPromises()

      await wrapper.setProps({ narrow: false })
      await wrapper.setProps({ narrow: true })
      await flushPromises()

      expect(popover()).toBeNull()
      expect(menu(wrapper).attributes('aria-expanded')).toBe('false')
    })

    it('closes on Escape, and gives the focus back to its button', async () => {
      const { wrapper } = await nav('/projects/acme-payments', { narrow: true })
      await menu(wrapper).trigger('click')
      await flushPromises()

      document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
      await flushPromises()

      expect(popover()).toBeNull()
      expect(document.activeElement).toBe(menu(wrapper).element)
    })
  })
})
