import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useSession } from '~/composables/useSession'
import { useStepUp } from '~/composables/useStepUp'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import TeamsPage from './TeamsPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const person = (role: string, permissions: string[]) => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role, permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const teams = [{ slug: 'core', name: 'Core', people: 0, projects: 0 }, { slug: 'payments', name: 'Payments', people: 4, projects: 2 }]
let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

async function page() {
  const component = { render: () => null }
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/settings/teams', name: 'teams', component }, { path: '/settings/teams/:team', name: 'team', component }] })
  await router.push('/settings/teams')
  mounted = mount(TeamsPage, { attachTo: document.body, global: { plugins: [router] } })
  await flushPromises()
  return { wrapper: mounted, router }
}
const newTeam = (wrapper: VueWrapper) => wrapper.findAll('button').find(button => button.text() === 'New team')

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useStepUp().reset()
  useSession().config.value = platformConfig()
  useSession().me.value = person('admin', ['members.read', 'members.write'])
  fake.answer('GET /v1/teams', { body: teams })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('teamsPage', () => {
  it('lists the teams, each linked to its page, with how many people and projects it has', async () => {
    const { wrapper } = await page()

    expect(wrapper.get('h1').text()).toBe('Teams')
    expect(wrapper.get('h1 + div').text()).toBe('2 teams. A team gives its people a role on each project you name.')
    expect(wrapper.findAll('th[scope="col"]').map(th => th.text())).toEqual(['Team', 'People', 'Projects'])
    expect(wrapper.findAll('tbody tr').map(tr => [tr.get('a').text(), tr.get('a').attributes('href'), ...tr.findAll('td').map(td => td.text())])).toEqual([
      ['Core', '/settings/teams/core', '0', '0'],
      ['Payments', '/settings/teams/payments', '4', '2'],
    ])
    // Two teams may have one name: the slug under it tells them apart.
    expect(wrapper.findAll('tbody th').map(th => th.get('.font-mono').text())).toEqual(['core', 'payments'])
    expect(wrapper.findAll('tbody tr')[0]!.findAll('td').map(td => td.attributes('data-label'))).toEqual(['People', 'Projects'])
  })

  it('says what a team is for while there is none', async () => {
    fake.answer('GET /v1/teams', { body: [] })
    const { wrapper } = await page()

    expect(wrapper.get('h1 + div').text()).toBe('A team gives its people a role on each project you name.')
    expect(wrapper.text()).toContain('No team yet. Make one to give several people a role on a project at once.')
    expect(wrapper.find('table').exists()).toBe(false)
    expect(newTeam(wrapper)).toBeDefined()
  })

  it('makes a team in a dialog, says so and goes to its page, where people are added', async () => {
    fake.answer('POST /v1/teams', { status: 201, body: { slug: 'web', name: 'Web', people: 0, projects: 0 } })
    const { wrapper, router } = await page()

    await newTeam(wrapper)!.trigger('click')
    await flushPromises()
    const name = document.querySelector<HTMLInputElement>('[role="dialog"] #team-name')!
    name.value = 'Web'
    name.dispatchEvent(new Event('input', { bubbles: true }))
    await flushPromises()
    document.querySelector('[role="dialog"] form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()

    expect(toast).toHaveBeenLastCalledWith('Created Web.', expect.objectContaining({ icon: expect.anything() }))
    expect(router.currentRoute.value.fullPath).toBe('/settings/teams/web')
  })

  it('has the person confirm it is them before the dialog opens, so that nothing they type is lost', async () => {
    useSession().me.value = { ...person('admin', ['members.read', 'members.write']), stepUp: { secondsLeft: 0, how: 'provider' } }
    const { wrapper } = await page()

    await newTeam(wrapper)!.trigger('click')
    await flushPromises()

    expect(useStepUp().asking.value).toBe(true)
    expect(document.querySelector('[role="dialog"]')).toBeNull()
    expect(useStepUp().backToControl()).toBe(true)
    expect(document.activeElement).toBe(newTeam(wrapper)!.element)
  })

  it('draws no button for a role that only reads', async () => {
    useSession().me.value = person('reader', ['members.read'])

    expect(newTeam((await page()).wrapper)).toBeUndefined()
  })

  it('says which role can open it to one that cannot, and a list that did not load, with a Reload', async () => {
    useSession().me.value = person('triager', [])
    fake.answer('GET /v1/teams', problem(403, 'authz.denied', 'Your role cannot do this.'))
    const { wrapper } = await page()
    expect(wrapper.get('[role="alert"]').text()).toContain('The teams did not load: Your role, triager, cannot open the teams page: an admin can.')
    expect(wrapper.find('table').exists()).toBe(false)

    fake.answer('GET /v1/teams', { body: teams })
    await wrapper.findAll('button').find(button => button.text() === 'Reload')!.trigger('click')
    await flushPromises()

    expect(wrapper.findAll('tbody tr')).toHaveLength(2)
  })
})
