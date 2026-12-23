import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, problem } from '~/test/platform'
import DashboardPage from './DashboardPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Project = components['schemas']['Project']
type Summary = components['schemas']['Summary']
type Me = components['schemas']['Me']

const hours = 3_600_000
const filter = (q: string, sort?: 'first-seen') => ({ project: 'acme-payments', q, sort })

const summary: Summary = {
  lastRun: { number: 16, head: '7b2e4d0'.padEnd(40, '0'), receivedAt: new Date(Date.now() - 2 * hours).toISOString(), view: 'full', kept: 4, gaps: 0 },
  open: { total: 24, byProfile: [], filter: filter('status:open judgement:all') },
  triage: { undecided: 12, true: 6, false: 4, notExploitable: 2, medianDecisionMs: 72_000 },
  trend: { keptPerRun: [3, 4], newThisWeek: 3, resolvedThisWeek: 0 },
  undecided: { count: 12, filter: filter('status:open judgement:undecided') },
  unreviewed: { count: 1, filter: filter('status:open judgement:all list:unreviewed') },
  suppressed: 0,
  judgedLast7Days: 9,
  oldestUndecided: { days: 41, profile: 'security', level: 'medium', filter: filter('status:open judgement:undecided', 'first-seen') },
  noDecisionAfter14Days: { count: 5, of: 17, filter: filter('status:open judgement:undecided age:14-'), ofFilter: filter('status:all judgement:all age:14-') },
}

const project: Project = {
  slug: 'acme-payments',
  name: 'Acme payments',
  repository: 'https://code.example.com/acme/payments',
  defaultBranch: 'main',
  createdAt: '2026-12-01T10:00:00Z',
  summary,
}

const person = (role: string, permissions: string[]): Me => ({ issuerHost: 'sso.example.com', mode: 'oidc', name: 'Ada', projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const }, permissions, role, subject: 'ada' })
const admin = person('admin', ['projects.read', 'runs.read', 'findings.read', 'runs.upload', 'decisions.write', 'projects.write'])
const triager = person('triager', ['projects.read', 'runs.read', 'findings.read', 'runs.upload', 'decisions.write'])
const viewer = person('viewer', ['projects.read', 'runs.read', 'findings.read'])

const asOf = '2026-12-07T14:02:00'
const counted = (count: number, q: string) => ({ count, filter: filter(q) })
const open = { asOf, by: 'profile', groups: [{ key: 'security', label: 'security', open: counted(13, 'status:open'), undecided: counted(7, 'status:open judgement:undecided'), true: counted(3, 'status:open judgement:true'), notExploitable: counted(3, 'status:open judgement:not-exploitable'), false: counted(0, 'status:open judgement:false'), unreviewed: counted(0, 'status:open list:unreviewed') }] }
const runs = { asOf, runs: [{ number: 16, receivedAt: '2026-12-06T10:00:00', view: 'full', kept: 4, new: 3, seenBefore: 1, notSeenReviewedWhole: 2, notSeenNoEvidence: 17, gaps: 0, files: { whole: 3, part: 0, excluded: 0, unreviewed: 0, gap: 0 } }] }
const age = { asOf, dueDates: 'none', bins: [{ key: '0-7', fromDays: 0, toDays: 7, undecided: counted(3, 'status:open judgement:undecided age:0-7') }] }
const judgement = { asOf, minimum: 5, weeks: [{ weekStart: '2026-11-30', judged: 9, medianMs: 100_800_000, p90Ms: 777_600_000, belowMinimum: false }] }
const held = { asOf, by: 'agreement', minimum: 5, notCounted: { undecided: { count: 11 }, notByAPerson: 0 }, groups: [{ key: 'all-kept', judged: 12, held: 9, interval: { low: 0.4677, high: 0.9111 }, didNotHold: { count: 3 } }] }
const attention = { asOf, items: [{ kind: 'new-not-judged', project: { slug: 'acme-payments', name: 'Acme payments' }, run: 16, count: 3, filter: filter('status:open judgement:undecided new:16') }] }

const labels = { true: 41, false: 62, blind: 80, target: { from: 150, to: 170 }, pairs: { bothTrue: 5, bothFalse: 4, firstTrue: 2, secondTrue: 1, leftOut: 0 }, minPairs: 30, disagreements: 3 }

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

