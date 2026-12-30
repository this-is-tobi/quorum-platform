import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { useSession } from '~/composables/useSession'
import { useToast } from '~/composables/useToast'
import { fakePlatform, problem } from '~/test/platform'
import MembersPage from './MembersPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Member = components['schemas']['Member']

const roles = [
  { name: 'viewer', permissions: ['projects.read'] },
  { name: 'triager', permissions: ['projects.read', 'runs.upload'] },
  { name: 'admin', permissions: ['projects.read', 'runs.upload', 'members.read', 'members.write', 'settings.read'] },
]
const person = (role: string, permissions: string[]) => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role, permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const admin = person('admin', ['settings.read', 'members.read', 'members.write'])
const member = (id: string, name: string, role: Member['role'], extra: Partial<Member> = {}): Member => ({ id, name, issuerHost: 'sso.example.com', subject: name.toLowerCase(), role, lastSeenAt: '2026-11-01T09:00:00Z', ...extra })
const hoursAgo = (hours: number) => new Date(Date.now() - hours * 3_600_000).toISOString()

const setRole = (id: string) => `PUT /v1/admin/members/${id}`
const lastAdmin = problem(409, 'member.last-admin', 'The organization keeps at least one admin.')

let fake: ReturnType<typeof fakePlatform>
let mounted: ReturnType<typeof mount> | undefined
let zone: string | undefined

async function page() {
  const component = { render: () => null }
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/settings/members', name: 'members', component }, { path: '/settings/teams', name: 'teams', component }] })
  await router.push('/settings/members')
  mounted = mount(MembersPage, { attachTo: document.body, global: { plugins: [router] } })
  await flushPromises()
  return mounted
}

function answerMembers(people: Member[]) {
  fake.answer('GET /v1/admin/members', { body: people })
}

const lead = (wrapper: ReturnType<typeof mount>) => wrapper.get('h1 + div').text()
const how = 'People appear here after their first sign-in. A role here holds on every project. To give a role on one project, open its settings.'
const teamsLink = (wrapper: ReturnType<typeof mount>) => wrapper.findAll('a').find(link => link.text() === 'Teams')
const selectOf = (wrapper: ReturnType<typeof mount>, name: string) => wrapper.get<HTMLSelectElement>(`select[aria-label^="Role of ${name}: "]`)

async function choose(wrapper: ReturnType<typeof mount>, name: string, word: string) {
  await selectOf(wrapper, name).setValue(word)
  await flushPromises()
}

beforeEach(() => {
  zone = process.env.TZ
  process.env.TZ = 'America/New_York'
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().config.value = { version: '0.2.0', mode: 'oidc', issuerHost: 'sso.example.com', quorum: { first: '0.18.0', last: '0.22.0' }, cspReportOnly: false, roles }
  useSession().me.value = admin
  useToast().reset()
  useAnnouncer().reset()
  answerMembers([member('1', 'Ada', 'admin', { lastSeenAt: hoursAgo(0) }), member('2', 'Bob', 'triager', { issuerHost: '', subject: 'bob', lastSeenAt: hoursAgo(3) }), member('3', 'Cy', 'none')])
})

afterEach(() => {
  Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true })
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
  if (zone === undefined) {
    delete process.env.TZ
  } else {
    process.env.TZ = zone
  }
})

