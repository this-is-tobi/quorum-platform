import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import CopyButton from '~/components/CopyButton.vue'
import DoorSeats from '~/components/DoorSeats.vue'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { useSession } from '~/composables/useSession'
import { fakePlatform } from '~/test/platform'
import NoRolePage from './NoRolePage.vue'

const signOut = vi.hoisted(() => vi.fn())
const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/composables/useSignOut', () => ({ useSignOut: () => ({ signOut }) }))
vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const ada = { name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada-1', mode: 'oidc' as const, role: '', permissions: [], projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }
const triager = { ...ada, role: 'triager', permissions: ['runs.read'] }

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

async function page() {
  const component = { render: () => null }
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component }, { path: '/no-role', component: NoRolePage }, { path: '/sign-in', component }] })
  await router.push('/no-role')
  mounted = mount(NoRolePage, { global: { plugins: [router] } })
  await flushPromises()
  return { wrapper: mounted, router }
}

const button = (wrapper: VueWrapper, name: string) => wrapper.findAll('button').find(found => found.text() === name)!

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  signOut.mockReset()
  useSession().reset()
  useSession().config.value = { version: '0.2.0', mode: 'oidc', issuerHost: 'keycloak.example.com', quorum: { first: '0.18.0', last: '0.22.0' }, cspReportOnly: false, roles: [] }
  useAnnouncer().reset()
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
})

