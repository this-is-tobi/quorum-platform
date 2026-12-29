import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { openGroup } from '~/test/open'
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
const openTotal = openGroup('acme-payments', { undecided: 12, true: 6, notExploitable: 2, false: 4 })
const open = { asOf, by: 'profile', groups: [openGroup('security', { undecided: 7, true: 3, notExploitable: 2 }, 'profile:security')], total: openTotal }
const rows = [{ number: 4, file: 'src/refunds/handler.ts', line: 48, judgement: { value: 'undecided' } }]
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
  fake.answer('GET /v1/projects/acme-payments/findings', { body: { rows, shown: 1, total: 1 } })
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
      { path: '/projects/:project/findings/:finding', name: 'finding', component },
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
  const headings = (wrapper: VueWrapper) => wrapper.findAll('h2').map(title => title.text())
  const parts = ['What else needs a person', 'Where they are', 'What each run kept', 'By profile', 'The last run', 'How the judging goes', 'Labels']
  const said = (wrapper: VueWrapper, selector: string) => wrapper.get(selector).text().replace(/\s+/g, ' ')
  const lines = (wrapper: VueWrapper) => wrapper.findAll('section[aria-label="What else needs a person"] li')
  const addresses = () => fake.requests.map(request => `${new URL(request.url).pathname}${new URL(request.url).search}`)

  it('draws one title and then each part under its own heading, in order', async () => {
    const wrapper = await page()

    expect(wrapper.findAll('h1').map(title => title.text())).toEqual(['Twelve findings wait for a person'])
    expect(headings(wrapper)).toEqual(parts)
  })

  it('reads what several parts share once, and nothing twice', async () => {
    await page()

    expect(addresses().filter((address, at) => addresses().indexOf(address) !== at)).toEqual([])
    expect(fake.made('GET /v1/projects/acme-payments')).toHaveLength(1)
    expect(fake.made('GET /v1/stats/open')).toHaveLength(1)
    expect(fake.made('GET /v1/stats/runs')).toHaveLength(1)
    expect(fake.made('GET /v1/stats/summary')).toHaveLength(0)
  })

  it('keeps every figure the tiles had, each where it is now said', async () => {
    const wrapper = await page()

    // Open: the half circle's caption.
    expect(wrapper.text()).toContain('wait, of 24 open')
    // Judged in the last 7 days, and the median.
    expect(said(wrapper, '[data-week]')).toBe('9 judged in the last 7 days, 1 minute each at the median.')
    // Oldest undecided: a link in the sentence, its profile and level beside it.
    const oldest = wrapper.get('[data-sentence] a')
    expect(oldest.text()).toBe('41 days ago')
    expect(said(wrapper, '[data-sentence]')).toContain('41 days ago (security, medium).')
    expect(queryOf(oldest.attributes('href')).get('sort')).toBe('first-seen')
    // No decision after 14 days: the first line of what else needs a person.
    expect(lines(wrapper)[0]!.text()).toContain('5 have had no decision for 14 days, of 17 shown that long')
    expect(queryOf(lines(wrapper)[0]!.get('a').attributes('href')).get('q')).toBe('status:open judgement:undecided age:14-')
    // The last run, with its gaps.
    expect(said(wrapper, '[data-last]')).toBe('Run #16 read 7b2e4d0, 2h ago: a full result. It kept 4 findings, 3 of them new, and had no gap.')
  })

  it('says the sentence beside the half circle from the open figures and the summary', async () => {
    const wrapper = await page()

    expect(said(wrapper, '[data-sentence]')).toBe('The panel kept 24 that are still open. People have judged 12 of them. The oldest one waiting was first seen 41 days ago (security, medium).')
  })

  it('says the pull request run\'s change in the last run, as one link to it', async () => {
    fake.answer('GET /v1/projects/acme-payments', { body: { ...project, summary: { ...summary, change: { run: 18, pullRequest: 231, new: 2, notSeen: 1, gaps: 0 } } } })
    const wrapper = await page()

    expect(wrapper.get('[data-change] a').text()).toBe('Pull request 231: 2 new, 1 not seen (its file reviewed whole), no gap')
    expect(wrapper.get('[data-change] a').attributes('href')).toBe('/projects/acme-payments/runs/18')
  })

  it('draws the folders, and reads no list of the findings for a map, past what a half circle seats', async () => {
    const total = openGroup('acme-payments', { undecided: 100, true: 75 })
    fake.answer('GET /v1/stats/open', () => ({ body: { ...open, total, folders: 1, groups: [openGroup('apps', { undecided: 100, true: 75 }, 'folder:apps')] } }))

    const wrapper = await page()

    expect(wrapper.text()).toContain('One seat stands for 5 findings.')
    expect(wrapper.findAll('[data-folder]')).toHaveLength(1)
    expect(addresses().filter(address => address.includes('by=folder'))).toHaveLength(1)
    expect(addresses().filter(address => address.includes('/findings?') && address.includes('judgement%3Aall'))).toEqual([])
  })

  it('draws a map of the findings, one link each, within it', async () => {
    const wrapper = await page()

    expect(wrapper.findAll('[data-map] a').map(link => [link.text(), link.attributes('href')])).toEqual([['48', '/projects/acme-payments/findings/4']])
    expect(wrapper.findAll('[data-folder]')).toHaveLength(0)
  })

  it('draws a project\'s name with the characters a person could not see made visible, while its findings are read', async () => {
    platform.current = async request => new URL(request.url).pathname === '/v1/stats/open' ? new Promise<Response>(() => {}) : fake.fetch(request)
    const wrapper = await page(admin, { ...project, name: `Acme${String.fromCharCode(0x202E)}` })

    expect(wrapper.find('h1').text()).toBe('Acme<U+202E>')
  })

  it('offers an upload to a triager and an admin, and not to a viewer', async () => {
    const uploads = async (me: Me) => (await page(me)).findAll('a').filter(link => link.text() === 'Upload a result').map(link => link.attributes('href'))

    expect(await uploads(admin)).toEqual(['/projects/acme-payments/upload'])
    mounted?.unmount()
    expect(await uploads(viewer)).toEqual([])
  })

  it('leads to the next finding to judge, which a viewer reads', async () => {
    const next = async (me: Me) => (await page(me)).findAll('a').find(link => link.text() === 'Judge the next one' || link.text() === 'Read the next one')

    expect((await next(admin))!.attributes('href')).toBe('/projects/acme-payments/findings/4?sort=level')
    mounted?.unmount()
    expect((await next(viewer))!.text()).toBe('Read the next one')
  })

  describe('a project no run has reached', () => {
    const awaiting = { ...project, summary: { ...summary, lastRun: undefined, oldestUndecided: undefined, open: { total: 0, byProfile: [] } } }
    const other = { ...project, slug: 'acme-web', name: 'Acme web' }
    const answerAwaiting = (body: Project = awaiting) => fake.answer('GET /v1/projects/acme-payments', { body })
    const links = (wrapper: VueWrapper, words: string) => wrapper.findAll('a').filter(link => link.text() === words).map(link => link.attributes('href'))
    const withCi = 'No result has reached Acme payments yet. Run quorum with -f json and upload the file, or add one step to its CI.'
    const withoutCi = 'No result has reached Acme payments yet. Run quorum with -f json and upload the file.'

    it('draws free seats with no finding, what it waits for, and no other part', async () => {
      answerAwaiting()
      const wrapper = await page(admin, awaiting, [other])

      expect(wrapper.find('h1').text()).toBe('Waiting for a first run')
      expect(wrapper.get('[role="img"]').attributes('aria-label')).toBe('No finding yet: every seat is empty')
      expect(wrapper.text()).toMatch(/0\s*findings/)
      expect(wrapper.text()).toContain(withCi)
      expect(links(wrapper, 'Upload a result')).toEqual(['/projects/acme-payments/upload'])
      expect(links(wrapper, 'Add one step to its CI')).toEqual(['/projects/acme-payments/settings#results-from-ci'])
      expect(headings(wrapper)).toEqual([])
    })

    it.each([['a triager', triager], ['a viewer', viewer]])('names no step to CI to %s, who cannot manage its trust', async (_who, me) => {
      answerAwaiting()
      const wrapper = await page(me, awaiting, [other])

      expect(links(wrapper, 'Add one step to its CI')).toEqual([])
      expect(wrapper.text()).toContain(withoutCi)
      expect(links(wrapper, 'Upload a result')).toHaveLength(me === triager ? 1 : 0)
    })

    it('offers no way to send a result to an archived project, which takes none', async () => {
      const archived = { ...awaiting, archivedAt: '2026-12-02T09:00:00Z', archivedBy: { name: 'Ada' } }
      answerAwaiting(archived)
      const wrapper = await page(admin, archived)

      expect(links(wrapper, 'Upload a result')).toEqual([])
      expect(links(wrapper, 'Add one step to its CI')).toEqual([])
      expect(wrapper.find('section[aria-label="Three steps to a first triage"]').exists()).toBe(false)
    })
  })

  describe('the card of steps to a first triage', () => {
    const awaiting = { ...project, summary: { ...summary, lastRun: undefined, open: { total: 0, byProfile: [] } } }
    const steps = (wrapper: VueWrapper) => wrapper.find('section[aria-label="Three steps to a first triage"]')

    it('follows the head while the organization\'s only project has no run read, with its first step Done', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })
      const wrapper = await page(admin, awaiting)
      const items = steps(wrapper).findAll('li')

      expect(items.map(item => item.find('h2').text())).toEqual(['Add a repository', 'Send a first result', 'Read and triage'])
      expect(items.map(item => item.text().includes('Done'))).toEqual([true, false, false])
      expect(steps(wrapper).find('form').exists()).toBe(false)
      expect(wrapper.find('h1').element.compareDocumentPosition(steps(wrapper).element) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0)
      // The head holds the ways to send a result: the steps say what to do.
      expect(steps(wrapper).findAll('a')).toEqual([])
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

    it('leaves once a run is read', async () => {
      expect(steps(await page()).exists()).toBe(false)
    })

    it('is not drawn for a second project: the organization is past its first', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: awaiting })
      const wrapper = await page(admin, awaiting, [{ ...project, slug: 'acme-web', name: 'Acme web' }])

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

    it('asks nobody for a decision on it, and keeps what its runs say', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: archived })
      fake.answer('GET /v1/attention', { body: { asOf, items: [...attention.items, refused] } })
      const wrapper = await page(admin, archived)

      expect(lines(wrapper).map(line => line.get('span').text())).toEqual(['Run #15 was refused when read: The result is not valid JSON.'])
    })

    it('offers to read the next finding, never to judge it, which it takes from nobody', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: archived })

      const words = (await page(admin, archived)).findAll('a').map(link => link.text())

      expect(words).toContain('Read the next one')
      expect(words).not.toContain('Judge the next one')
    })

    it('draws no part of what needs a person when nothing is left to ask', async () => {
      fake.answer('GET /v1/projects/acme-payments', { body: archived })
      const wrapper = await page(admin, archived)

      expect(headings(wrapper)).toEqual(parts.slice(1))
    })
  })

  it('fails on one part alone: the age says why, and the rest is drawn', async () => {
    fake.answer('GET /v1/stats/age', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const wrapper = await page()

    expect(wrapper.text()).toContain('The age of undecided findings did not load: Something went wrong on the platform\'s side. Reload to try again.')
    expect(wrapper.findAll('[role="alert"]')).toHaveLength(1)
    expect(headings(wrapper)).toEqual(parts)
    expect(wrapper.findAll('[data-map] a')).toHaveLength(1)
  })

  it('says in the last run that the summary did not load, draws the rest, and reads it again on Reload', async () => {
    fake.answer('GET /v1/projects/acme-payments', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const wrapper = await page()

    expect(wrapper.find('h1').text()).toBe('Twelve findings wait for a person')
    const alerts = wrapper.findAll('[role="alert"]')
    expect(alerts.map(alert => alert.text().replace('Reload', ''))).toHaveLength(1)
    expect(alerts[0]!.text()).toContain('The summary did not load: Something went wrong on the platform\'s side. Reload to try again.')
    expect(wrapper.find('[data-week]').exists()).toBe(false)

    fake.answer('GET /v1/projects/acme-payments', { body: project })
    await alerts[0]!.find('button').trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.find('[data-week]').exists()).toBe(true)
  })

  it('reads the summary again when the tab comes back to figures of more than 5 minutes ago, and keeps them until the new ones come', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    try {
      const wrapper = await page()
      expect(fake.made('GET /v1/projects/acme-payments')).toHaveLength(1)
      fake.answer('GET /v1/projects/acme-payments', { body: { ...project, summary: { ...summary, judgedLast7Days: 10 } } })

      vi.setSystemTime(Date.now() + 5 * 60_000 + 1)
      document.dispatchEvent(new Event('visibilitychange'))
      expect(wrapper.get('[data-week]').text()).toContain('9 judged')
      await flushPromises()

      expect(fake.made('GET /v1/projects/acme-payments')).toHaveLength(2)
      expect(wrapper.get('[data-week]').text()).toContain('10 judged')
    } finally {
      vi.useRealTimers()
    }
  })

  it('says one thing for a project the list does not hold, and draws no part of it', async () => {
    fake.answer('GET /v1/projects', { body: [] })
    fake.answer('GET /v1/projects/acme-payments', problem(404, 'project.not-found', 'No such project.'))
    const wrapper = await page(admin, null)

    expect(wrapper.find('h1').text()).toBe('No such project: acme-payments is not one you can read.')
    expect(wrapper.find('a').text()).toBe('Go to the overview')
    expect(headings(wrapper)).toEqual([])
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
      expect(headings(wrapper)).toEqual([])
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

      expect(wrapper.find('h1').text()).toBe('Twelve findings wait for a person')
      expect(wrapper.text()).not.toContain('No such project')
      expect(headings(wrapper)).toEqual(parts)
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
      expect(headings(wrapper)).toEqual([])
    })

    it('reads the list again on Reload, and draws the dashboard when the read succeeds', async () => {
      fake.answer('GET /v1/projects', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      const wrapper = await page(admin, null)
      expect(wrapper.find('[role="alert"]').exists()).toBe(true)

      listed([project])
      await wrapper.find('[role="alert"] button').trigger('click')
      await flushPromises()

      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
      expect(headings(wrapper)).toEqual(parts)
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
        expect(headings(wrapper)).toEqual(parts)
      } finally {
        vi.useRealTimers()
      }
    })

    it('does not read the list for a project the list holds', async () => {
      const wrapper = await page()

      expect(headings(wrapper)).toEqual(parts)
      expect(fake.made('GET /v1/projects')).toHaveLength(0)
    })
  })
})
