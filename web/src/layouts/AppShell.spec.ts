import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { h } from 'vue'
import { createMemoryHistory } from 'vue-router'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { createAppRouter } from '~/router'
import { fakePlatform, problem } from '~/test/platform'
import AppShell from './AppShell.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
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

const pages = (wrapper: VueWrapper) => wrapper.findAll('header nav a').map(link => link.text())
const switcher = (wrapper: VueWrapper) => wrapper.find('header button[aria-haspopup="dialog"]')

beforeEach(() => {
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

  it('puts the bar before the page, with the pages of the organization outside a project and no switcher', async () => {
    const { wrapper } = await shell('/settings/members')

    expect(wrapper.find('header').element.compareDocumentPosition(wrapper.find('main').element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(pages(wrapper)).toEqual(['Overview', 'Projects', 'Findings', 'Members', 'Teams', 'Platform', 'Audit log'])
    expect(switcher(wrapper).exists()).toBe(false)
  })

  it('puts the project\'s switcher and its pages in the bar inside a project', async () => {
    const { wrapper } = await shell('/projects/acme-payments/findings')

    expect(switcher(wrapper).text()).toBe('Acme payments')
    expect(pages(wrapper)).toEqual(['Dashboard', 'Findings 12 undecided', 'Runs', 'Blind labels', 'Upload', 'Settings'])
  })

  it('draws the page of the blind labels for who may label on the project, wherever their role comes from', async () => {
    const labelling = async () => pages((await shell('/projects/acme-payments/findings', 'viewer')).wrapper).includes('Blind labels')

    expect(await labelling()).toBe(false)
    useSession().reset()
    useProjects().reset()
    fake.answer('GET /v1/projects', { body: [{ ...project('acme-payments', 'Acme payments'), role: 'triager', permissions: ['projects.read', 'decisions.write'] }] })
    expect(await labelling()).toBe(true)
  })

  it('draws the organization\'s pages with no administration for a person whose one role is on a project', async () => {
    fake.answer('GET /v1/projects', { body: [{ ...project('acme-payments', 'Acme payments', 12), role: 'admin', permissions: ['projects.read', 'projects.manage', 'members.read'] }] })

    const { wrapper } = await shell('/', '', 1)

    expect(pages(wrapper)).toEqual(['Overview', 'Projects', 'Findings'])
  })

  it('asks who is signed in again, and leaves for the no-role page, when the last project a person held is gone from the list', async () => {
    const { router } = await shell('/', '', 1)
    fake.answer('GET /v1/projects', { body: [] })
    fake.answer('GET /v1/me', { body: { ...person(''), permissions: [] } })

    await useProjects().refresh()

    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('no-role'))
  })

  it('draws a project name that holds a hidden character as its labels', async () => {
    fake.answer('GET /v1/projects', { body: [project('acme', `Ac${String.fromCharCode(0x202E)}me`)] })

    const { wrapper } = await shell('/projects/acme/runs')

    expect(switcher(wrapper).text()).toBe('Ac<U+202E>me')
    expect(document.title).toBe('Runs · Ac<U+202E>me · quorum-platform')
  })

  it('reads the projects again, quietly, on each page it reaches, so that the count of the bar follows', async () => {
    const { wrapper, router } = await shell('/projects/acme-payments/findings')
    const findings = () => pages(wrapper)[1]
    expect(findings()).toBe('Findings 12 undecided')

    fake.answer('GET /v1/projects', { body: [project('acme-payments', 'Acme payments', 7), project('acme-web', 'Acme web')] })
    await router.push('/projects/acme-payments/runs')
    await flushPromises()

    expect(fake.made('GET /v1/projects')).toHaveLength(2)
    expect(findings()).toBe('Findings 7 undecided')
    expect(wrapper.find('header [role="alert"]').exists()).toBe(false)
  })

  it('does not read the projects again for a change of the query alone', async () => {
    const { router } = await shell('/projects/acme-payments/findings')

    await router.push('/projects/acme-payments/findings?q=status%3Aopen')
    await flushPromises()

    expect(fake.made('GET /v1/projects')).toHaveLength(1)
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
      const link = wrapper.find('header a').element as HTMLElement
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

    it('names the project in the switcher, as any project', async () => {
      const { wrapper } = await shell('/projects/acme-legacy/runs')

      expect(switcher(wrapper).text()).toBe('Acme legacy')
    })
  })

  it('draws the person\'s menu in the bar', async () => {
    const { wrapper } = await shell('/projects/acme-payments/findings')

    expect(wrapper.find('header button[aria-haspopup="menu"]').text()).toBe('ALAda Lovelace')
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
    expect(wrapper.find('header nav').exists()).toBe(false)
    expect(switcher(wrapper).exists()).toBe(false)
  })

  it('says the projects did not load in the switcher\'s place, and keeps the pages of the address', async () => {
    fake.answer('GET /v1/projects', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))

    const { wrapper } = await shell('/projects/acme-payments/findings')

    expect(wrapper.find('header').text()).toContain('Projects did not load: Something went wrong on the platform\'s side. Reload to try again.')
    expect(pages(wrapper)).toEqual(['Dashboard', 'Findings', 'Runs', 'Blind labels', 'Upload', 'Settings'])
  })

  it('keeps the project in the address as the last visited, and names none in the bar outside a project', async () => {
    await shell('/projects/acme-web/runs')
    expect(localStorage.getItem('qp-project')).toBe('acme-web')

    const { wrapper } = await shell('/settings/members')

    expect(switcher(wrapper).exists()).toBe(false)
    expect(wrapper.find('header').text()).not.toContain('Acme web')
  })
})
