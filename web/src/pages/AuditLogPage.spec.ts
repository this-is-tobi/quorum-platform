import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import AuditLogPage from './AuditLogPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Entry = components['schemas']['AuditEntry']
type Page = components['schemas']['AuditPage']

const ago = (hours: number) => new Date(Date.now() - hours * 3600 * 1000).toISOString()
const ada = { type: 'person', id: 'a', name: 'Ada' }
const acme = { id: 'x', slug: 'acme', name: 'Acme' }
const entry = (seq: number, given: Partial<Entry> = {}): Entry => ({ seq, at: ago(2), actor: ada, action: 'session.ended', object: ada, detail: {}, hash: '0'.repeat(64), ...given })
const holds: Page['check'] = { at: ago(3), entries: 1204, holds: true }
const listed = (slug: string, name: string) => ({ slug, name, repository: `https://example.com/${slug}`, defaultBranch: 'main', role: 'admin', permissions: [] }) as unknown as components['schemas']['Project']

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

const answer = (page: Partial<Page>) => fake.answer('GET /v1/audit', { body: { entries: [], ...page } })
const asked = () => fake.made('GET /v1/audit').map(request => new URL(request.url).search)

async function page(path = '/settings/audit') {
  const component = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/settings/audit', name: 'audit-log', component },
      { path: '/projects/:project', name: 'dashboard', component },
      { path: '/projects/:project/runs/:run', name: 'run', component },
      { path: '/projects/:project/findings/:finding', name: 'finding', component },
    ],
  })
  await router.push(path)
  mounted = mount(AuditLogPage, { attachTo: document.body, global: { plugins: [router] } })
  await flushPromises()
  return { wrapper: mounted, router }
}
const cells = (wrapper: VueWrapper) => wrapper.findAll('tbody tr').map(tr => [tr.get('th').text(), ...tr.findAll('td').map(td => td.text())])
const button = (wrapper: VueWrapper, words: string) => wrapper.findAll('button').find(found => found.text() === words)

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().config.value = platformConfig()
  useSession().me.value = { name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc', role: 'admin', permissions: ['audit.read'], projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }
  useProjects().reset()
  useProjects().list.value = [listed('zeta', 'Zeta'), listed('acme', 'Acme')]
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  useProjects().list.value = null
  document.body.replaceChildren()
})