function answerAll(body: Project = project) {
  fake.answer('GET /v1/projects/acme-payments', { body })
  fake.answer('GET /v1/attention', { body: attention })
  fake.answer('GET /v1/stats/open', { body: open })
  fake.answer('GET /v1/stats/runs', { body: runs })
  fake.answer('GET /v1/stats/age', { body: age })
  fake.answer('GET /v1/stats/judgement-time', { body: judgement })
  fake.answer('GET /v1/stats/held', { body: held })
  fake.answer('GET /v1/projects/acme-payments/labels', { body: labels })
}

// `others` are the organization's other projects: with one, the project is not its only, and no card of first steps shows.
async function page(me: Me = admin, listed: Project | null = project, others: Project[] = []) {
  useSession().me.value = me
  useProjects().list.value = listed === null ? [] : [listed, ...others]
  const component = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'overview', component },
      { path: '/projects/:project', name: 'dashboard', component },
      { path: '/projects/:project/findings', name: 'queue', component },
      { path: '/projects/:project/runs/:run', name: 'run', component },
      { path: '/projects/:project/upload', name: 'upload', component },
      { path: '/projects/:project/settings', name: 'project-settings', component },
      { path: '/projects/:project/labels', name: 'blind-labels', component },
    ],
  })
  await router.push('/projects/acme-payments')
  mounted = mount(DashboardPage, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return mounted
}

const queryOf = (href: string | undefined) => new URL(href ?? '', 'https://example.com').searchParams

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  answerAll()
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
  useSession().reset()
  useProjects().reset()
})

