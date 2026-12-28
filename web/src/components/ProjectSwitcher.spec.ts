import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import ProjectSwitcher from './ProjectSwitcher.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const hoursAgo = (hours: number) => new Date(Date.now() - hours * 3_600_000).toISOString()
const project = (slug: string, name: string, extra: object = {}) => ({ slug, name, repository: `https://github.com/example/${slug}`, defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z', ...extra })

const payments = project('acme-payments', 'Acme payments', { counts: { lastRun: { status: 'read', receivedAt: hoursAgo(2), number: 4 }, open: { count: 5, filter: '' }, undecided: { count: 3, filter: '' } } })
const web = project('acme-web', 'Acme web', { counts: { lastRun: { status: 'stored-unread', receivedAt: hoursAgo(30), number: 2 }, open: { count: 0, filter: '' }, undecided: { count: 0, filter: '' } } })
const docs = project('acme-docs', 'Acme docs')
const legacy = project('acme-legacy', 'Acme legacy', { archivedAt: '2026-11-01T10:00:00Z' })

const page = { render: () => null }
const mounted: VueWrapper[] = []

async function switcher(path = '/projects/acme-payments/findings', extraRoutes: string[] = []) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'overview', component: page },
      { path: '/projects/:project/upload', name: 'upload', component: page },
      { path: '/projects/:project/findings', name: 'queue', component: page },
      { path: '/projects/:project/findings/:finding(\\d+)', name: 'finding', component: page },
      { path: '/projects/:project/runs', name: 'runs', component: page },
      { path: '/projects/:project/runs/:run(\\d+)', name: 'run', component: page },
      { path: '/projects/:project/device', name: 'device', component: page },
      { path: '/projects/:project', name: 'dashboard', component: page },
      ...extraRoutes.map(name => ({ path: `/${name}`, name, component: page })),
    ],
  })
  await router.push(path)
  const wrapper = mount(ProjectSwitcher, { attachTo: document.body, global: { plugins: [router] } })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}

const trigger = (wrapper: VueWrapper) => wrapper.find('button[aria-haspopup]')

async function open(wrapper: VueWrapper) {
  await trigger(wrapper).trigger('click')
  await flushPromises()
}

const options = () => [...document.body.querySelectorAll('[role="option"]')]
const names = () => options().map(option => option.querySelector('span span')?.textContent)

async function typeIn(text: string) {
  const input = document.body.querySelector<HTMLInputElement>('input')!
  input.value = text
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await flushPromises()
}

beforeEach(() => {
  useProjects().reset()
  useProjects().list.value = [payments, web, docs, legacy] as never
})

afterEach(() => {
  useSession().reset()
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
})

