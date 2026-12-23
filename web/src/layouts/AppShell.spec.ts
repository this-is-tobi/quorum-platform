import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { h, ref } from 'vue'
import { createMemoryHistory } from 'vue-router'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { createAppRouter } from '~/router'
import { fakePlatform, problem } from '~/test/platform'
import AppShell from './AppShell.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))
const screen = vi.hoisted(() => ({ narrow: false }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

// The sidebar is a sheet under 1,024 px: a spec turns the width, since happy-dom has no screen to measure.
vi.mock('@vueuse/core', async (original) => {
  const module = await original<typeof import('@vueuse/core')>()
  return { ...module, useMediaQuery: () => ref(screen.narrow) }
})

const config = { version: '0.2.0', mode: 'oidc', issuerHost: 'sso.example.com', quorum: { first: '0.18.0', last: '0.22.0' }, cspReportOnly: false }
const person = (role: string, name = 'Ada Lovelace') => ({ name, issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc', role, permissions: role === 'admin' ? ['projects.read', 'projects.manage', 'decisions.write'] : ['projects.read'], projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
function project(slug: string, name: string, undecided = 0) {
  return {
    slug,
    name,
    repository: `https://github.com/example/${slug}`,
    defaultBranch: 'main',
    createdAt: '2026-12-01T10:00:00Z',
    counts: { open: { count: undecided, filter: '' }, undecided: { count: undecided, filter: 'judgement:undecided' } },
  }
}

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

async function shell(path: string, role = 'admin', projects = 0) {
  fake.answer('GET /v1/me', { body: { ...person(role), ...(role === '' ? { permissions: [] } : {}), projects } })
  const router = createAppRouter(createMemoryHistory())
  await router.push(path)
  const wrapper = mount(AppShell, { slots: { default: () => h('p', 'the page') }, attachTo: document.body, global: { plugins: [router] } })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}

function groups(wrapper: VueWrapper) {
  return wrapper.findAll('[data-slot="sidebar-group"]').map(group => ({
    label: group.find('[data-slot="sidebar-group-label"]').text(),
    items: group.findAll('a').map(link => link.text()),
  }))
}

beforeEach(() => {
  screen.narrow = false
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/config', { body: config })
  fake.answer('GET /v1/projects', { body: [project('acme-payments', 'Acme payments', 12), project('acme-web', 'Acme web')] })
  useSession().reset()
  useProjects().reset()
  document.title = ''
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
  document.title = ''
})

describe('appShell', () => {
  it('starts with a link that skips to the page, which is the first stop of the tab order', async () => {
    const { wrapper } = await shell('/projects/acme-payments/findings')

    const first = wrapper.find('a, button, [tabindex="0"]')
    expect(first.text()).toBe('Skip to the page')
    expect(first.attributes('href')).toBe('#main')
    expect(wrapper.find('main#main').text()).toBe('the page')
  })

  it('moves the focus to the page when the skip link is followed, without leaving the address', async () => {
    const { wrapper, router } = await shell('/projects/acme-payments/findings')

    await wrapper.find('a[href="#main"]').trigger('click')

    expect(document.activeElement).toBe(wrapper.find('main#main').element)
    expect(router.currentRoute.value.hash).toBe('')
  })

  it('draws three groups for an admin: the organization\'s, the current project\'s and the administration', async () => {
    const { wrapper } = await shell('/projects/acme-payments/findings')

    expect(groups(wrapper)).toEqual([
      { label: 'Organization', items: ['Overview', 'Projects', 'Findings'] },
      { label: 'Acme payments', items: ['Dashboard', 'Findings12 undecided', 'Runs', 'Blind labels', 'Upload', 'Settings'] },
      { label: 'Administration', items: ['Members', 'Teams', 'Platform', 'Audit log'] },
    ])
  })

  it('draws the administration for an admin alone', async () => {
    const { wrapper } = await shell('/projects/acme-payments/findings', 'viewer')

    expect(groups(wrapper).map(group => group.label)).toEqual(['Organization', 'Acme payments'])
  })

  it('draws the page of the blind labels for who may label on the project, wherever their role comes from', async () => {
    const labelling = async () => groups((await shell('/projects/acme-payments/findings', 'viewer')).wrapper)[1]!.items.includes('Blind labels')

    expect(await labelling()).toBe(false)
    useSession().reset()
    useProjects().reset()
    fake.answer('GET /v1/projects', { body: [{ ...project('acme-payments', 'Acme payments'), role: 'triager', permissions: ['projects.read', 'decisions.write'] }] })
    expect(await labelling()).toBe(true)
  })

  it('draws the organization\'s pages and the project\'s for a person whose one role is on a project, and no administration', async () => {
    fake.answer('GET /v1/projects', { body: [{ ...project('acme-payments', 'Acme payments', 12), role: 'admin', permissions: ['projects.read', 'projects.manage', 'members.read'] }] })

    const { wrapper } = await shell('/projects/acme-payments/findings', '', 1)

    expect(groups(wrapper).map(group => group.label)).toEqual(['Organization', 'Acme payments'])
  })

  it('asks who is signed in again, and leaves for the no-role page, when the last project a person held is gone from the list', async () => {
    const { router } = await shell('/', '', 1)
    fake.answer('GET /v1/projects', { body: [] })
    fake.answer('GET /v1/me', { body: { ...person(''), permissions: [] } })

    await useProjects().refresh()

    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('no-role'))
  })

  it('names the project\'s group as its name is written, and upper-cases it by style alone', async () => {
    const { wrapper } = await shell('/projects/acme-payments/runs')

    const label = wrapper.findAll('[data-slot="sidebar-group-label"]')[1]!
    expect(label.text()).toBe('Acme payments')
    expect(label.classes()).toContain('uppercase')
  })

  it('draws a project name that holds a hidden character as its labels', async () => {
    fake.answer('GET /v1/projects', { body: [project('acme', `Ac${String.fromCharCode(0x202E)}me`)] })

    const { wrapper } = await shell('/projects/acme/runs')

    expect(wrapper.findAll('[data-slot="sidebar-group-label"]')[1]!.text()).toBe('Ac<U+202E>me')
    expect(document.title).toBe('Runs · Ac<U+202E>me · quorum-platform')
  })

  it('links the project\'s items to the project in the address, and the organization\'s to its pages', async () => {
    const { wrapper } = await shell('/projects/acme-web/runs')

    expect(wrapper.findAll('[data-slot="sidebar-group"] a').map(link => link.attributes('href'))).toEqual([
      '/',
      '/projects',
      '/findings',
      '/projects/acme-web',
      '/projects/acme-web/findings',
      '/projects/acme-web/runs',
      '/projects/acme-web/labels',
      '/projects/acme-web/upload',
      '/projects/acme-web/settings',
      '/settings/members',
      '/settings/teams',
      '/settings/platform',
      '/settings/audit',
    ])
  })

  it('draws no group of a project while there is none to name', async () => {
    fake.answer('GET /v1/projects', { body: [] })

    const { wrapper } = await shell('/settings/members')

    expect(groups(wrapper).map(group => group.label)).toEqual(['Organization', 'Administration'])
  })

  it.each([
    ['/projects/acme-payments', 'Dashboard'],
    ['/projects/acme-payments/findings', 'Findings12 undecided'],
    ['/projects/acme-payments/findings/12', 'Findings12 undecided'],
    ['/projects/acme-payments/runs', 'Runs'],
    ['/projects/acme-payments/runs/3', 'Runs'],
    ['/projects/acme-payments/upload', 'Upload'],
    ['/projects/acme-payments/settings', 'Settings'],
    ['/projects', 'Projects'],
    ['/settings/members', 'Members'],
    ['/settings/platform', 'Platform'],
    ['/settings/audit', 'Audit log'],
  ])('marks the item of %s as the current page', async (path, label) => {
    const { wrapper } = await shell(path)

    const current = wrapper.findAll('[data-slot="sidebar-group"] a[aria-current="page"]')
    expect(current.map(link => link.text())).toEqual([label])
  })

  it('says the undecided findings beside Findings, and says what they are to a screen reader alone', async () => {
    const { wrapper } = await shell('/projects/acme-payments/findings')

    const count = wrapper.findAll('[data-slot="sidebar-group"] a')[4]!.find('span:last-child')
    expect(count.text()).toBe('12 undecided')
    expect(count.find('.sr-only').text()).toBe('undecided')
  })

  it('reads the projects again, quietly, on each page it reaches, so that the counts of the sidebar follow', async () => {
    const { wrapper, router } = await shell('/projects/acme-payments/findings')
    const figure = () => wrapper.findAll('[data-slot="sidebar-group"] a')[4]!.find('span:last-child').text()
    expect(figure()).toBe('12 undecided')

    fake.answer('GET /v1/projects', { body: [project('acme-payments', 'Acme payments', 7), project('acme-web', 'Acme web')] })
    await router.push('/projects/acme-payments/runs')
    await flushPromises()

    expect(fake.made('GET /v1/projects')).toHaveLength(2)
    expect(figure()).toBe('7 undecided')
    expect(wrapper.find('[data-slot="sidebar-group"] [role="alert"]').exists()).toBe(false)
  })

  it('does not read the projects again for a change of the query alone', async () => {
    const { router } = await shell('/projects/acme-payments/findings')

    await router.push('/projects/acme-payments/findings?q=status%3Aopen')
    await flushPromises()

    expect(fake.made('GET /v1/projects')).toHaveLength(1)
  })

  it('says the quorum releases it reads at its foot, and its own version as its native title, which is no tab stop', async () => {
    const { wrapper } = await shell('/projects/acme-payments/findings')

    const foot = wrapper.find('[data-slot="sidebar-footer"]')
    expect(foot.text()).toBe('Reads quorum 0.18.0–0.22.x')
    expect(foot.find('p').attributes('title')).toBe('quorum-platform 0.2.0')
    expect(foot.find('[tabindex]').exists()).toBe(false)
    expect(foot.find('[data-shown-text]').text()).toBe('Reads quorum 0.18.0–0.22.x')
  })

  it('says at the sidebar\'s foot that later patches are read while the platform holds one release alone', async () => {
    fake.answer('GET /v1/config', { body: { ...config, quorum: { first: '0.18.0', last: '0.18.0' } } })

    const { wrapper } = await shell('/projects/acme-payments/findings')

    expect(wrapper.find('[data-slot="sidebar-footer"]').text()).toBe('Reads quorum 0.18.0–0.18.x')
  })

  it('names the brand link and the switcher by their words while the sidebar is collapsed to its icons', async () => {
    const { wrapper } = await shell('/projects/acme-payments/findings')

    const brand = wrapper.find('[data-slot="sidebar-header"] a')
    const switcherName = wrapper.findAll('[data-slot="sidebar"] [data-shown-text]').find(name => name.text() === 'Acme payments')
    const brandName = brand.findAll('span').find(span => span.text() === 'quorum-platform')
    expect(brandName?.classes()).toContain('group-data-[collapsible=icon]:sr-only')
    expect(brandName?.classes()).not.toContain('group-data-[collapsible=icon]:hidden')
    expect(switcherName?.element.parentElement?.classList.contains('group-data-[collapsible=icon]:sr-only')).toBe(true)
  })

  it('hides the sidebar on a press of its button, and shows it on the next, keeping the choice in the browser', async () => {
    const { wrapper } = await shell('/projects/acme-payments/findings')
    const button = () => wrapper.find('header button')
    expect(button().attributes('aria-label')).toBe('Hide the sidebar')
    expect(wrapper.find('[data-slot="sidebar"]').attributes('data-state')).toBe('expanded')

    await button().trigger('click')

    expect(button().attributes('aria-label')).toBe('Show the sidebar')
    expect(wrapper.find('[data-slot="sidebar"]').attributes('data-state')).toBe('collapsed')
    expect(localStorage.getItem('qp-sidebar')).toBe('collapsed')

    await button().trigger('click')

    expect(button().attributes('aria-label')).toBe('Hide the sidebar')
    expect(localStorage.getItem('qp-sidebar')).toBeNull()
  })

  it('starts hidden when the person left it so', async () => {
    localStorage.setItem('qp-sidebar', 'collapsed')

    const { wrapper } = await shell('/projects/acme-payments/findings')

    expect(wrapper.find('header button').attributes('aria-label')).toBe('Show the sidebar')
  })

  describe('under 1,024 pixels', () => {
    beforeEach(() => {
      screen.narrow = true
    })

    it('opens the sidebar as a sheet from the button, which reads Open the menu', async () => {
      const { wrapper } = await shell('/projects/acme-payments/findings')
      expect(wrapper.find('header button').attributes('aria-label')).toBe('Open the menu')
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()

      await wrapper.find('header button').trigger('click')
      await flushPromises()

      const sheet = document.body.querySelector('[role="dialog"]')!
      expect(document.getElementById(sheet.getAttribute('aria-labelledby')!)?.textContent).toBe('Sidebar')
      expect([...sheet.querySelectorAll('a')].map(link => link.textContent?.trim())).toEqual(['quorum-platform', 'Overview', 'Projects', 'Findings', 'Dashboard', 'Findings12 undecided', 'Runs', 'Blind labels', 'Upload', 'Settings', 'Members', 'Teams', 'Platform', 'Audit log'])
    })

    it('closes the sheet on a choice of a link, and on its own button', async () => {
      const { wrapper, router } = await shell('/projects/acme-payments/findings')
      await wrapper.find('header button').trigger('click')
      await flushPromises()

      document.body.querySelector<HTMLElement>('[role="dialog"] a[href="/projects/acme-payments/runs"]')!.click()
      await flushPromises()

      expect(router.currentRoute.value.path).toBe('/projects/acme-payments/runs')
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()

      await wrapper.find('header button').trigger('click')
      await flushPromises()
      const close = [...document.body.querySelectorAll<HTMLElement>('[role="dialog"] button')].find(button => button.getAttribute('aria-label') === 'Close the menu')!
      close.click()
      await flushPromises()

      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    })

    it('keeps the choice of the sidebar of a wide screen out of it', async () => {
      const { wrapper } = await shell('/projects/acme-payments/findings')

      await wrapper.find('header button').trigger('click')

      expect(localStorage.getItem('qp-sidebar')).toBeNull()
    })
  })

  it('draws the breadcrumbs, a link for each step but the last, which is the page', async () => {
    const { wrapper } = await shell('/projects/acme-payments/findings/12')

    const nav = wrapper.find('header nav')
    expect(nav.attributes('aria-label')).toBe('Breadcrumb')
    expect(nav.findAll('a').map(link => [link.text(), link.attributes('href')])).toEqual([
      ['Overview', '/'],
      ['Acme payments', '/projects/acme-payments'],
      ['Findings', '/projects/acme-payments/findings'],
    ])
    expect(nav.find('[aria-current="page"]').text()).toBe('#12')
    expect(nav.findAll('[aria-current="page"]')).toHaveLength(1)
  })

  it('draws the breadcrumbs of an organization\'s page, with only the page for the overview', async () => {
    const { wrapper, router } = await shell('/settings/members')
    const crumbs = () => wrapper.findAll('header nav [data-slot="breadcrumb-item"]').filter(item => !item.classes().includes('sm:hidden')).map(item => item.text())
    expect(crumbs()).toEqual(['Overview', 'Members'])

    await router.push('/')
    await flushPromises()

    expect(wrapper.find('header nav a').exists()).toBe(false)
    expect(wrapper.find('header nav [aria-current="page"]').text()).toBe('Overview')
    expect(crumbs()).toEqual(['Overview'])
    expect(wrapper.find('header nav button').exists()).toBe(false)
  })

  describe('the crumbs under 640 pixels', () => {
    it('keeps the page and its parent and folds the crumbs before the parent behind an ellipsis, drawn by the stylesheet alone', async () => {
      const { wrapper } = await shell('/projects/acme-payments/findings/12')
      const items = wrapper.findAll('header nav [data-slot="breadcrumb-item"]')

      expect(items.map(item => [item.text().replace('More', ''), item.classes().includes('sm:hidden'), item.classes().includes('max-sm:hidden')])).toEqual([
        ['', true, false],
        ['Overview', false, true],
        ['Acme payments', false, true],
        ['Findings', false, false],
        ['#12', false, false],
      ])
      const separators = wrapper.findAll('header nav [data-slot="breadcrumb-separator"]')
      expect(separators.map(separator => separator.classes().includes('max-sm:hidden'))).toEqual([true, false, false])
    })

    it('keeps the project\'s crumb beside the queue\'s, and folds the overview alone', async () => {
      const { wrapper } = await shell('/projects/acme-payments/findings')

      const items = wrapper.findAll('header nav [data-slot="breadcrumb-item"]')
      expect(items.map(item => [item.text().replace('More', ''), item.classes().includes('max-sm:hidden')])).toEqual([
        ['', false],
        ['Overview', true],
        ['Acme payments', false],
        ['Findings', false],
      ])
      await wrapper.find('header nav button').trigger('keydown', { key: 'Enter' })
      await flushPromises()
      expect([...document.body.querySelectorAll('[role="menu"] a')].map(link => link.textContent?.trim())).toEqual(['Overview'])
    })

    it('keeps the page\'s word whole beside a long project name, which is the crumb that shrinks', async () => {
      const { wrapper } = await shell('/projects/acme-payments/findings')

      const items = wrapper.findAll('header nav [data-slot="breadcrumb-item"]')
      expect(items.map(item => item.classes().includes('shrink-0'))).toEqual([false, false, false, true])
      expect(items.slice(1, 3).map(item => item.classes().includes('min-w-0'))).toEqual([true, true])
    })

    it('draws no ellipsis for a trail of two, which both stay', async () => {
      const { wrapper } = await shell('/settings/members')

      expect(wrapper.find('header nav button').exists()).toBe(false)
      expect(wrapper.findAll('header nav [data-slot="breadcrumb-item"]').map(item => item.classes().includes('max-sm:hidden'))).toEqual([false, false])
    })

    it('names the ellipsis by its words, and makes it a target of 24 by 24 pixels', async () => {
      const { wrapper } = await shell('/projects/acme-payments/findings/12')

      const ellipsis = wrapper.find('header nav button')
      expect(ellipsis.attributes('aria-label')).toBe('Earlier pages')
      expect(ellipsis.attributes('aria-haspopup')).toBe('menu')
      expect(ellipsis.classes()).toContain('size-6')
    })

    it('lists the earlier crumbs as links in the ellipsis menu, in the order of the crumbs', async () => {
      const { wrapper } = await shell('/projects/acme-payments/findings/12')

      await wrapper.find('header nav button').trigger('keydown', { key: 'Enter' })
      await flushPromises()

      const links = [...document.body.querySelectorAll('[role="menu"] a')]
      expect(links.map(link => [link.textContent?.trim(), link.getAttribute('href')])).toEqual([
        ['Overview', '/'],
        ['Acme payments', '/projects/acme-payments'],
      ])
    })

    it('draws a project name that holds a hidden character as its labels, in the menu too', async () => {
      fake.answer('GET /v1/projects', { body: [project('acme-payments', `Ac${String.fromCharCode(0x202E)}me`)] })
      const { wrapper } = await shell('/projects/acme-payments/findings/12')

      await wrapper.find('header nav button').trigger('keydown', { key: 'Enter' })
      await flushPromises()

      expect([...document.body.querySelectorAll('[role="menu"] a')].map(link => link.textContent?.trim())).toEqual(['Overview', 'Ac<U+202E>me'])
    })
  })

  it('names the document by the crumbs, last first, and follows the project\'s name once it is loaded', async () => {
    const { router } = await shell('/projects/acme-payments/findings/12')
    expect(document.title).toBe('#12 · Findings · Acme payments · quorum-platform')

    await router.push('/settings/members')
    await flushPromises()

    expect(document.title).toBe('Members · quorum-platform')
  })

  describe('an archived project', () => {
    const archived = { ...project('acme-legacy', 'Acme legacy'), archivedAt: '2026-12-02T09:00:00Z', archivedBy: { name: 'Ada' } }

    beforeEach(() => {
      fake.answer('GET /v1/projects', { body: [project('acme-payments', 'Acme payments', 12), archived] })
      fake.answer('POST /v1/projects/acme-legacy/restore', { body: { ...archived, archivedAt: undefined, archivedBy: undefined } })
    })

    it('says so above each page of the project, before the page, and draws it on no other page', async () => {
      const { wrapper, router } = await shell('/projects/acme-legacy/runs', 'viewer')
      const banner = () => wrapper.find('[data-slot="archive-banner"]')
      // The banner's code is read when the first page of an archived project opens.
      await vi.waitFor(() => expect(banner().exists()).toBe(true))

      expect(banner().text()).toBe('This project is archived: it reads as it was and takes no new result.')
      expect(wrapper.find('main').element.firstElementChild).toBe(banner().element)

      for (const path of ['/projects/acme-legacy', '/projects/acme-legacy/findings', '/projects/acme-legacy/settings']) {
        await router.push(path)
        await flushPromises()
        await vi.waitFor(() => expect(banner().exists(), path).toBe(true))
      }
      for (const path of ['/projects/acme-payments/runs', '/projects', '/', '/upload']) {
        await router.push(path)
        await flushPromises()
        expect(banner().exists(), path).toBe(false)
      }
    })

    it('draws no banner on the project\'s upload page, which says it itself, and the banner on its other pages', async () => {
      const { wrapper, router } = await shell('/projects/acme-legacy/upload', 'viewer')
      await flushPromises()

      expect(wrapper.find('[data-slot="archive-banner"]').exists()).toBe(false)

      await router.push('/projects/acme-legacy/runs')
      await flushPromises()
      await vi.waitFor(() => expect(wrapper.find('[data-slot="archive-banner"]').exists()).toBe(true))

      await router.push('/projects/acme-legacy/upload')
      await flushPromises()
      expect(wrapper.find('[data-slot="archive-banner"]').exists()).toBe(false)
    })

    it('offers an admin Restore in it, which restores the project and takes the banner away', async () => {
      const { wrapper } = await shell('/projects/acme-legacy/runs')
      await vi.waitFor(() => expect(wrapper.find('[data-slot="archive-banner"] button').text()).toBe('Restore'))

      fake.answer('GET /v1/projects', { body: [project('acme-payments', 'Acme payments', 12), project('acme-legacy', 'Acme legacy')] })
      await wrapper.find('[data-slot="archive-banner"] button').trigger('click')
      await flushPromises()

      expect(fake.made('POST /v1/projects/acme-legacy/restore')).toHaveLength(1)
      expect(wrapper.find('[data-slot="archive-banner"]').exists()).toBe(false)
    })

    it('gives the focus to the page when Restore takes the banner and the button that held the focus away', async () => {
      const { wrapper } = await shell('/projects/acme-legacy/runs')
      await vi.waitFor(() => expect(wrapper.find('[data-slot="archive-banner"] button').text()).toBe('Restore'))
      const restore = wrapper.find('[data-slot="archive-banner"] button').element as HTMLElement
      restore.focus()
      expect(document.activeElement).toBe(restore)

      fake.answer('GET /v1/projects', { body: [project('acme-payments', 'Acme payments', 12), project('acme-legacy', 'Acme legacy')] })
      await wrapper.find('[data-slot="archive-banner"] button').trigger('click')
      await flushPromises()

      expect(wrapper.find('[data-slot="archive-banner"]').exists()).toBe(false)
      expect(document.activeElement).toBe(wrapper.find('main#main').element)
    })

    it('leaves the focus where the person put it when the project is restored elsewhere', async () => {
      const { wrapper } = await shell('/projects/acme-legacy/runs')
      await vi.waitFor(() => expect(wrapper.find('[data-slot="archive-banner"]').exists()).toBe(true))
      const link = wrapper.find('aside a, [data-slot="sidebar"] a').element as HTMLElement
      link.focus()

      fake.answer('GET /v1/projects', { body: [project('acme-payments', 'Acme payments', 12), project('acme-legacy', 'Acme legacy')] })
      await useProjects().restore('acme-legacy')
      await flushPromises()

      expect(document.activeElement).toBe(link)
    })

    it('offers anyone else no Restore', async () => {
      const { wrapper } = await shell('/projects/acme-legacy/runs', 'viewer')
      await vi.waitFor(() => expect(wrapper.find('[data-slot="archive-banner"]').exists()).toBe(true))

      expect(wrapper.find('[data-slot="archive-banner"] button').exists()).toBe(false)
    })

    it('draws no banner for the project the person last visited while the page is no project\'s', async () => {
      await shell('/projects/acme-legacy/runs', 'viewer')

      const { wrapper } = await shell('/upload', 'viewer')

      expect(wrapper.find('[data-slot="archive-banner"]').exists()).toBe(false)
    })

    it('names the project\'s group in the sidebar, as for any project', async () => {
      const { wrapper } = await shell('/projects/acme-legacy/runs')

      expect(wrapper.findAll('[data-slot="sidebar-group-label"]')[1]!.text()).toBe('Acme legacy')
    })
  })

  it('draws the person\'s menu at the header\'s end', async () => {
    const { wrapper } = await shell('/projects/acme-payments/findings')

    expect(wrapper.find('header > button[aria-haspopup="menu"]').text()).toBe('ALAda Lovelace')
  })

  it('loads the projects once, however many shells mount', async () => {
    await shell('/projects/acme-payments/findings')
    await shell('/projects/acme-payments/runs')
    await shell('/upload')

    expect(fake.made('GET /v1/projects')).toHaveLength(1)
  })

  it('asks for no project of a person with no role', async () => {
    const { wrapper } = await shell('/no-role', '')

    expect(fake.made('GET /v1/projects')).toHaveLength(0)
    expect(groups(wrapper)).toEqual([])
  })

  it('says the projects did not load in the switcher, and draws no group of a project', async () => {
    fake.answer('GET /v1/projects', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))

    const { wrapper } = await shell('/projects/acme-payments/findings')

    expect(wrapper.text()).toContain('Projects did not load: Something went wrong on the platform\'s side. Reload to try again.')
    expect(groups(wrapper).map(group => group.label)).toEqual(['Organization', 'Administration'])
  })

  it('names the project last visited in the address, on the pages that are no project\'s', async () => {
    await shell('/projects/acme-web/runs')
    expect(localStorage.getItem('qp-project')).toBe('acme-web')

    const { wrapper } = await shell('/upload')

    expect(wrapper.findAll('[data-slot="sidebar-group-label"]')[1]!.text()).toBe('Acme web')
  })
})
