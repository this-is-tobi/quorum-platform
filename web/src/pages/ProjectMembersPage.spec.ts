import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import ProjectMembersPage from './ProjectMembersPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Members = components['schemas']['ProjectMembers']
type Member = components['schemas']['ProjectMember']

const project = (slug: string, name: string, extra = {}) => ({ slug, name, repository: `https://code.example.com/acme/${slug}`, defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z', ...extra })
const member = (id: string, name: string, role: Member['role'], own: Member['own'], sources: Member['sources']): Member => ({ id, name, issuerHost: 'sso.example.com', subject: name.toLowerCase(), role, own, sources })
const ada = member('1', 'Ada', 'admin', 'viewer', [{ from: 'organization', role: 'admin' }, { from: 'project', role: 'viewer' }])
const bob = member('2', 'Bob', 'triager', 'none', [{ from: 'team', team: { slug: 'payments', name: 'Payments' }, role: 'triager' }])
const cy = member('3', 'Cy', 'none', 'none', [])
const olga = member('4', 'Olga', 'admin', 'admin', [{ from: 'project', role: 'admin' }])
const read = 'GET /v1/projects/api/members'
const set = (id: string) => `PUT /v1/projects/api/members/${id}`
const reads = ['projects.read', 'runs.read', 'findings.read']
const admins = [...reads, 'projects.write', 'members.read', 'members.write', 'settings.write']

let held: Members
let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

async function page(path = '/projects/api/settings/members') {
  const component = { render: () => null }
  const router = createRouter({ history: createMemoryHistory(), routes: [
    { path: '/', name: 'projects', component },
    { path: '/settings/teams/:team', name: 'team', component },
    { path: '/projects/:project/settings', name: 'project-settings', component },
    { path: '/projects/:project/settings/members', name: 'project-members', component },
  ] })
  await router.push(path)
  mounted = mount(ProjectMembersPage, { attachTo: document.body, global: { plugins: [router] } })
  await flushPromises()
  return { wrapper: mounted, router }
}
const section = (wrapper: VueWrapper, name: string) => wrapper.get(`section[aria-label="${name}"]`)
const rows = (wrapper: VueWrapper, name = 'People') => section(wrapper, name).findAll('tbody tr')
const selectOf = (wrapper: VueWrapper, name: string) => wrapper.get<HTMLSelectElement>(`select[aria-label^="Role of ${name} here: "]`)
const described = (wrapper: VueWrapper, name: string) => (selectOf(wrapper, name).attributes('aria-describedby') ?? '').split(' ').filter(Boolean).map(id => document.getElementById(id)!.textContent!.trim())
const cell = (row: ReturnType<typeof rows>[number], column: string) => row.get(`[data-label="${column}"]`).text()
// What a person holds on the project, and where it comes from, row by row.
const holding = (wrapper: VueWrapper) => rows(wrapper).map(row => [row.get('th [data-shown-text]').text(), cell(row, 'Holds'), cell(row, 'From')])
const said = (words: string) => expect(toast).toHaveBeenLastCalledWith(words, expect.objectContaining({ icon: expect.anything() }))
async function choose(wrapper: VueWrapper, name: string, word: string) {
  await selectOf(wrapper, name).setValue(word)
  await flushPromises()
}

beforeEach(() => {
  held = { people: [ada, bob, cy, olga], teams: [{ slug: 'core', name: 'Core', people: 0, role: 'none' }, { slug: 'payments', name: 'Payments', people: 4, role: 'triager' }] }
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().config.value = platformConfig()
  // An admin of the project alone: the page is theirs as much as the organization's admin's.
  useSession().me.value = { name: 'Olga', issuerHost: 'sso.example.com', subject: 'olga', mode: 'oidc', role: '', permissions: [], projects: 1, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }
  useProjects().reset()
  useProjects().list.value = [project('api', 'API', { role: 'admin', permissions: admins }), project('web', 'Web', { role: 'admin', permissions: admins })]
  fake.answer(read, () => ({ body: held }))
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('projectMembersPage', () => {
  it('leads the people with the project, and draws name and identity in one column, then what is given here, held and from where', async () => {
    const { wrapper } = await page()

    expect(wrapper.get('h1').text()).toBe('Settings')
    expect(section(wrapper, 'People').text()).toContain('Who can do what on API. A person holds the highest of the roles they are given.')
    expect(section(wrapper, 'People').findAll('th[scope="col"]').map(th => th.text())).toEqual(['Name', 'Role given here', 'Holds', 'From'])
    const first = rows(wrapper)[0]!
    expect(first.get('th [data-shown-text]').text()).toBe('Ada')
    const identityOf = first.get('th [data-shown-text].font-mono')
    expect(identityOf.text()).toBe('sso.example.com · ada')
    expect(identityOf.classes()).toContain('select-all')
    expect([selectOf(wrapper, 'Ada').element.value, selectOf(wrapper, 'Bob').element.value]).toEqual(['viewer', 'no role here'])
  })

  it('says in Holds the role each holds, and in From where it comes from first, then what else they are given', async () => {
    const { wrapper } = await page()

    expect(holding(wrapper)).toEqual([
      ['Ada', 'admin', 'the organization, over viewer from this project'],
      ['Bob', 'triager', 'the team Payments'],
      ['Cy', 'no role here', '—'],
      ['Olga', 'admin', 'this project'],
    ])
  })

  it('reads right a person given viewer here who is admin by a team, one triager by the organization with nothing given here, and one by two teams', async () => {
    const ops = { slug: 'ops', name: 'Ops' }
    const payments = { slug: 'payments', name: 'Payments' }
    held = { ...held, people: [
      member('5', 'Dee', 'admin', 'viewer', [{ from: 'project', role: 'viewer' }, { from: 'team', team: ops, role: 'admin' }]),
      member('6', 'Eve', 'triager', 'none', [{ from: 'organization', role: 'triager' }]),
      member('7', 'Fay', 'viewer', 'none', [{ from: 'team', team: ops, role: 'viewer' }, { from: 'team', team: payments, role: 'viewer' }]),
    ] }
    const { wrapper } = await page()

    expect(holding(wrapper)).toEqual([
      ['Dee', 'admin', 'the team Ops, over viewer from this project'],
      ['Eve', 'triager', 'the organization'],
      ['Fay', 'viewer', 'the team Ops and the team Payments'],
    ])
  })

  it('describes the select of a person who holds more than what is given here by the two cells that say so, each after its column\'s word', async () => {
    const { wrapper } = await page()

    expect(described(wrapper, 'Ada').join(' ')).toBe('Holds admin From the organization, over viewer from this project')
    expect(described(wrapper, 'Bob').join(' ')).toBe('Holds triager From the team Payments')
    expect(described(wrapper, 'Cy')).toEqual([])
  })

  it('links the project\'s settings to one another, and says which is shown', async () => {
    const { wrapper } = await page()

    const links = wrapper.get('nav').findAll('a')
    expect(links.map(link => [link.text(), link.attributes('href'), link.attributes('aria-current')])).toEqual([
      ['Project', '/projects/api/settings', undefined],
      ['Members', '/projects/api/settings/members', 'page'],
    ])
  })

  it('gives a person a role of their own, reads the list again and says what they hold now', async () => {
    fake.answer(set('3'), () => {
      held = { ...held, people: held.people.map(person => person.id === '3' ? member('3', 'Cy', 'triager', 'triager', [{ from: 'project', role: 'triager' }]) : person) }
      return { status: 204 }
    })
    const { wrapper } = await page()

    await choose(wrapper, 'Cy', 'triager')

    expect(await fake.made(set('3'))[0]!.json()).toEqual({ role: 'triager' })
    said('Cy is now triager on API.')
    expect(holding(wrapper)[2]).toEqual(['Cy', 'triager', 'this project'])
    expect(selectOf(wrapper, 'Cy').element.value).toBe('triager')
  })

  it('says that a role below the one they hold otherwise leaves them there', async () => {
    fake.answer(set('2'), () => {
      held = { ...held, people: held.people.map(person => person.id === '2' ? { ...bob, own: 'viewer' as const, sources: [{ from: 'project' as const, role: 'viewer' as const }, ...bob.sources] } : person) }
      return { status: 204 }
    })
    const { wrapper } = await page()

    await choose(wrapper, 'Bob', 'viewer')

    said('Bob is given viewer on API, and stays triager.')
    expect(described(wrapper, 'Bob')).toEqual(['Holds', 'triager', 'From', 'the team Payments, over viewer from this project'])
  })

  it('draws no select for the person themselves, who is told that another admin changes their role', async () => {
    const { wrapper } = await page()

    expect(wrapper.find('select[aria-label^="Role of Olga"]').exists()).toBe(false)
    expect(cell(rows(wrapper)[3]!, 'Role given here')).toBe('you: another admin changes it')
    expect(holding(wrapper)[3]).toEqual(['Olga', 'admin', 'this project'])
  })

  it('lets the organization\'s admin change their own, which takes nothing from them', async () => {
    useSession().me.value = { name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc', role: 'admin', permissions: admins, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }

    expect(selectOf((await page()).wrapper, 'Ada').element.value).toBe('viewer')
  })

  it('gives a team a role, and says a refusal under its select with the role put back', async () => {
    fake.answer('PUT /v1/projects/api/teams/core', () => {
      held = { ...held, teams: held.teams.map(team => team.slug === 'core' ? { ...team, role: 'viewer' as const } : team) }
      return { status: 204 }
    })
    fake.answer('PUT /v1/projects/api/teams/payments', problem(409, 'member.own-role', 'You cannot change your own role on this project: ask another admin.'))
    const { wrapper } = await page()
    expect(rows(wrapper, 'Teams').map(tr => [tr.get('th .font-mono').text(), tr.findAll('td')[0]!.text()])).toEqual([['core', '0'], ['payments', '4']])
    const team = (name: string) => wrapper.get<HTMLSelectElement>(`select[aria-label^="Role of the team ${name} here: "]`)

    await team('Core').setValue('viewer')
    await flushPromises()
    said('Core is now viewer on API.')

    await team('Payments').setValue('admin')
    await flushPromises()
    expect(section(wrapper, 'Teams').get('[role="alert"]').text()).toBe('You cannot change your own role on this project: ask another admin.')
    expect(team('Payments').element.value).toBe('triager')
  })

  it('links a team to its page for the organization\'s admin alone, who can open it', async () => {
    expect(section((await page()).wrapper, 'Teams').find('a').exists()).toBe(false)
    mounted!.unmount()

    useSession().me.value = { ...useSession().me.value!, role: 'admin', permissions: admins }

    expect(section((await page()).wrapper, 'Teams').findAll('a').map(link => link.attributes('href'))).toEqual(['/settings/teams/core', '/settings/teams/payments'])
  })

  it('leads the teams with what a team\'s role goes to, and keeps their columns', async () => {
    const { wrapper } = await page()

    expect(section(wrapper, 'Teams').text()).toContain('A team\'s role goes to each of its people.')
    expect(section(wrapper, 'Teams').findAll('th[scope="col"]').map(th => th.text())).toEqual(['Team', 'People', 'Role here'])
  })

  it('says who makes a team while there is none', async () => {
    held = { ...held, teams: [] }

    expect(section((await page()).wrapper, 'Teams').text()).toContain('No team yet: an admin of the organization makes one on the Teams page.')
  })

  it('searches the people by name and identity', async () => {
    const { wrapper } = await page()
    const search = wrapper.get('input[type="search"]')
    expect(search.attributes('aria-label')).toBe('Search people')

    await search.setValue('· bo')
    expect(rows(wrapper).map(tr => tr.get('th [data-shown-text]').text())).toEqual(['Bob'])

    await search.setValue('nobody')
    expect(wrapper.text()).toContain('No person matches this search.')
    await wrapper.findAll('button').find(button => button.text() === 'Clear the search')!.trigger('click')
    await flushPromises()
    expect(rows(wrapper)).toHaveLength(4)
    expect(document.activeElement).toBe(search.element)
  })

  it('reads as words on an archived project, which changes no role', async () => {
    useProjects().list.value = [project('api', 'API', { role: 'admin', permissions: admins, archivedAt: '2026-12-02T09:00:00Z' })]
    const { wrapper } = await page()

    expect(wrapper.findAll('select')).toHaveLength(0)
    expect(rows(wrapper).map(tr => cell(tr, 'Role given here'))).toEqual(['viewer', 'no role here', 'no role here', 'admin'])
    expect(rows(wrapper).map(tr => cell(tr, 'Holds'))).toEqual(['admin', 'triager', 'no role here', 'admin'])
  })

  it('says which role can see it to one that cannot, and asks nothing', async () => {
    useProjects().list.value = [project('api', 'API', { role: 'viewer', permissions: reads })]
    const { wrapper } = await page()

    expect(wrapper.text()).toContain('Your role, viewer, cannot see who can do what on this project: an admin can.')
    expect(wrapper.find('nav').exists()).toBe(false)
    expect(fake.made(read)).toHaveLength(0)
  })

  it('says a list that did not load, with a Reload', async () => {
    fake.answer(read, problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const { wrapper } = await page()
    expect(wrapper.text()).toContain('The members did not load: Something went wrong on the platform\'s side. Reload to try again.')

    fake.answer(read, { body: held })
    await wrapper.findAll('button').find(button => button.text() === 'Reload')!.trigger('click')
    await flushPromises()

    expect(rows(wrapper)).toHaveLength(4)
  })

  it('shows the members of the project it switched to, never those of the one it left', async () => {
    const { wrapper, router } = await page()
    await wrapper.get('input[type="search"]').setValue('bob')
    let answer: () => void = () => undefined
    const waits = new Promise<void>((resolve) => {
      answer = resolve
    })
    const before = platform.current!
    platform.current = async (request) => {
      if (new URL(request.url).pathname === '/v1/projects/web/members') {
        await waits
        return Response.json({ people: [cy], teams: [] })
      }
      return before(request)
    }

    await router.push('/projects/web/settings/members')
    await flushPromises()
    expect(wrapper.find('tbody').exists()).toBe(false)
    answer()
    await flushPromises()

    expect(rows(wrapper).map(tr => tr.get('th [data-shown-text]').text())).toEqual(['Cy'])
    expect((wrapper.get('input[type="search"]').element as HTMLInputElement).value).toBe('')
  })

  it('says a project the list does not hold', async () => {
    fake.answer('GET /v1/projects', { body: useProjects().list.value })
    const { wrapper } = await page('/projects/ghost/settings/members')

    expect(wrapper.get('h1').text()).toBe('No such project: ghost is not one you can read.')
  })
})
