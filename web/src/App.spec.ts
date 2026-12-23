import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { usePageFailure } from '~/composables/usePageFailure'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { useStepUp } from '~/composables/useStepUp'
import { api, onStepUpRequired } from '~/lib/api'
import { fakePlatform } from '~/test/platform'
import App from './App.vue'
import { createAppRouter } from './router'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const config = { version: '0.2.0', mode: 'oidc', issuerHost: 'sso.example.com', quorum: { first: '0.18.0', last: '0.21.1' }, cspReportOnly: false }
const ada = { name: 'Ada Lovelace', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc', role: 'admin', permissions: [], projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

async function app(path: string) {
  const router = createAppRouter(createMemoryHistory())
  await router.push(path)
  const wrapper = mount(App, { attachTo: document.body, global: { plugins: [router] } })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/config', { body: config })
  fake.answer('GET /v1/me', { body: ada })
  fake.answer('GET /v1/projects', { body: [{ slug: 'acme', name: 'Acme', repository: 'https://github.com/example/acme', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }] })
  useSession().reset()
  useProjects().reset()
  useAnnouncer().reset()
  usePageFailure().reset()
  useStepUp().reset()
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
  document.title = ''
  onStepUpRequired(undefined)
})

describe('app', () => {
  it('frames a signed-in page in the shell, with the chart patterns drawn once', async () => {
    const { wrapper } = await app('/upload')

    expect(wrapper.find('header').exists()).toBe(true)
    expect(wrapper.find('main#main h1').text()).toBe('Upload a result')
    expect(wrapper.findAll('pattern#qp-tx-true')).toHaveLength(1)
    expect(wrapper.findAll('svg[aria-hidden="true"] pattern')).toHaveLength(3)
  })

  it('frames the pages before a role in the bare layout, with no sidebar', async () => {
    fake.answer('GET /v1/me', { body: { ...ada, role: '' } })

    const { wrapper } = await app('/')

    expect(wrapper.find('header').exists()).toBe(false)
    expect(wrapper.find('[data-slot="sidebar"]').exists()).toBe(false)
    expect(wrapper.find('main#main h1').text()).toBe('No role yet')
  })

  it('says what the platform said when it did not load, in the page\'s place', async () => {
    fake.answer('GET /v1/config', { status: 503, body: { type: 'about:blank', title: 'The identity provider did not answer: try again in a few seconds.', status: 503, code: 'auth.unavailable' } })

    const { wrapper } = await app('/upload')

    expect(wrapper.find('main [role="alert"]').text()).toBe('The platform did not load: The identity provider did not answer: try again in a few seconds. Reload to try again.')
    expect(wrapper.find('main h1').exists()).toBe(false)
  })

  it('draws a failure that carries a typed word as the text it is', async () => {
    fake.answer('GET /v1/config', { status: 503, body: { type: 'about:blank', title: `The provider${String.fromCharCode(0x202E)} did not answer.`, status: 503, code: 'auth.unavailable' } })

    const { wrapper } = await app('/upload')

    expect(wrapper.find('main [role="alert"]').text()).toBe('The platform did not load: The provider<U+202E> did not answer. Reload to try again.')
  })

  it('says a page did not load in the frame of the page it was going to, with a button that loads the address afresh', async () => {
    const router = createAppRouter(createMemoryHistory())
    router.addRoute({ path: '/stale', name: 'stale', component: () => Promise.reject(new TypeError('Failed to fetch dynamically imported module: https://example.com/assets/StalePage-1a2b3c.js')), meta: { layout: 'app', crumbs: () => [{ label: 'Stale' }] } })
    const wrapper = mount(App, { attachTo: document.body, global: { plugins: [router] } })
    mounted.push(wrapper)
    sessionStorage.setItem('qp-page-retry', '/stale')

    await router.push('/stale').catch(() => undefined)
    await flushPromises()

    expect(wrapper.find('header').exists()).toBe(true)
    expect(wrapper.find('main [role="alert"]').text()).toContain('This page did not load. Reload to try again.')
    const assign = vi.spyOn(window.location, 'assign').mockImplementation(() => undefined)
    await wrapper.find('main [role="alert"] button').trigger('click')
    expect(wrapper.find('main [role="alert"] button').text()).toBe('Reload')
    expect(assign).toHaveBeenCalledExactlyOnceWith(`${location.origin}/stale`)
    assign.mockRestore()
  })

  it('loads no address that leaves the origin, neither by itself nor with Reload: it says the page did not load', async () => {
    const router = createAppRouter(createMemoryHistory())
    router.removeRoute('not-found')
    router.addRoute({ path: '/:path(.*)*', name: 'off-site', component: () => Promise.reject(new TypeError('Failed to fetch dynamically imported module: https://example.com/assets/NotFoundPage-1a2b3c.js')), meta: { layout: 'app', crumbs: () => [{ label: 'Nothing here' }] } })
    const assign = vi.spyOn(window.location, 'assign').mockImplementation(() => undefined)
    const wrapper = mount(App, { attachTo: document.body, global: { plugins: [router] } })
    mounted.push(wrapper)

    await router.push('//evil.example.com/x').catch(() => undefined)
    await flushPromises()

    expect(assign).not.toHaveBeenCalled()
    expect(wrapper.find('main [role="alert"]').text()).toContain('This page did not load.')
    expect(wrapper.find('main [role="alert"]').text()).not.toContain('Reload')
    expect(wrapper.find('main [role="alert"] button').exists()).toBe(false)
    expect(wrapper.find('main [role="alert"] a').text()).toBe('Go to the overview')
    expect(wrapper.find('main [role="alert"] a').attributes('href')).toBe('/')
    expect(assign).not.toHaveBeenCalled()
    assign.mockRestore()
  })

  it('loads no address the browser cannot parse, neither by itself nor with Reload: it says the page did not load', async () => {
    const router = createAppRouter(createMemoryHistory())
    router.removeRoute('not-found')
    router.addRoute({ path: '/:path(.*)*', name: 'unparsable', component: () => Promise.reject(new TypeError('Failed to fetch dynamically imported module: https://example.com/assets/NotFoundPage-1a2b3c.js')), meta: { layout: 'app', crumbs: () => [{ label: 'Nothing here' }] } })
    const assign = vi.spyOn(window.location, 'assign').mockImplementation(() => undefined)
    const wrapper = mount(App, { attachTo: document.body, global: { plugins: [router] } })
    mounted.push(wrapper)

    await router.push('//[').catch(() => undefined)
    await flushPromises()

    expect(assign).not.toHaveBeenCalled()
    expect(wrapper.find('main [role="alert"]').text()).toContain('This page did not load.')
    expect(wrapper.find('main [role="alert"]').text()).not.toContain('Reload')
    expect(wrapper.find('main [role="alert"] button').exists()).toBe(false)
    expect(wrapper.find('main [role="alert"] a').text()).toBe('Go to the overview')
    expect(wrapper.find('main [role="alert"] a').attributes('href')).toBe('/')
    expect(assign).not.toHaveBeenCalled()
    assign.mockRestore()
  })

  it('asks the person to confirm it is them when the platform refuses an act for want of a recent sign-in', async () => {
    await app('/settings/members')
    fake.answer('PUT /v1/admin/members/2', { status: 403, body: { type: 'about:blank', title: 'Confirm it is you first: this needs a sign-in from the last 10 minutes.', status: 403, code: 'auth.step-up-required' } })
    expect(document.querySelector('[role="dialog"]')).toBeNull()

    await api.PUT('/v1/admin/members/{principal}', { params: { path: { principal: '2' } }, body: { role: 'viewer' } }).catch(() => undefined)
    await flushPromises()

    expect(document.querySelector('[role="dialog"] h2')!.textContent).toBe('Confirm it is you')
  })

  it('draws a polite live region that holds what was announced', async () => {
    const { wrapper } = await app('/upload')
    const region = wrapper.find('[role="status"]')
    expect(region.text()).toBe('')
    expect(region.classes()).toContain('sr-only')

    useAnnouncer().say('Theme is now Dark.')
    await flushPromises()

    expect(region.text()).toBe('Theme is now Dark.')
  })
})
