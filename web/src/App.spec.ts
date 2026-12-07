import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform } from '~/test/platform'
import App from './App.vue'
import { createAppRouter } from './router'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const config = { version: '0.2.0', mode: 'oidc', issuerHost: 'sso.example.com', quorum: { first: '0.18.0', last: '0.21.0' }, cspReportOnly: false }
const ada = { name: 'Ada Lovelace', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc', role: 'admin', permissions: [], noAdmin: false }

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
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
  document.title = ''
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