describe('membersPage', () => {
  it('names the page, counts the people and the admins and says how people come to be listed', async () => {
    const wrapper = await page()

    expect(wrapper.findAll('h1').map(h1 => h1.text())).toEqual(['Members'])
    expect(lead(wrapper)).toBe(`3 people, 1 admin. ${how}`)
    expect(fake.made('GET /v1/admin/choices')).toHaveLength(0)
  })

  it('leads to the teams beside the title', async () => {
    const link = teamsLink(await page())!

    expect(link.attributes('href')).toBe('/settings/teams')
    expect(link.element.closest('header')).not.toBeNull()
  })

  it('draws no way to the teams for a role that cannot open them', async () => {
    useSession().me.value = person('triager', ['findings.read'])
    fake.answer('GET /v1/admin/members', problem(403, 'authz.denied', 'Your role cannot do this.'))

    expect(teamsLink(await page())).toBeUndefined()
  })

  it('lists the members with their name, identity, role and when they were last seen', async () => {
    const wrapper = await page()

    expect(wrapper.findAll('th[scope="col"]').map(th => th.text())).toEqual(['Name', 'Identity', 'Role', 'Last seen'])
    const rows = wrapper.findAll('tbody tr')
    expect(rows.map(tr => tr.get('th[scope="row"]').text())).toEqual(['Ada', 'Bob', 'Cy'])
    expect(rows.map(tr => tr.findAll('td')[0]!.get('.font-mono').text())).toEqual(['sso.example.com · ada', 'this machine · bob', 'sso.example.com · cy'])
    expect(rows.map(tr => tr.findAll('td').at(-1)!.text())).toEqual(['just now', '3h ago', '2026-11-01'])
    expect(rows.every(tr => tr.classes().includes('h-(--qp-row)'))).toBe(true)
  })

  it('stacks: the row\'s header heads it and each other cell names its column', async () => {
    const wrapper = await page()

    expect(wrapper.get('table').classes()).toContain('qp-stack')
    expect(wrapper.findAll('tbody tr')[0]!.findAll('td').map(td => td.attributes('data-label'))).toEqual(['Identity', 'Role', 'Last seen'])
  })

  it('draws each time as a time element, with its date and zone in the native title', async () => {
    const wrapper = await page()

    const time = wrapper.findAll('tbody tr')[2]!.get('time')
    expect(time.attributes('datetime')).toBe('2026-11-01T09:00:00.000Z')
    expect(time.attributes('title')).toBe('2026-11-01 04:00 EST')
    expect(time.attributes('tabindex')).toBeUndefined()
  })

  it('draws no words for a person never seen', async () => {
    answerMembers([member('1', 'Ada', 'admin', { lastSeenAt: '' })])

    const wrapper = await page()

    expect(wrapper.findAll('tbody td').at(-1)!.text()).toBe('')
  })

  it('names each role select for its person and gives it the four roles, no role for none', async () => {
    const wrapper = await page()

    const selects = wrapper.findAll('select')
    expect(selects.map(select => select.attributes('aria-label'))).toEqual(['Role of Ada: admin', 'Role of Bob: triager', 'Role of Cy: no role'])
    expect(selects.map(select => select.element.value)).toEqual(['admin', 'triager', 'no role'])
    expect(selects[0]!.findAll('option').map(option => option.text())).toEqual(['viewer', 'triager', 'admin', 'no role'])
  })

  it('names each copy button for its person and copies the identity whole', async () => {
    const writeText = vi.fn(async () => undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    const wrapper = await page()

    const buttons = wrapper.findAll('button[aria-label^="Copy"]')
    expect(buttons.map(button => [button.text(), button.attributes('aria-label')])).toEqual([
      ['Copy', 'Copy Ada\'s identity'],
      ['Copy', 'Copy Bob\'s identity'],
      ['Copy', 'Copy Cy\'s identity'],
    ])
    await buttons[1]!.trigger('click')
    await flushPromises()

    expect(writeText).toHaveBeenCalledExactlyOnceWith('this machine · bob')
    expect(useAnnouncer().message.value).toBe('Copied.')
  })

  it('draws the identity whole and selectable with one click', async () => {
    const subject = 'a'.repeat(80)
    answerMembers([member('1', 'Ada', 'admin', { subject })])

    const wrapper = await page()

    const identity = wrapper.get('tbody .font-mono')
    expect(identity.text()).toBe(`sso.example.com · ${subject}`)
    expect(identity.classes()).toContain('select-all')
  })

  it('sets a member\'s role, says so in a toast and shows the role the platform answers', async () => {
    fake.answer(setRole('2'), { body: member('2', 'Bob', 'admin', { issuerHost: '', subject: 'bob' }) })
    const wrapper = await page()

    await choose(wrapper, 'Bob', 'admin')

    const [sent] = fake.made(setRole('2'))
    expect(await sent!.json()).toEqual({ role: 'admin' })
    expect(toast).toHaveBeenLastCalledWith('Bob is now admin.', expect.objectContaining({ icon: expect.anything() }))
    expect(selectOf(wrapper, 'Bob').attributes('aria-label')).toBe('Role of Bob: admin')
    expect(lead(wrapper)).toBe(`3 people, 2 admins. ${how}`)
  })

  it('takes a role away with the words no role, and says the person has none now', async () => {
    fake.answer(setRole('2'), { body: member('2', 'Bob', 'none') })
    const wrapper = await page()

    await choose(wrapper, 'Bob', 'no role')

    expect(await fake.made(setRole('2'))[0]!.json()).toEqual({ role: 'none' })
    expect(toast).toHaveBeenLastCalledWith('Bob has no role now.', expect.objectContaining({ icon: expect.anything() }))
  })

  it('asks who is signed in again when the signed-in person\'s own role changed, so that the page follows the role they hold now', async () => {
    answerMembers([member('1', 'Ada', 'admin', { lastSeenAt: hoursAgo(0) }), member('2', 'Bob', 'admin', { issuerHost: '', subject: 'bob' })])
    fake.answer(setRole('1'), { body: member('1', 'Ada', 'viewer') })
    fake.answer('GET /v1/me', { body: person('viewer', ['projects.read', 'members.read']) })
    const wrapper = await page()
    expect(fake.made('GET /v1/me')).toHaveLength(0)

    await choose(wrapper, 'Ada', 'viewer')

    expect(fake.made('GET /v1/me')).toHaveLength(1)
    expect(useSession().me.value?.role).toBe('viewer')
    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.findAll('tbody tr').map(tr => tr.findAll('td')[1]!.text())).toEqual(['viewer', 'admin'])
    expect(document.activeElement).toBe(wrapper.get('input[type="search"]').element)
  })

  it('leaves the session as it is when another person\'s role changed', async () => {
    fake.answer(setRole('2'), { body: member('2', 'Bob', 'admin', { issuerHost: '', subject: 'bob' }) })
    const wrapper = await page()

    await choose(wrapper, 'Bob', 'admin')

    expect(fake.made('GET /v1/me')).toHaveLength(0)
    expect(useSession().me.value?.role).toBe('admin')
  })

  it('asks nothing when the role chosen is the one held', async () => {
    const wrapper = await page()

    await choose(wrapper, 'Bob', 'triager')

    expect(fake.made(setRole('2'))).toHaveLength(0)
  })

  it('keeps the last admin: the refusal is under that person\'s select, tied to it, and the select shows the role held', async () => {
    fake.answer(setRole('1'), lastAdmin)
    const wrapper = await page()

    await choose(wrapper, 'Ada', 'viewer')

    const select = selectOf(wrapper, 'Ada')
    const refusal = wrapper.get(`#${select.attributes('aria-describedby')}`)
    expect(refusal.text()).toBe('The organization keeps at least one admin.')
    expect(refusal.attributes('role')).toBe('alert')
    expect(select.element.value).toBe('admin')
    expect(select.attributes('aria-label')).toBe('Role of Ada: admin')
    expect(select.attributes('aria-invalid')).toBe('true')
    expect(wrapper.findAll('[role="alert"]')).toHaveLength(1)
    expect(wrapper.findAll('tbody tr')[0]!.find('[role="alert"]').exists()).toBe(true)
    expect(toast).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(select.element)
  })

  it('takes the refusal away when the person chooses again, and from the others\' selects it never reaches', async () => {
    fake.answer(setRole('1'), lastAdmin)
    fake.answer(setRole('2'), { body: member('2', 'Bob', 'viewer', { issuerHost: '', subject: 'bob' }) })
    const wrapper = await page()
    await choose(wrapper, 'Ada', 'viewer')
    expect(selectOf(wrapper, 'Bob').attributes('aria-describedby')).toBeUndefined()

    await choose(wrapper, 'Bob', 'viewer')

    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(selectOf(wrapper, 'Ada').attributes('aria-describedby')).toBeUndefined()
  })

  it('says a role that did not reach the platform, under the select, with the role held', async () => {
    fake.answer(setRole('2'), problem(500, 'internal', 'Something went wrong on the platform\'s side; its log holds request abc.'))
    const wrapper = await page()

    await choose(wrapper, 'Bob', 'viewer')

    expect(wrapper.get('[role="alert"]').text()).toBe('Something went wrong on the platform\'s side; its log holds request abc.')
    expect(selectOf(wrapper, 'Bob').element.value).toBe('triager')
  })

  it('says which role can set one to a role that cannot, in the one sentence the app composes', async () => {
    fake.answer(setRole('2'), problem(403, 'authz.denied', 'Your role cannot do this.'))
    const wrapper = await page()

    await choose(wrapper, 'Bob', 'viewer')

    expect(wrapper.get('[role="alert"]').text()).toBe('Your role, admin, cannot set a role: an admin can.')
  })

  it('draws a name or an identity with the characters a person could not see made visible', async () => {
    answerMembers([member('1', `Ada${String.fromCharCode(0x202E)}`, 'admin', { subject: `a${String.fromCharCode(0x200B)}da` })])

    const wrapper = await page()

    expect(wrapper.get('tbody th').text()).toBe('Ada<U+202E>')
    expect(wrapper.get('tbody .font-mono').text()).toBe('sso.example.com · a<U+200B>da')
    expect(wrapper.get('select').attributes('aria-label')).toBe('Role of Ada<U+202E>: admin')
    expect(wrapper.get('button[aria-label^="Copy"]').attributes('aria-label')).toBe('Copy Ada<U+202E>\'s identity')
  })

  describe('the search', () => {
    it('filters the loaded list by name and by identity', async () => {
      const wrapper = await page()
      const search = wrapper.get('input[type="search"]')
      expect(search.attributes('aria-label')).toBe('Search people')

      await search.setValue('bo')
      expect(wrapper.findAll('tbody th').map(th => th.text())).toEqual(['Bob'])

      await search.setValue('this machine')
      expect(wrapper.findAll('tbody th').map(th => th.text())).toEqual(['Bob'])

      await search.setValue('SSO.EXAMPLE')
      expect(wrapper.findAll('tbody th').map(th => th.text())).toEqual(['Ada', 'Cy'])
      expect(fake.made('GET /v1/admin/members')).toHaveLength(1)
    })

    it('says no person matches, and a button empties the search and gives the focus back to it', async () => {
      const wrapper = await page()
      const search = wrapper.get('input[type="search"]')
      await search.setValue('nobody')

      expect(wrapper.text()).toContain('No person matches this search.')
      expect(wrapper.find('table').exists()).toBe(false)
      const clear = wrapper.findAll('button').find(button => button.text() === 'Clear the search')!
      await clear.trigger('click')
      await flushPromises()

      expect(wrapper.findAll('tbody th')).toHaveLength(3)
      expect((search.element as HTMLInputElement).value).toBe('')
      expect(document.activeElement).toBe(search.element)
    })

    it('counts every person, not those the search shows', async () => {
      const wrapper = await page()

      await wrapper.get('input[type="search"]').setValue('bo')

      expect(lead(wrapper)).toBe(`3 people, 1 admin. ${how}`)
    })
  })

  describe('one person', () => {
    beforeEach(() => {
      answerMembers([member('1', 'Ada', 'admin')])
    })

    it('says 1 person, keeps the table and tells how to invite colleagues', async () => {
      const wrapper = await page()

      expect(lead(wrapper)).toBe(`1 person, 1 admin. ${how}`)
      expect(wrapper.findAll('tbody tr')).toHaveLength(1)
      expect(wrapper.text()).toContain('Invite colleagues: they appear here after their first sign-in.')
    })

    it('says no invitation to an organization of several', async () => {
      answerMembers([member('1', 'Ada', 'admin'), member('2', 'Bob', 'viewer')])

      expect((await page()).text()).not.toContain('Invite colleagues')
    })
  })

  describe('a role that may read and not write', () => {
    it('says each role in words, with no select and no word of change', async () => {
      useSession().me.value = person('viewer', ['members.read'])

      const wrapper = await page()

      expect(wrapper.find('select').exists()).toBe(false)
      expect(wrapper.findAll('tbody tr').map(tr => tr.findAll('td')[1]!.text())).toEqual(['admin', 'triager', 'no role'])
    })
  })

  describe('while it loads and when it did not', () => {
    it('says the members did not load, in the frame\'s error with a Reload that asks again', async () => {
      fake.answer('GET /v1/admin/members', problem(500, 'internal', 'Something went wrong on the platform\'s side; its log holds request abc.'))
      const wrapper = await page()

      expect(wrapper.text()).toContain('The members did not load: Something went wrong on the platform\'s side; its log holds request abc. Reload to try again.')
      expect(wrapper.find('table').exists()).toBe(false)
      // With no list there is nothing to count: the lead says how people come to be listed, and no more.
      expect(lead(wrapper)).toBe(how)
      answerMembers([member('1', 'Ada', 'admin')])
      await wrapper.findAll('button').find(button => button.text() === 'Reload')!.trigger('click')
      await flushPromises()

      expect(wrapper.findAll('tbody th').map(th => th.text())).toEqual(['Ada'])
      expect(wrapper.text()).not.toContain('did not load')
    })

    it('says which role can open the page to a role that cannot', async () => {
      useSession().me.value = person('triager', ['findings.read'])
      fake.answer('GET /v1/admin/members', problem(403, 'authz.denied', 'Your role cannot do this.'))

      const wrapper = await page()

      expect(wrapper.text()).toContain('The members did not load: Your role, triager, cannot open the members page: an admin can. Reload to try again.')
    })

    it('reads the members alone: the platform\'s choices are another page\'s call', async () => {
      await page()

      expect(fake.requests.map(request => `${request.method} ${new URL(request.url).pathname}`)).toEqual(['GET /v1/admin/members'])
    })
  })
})
