import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { createMemoryHistory } from 'vue-router'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { createAppRouter } from '~/router'
import { fakePlatform, platformConfig } from '~/test/platform'
import TopBar from './TopBar.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))
const screen = vi.hoisted(() => ({ narrow: false }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

// Under 940 px the pages go behind a button: a spec turns the width, since happy-dom has no screen to measure.
vi.mock('@vueuse/core', async (original) => {
  const module = await original<typeof import('@vueuse/core')>()
  return { ...module, useMediaQuery: () => ref(screen.narrow) }
})

const person = (role: string, projects = 0) => ({ name: 'Ada Lovelace', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role, permissions: role === 'admin' ? ['projects.read', 'projects.manage', 'decisions.write'] : role === '' ? [] : ['projects.read'], projects, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })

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

const long = `${'A project whose name is long '.repeat(4).slice(0, 99)}x`

const mounted: VueWrapper[] = []

async function bar(path: string, { role = 'admin', projects = 0 } = {}) {
  const fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/me', { body: person(role, projects) })
  fake.answer('GET /v1/config', { body: platformConfig() })
  useSession().me.value = person(role, projects)
  const router = createAppRouter(createMemoryHistory())
  await router.push(path)
  const wrapper = mount(TopBar, { attachTo: document.body, global: { plugins: [router] } })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}

const switcher = (wrapper: VueWrapper) => wrapper.find('button[aria-haspopup="dialog"]')
const links = (wrapper: VueWrapper) => wrapper.findAll('nav a').map(link => link.text())

beforeEach(() => {
  screen.narrow = false
  useSession().reset()
  useProjects().reset()
  useProjects().list.value = [project('acme-payments', 'Acme payments', 12), project('acme-web', long)] as never
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
})

describe('topBar', () => {
  it('starts with the brand, which leads to the overview, and ends with the person\'s menu', async () => {
    const { wrapper } = await bar('/projects')

    const brand = wrapper.find('header a')
    expect(brand.text()).toBe('quorum-platform')
    expect(brand.attributes('href')).toBe('/')
    expect(wrapper.find('header [aria-haspopup="menu"]').exists()).toBe(true)
  })

  it('draws no switcher and no slash outside a project', async () => {
    const { wrapper } = await bar('/settings/members')

    expect(switcher(wrapper).exists()).toBe(false)
    expect(wrapper.find('header').text()).not.toContain('/')
  })

  it('names the project in the switcher inside one, after a slash that says nothing to a screen reader', async () => {
    const { wrapper } = await bar('/projects/acme-payments/runs')

    expect(switcher(wrapper).text()).toBe('Acme payments')
    const slash = wrapper.findAll('header [aria-hidden="true"]').find(element => element.text() === '/')
    expect(slash).toBeDefined()
  })

  it('names its nav Main, and marks one item as the current page', async () => {
    const { wrapper } = await bar('/projects/acme-payments/findings/12')

    expect(wrapper.find('nav').attributes('aria-label')).toBe('Main')
    expect(links(wrapper)).toEqual(['Dashboard', 'Findings 12 undecided', 'Runs', 'Blind labels', 'Upload', 'Settings'])
    expect(wrapper.findAll('[aria-current="page"]').map(link => link.text())).toEqual(['Findings 12 undecided'])
  })

  it('says the undecided findings after Findings, followed by the hidden word undecided', async () => {
    const { wrapper } = await bar('/projects/acme-payments')

    const findings = wrapper.findAll('nav a')[1]!
    expect(findings.text()).toBe('Findings 12 undecided')
    expect(findings.find('.sr-only').element.textContent).toBe(' undecided')
  })

  it('draws the organization\'s pages outside a project, and an admin\'s for an admin alone', async () => {
    const admin = await bar('/')
    expect(links(admin.wrapper)).toEqual(['Overview', 'Projects', 'Findings', 'Members', 'Teams', 'Platform', 'Audit log'])
    admin.wrapper.unmount()
    useSession().reset()

    const viewer = await bar('/', { role: 'viewer' })

    expect(links(viewer.wrapper)).toEqual(['Overview', 'Projects', 'Findings'])
  })

  it('draws no page for a person with no role', async () => {
    const { wrapper } = await bar('/no/such/page', { role: '' })

    expect(wrapper.find('nav').exists()).toBe(false)
  })

  it('cuts a long project name before the pages', async () => {
    const { wrapper } = await bar('/projects/acme-web')

    expect(long).toHaveLength(100)
    expect(switcher(wrapper).text()).toBe(long)
    expect(switcher(wrapper).attributes('aria-label')).toBeUndefined()
    expect(switcher(wrapper).classes()).toContain('truncate')
  })

  it('holds no paragraph, which the pages\' own heads are read by', async () => {
    const { wrapper } = await bar('/projects/acme-payments')

    expect(wrapper.find('header p').exists()).toBe(false)
  })

  it('puts the person\'s menu before the button of the pages under 940 px, where the drawing has it', async () => {
    screen.narrow = true

    const { wrapper } = await bar('/projects/acme-payments')

    expect(wrapper.findAll('header button[aria-haspopup]').map(button => button.attributes('aria-haspopup'))).toEqual(['dialog', 'menu', 'dialog'])
    expect(wrapper.findAll('header button').at(-1)!.text()).toBe('Menu')
  })
})
