import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import CodeField from '~/components/CodeField.vue'
import DoorSeats from '~/components/DoorSeats.vue'
import ProjectFrame from '~/components/ProjectFrame.vue'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { localTime } from '~/lib/words/values'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import DeviceSignInPage from './DeviceSignInPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const person = (role: string, permissions: string[]) => ({ name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada', mode: 'oidc' as const, role, permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const project = { slug: 'example-project', name: 'Example', repository: 'https://github.com/example/project', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }
const triager = person('triager', ['runs.upload'])
const viewer = person('viewer', ['runs.read'])
const archived = { ...project, slug: 'archived-project', name: 'Archived', archivedAt: '2026-12-02T09:00:00Z' }

const checkPath = 'POST /v1/projects/example-project/device-sign-ins/check'
const decidePath = 'POST /v1/projects/example-project/device-sign-ins'
const unknownTitle = 'No sign-in waits for this code at this project: check the code on your terminal, or start again.'
const unknown = problem(404, 'device.unknown-code', unknownTitle)
const expiresAt = '2026-12-14T10:10:00Z'

let fake: ReturnType<typeof fakePlatform>
const mounted: Array<{ unmount: () => void }> = []

async function page(path = '/projects/example-project/device') {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects/:project/device', name: 'device', component: DeviceSignInPage },
      { path: '/', name: 'projects', component: { render: () => null } },
    ],
  })
  await router.push(path)
  // The shell loads the list, once, before any page reads it.
  await useProjects().load()
  const wrapper = mount(DeviceSignInPage, { global: { plugins: [router] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}

type Wrapper = Awaited<ReturnType<typeof page>>['wrapper']

const field = (wrapper: Wrapper) => wrapper.find('input#device-code')
const buttons = (wrapper: Wrapper) => wrapper.findAll('button').map(button => button.text())

async function typeCode(wrapper: Wrapper, code = 'wdjb-mjht') {
  await field(wrapper).setValue(code)
  await wrapper.find('form').trigger('submit')
  await flushPromises()
}

async function press(wrapper: Wrapper, name: string) {
  await wrapper.findAll('button').find(button => button.text() === name)!.trigger('click')
  await flushPromises()
}

/** Types a code the platform knows, which opens the second step. */
async function review(wrapper: Wrapper, startedAt = new Date(Date.now() - 150_000).toISOString()) {
  fake.answer(checkPath, { body: { startedAt } })
  await typeCode(wrapper)
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().config.value = platformConfig()
  useProjects().reset()
  useSession().me.value = triager
  fake.answer('GET /v1/projects', { body: [project] })
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
})

describe('deviceSignInPage, the first step', () => {
  it('asks for the code the terminal shows, with the lead, a field and one button, which is Continue', async () => {
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Allow a submission')
    expect(wrapper.text()).toContain('quorum-runner on a terminal asks to submit results to Example as you, for 10 minutes. Type the code it shows, then allow it only if you started it on your own machine.')
    expect(wrapper.find('label[for="device-code"]').text()).toBe('Code')
    expect(wrapper.text()).toContain('8 letters; the dash is optional.')
    expect(buttons(wrapper)).toEqual(['Continue'])
    expect(wrapper.find('button').attributes('type')).toBe('submit')
  })

  it('takes the code as a code is typed: no autofill, capital letters on a phone, no spell check and nine characters, in mono', async () => {
    const { wrapper } = await page()
    const input = field(wrapper)

    expect(input.attributes('autocomplete')).toBe('off')
    expect(input.attributes('autocapitalize')).toBe('characters')
    expect(input.attributes('spellcheck')).toBe('false')
    expect(input.attributes('maxlength')).toBe('9')
    expect(input.classes()).toContain('font-mono')
    expect(input.attributes('aria-describedby')).toBe('device-code-help')
  })

  it('is centred on the ground, with the bar and no seats, and its code field the sign-in\'s', async () => {
    const { wrapper } = await page()

    expect(wrapper.find('.qp-sheet').exists()).toBe(false)
    expect(wrapper.findAllComponents(DoorSeats)).toHaveLength(0)
    expect(wrapper.findAllComponents(CodeField)).toHaveLength(1)
    expect(wrapper.findComponent(ProjectFrame).props('centred')).toBe(true)
    expect(wrapper.find('h1').element.closest('.text-center')).not.toBeNull()
    expect(wrapper.find('#device-continue').classes()).toContain('min-h-13')
  })

  it('puts the focus on the field when the page opens', async () => {
    const { wrapper } = await page()

    expect(document.activeElement).toBe(field(wrapper).element)
  })

  it('draws the project\'s name as the text it is', async () => {
    fake.answer('GET /v1/projects', { body: [{ ...project, name: `Exam${String.fromCharCode(0x202E)}ple` }] })

    const { wrapper } = await page()

    expect(wrapper.text()).toContain('results to Exam<U+202E>ple as you')
  })

  it('checks the code in the body of a request that changes nothing, and decides nothing', async () => {
    const { wrapper } = await page()

    await review(wrapper)

    const [asked] = fake.made(checkPath)
    expect(await asked!.json()).toEqual({ userCode: 'wdjb-mjht' })
    expect(asked!.headers.get('X-Quorum-Platform')).toBe('1')
    // The code is in no address: not of the check, and not of any other request the page made.
    expect(fake.requests.map(request => request.url).filter(url => /wdjb/i.test(url))).toEqual([])
    expect(fake.made(decidePath)).toHaveLength(0)
  })

  it.each([
    ['no sign-in waits for it, as the platform says', unknown, unknownTitle],
    ['the person typed too many wrong codes', problem(429, 'request.throttled', 'Too many wrong codes: try again after the time Retry-After gives.'), 'Too many codes tried: wait a few minutes.'],
    ['the platform fails', problem(500, 'internal', 'Something went wrong on the platform\'s side.'), 'Something went wrong on the platform\'s side.'],
  ])('says under the field, in words, that %s, and puts the focus on the field, which names it', async (_, answer, words) => {
    fake.answer(checkPath, answer)
    const { wrapper } = await page()

    await typeCode(wrapper, 'bcdf-ghjk')

    const error = wrapper.find('#device-code-error')
    expect(error.text()).toBe(words)
    expect(error.attributes('role')).toBe('alert')
    expect(field(wrapper).attributes('aria-invalid')).toBe('true')
    expect(field(wrapper).attributes('aria-describedby')).toBe('device-code-error device-code-help')
    expect(document.activeElement).toBe(field(wrapper).element)
    expect((field(wrapper).element as HTMLInputElement).value).toBe('bcdf-ghjk')
    expect(buttons(wrapper)).toEqual(['Continue'])
  })

  it('says under the field that the platform did not answer, when no answer came', async () => {
    const { wrapper } = await page()
    platform.current = () => Promise.reject(new TypeError('Failed to fetch'))

    await typeCode(wrapper)

    expect(wrapper.find('#device-code-error').text()).toBe('The platform did not answer: Failed to fetch. Try again.')
  })

  it('takes the words away once the code is typed again, and a right one then opens the second step', async () => {
    fake.answer(checkPath, unknown)
    const { wrapper } = await page()
    await typeCode(wrapper, 'bcdf-ghjk')

    await review(wrapper)

    expect(wrapper.find('#device-code-error').exists()).toBe(false)
    expect(wrapper.find('[data-step="review"]').exists()).toBe(true)
  })

  it('sends nothing for a field with no code in it', async () => {
    const { wrapper } = await page()

    await typeCode(wrapper, '   ')

    expect(fake.made(checkPath)).toHaveLength(0)
  })
})

describe('deviceSignInPage, the second step', () => {
  it('says what the terminal asks, as whom and when it began, then to allow it only if the person started it', async () => {
    const { wrapper } = await page()

    await review(wrapper)

    const step = wrapper.find('[data-step="review"]')
    expect(step.find('p').text()).toBe('quorum-runner asks to submit results to Example as Ada for 10 minutes. It was started 2m ago.')
    expect(step.text()).toContain('Allow it only if you started it yourself, on your own machine.')
    expect(wrapper.find('h1').text()).toBe('Allow a submission')
  })

  it('has Allow and Deny as plain buttons, in a page that holds no form and no field, and neither is the default', async () => {
    const { wrapper } = await page()

    await review(wrapper)

    expect(buttons(wrapper)).toEqual(['Allow', 'Deny'])
    expect(wrapper.findAll('button').map(button => button.attributes('type'))).toEqual(['button', 'button'])
    expect(wrapper.find('form').exists()).toBe(false)
    expect(wrapper.find('input').exists()).toBe(false)
    expect(document.activeElement?.tagName).not.toBe('BUTTON')
  })

  it('has Allow and Deny of one height', async () => {
    const { wrapper } = await page()

    await review(wrapper)

    expect(['#device-allow', '#device-deny'].map(id => wrapper.find(id).classes().includes('min-h-13'))).toEqual([true, true])
  })

  it('puts the focus on the first sentence when it appears, and not on a button', async () => {
    const { wrapper } = await page()

    await review(wrapper)

    expect(document.activeElement).toBe(wrapper.find('[data-step="review"] p').element)
    expect(document.activeElement?.tagName).toBe('P')
  })

  it('draws the person and the project as the text they are', async () => {
    useSession().me.value = { ...triager, name: `Ad${String.fromCharCode(0x202E)}a` }
    const { wrapper } = await page()

    await review(wrapper)

    expect(wrapper.find('[data-step="review"] p').text()).toContain('as Ad<U+202E>a for 10 minutes')
  })

  it('allows the code, and says who the terminal submits as and until when, with the focus on that heading', async () => {
    fake.answer(decidePath, { body: { decision: 'allowed', expiresAt } })
    const { wrapper } = await page()
    await review(wrapper)

    await press(wrapper, 'Allow')

    expect(await fake.made(decidePath)[0]!.json()).toEqual({ userCode: 'wdjb-mjht', decision: 'allow' })
    expect(fake.made(decidePath)[0]!.headers.get('X-Quorum-Platform')).toBe('1')
    const heading = wrapper.find('h2')
    expect(heading.text()).toBe(`Allowed. Go back to your terminal: it submits as Ada until ${localTime(new Date(expiresAt))}.`)
    expect(document.activeElement).toBe(heading.element)
    expect(wrapper.find('button').exists()).toBe(false)
    expect(wrapper.find('input').exists()).toBe(false)
  })

  it('denies the code at once, with nothing more to ask, and says the terminal\'s request ends, with the focus on that heading', async () => {
    fake.answer(decidePath, { body: { decision: 'denied', expiresAt } })
    const { wrapper } = await page()
    await review(wrapper)

    await press(wrapper, 'Deny')

    expect(await fake.made(decidePath)[0]!.json()).toEqual({ userCode: 'wdjb-mjht', decision: 'deny' })
    expect(fake.made(decidePath)).toHaveLength(1)
    const heading = wrapper.find('h2')
    expect(heading.text()).toBe('Denied. The terminal\'s request ends.')
    expect(document.activeElement).toBe(heading.element)
    expect(wrapper.find('[role="dialog"], [role="alertdialog"]').exists()).toBe(false)
    expect(wrapper.find('button').exists()).toBe(false)
  })

  it('sends the code to the decision from this step alone: the first step sent it to the check', async () => {
    fake.answer(decidePath, { body: { decision: 'allowed', expiresAt } })
    const { wrapper } = await page()

    await review(wrapper)
    expect(fake.made(decidePath)).toHaveLength(0)
    await press(wrapper, 'Allow')

    expect(fake.made(checkPath)).toHaveLength(1)
    expect(fake.made(decidePath)).toHaveLength(1)
  })

  it.each([
    ['ended meanwhile', unknown, unknownTitle],
    ['was tried too often', problem(429, 'request.throttled', 'Too many wrong codes: try again after the time Retry-After gives.'), 'Too many codes tried: wait a few minutes.'],
  ])('goes back to the first step, with the words under the field, when the code %s', async (_, answer, words) => {
    fake.answer(decidePath, answer)
    const { wrapper } = await page()
    await review(wrapper)

    await press(wrapper, 'Allow')

    expect(wrapper.find('[data-step="review"]').exists()).toBe(false)
    expect(wrapper.find('#device-code-error').text()).toBe(words)
    expect(field(wrapper).attributes('aria-invalid')).toBe('true')
    expect(document.activeElement).toBe(field(wrapper).element)
    expect(buttons(wrapper)).toEqual(['Continue'])
  })

  it('stays on the second step, and says so in an alert, when the platform fails, so that the person may press again', async () => {
    fake.answer(decidePath, problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const { wrapper } = await page()
    await review(wrapper)

    await press(wrapper, 'Allow')

    expect(buttons(wrapper)).toEqual(['Allow', 'Deny'])
    expect(wrapper.find('[data-step="review"] [role="alert"]').text()).toBe('Something went wrong on the platform\'s side.')
  })

  it('has the buttons ignore a second press while the first is answered', async () => {
    let answer!: () => void
    platform.current = async (request) => {
      if (request.method === 'POST' && new URL(request.url).pathname.endsWith('/device-sign-ins')) {
        await new Promise<void>((resolve) => { answer = resolve })
        return new Response(JSON.stringify({ decision: 'allowed', expiresAt }), { status: 200, headers: { 'content-type': 'application/json' } })
      }
      return fake.fetch(request)
    }
    const { wrapper } = await page()
    await review(wrapper)

    await wrapper.findAll('button')[0]!.trigger('click')
    await wrapper.findAll('button')[0]!.trigger('click')
    await wrapper.findAll('button')[1]!.trigger('click')
    answer()
    await flushPromises()

    expect(wrapper.find('h2').text()).toContain('Allowed.')
  })
})

describe('deviceSignInPage, what takes the form away', () => {
  it('names the roles that can, in place of the form, to a role without runs.upload, and asks nothing', async () => {
    useSession().me.value = viewer

    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Allow a submission')
    expect(wrapper.text()).toContain('Your role, viewer, cannot submit results: a triager or an admin can.')
    expect(wrapper.find('form').exists()).toBe(false)
    expect(wrapper.find('input').exists()).toBe(false)
    expect(wrapper.find('button').exists()).toBe(false)
    expect(fake.made(checkPath)).toHaveLength(0)
    expect(fake.made(decidePath)).toHaveLength(0)
  })

  it('draws no form for an archived project, whose banner the shell draws, and asks nothing', async () => {
    fake.answer('GET /v1/projects', { body: [archived] })

    const { wrapper } = await page('/projects/archived-project/device')

    expect(wrapper.find('h1').text()).toBe('Allow a submission')
    expect(wrapper.find('form').exists()).toBe(false)
    expect(wrapper.find('input').exists()).toBe(false)
    expect(wrapper.find('button').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('Type the code it shows')
  })

  it('says a project the list does not hold is none, and offers the projects, never another project in its place', async () => {
    const { wrapper } = await page('/projects/not-there/device')

    expect(wrapper.find('h1').text()).toBe('No such project: not-there is not one you can read.')
    expect(wrapper.find('form').exists()).toBe(false)
    expect(wrapper.find('a').attributes('href')).toBe('/')
  })

  it('says the projects did not load, and draws no form', async () => {
    useProjects().reset()
    fake.answer('GET /v1/projects', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))

    const { wrapper } = await page()

    expect(wrapper.find('form').exists()).toBe(false)
    expect(wrapper.text()).toContain('Something went wrong on the platform\'s side.')
  })
})