describe('noRolePage', () => {
  it('says who the person is signed in as and what an admin needs to give them a role', async () => {
    useSession().me.value = ada

    const text = (await page()).wrapper.text()

    expect(text).toContain('You are signed in as Ada, and this organization gives you no role yet.')
    expect(text).toContain('An admin can give you one; they need your identity: keycloak.example.com · ada-1.')
    expect(text).not.toContain('No admin exists yet')
  })

  it('draws the identity in mono, as the text it is', async () => {
    useSession().me.value = ada

    const { wrapper } = await page()

    const identity = wrapper.find('.font-mono')
    expect(identity.text()).toBe('keycloak.example.com · ada-1')
    expect(identity.attributes('data-shown-text')).toBeDefined()
  })

  it('draws the identity whole and selectable with one click', async () => {
    useSession().me.value = { ...ada, subject: 'a'.repeat(90) }

    const { wrapper } = await page()

    const identity = wrapper.get('.font-mono')
    expect(identity.text()).toBe(`keycloak.example.com · ${'a'.repeat(90)}`)
    expect(identity.classes()).toContain('select-all')
  })

  it('opens on the door\'s seats, the identity on a line of its own with the sentence\'s full stop for a reader alone', async () => {
    useSession().me.value = ada

    const { wrapper } = await page()

    expect(wrapper.findAllComponents(DoorSeats)).toHaveLength(1)
    const identity = wrapper.get('.font-mono')
    expect(identity.classes()).toEqual(expect.arrayContaining(['block', 'wrap-anywhere', 'select-all']))
    expect(identity.element.nextElementSibling?.textContent).toBe('.')
    expect(identity.element.nextElementSibling?.classList).toContain('sr-only')
  })

  it('has Copy first of its three buttons, the main one, and Check again and Sign out after it', async () => {
    useSession().me.value = ada

    const { wrapper } = await page()

    const buttons = wrapper.findAll('button')
    expect(buttons.map(found => found.text())).toEqual(['Copy', 'Check again', 'Sign out'])
    expect(buttons.map(found => found.attributes('data-variant'))).toEqual(['default', 'outline', 'outline'])
    expect(buttons[0]!.attributes('data-size')).toBe('xl')
    expect(wrapper.findComponent(CopyButton).props('below')).toBe(true)
  })

  describe('the copy button', () => {
    afterEach(() => {
      Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true })
    })

    it('says Copy, is named Copy your identity, and copies the identity whole, said once in the live region', async () => {
      const writeText = vi.fn(async () => undefined)
      Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
      useSession().me.value = ada
      const { wrapper } = await page()

      const copy = wrapper.get('button[aria-label="Copy your identity"]')
      expect(copy.text()).toBe('Copy')
      await copy.trigger('click')
      await flushPromises()

      expect(writeText).toHaveBeenCalledExactlyOnceWith('keycloak.example.com · ada-1')
      expect(useAnnouncer().message.value).toBe('Copied.')
      expect(wrapper.text()).toContain('Copied.')
      expect(copy.attributes('aria-label')).toBe('Copy your identity')
    })

    it('says what to do where the browser gives no clipboard', async () => {
      Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true })
      useSession().me.value = ada
      const { wrapper } = await page()

      await wrapper.get('button[aria-label="Copy your identity"]').trigger('click')
      await flushPromises()

      expect(useAnnouncer().message.value).toBe('Not copied: select the identity and copy it.')
      expect(wrapper.text()).toContain('Not copied: select the identity and copy it.')
    })
  })

  it('says how the first admin is named while no admin exists', async () => {
    useSession().me.value = { ...ada, noAdmin: true }

    expect((await page()).wrapper.text()).toContain('No admin exists yet: whoever deploys the platform names the first one with QUORUM_PLATFORM_BOOTSTRAP_ADMIN (the chart\'s bootstrapAdmin.subject).')
  })

  it('draws a name and a subject with a hidden character as their labels', async () => {
    useSession().me.value = { ...ada, name: `Ada${String.fromCharCode(0x202E)}`, subject: `a${String.fromCharCode(0)}b` }

    const text = (await page()).wrapper.text()

    expect(text).toContain('signed in as Ada<U+202E>, and')
    expect(text).toContain('keycloak.example.com · a<U+0000>b.')
  })

  it('holds a Sign out that takes the shared way out, since no menu frames the page', async () => {
    useSession().me.value = ada

    const { wrapper } = await page()
    const out = button(wrapper, 'Sign out')

    await out.trigger('click')
    await flushPromises()

    expect(signOut).toHaveBeenCalledTimes(1)
  })

  it('shows nothing while no one is signed in', async () => {
    const { wrapper } = await page()

    expect(wrapper.text()).toBe('')
    expect(wrapper.find('button').exists()).toBe(false)
  })

  describe('check again', () => {
    it('reads who is signed in again on Check again, and goes on to the projects once a role is held', async () => {
      useSession().me.value = ada
      const { wrapper, router } = await page()
      fake.answer('GET /v1/me', { body: triager })

      await button(wrapper, 'Check again').trigger('click')
      await flushPromises()

      expect(fake.made('GET /v1/me')).toHaveLength(1)
      expect(useSession().me.value?.role).toBe('triager')
      expect(router.currentRoute.value.fullPath).toBe('/')
    })

    it('stays, with the button still there, while the person holds no role', async () => {
      useSession().me.value = ada
      const { wrapper, router } = await page()
      fake.answer('GET /v1/me', { body: ada })
      const again = button(wrapper, 'Check again')
      again.element.focus()

      await again.trigger('click')
      await flushPromises()

      expect(fake.made('GET /v1/me')).toHaveLength(1)
      expect(router.currentRoute.value.fullPath).toBe('/no-role')
      expect(button(wrapper, 'Check again').attributes('disabled')).toBeUndefined()
    })

    it('says that there is still no role, in a polite region that was there, to a person who asked and to no other', async () => {
      useSession().me.value = ada
      const { wrapper } = await page()
      fake.answer('GET /v1/me', { body: ada })
      const region = wrapper.get('[role="status"]')
      expect(region.text()).toBe('')

      window.dispatchEvent(new Event('focus'))
      await flushPromises()
      expect(region.text()).toBe('')

      await button(wrapper, 'Check again').trigger('click')
      await flushPromises()
      expect(region.text()).toBe('Still no role. An admin gives it on the Members page.')
    })

    it('goes on to the projects once a role is held on a project alone', async () => {
      useSession().me.value = ada
      const { wrapper, router } = await page()
      fake.answer('GET /v1/me', { body: { ...ada, projects: 1 } })

      await button(wrapper, 'Check again').trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/')
    })

    it('goes to the guard, which sends a person whose session ended to the sign-in, when nobody is signed in any more', async () => {
      useSession().me.value = ada
      const { wrapper, router } = await page()
      fake.answer('GET /v1/me', { status: 401, body: { type: 'about:blank', title: 'Sign in.', status: 401, code: 'auth.required' } })

      await button(wrapper, 'Check again').trigger('click')
      await flushPromises()

      expect(useSession().me.value).toBeNull()
      expect(router.currentRoute.value.fullPath).toBe('/')
    })

    it('reads the same again, and goes on, when the tab regains the focus', async () => {
      useSession().me.value = ada
      const { router } = await page()
      fake.answer('GET /v1/me', { body: triager })

      window.dispatchEvent(new Event('focus'))
      await flushPromises()

      expect(fake.made('GET /v1/me')).toHaveLength(1)
      expect(router.currentRoute.value.fullPath).toBe('/')
    })

    it('asks once for a focus and a click that come together', async () => {
      useSession().me.value = ada
      const { wrapper } = await page()
      fake.answer('GET /v1/me', { body: ada })

      window.dispatchEvent(new Event('focus'))
      await button(wrapper, 'Check again').trigger('click')
      await flushPromises()

      expect(fake.made('GET /v1/me')).toHaveLength(1)
    })

    it('stops listening for the focus once the page is gone', async () => {
      useSession().me.value = ada
      const { wrapper } = await page()
      wrapper.unmount()

      window.dispatchEvent(new Event('focus'))
      await flushPromises()

      expect(fake.made('GET /v1/me')).toHaveLength(0)
    })
  })
})
