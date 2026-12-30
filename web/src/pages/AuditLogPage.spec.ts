import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { nowEvery } from '~/composables/useNow'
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

// Noon in Paris, a zone that is not UTC.
const now = new Date('2026-03-04T11:00:00Z')
const ago = (hours: number) => new Date(now.getTime() - hours * 3600 * 1000).toISOString()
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
const list = (wrapper: VueWrapper) => wrapper.find('section[aria-label="Audit log"]')
const rows = (wrapper: VueWrapper) => wrapper.findAll('li[data-entry]')
// An entry as a screen reader meets it: what is hidden from it is left out.
const read = (row: ReturnType<typeof rows>[number]) => [...row.element.children].filter(part => part.getAttribute('aria-hidden') !== 'true').map(part => part.textContent!.trim().replace(/\s+/g, ' '))
const entries = (wrapper: VueWrapper) => rows(wrapper).map(read)
const numbers = (wrapper: VueWrapper) => rows(wrapper).map(row => row.get('[data-number]').text())
// Each day's heading, and the entries of the list it names.
const days = (wrapper: VueWrapper) => wrapper.findAll('h2[data-day]').map(heading => [heading.text(), wrapper.findAll(`ol[aria-labelledby="${heading.attributes('id')}"] [data-number]`).map(number => number.text())])
// The line over an entry's ring and under it: whole, dashed, broken, or none.
const joins = (wrapper: VueWrapper) => rows(wrapper).map(row => ['above', 'below'].map(side => row.find(`[data-line="${side}"]`)).map(line => line.exists() ? line.attributes('data-kind') : 'none'))
const button = (wrapper: VueWrapper, words: string) => wrapper.findAll('button').find(found => found.text() === words)

let zone: string | undefined