describe('dashboardPage', () => {
  it('names the project, links its repository, and says its branch and its last run', async () => {
    const wrapper = await page()

    expect(wrapper.find('h1').text()).toBe('Acme payments')
    const head = wrapper.find('header p')
    expect(head.find('a').attributes('href')).toBe('https://code.example.com/acme/payments')
    expect(head.find('a').text()).toBe('code.example.com/acme/payments')
    expect(head.find('a').attributes('rel')).toBe('noopener noreferrer')
    expect(head.find('a').attributes('referrerpolicy')).toBe('no-referrer')
    expect(head.find('a').classes()).toContain('underline')
    expect(head.text()).toBe('code.example.com/acme/payments · default branch main · last run #16 of 7b2e4d0 (2h ago, a full result)')
    expect(head.find('time').text()).toBe('2h ago')
  })

  it('says a public view as one, and a project with no run as awaiting its first', async () => {
    fake.answer('GET /v1/projects/acme-payments', { body: { ...project, summary: { ...summary, lastRun: { ...summary.lastRun!, view: 'public' } } } })
    expect((await page()).find('header p').text()).toContain('(2h ago, a public view)')
  })

  it('draws the repository as text, not a link, when it is no https address', async () => {
    const wrapper = await page(admin, { ...project, repository: 'javascript:alert(1)' })

    expect(wrapper.find('header p a').exists()).toBe(false)
    expect(wrapper.find('header p').text()).toContain('javascript:alert(1)')
  })

  it('draws a project\'s name with the characters a person could not see made visible', async () => {
    const wrapper = await page(admin, { ...project, name: `Acme${String.fromCharCode(0x202E)}` })

    expect(wrapper.find('h1').text()).toBe('Acme<U+202E>')
  })

  it('draws the five tiles with their figures, lines and the queue each one opens', async () => {
    const wrapper = await page()
    const tiles = wrapper.findAll('[data-tile]')

    expect(tiles.map(tile => tile.find('.text-2xl').text())).toEqual(['24', '#16', '9', '41 days', '5'])
    expect(tiles.map(tile => tile.attributes('aria-label') ?? '')).toEqual([
      'Open: 24, 12 undecided · 1 unreviewed',
      'Last run: #16, 2h ago · 4 kept · no gap',
      '',
      'Oldest undecided: 41 days, security, medium · no due dates set',
      'No decision after 14 days: 5, of 17 shown 14 days or more',
    ])
  })

  it('says on the open tile how many of the open findings are suppressed, when any is', async () => {
    fake.answer('GET /v1/projects/acme-payments', { body: { ...project, summary: { ...summary, suppressed: 2 } } })
    const wrapper = await page()

    expect(wrapper.findAll('[data-tile]')[0]!.attributes('aria-label')).toBe('Open: 24, 12 undecided · 1 unreviewed · 2 suppressed')
  })

  it('opens the queue at the filter of each tile, the last run at its page, and the judged tile nowhere', async () => {
    const wrapper = await page()
    const hrefs = wrapper.findAll('[data-tile]').map(tile => tile.attributes('href'))

    expect(queryOf(hrefs[0]).get('q')).toBe('status:open judgement:all')
    expect(hrefs[1]).toBe('/projects/acme-payments/runs/16')
    expect(hrefs[2]).toBeUndefined()
    expect(hrefs[3]).toContain('/projects/acme-payments/findings')
    expect(queryOf(hrefs[3]).get('q')).toBe('status:open judgement:undecided')
    expect(queryOf(hrefs[3]).get('sort')).toBe('first-seen')
    expect(queryOf(hrefs[4]).get('q')).toBe('status:open judgement:undecided age:14-')
  })

  it('draws the open and the stale tiles as text, with no link, when their count is nothing', async () => {
    fake.answer('GET /v1/projects/acme-payments', {
      body: { ...project, summary: { ...summary, open: { ...summary.open, total: 0 }, noDecisionAfter14Days: { ...summary.noDecisionAfter14Days, count: 0 } } },
    })
    const tiles = (await page()).findAll('[data-tile]')

    expect(tiles.map(tile => tile.element.localName)).toEqual(['div', 'a', 'div', 'a', 'div'])
    expect(tiles[0]!.attributes('aria-label')).toBeUndefined()
    expect(tiles[4]!.attributes('aria-label')).toBeUndefined()
  })

  it('says none was shown 14 days or more, not of 0, when the stale tile is of nothing', async () => {
    fake.answer('GET /v1/projects/acme-payments', {
      body: { ...project, summary: { ...summary, noDecisionAfter14Days: { ...summary.noDecisionAfter14Days, count: 0, of: 0 } } },
    })
    const tiles = (await page()).findAll('[data-tile]')

    expect(tiles[4]!.text().replaceAll(/\s+/g, ' ')).toContain('none shown 14 days or more')
    expect(tiles[4]!.text()).not.toContain('of 0')
  })

  it('says a week with no decision timed, and no finding undecided', async () => {
    fake.answer('GET /v1/projects/acme-payments', {
      body: { ...project, summary: { ...summary, triage: { ...summary.triage, medianDecisionMs: undefined }, oldestUndecided: undefined, undecided: { count: 0 }, unreviewed: { count: 0 } } },
    })
    const wrapper = await page()
    const tiles = wrapper.findAll('[data-tile]')

    expect(tiles[2]!.text()).toContain('no decision timed yet')
    expect(tiles[3]!.text()).toContain('—')
    expect(tiles[3]!.text()).toContain('nothing undecided')
    expect(tiles[3]!.attributes('href')).toBeUndefined()
    expect(tiles[0]!.text()).toContain('0 undecided')
    expect(tiles[0]!.text()).not.toContain('unreviewed')
  })

  it('says the gaps of the last run', async () => {
    fake.answer('GET /v1/projects/acme-payments', { body: { ...project, summary: { ...summary, lastRun: { ...summary.lastRun!, gaps: 2 } } } })

    expect((await page()).findAll('[data-tile]')[1]!.text()).toContain('2h ago · 4 kept · 2 gaps')
  })

  describe('the change of a pull request', () => {
    const change = { run: 18, pullRequest: 231, new: 2, notSeen: 1, gaps: 0 }
    const row = (wrapper: VueWrapper) => wrapper.find('[data-change]')
    const withChange = (made: typeof change) => fake.answer('GET /v1/projects/acme-payments', { body: { ...project, summary: { ...summary, change: made } } })

    it('draws no row for a project whose summary names no pull request run', async () => {
      const wrapper = await page()

      expect(row(wrapper).exists()).toBe(false)
      expect(wrapper.text()).not.toContain('Change')
    })

    it('says the change under the tiles, as one link to the run', async () => {
      withChange(change)
      const wrapper = await page()
      const link = row(wrapper).find('a')

      expect(row(wrapper).text()).toBe('Change pull request 231: 2 new, 1 not seen (its file reviewed whole), no gap')
      expect(link.text()).toBe('pull request 231: 2 new, 1 not seen (its file reviewed whole), no gap')
      expect(link.attributes('href')).toBe('/projects/acme-payments/runs/18')
      expect(link.classes()).toContain('underline')
      const tiles = wrapper.findAll('[data-tile]')
      expect(tiles.at(-1)!.element.compareDocumentPosition(row(wrapper).element) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0)
      expect(row(wrapper).element.compareDocumentPosition(wrapper.find('h2').element) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0)
    })

    it.each([
      [{ ...change, new: 0, notSeen: 0 }, 'pull request 231: no new finding, no gap'],
      [{ ...change, new: 1, notSeen: 3, gaps: 1 }, 'pull request 231: 1 new, 3 not seen (their files reviewed whole), 1 gap'],
      [{ ...change, new: 0, notSeen: 1, gaps: 2 }, 'pull request 231: no new finding, 1 not seen (its file reviewed whole), 2 gaps'],
    ])('says each form of the line: %j', async (made, words) => {
      withChange(made)

      expect(row(await page()).find('a').text()).toBe(words)
    })

    it('draws no row while the summary did not load', async () => {
      fake.answer('GET /v1/projects/acme-payments', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))

      expect(row(await page()).exists()).toBe(false)
    })
  })

  it('draws each graph and what needs attention, each in its own card', async () => {
    const wrapper = await page()

    expect(wrapper.findAll('h2').map(title => title.text())).toEqual([
      'Open findings by judgement, per profile',
      'Kept findings per run, new and seen before',
      'Needs attention',
      'Age of undecided findings',
      'Time to a first judgement, by week',
      'How often the panel\'s kept claims held, when a person judged them',
      'Labels',
    ])
    expect(new URL(fake.made('GET /v1/attention')[0]!.url).searchParams.get('project')).toBe('acme-payments')
    expect(wrapper.text()).toContain('3 new in run #16, not judged yet')
  })

  it('offers an upload to a triager and an admin, and not to a viewer', async () => {
    const asAdmin = await page(admin)
    expect(asAdmin.find('header a[href="/projects/acme-payments/upload"]').text()).toBe('Upload a result')
    mounted?.unmount()

    const asViewer = await page(viewer)
    expect(asViewer.find('header a[href="/projects/acme-payments/upload"]').exists()).toBe(false)
    expect(asViewer.text()).not.toContain('Upload a result')
  })

  describe('a project no run has reached, beside others', () => {
    const awaiting = { ...project, summary: { ...summary, lastRun: undefined, open: { total: 0, byProfile: [] } } }
    const other = { ...project, slug: 'acme-web', name: 'Acme web' }
    const before = (first: Element, second: Element) => (first.compareDocumentPosition(second) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0

    it('reads —, and one empty card in the charts\' place, with the head\'s button and the card\'s', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })
      const wrapper = await page(admin, awaiting, [other])

      expect(wrapper.findAll('[data-tile]').map(tile => tile.find('.text-2xl').text())).toEqual(['—', '—', '—', '—', '—'])
      expect(wrapper.find('header p').text()).toContain('awaiting first run')
      expect(wrapper.text()).toContain('Awaiting first run')
      expect(wrapper.find('[data-slot="empty-icon"]').exists()).toBe(true)
      expect(wrapper.text()).toContain('No result has reached Acme payments yet. Run quorum with -f json and upload the file, or add one step to its CI.')
      expect(wrapper.findAll('a').filter(link => link.text() === 'Upload a result')).toHaveLength(2)
      expect(wrapper.find('[role="figure"]').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('Open findings by judgement')
    })

    const ciLinks = (wrapper: VueWrapper) => wrapper.find('[data-slot="empty"]').findAll('a').filter(link => link.text() === 'Add one step to its CI').map(link => link.attributes('href'))

    const sentence = (wrapper: VueWrapper) => wrapper.find('[data-slot="empty-description"]').text()
    const withCi = 'No result has reached Acme payments yet. Run quorum with -f json and upload the file, or add one step to its CI.'
    const withoutCi = 'No result has reached Acme payments yet. Run quorum with -f json and upload the file.'

    it('links Add one step to its CI to the card of the settings that holds it, for a role that manages CI\'s trust, and says so in the sentence', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })
      const wrapper = await page(admin, awaiting, [other])

      expect(ciLinks(wrapper)).toEqual(['/projects/acme-payments/settings#results-from-ci'])
      expect(sentence(wrapper)).toBe(withCi)
    })

    it.each([['a triager', triager], ['a viewer', viewer]])('draws no link to the card, and no clause about it, for %s, who cannot manage CI\'s trust', async (_who, me) => {
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })
      const wrapper = await page(me, awaiting, [other])

      expect(ciLinks(wrapper)).toEqual([])
      expect(sentence(wrapper)).toBe(withoutCi)
      expect(wrapper.text()).not.toContain('Add one step to its CI')
    })

    it('offers no Add one step to its CI for an archived project, which takes no result from CI either', async () => {
      const archived = { ...awaiting, archivedAt: '2026-12-02T09:00:00Z', archivedBy: { name: 'Ada' } }
      fake.answer('GET /v1/projects/acme-payments', { body: archived })

      const wrapper = await page(admin, archived, [other])

      expect(ciLinks(wrapper)).toEqual([])
      expect(sentence(wrapper)).toBe(withoutCi)
    })

    it('puts the empty card before the tiles, so that the next step is not below five empty cards', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })
      const wrapper = await page(admin, awaiting, [other])

      expect(before(wrapper.find('[data-slot="empty"]').element, wrapper.find('[data-tile]').element)).toBe(true)
    })

    it('draws no Needs attention, which would say nothing needs it of a project that has no run', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })
      const wrapper = await page(admin, awaiting, [other])

      expect(wrapper.find('section[aria-label="Needs attention"]').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('Nothing needs attention')
    })
  })

  describe('the card of steps to a first triage', () => {
    const awaiting = { ...project, summary: { ...summary, lastRun: undefined, open: { total: 0, byProfile: [] } } }
    const steps = (wrapper: VueWrapper) => wrapper.find('section[aria-label="Three steps to a first triage"]')

    it('stays on top while the organization\'s only project has no run read, with its first step Done', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })
      const wrapper = await page(admin, awaiting)
      const items = steps(wrapper).findAll('li')

      expect(items.map(item => item.find('h2').text())).toEqual(['Add a repository', 'Send a first result', 'Read and triage'])
      expect(items.map(item => item.text().includes('Done'))).toEqual([true, false, false])
      expect(steps(wrapper).find('form').exists()).toBe(false)
      expect(wrapper.find('header').element.nextElementSibling).toBe(steps(wrapper).element)
    })

    it('stands in for the Awaiting first run card: its second step holds the one Upload a result beside the head\'s, and no Needs attention is drawn', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })
      const wrapper = await page(admin, awaiting)
      const uploads = wrapper.findAll('a').filter(link => link.text() === 'Upload a result')

      expect(wrapper.find('[data-slot="empty"]').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('Awaiting first run')
      expect(uploads).toHaveLength(2)
      expect(uploads.map(link => link.element.closest('header') !== null)).toEqual([true, false])
      expect(steps(wrapper).findAll('li')[1]!.find('a').text()).toBe('Upload a result')
      expect(steps(wrapper).findAll('li')[1]!.findAll('a').map(link => [link.text(), link.attributes('href')])).toEqual([
        ['Upload a result', '/projects/acme-payments/upload'],
        ['Add one step to its CI', '/projects/acme-payments/settings#results-from-ci'],
      ])
      expect(steps(wrapper).find('section[aria-label="Needs attention"]').exists()).toBe(false)
      expect(wrapper.find('section[aria-label="Needs attention"]').exists()).toBe(false)
    })

    it('offers the step to its CI to a role that manages the trust, and the upload alone to one that cannot', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })

      const links = async (me: Me) => steps(await page(me, awaiting)).findAll('li')[1]!.findAll('a').map(link => link.text())
      expect(await links(triager)).toEqual(['Upload a result'])
      mounted?.unmount()
      expect(await links(viewer)).toEqual([])
    })

    it('says the step to its CI in the second step\'s line to the role that may add it, and not to one that may not', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })

      const line = async (me: Me) => steps(await page(me, awaiting)).findAll('li')[1]!.find('p').text()
      expect(await line(admin)).toBe('Upload a first result: run quorum with -f json, then drop the file on Upload, or add one step to its CI.')
      mounted?.unmount()
      expect(await line(triager)).toBe('Upload a first result: run quorum with -f json, then drop the file on Upload.')
      mounted?.unmount()
      expect(await line(viewer)).toBe('Upload a first result: run quorum with -f json, then drop the file on Upload.')
    })

    it('comes before the tiles, and offers a viewer no upload', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })
      const wrapper = await page(viewer, awaiting)

      expect(steps(wrapper).element.compareDocumentPosition(wrapper.find('[data-tile]').element) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0)
      expect(wrapper.findAll('a').filter(link => link.text() === 'Upload a result')).toHaveLength(0)
    })

    it('is drawn for a viewer too, since it says where the organization stands', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })

      expect(steps(await page(viewer, awaiting)).exists()).toBe(true)
    })

    it('leaves once a run is read', async () => {
      expect(steps(await page()).exists()).toBe(false)
    })

    it('is not drawn for an archived project, which takes no result, and nor is an upload offered for it', async () => {
      const archived = { ...awaiting, archivedAt: '2026-12-02T09:00:00Z', archivedBy: { name: 'Ada' } }
      fake.answer('GET /v1/projects/acme-payments', { body: archived })
      const wrapper = await page(admin, archived)

      expect(steps(wrapper).exists()).toBe(false)
      expect(wrapper.find('[data-slot="empty-icon"]').exists()).toBe(true)
      expect(wrapper.findAll('a').filter(link => link.text() === 'Upload a result')).toHaveLength(0)
    })

    it('is not drawn for a second project: the organization is past its first', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })
      useProjects().list.value = [awaiting, { ...project, slug: 'acme-web', name: 'Acme web' }]
      const wrapper = await page(admin, awaiting)
      useProjects().list.value = [awaiting, { ...project, slug: 'acme-web', name: 'Acme web' }]
      await flushPromises()

      expect(steps(wrapper).exists()).toBe(false)
    })

    it('is not drawn before the project\'s own summary says it has no run', async () => {
      let release: () => void = () => undefined
      const held = new Promise<void>((resolve) => { release = resolve })
      platform.current = async (request) => {
        if (new URL(request.url).pathname === '/v1/projects/acme-payments') {
          await held
        }
        return fake.fetch(request)
      }
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })
      const wrapper = await page(admin, awaiting)
      expect(steps(wrapper).exists()).toBe(false)

      release()
      await flushPromises()
      expect(steps(wrapper).exists()).toBe(true)
    })
  })

  it('leads whoever may decide to the blind labels, and nobody else', async () => {
    const linked = (wrapper: VueWrapper) => wrapper.find('section[aria-label="Labels"] a[href="/projects/acme-payments/labels"]').exists()

    expect(linked(await page(triager))).toBe(true)
    mounted!.unmount()
    const read = await page(viewer)
    expect(read.find('section[aria-label="Labels"]').text()).toContain('41 findings labelled true, 62 false.')
    expect(linked(read)).toBe(false)
  })

  describe('an archived project', () => {
    const archived = { ...project, archivedAt: '2026-12-02T09:00:00Z', archivedBy: { name: 'Ada' } }
    const refused = { kind: 'run-refused', project: { slug: 'acme-payments', name: 'Acme payments' }, run: 15, reason: 'The result is not valid JSON.' }

    it('leads nobody to its blind labels, of which it has none to give', async () => {
      const wrapper = await page(admin, archived)

      expect(wrapper.find('section[aria-label="Labels"]').text()).toContain('41 findings labelled true')
      expect(wrapper.find('section[aria-label="Labels"] a').exists()).toBe(false)
    })

    it('leaves out of Needs attention the lines that ask for a decision, and keeps the runs\'', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: archived })
      fake.answer('GET /v1/attention', { body: { asOf, items: [...attention.items, refused, { kind: 'undecided-old', project: { slug: 'acme-payments', name: 'Acme payments' }, count: 12, filter: filter('status:open judgement:undecided age:31-') }] } })
      const wrapper = await page(admin, archived)
      const card = wrapper.find('section[aria-label="Needs attention"]')

      expect(card.findAll('li').map(line => line.find('span').text())).toEqual(['Run #15 was refused when read: The result is not valid JSON.'])
    })

    it('says the project is archived when nothing else is left to ask', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: archived })
      const wrapper = await page(admin, archived)

      expect(wrapper.find('section[aria-label="Needs attention"]').text()).toContain('Nothing needs attention: Acme payments is archived.')
    })

    it('keeps asking for decisions on an active project', async () => {
      expect((await page()).find('section[aria-label="Needs attention"]').text()).toContain('3 new in run #16, not judged yet')
    })
  })

  it('does not offer a viewer the upload that the empty card would', async () => {
    fake.answer('GET /v1/projects/acme-payments', { body: { ...project, summary: { ...summary, lastRun: undefined } } })

    expect((await page(viewer)).text()).not.toContain('Upload a result')
  })

  it('fails on one card alone: the age says why, and the rest is drawn', async () => {
    fake.answer('GET /v1/stats/age', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const wrapper = await page()

    expect(wrapper.text()).toContain('The age of undecided findings did not load: Something went wrong on the platform\'s side. Reload to try again.')
    expect(wrapper.findAll('[role="alert"]')).toHaveLength(1)
    expect(wrapper.findAll('[role="figure"]').length).toBeGreaterThanOrEqual(4)
    expect(wrapper.findAll('[data-tile]')).toHaveLength(5)
  })

  it('says once, in the tiles\' place, that the summary did not load, and reads it again on Reload', async () => {
    fake.answer('GET /v1/projects/acme-payments', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const wrapper = await page()

    expect(wrapper.find('h1').text()).toBe('Acme payments')
    expect(wrapper.findAll('[data-tile]')).toHaveLength(0)
    const alerts = wrapper.findAll('[role="alert"]').filter(alert => alert.text().includes('The summary did not load'))
    expect(alerts).toHaveLength(1)
    expect(alerts[0]!.text()).toContain('The summary did not load: Something went wrong on the platform\'s side. Reload to try again.')

    fake.answer('GET /v1/projects/acme-payments', { body: project })
    await alerts[0]!.find('button').trigger('click')
    await flushPromises()

    expect(wrapper.findAll('[data-tile]').map(tile => tile.find('.text-2xl').text())).toEqual(['24', '#16', '9', '41 days', '5'])
  })

  it('reads the summary again when the tab comes back to tiles of more than 5 minutes ago, and keeps them until the new ones come', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    try {
      const wrapper = await page()
      expect(fake.made('GET /v1/projects/acme-payments')).toHaveLength(1)
      fake.answer('GET /v1/projects/acme-payments', { body: { ...project, summary: { ...summary, judgedLast7Days: 10 } } })

      vi.setSystemTime(Date.now() + 5 * 60_000 + 1)
      document.dispatchEvent(new Event('visibilitychange'))
      expect(wrapper.findAll('[data-tile]')[2]!.find('.text-2xl').text()).toBe('9')
      await flushPromises()

      expect(fake.made('GET /v1/projects/acme-payments')).toHaveLength(2)
      expect(wrapper.findAll('[data-tile]')[2]!.find('.text-2xl').text()).toBe('10')
    } finally {
      vi.useRealTimers()
    }
  })

  it('ends the head after the branch, with no join left hanging, while the summary has not come or did not', async () => {
    fake.answer('GET /v1/projects/acme-payments', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const wrapper = await page()

    expect(wrapper.find('header p').text()).toBe('code.example.com/acme/payments · default branch main')
  })

  it('says one thing for a project the list does not hold, and draws no tile and no card', async () => {
    fake.answer('GET /v1/projects', { body: [] })
    fake.answer('GET /v1/projects/acme-payments', problem(404, 'project.not-found', 'No such project.'))
    const wrapper = await page(admin, null)

    expect(wrapper.find('h1').text()).toBe('No such project: acme-payments is not one you can read.')
    expect(wrapper.find('a').text()).toBe('Go to the overview')
    expect(wrapper.findAll('[data-tile]')).toHaveLength(0)
    expect(wrapper.findAll('section')).toHaveLength(1)
    expect(wrapper.findAll('[role="alert"]')).toHaveLength(0)
  })

  it('draws the unknown project\'s sentence through the shown text component', async () => {
    fake.answer('GET /v1/projects', { body: [] })
    fake.answer('GET /v1/projects/acme-payments', problem(404, 'project.not-found', 'No such project.'))
    const wrapper = await page(admin, null)

    expect(wrapper.find('h1 [data-shown-text]').text()).toBe('No such project: acme-payments is not one you can read.')
  })

  describe('while the list is read again after the navigation', () => {
    // The platform's answer to the list is held back until the test lets it go, as a slow read is.
    function gated() {
      let release!: () => void
      const open = new Promise<void>((resolve) => {
        release = resolve
      })
      platform.current = async (request) => {
        if (new URL(request.url).pathname === '/v1/projects') {
          await open
        }
        return fake.fetch(request)
      }
      return release
    }
    const listed = (body: Project[]) => fake.answer('GET /v1/projects', { body })

    it('waits, and says no project is unknown, while the read of the list is under way', async () => {
      gated()
      listed([])
      const wrapper = await page(admin, null)

      expect(wrapper.find('h1').text()).toBe('acme-payments')
      expect(wrapper.text()).not.toContain('No such project')
      expect(wrapper.findAll('[data-tile]')).toHaveLength(0)
      expect(wrapper.find('[role="status"]').exists()).toBe(true)
    })

    it('says what it waits for once the wait has taken 300 ms, and not before', async () => {
      vi.useFakeTimers()
      try {
        gated()
        listed([])
        const wrapper = await page(admin, null)
        expect(wrapper.find('[role="status"]').text()).toBe('')

        await vi.advanceTimersByTimeAsync(300)

        expect(wrapper.find('[role="status"]').text()).toBe('Looking for acme-payments…')
        expect(wrapper.find('[data-slot="skeleton"]').exists()).toBe(true)
      } finally {
        vi.useRealTimers()
      }
    })

    it('draws the dashboard when the read brings a project created elsewhere, and never said it unknown', async () => {
      const release = gated()
      listed([project])
      const wrapper = await page(admin, null)
      expect(wrapper.text()).not.toContain('No such project')

      release()
      await flushPromises()

      expect(wrapper.find('h1').text()).toBe('Acme payments')
      expect(wrapper.text()).not.toContain('No such project')
      expect(wrapper.findAll('[data-tile]')).toHaveLength(5)
    })

    it('says the project is unknown once a read of the list that began after the address lacks it', async () => {
      const release = gated()
      listed([])
      fake.answer('GET /v1/projects/acme-payments', problem(404, 'project.not-found', 'No such project.'))
      const wrapper = await page(admin, null)

      release()
      await flushPromises()

      expect(wrapper.find('h1').text()).toBe('No such project: acme-payments is not one you can read.')
      expect(wrapper.find('h1 [data-shown-text]').exists()).toBe(true)
      expect(fake.made('GET /v1/projects')).toHaveLength(1)
    })

    it('says the list could not be read, and never that the project is unknown, when the read failed', async () => {
      fake.answer('GET /v1/projects', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      fake.answer('GET /v1/projects/acme-payments', problem(404, 'project.not-found', 'No such project.'))
      const wrapper = await page(admin, null)

      expect(wrapper.text()).not.toContain('No such project')
      expect(wrapper.find('h1').text()).toBe('acme-payments')
      const alert = wrapper.find('[role="alert"]')
      expect(alert.text()).toContain('Whether acme-payments is a project you can read is not known: the list of projects did not load. Reload to try again.')
      expect(alert.find('button').text()).toBe('Reload')
      expect(wrapper.findAll('[data-tile]')).toHaveLength(0)
    })

    it('reads the list again on Reload, and draws the dashboard when the read succeeds', async () => {
      fake.answer('GET /v1/projects', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      const wrapper = await page(admin, null)
      expect(wrapper.find('[role="alert"]').exists()).toBe(true)

      listed([project])
      await wrapper.find('[role="alert"] button').trigger('click')
      await flushPromises()

      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
      expect(wrapper.find('h1').text()).toBe('Acme payments')
    })

    it('says the list could not be read again when the read of Reload fails too, and unknown when it lacks the project', async () => {
      fake.answer('GET /v1/projects', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      const wrapper = await page(admin, null)
      fake.answer('GET /v1/projects/acme-payments', problem(404, 'project.not-found', 'No such project.'))

      await wrapper.find('[role="alert"] button').trigger('click')
      await flushPromises()
      expect(wrapper.find('[role="alert"]').text()).toContain('is not known')

      listed([])
      await wrapper.find('[role="alert"] button').trigger('click')
      await flushPromises()

      expect(wrapper.find('h1').text()).toBe('No such project: acme-payments is not one you can read.')
    })

    it('asks for a read of its own when the one under way began before the address was reached, which may lack the project', async () => {
      vi.useFakeTimers({ toFake: ['Date'] })
      try {
        const release = gated()
        const answers = [[], [project]]
        fake.answer('GET /v1/projects', () => ({ body: answers.shift() ?? [project] }))
        vi.setSystemTime(new Date('2026-12-08T10:00:00Z'))
        const early = useProjects().refresh()
        vi.setSystemTime(new Date('2026-12-08T10:00:05Z'))
        const wrapper = await page(admin, null)
        expect(wrapper.text()).not.toContain('No such project')

        release()
        await early
        await flushPromises()

        expect(fake.made('GET /v1/projects')).toHaveLength(2)
        expect(wrapper.text()).not.toContain('No such project')
        expect(wrapper.find('h1').text()).toBe('Acme payments')
      } finally {
        vi.useRealTimers()
      }
    })

    it('does not read the list for a project the list holds', async () => {
      const wrapper = await page()

      expect(wrapper.find('h1').text()).toBe('Acme payments')
      expect(fake.made('GET /v1/projects')).toHaveLength(0)
    })
  })
})
