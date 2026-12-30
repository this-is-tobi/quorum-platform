import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import CodeField from '~/components/CodeField.vue'
import DoorSeats from '~/components/DoorSeats.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import { useSession } from '~/composables/useSession'
import { fakePlatform, problem } from '~/test/platform'
import LocalSignInPage from './LocalSignInPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const admin = { name: 'Local admin', issuerHost: '', subject: 'admin', mode: 'local', role: 'admin', permissions: [], projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'code' as const } }
let fake: ReturnType<typeof fakePlatform>

async function page(location = '/sign-in/local') {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/sign-in/local', component: LocalSignInPage }, { path: '/:path(.*)*', component: { render: () => null } }],
  })
  await router.push(location)
  const wrapper = mount(LocalSignInPage, { global: { plugins: [router] } })
  await flushPromises()
  return { wrapper, router }
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  fake.answer('GET /v1/config', { body: { version: '0.1.0', mode: 'local', issuerHost: '', quorum: { first: '0.18.0', last: '0.22.0' }, cspReportOnly: false } })
})

describe('localSignInPage', () => {
  it('asks for the code the console shows', async () => {
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Sign in on this machine')
    expect(wrapper.text()).toContain('Enter the code the platform printed on its console.')
    expect(wrapper.find('label').text()).toBe('One-time code')
    expect(wrapper.findAll('button').map(button => button.text())).toEqual(['Sign in', 'Print a new code'])
  })

  it('signs in with the code, reads who is signed in, and goes where the person was going', async () => {
    fake.answer('POST /auth/local', { status: 204 })
    fake.answer('GET /v1/me', { body: admin })
    const { wrapper, router } = await page('/sign-in/local?return=%2Fupload')

    await wrapper.find('input').setValue('ABCD-EFGH-JKMN')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(await fake.made('POST /auth/local')[0]!.json()).toEqual({ code: 'ABCD-EFGH-JKMN' })
    expect(fake.made('POST /auth/local')[0]!.headers.get('X-Quorum-Platform')).toBe('1')
    expect(useSession().me.value).toEqual(admin)
    expect(router.currentRoute.value.fullPath).toBe('/upload')
  })

  it('asks a person signed in to confirm it is them, and has a way back to where they were', async () => {
    useSession().me.value = { ...admin, mode: 'local' as const }
    fake.answer('POST /auth/local', { status: 204 })
    fake.answer('GET /v1/me', { body: admin })
    const { wrapper, router } = await page('/sign-in/local?step-up=true&return=%2Fsettings%2Fmembers%3Fq%3Da')

    expect(wrapper.find('h1').text()).toBe('Confirm it is you')
    expect(wrapper.text()).toContain('Enter the code the platform printed on its console.')
    expect(wrapper.findAll('a').map(link => [link.text(), link.attributes('href')])).toEqual([['Go back', '/settings/members?q=a']])

    await wrapper.find('input').setValue('ABCD-EFGH-JKMN')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(router.currentRoute.value.fullPath).toBe('/settings/members?q=a')
  })

  it('has no way back for a person signed out, who has nowhere to be', async () => {
    const { wrapper } = await page('/sign-in/local?step-up=true&return=%2Fsettings%2Fmembers')

    expect(wrapper.find('h1').text()).toBe('Sign in on this machine')
    expect(wrapper.find('a').exists()).toBe(false)
  })

  it('says a code is not valid in the platform\'s own words, and stays', async () => {
    fake.answer('POST /auth/local', problem(401, 'auth.code-invalid', 'That code is not valid: it may be used, expired or mistyped.'))
    const { wrapper, router } = await page()

    await wrapper.find('input').setValue('nope')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="status"]').text()).toBe('That code is not valid: it may be used, expired or mistyped.')
    expect(router.currentRoute.value.fullPath).toBe('/sign-in/local')
  })

  it('prints a new code, and says where it is', async () => {
    fake.answer('POST /auth/local/code', { status: 204 })
    const { wrapper } = await page()

    await wrapper.findAll('button')[1]!.trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="status"]').text()).toBe('A new code is on the console.')
  })

  it('says a code was printed less than a minute ago, in the platform\'s words', async () => {
    fake.answer('POST /auth/local/code', problem(429, 'auth.code-too-soon', 'A new code was printed less than a minute ago.'))
    const { wrapper } = await page()

    await wrapper.findAll('button')[1]!.trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="status"]').text()).toBe('A new code was printed less than a minute ago.')
  })

  it('says the session ended when the address says it did, in a sheet over the form', async () => {
    const { wrapper } = await page('/sign-in/local?ended=1')

    const notice = wrapper.findComponent(ProblemNotice)
    expect(notice.find('[role="alert"]').text()).toBe('Your session ended: sign in again.')
    expect(notice.find('button').exists()).toBe(false)
    expect(wrapper.html().indexOf('data-slot="alert"')).toBeLessThan(wrapper.html().indexOf('<form'))
    expect(wrapper.find('[role="status"]').text()).toBe('')
  })

  it('keeps saying that the session ended while it says what became of the code, so that the form stays where it is', async () => {
    fake.answer('POST /auth/local', problem(401, 'auth.code-invalid', 'That code is not valid.'))
    const { wrapper } = await page('/sign-in/local?ended=1')
    const sheet = wrapper.find('[role="alert"]').element

    await wrapper.find('input').setValue('nope')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    // The same element with the same words: a screen reader says them once.
    expect(wrapper.find('[role="alert"]').element).toBe(sheet)
    expect(sheet.textContent?.trim()).toBe('Your session ended: sign in again.')
    expect(wrapper.find('[role="status"]').text()).toBe('That code is not valid.')
  })

  it('opens on the door\'s seats, with a code field of its own that cuts nothing a person pastes', async () => {
    const { wrapper } = await page()

    expect(wrapper.findAllComponents(DoorSeats)).toHaveLength(1)
    expect(wrapper.findAllComponents(CodeField)).toHaveLength(1)
    const input = wrapper.find('input')
    expect(input.attributes('maxlength')).toBeUndefined()
    expect(input.attributes('autocapitalize')).toBe('characters')
    expect(input.attributes('spellcheck')).toBe('false')
    expect(input.attributes('required')).toBeDefined()
    expect(wrapper.find('button[type="submit"]').classes()).toContain('min-h-13')
  })

  it('asks for the code in mono, as a one-time code the browser may fill, and offers a new one as the outline button beside it', async () => {
    const { wrapper } = await page()
    const input = wrapper.find('input')

    expect(input.classes()).toContain('font-mono')
    expect(input.attributes('autocomplete')).toBe('one-time-code')
    expect(wrapper.findAll('button')[1]!.attributes('data-variant')).toBe('outline')
  })

  it('has the region that says what happened before it says it', async () => {
    const { wrapper } = await page()

    expect(wrapper.find('[role="status"]').exists()).toBe(true)
    expect(wrapper.find('[role="status"]').text()).toBe('')
  })

  it('takes no room for the region while it is empty, so that the card\'s bottom padding is its top\'s, and a margin once it speaks', async () => {
    const { wrapper } = await page()
    const region = wrapper.find('[role="status"]')

    expect(region.classes()).not.toContain('mt-4')
    expect(region.classes()).not.toContain('min-h-5')
    expect(wrapper.find('section').element.lastElementChild).toBe(region.element)

    fake.answer('POST /auth/local/code', { status: 204 })
    await wrapper.findAll('button')[1]!.trigger('click')
    await flushPromises()

    expect(region.classes()).toContain('mt-4')
  })
})