beforeEach(() => {
  zone = process.env.TZ
  process.env.TZ = 'Europe/Paris'
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(now)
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
  vi.useRealTimers()
  if (zone === undefined) {
    delete process.env.TZ
  } else {
    process.env.TZ = zone
  }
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
    // Its number, who and what they did in one sentence, on which project and when, in that order.
    expect(entries(wrapper)).toEqual([
      ['Entry 1,204', 'Ada judged finding #3 true (was undecided)', 'on Acme', '2 hours ago'],
      ['Entry 1,203', 'the CI job of the binding main submitted run #41', 'on Acme', '2 hours ago'],
      ['Entry 1,202', 'Ada gave Tess the role triager (was viewer)', 'on the organization', '2 hours ago'],
    ])
    expect(rows(wrapper).map(row => row.get('b').text())).toEqual(['Ada', 'the CI job of the binding main', 'Ada'])
    expect(rows(wrapper).map(row => row.findAll('a').map(a => a.attributes('href')))).toEqual([
      ['/projects/acme/findings/3', '/projects/acme'],
      ['/projects/acme/runs/41', '/projects/acme'],
      [],
    ])
    expect(list(wrapper).find('table').exists()).toBe(false)
    // The role is said: Safari drops the list of a list that shows no markers.
    expect(wrapper.findAll('ol').map(entriesOfADay => entriesOfADay.attributes('role'))).toEqual(['list'])
    // Entries are left to read under entry 1,202: the trail does not start here.
    expect(wrapper.text()).not.toContain('The trail starts here')
  })

  it('says where the trail starts under entry 1, and draws the line broken where the oldest entries were removed', async () => {
    answer({ check: holds, entries: [entry(2), entry(1)] })
    const whole = await page()
    expect(whole.wrapper.text()).toContain('The trail starts here: entry 1. What was decided before it is on each finding\'s page.')
    expect(joins(whole.wrapper).at(-1)).toEqual(['solid', 'none'])
    mounted!.unmount()

    answer({ check: { at: ago(3), entries: 0, holds: false, brokenAt: 1, why: 'missing' }, entries: [entry(5), entry(4)] })
    const cut = await page()

    expect(joins(cut.wrapper)).toEqual([['solid', 'solid'], ['solid', 'broken']])
    expect(cut.wrapper.text()).not.toContain('The trail starts here')
  })

  it('keeps an entry\'s own words for an action this release does not know', async () => {
    answer({ entries: [entry(1, { action: 'sandbox.started' as Entry['action'] })] })
    const { wrapper } = await page()

    expect(entries(wrapper)[0]!.slice(0, 2)).toEqual(['Entry 1', 'Ada sandbox.started'])
  })

  it('draws the time of an entry as a time element with its moment in full', async () => {
    answer({ entries: [entry(1, { at: '2026-03-04T10:52:00Z' })] })
    const { wrapper } = await page()

    const time = rows(wrapper)[0]!.get('time')
    expect(time.text()).toBe('8 minutes ago')
    expect(time.attributes('datetime')).toBe('2026-03-04T10:52:00.000Z')
    expect(time.attributes('title')).toBe('2026-03-04 11:52 GMT+1')
  })

  it('lists by day in the reader\'s zone, today, yesterday and then the date, with the hour before today', async () => {
    answer({
      entries: [
        // 23:00:00 UTC is midnight in Paris.
        entry(4, { at: '2026-03-03T23:00:01Z' }),
        entry(3, { at: '2026-03-03T22:59:59Z' }),
        entry(2, { at: '2026-03-03T08:02:00Z' }),
        entry(1, { at: '2026-03-01T14:10:00Z' }),
      ],
    })
    const { wrapper } = await page()

    expect(days(wrapper)).toEqual([['Today', ['Entry 4']], ['Yesterday', ['Entry 3', 'Entry 2']], ['2026-03-01', ['Entry 1']]])
    expect(rows(wrapper).map(row => row.get('time').text())).toEqual(['11 hours ago', '23:59', '09:02', '15:10'])
  })

  it('says Yesterday of today\'s entries once midnight passes on a page left open', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] })
    // 23:59 in Paris on 4 March.
    vi.setSystemTime(new Date('2026-03-04T22:59:00Z'))
    answer({ entries: [entry(2, { at: '2026-03-04T22:00:00Z' }), entry(1, { at: '2026-03-03T10:00:00Z' })] })
    const { wrapper } = await page()
    expect(days(wrapper)).toEqual([['Today', ['Entry 2']], ['Yesterday', ['Entry 1']]])
    expect(rows(wrapper)[0]!.get('time').text()).toBe('59 minutes ago')

    await vi.advanceTimersByTimeAsync(nowEvery)

    expect(days(wrapper)).toEqual([['Yesterday', ['Entry 2']], ['2026-03-03', ['Entry 1']]])
    expect(rows(wrapper)[0]!.get('time').text()).toBe('23:00')
  })

  it('joins the entries by a line that stops under entry 1, and marks none of them', async () => {
    answer({ check: holds, entries: [entry(3), entry(2), entry(1, { at: '2026-03-03T08:00:00Z' })] })
    const { wrapper } = await page()

    expect(joins(wrapper)).toEqual([['solid', 'solid'], ['solid', 'solid'], ['solid', 'none']])
    // Over the heading of the day before, the line goes on.
    expect(wrapper.findAll('h2[data-day]').map(heading => heading.element.parentElement!.querySelector('[data-line="over"]')?.getAttribute('data-kind') ?? 'none')).toEqual(['none', 'solid'])
    expect(rows(wrapper).some(row => row.attributes('data-broken') !== undefined)).toBe(false)
    expect(wrapper.findAll('[data-line]').every(line => line.element.closest('[aria-hidden="true"]') !== null)).toBe(true)
  })

  it('marks the entry where the chain breaks, the line broken on both sides of it, with words that say so', async () => {
    answer({ check: { at: ago(3), entries: 811, holds: false, brokenAt: 812, why: 'changed' }, entries: [entry(813), entry(812), entry(811)], next: 'older' })
    const { wrapper } = await page()

    expect(rows(wrapper).map(row => row.attributes('data-broken') !== undefined)).toEqual([false, true, false])
    expect(entries(wrapper).map(row => row[1])).toEqual(['Ada signed out', 'Ada signed out. the chain breaks here', 'Ada signed out'])
    // The full stop ends the sentence for a screen reader alone: a reader of the screen has the room between the two.
    expect(rows(wrapper)[1]!.get('p .sr-only').text()).toBe('.')
    expect(rows(wrapper)[0]!.find('p .sr-only').exists()).toBe(false)
    expect(joins(wrapper)).toEqual([['solid', 'solid'], ['broken', 'broken'], ['solid', 'solid']])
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
    expect(entries(wrapper).map(row => row.slice(1, 3))).toEqual([[`${shown} made the team ${shown}`, 'on the organization'], ['Ada archived the project', `on ${shown}`]])
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.get('#audit-project').findAll('option').map(option => option.text())).toEqual(['every project', shown])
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

    const chain = wrapper.get('section[aria-labelledby="audit-chain"]')
    expect(chain.findAll('h2, p').map(part => part.text())).toEqual(['The chain holds', '1,204 entries checked 3 hours ago. Each one seals the entry before it.'])
    expect(chain.find('svg[aria-hidden="true"]').exists()).toBe(true)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('says of a check that is days old how many days ago it was made', async () => {
    answer({ check: { ...holds, at: ago(72) }, entries: [entry(1)] })
    const { wrapper } = await page()

    expect(wrapper.get('section[aria-labelledby="audit-chain"] p').text()).toBe('1,204 entries checked 3 days ago. Each one seals the entry before it.')
  })

  it('says that a chain is broken as an alert, with where, why and what to do, and not by its colour alone', async () => {
    answer({ check: { at: ago(3), entries: 811, holds: false, brokenAt: 812, why: 'changed' }, entries: [entry(1204)] })
    const { wrapper } = await page()

    const alert = wrapper.get('[role="alert"]')
    expect(alert.findAll('h2, p').map(part => part.text())).toEqual([
      'The chain is broken at entry 812',
      'Its content is not what was recorded. Compare the database with a backup: whoever changed it had the database\'s own access.',
    ])
    expect(alert.find('svg[aria-hidden="true"]').exists()).toBe(true)
    // The entries are read all the same, and one that is not where the chain breaks is not marked.
    expect(entries(wrapper)).toHaveLength(1)
    expect(wrapper.text()).not.toContain('the chain breaks here')
  })

  it('draws the chain\'s sheet anew when what it says changes, so that a chain that turns broken is announced', async () => {
    answer({ check: holds, entries: [entry(2)] })
    const { wrapper } = await page()
    const chain = () => wrapper.get('section[aria-labelledby="audit-chain"]').element
    const first = chain()

    // A later answer of the same state leaves the sheet where it is.
    await wrapper.get('#audit-what').setValue('roles')
    await flushPromises()
    expect(chain()).toBe(first)

    answer({ check: { at: ago(1), entries: 1, holds: false, brokenAt: 2, why: 'changed' }, entries: [entry(2)] })
    await wrapper.get('#audit-what').setValue('runs')
    await flushPromises()

    expect(chain()).not.toBe(first)
    expect(chain().getAttribute('role')).toBe('alert')
    expect(chain().textContent).toContain('The chain is broken at entry 2')
  })

  it('says that the chain was not checked yet, and that nothing is recorded', async () => {
    answer({})
    const { wrapper } = await page()

    expect(wrapper.get('section[aria-labelledby="audit-chain"]').text()).toContain('Not checked yet')
    expect(wrapper.text()).toContain('The platform checks it when it starts, then once a day.')
    expect(wrapper.text()).toContain('Nothing is recorded yet.')
    expect(rows(wrapper)).toHaveLength(0)
    expect(list(wrapper).exists()).toBe(false)
    expect(button(wrapper, 'Clear the filters')).toBeUndefined()
    expect(wrapper.text()).not.toContain('The trail starts here')
  })

  it('keeps its filters in the address, asks the platform for what they name, and says nothing of where the trail starts', async () => {
    answer({ check: holds, entries: [entry(9, { project: acme })] })
    const { wrapper, router } = await page()
    expect(asked()).toEqual([''])
    // One sentence of two selects, whose names are for a screen reader alone.
    expect(wrapper.get('form').findAll('[data-word]').map(word => word.text())).toEqual(['Show', 'on'])
    expect(wrapper.get('form').findAll('label').map(label => [label.text(), label.attributes('for'), label.classes().includes('sr-only')])).toEqual([['What', 'audit-what', true], ['Project', 'audit-project', true]])
    expect(wrapper.get('#audit-what').findAll('option').map(option => option.text())).toEqual(['everything', 'roles and teams', 'projects and settings', 'decisions', 'labels', 'runs', 'exports', 'sign-ins'])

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
    expect(wrapper.get('#audit-project').findAll('option').map(option => option.text())).toEqual(['every project', 'Acme', 'Zeta', 'gone'])
    expect(wrapper.text()).toContain('Nothing recorded matches.')
    expect(button(wrapper, 'Clear the filters')).toBeDefined()
    mounted!.unmount()

    const unknown = await page('/settings/audit?what=coffee')
    expect((unknown.wrapper.get('#audit-what').element as HTMLSelectElement).value).toBe('')
    expect(asked().at(-1)).toBe('')
  })

  it('dashes the line while a filter is on, where entries are left out between two rings', async () => {
    answer({ check: holds, entries: [entry(9), entry(8), entry(5)] })
    const { wrapper } = await page('/settings/audit?what=decisions')

    expect(joins(wrapper)).toEqual([['none', 'solid'], ['solid', 'dashed'], ['dashed', 'none']])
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
    expect(numbers(wrapper)).toEqual(['Entry 4', 'Entry 3', 'Entry 2', 'Entry 1'])
    expect(button(wrapper, 'Show more entries')).toBeUndefined()
    expect(document.activeElement).toBe(rows(wrapper)[2]!.element)
    expect(rows(wrapper)[2]!.attributes('tabindex')).toBe('-1')
  })

  it('heads a day once across Show more entries', async () => {
    fake.answer('GET /v1/audit', () => {
      const cursor = new URL(fake.requests.at(-1)!.url).searchParams.get('cursor')
      return { body: cursor === null
        ? { entries: [entry(4, { at: '2026-03-04T08:00:00Z' }), entry(3, { at: '2026-03-03T22:59:59Z' })], next: 'more' }
        : { entries: [entry(2, { at: '2026-03-03T10:00:00Z' }), entry(1, { at: '2026-03-02T22:59:59Z' })] } }
    })
    const { wrapper } = await page()
    expect(days(wrapper)).toEqual([['Today', ['Entry 4']], ['Yesterday', ['Entry 3']]])
    // While older entries are unread, the line goes on under the last one.
    expect(joins(wrapper).at(-1)).toEqual(['solid', 'solid'])

    await button(wrapper, 'Show more entries')!.trigger('click')
    await flushPromises()

    expect(days(wrapper)).toEqual([['Today', ['Entry 4']], ['Yesterday', ['Entry 3', 'Entry 2']], ['2026-03-02', ['Entry 1']]])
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
    expect(entries(wrapper)).toHaveLength(1)
  })
})
