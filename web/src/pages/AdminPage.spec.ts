import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import { Select } from '~/components/ui/select'
import { useSession } from '~/composables/useSession'
import { useToast } from '~/composables/useToast'
import { fakePlatform, problem } from '~/test/platform'
import AdminPage from './AdminPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Member = components['schemas']['Member']

const person = (role: string, permissions: string[]) => ({ name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada', mode: 'oidc' as const, role, permissions, noAdmin: false })
const admin = person('admin', ['settings.read', 'members.read', 'members.write'])
const member = (id: string, name: string, role: Member['role'], extra: Partial<Member> = {}): Member => ({ id, name, issuerHost: 'keycloak.example.com', subject: name.toLowerCase(), role, lastSeenAt: '2026-12-05T09:00:00Z', ...extra })

const lines = [
  'sign-in: the identity provider at keycloak.example.com, a confidential client with PKCE S256; sessions end after 1h idle and 12h at most',
  'transport: TLS 1.3 from the app\'s own certificate',
  'quorum: reads results of quorum 0.18.0 to 0.19.0 (2 releases held)',
]
const choices = { lines, signIn: {}, transport: {}, quorum: {}, policy: {}, uploads: {} }
const setRole = (id: string) => `PUT /v1/admin/members/${id}`

let fake: ReturnType<typeof fakePlatform>
let mounted: ReturnType<typeof mount> | undefined

async function page(part: 'members' | 'platform' = 'members') {
  mounted = mount(AdminPage, { props: { part }, attachTo: document.body })
  await flushPromises()
  return mounted
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().me.value = admin
  useToast().reset()
  fake.answer('GET /v1/admin/choices', { body: choices })
  fake.answer('GET /v1/admin/members', { body: [member('1', 'Ada', 'admin'), member('2', 'Bob', 'triager', { issuerHost: '', subject: 'bob', lastSeenAt: '2026-11-01T09:00:00Z' }), member('3', 'Cy', 'none')] })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('adminPage', () => {
  it('draws the lines the platform sends of what it chose, as they come, at the platform part and nothing of the members', async () => {
    const wrapper = await page('platform')

    expect(wrapper.find('h1').text()).toBe('What the platform chose')
    expect(wrapper.findAll('ul[aria-label="Choices"] li').map(li => li.text())).toEqual(lines)
    expect(wrapper.find('table').exists()).toBe(false)
  })

  it('names the members part by its heading, with the members and none of the choices', async () => {
    const wrapper = await page('members')

    expect(wrapper.findAll('h1').map(h1 => h1.text())).toEqual(['Members'])
    expect(wrapper.find('ul[aria-label="Choices"]').exists()).toBe(false)
  })

  it('lists the members with their name, identity, role and when they were last seen', async () => {
    const wrapper = await page()

    expect(wrapper.findAll('th').map(th => th.text())).toEqual(['Name', 'Identity', 'Role', 'Last seen'])
    const rows = wrapper.findAll('tbody tr').map(tr => tr.findAll('td').map(td => td.text()))
    expect(rows.map(([name, identity]) => [name, identity])).toEqual([
      ['Ada', 'keycloak.example.com · ada'],
      ['Bob', 'this machine · bob'],
      ['Cy', 'keycloak.example.com · cy'],
    ])
    expect(rows.map(row => row.at(-1))).toEqual([expect.stringMatching(/ago|yesterday|\d{4}-\d\d-\d\d|just now/), expect.stringMatching(/\d{4}-\d\d-\d\d/), expect.stringMatching(/ago|yesterday|\d{4}-\d\d-\d\d|just now/)])
    const selects = wrapper.findAllComponents(Select)
    expect(selects.map(s => [s.props('modelValue'), s.props('options')])).toEqual(Array.from({ length: 3 }, (_, i) => [['admin', 'triager', 'no role'][i], ['viewer', 'triager', 'admin', 'no role']]))
    expect(wrapper.findAll('[role="combobox"]').map(c => c.attributes('aria-label'))).toEqual(['Role of Ada: admin', 'Role of Bob: triager', 'Role of Cy: no role'])
  })

  it('sets a member\'s role and says so', async () => {
    fake.answer(setRole('2'), { body: member('2', 'Bob', 'admin', { issuerHost: '', subject: 'bob' }) })
    const wrapper = await page()

    wrapper.findAllComponents(Select)[1]!.vm.$emit('update:modelValue', 'admin')
    await flushPromises()

    const [sent] = fake.made(setRole('2'))
    expect(await sent!.json()).toEqual({ role: 'admin' })
    expect(toast).toHaveBeenLastCalledWith('Bob is now admin.', expect.anything())
    expect(wrapper.findAllComponents(Select)[1]!.props('modelValue')).toBe('admin')
  })

  it('takes a role away with the words no role', async () => {
    fake.answer(setRole('2'), { body: member('2', 'Bob', 'none') })
    const wrapper = await page()

    wrapper.findAllComponents(Select)[1]!.vm.$emit('update:modelValue', 'no role')
    await flushPromises()

    expect(await fake.made(setRole('2'))[0]!.json()).toEqual({ role: 'none' })
    expect(toast).toHaveBeenLastCalledWith('Bob is now no role.', expect.anything())
  })

  it('keeps the last admin: the platform\'s refusal is shown as it was sent, and the role stays', async () => {
    fake.answer(setRole('1'), problem(409, 'member.last-admin', 'The organization keeps at least one admin.'))
    const wrapper = await page()

    wrapper.findAllComponents(Select)[0]!.vm.$emit('update:modelValue', 'viewer')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toBe('The organization keeps at least one admin.')
    expect(wrapper.findAllComponents(Select)[0]!.props('modelValue')).toBe('admin')
    expect(toast).not.toHaveBeenCalled()
  })

  it('draws a name or an identity with the characters a person could not see made visible', async () => {
    fake.answer('GET /v1/admin/members', { body: [member('1', `Ada${String.fromCharCode(0x202E)}`, 'admin', { subject: `a${String.fromCharCode(0x200B)}da` })] })
    const wrapper = await page()

    const [name, identity] = wrapper.findAll('tbody td')
    expect(name!.text()).toBe('Ada<U+202E>')
    expect(identity!.text()).toBe('keycloak.example.com · a<U+200B>da')
    expect(wrapper.find('[role="combobox"]').attributes('aria-label')).toBe('Role of Ada<U+202E>: admin')
  })

  it('says which role can open the page to a role that cannot, in the one sentence the app composes', async () => {
    useSession().me.value = person('triager', ['findings.read'])
    fake.answer('GET /v1/admin/choices', problem(403, 'authz.denied', 'Your role cannot do this.'))
    fake.answer('GET /v1/admin/members', problem(403, 'authz.denied', 'Your role cannot do this.'))
    const wrapper = await page()

    expect(wrapper.text()).toContain('The admin page did not load: Your role, triager, cannot open the admin page: an admin can. Reload to try again.')
  })

  it('shows any other refusal as the platform sent it', async () => {
    fake.answer('GET /v1/admin/choices', problem(500, 'internal', 'Something went wrong on the platform\'s side; its log holds request abc.'))
    const wrapper = await page()

    expect(wrapper.text()).toContain('The admin page did not load: Something went wrong on the platform\'s side; its log holds request abc. Reload to try again.')
  })
})
