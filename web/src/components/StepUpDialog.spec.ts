import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useSession } from '~/composables/useSession'
import { useStepUp } from '~/composables/useStepUp'
import { fakePlatform, problem } from '~/test/platform'
import StepUpDialog from './StepUpDialog.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const person = (how: 'provider' | 'code'): components['schemas']['Me'] => ({ name: 'Ada', issuerHost: '', subject: 'ada', mode: how === 'code' ? 'local' : 'oidc', role: 'admin', permissions: ['members.write'], projects: 0, noAdmin: false, stepUp: { secondsLeft: 0, how } })
const page = { render: () => null }
let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined
let router: ReturnType<typeof createRouter>

/** Mounts the dialog over a page with one control, which asks for an act, and opens it as that control does. */
async function asked(how: 'provider' | 'code') {
  useSession().me.value = person(how)
  router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/settings/members', component: page }, { path: '/sign-in/local', name: 'sign-in-local', component: page }] })
  await router.push('/settings/members?q=a')
  mounted = mount({ components: { StepUpDialog }, template: '<button id="role-1">Role</button><StepUpDialog />' }, { attachTo: document.body, global: { plugins: [router] } })
  document.getElementById('role-1')!.focus()
  const act = vi.fn()
  useStepUp().before('role-1', act)
  await flushPromises()
  return act
}
const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')
const action = (name: string) => [...dialog()!.querySelectorAll<HTMLElement>('a, button')].find(control => control.textContent?.trim() === name)!

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useStepUp().reset()
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  sessionStorage.clear()
})

describe('stepUpDialog', () => {
  it('draws nothing until an act needs it', async () => {
    mounted = mount(StepUpDialog, { attachTo: document.body, global: { plugins: [createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: page }] })] } })
    await flushPromises()

    expect(dialog()).toBeNull()
  })

  it('says why, and leads to the provider with the page to come back to, the focus on that link', async () => {
    const act = await asked('provider')

    expect(dialog()!.querySelector('h2')!.textContent).toBe('Confirm it is you')
    expect(document.getElementById(dialog()!.getAttribute('aria-describedby')!)!.textContent!.trim()).toBe('Changing who can do what needs a sign-in from the last 10 minutes. You come back to this page afterwards.')
    const again = action('Sign in again')
    expect(again.tagName).toBe('A')
    expect(again.getAttribute('href')).toBe('/auth/login?step-up=true&return=%2Fsettings%2Fmembers%3Fq%3Da')
    expect(document.activeElement).toBe(again)
    expect(act).not.toHaveBeenCalled()
  })

  it.each([['Cancel', () => action('Cancel').click()], ['Escape', () => document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))]])('closes on %s, does nothing, and gives the focus back to the control, drawn anew meanwhile', async (_, close) => {
    const act = await asked('provider')
    // A role's select is another element once it shows the role held again.
    const control = document.getElementById('role-1')!
    control.replaceWith(control.cloneNode(true))

    close()
    await flushPromises()
    await vi.waitFor(() => expect(dialog()).toBeNull())

    expect(act).not.toHaveBeenCalled()
    await vi.waitFor(() => expect(document.activeElement?.id).toBe('role-1'))
    expect(sessionStorage.getItem('qp-step-up')).toBeNull()
  })

  it('keeps where the person was as they leave for the provider, and nothing of what they had chosen', async () => {
    await asked('provider')
    const again = action('Sign in again')
    again.addEventListener('click', event => event.preventDefault())

    again.click()

    expect(sessionStorage.getItem('qp-step-up')).toBe('{"path":"/settings/members","control":"role-1"}')
  })

  it('has a new code printed on one machine, and goes on to the page it is typed on', async () => {
    fake.answer('POST /auth/local/code', { status: 204 })
    await asked('code')
    expect(dialog()!.textContent).toContain('Changing who can do what needs a sign-in from the last 10 minutes. A new code is printed where the platform runs. You type it on the next page and come back to this one.')
    expect(document.activeElement).toBe(action('Get a new code'))
    expect(fake.made('POST /auth/local/code')).toHaveLength(0)

    action('Get a new code').click()
    await flushPromises()

    expect(fake.made('POST /auth/local/code')).toHaveLength(1)
    expect(router.currentRoute.value.path).toBe('/sign-in/local')
    expect(router.currentRoute.value.query).toEqual({ 'step-up': 'true', return: '/settings/members?q=a' })
    await vi.waitFor(() => expect(dialog()).toBeNull())
    expect(sessionStorage.getItem('qp-step-up')).toBe('{"path":"/settings/members","control":"role-1"}')
  })

  it('goes on when a code was printed less than a minute ago, since that one is on the console still', async () => {
    fake.answer('POST /auth/local/code', problem(429, 'auth.code-too-soon', 'A new code was printed less than a minute ago.'))
    await asked('code')

    action('Get a new code').click()
    await flushPromises()

    expect(router.currentRoute.value.name).toBe('sign-in-local')
  })

  it('stays, and says why, when no code was printed', async () => {
    fake.answer('POST /auth/local/code', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    await asked('code')

    action('Get a new code').click()
    await flushPromises()

    expect(dialog()!.querySelector('[role="alert"]')!.textContent).toBe('Something went wrong on the platform\'s side.')
    expect(router.currentRoute.value.path).toBe('/settings/members')

    action('Cancel').click()
    await vi.waitFor(() => expect(dialog()).toBeNull())
    useStepUp().before('role-1', vi.fn())
    await flushPromises()
    expect(dialog()!.querySelector('[role="alert"]')).toBeNull()
  })

  it('closes when the page changes under it, as with the browser\'s Back', async () => {
    await asked('provider')

    await router.push('/sign-in/local')

    await vi.waitFor(() => expect(dialog()).toBeNull())
  })
})