describe('projectSwitcher', () => {
  it('shows the name of the current project alone, its sub line left to the list', async () => {
    const { wrapper } = await switcher()

    expect(trigger(wrapper).text()).toBe('Acme payments')
  })

  it('is named by what it shows, never by a label of its own, and opens a popup', async () => {
    const { wrapper } = await switcher()

    expect(trigger(wrapper).attributes('aria-label')).toBeUndefined()
    expect(trigger(wrapper).attributes('aria-haspopup')).toBe('dialog')
    expect(trigger(wrapper).attributes('aria-expanded')).toBe('false')

    await open(wrapper)

    expect(trigger(wrapper).attributes('aria-expanded')).toBe('true')
    expect(document.body.querySelector('[role="dialog"]')?.getAttribute('aria-label')).toBe('Choose a project')
  })

  it('keeps the list to the projects: the search before it and the links after it are outside the listbox', async () => {
    const { wrapper } = await switcher('/projects/acme-payments/findings', ['projects'])
    await open(wrapper)

    const list = document.body.querySelector('[role="listbox"]')!
    const search = document.body.querySelector('input')!
    const link = document.body.querySelector('a')!
    expect([...list.children].map(child => child.getAttribute('role'))).toEqual(['group', 'group'])
    expect(list.contains(search)).toBe(false)
    expect(list.contains(link)).toBe(false)
    expect(search.getAttribute('role')).toBe('combobox')
    expect(search.getAttribute('aria-controls')).toBe(list.id)
    expect(search.compareDocumentPosition(list) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(list.compareDocumentPosition(link) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('shows the project in the address', async () => {
    const { wrapper } = await switcher('/projects/acme-docs/runs')

    expect(trigger(wrapper).text()).toBe('Acme docs')
  })

  it('names no other project for one the address names that the list does not hold', async () => {
    useProjects().remember('acme-web')

    const { wrapper } = await switcher('/projects/acme-nope/runs')

    expect(trigger(wrapper).text()).toBe('Choose a project')
  })

  it('invites a choice while the list holds projects and none is current, and says there is none while it holds none', async () => {
    const { wrapper } = await switcher('/projects/acme-nope')
    expect(trigger(wrapper).text()).toBe('Choose a project')

    useProjects().list.value = []
    await flushPromises()

    expect(trigger(wrapper).text()).toBe('No project yet')
  })

  it('draws a name that holds a hidden character as its labels', async () => {
    useProjects().list.value = [project('acme', `Ac${String.fromCharCode(0x202E)}me`)] as never

    const { wrapper } = await switcher('/projects/acme/runs')

    expect(trigger(wrapper).text()).toBe('Ac<U+202E>me')
  })

  it('shows the whole name in a tooltip when the bar cuts it short, as its labels, and none while the name fits', async () => {
    useProjects().list.value = [project('acme', `Ac${String.fromCharCode(0x202E)}me`)] as never
    const { wrapper } = await switcher('/projects/acme/runs')
    const tip = () => document.body.querySelector('[data-slot="tooltip-content"]')

    await trigger(wrapper).trigger('focus')
    await flushPromises()
    expect(tip()).toBeNull()

    // happy-dom lays nothing out: the widths say the name is cut.
    Object.defineProperty(trigger(wrapper).element, 'scrollWidth', { configurable: true, value: 500 })
    Object.defineProperty(trigger(wrapper).element, 'clientWidth', { configurable: true, value: 100 })
    await trigger(wrapper).trigger('blur')
    await trigger(wrapper).trigger('focus')
    await flushPromises()

    expect(tip()?.textContent).toContain('Ac<U+202E>me')
    expect(tip()?.textContent).not.toContain(String.fromCharCode(0x202E))

    await open(wrapper)

    expect(tip()).toBeNull()
  })

  it('lists the projects with the current one checked, and the archived ones under their own heading', async () => {
    const { wrapper } = await switcher()

    await open(wrapper)

    expect(names()).toEqual(['Acme payments', 'Acme web', 'Acme docs', 'Acme legacy'])
    expect(options().map(option => option.textContent)).toEqual([
      'Acme paymentsmain · 2h ago',
      'Acme webmain · stored, not read',
      'Acme docsawaiting first run',
      'Acme legacyarchived',
    ])
    expect(options().map(option => option.getAttribute('aria-selected'))).toEqual(['true', 'false', 'false', 'false'])
    const groups = [...document.body.querySelectorAll('[role="group"]')]
    expect(groups.map(group => [...group.querySelectorAll('[role="option"]')].length)).toEqual([3, 1])
    expect(groups[1]!.textContent).toContain('Archived')
    expect(groups[0]!.textContent).not.toContain('Archived')
  })

  it('searches by name and by slug', async () => {
    const { wrapper } = await switcher()
    await open(wrapper)
    expect(document.body.querySelector('input')!.getAttribute('placeholder')).toBe('Search projects')

    await typeIn('web')
    expect(names()).toEqual(['Acme web'])

    await typeIn('ACME-PAY')
    expect(names()).toEqual(['Acme payments'])

    await typeIn('legacy')
    expect(names()).toEqual(['Acme legacy'])
    expect(document.body.textContent).toContain('Archived')
  })

  it('says no project matches when the search holds none', async () => {
    const { wrapper } = await switcher()
    await open(wrapper)

    await typeIn('zzz')

    expect(options()).toEqual([])
    expect(document.body.querySelector('[role="listbox"]')).toBeNull()
    expect(document.body.querySelector('input')!.getAttribute('aria-controls')).toBeNull()
    expect(document.body.textContent).toContain('No project matches.')
  })

  it('ends with All projects only when the router has the projects page', async () => {
    const without = await switcher()
    await open(without.wrapper)
    expect(document.body.textContent).not.toContain('All projects')
    without.wrapper.unmount()
    document.body.replaceChildren()

    const { wrapper } = await switcher('/projects/acme-payments/findings', ['projects'])
    await open(wrapper)

    const link = [...document.body.querySelectorAll('a')].find(anchor => anchor.textContent?.trim() === 'All projects')!
    expect(link.getAttribute('href')).toBe('/projects')
  })

  const person = (permissions: string[]) => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role: 'admin', permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })

  it('offers an admin Add a project, which opens the dialog on the projects page, and anyone else nothing of the kind', async () => {
    useSession().me.value = person(['projects.read', 'projects.manage'])
    const admin = await switcher('/projects/acme-payments/findings', ['projects'])
    await open(admin.wrapper)

    const link = [...document.body.querySelectorAll('a')].find(anchor => anchor.textContent?.trim() === 'Add a project')!
    expect(link.getAttribute('href')).toBe('/projects#add-project')
    expect([...document.body.querySelectorAll('a')].map(anchor => anchor.textContent?.trim())).toEqual(['All projects', 'Add a project'])
    admin.wrapper.unmount()
    document.body.replaceChildren()

    useSession().me.value = person(['projects.read'])
    const viewer = await switcher('/projects/acme-payments/findings', ['projects'])
    await open(viewer.wrapper)

    expect([...document.body.querySelectorAll('a')].map(anchor => anchor.textContent?.trim())).toEqual(['All projects'])
  })

  it('closes after Add a project, and goes to the projects page with the hash that opens the dialog', async () => {
    useSession().me.value = person(['projects.read', 'projects.manage'])
    const { wrapper, router } = await switcher('/projects/acme-payments/findings', ['projects'])
    await open(wrapper)

    ;[...document.body.querySelectorAll('a')].find(anchor => anchor.textContent?.trim() === 'Add a project')!.click()
    await flushPromises()

    expect(router.currentRoute.value.fullPath).toBe('/projects#add-project')
    expect(options()).toEqual([])
  })

  it.each([
    ['/projects/acme-payments', 'dashboard', '/projects/acme-web'],
    ['/projects/acme-payments/findings', 'queue', '/projects/acme-web/findings'],
    ['/projects/acme-payments/findings/12', 'finding', '/projects/acme-web/findings'],
    ['/projects/acme-payments/runs', 'runs', '/projects/acme-web/runs'],
    ['/projects/acme-payments/runs/3', 'run', '/projects/acme-web/runs'],
    ['/projects/acme-payments/upload', 'upload', '/projects/acme-web/upload'],
    ['/projects/acme-payments/device', 'device', '/projects/acme-web'],
  ])('goes from %s (%s) to the same page of the project chosen, and keeps the choice', async (from, _name, to) => {
    const { wrapper, router } = await switcher(from)
    await open(wrapper)

    options()[1]!.dispatchEvent(new Event('click', { bubbles: true }))
    await flushPromises()

    expect(router.currentRoute.value.path).toBe(to)
    expect(localStorage.getItem('qp-project')).toBe('acme-web')
  })

  it('closes after a choice', async () => {
    const { wrapper } = await switcher()
    await open(wrapper)

    options()[1]!.dispatchEvent(new Event('click', { bubbles: true }))
    await flushPromises()

    expect(options()).toEqual([])
  })

  it('closes after a click on the project that is checked already, and keeps it chosen', async () => {
    const { wrapper, router } = await switcher('/projects/acme-payments/findings')
    await open(wrapper)

    options()[0]!.dispatchEvent(new Event('click', { bubbles: true }))
    await flushPromises()

    expect(options()).toEqual([])
    expect(localStorage.getItem('qp-project')).toBe('acme-payments')
    expect(router.currentRoute.value.path).toBe('/projects/acme-payments/findings')
  })

  it('closes on Enter at once after it opens: the search holds the focus and names the current project as highlighted', async () => {
    const { wrapper } = await switcher('/projects/acme-payments/findings')
    await open(wrapper)
    const search = document.body.querySelector<HTMLInputElement>('input')!
    expect(document.activeElement).toBe(search)
    expect(document.getElementById(search.getAttribute('aria-activedescendant')!)?.textContent).toContain('Acme payments')

    search.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }))
    await flushPromises()

    expect(options()).toEqual([])
    expect(localStorage.getItem('qp-project')).toBe('acme-payments')
  })

  describe('when the projects did not load', () => {
    let asked: string[]

    beforeEach(() => {
      useProjects().list.value = null
      useProjects().failure.value = 'Something went wrong on the platform\'s side.'
      asked = []
      platform.current = async (request) => {
        asked.push(request.url)
        return new Response(JSON.stringify([payments]), { headers: { 'content-type': 'application/json' } })
      }
    })

    it('says so with the problem\'s title and a Reload that asks again', async () => {
      const { wrapper } = await switcher()

      expect(wrapper.text()).toContain('Projects did not load: Something went wrong on the platform\'s side. Reload to try again.')
      expect(wrapper.find('[role="combobox"]').exists()).toBe(false)

      await wrapper.findAll('button').find(button => button.text() === 'Reload')!.trigger('click')
      await flushPromises()

      expect(asked).toHaveLength(1)
      expect(useProjects().failure.value).toBeNull()
      expect(useProjects().list.value).toEqual([payments])
    })

    it('draws the title as the text it is', async () => {
      useProjects().failure.value = `Something${String.fromCharCode(0x202E)} went wrong.`

      const { wrapper } = await switcher()

      expect(wrapper.text()).toContain('Projects did not load: Something<U+202E> went wrong. Reload to try again.')
    })
  })

  it('draws a placeholder in the trigger, and opens nothing, while the list loads', async () => {
    useProjects().list.value = null

    const { wrapper } = await switcher()

    expect(wrapper.text()).toBe('')
    expect(trigger(wrapper).attributes('disabled')).toBeDefined()
  })
})