describe('auditLogPage', () => {
  it('says who did what, on what and when, and leads to the run, the finding and the project', async () => {
    answer({
      check: holds,
      entries: [
        entry(1204, { action: 'decision.recorded', object: { type: 'finding', id: '3' }, project: acme, detail: { finding: 3, axis: 'judgement', from: 'undecided', to: 'true' } }),
        entry(1203, { actor: { type: 'ci', id: 'b', name: 'main' }, action: 'run.received', object: { type: 'run', id: '41' }, project: acme, detail: { run: 41, provenance: 'ci', status: 'read' } }),
        entry(1202, { action: 'member.role-changed', object: { type: 'person', id: 't', name: 'Tess' }, detail: { from: 'viewer', to: 'triager' } }),
      ],
    })
    const { wrapper } = await page()

    expect(wrapper.get('h1').text()).toBe('Audit log')
    expect(wrapper.text()).toContain('Who did what, newest first. An entry is never changed or deleted by the platform.')
    expect(wrapper.findAll('th[scope="col"]').map(th => th.text())).toEqual(['Entry', 'When', 'Who', 'What', 'On'])
    expect(cells(wrapper)).toEqual([
      ['Entry 1,204', '2h ago', 'Ada', 'judged finding #3 true (was undecided)', 'Acme'],
      ['Entry 1,203', '2h ago', 'the CI job of the binding main', 'submitted run #41', 'Acme'],
      ['Entry 1,202', '2h ago', 'Ada', 'gave Tess the role triager (was viewer)', 'the organization'],
    ])
    expect(wrapper.findAll('tbody tr')[0]!.findAll('td').map(td => td.attributes('data-label'))).toEqual(['When', 'Who', 'What', 'On'])
    expect(wrapper.findAll('tbody tr').map(tr => tr.findAll('a').map(a => a.attributes('href')))).toEqual([
      ['/projects/acme/findings/3', '/projects/acme'],
      ['/projects/acme/runs/41', '/projects/acme'],
      [],
    ])
    expect(wrapper.text()).toContain('The trail starts here: entry 1. What was decided before it is on each finding\'s page.')
  })

  it('draws a name and a slug as the text they are', async () => {
    const hostile = `<img src=x onerror=alert(1)>${String.fromCharCode(0x202E)}`
    answer({
      entries: [
        entry(2, { action: 'team.created', actor: { type: 'person', id: 'a', name: hostile }, object: { type: 'team', id: 'p' }, detail: { team: hostile } }),
        entry(1, { action: 'project.archived', project: { id: 'x', slug: 'acme', name: hostile } }),
      ],
    })
    useProjects().list.value = [listed('acme', hostile)]
    const { wrapper } = await page()

    const shown = '<img src=x onerror=alert(1)><U+202E>'
    expect(cells(wrapper).map(row => row.slice(2))).toEqual([[shown, `made the team ${shown}`, 'the organization'], ['Ada', 'archived the project', shown]])
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.get('#audit-project').findAll('option').map(option => option.text())).toEqual(['Every project', shown])
  })

  it('says that the projects did not load, with a Reload: its filter by project has none to offer', async () => {
    answer({ entries: [entry(1)] })
    useProjects().list.value = null
    useProjects().failure.value = 'Something went wrong on the platform\'s side.'

    const { wrapper } = await page()

    expect(wrapper.text()).toContain('Projects did not load: Something went wrong on the platform\'s side. Reload to try again.')
    expect(button(wrapper, 'Reload')).toBeDefined()
  })

  it('says that the chain holds, with how many entries were checked and when', async () => {
    answer({ check: holds, entries: [entry(1204)] })
    const { wrapper } = await page()

    expect(wrapper.get('section[aria-labelledby="audit-chain"]').findAll('h2, p').map(part => part.text())).toEqual(['The chain holds', '1,204 entries checked 3h ago.'])
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('says that a chain is broken as an alert, with where, why and what to do, and not by its colour alone', async () => {
    answer({ check: { at: ago(3), entries: 811, holds: false, brokenAt: 812, why: 'changed' }, entries: [entry(1204)] })
    const { wrapper } = await page()

    const alert = wrapper.get('[role="alert"]')
    expect(alert.findAll('[data-slot="alert-title"], p').map(part => part.text())).toEqual([
      'The chain is broken at entry 812',
      'Its content is not what was recorded. Compare the database with a backup: whoever changed it had the database\'s own access.',
    ])
    expect(alert.find('svg').exists()).toBe(true)
    // The entries are read all the same.
    expect(cells(wrapper)).toHaveLength(1)
  })

  it('says that the chain was not checked yet, and that nothing is recorded', async () => {
    answer({})
    const { wrapper } = await page()

    expect(wrapper.get('section[aria-labelledby="audit-chain"]').text()).toContain('Not checked yet')
    expect(wrapper.text()).toContain('The platform checks it when it starts, then once a day.')
    expect(wrapper.text()).toContain('Nothing is recorded yet.')
    expect(wrapper.find('table').exists()).toBe(false)
    expect(button(wrapper, 'Clear the filters')).toBeUndefined()
    expect(wrapper.text()).not.toContain('The trail starts here')
  })

  it('keeps its filters in the address, asks the platform for what they name, and says nothing of where the trail starts', async () => {
    answer({ check: holds, entries: [entry(9, { project: acme })] })
    const { wrapper, router } = await page()
    expect(asked()).toEqual([''])

    await wrapper.get('#audit-what').setValue('roles')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/settings/audit?what=roles')
    expect(asked().at(-1)).toBe('?action=member,team,project.member-role-changed,project.team-role-changed')

    await wrapper.get('#audit-project').setValue('acme')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/settings/audit?what=roles&project=acme')
    expect(new URLSearchParams(asked().at(-1)).get('project')).toBe('acme')
    expect(wrapper.text()).not.toContain('The trail starts here')

    router.back()
    await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe('/settings/audit?what=roles'))
    await flushPromises()
    expect((wrapper.get('#audit-project').element as HTMLSelectElement).value).toBe('')

    await button(wrapper, 'Clear the filters')!.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/settings/audit')
    expect(asked().at(-1)).toBe('')
    expect(document.activeElement?.id).toBe('audit-what')
  })

  it('opens filtered at an address that says so, whatever project it names, and drops a filter it does not know', async () => {
    answer({ entries: [] })
    const { wrapper } = await page('/settings/audit?what=decisions&project=gone')

    expect((wrapper.get('#audit-what').element as HTMLSelectElement).value).toBe('decisions')
    expect((wrapper.get('#audit-project').element as HTMLSelectElement).value).toBe('gone')
    expect(wrapper.get('#audit-project').findAll('option').map(option => option.text())).toEqual(['Every project', 'Acme', 'Zeta', 'gone'])
    expect(wrapper.text()).toContain('Nothing recorded matches.')
    expect(button(wrapper, 'Clear the filters')).toBeDefined()
    mounted!.unmount()

    const unknown = await page('/settings/audit?what=coffee')
    expect((unknown.wrapper.get('#audit-what').element as HTMLSelectElement).value).toBe('')
    expect(asked().at(-1)).toBe('')
  })

  it('reads the next page, keeps the filters, and puts the focus on the first entry it added', async () => {
    fake.answer('GET /v1/audit', () => {
      const cursor = new URL(fake.requests.at(-1)!.url).searchParams.get('cursor')
      return { body: cursor === null ? { entries: [entry(4), entry(3)], next: 'more', check: holds } : { entries: [entry(2), entry(1)], check: holds } }
    })
    const { wrapper } = await page('/settings/audit?what=sign-ins')
    expect(wrapper.text()).not.toContain('The trail starts here')

    const more = button(wrapper, 'Show more entries')!
    ;(more.element as HTMLElement).focus()
    await more.trigger('click')
    await flushPromises()

    expect(asked().at(-1)).toBe('?cursor=more&action=session,device-sign-in')
    expect(cells(wrapper).map(row => row[0])).toEqual(['Entry 4', 'Entry 3', 'Entry 2', 'Entry 1'])
    expect(button(wrapper, 'Show more entries')).toBeUndefined()
    expect(document.activeElement?.textContent).toBe('Entry 2')
  })

  it('says which role can open it to one that cannot, and a log that did not load, with a Reload', async () => {
    useSession().me.value = { ...useSession().me.value!, role: 'triager', permissions: [] }
    fake.answer('GET /v1/audit', problem(403, 'authz.denied', 'Your role cannot do this.'))
    const { wrapper } = await page()

    expect(wrapper.get('[role="alert"]').text()).toContain('The audit log did not load: Your role, triager, cannot open the audit log: an admin can.')
    expect(wrapper.find('section[aria-labelledby="audit-chain"]').exists()).toBe(false)

    answer({ check: holds, entries: [entry(1)] })
    await button(wrapper, 'Reload')!.trigger('click')
    await flushPromises()
    expect(cells(wrapper)).toHaveLength(1)
  })
})
