import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { Empty } from '~/components/ui/empty'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { useToast } from '~/composables/useToast'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import QueuePage from './QueuePage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

// The reason dialogs load on the first ask: a spec holds that load back with a gate, to see the page while it is on its way, and
// makes it fail with the failure the loader throws when the gate opens.
const dialogLoad = vi.hoisted(() => ({ gate: undefined as undefined | Promise<void>, failure: undefined as undefined | Error, calls: 0 }))

vi.mock('~/lib/reason-dialogs', async (original) => {
  const module = await original<typeof import('~/lib/reason-dialogs')>()
  return {
    ...module,
    async loadReasonDialogs() {
      dialogLoad.calls++
      await dialogLoad.gate
      if (dialogLoad.failure !== undefined) {
        throw dialogLoad.failure
      }
      return module.loadReasonDialogs()
    },
  }
})

type Row = components['schemas']['FindingRow']
type Queue = components['schemas']['Queue']
type Project = components['schemas']['Project']

const person = (role: string, permissions: string[]) => ({ name: 'Tess', issuerHost: 'keycloak.example.com', subject: 'tess', mode: 'oidc' as const, role, permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const triager = person('triager', ['findings.read', 'decisions.write', 'runs.upload'])
const viewer = person('viewer', ['findings.read'])

function listed(slug: string, name: string, undecided: number, open: number, extra: Partial<Project> = {}): Project {
  return {
    slug,
    name,
    repository: `https://code.example.com/acme/${slug}`,
    defaultBranch: 'main',
    createdAt: '2026-12-01T10:00:00Z',
    counts: { open: { count: open }, undecided: { count: undecided } },
    ...extra,
  }
}
const payments = listed('acme-payments', 'Acme payments', 12, 24)
const web = listed('acme-web', 'Acme web', 3, 5)

function row(number: number, extra: Partial<Row> = {}): Row {
  return {
    number,
    profile: 'security',
    list: 'kept',
    level: 'high',
    votes: { kept: 3, total: 3, dissent: [], failed: [] },
    judgement: { value: 'undecided' },
    lifecycle: 'open',
    run: 4,
    firstSeen: '2026-12-01T10:00:00Z',
    firstRun: 2,
    runs: 3,
    file: `src/file-${number}.ts`,
    line: number * 10,
    summary: `Claim ${number}.`,
    ...extra,
  }
}

function queue(rows: Row[], extra: Partial<Queue> = {}): Queue {
  return {
    rows,
    shown: rows.length,
    total: rows.length,
    discardedHidden: 2,
    hidden: { suppressed: 0 },
    readRuns: 4,
    lastRun: { number: 4, head: 'c'.repeat(40), view: 'full' },
    ...extra,
  }
}

const decision = (id: string, axis: string, value: string, extra: object = {}) => ({ id, axis, value, createdAt: '2026-12-05T10:00:00Z', decider: { name: 'Tess' }, ...extra })

const queueOf = (project: string) => `GET /v1/projects/${project}/findings`
const decideOf = (project: string, number: number) => `POST /v1/projects/${project}/findings/${number}/decisions`
const batch = 'POST /v1/decisions'
const projectsList = 'GET /v1/projects'
const payment = queueOf('acme-payments')

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined
// A request a spec holds back until it says so, to see what the page does with an answer that comes late.
let gate: { match: (request: Request) => boolean, open: Promise<void> } | undefined

async function page(at = '/projects/acme-payments/findings') {
  const component = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/findings', name: 'findings', component: QueuePage, meta: { layout: 'app', scope: 'org', crumbs: () => [] } },
      { path: '/projects/:project/findings', name: 'queue', component: QueuePage, meta: { layout: 'app', scope: 'project', crumbs: () => [] } },
      { path: '/projects/:project/findings/:finding', name: 'finding', component },
      { path: '/projects/:project/upload', name: 'upload', component },
      { path: '/upload', name: 'upload-chooser', component },
    ],
  })
  await router.push(at)
  // The test's own app: the router view holds the page, which the router reuses across projects and scopes, as the app's does.
  mounted = mount({ template: '<RouterView />' }, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { wrapper: mounted, router }
}

