import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import TeamDialog from './TeamDialog.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const payments = { slug: 'payments', name: 'Payments', people: 0, projects: 0 }
let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

async function dialog(props: Record<string, unknown> = {}) {
  mounted = mount(TeamDialog, { props: { open: false, ...props }, attachTo: document.body })
  await mounted.setProps({ open: true })
  await flushPromises()
  return mounted
}
const content = () => document.body.querySelector('[role="dialog"]')
const field = (id: string) => document.body.querySelector<HTMLInputElement>(`[role="dialog"] #${id}`)!
const button = (name: string) => [...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(candidate => candidate.textContent?.trim() === name)!
const labels = () => [...document.body.querySelectorAll('[role="dialog"] label')].map(label => label.textContent?.trim())

async function type(id: string, value: string) {
  field(id).value = value
  field(id).dispatchEvent(new Event('input', { bubbles: true }))
  await flushPromises()
}
async function submit() {
  document.body.querySelector('[role="dialog"] form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await flushPromises()
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().config.value = platformConfig()
  useSession().me.value = { name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc', role: 'triager', permissions: [], projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }
  fake.answer('POST /v1/teams', { status: 201, body: payments })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('teamDialog', () => {
  it('is a dialog named New team, with a name and a slug that follows it until a person writes their own', async () => {
    await dialog()
    expect(document.getElementById(content()!.getAttribute('aria-labelledby')!)?.textContent).toBe('New team')
    expect(labels()).toEqual(['Name', 'Slug'])
    expect(document.getElementById(field('team-slug').getAttribute('aria-describedby')!)!.textContent).toBe('Lower-case letters, digits, dots, underscores and hyphens. It never changes.')

    await type('team-name', 'Payments & refunds')
    expect(field('team-slug').value).toBe('payments-refunds')
    await type('team-slug', 'pay')
    await type('team-name', 'Payments')

    expect(field('team-slug').value).toBe('pay')
  })

  it('makes the team with what the fields hold, closes and hands it over', async () => {
    const wrapper = await dialog()
    await type('team-name', 'Payments')

    await submit()

    expect(await fake.made('POST /v1/teams')[0]!.json()).toEqual({ name: 'Payments', slug: 'payments' })
    expect(wrapper.emitted('saved')).toEqual([[payments]])
    expect(wrapper.emitted('update:open')?.at(-1)).toEqual([false])
  })

  it('says a slug that is taken under the slug, and stays open', async () => {
    fake.answer('POST /v1/teams', problem(409, 'team.slug-taken', 'A team has this slug already.'))
    const wrapper = await dialog()
    await type('team-name', 'Payments')

    await submit()

    expect(field('team-slug').getAttribute('aria-invalid')).toBe('true')
    expect(field('team-slug').getAttribute('aria-describedby')).toContain('team-slug-error')
    expect(document.getElementById('team-slug-error')!.textContent?.trim()).toBe('A team has this slug already.')
    expect(content()).not.toBeNull()
    expect(wrapper.emitted('saved')).toBeUndefined()
  })

  it('says any other refusal under the fields, and which role can to one that cannot', async () => {
    fake.answer('POST /v1/teams', problem(403, 'authz.denied', 'Your role cannot do this.'))
    await dialog()
    await type('team-name', 'Payments')

    await submit()

    expect(content()!.querySelector('form > [role="alert"]')!.textContent?.trim()).toBe('Your role, triager, cannot change a team: an admin can.')
  })

  it('renames a team: its name alone, and its slug never', async () => {
    fake.answer('PATCH /v1/teams/payments', { body: { ...payments, name: 'Refunds' } })
    const wrapper = await dialog({ team: payments })
    expect(document.getElementById(content()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Rename Payments')
    expect(labels()).toEqual(['Name'])
    expect(field('team-name').value).toBe('Payments')
    await type('team-name', 'Refunds')

    await submit()

    expect(await fake.made('PATCH /v1/teams/payments')[0]!.json()).toEqual({ name: 'Refunds' })
    expect(wrapper.emitted('saved')).toEqual([[{ ...payments, name: 'Refunds' }]])
  })

  it('starts anew each time it opens', async () => {
    const wrapper = await dialog()
    await type('team-name', 'Payments')
    await type('team-slug', 'pay')
    await wrapper.setProps({ open: false })
    await wrapper.setProps({ open: true })
    await flushPromises()

    expect([field('team-name').value, field('team-slug').value]).toEqual(['', ''])
    await type('team-name', 'Core')
    expect(field('team-slug').value).toBe('core')
    expect(button('Create the team').getAttribute('type')).toBe('submit')
  })
})
