import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { useStepUp } from '~/composables/useStepUp'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import TeamPage from './TeamPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Team = components['schemas']['Team']

const person = (id: string, name: string) => ({ id, name, issuerHost: 'sso.example.com', subject: name.toLowerCase() })
const [ada, bob, cy] = [person('1', 'Ada'), person('2', 'Bob'), person('3', 'Cy')]
const project = (slug: string, name: string, extra = {}) => ({ slug, name, repository: `https://code.example.com/acme/${slug}`, defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z', ...extra })
const payments: Team = {
  slug: 'payments',
  name: 'Payments',
  members: [ada!, bob!],
  projects: [
    { slug: 'api', name: 'API', role: 'triager', archived: false },
    { slug: 'legacy', name: 'Legacy', role: 'viewer', archived: true },
  ],
}
const read = 'GET /v1/teams/payments'

let team: Team
let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

async function page(path = '/settings/teams/payments') {
  const component = { render: () => null }
  const router = createRouter({ history: createMemoryHistory(), routes: [
    { path: '/settings/teams', name: 'teams', component },
    { path: '/settings/teams/:team', name: 'team', component },
    { path: '/projects/:project', name: 'dashboard', component },
  ] })
  await router.push(path)
  mounted = mount(TeamPage, { attachTo: document.body, global: { plugins: [router] } })
  await flushPromises()
  return { wrapper: mounted, router }
}
const button = (wrapper: VueWrapper, name: string) => wrapper.findAll('button').find(found => (found.attributes('aria-label') ?? found.text()) === name)
const section = (wrapper: VueWrapper, name: string) => wrapper.get(`section[aria-label="${name}"]`)
const labelled = (wrapper: VueWrapper, name: string) => wrapper.get(`#${wrapper.findAll('label').find(label => label.text() === name)!.attributes('for')}`)
const headings = (wrapper: VueWrapper) => wrapper.findAll('h2').map(heading => heading.text())
const people = (wrapper: VueWrapper) => section(wrapper, 'People').findAll('li[data-person]')
const given = (wrapper: VueWrapper) => section(wrapper, 'Projects').findAll('li[data-project]')
const names = (wrapper: VueWrapper) => people(wrapper).map(row => row.get('[data-name]').text())
const wires = (wrapper: VueWrapper) => wrapper.find('svg[data-wires]')
const said = (words: string) => expect(toast).toHaveBeenLastCalledWith(words, expect.objectContaining({ icon: expect.anything() }))

beforeEach(() => {
  team = structuredClone(payments)
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useStepUp().reset()
  useSession().config.value = platformConfig()
  useSession().me.value = { ...ada!, mode: 'oidc', role: 'admin', permissions: ['members.read', 'members.write'], projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }
  useProjects().reset()
  useProjects().list.value = [project('api', 'API'), project('legacy', 'Legacy', { archivedAt: '2026-12-02T09:00:00Z' }), project('web', 'Web')]
  fake.answer(read, () => ({ body: team }))
  fake.answer('GET /v1/admin/members', { body: [ada, bob, cy].map(held => ({ ...held, role: 'none', lastSeenAt: '2026-12-01T10:00:00Z' })) })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('teamPage', () => {
  it('names the team, says in its two headings how many people hold a role on how many projects, and lists both', async () => {
    const { wrapper } = await page()

    expect(wrapper.get('h1').text()).toBe('Payments')
    expect(headings(wrapper)).toEqual(['2 people', 'hold a role on 2 projects'])
    expect(people(wrapper).map(row => [row.get('[data-name]').text(), row.get('.font-mono').text()])).toEqual([['Ada', 'sso.example.com · ada'], ['Bob', 'sso.example.com · bob']])
    const projects = section(wrapper, 'Projects')
    expect(given(wrapper).map(row => row.get('a').attributes('href'))).toEqual(['/projects/api', '/projects/legacy'])
    expect(projects.findAll('select[aria-label]').map(select => select.attributes('aria-label'))).toEqual(['Role on API: triager'])
    expect(given(wrapper)[1]!.text()).toContain('archived')
    // A role that is a word says it is one, to a screen reader.
    expect(given(wrapper)[1]!.get('[data-role]').text()).toBe('Role viewer')
    expect(given(wrapper)[1]!.get('[data-role] .sr-only').text()).toBe('Role')
    // The role is said: Safari drops the list of a list that shows no markers.
    expect(wrapper.findAll('ul').map(list => list.attributes('role'))).toEqual(['list', 'list'])
  })

  it('draws the wires from its people to its projects, hidden from a screen reader', async () => {
    const { wrapper } = await page()

    // The line beside the people, and a wire for each project.
    expect(wires(wrapper).findAll('path')).toHaveLength(3)
    expect(wires(wrapper).attributes('aria-hidden')).toBe('true')
  })

  it.each([
    ['nobody', { members: [] }],
    ['no project', { projects: [] }],
  ])('draws no wire for a team with %s', async (_, missing) => {
    team = { ...payments, ...missing }
    const { wrapper } = await page()

    expect(wires(wrapper).exists()).toBe(false)
  })

  it('keeps the label of each select at the foot for a screen reader alone', async () => {
    const { wrapper } = await page()

    for (const name of ['Add a person', 'Give it a role on', 'Role']) {
      expect(wrapper.findAll('label').find(label => label.text() === name)!.classes()).toContain('sr-only')
    }
  })

  it('outlines Delete the team in the colour of danger', async () => {
    const { wrapper } = await page()

    expect(button(wrapper, 'Delete the team')!.classes()).toEqual(expect.arrayContaining(['border-destructive', 'text-destructive']))
    expect(button(wrapper, 'Rename')!.classes()).not.toContain('text-destructive')
  })

  it('leads back to the teams, on a line that says which team this is by its slug', async () => {
    const { wrapper } = await page()

    const back = wrapper.findAll('a').find(link => link.text() === 'Teams')!
    expect(back.attributes('href')).toBe('/settings/teams')
    expect(wrapper.get('[data-here]').text()).toBe('payments')
    expect(back.element.compareDocumentPosition(wrapper.get('h1').element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('says the projects did not load, with a Reload, rather than that the team has a role on each', async () => {
    useProjects().list.value = null
    useProjects().failure.value = 'Something went wrong on the platform\'s side.'
    const { wrapper } = await page()

    const projects = section(wrapper, 'Projects')
    expect(projects.text()).toContain('Projects did not load: Something went wrong on the platform\'s side. Reload to try again.')
    expect(projects.text()).not.toContain('It has a role on every active project.')
    expect(projects.find('form').exists()).toBe(false)
  })

  it('says what is missing of a team with nobody and no project', async () => {
    team = { ...payments, members: [], projects: [] }
    const { wrapper } = await page()

    expect(headings(wrapper)).toEqual(['Nobody', 'no project yet'])
    expect(section(wrapper, 'People').text()).toContain('Nobody is in this team yet.')
    expect(section(wrapper, 'Projects').text()).toContain('This team has no role on a project yet.')
    // No empty list stands under either sentence.
    expect(wrapper.find('ul').exists()).toBe(false)
  })

  it('adds a person chosen from those who are not in it', async () => {
    fake.answer('PUT /v1/teams/payments/members/3', () => {
      team = { ...team, members: [...team.members, cy!] }
      return { status: 204 }
    })
    const { wrapper } = await page()
    const people = labelled(wrapper, 'Add a person')
    expect(people.findAll('option').map(option => option.text())).toEqual(['Choose a person', 'Cy · sso.example.com · cy'])

    await people.setValue('3')
    await section(wrapper, 'People').get('form').trigger('submit')
    await flushPromises()

    expect(fake.made('PUT /v1/teams/payments/members/3')).toHaveLength(1)
    said('Cy is in Payments now.')
    expect(names(wrapper)).toEqual(['Ada', 'Bob', 'Cy'])
    expect(section(wrapper, 'People').text()).toContain('Everyone who signed in is in this team.')
    expect(document.activeElement).toBe(wrapper.get('h1').element)
  })

  it('says under the select why a person was not added', async () => {
    fake.answer('PUT /v1/teams/payments/members/3', problem(404, 'member.not-found', 'No such member.'))
    const { wrapper } = await page()

    await labelled(wrapper, 'Add a person').setValue('3')
    await section(wrapper, 'People').get('form').trigger('submit')
    await flushPromises()

    const select = labelled(wrapper, 'Add a person')
    expect(document.getElementById(select.attributes('aria-describedby')!)!.textContent?.trim()).toBe('No such member.')
    expect(select.attributes('aria-invalid')).toBe('true')
  })

  it('takes a person out, and gives the focus to the next one\'s button, then to the heading when none is left', async () => {
    for (const id of ['1', '2']) {
      fake.answer(`DELETE /v1/teams/payments/members/${id}`, () => {
        team = { ...team, members: team.members.filter(member => member.id !== id) }
        return { status: 204 }
      })
    }
    const { wrapper } = await page()

    await button(wrapper, 'Remove Ada from Payments')!.trigger('click')
    await flushPromises()
    said('Ada is no longer in Payments.')
    expect(document.activeElement).toBe(button(wrapper, 'Remove Bob from Payments')!.element)
    expect(headings(wrapper)).toEqual(['1 person', 'holds a role on 2 projects'])

    await button(wrapper, 'Remove Bob from Payments')!.trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('h1').element)
  })

  it('says why a person was not taken out, and keeps them listed', async () => {
    fake.answer('DELETE /v1/teams/payments/members/1', problem(409, 'member.own-role', 'You cannot change your own role on this project: ask another admin.'))
    const { wrapper } = await page()

    await button(wrapper, 'Remove Ada from Payments')!.trigger('click')
    await flushPromises()

    expect(section(wrapper, 'People').get('[role="alert"]').text()).toBe('You cannot change your own role on this project: ask another admin.')
    expect(people(wrapper)).toHaveLength(2)
    // The refusal is on the row it is about.
    expect(people(wrapper).map(row => row.find('[role="alert"]').exists())).toEqual([true, false])
  })

  it('gives it a role on an active project it has none on', async () => {
    fake.answer('PUT /v1/projects/web/teams/payments', () => {
      team = { ...team, projects: [...team.projects, { slug: 'web', name: 'Web', role: 'admin', archived: false }] }
      return { status: 204 }
    })
    const { wrapper } = await page()
    const projects = labelled(wrapper, 'Give it a role on')
    expect(projects.findAll('option').map(option => option.text())).toEqual(['Choose a project', 'Web'])

    await projects.setValue('web')
    await labelled(wrapper, 'Role').setValue('admin')
    await section(wrapper, 'Projects').get('form').trigger('submit')
    await flushPromises()

    expect(await fake.made('PUT /v1/projects/web/teams/payments')[0]!.json()).toEqual({ role: 'admin' })
    said('Payments is now admin on Web.')
    expect(section(wrapper, 'Projects').text()).toContain('It has a role on every active project.')
  })

  it('changes and takes away its role on a project, whose row then leaves', async () => {
    fake.answer('PUT /v1/projects/api/teams/payments', () => {
      team = { ...team, projects: team.projects.filter(held => held.slug !== 'api') }
      return { status: 204 }
    })
    const { wrapper } = await page()

    await wrapper.get('select[aria-label="Role on API: triager"]').setValue('no role')
    await flushPromises()

    expect(await fake.made('PUT /v1/projects/api/teams/payments')[0]!.json()).toEqual({ role: 'none' })
    said('Payments has no role on API now.')
    expect(given(wrapper)).toHaveLength(1)
    expect(document.activeElement).toBe(wrapper.get('h1').element)
  })

  it('renames the team, and keeps its address', async () => {
    fake.answer('PATCH /v1/teams/payments', () => {
      team = { ...team, name: 'Refunds' }
      return { body: { slug: 'payments', name: 'Refunds', people: 2, projects: 2 } }
    })
    const { wrapper, router } = await page()

    await button(wrapper, 'Rename')!.trigger('click')
    await flushPromises()
    const name = document.querySelector<HTMLInputElement>('[role="dialog"] #team-name')!
    name.value = 'Refunds'
    name.dispatchEvent(new Event('input', { bubbles: true }))
    document.querySelector('[role="dialog"] form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()

    said('Renamed to Refunds.')
    expect(wrapper.get('h1').text()).toBe('Refunds')
    expect(router.currentRoute.value.fullPath).toBe('/settings/teams/payments')
  })

  it('deletes the team once asked, and goes back to the teams', async () => {
    fake.answer('DELETE /v1/teams/payments', { status: 204 })
    const { wrapper, router } = await page()

    await button(wrapper, 'Delete the team')!.trigger('click')
    await flushPromises()
    const question = document.querySelector('[role="alertdialog"]')!
    expect(question.textContent).toContain('2 people lose the role it gives them on 2 projects.')
    ;[...question.querySelectorAll('button')].find(found => found.textContent?.trim() === 'Delete the team')!.click()
    await flushPromises()

    said('Deleted Payments.')
    expect(router.currentRoute.value.name).toBe('teams')
  })

  it('has the person confirm it is them before each change, asks the platform nothing, and gives the focus back to the control', async () => {
    useSession().me.value = { ...useSession().me.value!, stepUp: { secondsLeft: 0, how: 'provider' } }
    const { wrapper } = await page()
    const asked = async (act: () => Promise<unknown>, control: Element) => {
      useStepUp().asking.value = false
      await act()
      await flushPromises()
      expect(useStepUp().asking.value).toBe(true)
      expect(document.querySelector('[role="dialog"], [role="alertdialog"]')).toBeNull()
      expect(useStepUp().backToControl()).toBe(true)
      expect(document.activeElement).toBe(control)
    }

    for (const name of ['Rename', 'Delete the team', 'Remove Bob from Payments']) {
      await asked(() => button(wrapper, name)!.trigger('click'), button(wrapper, name)!.element)
    }
    await labelled(wrapper, 'Add a person').setValue('3')
    await asked(() => section(wrapper, 'People').get('form').trigger('submit'), labelled(wrapper, 'Add a person').element)
    await labelled(wrapper, 'Give it a role on').setValue('web')
    await asked(() => section(wrapper, 'Projects').get('form').trigger('submit'), labelled(wrapper, 'Give it a role on').element)

    expect(fake.requests.filter(request => request.method !== 'GET')).toEqual([])
    expect((labelled(wrapper, 'Add a person').element as HTMLSelectElement).value).toBe('3')
  })

  it('reads as words, with no control, for a role that only reads', async () => {
    useSession().me.value = { ...useSession().me.value!, role: 'reader', permissions: ['members.read'] }
    const { wrapper } = await page()

    expect(wrapper.findAll('button')).toHaveLength(0)
    expect(wrapper.findAll('select')).toHaveLength(0)
    expect(wrapper.findAll('form')).toHaveLength(0)
    expect(given(wrapper)[0]!.get('[data-role]').text()).toBe('Role triager')
  })

  it('says a team that does not exist, and leads back to the teams', async () => {
    fake.answer('GET /v1/teams/ghost', problem(404, 'team.not-found', 'No such team.'))
    const { wrapper } = await page('/settings/teams/ghost')

    expect(wrapper.get('h1').text()).toBe('No such team: ghost.')
    expect(wrapper.get('a').attributes('href')).toBe('/settings/teams')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('shows the team of the address it switched to, never the one it left', async () => {
    fake.answer('GET /v1/teams/core', { body: { slug: 'core', name: 'Core', members: [], projects: [] } })
    const { wrapper, router } = await page()

    await router.push('/settings/teams/core')
    expect(wrapper.text()).not.toContain('Payments')
    await flushPromises()

    expect(wrapper.get('h1').text()).toBe('Core')
  })

  it('says which role can open it, and any other failure, with a Reload', async () => {
    useSession().me.value = { ...useSession().me.value!, role: 'triager', permissions: [] }
    fake.answer(read, problem(403, 'authz.denied', 'Your role cannot do this.'))
    const { wrapper } = await page()
    expect(wrapper.text()).toContain('The team did not load: Your role, triager, cannot open the teams page: an admin can.')

    fake.answer(read, { body: team })
    await button(wrapper, 'Reload')!.trigger('click')
    await flushPromises()

    expect(wrapper.get('h1').text()).toBe('Payments')
  })
})