const grid = () => document.body.querySelector('table')
// The rows of findings: a file's heading is a row of the grid and none of these.
const bodyRows = (wrapper: VueWrapper) => wrapper.findAll('tbody tr:not([data-group])')
const headings = (wrapper: VueWrapper) => wrapper.findAll('tr[data-group] th').map(th => th.text().replace(/\s+/g, ' '))
const cell = (wrapper: VueWrapper, rowIndex: number, column: string) => bodyRows(wrapper)[rowIndex]!.find(`[data-column="${column}"]`)
// What a row says its finding is, after the runs that held it: nothing, for one that is undecided and open.
function triageOf(wrapper: VueWrapper, rowIndex: number): string {
  return /(?:in \d+ runs|run #\d+), (.+)$/.exec(bodyRows(wrapper)[rowIndex]!.find('[data-under]').text())?.[1] ?? 'undecided'
}
const triageCells = (wrapper: VueWrapper) => bodyRows(wrapper).map((_, index) => triageOf(wrapper, index))
// The judgement each row's line wears.
const worn = (wrapper: VueWrapper) => bodyRows(wrapper).map(tr => tr.find('.qp-pill').classes().find(name => name.startsWith('qp-pill-'))!.slice('qp-pill-'.length))
const checkbox = (wrapper: VueWrapper, number: number) => wrapper.find(`[role="checkbox"][aria-label="Select finding #${number}"]`)
const bulkBar = () => document.body.querySelector<HTMLElement>('[data-slot="bulk-bar"]')
const button = (scope: ParentNode, name: string) => [...scope.querySelectorAll<HTMLElement>('button')].find(candidate => candidate.textContent?.trim() === name)
const menuItem = (name: string) => [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find(item => item.textContent?.trim() === name)!
const dialog = () => document.body.querySelector<HTMLElement>('[role="dialog"]')
const profileSelect = (wrapper: VueWrapper) => wrapper.find('select[id$="-profile"]').findAll('option').map(option => option.text())
const judgementSelect = () => document.body.querySelector<HTMLSelectElement>('select[id$="-judgement"]')!

async function openMenu(wrapper: VueWrapper, number: number) {
  await wrapper.find(`button[aria-label="Triage #${number}"]`).trigger('keydown', { key: 'Enter' })
  await flushPromises()
}

async function select(wrapper: VueWrapper, ...numbers: number[]) {
  for (const number of numbers) {
    await checkbox(wrapper, number).trigger('click')
  }
  await flushPromises()
}

// What the last toast said and the action it offered.
const said = () => vi.mocked(toast).mock.lastCall as unknown as [string, { icon?: unknown, classes?: { title?: string }, action?: { label: string, onClick: () => void } }?]
// The mark of the last toast: the check of an action done, the failure's colour of one that did not happen, or neither.
function mark() {
  const options = said()[1]
  return options?.icon === undefined ? options?.classes?.title === 'text-destructive' ? 'failed' : 'partly' : 'done'
}
async function undo() {
  said()[1]!.action!.onClick()
  await flushPromises()
}
// The toasts that offered an Undo and that no page has dismissed: the ones a person could still press.
function standingUndos() {
  const dismissed = new Set(vi.mocked(toast.dismiss).mock.calls.map(([id]) => id))
  return vi.mocked(toast).mock.calls.flatMap(([, options], index) => options?.action === undefined ? [] : [vi.mocked(toast).mock.results[index]!.value as string | number]).filter(id => !dismissed.has(id))
}

async function recordInDialog(reason: string, name: string) {
  const radio = [...document.body.querySelectorAll<HTMLElement>('[role="dialog"] [role="radio"]')].find(candidate => document.querySelector(`label[for="${candidate.id}"]`)?.textContent?.startsWith(reason))!
  radio.click()
  await flushPromises()
  button(dialog()!, name)!.click()
  await flushPromises()
}

// The dialogs' code is read once, before the specs: a page's first ask, which every spec makes on a page of its own, then
// finds it in the module cache and opens its dialog as soon as the page has settled. The specs that look at the load itself hold
// it back with the gate.
beforeAll(async () => {
  await Promise.all([import('~/components/WhyFalseDialog.vue'), import('~/components/WhyNotExploitableDialog.vue')])
})

// Holds the dialogs' load back until the spec opens the gate.
function holdDialogs() {
  let open!: () => void
  dialogLoad.gate = new Promise<void>((resolve) => {
    open = resolve
  })
  return open
}

beforeEach(() => {
  dialogLoad.gate = undefined
  dialogLoad.failure = undefined
  dialogLoad.calls = 0
  fake = fakePlatform()
  gate = undefined
  platform.current = async (request) => {
    if (gate?.match(request)) {
      await gate.open
    }
    return fake.fetch(request)
  }
  useSession().reset()
  useSession().config.value = platformConfig()
  useSession().me.value = triager
  useProjects().reset()
  useProjects().list.value = [payments, web]
  useToast().reset()
  fake.answer(projectsList, { body: [payments, web] })
  fake.answer('GET /v1/stats/open', { body: { asOf: '2026-12-09T10:00:00Z', by: 'profile', groups: [{ key: 'security' }, { key: 'code-review' }] } })
  fake.answer(payment, { body: queue([row(1), row(2, { level: 'low', rule: 'io-errors' }), row(3, { list: 'unreviewed', level: undefined })]) })
  fake.answer('GET /v1/settings/triage', { body: { notExploitableDays: 180, suppressionDays: 180 } })
})

afterEach(() => {
  vi.useRealTimers()
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
  document.documentElement.classList.remove('has-bulk')
})

describe('queuePage', () => {
  it('titles the page, says what the project holds, and draws the grid, each file\'s rows under its name, and what is under it', async () => {
    fake.answer(payment, { body: queue([row(1, { file: 'src/a.ts' }), row(2, { file: 'src/a.ts', level: 'low', rule: 'io-errors' }), row(3, { list: 'unreviewed', level: undefined, file: 'src/b.ts' })]) })
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Findings')
    expect(wrapper.find('header p').text()).toBe('Acme payments · 12 undecided of 24 open')
    expect(grid()!.getAttribute('aria-label')).toBe('Findings of Acme payments')
    expect(wrapper.findAll('thead th').map(th => th.text())).toEqual(['Select all shown', 'Line', 'Finding', 'Votes', 'Details', 'Triage'])
    expect(headings(wrapper)).toEqual(['src/a.ts', 'src/b.ts'])
    expect(cell(wrapper, 0, 'line').text()).toBe('1010 in src/a.ts: finding #1, undecided')
    expect(cell(wrapper, 0, 'finding').text()).toBe('Claim 1.#1, #2–#4 in 3 runs')
    expect(cell(wrapper, 1, 'finding').text()).toBe('Claim 2.#2, io-errors, #2–#4 in 3 runs')
    expect(cell(wrapper, 2, 'finding').text()).toBe('unreviewed: Claim 3.#3, #2–#4 in 3 runs')
    expect(wrapper.findAll('tbody tr:not([data-group]) [data-column="details"]').map(part => part.text())).toEqual(['all three keep ithigh, security', 'all three keep itlow, security', 'all three keep itsecurity'])
    expect(wrapper.text()).toContain('unreviewed findings are always shown · 2 discarded hidden · run #4 of ccccccc is a full result')
    expect(wrapper.text()).toContain('Proof: none validated, no validator runs on this platform yet.')
    expect(wrapper.find('a[href="/projects/acme-payments/findings/2"]').text()).toBe('Claim 2.')
  })

  it('draws a row\'s line as a pill that wears its judgement, with the words of the map for who cannot see it', async () => {
    fake.answer(payment, { body: queue([row(1, { line: 48 }), row(2, { line: 0, judgement: { value: 'true' } }), row(3, { judgement: { value: 'not-exploitable', reason: 'mitigated' } }), row(4, { judgement: { value: 'false', reason: 'wrong-claim' } })]) })
    const { wrapper } = await page()

    const pill = cell(wrapper, 0, 'line').find('.qp-pill')
    expect(pill.find('[aria-hidden="true"]').text()).toBe('48')
    expect(pill.find('.sr-only').text()).toBe('48 in src/file-1.ts: finding #1, undecided')
    expect(cell(wrapper, 1, 'line').find('[aria-hidden="true"]').text()).toBe('#2')
    expect(worn(wrapper)).toEqual(['undecided', 'true', 'not-exploitable', 'false'])
  })

  it('says a finding\'s judgement in words under its claim once it is judged or resolved, and nothing while it waits', async () => {
    fake.answer(payment, { body: queue([
      row(1),
      row(2, { judgement: { value: 'true' } }),
      row(3, { judgement: { value: 'true' }, lifecycle: 'resolved' }),
      row(4, { judgement: { value: 'false', reason: 'wrong-claim' } }),
      row(5, { lifecycle: 'resolved' }),
      row(6, { judgement: { value: 'undecided', expired: { on: '2026-12-02T10:00:00Z' } } as Row['judgement'] }),
    ]) })
    const { wrapper } = await page()

    expect(triageCells(wrapper)).toEqual(['undecided', 'true', 'true, resolved', 'false: wrong claim', 'undecided, resolved', expect.stringMatching(/^undecided: not exploitable expired on /)])
    expect(cell(wrapper, 0, 'finding').text()).toBe('Claim 1.#1, #2–#4 in 3 runs')
    expect(cell(wrapper, 2, 'finding').text()).toBe('Claim 3.#3, #2–#4 in 3 runs, true, resolved')
  })

  it('draws the votes as marks named by their count, and says who dissents and who failed beside them', async () => {
    fake.answer(payment, { body: queue([row(1, { votes: { kept: 2, total: 3, dissent: ['defenses'], failed: [] } }), row(2, { votes: { kept: 2, total: 3, dissent: [], failed: [{ lens: 'impact', kind: 'http', status: 503 }] } })]) })
    const { wrapper } = await page()

    expect(cell(wrapper, 0, 'votes').find('[role="img"]').attributes('aria-label')).toBe('2 of 3 keep it')
    expect(cell(wrapper, 0, 'details').text()).toBe('defenses dissentshigh, security')
    expect(cell(wrapper, 1, 'details').text()).toBe('impact failed (503)high, security')
  })

  it('draws the names of the lenses in the votes\' words as the text they are', async () => {
    fake.answer(payment, { body: queue([row(1, { votes: { kept: 2, total: 3, dissent: [`de${String.fromCharCode(0x202E)}fenses`], failed: [] } })]) })
    const { wrapper } = await page()

    expect(cell(wrapper, 0, 'details').text()).toContain('de<U+202E>fenses dissents')
  })

  it('by confidence, heads no file and says each row\'s file under its claim', async () => {
    const { wrapper } = await page('/projects/acme-payments/findings?sort=level')

    expect(headings(wrapper)).toEqual([])
    expect(cell(wrapper, 0, 'finding').text()).toBe('Claim 1.src/file-1.ts#1, #2–#4 in 3 runs')
    expect(new URL(fake.made(payment).at(-1)!.url).searchParams.get('sort')).toBe('level')
  })

  it('draws the claim in the text colour, its link reaching over its row', async () => {
    const { wrapper } = await page()

    const claim = wrapper.find('a[href="/projects/acme-payments/findings/1"]')
    expect(claim.classes()).toEqual(expect.arrayContaining(['text-foreground', 'after:absolute', 'after:inset-0']))
    expect(claim.classes()).not.toContain('text-link')
  })

  it('offers to upload a result to a person who can, and to no one else', async () => {
    const { wrapper } = await page()
    expect(wrapper.find('header a').text()).toBe('Upload a result')
    expect(wrapper.find('header a').attributes('href')).toBe('/projects/acme-payments/upload')
    wrapper.unmount()

    useSession().me.value = viewer
    expect((await page()).wrapper.find('header a').exists()).toBe(false)
  })

  it('offers a project\'s exports to a person who may take them, an archived one\'s too, and across projects to nobody', async () => {
    const exports = () => mounted!.findAll('header button').filter(button => button.text() === 'Export').length
    useSession().me.value = person('triager', [...triager.permissions, 'findings.export'])
    await page()
    expect(exports()).toBe(1)

    fake.answer(projectsList, { body: [{ ...payments, archivedAt: '2026-12-08T10:00:00Z' }] })
    await useProjects().refresh()
    await flushPromises()
    expect(exports()).toBe(1)

    useSession().me.value = triager
    await flushPromises()
    expect(exports()).toBe(0)

    mounted!.unmount()
    useSession().me.value = person('triager', [...triager.permissions, 'findings.export'])
    fake.answer('GET /v1/findings', { body: queue([]) })
    await page('/findings')
    expect(exports()).toBe(0)
  })

  it('reads the project\'s queue by file, with no line the address does not hold, and in the order and filter it does hold', async () => {
    await page()
    expect(new URL(fake.made(payment)[0]!.url).search).toBe('?sort=file')
    mounted!.unmount()

    await page('/projects/acme-payments/findings?q=file%3Asrc&sort=first-seen')

    expect(new URL(fake.made(payment)[1]!.url).searchParams.get('q')).toBe('file:src')
    expect(new URL(fake.made(payment)[1]!.url).searchParams.get('sort')).toBe('first-seen')
  })

  it('reads a line of white space the server parts words with as no line, and sends one the server takes for a word', async () => {
    await page(`/projects/acme-payments/findings?q=${encodeURIComponent(String.fromCharCode(0x85, 0x20))}`)
    expect(new URL(fake.made(payment)[0]!.url).searchParams.get('q')).toBeNull()
    mounted!.unmount()

    await page(`/projects/acme-payments/findings?q=${encodeURIComponent(String.fromCharCode(0xFEFF))}`)
    expect(new URL(fake.made(payment)[1]!.url).searchParams.get('q')).toBe(String.fromCharCode(0xFEFF))
  })

  it('counts beside the chosen judgement what the list holds of it, and no count while another is read', async () => {
    fake.answer(payment, { body: queue([row(1), row(2)], { shown: 12, total: 31 }) })
    const { router } = await page()
    expect(judgementSelect().selectedOptions[0]!.textContent!.trim()).toBe('undecided, 12')

    let release!: () => void
    gate = { match: request => new URL(request.url).searchParams.get('q') !== null, open: new Promise<void>((resolve) => { release = resolve }) }
    fake.answer(payment, { body: queue([row(1)], { shown: 3, total: 31 }) })
    await router.push('/projects/acme-payments/findings?q=status%3Aopen+judgement%3Atrue')
    await flushPromises()
    expect(judgementSelect().selectedOptions[0]!.textContent!.trim()).toBe('true')

    release()
    await flushPromises()
    expect(judgementSelect().selectedOptions[0]!.textContent!.trim()).toBe('true, 3')
  })

  it('keeps the headings of the rows it shows until the rows of another order come', async () => {
    fake.answer(payment, { body: queue([row(1, { file: 'src/a.ts' }), row(2, { file: 'src/b.ts' }), row(3, { file: 'src/a.ts' })]) })
    const { wrapper, router } = await page('/projects/acme-payments/findings?sort=level')
    expect(headings(wrapper)).toEqual([])

    let release!: () => void
    gate = { match: request => new URL(request.url).searchParams.get('sort') === 'file', open: new Promise<void>((resolve) => { release = resolve }) }
    fake.answer(payment, { body: queue([row(1, { file: 'src/a.ts' }), row(3, { file: 'src/a.ts' }), row(2, { file: 'src/b.ts' })]) })
    await router.push('/projects/acme-payments/findings')
    await flushPromises()
    // The rows are still in the order of confidence: headed by file, src/a.ts would be named twice.
    expect(headings(wrapper)).toEqual([])
    expect(wrapper.findAll('[data-place]')).toHaveLength(3)

    release()
    await flushPromises()
    expect(headings(wrapper)).toEqual(['src/a.ts', 'src/b.ts'])
    expect(wrapper.find('[data-place]').exists()).toBe(false)
  })

  it('breaks a path after its slashes, in a row and in a file\'s heading, so that no name is cut in two', async () => {
    fake.answer(payment, { body: queue([row(1, { file: 'src/payments/refund.ts' })]) })
    const byLevel = await page('/projects/acme-payments/findings?sort=level')
    const place = byLevel.wrapper.get('[data-place]')
    expect(place.text()).toBe('src/payments/refund.ts')
    expect(place.findAll('wbr')).toHaveLength(2)
    byLevel.wrapper.unmount()

    const byFile = await page('/projects/acme-payments/findings')
    const heading = byFile.wrapper.get('tr[data-group] th')
    expect(heading.text()).toBe('src/payments/refund.ts')
    expect(heading.findAll('wbr')).toHaveLength(2)
  })

  it('offers the project\'s profiles to the filter, and those of the rows when the platform does not say them', async () => {
    const { wrapper } = await page()

    expect(fake.made('GET /v1/stats/open')[0]!.url).toContain('by=profile&project=acme-payments')
    expect(profileSelect(wrapper)).toEqual(['any profile', 'code-review', 'security'])
    wrapper.unmount()

    fake.answer('GET /v1/stats/open', problem(500, 'internal', 'Nothing.'))
    expect(profileSelect((await page()).wrapper)).toEqual(['any profile', 'security'])
  })

  describe('states', () => {
    it('says the queue did not load, with a Reload that reads it again', async () => {
      fake.answer(payment, problem(500, 'internal', 'The database is away.'))
      const { wrapper } = await page()

      expect(wrapper.find('[role="alert"]').text()).toContain('The queue did not load: The database is away. Reload to try again.')
      expect(grid()).toBeNull()

      fake.answer(payment, { body: queue([row(1)]) })
      await wrapper.findAll('button').find(candidate => candidate.text() === 'Reload')!.trigger('click')
      await flushPromises()

      expect(bodyRows(wrapper)).toHaveLength(1)
    })

    it('shows the title of a filter the platform refused under the line, and no rows', async () => {
      fake.answer(payment, problem(422, 'filter.unknown', 'Unknown filter colour: use status, judgement, profile, list, file, folder, level, run, new, age, identity or suppression.'))
      const { wrapper } = await page('/projects/acme-payments/findings?q=colour%3Ared')

      expect(wrapper.find('[role="alert"]').text()).toBe('Unknown filter colour: use status, judgement, profile, list, file, folder, level, run, new, age, identity or suppression.')
      expect(grid()).toBeNull()
      expect(wrapper.text()).not.toContain('did not load')
    })

    it('says how many suppressed findings are not listed, under the list, with a button that lists them', async () => {
      fake.answer(payment, { body: queue([row(1), row(2)], { hidden: { suppressed: 2 } }) })
      const { wrapper, router } = await page()

      expect(wrapper.text()).toContain('2 suppressed findings are not listed.')
      const list = button(document.body, 'List them')!
      expect(list.closest('div')!.textContent).toContain('2 suppressed findings are not listed.')
      fake.answer(payment, { body: queue([row(7)], { hidden: { suppressed: 0 } }) })

      list.click()
      await flushPromises()

      expect(router.currentRoute.value.query.q).toBe('status:open judgement:undecided suppression:suppressed')
      expect(new URL(fake.made(payment).at(-1)!.url).searchParams.get('q')).toBe('status:open judgement:undecided suppression:suppressed')
      expect(wrapper.text()).not.toContain('not listed')
      expect(button(document.body, 'List them')).toBeUndefined()
    })

    it('says it in the singular for one, and says nothing when none is hidden', async () => {
      fake.answer(payment, { body: queue([row(1)], { hidden: { suppressed: 1 } }) })
      const { wrapper } = await page()
      expect(wrapper.text()).toContain('1 suppressed finding is not listed.')
      wrapper.unmount()

      fake.answer(payment, { body: queue([row(1)]) })
      const again = await page()
      expect(again.wrapper.text()).not.toContain('suppressed')
      expect(button(document.body, 'List them')).toBeUndefined()
    })

    it('keeps the filter the person had when it lists them, and says it under a queue that lists nothing else', async () => {
      fake.answer(payment, { body: queue([], { shown: 0, total: 3, hidden: { suppressed: 3 } }) })
      const { wrapper, router } = await page('/projects/acme-payments/findings?q=status:open+judgement:true+level:high')

      expect(wrapper.text()).toContain('3 suppressed findings are not listed.')
      button(document.body, 'List them')!.click()
      await flushPromises()

      expect(router.currentRoute.value.query.q).toBe('status:open judgement:true level:high suppression:suppressed')
    })

    it('draws the empty half circle over an empty list, which only the eye reads', async () => {
      fake.answer(payment, { body: queue([], { shown: 0, total: 9 }) })
      const { wrapper } = await page('/projects/acme-payments/findings?q=status%3Aopen%20file%3Anone')

      expect(wrapper.findComponent(Empty).exists()).toBe(true)
      const figure = wrapper.get('[data-slot="empty"] figure')
      expect(figure.attributes('aria-hidden')).toBe('true')
      expect(figure.findAll('circle')).toHaveLength(11)
    })

    it('says no result was read yet, with Upload a result', async () => {
      fake.answer(payment, { body: queue([], { lastRun: undefined, readRuns: 0, total: 0, discardedHidden: 0 }) })
      const { wrapper } = await page()

      expect(wrapper.text()).toContain('No result yet. Upload one: run quorum with -f json, then drop the file on Upload.')
      expect(wrapper.findAll('a').filter(link => link.text() === 'Upload a result')).toHaveLength(2)
    })

    it('says no finding was kept, with a button that shows the discarded ones', async () => {
      fake.answer(payment, { body: queue([], { shown: 0, total: 2, discardedHidden: 2 }) })
      const { wrapper, router } = await page()

      expect(wrapper.text()).toContain('No kept finding in 4 read runs; 2 discarded.')
      await wrapper.findAll('button').find(candidate => candidate.text() === 'Show discarded findings')!.trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.query.q).toBe('status:open judgement:undecided list:all')
    })

    it('puts the focus on the grid when Show discarded findings leaves for the rows it read', async () => {
      fake.answer(payment, { body: queue([], { shown: 0, total: 2, discardedHidden: 2 }) })
      const { wrapper } = await page()
      const shownButton = button(document.body, 'Show discarded findings')!
      shownButton.focus()
      fake.answer(payment, { body: queue([row(1), row(2)]) })

      shownButton.click()
      await flushPromises()

      expect(bodyRows(wrapper)).toHaveLength(2)
      expect(grid()!.contains(document.activeElement)).toBe(true)
    })

    it('puts the focus on the filter\'s first choice when the button leaves and no row came', async () => {
      fake.answer(payment, { body: queue([], { shown: 0, total: 2, discardedHidden: 2 }) })
      await page()
      const shownButton = button(document.body, 'Show discarded findings')!
      shownButton.focus()

      shownButton.click()
      await flushPromises()

      expect(grid()).toBeNull()
      expect(document.activeElement).toBe(judgementSelect())
    })

    it('puts the focus on the grid when the empty state\'s Clear filters leaves for the rows it read', async () => {
      fake.answer(payment, { body: queue([], { shown: 0, total: 9 }) })
      const { wrapper } = await page('/projects/acme-payments/findings?q=status%3Aopen%20file%3Anone')
      const clear = button(document.body.querySelector('[data-slot="empty"]')!, 'Clear filters')!
      clear.focus()
      fake.answer(payment, { body: queue([row(1), row(2)]) })

      clear.click()
      await flushPromises()

      expect(bodyRows(wrapper)).toHaveLength(2)
      expect(grid()!.contains(document.activeElement)).toBe(true)
    })

    it('says no finding matches a filter, with Clear filters that goes back to the default', async () => {
      fake.answer(payment, { body: queue([], { shown: 0, total: 9 }) })
      const { wrapper, router } = await page('/projects/acme-payments/findings?q=status%3Aopen%20file%3Anone')

      expect(wrapper.text()).toContain('No finding matches these filters.')
      const clear = wrapper.findAll('button').filter(candidate => candidate.text() === 'Clear filters')
      expect(clear.length).toBeGreaterThan(0)
      await clear.at(-1)!.trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.query.q).toBeUndefined()
    })
  })

  describe('sort', () => {
    it('follows the address in the order choice, and no heading of the grid sorts', async () => {
      const { wrapper } = await page('/projects/acme-payments/findings?sort=last-seen')

      expect((wrapper.find('select[id$="-sort"]').element as HTMLSelectElement).value).toBe('last-seen')
      expect(wrapper.find('thead [aria-sort]').exists()).toBe(false)
      expect(wrapper.findAll('thead button:not([role="checkbox"])')).toHaveLength(0)
      expect(headings(wrapper)).toEqual([])
    })

    it('writes the order chosen into the address and reads in it', async () => {
      const { wrapper, router } = await page()

      await wrapper.find('select[id$="-sort"]').setValue('level')
      await flushPromises()

      expect(router.currentRoute.value.query.sort).toBe('level')
      expect(new URL(fake.made(payment).at(-1)!.url).searchParams.get('sort')).toBe('level')
    })
  })

  describe('a person who cannot decide', () => {
    it('sees no checkbox, no bulk bar and no row menu, and still opens each finding', async () => {
      useSession().me.value = viewer
      const { wrapper } = await page()

      expect(wrapper.findAll('table [role="checkbox"]')).toHaveLength(0)
      expect(wrapper.findAll('button[aria-label^="Triage"]')).toHaveLength(0)
      expect(bulkBar()).toBeNull()
      expect(wrapper.findAll('thead th').map(th => th.text())).toEqual(['Line', 'Finding', 'Votes', 'Details'])
      expect(wrapper.find('a[href="/projects/acme-payments/findings/1"]').exists()).toBe(true)
    })
  })

  describe('a person whose roles are on projects alone', () => {
    const reads = ['projects.read', 'runs.read', 'findings.read']
    const olga = { ...person('', []), projects: 2 }
    const held = [
      { ...payments, role: 'triager' as const, permissions: [...reads, 'runs.upload', 'decisions.write'] },
      { ...web, role: 'viewer' as const, permissions: reads },
    ]
    const across = [row(1, { project: { slug: 'acme-payments', name: 'Acme payments' } }), row(2, { project: { slug: 'acme-web', name: 'Acme web' } }), row(3, { project: { slug: 'acme-payments', name: 'Acme payments' } })]

    beforeEach(() => {
      useSession().me.value = olga
      useProjects().list.value = held
      fake.answer(projectsList, { body: held })
      fake.answer('GET /v1/findings', { body: queue(across) })
      fake.answer(queueOf('acme-web'), { body: queue([row(2)]) })
    })

    it('decides on the project where they are a triager, and reads the one where they are not', async () => {
      const { wrapper } = await page()
      expect(wrapper.find('button[aria-label="Triage #1"]').exists()).toBe(true)
      wrapper.unmount()

      const { wrapper: other } = await page('/projects/acme-web/findings')
      expect(other.find('button[aria-label^="Triage"]').exists()).toBe(false)
      expect(other.findAll('table [role="checkbox"]')).toHaveLength(0)
    })

    it('has across projects a menu on the rows they may decide alone', async () => {
      const { wrapper } = await page('/findings')

      expect(wrapper.findAll('button[aria-label^="Triage"]').map(found => found.attributes('aria-label'))).toEqual(['Triage #1', 'Triage #3'])
    })

    it('counts in the bar what they may decide of what is selected, and decides that alone', async () => {
      fake.answer(batch, { body: { batch: 'b1', recorded: 2, outcomes: [1, 3].map(n => ({ outcome: 'recorded', project: 'acme-payments', finding: n, decision: decision(`n${n}`, 'judgement', 'true') })) } })
      const { wrapper } = await page('/findings')

      await select(wrapper, 1, 2, 3)
      expect(bulkBar()!.textContent).toContain('2 of 3 selected: you cannot decide 1 of them.')
      button(bulkBar()!, 'True')!.click()
      await flushPromises()

      expect((await fake.made(batch)[0]!.json() as { items: unknown[] }).items).toEqual([{ project: 'acme-payments', finding: 1, run: 4 }, { project: 'acme-payments', finding: 3, run: 4 }])
    })

    it('offers a judgement that never expires on the project where they are an admin', async () => {
      useProjects().list.value = [{ ...held[0]!, role: 'admin' as const, permissions: [...held[0]!.permissions, 'settings.write'] }, held[1]!]
      const { wrapper } = await page('/findings')

      await openMenu(wrapper, 1)
      menuItem('Mark not exploitable…').click()
      await flushPromises()

      expect(dialog()!.textContent).toContain('Never expire')
    })
  })

  describe('a row\'s menu', () => {
    it('offers the actions of 3.6, then the finding, in a menu named for it', async () => {
      const { wrapper } = await page()

      await openMenu(wrapper, 2)
      expect(menuItem('Open finding #2').classList.contains('text-foreground')).toBe(true)

      expect([...document.body.querySelectorAll('[role="menuitem"]')].map(item => item.textContent?.trim())).toEqual(['Mark true', 'Mark false…', 'Mark not exploitable…', 'Set back to undecided', 'Resolve', 'Open finding #2'])
      expect(menuItem('Open finding #2').getAttribute('href')).toBe('/projects/acme-payments/findings/2')
    })

    it('offers Reopen for a resolved finding', async () => {
      fake.answer(payment, { body: queue([row(1, { lifecycle: 'resolved' })]) })
      const { wrapper } = await page()

      await openMenu(wrapper, 1)

      expect([...document.body.querySelectorAll('[role="menuitem"]')].map(item => item.textContent?.trim())).toContain('Reopen')
    })

    it('records Mark true with the run and the decision it follows, updates the row, says Recorded: true. with Undo, and reads the projects', async () => {
      fake.answer(payment, { body: queue([row(1, { judgement: { value: 'false', reason: 'wrong-claim' }, judgementDecision: 'j1', run: 3 }), row(2)]) })
      fake.answer(decideOf('acme-payments', 1), { status: 201, body: decision('j2', 'judgement', 'true') })
      const { wrapper } = await page()

      await openMenu(wrapper, 1)
      menuItem('Mark true').click()
      await flushPromises()

      expect(await fake.made(decideOf('acme-payments', 1))[0]!.json()).toEqual({ axis: 'judgement', value: 'true', follows: 'j1', run: 3 })
      expect(said()[0]).toBe('Recorded: true.')
      expect(said()[1]!.action!.label).toBe('Undo')
      expect(triageOf(wrapper, 0)).toBe('true')
      expect(bodyRows(wrapper)).toHaveLength(2)
      expect(fake.made(projectsList)).toHaveLength(1)
    })

    it('takes a decision back with Undo, by recording what it replaced after it, and reads the projects again', async () => {
      fake.answer(payment, { body: queue([row(1, { judgement: { value: 'false', reason: 'wrong-claim' }, judgementDecision: 'j1', run: 3 })]) })
      fake.answer(decideOf('acme-payments', 1), { status: 201, body: decision('j2', 'judgement', 'true') })
      const { wrapper } = await page()
      await openMenu(wrapper, 1)
      menuItem('Mark true').click()
      await flushPromises()

      fake.answer(decideOf('acme-payments', 1), { status: 201, body: decision('j3', 'judgement', 'false', { reason: 'wrong-claim' }) })
      await undo()

      expect(await fake.made(decideOf('acme-payments', 1))[1]!.json()).toEqual({ axis: 'judgement', value: 'false', reason: 'wrong-claim', follows: 'j2', run: 3 })
      expect(triageOf(wrapper, 0)).toBe('false: wrong claim')
      expect(said()[0]).toBe('Recorded: false: wrong claim.')
      expect(fake.made(projectsList).length).toBeGreaterThanOrEqual(2)
    })

    it('records Resolve on the lifecycle', async () => {
      fake.answer(decideOf('acme-payments', 1), { status: 201, body: decision('l1', 'lifecycle', 'resolved') })
      const { wrapper } = await page()

      await openMenu(wrapper, 1)
      menuItem('Resolve').click()
      await flushPromises()

      expect(await fake.made(decideOf('acme-payments', 1))[0]!.json()).toMatchObject({ axis: 'lifecycle', value: 'resolved' })
      expect(said()[0]).toBe('Recorded: resolved.')
      expect(triageOf(wrapper, 0)).toBe('undecided, resolved')
    })

    it('opens the dialog of Mark false…, records the reason it was given, and returns the focus to the row\'s menu button', async () => {
      fake.answer(decideOf('acme-payments', 2), { status: 201, body: decision('j2', 'judgement', 'false', { reason: 'wrong-claim' }) })
      const { wrapper } = await page()

      await openMenu(wrapper, 2)
      menuItem('Mark false…').click()
      await flushPromises()

      expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Why false?')
      expect(dialog()!.contains(document.activeElement)).toBe(true)
      await recordInDialog('Wrong claim', 'Record false')

      expect(await fake.made(decideOf('acme-payments', 2))[0]!.json()).toMatchObject({ axis: 'judgement', value: 'false', reason: 'wrong-claim', run: 4 })
      expect(said()[0]).toBe('Recorded: false: wrong claim.')
      await vi.waitFor(() => expect(dialog()).toBeNull())
      expect(document.activeElement).toBe(wrapper.find('button[aria-label="Triage #2"]').element)
    })

    it('returns the focus to the row\'s menu button when the dialog is cancelled, or closed with Escape', async () => {
      const { wrapper } = await page()
      const trigger = wrapper.find('button[aria-label="Triage #2"]').element

      await openMenu(wrapper, 2)
      menuItem('Mark false…').click()
      await flushPromises()
      expect(dialog()!.contains(document.activeElement)).toBe(true)
      button(dialog()!, 'Cancel')!.click()
      await flushPromises()
      await vi.waitFor(() => expect(dialog()).toBeNull())
      expect(document.activeElement).toBe(trigger)

      await openMenu(wrapper, 2)
      menuItem('Mark not exploitable…').click()
      await flushPromises()
      expect(dialog()!.contains(document.activeElement)).toBe(true)
      document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await flushPromises()
      await vi.waitFor(() => expect(dialog()).toBeNull())
      expect(document.activeElement).toBe(trigger)
    })

    describe('when the dialogs are not loaded yet', () => {
      // The words of a load come once it has taken 300 ms, which a test's own steps may take on a loaded machine: the time passes as a test says.
      beforeEach(() => {
        vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
      })

      const failed = new Error('Failed to fetch dynamically imported module: /assets/WhyFalseDialog.js')
      const failedWords = 'The dialog did not load: Failed to fetch dynamically imported module: /assets/WhyFalseDialog.js. Reload to try again.'
      const triggerOf = (wrapper: VueWrapper, number: number) => wrapper.find(`button[aria-label="Triage #${number}"]`).element

      // The menu has closed, and the person's focus is not where the ask began: the page puts it back.
      async function askFalse(wrapper: VueWrapper, number: number) {
        await openMenu(wrapper, number)
        menuItem('Mark false…').click()
        await flushPromises()
        ;(document.activeElement as HTMLElement | null)?.blur()
      }

      it('opens nothing and says nothing while they load fast, then opens the one asked for, with the focus in it', async () => {
        const open = holdDialogs()
        const { wrapper } = await page()

        await askFalse(wrapper, 2)

        expect(dialog()).toBeNull()
        expect(toast).not.toHaveBeenCalled()

        open()
        await flushPromises()

        expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Why false?')
        expect(dialog()!.contains(document.activeElement)).toBe(true)
        expect(toast).not.toHaveBeenCalled()
      })

      it('says it is loading the dialog once the load has taken 300 ms, and takes the words away when the dialog opens', async () => {
        const open = holdDialogs()
        const { wrapper } = await page()

        await askFalse(wrapper, 2)
        await vi.advanceTimersByTimeAsync(299)
        expect(toast).not.toHaveBeenCalled()
        await vi.advanceTimersByTimeAsync(1)

        expect(said()[0]).toBe('Loading the dialog…')
        expect(mark()).toBe('partly')
        expect(dialog()).toBeNull()

        const words = vi.mocked(toast).mock.results[0]!.value
        open()
        await vi.advanceTimersByTimeAsync(0)
        await flushPromises()

        expect(toast.dismiss).toHaveBeenCalledWith(words)
        expect(dialog()).not.toBeNull()
        expect(toast).toHaveBeenCalledOnce()
      })

      it('says the dialog did not load, opens nothing, and puts the focus back on the row\'s menu button', async () => {
        dialogLoad.failure = failed
        const open = holdDialogs()
        const { wrapper } = await page()

        await askFalse(wrapper, 2)
        expect(document.activeElement).toBe(document.body)
        open()
        await flushPromises()

        expect(said()[0]).toBe(failedWords)
        expect(mark()).toBe('failed')
        expect(said()[1]!.action!.label).toBe('Reload')
        expect(dialog()).toBeNull()
        expect(document.activeElement).toBe(triggerOf(wrapper, 2))
        expect(fake.made(decideOf('acme-payments', 2))).toHaveLength(0)
      })

      it('loads them again when Reload is pressed, and opens the dialog that was asked for', async () => {
        dialogLoad.failure = failed
        const { wrapper } = await page()
        await askFalse(wrapper, 2)
        await flushPromises()
        expect(dialog()).toBeNull()

        dialogLoad.failure = undefined
        await undo()
        await flushPromises()

        expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Why false?')
        expect(dialog()!.contains(document.activeElement)).toBe(true)
        button(dialog()!, 'Cancel')!.click()
        await flushPromises()
        await vi.waitFor(() => expect(dialog()).toBeNull())
        expect(document.activeElement).toBe(triggerOf(wrapper, 2))
      })

      it('says it again when Reload fails again, and loads them on the next ask when that one does not', async () => {
        dialogLoad.failure = failed
        const { wrapper } = await page()
        await askFalse(wrapper, 2)
        await flushPromises()

        await undo()
        await flushPromises()

        expect(vi.mocked(toast).mock.calls.map(call => call[0])).toEqual([failedWords, failedWords])
        expect(document.activeElement).toBe(triggerOf(wrapper, 2))

        dialogLoad.failure = undefined
        await askFalse(wrapper, 1)
        await flushPromises()

        expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Why false?')
      })

      it('draws the failure\'s message inert, since the browser wrote it', async () => {
        dialogLoad.failure = new Error(`Failed to fetch${String.fromCharCode(0x202E)} /assets/WhyFalseDialog.js`)
        const { wrapper } = await page()

        await askFalse(wrapper, 2)
        await flushPromises()

        expect(said()[0]).toBe('The dialog did not load: Failed to fetch<U+202E> /assets/WhyFalseDialog.js. Reload to try again.')
      })

      it('leaves the focus where the person has put it when the failure comes late', async () => {
        dialogLoad.failure = failed
        const open = holdDialogs()
        const { wrapper } = await page()
        await askFalse(wrapper, 2)
        const elsewhere = triggerOf(wrapper, 1) as HTMLElement
        elsewhere.focus()

        open()
        await flushPromises()

        expect(said()[0]).toBe(failedWords)
        expect(document.activeElement).toBe(elsewhere)
      })

      it('says nothing, and opens nothing, when the person has left the queue while the dialogs loaded', async () => {
        dialogLoad.failure = failed
        const open = holdDialogs()
        const { wrapper } = await page()
        await askFalse(wrapper, 2)

        mounted!.unmount()
        mounted = undefined
        open()
        await flushPromises()

        expect(toast).not.toHaveBeenCalled()
        expect(dialog()).toBeNull()
      })

      it('loads the dialogs once for two asks made while they load, and opens only the later one', async () => {
        const open = holdDialogs()
        const { wrapper } = await page()
        await askFalse(wrapper, 1)
        await openMenu(wrapper, 2)
        menuItem('Mark not exploitable…').click()
        await flushPromises()

        open()
        await flushPromises()

        expect(dialogLoad.calls).toBe(1)
        expect(document.body.querySelectorAll('[role="dialog"]')).toHaveLength(1)
        expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Why not exploitable?')
        expect(toast).not.toHaveBeenCalled()
      })

      it('says the failure once for two asks made while the dialogs load', async () => {
        dialogLoad.failure = failed
        const open = holdDialogs()
        const { wrapper } = await page()
        await askFalse(wrapper, 1)
        await openMenu(wrapper, 2)
        menuItem('Mark not exploitable…').click()
        await flushPromises()

        open()
        await flushPromises()

        expect(dialogLoad.calls).toBe(1)
        expect(vi.mocked(toast).mock.calls.map(call => call[0])).toEqual([failedWords])
        expect(dialog()).toBeNull()
      })

      it('opens nothing for an ask that the queue has changed under while the dialogs loaded', async () => {
        const open = holdDialogs()
        const { wrapper, router } = await page()
        await askFalse(wrapper, 2)

        await router.push('/projects/acme-payments/findings?sort=level')
        await flushPromises()
        open()
        await flushPromises()

        expect(dialog()).toBeNull()
        expect(toast).not.toHaveBeenCalled()
      })
    })

    it('opens the dialog of Mark not exploitable…', async () => {
      const { wrapper } = await page()

      await openMenu(wrapper, 1)
      menuItem('Mark not exploitable…').click()
      await flushPromises()

      expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Why not exploitable?')
      expect(dialog()!.textContent).toContain('It expires after 180 days, then reads undecided again.')
    })

    it('reads the days a not exploitable judgement holds only when its dialog is opened, and says them', async () => {
      fake.answer('GET /v1/settings/triage', { body: { notExploitableDays: 90, suppressionDays: 180 } })
      const { wrapper } = await page()
      expect(fake.made('GET /v1/settings/triage')).toHaveLength(0)

      await openMenu(wrapper, 1)
      menuItem('Mark not exploitable…').click()
      await flushPromises()

      expect(fake.made('GET /v1/settings/triage')).toHaveLength(1)
      expect(dialog()!.textContent).toContain('It expires after 90 days, then reads undecided again.')
    })

    it('shows a refusal of the dialog\'s decision in the dialog, which stays open', async () => {
      fake.answer(decideOf('acme-payments', 1), problem(422, 'decision.invalid', 'reason: false needs wrong-claim or checked-elsewhere'))
      const { wrapper } = await page()
      await openMenu(wrapper, 1)
      menuItem('Mark false…').click()
      await flushPromises()

      await recordInDialog('Wrong claim', 'Record false')

      expect(dialog()!.querySelector('[role="alert"]')!.textContent).toContain('reason: false needs wrong-claim or checked-elsewhere')
      expect(toast).not.toHaveBeenCalled()
    })

    it('says the finding was decided by someone else, and shows what holds now', async () => {
      fake.answer(decideOf('acme-payments', 1), problem(409, 'decision.conflict', 'Someone else decided.'))
      fake.answer('GET /v1/projects/acme-payments/findings/1', { body: { judgement: { value: 'false', reason: 'wrong-claim' }, lifecycle: 'open', decisions: [decision('w1', 'judgement', 'false', { reason: 'wrong-claim' })], occurrence: { run: { number: 5 } } } })
      const { wrapper } = await page()

      await openMenu(wrapper, 1)
      menuItem('Mark true').click()
      await flushPromises()

      expect(said()[0]).toBe('Someone else decided this finding since you opened it: the page now shows their decision.')
      expect(mark()).toBe('failed')
      expect(triageOf(wrapper, 0)).toBe('false: wrong claim')
      // Every read of a finding says its order, as the list does: the platform's own default is another.
      expect(new URL(fake.made('GET /v1/projects/acme-payments/findings/1')[0]!.url).searchParams.get('sort')).toBe('file')
    })

    describe('a finding someone else decided first, while its dialog was open', () => {
      const theirs = (id: string, value = 'true', by = 'Ada', extra: object = {}) => ({ ...decision(id, 'judgement', value, extra), decider: { name: by }, deciderType: 'person' })
      const conflict = (current?: object) => ({ status: 409, body: { ...(problem(409, 'decision.conflict', 'Someone decided this finding.').body as object), current } })
      const one = decideOf('acme-payments', 1)
      const notice = () => [...document.body.querySelectorAll('[role="dialog"] [data-slot="decided-first"] p')].map(line => line.textContent!.trim())
      const note = () => dialog()!.querySelector('textarea')!
      const chosen = () => [...dialog()!.querySelectorAll('[role="radio"]')].map(radio => radio.getAttribute('aria-checked'))
      const bodies = () => Promise.all(fake.made(one).map(request => request.json()))

      async function ask(wrapper: VueWrapper) {
        await openMenu(wrapper, 1)
        menuItem('Mark false…').click()
        await flushPromises()
      }

      async function write(text: string) {
        note().value = text
        note().dispatchEvent(new Event('input', { bubbles: true }))
        await flushPromises()
      }

      async function click(name: string) {
        button(dialog()!, name)!.click()
        await flushPromises()
      }

      // The dialog of the first row's `False`, filled and pressed.
      async function lose(wrapper: VueWrapper) {
        await ask(wrapper)
        await write('The route is private.')
        await recordInDialog('Wrong claim', 'Record false')
      }

      it('keeps the dialog as typed, says theirs above its button, shows theirs in the row, and records over theirs at the next press', async () => {
        fake.answer(one, conflict(theirs('w1')))
        const { wrapper } = await page()

        await ask(wrapper)
        await write('The route is private.')
        dialog()!.querySelector<HTMLElement>('[role="radio"]')!.click()
        await flushPromises()
        // Safari gives a clicked button no focus: the dialog's box takes it.
        dialog()!.focus()
        await click('Record false')

        expect(notice()).toEqual(['Decided meanwhile: true, by Ada.', 'What you wrote is kept. Record it over that decision, or cancel.'])
        expect(note().value).toBe('The route is private.')
        expect(chosen()).toEqual(['true', 'false'])
        expect(dialog()!.querySelectorAll('[role="alert"]')).toHaveLength(1)
        expect(toast).not.toHaveBeenCalled()
        expect(triageOf(wrapper, 0)).toBe('true')
        expect(document.activeElement).toBe(button(dialog()!, 'Record it over that decision'))

        fake.answer(one, { status: 201, body: decision('j3', 'judgement', 'false', { reason: 'wrong-claim' }) })
        await click('Record it over that decision')

        const [first, second] = await bodies()
        expect(first).not.toHaveProperty('follows')
        expect(second).toMatchObject({ value: 'false', reason: 'wrong-claim', note: 'The route is private.', follows: 'w1', run: 4 })
        await vi.waitFor(() => expect(dialog()).toBeNull())
        expect(said()[0]).toBe('Recorded: false: wrong claim.')
        expect(triageOf(wrapper, 0)).toBe('false: wrong claim')
      })

      it('shows the newer decision at a second conflict, and follows that one', async () => {
        fake.answer(one, conflict(theirs('w1')))
        const { wrapper } = await page()
        await lose(wrapper)

        fake.answer(one, conflict(theirs('w2', 'not-exploitable', 'Bea', { reason: 'mitigated' })))
        await click('Record it over that decision')
        expect(notice()[0]).toBe('Decided meanwhile: not exploitable: mitigated, by Bea.')
        expect(triageOf(wrapper, 0)).toBe('not exploitable: mitigated')
        await click('Record it over that decision')

        expect((await bodies()).map(body => body.follows)).toEqual([undefined, 'w1', 'w2'])
        expect(note().value).toBe('The route is private.')
      })

      it('records nothing at Cancel, leaves theirs in the row with the focus on its menu, and is clean when asked again', async () => {
        fake.answer(one, conflict(theirs('w1')))
        const { wrapper } = await page()
        await lose(wrapper)

        await click('Cancel')

        await vi.waitFor(() => expect(dialog()).toBeNull())
        expect(fake.made(one)).toHaveLength(1)
        expect(triageOf(wrapper, 0)).toBe('true')
        expect(document.activeElement).toBe(wrapper.find('button[aria-label="Triage #1"]').element)

        await ask(wrapper)
        expect(notice()).toEqual([])
        expect(note().value).toBe('')
        expect(button(dialog()!, 'Record false')).toBeDefined()
      })

      it('reads the finding again when the conflict names no decision, says so, and names theirs once it was read', async () => {
        let release!: () => void
        const held = new Promise<void>((resolve) => {
          release = resolve
        })
        gate = { match: request => request.method === 'GET' && new URL(request.url).pathname.endsWith('/findings/1'), open: held }
        fake.answer(one, conflict())
        fake.answer('GET /v1/projects/acme-payments/findings/1', { body: { judgement: { value: 'true' }, lifecycle: 'open', decisions: [theirs('w1')], occurrence: { run: { number: 5 } } } })
        const { wrapper } = await page()

        await lose(wrapper)

        expect(notice()).toEqual(['This finding was decided meanwhile.'])
        expect(button(dialog()!, 'Record false')).toBeDefined()
        release()
        await flushPromises()

        expect(notice()[0]).toBe('Decided meanwhile: true, by Ada.')
        expect(triageOf(wrapper, 0)).toBe('true')
        expect(note().value).toBe('The route is private.')
        await click('Record it over that decision')
        // The run stays the one the dialog was opened on, whose occurrence the person was shown.
        expect((await bodies())[1]).toMatchObject({ follows: 'w1', run: 4 })
      })

      it('says it in a toast, as before, when the dialog was closed before the answer came', async () => {
        let release!: () => void
        gate = { match: request => request.method === 'POST', open: new Promise<void>((resolve) => { release = resolve }) }
        fake.answer(one, conflict(theirs('w1')))
        fake.answer('GET /v1/projects/acme-payments/findings/1', { body: { judgement: { value: 'true' }, lifecycle: 'open', decisions: [theirs('w1')], occurrence: { run: { number: 5 } } } })
        const { wrapper } = await page()
        await lose(wrapper)
        await click('Cancel')

        release()
        await flushPromises()

        expect(said()[0]).toBe('Someone else decided this finding since you opened it: the page now shows their decision.')
        expect(triageOf(wrapper, 0)).toBe('true')
      })

      it('shows none of it in another project', async () => {
        fake.answer(one, conflict(theirs('w1')))
        fake.answer(queueOf('acme-web'), { body: queue([row(1)]) })
        const { wrapper, router } = await page()
        await lose(wrapper)

        await router.push('/projects/acme-web/findings')
        await flushPromises()
        await vi.waitFor(() => expect(dialog()).toBeNull())
        await ask(wrapper)

        expect(notice()).toEqual([])
        expect(note().value).toBe('')
      })

      it('keeps the not exploitable dialog as typed too, and records over theirs', async () => {
        fake.answer(one, conflict(theirs('w1')))
        const { wrapper } = await page()
        await openMenu(wrapper, 1)
        menuItem('Mark not exploitable…').click()
        await flushPromises()
        await write('A proxy strips it.')

        await recordInDialog('Mitigated', 'Record not exploitable')

        expect(notice()[0]).toBe('Decided meanwhile: true, by Ada.')
        expect(note().value).toBe('A proxy strips it.')
        fake.answer(one, { status: 201, body: decision('j3', 'judgement', 'not-exploitable', { reason: 'mitigated' }) })
        await click('Record it over that decision')
        expect((await bodies())[1]).toMatchObject({ value: 'not-exploitable', reason: 'mitigated', note: 'A proxy strips it.', follows: 'w1' })
      })

      it.each([
        ['authz.denied', 403],
        ['project.archived', 409],
        ['finding.merged', 409],
      ])('offers to record over theirs no more after %s, which no press gets past, and keeps what was typed', async (code, status) => {
        fake.answer(one, conflict(theirs('w1')))
        const { wrapper } = await page()
        await lose(wrapper)

        fake.answer(one, problem(status, code, 'It cannot be recorded.'))
        await click('Record it over that decision')

        expect(notice()).toEqual(['Decided meanwhile: true, by Ada.'])
        expect(button(dialog()!, 'Record false')).toBeDefined()
        expect(note().value).toBe('The route is private.')
      })

      it('takes the notice away when the person may no longer decide, and keeps what was typed', async () => {
        fake.answer(one, conflict(theirs('w1')))
        const { wrapper } = await page()
        await lose(wrapper)

        useSession().me.value = viewer
        await flushPromises()

        expect(notice()).toEqual([])
        expect(button(dialog()!, 'Record false')).toBeDefined()
        expect(note().value).toBe('The route is private.')
      })

      it('says a batch of the same dialog in a toast, as before', async () => {
        fake.answer(batch, { body: { batch: 'b1', recorded: 0, outcomes: [1, 2].map(n => ({ outcome: 'conflict', project: 'acme-payments', finding: n, current: theirs(`w${n}`) })) } })
        const { wrapper } = await page()
        await select(wrapper, 1, 2)
        button(bulkBar()!, 'False')!.click()
        await flushPromises()

        await recordInDialog('Wrong claim', 'Record false')

        await vi.waitFor(() => expect(dialog()).toBeNull())
        expect(said()[0]).toBe('Recorded on 0 of 2: 2 findings were decided by someone else since you loaded them. The queue now shows their decisions.')
        expect(triageCells(wrapper)).toEqual(['true', 'true', 'undecided'])
      })
    })

    it('says what a role that cannot decide is told, when the platform refuses', async () => {
      fake.answer(decideOf('acme-payments', 1), problem(403, 'authz.denied', 'Nope.'))
      const { wrapper } = await page()

      await openMenu(wrapper, 1)
      menuItem('Mark true').click()
      await flushPromises()

      expect(said()[0]).toBe('Your role, triager, cannot decide: a triager or an admin can.')
      expect(mark()).toBe('failed')
    })
  })

  describe('bulk triage', () => {
    const three = () => queue([row(1, { judgementDecision: 'j1', run: 6 }), row(2), row(3)])
    const recordedAll = (value: string, extra: object = {}) => ({ batch: 'b1', recorded: 3, outcomes: [1, 2, 3].map(n => ({ outcome: 'recorded', project: 'acme-payments', finding: n, decision: decision(`n${n}`, 'judgement', value, extra) })) })

    it('shows the bar with the selected rows counted, and takes it away with the last one', async () => {
      const { wrapper } = await page()
      expect(bulkBar()).toBeNull()

      await select(wrapper, 1, 2)
      expect(bulkBar()!.textContent).toContain('2 selected')
      expect(bodyRows(wrapper).map(tr => tr.attributes('aria-selected'))).toEqual(['true', 'true', 'false'])
      expect(document.documentElement.classList.contains('has-bulk')).toBe(true)

      await select(wrapper, 1, 2)
      expect(bulkBar()).toBeNull()
      expect(document.documentElement.classList.contains('has-bulk')).toBe(false)
    })

    it('records Mark true on the selected rows as one batch, with each one\'s run and decision, and says what it recorded, with Undo', async () => {
      fake.answer(payment, { body: three() })
      fake.answer(batch, { body: recordedAll('true') })
      const { wrapper } = await page()
      await select(wrapper, 1, 2, 3)

      button(bulkBar()!, 'True')!.click()
      await flushPromises()

      expect(await fake.made(batch)[0]!.json()).toEqual({
        axis: 'judgement',
        value: 'true',
        items: [{ project: 'acme-payments', finding: 1, follows: 'j1', run: 6 }, { project: 'acme-payments', finding: 2, run: 4 }, { project: 'acme-payments', finding: 3, run: 4 }],
      })
      expect(said()[0]).toBe('Recorded true on 3 findings.')
      expect(mark()).toBe('done')
      expect(said()[1]!.action!.label).toBe('Undo')
      expect(triageCells(wrapper)).toEqual(['true', 'true', 'true'])
      expect(bulkBar()).toBeNull()
      expect(fake.made(projectsList)).toHaveLength(1)
    })

    it('puts the focus on the grid once the bar that held it has gone', async () => {
      fake.answer(batch, { body: { batch: 'b1', recorded: 1, outcomes: [{ outcome: 'recorded', project: 'acme-payments', finding: 1, decision: decision('n1', 'judgement', 'true') }] } })
      const { wrapper } = await page()
      await select(wrapper, 1)
      button(bulkBar()!, 'True')!.focus()

      button(bulkBar()!, 'True')!.click()
      await flushPromises()

      expect(grid()!.contains(document.activeElement)).toBe(true)
    })

    it('clears the selection with its button, and puts the focus on the grid', async () => {
      const { wrapper } = await page()
      await select(wrapper, 1, 2)
      button(bulkBar()!, 'Clear')!.focus()

      button(bulkBar()!, 'Clear')!.click()
      await flushPromises()

      expect(bulkBar()).toBeNull()
      expect(grid()!.contains(document.activeElement)).toBe(true)
      expect(wrapper.findAll('[aria-selected="true"]')).toHaveLength(0)
    })

    it('takes a batch back with Undo: one batch of what each finding held, following the new decisions, and reads the projects again', async () => {
      fake.answer(payment, { body: queue([row(1, { judgement: { value: 'false', reason: 'wrong-claim' }, judgementDecision: 'j1' }), row(2), row(3)]) })
      fake.answer(batch, { body: recordedAll('true') })
      const { wrapper } = await page()
      await select(wrapper, 1, 2, 3)
      button(bulkBar()!, 'True')!.click()
      await flushPromises()

      fake.answer(batch, { body: { batch: 'b2', recorded: 3, outcomes: [
        { outcome: 'recorded', project: 'acme-payments', finding: 1, decision: decision('u1', 'judgement', 'false', { reason: 'wrong-claim' }) },
        { outcome: 'recorded', project: 'acme-payments', finding: 2, decision: decision('u2', 'judgement', 'undecided') },
        { outcome: 'recorded', project: 'acme-payments', finding: 3, decision: decision('u3', 'judgement', 'undecided') },
      ] } })
      await undo()

      const bodies = await Promise.all(fake.made(batch).slice(1).map(request => request.json()))
      expect(bodies).toEqual([
        { axis: 'judgement', value: 'false', reason: 'wrong-claim', items: [{ project: 'acme-payments', finding: 1, follows: 'n1' }] },
        { axis: 'judgement', value: 'undecided', items: [{ project: 'acme-payments', finding: 2, follows: 'n2' }, { project: 'acme-payments', finding: 3, follows: 'n3' }] },
      ])
      expect(fake.made(projectsList).length).toBeGreaterThanOrEqual(2)
    })

    it('says how many were decided by someone else and shows their decisions in those rows', async () => {
      fake.answer(payment, { body: three() })
      fake.answer(batch, { body: { batch: 'b1', recorded: 2, outcomes: [
        { outcome: 'recorded', project: 'acme-payments', finding: 1, decision: decision('n1', 'judgement', 'true') },
        { outcome: 'conflict', project: 'acme-payments', finding: 2, current: decision('w2', 'judgement', 'false', { reason: 'wrong-claim' }) },
        { outcome: 'recorded', project: 'acme-payments', finding: 3, decision: decision('n3', 'judgement', 'true') },
      ] } })
      const { wrapper } = await page()
      await select(wrapper, 1, 2, 3)

      button(bulkBar()!, 'True')!.click()
      await flushPromises()

      expect(said()[0]).toBe('Recorded on 2 of 3: 1 finding was decided by someone else since you loaded them. The queue now shows their decisions.')
      expect(mark()).toBe('partly')
      expect(triageCells(wrapper)).toEqual(['true', 'false: wrong claim', 'true'])
    })

    it('draws a batch that recorded none of its findings as a failure: no check, in the failure\'s colour', async () => {
      fake.answer(payment, { body: three() })
      fake.answer(batch, { body: { batch: 'b1', recorded: 0, outcomes: [
        { outcome: 'conflict', project: 'acme-payments', finding: 1, current: decision('w1', 'judgement', 'false', { reason: 'wrong-claim' }) },
        { outcome: 'conflict', project: 'acme-payments', finding: 2, current: decision('w2', 'judgement', 'false', { reason: 'wrong-claim' }) },
      ] } })
      const { wrapper } = await page()
      await select(wrapper, 1, 2)

      button(bulkBar()!, 'True')!.click()
      await flushPromises()

      expect(said()[0]).toBe('Recorded on 0 of 2: 2 findings were decided by someone else since you loaded them. The queue now shows their decisions.')
      expect(mark()).toBe('failed')
      expect(said()[1]?.action).toBeUndefined()
    })

    it('says how many could not be decided at all, which stay as they are', async () => {
      fake.answer(payment, { body: three() })
      fake.answer(batch, { body: { batch: 'b1', recorded: 1, outcomes: [
        { outcome: 'recorded', project: 'acme-payments', finding: 1, decision: decision('n1', 'judgement', 'true') },
        { outcome: 'not-found', project: 'acme-payments', finding: 2 },
        { outcome: 'archived', project: 'acme-payments', finding: 3 },
      ] } })
      const { wrapper } = await page()
      await select(wrapper, 1, 2, 3)

      button(bulkBar()!, 'True')!.click()
      await flushPromises()

      expect(said()[0]).toBe('Recorded on 1 of 3: 2 findings could not be decided; the queue now shows them as they are.')
      expect(mark()).toBe('partly')
      expect(triageCells(wrapper)).toEqual(['true', 'undecided', 'undecided'])
    })

    it('opens the dialog titled with the number of findings, records the reason on all of them, and puts the focus on the grid', async () => {
      fake.answer(batch, { body: { batch: 'b1', recorded: 2, outcomes: [1, 2].map(n => ({ outcome: 'recorded', project: 'acme-payments', finding: n, decision: decision(`n${n}`, 'judgement', 'false', { reason: 'wrong-claim' }) })) } })
      const { wrapper } = await page()
      await select(wrapper, 1, 2)

      button(bulkBar()!, 'False')!.focus()
      button(bulkBar()!, 'False')!.click()
      await flushPromises()
      expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Why false? (2 findings)')
      await recordInDialog('Wrong claim', 'Record false')

      expect(await fake.made(batch)[0]!.json()).toMatchObject({ axis: 'judgement', value: 'false', reason: 'wrong-claim' })
      expect(said()[0]).toBe('Recorded false: wrong claim on 2 findings.')
      await vi.waitFor(() => expect(dialog()).toBeNull())
      expect(grid()!.contains(document.activeElement)).toBe(true)
    })

    it('returns the focus to the bar\'s button when the dialog is cancelled', async () => {
      const { wrapper } = await page()
      await select(wrapper, 1)
      const opener = button(bulkBar()!, 'Not exploitable')!
      opener.focus()
      opener.click()
      await flushPromises()

      button(dialog()!, 'Cancel')!.click()
      await flushPromises()

      await vi.waitFor(() => expect(dialog()).toBeNull())
      expect(document.activeElement).toBe(opener)
      expect(fake.made(batch)).toHaveLength(0)
    })

    it('puts the focus back on the bar\'s button when the dialog did not load, and opens it when Reload loads it', async () => {
      dialogLoad.failure = new Error('Failed to fetch dynamically imported module: /assets/WhyFalseDialog.js')
      const open = holdDialogs()
      const { wrapper } = await page()
      await select(wrapper, 1, 2)
      const opener = button(bulkBar()!, 'False')!
      opener.focus()
      opener.click()
      await flushPromises()
      opener.blur()

      open()
      await flushPromises()

      expect(said()[0]).toBe('The dialog did not load: Failed to fetch dynamically imported module: /assets/WhyFalseDialog.js. Reload to try again.')
      expect(dialog()).toBeNull()
      expect(document.activeElement).toBe(opener)

      dialogLoad.failure = undefined
      await undo()
      await flushPromises()

      expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Why false? (2 findings)')
      button(dialog()!, 'Cancel')!.click()
      await flushPromises()
      await vi.waitFor(() => expect(dialog()).toBeNull())
      expect(document.activeElement).toBe(opener)
    })

    it('says a batch is past the platform\'s cap before asking it', async () => {
      fake.answer(payment, { body: queue(Array.from({ length: 101 }, (_, index) => row(index + 1))) })
      const { wrapper } = await page()
      await wrapper.find('thead [role="checkbox"]').trigger('click')
      await flushPromises()

      button(bulkBar()!, 'True')!.click()
      await flushPromises()

      expect(said()[0]).toBe('At most 100 findings at once: narrow the filter.')
      expect(mark()).toBe('failed')
      expect(fake.made(batch)).toHaveLength(0)
    })

    it('reads the rest in one request when 100 or fewer match, and selects them all', async () => {
      fake.answer(payment, { body: queue([row(1), row(2)], { shown: 4, total: 4, next: 'c1' }) })
      const { wrapper } = await page()
      await wrapper.find('thead [role="checkbox"]').trigger('click')
      await flushPromises()
      expect(bulkBar()!.textContent).toContain('2 selected')

      fake.answer(payment, { body: queue([row(3), row(4)], { shown: 4, total: 4 }) })
      button(bulkBar()!, 'Select all 4 matching this filter')!.click()
      await flushPromises()

      const url = new URL(fake.made(payment).at(-1)!.url)
      expect(url.searchParams.get('cursor')).toBe('c1')
      expect(url.searchParams.get('limit')).toBe('100')
      expect(bodyRows(wrapper)).toHaveLength(4)
      expect(bulkBar()!.textContent).toContain('4 selected')
    })

    it('puts the focus on the bar\'s first action when Select all leaves under it', async () => {
      fake.answer(payment, { body: queue([row(1), row(2)], { shown: 4, total: 4, next: 'c1' }) })
      await page()
      document.body.querySelector<HTMLElement>('thead [role="checkbox"]')!.click()
      await flushPromises()
      fake.answer(payment, { body: queue([row(3), row(4)], { shown: 4, total: 4 }) })
      const all = button(bulkBar()!, 'Select all 4 matching this filter')!
      all.focus()

      all.click()
      await flushPromises()

      expect(button(bulkBar()!, 'Select all 4 matching this filter')).toBeUndefined()
      expect(document.activeElement).toBe(button(bulkBar()!, 'True'))
    })

    describe('with the filter or the order changing', () => {
      const all = () => button(bulkBar()!, 'Select all 4 matching this filter')!
      const nextPages = () => fake.made(payment).filter(request => new URL(request.url).searchParams.has('cursor'))
      const selectShown = async () => {
        document.body.querySelector<HTMLElement>('thead [role="checkbox"]')!.click()
        await flushPromises()
      }

      // Holds the requests `match` keeps back until the spec lets them through.
      function hold(match: (search: URLSearchParams) => boolean) {
        let release!: () => void
        gate = { match: request => match(new URL(request.url).searchParams), open: new Promise<void>((resolve) => { release = resolve }) }
        return async () => {
          release()
          await flushPromises()
        }
      }

      it.each([
        ['another filter', '/projects/acme-payments/findings?q=judgement:all', (search: URLSearchParams) => search.get('q') === 'judgement:all'],
        ['another order', '/projects/acme-payments/findings?sort=level', (search: URLSearchParams) => search.get('sort') === 'level'],
      ])('cannot select all matching until the list of %s is read, and selects nothing', async (_, address, match) => {
        fake.answer(payment, { body: queue([row(1), row(2)], { shown: 4, total: 4, next: 'c1' }) })
        const { router } = await page()
        const release = hold(match)
        fake.answer(payment, { body: queue([row(5), row(6)], { shown: 4, total: 4, next: 'd1' }) })
        await router.push(address)
        await flushPromises()
        // The rows drawn are still the ones before, and selecting them brings the bar with the count they were read with.
        await selectShown()
        const disabled = all().getAttribute('aria-disabled')

        all().click()
        await flushPromises()
        await release()

        expect({ disabled, nextPages: nextPages().length, bar: bulkBar()?.textContent }).toEqual({ disabled: 'true', nextPages: 0, bar: undefined })

        await selectShown()
        expect(all().getAttribute('aria-disabled')).toBeNull()
      })

      it('selects nothing by the late answer of a Select all pressed before the change', async () => {
        fake.answer(payment, { body: queue([row(1), row(2)], { shown: 4, total: 4, next: 'c1' }) })
        const { wrapper, router } = await page()
        await selectShown()
        const release = hold(search => search.has('cursor'))
        all().click()
        await flushPromises()

        // The list of the new filter holds the rows that were selected; the held page is then answered as the old list's next one.
        fake.answer(payment, { body: queue([row(1), row(2)], { shown: 2, total: 2 }) })
        await router.push('/projects/acme-payments/findings?q=judgement:all')
        await flushPromises()
        fake.answer(payment, { body: queue([row(3), row(4)], { shown: 4, total: 4 }) })
        await release()

        expect(nextPages()).toHaveLength(1)
        expect(bodyRows(wrapper)).toHaveLength(2)
        expect(bulkBar()).toBeNull()
      })
    })

    it('does not offer to select what more than 100 findings match', async () => {
      fake.answer(payment, { body: queue([row(1), row(2)], { shown: 150, total: 150, next: 'c1' }) })
      const { wrapper } = await page()

      await wrapper.find('thead [role="checkbox"]').trigger('click')
      await flushPromises()

      expect(bulkBar()!.textContent).not.toContain('matching this filter')
    })

    it('selects a range of rows with Shift and a click', async () => {
      fake.answer(payment, { body: queue([row(1), row(2), row(3), row(4)]) })
      const { wrapper } = await page()

      await checkbox(wrapper, 1).trigger('click')
      await checkbox(wrapper, 3).trigger('click', { shiftKey: true })
      await flushPromises()

      expect(bulkBar()!.textContent).toContain('3 selected')
    })
  })

  it('appends the next page on Show more findings, and keeps what was selected', async () => {
    fake.answer(payment, { body: queue([row(1), row(2)], { shown: 4, total: 4, next: 'c1' }) })
    const { wrapper } = await page()
    await select(wrapper, 1)
    fake.answer(payment, { body: queue([row(3), row(4)], { shown: 4, total: 4 }) })

    await wrapper.findAll('button').find(candidate => candidate.text() === 'Show more findings')!.trigger('click')
    await flushPromises()

    expect(bodyRows(wrapper)).toHaveLength(4)
    expect(new URL(fake.made(payment).at(-1)!.url).searchParams.get('cursor')).toBe('c1')
    expect(wrapper.findAll('button').some(candidate => candidate.text() === 'Show more findings')).toBe(false)
    expect(bulkBar()!.textContent).toContain('1 selected')
    // The head, four files' names and four findings.
    expect(grid()!.getAttribute('aria-rowcount')).toBe('9')
  })

  it('puts the focus on the first row Show more findings added, when its button leaves with the last page', async () => {
    fake.answer(payment, { body: queue([row(1), row(2)], { shown: 4, total: 4, next: 'c1' }) })
    const { wrapper } = await page()
    const more = button(document.body, 'Show more findings')!
    more.focus()
    fake.answer(payment, { body: queue([row(3), row(4)], { shown: 4, total: 4 }) })

    more.click()
    await flushPromises()

    expect(bodyRows(wrapper)).toHaveLength(4)
    expect(button(document.body, 'Show more findings')).toBeUndefined()
    expect(bodyRows(wrapper)[2]!.element.contains(document.activeElement)).toBe(true)
  })

  it('leaves the focus on Show more findings while there is another page', async () => {
    fake.answer(payment, { body: queue([row(1), row(2)], { shown: 6, total: 6, next: 'c1' }) })
    await page()
    const more = button(document.body, 'Show more findings')!
    more.focus()
    fake.answer(payment, { body: queue([row(3), row(4)], { shown: 6, total: 6, next: 'c2' }) })

    more.click()
    await flushPromises()

    expect(document.activeElement).toBe(button(document.body, 'Show more findings'))
  })

  describe('a next page asked for while the list is read again', () => {
    const showMore = () => button(document.body, 'Show more findings')
    const claims = (wrapper: VueWrapper) => bodyRows(wrapper).map(tr => tr.find('a').text())
    // The requests for a next page, which alone name a cursor.
    const nextPages = (project = 'acme-payments') => fake.made(queueOf(project))
      .map(request => new URL(request.url).searchParams)
      .filter(search => search.has('cursor'))

    // Holds the first page of another list back, and no next page: one asked for too soon is seen at once.
    function holdFirstPage(match: (search: URLSearchParams) => boolean) {
      let release!: () => void
      const open = new Promise<void>((resolve) => { release = resolve })
      gate = {
        match: (request) => {
          const search = new URL(request.url).searchParams
          return !search.has('cursor') && match(search)
        },
        open,
      }
      return release
    }

    // A list of two pages, read once; what is asked for next is answered in the order given.
    async function listThen(...answers: Array<{ status?: number, body?: unknown }>) {
      fake.answer(payment, { body: queue([row(1), row(2)], { shown: 4, total: 4, next: 'c1' }) })
      const opened = await page()
      fake.answer(payment, () => answers.shift()!)
      return opened
    }

    async function press() {
      const more = showMore()!
      more.focus()
      more.click()
      await flushPromises()
      return more
    }

    it.each([
      ['another filter', '/projects/acme-payments/findings?q=judgement:all', (search: URLSearchParams) => search.get('q') === 'judgement:all', { q: 'judgement:all', sort: 'file' }],
      ['another order', '/projects/acme-payments/findings?sort=level', (search: URLSearchParams) => search.get('sort') === 'level', { q: null, sort: 'level' }],
    ])('reads the next page of %s once its first one has come, with its cursor', async (_, address, match, asked) => {
      const { wrapper, router } = await listThen(
        { body: queue([row(3), row(4)], { shown: 4, total: 4, next: 'd1' }) },
        { body: queue([row(5), row(6)], { shown: 4, total: 4 }) },
      )
      const release = holdFirstPage(match)
      await router.push(address)
      await flushPromises()

      const more = await press()

      expect(nextPages()).toEqual([])
      expect(more.getAttribute('aria-busy')).toBe('true')

      release()
      await flushPromises()

      expect(nextPages()).toHaveLength(1)
      expect({ cursor: nextPages()[0]!.get('cursor'), q: nextPages()[0]!.get('q'), sort: nextPages()[0]!.get('sort') }).toEqual({ cursor: 'd1', ...asked })
      expect(claims(wrapper)).toEqual(['Claim 3.', 'Claim 4.', 'Claim 5.', 'Claim 6.'])
      // The button leaves with the last page: the focus it held goes to the first row that page added.
      expect(showMore()).toBeUndefined()
      expect(bodyRows(wrapper)[2]!.element.contains(document.activeElement)).toBe(true)
    })

    it('asks for nothing when the new list has one page, and leaves no button busy', async () => {
      const { wrapper, router } = await listThen(
        { body: queue([row(3)]) },
        { body: queue([row(1)], { shown: 2, total: 2, next: 'c2' }) },
      )
      const release = holdFirstPage(search => search.get('q') === 'judgement:all')
      await router.push('/projects/acme-payments/findings?q=judgement:all')
      await flushPromises()
      await press()

      release()
      await flushPromises()

      expect(nextPages()).toEqual([])
      expect(claims(wrapper)).toEqual(['Claim 3.'])
      expect(showMore()).toBeUndefined()
      // The button left with the list it was of: the focus is not left on the page's body.
      expect(grid()!.contains(document.activeElement)).toBe(true)

      // Nor is the ask kept for the list after it.
      await router.push('/projects/acme-payments/findings')
      await flushPromises()
      expect(nextPages()).toEqual([])
      expect(showMore()!.getAttribute('aria-busy')).toBeNull()
    })

    it('asks for nothing when the new list is refused', async () => {
      const { wrapper, router } = await listThen(
        problem(400, 'filter.unknown', 'Unknown filter colour.'),
        { body: queue([row(1)], { shown: 2, total: 2, next: 'c2' }) },
      )
      const release = holdFirstPage(search => search.get('q') === 'colour:red')
      await router.push('/projects/acme-payments/findings?q=colour:red')
      await flushPromises()
      await press()

      release()
      await flushPromises()

      expect(nextPages()).toEqual([])
      expect(bodyRows(wrapper)).toHaveLength(0)
      expect(showMore()).toBeUndefined()

      // Nor is the ask kept for the list after it.
      await router.push('/projects/acme-payments/findings')
      await flushPromises()
      expect(nextPages()).toEqual([])
      expect(showMore()!.getAttribute('aria-busy')).toBeNull()
    })

    it('waits for the list of the last address when the address changes again meanwhile', async () => {
      const { wrapper, router } = await listThen(
        { body: queue([row(3)], { shown: 2, total: 2, next: 'd1' }) },
        { body: queue([row(4)], { shown: 2, total: 2, next: 'e1' }) },
        { body: queue([row(5)], { shown: 2, total: 2 }) },
      )
      const release = holdFirstPage(search => search.get('q') !== null)
      await router.push('/projects/acme-payments/findings?q=judgement:all')
      await flushPromises()
      await press()

      await router.push('/projects/acme-payments/findings?q=judgement:true')
      await flushPromises()
      expect(nextPages()).toEqual([])

      release()
      await flushPromises()

      expect(nextPages().map(search => [search.get('cursor'), search.get('q')])).toEqual([['e1', 'judgement:true']])
      expect(claims(wrapper)).toEqual(['Claim 4.', 'Claim 5.'])
    })

    it('forgets what was asked of a project the page has left', async () => {
      fake.answer(queueOf('acme-web'), { body: queue([row(7)], { shown: 2, total: 2, next: 'w1' }) })
      const { wrapper, router } = await listThen({ body: queue([row(3)], { shown: 2, total: 2, next: 'd1' }) })
      const release = holdFirstPage(search => search.get('q') === 'judgement:all')
      await router.push('/projects/acme-payments/findings?q=judgement:all')
      await flushPromises()
      await press()

      await router.push('/projects/acme-web/findings')
      await flushPromises()
      release()
      await flushPromises()

      expect(nextPages()).toEqual([])
      expect(nextPages('acme-web')).toEqual([])
      expect(claims(wrapper)).toEqual(['Claim 7.'])
      expect(showMore()!.getAttribute('aria-busy')).toBeNull()
    })
  })

  describe('across projects', () => {
    beforeEach(() => {
      fake.answer('GET /v1/findings', { body: queue([
        row(7, { project: { slug: 'acme-web', name: 'Acme web' } }),
        row(7, { project: { slug: 'acme-payments', name: 'Acme payments' }, summary: 'Another.' }),
      ]) })
    })

    it('says that the projects did not load, with a Reload: no switcher says it outside a project', async () => {
      useProjects().list.value = null
      useProjects().failure.value = 'Something went wrong on the platform\'s side.'

      const { wrapper } = await page('/findings')

      expect(wrapper.get('[role="alert"]').text()).toContain('Projects did not load: Something went wrong on the platform\'s side. Reload to try again.')
      expect(wrapper.get('[role="alert"] button').text()).toBe('Reload')
    })

    it('leaves that to the bar\'s switcher inside a project', async () => {
      useProjects().list.value = null
      useProjects().failure.value = 'Something went wrong on the platform\'s side.'

      const { wrapper } = await page()

      expect(wrapper.text()).not.toContain('Projects did not load')
    })

    it('reads /v1/findings, says what the organization holds, and heads each file with its project, each finding linking to its project\'s', async () => {
      const { wrapper } = await page('/findings')

      expect(wrapper.find('h1').text()).toBe('Findings of every project')
      expect(wrapper.find('header p').text()).toBe('2 projects · 15 undecided of 29 open')
      expect(grid()!.getAttribute('aria-label')).toBe('Findings across projects')
      expect(headings(wrapper)).toEqual(['Acme web src/file-7.ts', 'Acme payments src/file-7.ts'])
      // A heading is seen before its rows and not read on the way through them: the row's line names the project too.
      expect(bodyRows(wrapper).map(tr => tr.find('.qp-pill .sr-only').text())).toEqual(['Acme web, 70 in src/file-7.ts: finding #7, undecided', 'Acme payments, 70 in src/file-7.ts: finding #7, undecided'])
      expect(bodyRows(wrapper).map(tr => tr.find('a[href*="/findings/"]').attributes('href'))).toEqual(['/projects/acme-web/findings/7', '/projects/acme-payments/findings/7'])
      expect(wrapper.find('header a').attributes('href')).toBe('/upload')
    })

    it('says each row\'s project before its file under the claim, when no heading does', async () => {
      const { wrapper } = await page('/findings?sort=level')

      expect(bodyRows(wrapper).map(tr => tr.find('[data-place]').text().replace(/\s+/g, ' '))).toEqual(['Acme web src/file-7.ts', 'Acme payments src/file-7.ts'])
    })

    it('links each finding with the filter less its project words and the sort, so the finding page walks that finding\'s own project', async () => {
      const { wrapper } = await page('/findings?q=status%3Aall%20project%3Aacme-web%20file%3Asrc&sort=level')

      const links = bodyRows(wrapper).map(tr => new URL(tr.find('a[href*="/findings/"]').attributes('href')!, 'https://example.com'))
      expect(links.map(link => link.pathname)).toEqual(['/projects/acme-web/findings/7', '/projects/acme-payments/findings/7'])
      expect(links.map(link => [link.searchParams.get('q'), link.searchParams.get('sort')])).toEqual([['status:all judgement:undecided file:src', 'level'], ['status:all judgement:undecided file:src', 'level']])
    })

    it('draws the Project choice, which writes the project word', async () => {
      const { wrapper, router } = await page('/findings')

      await wrapper.find('select[id$="-project"]').setValue('acme-web')
      await flushPromises()

      expect(router.currentRoute.value.query.q).toBe('status:open judgement:undecided project:acme-web')
      expect(fake.made('GET /v1/stats/open').at(-1)!.url).toContain('project=acme-web')
    })

    it('offers the profiles of the project the filter names, and only those of the rows once the word is taken away', async () => {
      fake.answer('GET /v1/stats/open', { body: { asOf: '2026-12-09T10:00:00Z', by: 'profile', groups: [{ key: 'security' }, { key: 'code-review' }] } })
      const { wrapper } = await page('/findings?q=status%3Aopen%20judgement%3Aundecided%20project%3Aacme-web')
      expect(profileSelect(wrapper)).toEqual(['any profile', 'code-review', 'security'])

      await wrapper.find('select[id$="-project"]').setValue('all')
      await flushPromises()

      expect(profileSelect(wrapper)).toEqual(['any profile', 'security'])
    })

    it('keeps the Project select on an archived project the filter names, which the active list does not hold', async () => {
      const { wrapper } = await page('/findings?q=status%3Aopen%20judgement%3Aundecided%20project%3Aold-project')

      const select = wrapper.find('select[id$="-project"]')
      expect((select.element as HTMLSelectElement).value).toBe('old-project')
      expect(select.findAll('option').map(option => option.text())).toEqual(['every project', 'Acme payments', 'Acme web', 'old-project'])
    })

    it('records a decision on each finding in the project its row names, and tells two findings with one number apart', async () => {
      fake.answer(batch, { body: { batch: 'b1', recorded: 2, outcomes: [
        { outcome: 'recorded', project: 'acme-web', finding: 7, decision: decision('n1', 'judgement', 'true') },
        { outcome: 'recorded', project: 'acme-payments', finding: 7, decision: decision('n2', 'judgement', 'true') },
      ] } })
      const { wrapper } = await page('/findings')
      await wrapper.find('thead [role="checkbox"]').trigger('click')
      await flushPromises()
      expect(bulkBar()!.textContent).toContain('2 selected')

      button(bulkBar()!, 'True')!.click()
      await flushPromises()

      expect((await fake.made(batch)[0]!.json()).items.map((item: { project: string }) => item.project)).toEqual(['acme-web', 'acme-payments'])
      expect(said()[0]).toBe('Recorded true on 2 findings.')
      expect(triageCells(wrapper)).toEqual(['true', 'true'])
    })

    it('records one finding from its row\'s menu in its own project', async () => {
      fake.answer(decideOf('acme-web', 7), { status: 201, body: decision('j', 'judgement', 'true') })
      const { wrapper } = await page('/findings')

      await wrapper.find('tbody tr button[aria-label="Triage #7"]').trigger('keydown', { key: 'Enter' })
      await flushPromises()
      menuItem('Mark true').click()
      await flushPromises()

      expect(fake.made(decideOf('acme-web', 7))).toHaveLength(1)
    })
  })

  it('does not call the default words in another order a filter: its empty state is the queue\'s, with no Clear filters', async () => {
    fake.answer(payment, { body: queue([], { shown: 0, total: 2, discardedHidden: 2 }) })
    const { wrapper } = await page('/projects/acme-payments/findings?q=judgement%3Aundecided%20status%3Aopen')

    expect(wrapper.text()).toContain('No kept finding in 4 read runs; 2 discarded.')
    expect(wrapper.text()).not.toContain('No finding matches these filters.')
    expect(wrapper.findAll('button').some(candidate => candidate.text() === 'Clear filters')).toBe(false)
  })

  describe('while a decision is being recorded', () => {
    it('sends no second decision from a row\'s menu, disables its items, and shows no conflict', async () => {
      let release!: () => void
      const sent: string[] = []
      gate = {
        match: (request) => {
          if (request.method === 'POST') {
            sent.push(request.url)
          }
          return request.method === 'POST'
        },
        open: new Promise<void>((resolve) => {
          release = resolve
        }),
      }
      fake.answer(decideOf('acme-payments', 1), { status: 201, body: decision('j2', 'judgement', 'true') })
      const { wrapper } = await page()
      await openMenu(wrapper, 1)
      menuItem('Mark true').click()
      await flushPromises()
      expect(sent).toHaveLength(1)

      await openMenu(wrapper, 2)
      expect([...document.body.querySelectorAll('[role="menuitem"]')].filter(item => item.getAttribute('href') === null).every(item => item.hasAttribute('data-disabled'))).toBe(true)
      menuItem('Resolve').click()
      await flushPromises()

      expect(sent).toHaveLength(1)
      expect(toast).not.toHaveBeenCalled()
      release()
      await flushPromises()
      expect(said()[0]).toBe('Recorded: true.')
      expect(sent).toHaveLength(1)
    })
  })

  describe('a batch the platform failed', () => {
    const three = () => queue([row(1), row(2), row(3)])
    const decided = (value: string, ...numbers: number[]) => numbers.map(n => row(n, { judgement: { value: value as Row['judgement']['value'] }, judgementDecision: `n${n}` }))

    it('reads the queue and the counts again, though the platform answered 500 after it recorded the first findings, and keeps the refusal\'s words', async () => {
      fake.answer(payment, { body: three() })
      fake.answer(batch, problem(500, 'internal', 'The platform failed.'))
      const { wrapper } = await page()
      await select(wrapper, 1, 2, 3)
      const records = button(bulkBar()!, 'True')!
      records.focus()
      // The platform recorded the first finding before it failed.
      fake.answer(payment, { body: queue([...decided('true', 1), row(2), row(3)]) })

      records.click()
      await flushPromises()

      expect(triageCells(wrapper)).toEqual(['true', 'undecided', 'undecided'])
      expect(fake.made(payment)).toHaveLength(2)
      expect(fake.made(projectsList)).toHaveLength(1)
      expect(bulkBar()).toBeNull()
      expect(said()[1]?.action).toBeUndefined()
      expect(said()[0]).toContain('The platform failed.')
      expect(grid()!.contains(document.activeElement)).toBe(true)
    })

    it('reads the queue again when the Undo of a batch is refused at its second group, which the first group had recorded', async () => {
      fake.answer(payment, { body: queue([row(1, { judgement: { value: 'false', reason: 'wrong-claim' }, judgementDecision: 'j1' }), row(2), row(3)]) })
      fake.answer(batch, { body: { batch: 'b1', recorded: 3, outcomes: [1, 2, 3].map(n => ({ outcome: 'recorded', project: 'acme-payments', finding: n, decision: decision(`n${n}`, 'judgement', 'true') })) } })
      const { wrapper } = await page()
      await select(wrapper, 1, 2, 3)
      button(bulkBar()!, 'True')!.click()
      await flushPromises()
      expect(triageCells(wrapper)).toEqual(['true', 'true', 'true'])
      let posts = 0
      fake.answer(batch, () => ++posts === 1 ? { body: { batch: 'b2', recorded: 1, outcomes: [{ outcome: 'recorded', project: 'acme-payments', finding: 1, decision: decision('u1', 'judgement', 'false', { reason: 'wrong-claim' }) }] } } : problem(403, 'authz.denied', 'Nope.'))
      fake.answer(payment, { body: queue([row(1, { judgement: { value: 'false', reason: 'wrong-claim' }, judgementDecision: 'u1' }), ...decided('true', 2, 3)]) })
      const reads = fake.made(payment).length
      const counts = fake.made(projectsList).length

      await undo()

      expect(fake.made(batch)).toHaveLength(3)
      expect(fake.made(payment)).toHaveLength(reads + 1)
      expect(fake.made(projectsList).length).toBeGreaterThan(counts)
      expect(triageCells(wrapper)).toEqual(['false: wrong claim', 'true', 'true'])
      expect(said()[0]).toBe('Your role, triager, cannot decide: a triager or an admin can.')
    })

    it('reads the queue again after a batch refused before it recorded anything, which the dialog says under its field', async () => {
      fake.answer(batch, problem(422, 'decision.invalid', 'reason: false needs wrong-claim or checked-elsewhere'))
      const { wrapper } = await page()
      await select(wrapper, 1, 2)
      button(bulkBar()!, 'False')!.click()
      await flushPromises()

      await recordInDialog('Wrong claim', 'Record false')

      expect(dialog()!.querySelector('[role="alert"]')!.textContent).toContain('reason: false needs wrong-claim or checked-elsewhere')
      expect(fake.made(payment)).toHaveLength(2)
      expect(toast).not.toHaveBeenCalled()
    })
  })

  describe('leaving the page', () => {
    const leaving = ['/projects/acme-payments/findings/1', '/upload']

    it.each(leaving)('dismisses the Undo of a row\'s decision when the person goes to %s, and sends nothing', async (to) => {
      fake.answer(decideOf('acme-payments', 1), { status: 201, body: decision('j2', 'judgement', 'true') })
      const { wrapper, router } = await page()
      await openMenu(wrapper, 1)
      menuItem('Mark true').click()
      await flushPromises()
      expect(standingUndos()).toHaveLength(1)

      await router.push(to)
      await flushPromises()

      expect(standingUndos()).toEqual([])
      expect(fake.made(decideOf('acme-payments', 1))).toHaveLength(1)
    })

    it.each(leaving)('dismisses the Undo of a batch when the person goes to %s, and sends nothing', async (to) => {
      fake.answer(batch, { body: { batch: 'b1', recorded: 1, outcomes: [{ outcome: 'recorded', project: 'acme-payments', finding: 1, decision: decision('n1', 'judgement', 'true') }] } })
      const { wrapper, router } = await page()
      await select(wrapper, 1)
      button(bulkBar()!, 'True')!.click()
      await flushPromises()
      expect(standingUndos()).toHaveLength(1)

      await router.push(to)
      await flushPromises()

      expect(standingUndos()).toEqual([])
      expect(fake.made(batch)).toHaveLength(1)
    })

    it('dismisses only the toasts it raised', async () => {
      const other = useToast().say('Another page\'s sentence.')
      fake.answer(decideOf('acme-payments', 1), { status: 201, body: decision('j2', 'judgement', 'true') })
      const { wrapper, router } = await page()
      await openMenu(wrapper, 1)
      menuItem('Mark true').click()
      await flushPromises()

      await router.push('/upload')
      await flushPromises()

      const dismissed = vi.mocked(toast.dismiss).mock.calls.map(([id]) => id).filter(id => id !== undefined)
      expect(dismissed).toHaveLength(1)
      expect(dismissed).not.toContain(other)
    })

    it('sends an Undo pressed in place to the project its decision was made in, whatever the address says by then', async () => {
      fake.answer(queueOf('acme-web'), { body: queue([row(1, { summary: 'Web claim.' })]) })
      fake.answer(decideOf('acme-payments', 1), { status: 201, body: decision('j2', 'judgement', 'true') })
      const { wrapper, router } = await page()
      await openMenu(wrapper, 1)
      menuItem('Mark true').click()
      await flushPromises()
      const press = said()[1]!.action!.onClick

      await router.push('/projects/acme-web/findings')
      await flushPromises()
      fake.answer(decideOf('acme-payments', 1), { status: 201, body: decision('j3', 'judgement', 'undecided') })
      press()
      await flushPromises()

      expect(await fake.made(decideOf('acme-payments', 1))[1]!.json()).toMatchObject({ axis: 'judgement', value: 'undecided', follows: 'j2' })
      expect(fake.made(decideOf('acme-web', 1))).toHaveLength(0)
    })
  })

  describe('reused for another project or scope', () => {
    beforeEach(() => {
      fake.answer(queueOf('acme-web'), { body: queue([row(1, { summary: 'Web claim.' })]) })
      fake.answer('GET /v1/findings', { body: queue([row(5, { project: { slug: 'acme-web', name: 'Acme web' } })]) })
    })

    it('forgets the selection, the bar and the toasts of the project it leaves, and shows the new project\'s findings', async () => {
      fake.answer(decideOf('acme-payments', 3), { status: 201, body: decision('j2', 'judgement', 'true') })
      const { wrapper, router } = await page()
      await openMenu(wrapper, 3)
      menuItem('Mark true').click()
      await flushPromises()
      expect(standingUndos()).toHaveLength(1)
      await select(wrapper, 1, 2)
      expect(bulkBar()).not.toBeNull()

      await router.push('/projects/acme-web/findings')
      await flushPromises()

      expect(bulkBar()).toBeNull()
      expect(standingUndos()).toEqual([])
      expect(bodyRows(wrapper).map(tr => tr.find('th').text())).toEqual(['Web claim.#1, #2–#4 in 3 runs'])
      expect(wrapper.find('header p').text()).toBe('Acme web · 3 undecided of 5 open')
      expect(wrapper.findAll('[aria-selected="true"]')).toHaveLength(0)
    })

    it('closes the dialog and the menu of the project it leaves', async () => {
      const { wrapper, router } = await page()
      await openMenu(wrapper, 1)
      menuItem('Mark false…').click()
      await flushPromises()
      expect(dialog()).not.toBeNull()

      await router.push('/projects/acme-web/findings')
      await flushPromises()

      await vi.waitFor(() => expect(dialog()).toBeNull())
      expect(document.body.querySelector('[role="menu"]')).toBeNull()
    })

    it('drops the answer of a decision for the project it left: its rows and its Undo are not shown, but the projects are read', async () => {
      let open!: () => void
      gate = { match: request => request.method === 'POST', open: new Promise<void>((resolve) => { open = resolve }) }
      fake.answer(decideOf('acme-payments', 1), { status: 201, body: decision('j2', 'judgement', 'true') })
      const { wrapper, router } = await page()
      await openMenu(wrapper, 1)
      menuItem('Mark true').click()
      await flushPromises()

      await router.push('/projects/acme-web/findings')
      await flushPromises()
      vi.mocked(toast).mockClear()
      open()
      await flushPromises()

      expect(toast).not.toHaveBeenCalled()
      expect(triageCells(wrapper)).toEqual(['undecided'])
      expect(fake.made(projectsList)).toHaveLength(1)
    })

    it('drops a batch answer, and a next page, for the project it left', async () => {
      let open!: () => void
      gate = { match: request => request.method === 'POST' || new URL(request.url).searchParams.has('cursor'), open: new Promise<void>((resolve) => { open = resolve }) }
      fake.answer(payment, { body: queue([row(1), row(2)], { shown: 4, total: 4, next: 'c1' }) })
      fake.answer(batch, { body: { batch: 'b1', recorded: 1, outcomes: [{ outcome: 'recorded', project: 'acme-payments', finding: 1, decision: decision('n1', 'judgement', 'true') }] } })
      const { wrapper, router } = await page()
      await select(wrapper, 1)
      button(bulkBar()!, 'True')!.click()
      await wrapper.findAll('button').find(candidate => candidate.text() === 'Show more findings')!.trigger('click')
      await flushPromises()

      await router.push('/projects/acme-web/findings')
      await flushPromises()
      vi.mocked(toast).mockClear()
      open()
      await flushPromises()

      expect(toast).not.toHaveBeenCalled()
      expect(bodyRows(wrapper)).toHaveLength(1)
      expect(bodyRows(wrapper)[0]!.text()).toContain('Web claim.')
    })

    it('goes from the project\'s queue to the organization\'s and back, each with its own title, headings and rows', async () => {
      const { wrapper, router } = await page()
      await select(wrapper, 1)

      await router.push('/findings')
      await flushPromises()
      expect(bulkBar()).toBeNull()
      expect(wrapper.find('h1').text()).toBe('Findings of every project')
      expect(headings(wrapper)).toEqual(['Acme web src/file-5.ts'])
      expect(bodyRows(wrapper)).toHaveLength(1)
      expect(wrapper.find('header p').text()).toBe('2 projects · 15 undecided of 29 open')

      await router.push('/projects/acme-payments/findings')
      await flushPromises()
      expect(wrapper.find('h1').text()).toBe('Findings')
      expect(headings(wrapper)).toEqual(['src/file-1.ts', 'src/file-2.ts', 'src/file-3.ts'])
      expect(bodyRows(wrapper)).toHaveLength(3)
    })

    it('keeps the rows while a new filter is read, and starts clean of the selection', async () => {
      const { wrapper, router } = await page()
      await select(wrapper, 1)
      fake.answer(payment, { body: queue([row(2)]) })

      await router.push('/projects/acme-payments/findings?q=file%3Asrc')
      await flushPromises()

      expect(bodyRows(wrapper)).toHaveLength(1)
      expect(bulkBar()).toBeNull()
      expect(new URL(fake.made(payment).at(-1)!.url).searchParams.get('q')).toBe('file:src')
    })
  })
})
