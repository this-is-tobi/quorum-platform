import type { components } from '~/types/api'
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import VoteMark from '~/components/marks/VoteMark.vue'
import { useAnnouncer } from '~/composables/useAnnouncer'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import FindingPage from './FindingPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Page = components['schemas']['FindingPage']
type Decision = components['schemas']['Decision']

const person = (role: string, permissions: string[]) => ({ name: 'Tess', issuerHost: 'keycloak.example.com', subject: 'tess', mode: 'oidc' as const, role, permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const triager = person('triager', ['findings.read', 'decisions.write'])
const commit = '0c41d7e'.padEnd(40, '0')

const found: Page = {
  number: 7,
  profile: 'security',
  file: 'src/db/query.ts',
  category: 'injection',
  fingerprint: '1a2b3c4d5e6f7081:1',
  function: 'runQuery',
  firstRun: 2,
  lastRun: 4,
  runs: 3,
  judgement: { value: 'undecided' },
  lifecycle: 'open',
  suppression: { value: 'none' },
  decisions: [],
  history: [
    { run: 2, file: 'src/db/query.ts', state: 'found', list: 'kept' },
    { run: 3, file: 'src/db/query.ts', state: 'not-seen' },
    { run: 4, file: 'src/db/query.ts', state: 'found', list: 'kept' },
  ],
  neighbours: { previous: 5, next: 9, position: 2, total: 3 },
  aliases: [],
  occurrence: {
    list: 'kept',
    summary: 'The query text is built from the request.',
    line: 88,
    citedLine: 86,
    category: 'injection',
    rule: 'cwe-89',
    confidence: 'high',
    keptVotes: 2,
    totalVotes: 3,
    evidence: ' export function runQuery(params) {\n+  const text = params.name\n   return db.query(text)',
    evidenceRow: 1,
    quoteMatched: true,
    testCoverage: 'partial',
    foundBy: { kind: 'model' },
    relatedCode: { excerpts: [{ file: 'src/db/client.ts', start: 10, end: 24, kind: 'definition', name: 'query', bytes: 4 }], dropped: {} },
    run: { number: 4, view: 'full', failOn: 'high', head: 'c'.repeat(40), relatedCode: { status: 'on', commit } },
    votes: [
      { lens: 'reachability', keep: true, reasoning: 'It comes from the request.' },
      { lens: 'impact', keep: true, reasoning: 'A crafted name changes the statement.' },
      { lens: 'defenses', keep: false, reasoning: 'Something escapes it.' },
    ],
  },
}

const decision = (extra: Partial<Decision>): Decision => ({ id: 'made', axis: 'judgement', value: 'true', createdAt: '2026-12-05T12:00:00Z', decider: { name: 'Tess' }, deciderType: 'person', ...extra })

const route = '/projects/example-project/findings/7'
const get = 'GET /v1/projects/example-project/findings/7'
const post = 'POST /v1/projects/example-project/findings/7/decisions'

let fake: ReturnType<typeof fakePlatform>
let mounted: ReturnType<typeof mount> | undefined

async function page(at = route, errorHandler?: (error: unknown) => void) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects/:project/findings', name: 'queue', component: { render: () => null } },
      { path: '/projects/:project/findings/:finding', name: 'finding', component: FindingPage },
      { path: '/projects/:project/runs/:run', name: 'run', component: { render: () => null } },
    ],
  })
  await router.push(at)
  mounted = mount(FindingPage, { global: { plugins: [router], config: errorHandler === undefined ? {} : { errorHandler } }, attachTo: document.body })
  await flushPromises()
  return { wrapper: mounted, router }
}

// The page as the app draws it, in a router view: another route takes the page away.
async function pageInApp(at = route) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'dashboard', component: { render: () => null } },
      { path: '/projects/:project/findings', name: 'queue', component: { render: () => null } },
      { path: '/projects/:project/findings/:finding', name: 'finding', component: FindingPage },
      { path: '/projects/:project/runs/:run', name: 'run', component: { render: () => null } },
    ],
  })
  await router.push(at)
  mounted = mount({ template: '<RouterView />' }, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { wrapper: mounted, router }
}

// The toasts that offered an Undo and that no page has dismissed: the ones a person could still press.
function standingUndos() {
  const dismissed = new Set(vi.mocked(toast.dismiss).mock.calls.map(([id]) => id))
  return vi.mocked(toast).mock.calls.flatMap(([, options], index) => options?.action === undefined ? [] : [vi.mocked(toast).mock.results[index]!.value as string | number]).filter(id => !dismissed.has(id))
}

const card = (wrapper: ReturnType<typeof mount>, title: string) => wrapper.findAll('section').find(section => section.find('h2').exists() && section.get('h2').text().startsWith(title))!
// The claim under its line, with what found it and what holds or the form that judges it.
const claim = (wrapper: ReturnType<typeof mount>) => wrapper.get('[data-slot="finding-head"]')
const terms = (wrapper: ReturnType<typeof mount>) => wrapper.findAll('dt').map(term => term.text())
function fact(wrapper: ReturnType<typeof mount>, term: string) {
  const named = wrapper.findAll('dt').find(candidate => candidate.text() === term)
  return new DOMWrapper(named!.element.nextElementSibling as HTMLElement)
}
const votes = (wrapper: ReturnType<typeof mount>) => wrapper.findAll('ol[aria-label="Votes"] li')
const acts = (wrapper: ReturnType<typeof mount>) => wrapper.findAll('[data-acts] button').map(button => button.text())
const act = (wrapper: ReturnType<typeof mount>, action: string) => wrapper.get(`button[data-action="${action}"]`).trigger('click')
const rows = (wrapper: ReturnType<typeof mount>, name: string) => wrapper.findAll(`ol[aria-label="${name}"] li`).map(row => row.element.textContent)
const follows = (first: { element: Node }, then: { element: Node }) => (first.element.compareDocumentPosition(then.element) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0

async function judgeTrue(wrapper: ReturnType<typeof mount>) {
  await wrapper.get('input[type="radio"][value="true"]').setValue()
  await act(wrapper, 'record')
  await flushPromises()
}
const pagerLinks = (wrapper: ReturnType<typeof mount>) => wrapper.findAll('nav[aria-label="Findings in the queue"] a')
const pagerButtons = (wrapper: ReturnType<typeof mount>) => wrapper.findAll('nav[aria-label="Findings in the queue"] [data-slot="button"]')
const dialogButton = (name: string) => [...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(candidate => candidate.textContent?.trim() === name)!
const alertButton = (name: string) => [...document.body.querySelectorAll<HTMLButtonElement>('[role="alertdialog"] button')].find(candidate => candidate.textContent?.trim() === name)!

// Holds the answers to the requests of these keys until the test lets them through, each key apart.
function holding(...keys: string[]) {
  const waiting = new Map<string, (() => void)[]>()
  platform.current = async (request) => {
    const key = `${request.method} ${new URL(request.url).pathname}`
    if (keys.includes(key)) {
      await new Promise<void>(resolve => waiting.set(key, [...waiting.get(key) ?? [], resolve]))
    }
    return fake.fetch(request)
  }
  return { release: (key?: string) => [...waiting].filter(([held]) => key === undefined || held === key).forEach(([held, resolves]) => {
    resolves.forEach(resolve => resolve())
    waiting.delete(held)
  }) }
}

// The dialogs' code is read once, before the specs: a page's first ask then finds it in the module cache.
beforeAll(async () => {
  await Promise.all([import('~/components/ReasonFields.vue'), import('~/components/SuppressDialog.vue')])
})

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().config.value = platformConfig()
  useSession().me.value = triager
  useProjects().reset()
  useAnnouncer().reset()
  fake.answer(get, { body: found })
  fake.answer('GET /v1/projects', { body: [] })
  fake.answer('GET /v1/settings/triage', { body: { notExploitableDays: 180, suppressionDays: 180 } })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('findingPage', () => {
  it('shows the file and the function over the code, the claim as the page\'s heading under the line it cites, and what found it with the panel\'s confidence', async () => {
    const { wrapper } = await page()

    expect(wrapper.get('[data-sheet]').text()).toContain('src/db/query.ts in runQuery')
    expect(wrapper.findAll('h1').map(heading => heading.text())).toEqual(['The query text is built from the request.'])
    expect(wrapper.get('h1').attributes()).toMatchObject({ id: 'f-claim', tabindex: '-1' })
    expect(rows(wrapper, 'Evidence, up to the cited line')).toEqual(['87 export function runQuery(params) {', '88+  const text = params.name'])
    expect(rows(wrapper, 'Evidence, after the cited line')).toEqual(['89   return db.query(text)'])
    expect(wrapper.get('[aria-current="location"]').text()).toContain('const text = params.name')
    expect(follows(wrapper.get('ol[aria-label="Evidence, up to the cited line"]'), wrapper.get('h1'))).toBe(true)
    expect(follows(wrapper.get('h1'), wrapper.get('ol[aria-label="Evidence, after the cited line"]'))).toBe(true)
    expect(claim(wrapper).text()).toContain('Found by security under injection, rule cwe-89. The panel\'s confidence is high.')
    expect(wrapper.text()).toContain('the quoted code is in these lines')
    expect(wrapper.get('[data-here]').text()).toBe('#7')
    expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual(['reachability keeps it', 'impact keeps it', 'defenses rejects it', 'What is known of it', 'Its history'])
  })

  it('draws a code with no cited line as one list, the claim after it, and with no evidence the claim after what says there is none', async () => {
    fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, evidenceRow: undefined } } })
    const uncited = await page()

    expect(rows(uncited.wrapper, 'Evidence')).toEqual([' export function runQuery(params) {', '+  const text = params.name', '   return db.query(text)'])
    expect(uncited.wrapper.find('[aria-current="location"]').exists()).toBe(false)
    expect(follows(uncited.wrapper.get('ol[aria-label="Evidence"]'), uncited.wrapper.get('h1'))).toBe(true)
    uncited.wrapper.unmount()
    mounted = undefined

    fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, evidence: undefined, evidenceRow: undefined, quoteMatched: undefined, run: { number: 4, view: 'public', failOn: 'high' } } } })
    const bare = await page()

    expect(bare.wrapper.find('ol[aria-label^="Evidence"]').exists()).toBe(false)
    expect(bare.wrapper.get('[data-sheet]').text()).toContain('src/db/query.ts:88 in runQuery')
    const said = bare.wrapper.findAll('p').filter(line => line.text() === 'the public view withheld reasoning and the finder\'s discarded findings')
    expect(said).toHaveLength(1)
    expect(said[0]!.element.closest('[data-sheet]')).not.toBeNull()
    expect(follows(said[0]!, bare.wrapper.get('h1'))).toBe(true)
  })

  it.each([
    ['unreviewed', 'The panel left it unreviewed.'],
    ['discarded', 'The panel discarded it.'],
  ])('says of a %s finding that the panel did so, after what found it, and draws no level of it', async (list, words) => {
    fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, list, confidence: undefined } } })

    const { wrapper } = await page()

    expect(claim(wrapper).text()).toContain(`Found by security under injection, rule cwe-89. ${words}`)
    expect(claim(wrapper).text()).not.toContain('confidence')
  })

  it('counts who keeps and who rejects beside the code, and who failed only when a vote did', async () => {
    const { wrapper } = await page()
    expect(wrapper.get('[data-tally]').text()).toContain('2 keep it')
    expect(wrapper.get('[data-tally]').text()).toContain('1 rejects it')
    expect(wrapper.get('[data-tally]').text()).not.toContain('failed')
    wrapper.unmount()
    mounted = undefined

    fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, votes: [found.occurrence.votes[0]!, { lens: 'impact', keep: false, failure: 'timeout' }] } } })
    const { wrapper: failed } = await page()

    expect(failed.get('[data-tally]').text()).toContain('1 keeps it')
    expect(failed.get('[data-tally]').text()).toContain('0 reject it')
    expect(failed.get('[data-tally]').text()).toContain('1 failed')
  })

  it('wires each vote that did not fail to the cited line, and to the claim when no line is cited', async () => {
    vi.stubGlobal('matchMedia', (query: string) => ({ matches: query === '(min-width: 58.75rem)', media: query, addEventListener: () => {}, removeEventListener: () => {} }))
    const cast = [...found.occurrence.votes, { lens: 'callers', keep: false, failure: 'timeout' }]
    for (const evidenceRow of [1, undefined]) {
      fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, evidenceRow, votes: cast } } })
      const { wrapper } = await page()

      const svg = wrapper.findAll('svg[aria-hidden="true"]').find(candidate => candidate.find('circle + circle, path').exists() && candidate.classes().includes('pointer-events-none'))!
      expect(svg.findAll('path').map(path => path.attributes('stroke-dasharray'))).toEqual([undefined, undefined, '2 5'])
      wrapper.unmount()
      mounted = undefined
    }
    vi.unstubAllGlobals()
  })

  it('links the place to its file on the forge of a CI run, beside it, and to nothing for any other', async () => {
    const link = { host: 'github.com', repository: 'example/project', commit: 'd'.repeat(40) }
    fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, link } } })
    const { wrapper } = await page()

    const forge = wrapper.findAll('a').filter(anchor => anchor.text() === 'View on github.com')
    expect(forge).toHaveLength(1)
    expect(forge[0]!.attributes('href')).toBe(`https://github.com/example/project/blob/${'d'.repeat(40)}/src/db/query.ts#L88`)
    expect(forge[0]!.attributes('rel')).toBe('noopener noreferrer')
    expect(forge[0]!.attributes('referrerpolicy')).toBe('no-referrer')
    expect(forge[0]!.attributes('target')).toBeUndefined()
    // It stands beside the place, in the fact that says where the finding is.
    expect(fact(wrapper, 'Place').text()).toContain('src/db/query.ts:88 (cited at line 86, moved to its quote)')
    expect(fact(wrapper, 'Place').element.contains(forge[0]!.element)).toBe(true)
  })

  it('draws no link for an upload, and none for a link the platform made of a host that is neither a host name nor an address', async () => {
    const { wrapper } = await page()
    expect(wrapper.text()).not.toContain('View on')
    wrapper.unmount()

    const link = { host: 'localhost:18080', repository: 'example/project', commit: 'd'.repeat(40) }
    fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, link } } })
    const { wrapper: other } = await page()
    expect(other.text()).not.toContain('View on')
    expect(other.findAll('a[rel~="noopener"]')).toHaveLength(0)
  })

  it('says what is known of it in one order, and nothing of what the finding does not have', async () => {
    fake.answer(get, { body: { ...found, profile: 'best-practices', aliases: [8], occurrence: { ...found.occurrence, foundBy: { kind: 'scanner', scanner: 'semgrep' }, run: { ...found.occurrence.run, failOn: 'none' } } } })
    const full = await page()

    expect(terms(full.wrapper)).toEqual(['Status', 'Place', 'First seen', 'Last seen', 'Identity', 'Profile', 'Scanner', 'Tests', 'Related code', 'Proof', 'Decisions'])
    full.wrapper.unmount()
    mounted = undefined

    fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, testCoverage: undefined, relatedCode: undefined } } })
    const { wrapper } = await page()

    expect(terms(wrapper)).toEqual(['Status', 'Place', 'First seen', 'Last seen', 'Identity', 'Proof', 'Decisions'])
    expect(fact(wrapper, 'Status').text()).toBe('open')
    expect(fact(wrapper, 'Proof').text()).toBe('not validated: no validator runs on this platform yet')
  })

  it('says when it was first seen and last, each run a link to it, and in how many it was found', async () => {
    const { wrapper } = await page()

    expect(fact(wrapper, 'First seen').text()).toBe('run #2')
    expect(fact(wrapper, 'First seen').get('a').attributes('href')).toBe('/projects/example-project/runs/2')
    expect(fact(wrapper, 'Last seen').text()).toBe('run #4, found in 3 runs')
    expect(fact(wrapper, 'Last seen').get('a').attributes('href')).toBe('/projects/example-project/runs/4')
    expect(fact(wrapper, 'Identity').text()).toBe('exact')
  })

  it('says the profile of an advisory or unmeasured one, and what a scanner named', async () => {
    fake.answer(get, { body: { ...found, profile: 'code-review', occurrence: { ...found.occurrence, foundBy: { kind: 'scanner', scanner: 'semgrep', ruleId: 'tainted-sql', fileLevel: true, suppressed: true }, run: { ...found.occurrence.run, failOn: 'none' } } } })

    const { wrapper } = await page()

    expect(fact(wrapper, 'Profile').text()).toBe('code-review, advisory')
    expect(fact(wrapper, 'Scanner').text()).toBe('semgrep, rule tainted-sql, file-level, marked suppressed in its report, which quorum does not honour')
  })

  it('says under the claim what holds of a judged finding, and over the form that a judgement expired', async () => {
    fake.answer(get, { body: { ...found, judgement: { value: 'false', reason: 'wrong-claim' }, decisions: [decision({ value: 'false', reason: 'wrong-claim', note: 'The name is checked.' })] } })
    const judged = await page()

    expect(claim(judged.wrapper).get('[data-verdict]').text()).toContain('False: wrong claim')
    expect(claim(judged.wrapper).get('[data-verdict]').text()).toContain('The name is checked.')
    expect(claim(judged.wrapper).find('form').exists()).toBe(false)
    judged.wrapper.unmount()
    mounted = undefined

    fake.answer(get, { body: { ...found, judgement: { value: 'undecided', expired: { on: '2027-03-26T11:00:00Z' } } } })
    const { wrapper } = await page()

    expect(claim(wrapper).text()).toContain('Not exploitable expired on 2027-03-26, so it is undecided again.')
    expect(claim(wrapper).find('form').exists()).toBe(true)
  })

  it('draws Previous and Next as links after the finding\'s place, and the end with nowhere to go as a disabled button in their place', async () => {
    const { wrapper } = await page()

    expect(pagerLinks(wrapper).map(link => [link.text(), link.classes().includes('underline')])).toEqual([['Previous', true], ['Next', true]])
    expect(wrapper.get('nav[aria-label="Findings in the queue"]').text()).toBe('2 of 3PreviousNext')
  })

  it('shows what each lens voted, with its mark and its reasoning, and says the coverage, the related code and the proof', async () => {
    const { wrapper } = await page()

    expect(votes(wrapper).map(vote => vote.text())).toEqual([
      'reachability keeps itIt comes from the request.',
      'impact keeps itA crafted name changes the statement.',
      'defenses rejects itSomething escapes it.',
    ])
    expect(votes(wrapper).map(vote => vote.getComponent(VoteMark).props('kind'))).toEqual(['keep', 'keep', 'reject'])
    expect(fact(wrapper, 'Tests').text()).toBe('the cited line: partial')
    expect(fact(wrapper, 'Related code').text()).toContain('src/db/client.ts:10-24, the definition of query')
    expect(fact(wrapper, 'Related code').text()).toContain('(read at 0c41d7e, the merge base)')
  })

  it('reads the related code from the page\'s own fields, with no second request', async () => {
    const { wrapper } = await page()

    expect(fact(wrapper, 'Related code').text()).toContain('(read at 0c41d7e, the merge base)')
    expect(fake.requests.map(request => `${request.method} ${new URL(request.url).pathname}`).filter(request => request.includes('/runs/'))).toEqual([])
  })

  it('says once, in place of the reasoning, what a public view withheld', async () => {
    fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, run: { number: 4, view: 'public', failOn: 'high' }, votes: found.occurrence.votes.map(({ reasoning: _, ...vote }) => vote) } } })

    const { wrapper } = await page()

    expect(wrapper.text().match(/the public view withheld reasoning and the finder's discarded findings/g)).toHaveLength(1)
    expect(votes(wrapper).map(vote => vote.text())).toEqual(['reachability keeps it', 'impact keeps it', 'defenses rejects it'])
  })

  it('says when the quoted code is not in the evidence', async () => {
    fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, quoteMatched: false } } })

    const { wrapper } = await page()

    expect(wrapper.text()).toContain('the quoted code is not in these lines')
    expect(wrapper.text()).not.toContain('the quoted code is in these lines')
  })

  it('puts the cited line\'s coverage beside the absent vote of best-practices', async () => {
    fake.answer(get, { body: { ...found, profile: 'best-practices', occurrence: { ...found.occurrence, testCoverage: 'zero', votes: [{ lens: 'asked', keep: true, reasoning: 'Yes.' }, { lens: 'absent', keep: true, reasoning: 'No test covers it.' }] } } })

    const { wrapper } = await page()

    expect(votes(wrapper).map(vote => vote.text())).toEqual(['asked keeps itYes.', 'absent keeps itNo test covers it. · the cited line: zero'])
  })

  it('draws a claim, a path, a note and a lens that hold a hidden character as the text they are', async () => {
    const hidden = String.fromCharCode(0x202E)
    fake.answer(get, { body: { ...found, history: [{ ...found.history[0]!, file: `src/a${hidden}.ts` }], occurrence: { ...found.occurrence, summary: `Claim${hidden}`, evidence: `+code${hidden}`, evidenceRow: 0, votes: [{ lens: `lens${hidden}`, keep: true }] }, decisions: [decision({ note: `Note${hidden}` })] } })

    const { wrapper } = await page()

    expect(wrapper.text()).toContain('src/a<U+202E>.ts:88')
    expect(wrapper.text()).toContain('Claim<U+202E>')
    expect(wrapper.text()).toContain('+code<U+202E>')
    expect(wrapper.text()).toContain('Note<U+202E>')
    expect(wrapper.text()).toContain('lens<U+202E>')
    expect(wrapper.text()).not.toContain(hidden)
  })

  it('draws a coverage state it does not know as the text it is', async () => {
    fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, testCoverage: `later${String.fromCharCode(0x202E)}` } } })

    const { wrapper } = await page()

    expect(wrapper.text()).toContain('the cited line: later<U+202E>')
  })

  describe('the pager', () => {
    it('stands on a line that leads back to the queue it came from, with its filter and its sort, and says which finding this is', async () => {
      const { wrapper } = await page(`${route}?q=file%3Asrc&sort=file`)

      const back = wrapper.findAll('a').find(link => link.text() === 'Findings')!
      expect(back.attributes('href')).toBe('/projects/example-project/findings?q=file:src&sort=file')
      expect(back.element.compareDocumentPosition(wrapper.get('h1').element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      expect(back.element.parentElement!.contains(wrapper.get('nav[aria-label="Findings in the queue"]').element)).toBe(true)
    })

    it('shows Previous and Next with the finding\'s place in the list between them, and links each to its neighbour', async () => {
      const { wrapper } = await page()

      expect(wrapper.get('nav[aria-label="Findings in the queue"]').text()).toBe('2 of 3PreviousNext')
      const [previous, next] = pagerLinks(wrapper)
      expect(previous!.attributes('href')).toBe('/projects/example-project/findings/5')
      expect(previous!.attributes('rel')).toBe('prev')
      expect(next!.attributes('href')).toBe('/projects/example-project/findings/9')
      expect(next!.attributes('rel')).toBe('next')
    })

    it('asks the platform for the neighbours in the filter the address carries and in its sort, which is by file when it names none', async () => {
      await page()
      await page(`${route}?q=file%3Asrc&sort=file`)

      const [plain, carried] = fake.made(get).map(request => new URL(request.url).searchParams)
      expect([plain!.get('q'), plain!.get('sort')]).toEqual([null, 'file'])
      expect([carried!.get('q'), carried!.get('sort')]).toEqual(['file:src', 'file'])
    })

    it('carries the filter and the sort on to the neighbours, so that the walk goes on in the same list', async () => {
      const { wrapper } = await page(`${route}?q=file%3Asrc&sort=file`)

      const [previous, next] = pagerLinks(wrapper)
      expect(previous!.attributes('href')).toBe('/projects/example-project/findings/5?q=file:src&sort=file')
      expect(next!.attributes('href')).toBe('/projects/example-project/findings/9?q=file:src&sort=file')
    })

    it('draws Previous disabled at the start of the list and Next disabled at its end, and counts 1 of <t> and <t> of <t>', async () => {
      fake.answer(get, { body: { ...found, neighbours: { next: 9, position: 1, total: 12 } } })
      const first = await page()
      expect(first.wrapper.get('nav').text()).toBe('1 of 12PreviousNext')
      expect(pagerButtons(first.wrapper).map(button => [button.text(), button.element.localName, button.attributes('disabled') !== undefined])).toEqual([['Previous', 'button', true], ['Next', 'a', false]])
      first.wrapper.unmount()
      mounted = undefined

      fake.answer(get, { body: { ...found, neighbours: { previous: 5, position: 12, total: 12 } } })
      const last = await page()
      expect(last.wrapper.get('nav').text()).toBe('12 of 12PreviousNext')
      expect(pagerButtons(last.wrapper).map(button => [button.text(), button.element.localName, button.attributes('disabled') !== undefined])).toEqual([['Previous', 'a', false], ['Next', 'button', true]])
    })

    it('draws both disabled for a finding that is alone in its list, where the links would be', async () => {
      fake.answer(get, { body: { ...found, neighbours: { position: 1, total: 1 } } })

      const { wrapper } = await page()

      expect(pagerButtons(wrapper).map(button => [button.text(), button.attributes('disabled') !== undefined])).toEqual([['Previous', true], ['Next', true]])
      expect(pagerButtons(wrapper).map(button => button.attributes('data-variant'))).toEqual(['link', 'link'])
      expect(pagerLinks(wrapper)).toHaveLength(0)
    })

    it('says <t> in the list when the filter no longer lists the finding, and still has the neighbours it reads', async () => {
      fake.answer(get, { body: { ...found, neighbours: { previous: 5, next: 9, total: 2 } } })

      const { wrapper } = await page()

      expect(wrapper.get('nav').text()).toBe('2 in the listPreviousNext')
      expect(pagerLinks(wrapper)).toHaveLength(2)
    })

    it('counts in groups of three digits', async () => {
      fake.answer(get, { body: { ...found, neighbours: { next: 9, position: 1, total: 1204 } } })

      const { wrapper } = await page()

      expect(wrapper.get('nav').text()).toBe('1 of 1,204PreviousNext')
    })

    it('goes to the next finding with the carried address, and shows it once it is read', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: { ...found, number: 9, neighbours: { previous: 7, position: 3, total: 3 }, occurrence: { ...found.occurrence, summary: 'The ninth.' } } })
      const { wrapper, router } = await page(`${route}?q=file%3Asrc`)

      await pagerLinks(wrapper)[1]!.trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/projects/example-project/findings/9?q=file:src')
      expect(wrapper.get('h1').text()).toBe('The ninth.')
      expect(wrapper.get('nav').text()).toBe('3 of 3PreviousNext')
      expect(new URL(fake.made('GET /v1/projects/example-project/findings/9')[0]!.url).searchParams.get('q')).toBe('file:src')
    })

    it('moves the focus to Previous when Next, which was pressed, reaches the last finding and is disabled', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: { ...found, number: 9, neighbours: { previous: 7, position: 3, total: 3 } } })
      const { wrapper } = await page()
      const nextLink = pagerLinks(wrapper)[1]!
      ;(nextLink.element as HTMLElement).focus()

      await nextLink.trigger('click')
      await flushPromises()

      expect(pagerLinks(wrapper)).toHaveLength(1)
      expect(pagerButtons(wrapper)[1]!.attributes('disabled')).toBeDefined()
      expect(document.activeElement).toBe(pagerLinks(wrapper)[0]!.element)
    })

    it('moves the focus to Next when Previous, which was pressed, reaches the first finding and is disabled', async () => {
      fake.answer('GET /v1/projects/example-project/findings/5', { body: { ...found, number: 5, neighbours: { next: 7, position: 1, total: 3 } } })
      const { wrapper } = await page()
      const previousLink = pagerLinks(wrapper)[0]!
      ;(previousLink.element as HTMLElement).focus()

      await previousLink.trigger('click')
      await flushPromises()

      expect(pagerButtons(wrapper)[0]!.attributes('disabled')).toBeDefined()
      expect(document.activeElement).toBe(pagerLinks(wrapper)[0]!.element)
      expect(pagerLinks(wrapper)[0]!.attributes('rel')).toBe('next')
    })

    it('moves the focus to the page\'s heading when the finding reached has no neighbour at all', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: { ...found, number: 9, neighbours: { position: 1, total: 1 } } })
      const { wrapper } = await page()
      const nextLink = pagerLinks(wrapper)[1]!
      ;(nextLink.element as HTMLElement).focus()

      await nextLink.trigger('click')
      await flushPromises()

      expect(pagerLinks(wrapper)).toHaveLength(0)
      expect(document.activeElement).toBe(wrapper.get('h1').element)
    })
  })

  describe('the triage', () => {
    it('has the form under the claim and the acts under the facts, for a triager', async () => {
      const { wrapper } = await page()

      expect(claim(wrapper).findAll('input[type="radio"]')).toHaveLength(3)
      expect(claim(wrapper).get('button[data-action="record"]').text()).toBe('Record the judgement')
      expect(acts(wrapper)).toEqual(['Resolve', 'Suppress'])
    })

    it('tells a viewer which roles can triage, and draws no button that decides', async () => {
      useSession().me.value = person('viewer', ['findings.read'])

      const { wrapper } = await page()

      expect(claim(wrapper).text()).toContain('Your role, viewer, cannot triage: a triager or an admin can.')
      expect(wrapper.findAll('button[data-action]')).toEqual([])
      expect(wrapper.find('form').exists()).toBe(false)
      expect(wrapper.find('[data-acts]').exists()).toBe(false)
    })

    it('records a judgement, and shows it under the claim, in the decisions and the pager once the page is read again', async () => {
      fake.answer(post, { status: 201, body: decision({}) })
      const { wrapper } = await page()
      let reads = 0
      fake.answer(get, () => {
        reads += 1
        return { body: { ...found, judgement: { value: 'true' }, decisions: [decision({})], neighbours: { previous: 5, next: 9, total: 2 } } }
      })

      await judgeTrue(wrapper)

      expect(await fake.made(post)[0]!.json()).toMatchObject({ axis: 'judgement', value: 'true', run: 4 })
      expect(reads).toBe(1)
      expect(claim(wrapper).get('[data-verdict]').text()).toContain('True')
      expect(fact(wrapper, 'Decisions').text()).toMatch(/^true · Tess · /)
      expect(wrapper.get('nav').text()).toBe('2 in the listPreviousNext')
      expect(toast).toHaveBeenLastCalledWith('Recorded: true.', expect.objectContaining({ action: expect.objectContaining({ label: 'Undo' }) }))
    })

    it('reads the bar\'s count again after a decision, and says the lifecycle it made', async () => {
      fake.answer(post, { status: 201, body: decision({ axis: 'lifecycle', value: 'resolved' }) })
      const { wrapper } = await page()
      fake.answer(get, { body: { ...found, lifecycle: 'resolved', decisions: [decision({ axis: 'lifecycle', value: 'resolved' })] } })

      await act(wrapper, 'resolve')
      await flushPromises()

      expect(fake.made('GET /v1/projects')).toHaveLength(1)
      expect(fact(wrapper, 'Status').text()).toBe('resolved')
      expect(acts(wrapper)).toEqual(['Reopen', 'Suppress'])
    })

    it('keeps the form after a conflict, shows the other person\'s decision behind it and, after Cancel, in its place', async () => {
      const winner = decision({ id: 'winner', value: 'false', reason: 'wrong-claim', decider: { name: 'Ada' } })
      fake.answer(post, { status: 409, body: { type: 'about:blank', title: 'Someone decided this finding.', status: 409, code: 'decision.conflict', current: winner } })
      const { wrapper } = await page()
      fake.answer(get, { body: { ...found, judgement: { value: 'false', reason: 'wrong-claim' }, decisions: [winner] } })

      await judgeTrue(wrapper)

      expect(toast).not.toHaveBeenCalled()
      expect(claim(wrapper).get('form [role="alert"]').text()).toContain('Decided meanwhile: false: wrong claim, by Ada.')
      expect(wrapper.get<HTMLInputElement>('input[type="radio"][value="true"]').element.checked).toBe(true)
      expect(fact(wrapper, 'Decisions').text()).toContain('false: wrong claim · Ada')

      await act(wrapper, 'cancel')
      await flushPromises()

      expect(claim(wrapper).get('[data-verdict]').text()).toContain('False: wrong claim')
      expect(fake.made(post)).toHaveLength(1)
    })

    it('reads the finding again after a conflict that names no decision, and names the one it brings', async () => {
      const winner = decision({ id: 'winner', value: 'false', reason: 'wrong-claim', decider: { name: 'Ada' } })
      fake.answer(post, problem(409, 'decision.conflict', 'Someone decided this finding.'))
      const { wrapper } = await page()
      fake.answer(get, { body: { ...found, judgement: { value: 'false', reason: 'wrong-claim' }, decisions: [winner] } })

      await judgeTrue(wrapper)

      expect(fake.made(get)).toHaveLength(2)
      expect(claim(wrapper).get('form [role="alert"]').text()).toContain('Decided meanwhile: false: wrong claim, by Ada.')
    })

    it('records a false judgement with its reason from the form, with no dialog', async () => {
      fake.answer(post, { status: 201, body: decision({ value: 'false', reason: 'wrong-claim' }) })
      const { wrapper } = await page()

      await wrapper.get('input[type="radio"][value="false"]').setValue()
      await flushPromises()
      wrapper.get('[role="radio"]').element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await flushPromises()
      await act(wrapper, 'record')
      await flushPromises()

      expect(await fake.made(post)[0]!.json()).toMatchObject({ axis: 'judgement', value: 'false', reason: 'wrong-claim' })
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    })
  })

  describe('a suppression', () => {
    const suppressed = (extra: Partial<Decision> = {}) => decision({ id: 's', axis: 'suppression', value: 'suppressed', recheck: 'row', expiresAt: '2027-06-09T11:00:00Z', decider: { name: 'Ada Lovelace' }, ...extra })

    it('is suppressed with Suppress under the facts, which asks for its re-check in a dialog and records it, the banner then over the code', async () => {
      fake.answer(post, { status: 201, body: suppressed() })
      const { wrapper } = await page()
      fake.answer(get, { body: { ...found, suppression: { value: 'suppressed' }, decisions: [suppressed()] } })

      await act(wrapper, 'suppress')
      await flushPromises()
      expect(document.body.querySelector('[role="dialog"] h2')!.textContent).toBe('Suppress #7')
      dialogButton('Suppress').click()
      await flushPromises()

      expect(await fake.made(post)[0]!.json()).toMatchObject({ axis: 'suppression', value: 'suppressed', recheck: 'row', run: 4 })
      const banner = wrapper.get('[data-slot="suppressed-banner"]')
      expect(banner.text()).toContain('Suppressed by Ada Lovelace until 2027-06-09.')
      expect(banner.text()).toContain('Lift the suppression')
      expect(follows(banner, wrapper.get('[data-sheet]'))).toBe(true)
      expect(acts(wrapper)).not.toContain('Suppress')
      expect(fact(wrapper, 'Decisions').text()).toMatch(/^Suppressed by Ada Lovelace · until 2027-06-09 · re-check when its row changes · /)
      expect(toast).toHaveBeenLastCalledWith('Recorded: suppressed.', expect.not.objectContaining({ action: expect.anything() }))
    })

    it('says in the decisions who lifted it, a rule included, and when its days ran out', async () => {
      const lifted = decision({ id: 'l', axis: 'suppression', value: 'none', deciderType: 'rule', recheck: 'file', run: 20, decider: { name: '' }, createdAt: '2026-12-06T12:00:00Z' })
      fake.answer(get, { body: { ...found, suppression: { value: 'none' }, decisions: [suppressed({ supersededBy: 'l' }), lifted] } })
      const { wrapper } = await page()

      expect(fact(wrapper, 'Decisions').findAll('li').map(li => li.text().replace(/ · [^·]*$/, ''))).toEqual([
        'Suppression lifted by the rule: its file changed in run #20',
        'Suppressed by Ada Lovelace · until 2027-06-09 · re-check when its row changes',
      ])

      fake.answer(get, { body: { ...found, suppression: { value: 'none', expired: { on: '2026-12-01T11:00:00Z' } }, decisions: [suppressed({ expiresAt: '2026-12-01T11:00:00Z' })] } })
      const again = await page()
      expect(fact(again.wrapper, 'Decisions').findAll('li')[0]!.text()).toBe('Suppression expired on 2026-12-01')
    })

    it('is lifted at once with Lift the suppression, which follows the decision that holds it', async () => {
      fake.answer(get, { body: { ...found, suppression: { value: 'suppressed' }, decisions: [suppressed()] } })
      fake.answer(post, { status: 201, body: decision({ id: 'l', axis: 'suppression', value: 'none', supersedes: 's' }) })
      const { wrapper } = await page()

      await wrapper.get('[data-slot="suppressed-banner"] button[data-action="lift"]').trigger('click')
      await flushPromises()

      expect(await fake.made(post)[0]!.json()).toMatchObject({ axis: 'suppression', value: 'none', follows: 's' })
      expect(toast).toHaveBeenLastCalledWith('Recorded: suppression lifted.', expect.anything())
    })
  })

  describe('its identity', () => {
    const proposalId = '6f1a2b3c-0000-4000-8000-000000000007'
    const proposals = 'GET /v1/projects/example-project/findings/7/proposals'
    const confirm = `POST /v1/projects/example-project/findings/7/proposals/${proposalId}/confirm`
    const split = `POST /v1/projects/example-project/findings/7/proposals/${proposalId}/split`
    const side = (number: number, lastRun: number) => ({ number, file: 'src/db/query.ts', line: 88, summary: `The claim of #${number}.`, lastRun, evidence: ` export function runQuery(params) {\n+  const text = ${number}` })
    const proposal: components['schemas']['Proposal'] = {
      id: proposalId,
      finding: side(7, 4),
      candidate: side(3, 3),
      profile: 'security',
      category: 'injection',
      function: 'runQuery',
      state: 'pending',
      run: 4,
    }
    const waiting = { ...found, proposal: { id: proposalId, other: 3, role: 'new' as const } }
    const merged = { ...found, mergedInto: { number: 3, by: { name: 'Ada Lovelace' }, at: new Date(2026, 11, 12, 10, 30).toISOString() } }

    beforeEach(() => {
      fake.answer(proposals, { body: { proposals: [proposal] } })
    })

    it('says of its identity that it is possibly the same as another finding while a proposal waits, whichever side it is, and links it', async () => {
      fake.answer(get, { body: waiting })
      const { wrapper } = await page()
      expect(fact(wrapper, 'Identity').text()).toBe('possibly the same as #3')
      expect(fact(wrapper, 'Identity').get('a').attributes('href')).toBe('/projects/example-project/findings/3')
      wrapper.unmount()

      fake.answer(get, { body: { ...found, proposal: { id: proposalId, other: 9, role: 'candidate' } } })
      const { wrapper: older } = await page()
      expect(fact(older, 'Identity').text()).toBe('possibly the same as #9')
    })

    it('says of its identity which findings were merged into it, each a link to it', async () => {
      fake.answer(get, { body: { ...found, aliases: [8, 9] } })
      const { wrapper } = await page()

      expect(fact(wrapper, 'Identity').text()).toBe('exact, with #8 and #9 merged')
      expect(fact(wrapper, 'Identity').findAll('a').map(link => link.attributes('href'))).toEqual(['/projects/example-project/findings/8', '/projects/example-project/findings/9'])
    })

    it('draws the proposal card above the code, and no card for a finding no proposal waits for', async () => {
      const { wrapper: alone } = await page()
      expect(alone.findAll('h2').map(heading => heading.text())).not.toContain('Possibly the same finding')
      expect(fake.made(proposals)).toHaveLength(0)
      alone.unmount()

      fake.answer(get, { body: waiting })
      const { wrapper } = await page()

      expect(fake.made(proposals)).toHaveLength(1)
      expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual(['Possibly the same finding', 'reachability keeps it', 'impact keeps it', 'defenses rejects it', 'What is known of it', 'Its history'])
      expect(follows(card(wrapper, 'Possibly the same finding'), wrapper.get('h1'))).toBe(true)
      expect(card(wrapper, 'Possibly the same finding').text()).toContain('This finding may be #3 after an edit')
    })

    it('tells a viewer which roles can answer, and draws neither button', async () => {
      useSession().me.value = person('viewer', ['findings.read'])
      fake.answer(get, { body: waiting })
      const { wrapper } = await page()

      expect(card(wrapper, 'Possibly the same finding').text()).toContain('Your role, viewer, cannot confirm or split: a triager or an admin can.')
      expect(card(wrapper, 'Possibly the same finding').findAll('button')).toEqual([])
    })

    it('reads the finding again after a confirm, and draws the banner of the alias it made, with the focus on its heading', async () => {
      fake.answer(get, { body: waiting })
      fake.answer(confirm, { body: { ...proposal, state: 'confirmed' } })
      const { wrapper } = await page()
      fake.answer(get, { body: merged })

      await card(wrapper, 'Possibly the same finding').get('button[data-action="confirm"]').trigger('click')
      await flushPromises()
      alertButton('Make them one').click()
      await flushPromises()

      expect(fake.made(get)).toHaveLength(2)
      expect(toast).toHaveBeenLastCalledWith('#7 merged into #3.', expect.anything())
      expect(wrapper.findAll('h2').map(heading => heading.text())).not.toContain('Possibly the same finding')
      expect(wrapper.get('[data-slot="merged-banner"]').text()).toContain('Merged into #3 by Ada Lovelace on 2026-12-12.')
      expect(document.activeElement).toBe(wrapper.get('h1').element)
    })

    it('reads the finding again after a split, which leaves two findings and no card', async () => {
      fake.answer(get, { body: waiting })
      fake.answer(split, { body: { ...proposal, state: 'split' } })
      const { wrapper } = await page()
      fake.answer(get, { body: found })

      await card(wrapper, 'Possibly the same finding').get('button[data-action="split"]').trigger('click')
      await flushPromises()

      expect(fake.made(get)).toHaveLength(2)
      expect(toast).toHaveBeenLastCalledWith('#7 and #3 kept apart.', expect.anything())
      expect(wrapper.findAll('h2').map(heading => heading.text())).not.toContain('Possibly the same finding')
      expect(wrapper.find('[data-slot="merged-banner"]').exists()).toBe(false)
      expect(document.activeElement).toBe(wrapper.get('h1').element)
    })

    describe('an alias', () => {
      beforeEach(() => {
        fake.answer(get, { body: merged })
      })

      it('says over the code which finding answers for it, who made it so and when, and leads to that finding with the filter it was walked in', async () => {
        const { wrapper } = await page(`${route}?q=status%3Aall&sort=file`)

        const banner = wrapper.get('[data-slot="merged-banner"]')
        expect(banner.text()).toBe('Merged into #3 by Ada Lovelace on 2026-12-12.Open #3')
        const link = banner.get('a')
        expect(link.text()).toBe('Open #3')
        expect(new URL(link.attributes('href')!, 'https://example.com').pathname).toBe('/projects/example-project/findings/3')
        expect(new URL(link.attributes('href')!, 'https://example.com').searchParams.get('q')).toBe('status:all')
        expect(follows(banner, wrapper.get('[data-sheet]'))).toBe(true)
      })

      it('draws a name that holds a hidden character as the text it is', async () => {
        fake.answer(get, { body: { ...merged, mergedInto: { ...merged.mergedInto, by: { name: `Ada${String.fromCharCode(0x202E)}` } } } })
        const { wrapper } = await page()

        expect(wrapper.get('[data-slot="merged-banner"]').text()).toContain('Merged into #3 by Ada<U+202E> on 2026-12-12.')
      })

      it('keeps the record it has, the judgement and the lifecycle, and draws no button that decides, nor the line that says a role cannot', async () => {
        const { wrapper } = await page()
        expect(claim(wrapper).get('[data-verdict]').text()).toBe('Undecided')
        expect(fact(wrapper, 'Status').text()).toBe('open')
        expect(wrapper.findAll('button[data-action]')).toEqual([])
        expect(wrapper.text()).not.toContain('Your role')
        wrapper.unmount()

        useSession().me.value = person('viewer', ['findings.read'])
        const { wrapper: viewer } = await page()
        expect(viewer.text()).not.toContain('Your role')
      })

      it('draws no card for a proposal, which an alias has none that waits', async () => {
        const { wrapper } = await page()

        expect(wrapper.findAll('h2').map(heading => heading.text())).not.toContain('Possibly the same finding')
      })
    })

    it('shows a decision refused for a finding that was merged since the page loaded as it shows any refusal: a toast of the problem\'s title', async () => {
      fake.answer(post, problem(409, 'finding.merged', 'This finding was merged into another; record the decision on that one.'))
      const { wrapper } = await page()

      await judgeTrue(wrapper)

      expect(toast).toHaveBeenLastCalledWith('This finding was merged into another; record the decision on that one.', expect.anything())
      expect(toast).not.toHaveBeenCalledWith('Recorded: true.', expect.anything())
    })

    it('reads the finding again after that refusal, so that the banner that leads to the finding that answers for it replaces the buttons', async () => {
      fake.answer(post, problem(409, 'finding.merged', 'This finding was merged into another; record the decision on that one.'))
      const { wrapper } = await page()
      expect(fake.made(get)).toHaveLength(1)
      expect(wrapper.find('[data-slot="merged-banner"]').exists()).toBe(false)
      fake.answer(get, { body: merged })

      await judgeTrue(wrapper)

      expect(fake.made(get)).toHaveLength(2)
      expect(wrapper.get('[data-slot="merged-banner"]').text()).toContain('Merged into #3 by Ada Lovelace on 2026-12-12.')
      expect(wrapper.findAll('a').some(link => link.text() === 'Open #3')).toBe(true)
      expect(wrapper.findAll('button[data-action]')).toEqual([])
    })
  })

  describe('history and decisions', () => {
    it('says each run, the newest first, and the finding\'s decisions', async () => {
      fake.answer(get, { body: { ...found, decisions: [decision({ id: 'newer', createdAt: '2026-12-05T11:00:00Z', batch: { id: 'b', size: 10 } }), decision({ id: 'older', axis: 'lifecycle', value: 'resolved', createdAt: '2026-12-03T11:00:00Z', decider: { name: 'Ada' } })] } })

      const { wrapper } = await page()

      expect(card(wrapper, 'Its history').findAll('li').map(li => li.text())).toEqual(['#4 found', '#3 not seen (src/db/query.ts reviewed whole)', '#2 found'])
      expect(card(wrapper, 'Its history').text()).toContain('3 runs')
      expect(fact(wrapper, 'Decisions').findAll('li').map(li => li.text())).toEqual([expect.stringMatching(/^true · Tess · .+ · in a batch of 10$/), expect.stringMatching(/^resolved · Ada · /)])
    })

    it('says a finding a rule resolved, and one it reopened, as the rule did it, with the runs and the file the decision kept', async () => {
      const resolved = decision({
        id: 'resolved',
        axis: 'lifecycle',
        value: 'resolved',
        deciderType: 'rule',
        decider: { name: '' },
        createdAt: '2026-12-05T10:00:00Z',
        supersededBy: 'reopened',
        after: 3,
        branch: 'main',
        absences: [{ run: 5, file: 'src/db/query.ts' }, { run: 6, file: 'src/db/query.ts' }, { run: 7, file: 'src/db/query.ts' }],
      })
      const reopened = decision({ id: 'reopened', axis: 'lifecycle', value: 'open', deciderType: 'rule', decider: { name: '' }, createdAt: '2026-12-05T11:00:00Z', supersedes: 'resolved', foundIn: 9 })
      fake.answer(get, { body: { ...found, lifecycle: 'resolved', decisions: [resolved] } })
      const { wrapper } = await page()

      expect(fact(wrapper, 'Decisions').findAll('li').map(li => li.text().replace(/ · [^·]*$/, ''))).toEqual([
        'Resolved by the rule after 3 complete runs on main: not seen in runs #5, #6 and #7 (src/db/query.ts reviewed whole)',
      ])
      expect(acts(wrapper)).toContain('Reopen')
      wrapper.unmount()

      fake.answer(get, { body: { ...found, decisions: [resolved, reopened] } })
      const { wrapper: again } = await page()
      expect(fact(again, 'Decisions').findAll('li').map(li => li.text().replace(/ · [^·]*$/, ''))).toEqual([
        'Reopened by the rule: found again in run #9',
        'Resolved by the rule after 3 complete runs on main: not seen in runs #5, #6 and #7 (src/db/query.ts reviewed whole)',
      ])
    })

    it('says None yet. for a finding nobody decided', async () => {
      const { wrapper } = await page()

      expect(fact(wrapper, 'Decisions').text()).toBe('None yet.')
    })
  })

  describe('a finding nothing can be decided on', () => {
    const suppressed = { ...found, suppression: { value: 'suppressed' as const }, decisions: [decision({ id: 's', axis: 'suppression', value: 'suppressed', recheck: 'row' })] }
    const archive = () => {
      useProjects().list.value = [{ slug: 'example-project', name: 'Example', repository: 'https://code.example.com/example/project', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z', archivedAt: '2026-12-02T09:00:00Z', archivedBy: { name: 'Ada' } }]
    }
    const merged = { mergedInto: { number: 3, by: { name: 'Ada' }, at: '2026-12-02T09:00:00Z' } }

    it.each([
      ['an archived project', 'a triager', archive, {}, triager],
      ['an archived project', 'a viewer', archive, {}, person('viewer', ['findings.read'])],
      ['a finding merged into another', 'a triager', () => undefined, merged, triager],
      ['a finding merged into another', 'a viewer', () => undefined, merged, person('viewer', ['findings.read'])],
    ])('offers on %s, to %s, no form, no acts, no lifting of its suppression and no word of a role', async (_of, _who, prepare, extra, me) => {
      useSession().me.value = me
      prepare()
      fake.answer(get, { body: { ...suppressed, ...extra } })

      const { wrapper } = await page()

      expect(wrapper.find('[data-slot="suppressed-banner"]').exists()).toBe(true)
      expect(wrapper.find('form').exists()).toBe(false)
      expect(wrapper.find('[data-acts]').exists()).toBe(false)
      expect(wrapper.findAll('button[data-action]')).toEqual([])
      expect(wrapper.text()).not.toContain('Your role')
      expect(claim(wrapper).get('[data-verdict]').text()).toBe('Undecided')
    })
  })

  describe('a finding that is not there, or did not load', () => {
    it('says No such finding. and leads back to the findings with the filter it was walked in', async () => {
      fake.answer(get, problem(404, 'finding.not-found', 'No such finding.'))

      const { wrapper } = await page(`${route}?q=file%3Asrc`)

      expect(wrapper.text()).toContain('No such finding.')
      const back = wrapper.findAll('a').find(link => link.text() === 'Back to the findings')!
      expect(back.attributes('href')).toBe('/projects/example-project/findings?q=file:src')
      expect(wrapper.find('h1').exists()).toBe(false)
      expect(wrapper.find('nav').exists()).toBe(false)
    })

    // What a thrown watcher or render leaves: Vue hands it to the app's handler, and warns of it on the console.
    function listening() {
      const thrown = vi.fn()
      const said = [vi.spyOn(console, 'error'), vi.spyOn(console, 'warn')].map(spy => spy.mockImplementation(() => undefined))
      onTestFinished(() => said.forEach(spy => spy.mockRestore()))
      return { thrown, expectNothing: () => [thrown, ...said].forEach(spy => expect(spy).not.toHaveBeenCalled()) }
    }

    it('says No such finding. for one gone to from a finding that was drawn, with nothing thrown', async () => {
      fake.answer('GET /v1/projects/example-project/findings/999', problem(404, 'finding.not-found', 'No such finding.'))
      const { thrown, expectNothing } = listening()
      const { wrapper, router } = await page(route, thrown)

      await router.push('/projects/example-project/findings/999')
      await flushPromises()

      expect(wrapper.text()).toContain('No such finding.')
      expect(wrapper.find('h1').exists()).toBe(false)
      expectNothing()
    })

    it('says No such finding. when the read that follows a decision finds it gone, with nothing thrown', async () => {
      fake.answer(post, { status: 201, body: decision({}) })
      const { thrown, expectNothing } = listening()
      const { wrapper } = await page(route, thrown)
      fake.answer(get, problem(404, 'finding.not-found', 'No such finding.'))

      await judgeTrue(wrapper)

      expect(fake.made(post)).toHaveLength(1)
      expect(wrapper.text()).toContain('No such finding.')
      expect(wrapper.find('h1').exists()).toBe(false)
      expectNothing()
    })

    it('says what did not load, with a Reload that asks again', async () => {
      fake.answer(get, problem(500, 'internal', 'The platform failed.'))
      const { wrapper } = await page()
      expect(wrapper.text()).toContain('The finding did not load: The platform failed. Reload to try again.')

      fake.answer(get, { body: found })
      await wrapper.findAll('button').find(button => button.text() === 'Reload')!.trigger('click')
      await flushPromises()

      expect(wrapper.find('h1').exists()).toBe(true)
      expect(wrapper.text()).not.toContain('did not load')
    })

    it('words a filter the platform refuses as it words it', async () => {
      fake.answer(get, problem(422, 'filter.unknown', 'The word "project" is not one this queue reads.'))

      const { wrapper } = await page(`${route}?q=project%3Aexample`)

      expect(wrapper.text()).toContain('The finding did not load: The word "project" is not one this queue reads. Reload to try again.')
    })
  })

  describe('the filter line of the address', () => {
    // Built in code, since it cannot be seen in a file: U+FEFF parts no words, so the server reads it as one.
    const mark = String.fromCharCode(0xFEFF)

    it('takes a line of white space alone for none, and keeps one that holds U+FEFF alone, as the queue does', async () => {
      await page(`${route}?q=${encodeURIComponent('  ')}`)
      expect(new URL(fake.made(get)[0]!.url).searchParams.get('q')).toBeNull()
      mounted!.unmount()
      mounted = undefined

      await page(`${route}?q=${encodeURIComponent(mark)}`)
      expect(new URL(fake.made(get)[1]!.url).searchParams.get('q')).toBe(mark)
    })
  })

  describe('a page reused from one finding to the next', () => {
    const other = '/projects/example-project/findings/9'
    const next = { ...found, number: 9, occurrence: { ...found.occurrence, summary: 'The ninth.' } }

    it('keeps the last finding drawn while the next loads, its form and its acts inert, then draws the next', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: next })
      const { wrapper, router } = await page()
      const held = holding('GET /v1/projects/example-project/findings/9')

      await router.push(other)
      await flushPromises()
      expect(wrapper.get('h1').text()).toBe('The query text is built from the request.')
      expect(wrapper.get('form').element.closest('[inert]')).not.toBeNull()
      expect(wrapper.get('[data-acts]').element.closest('[inert]')).not.toBeNull()

      held.release()
      await flushPromises()
      expect(wrapper.get('h1').text()).toBe('The ninth.')
      expect(wrapper.get('form').element.closest('[inert]')).toBeNull()
      expect(wrapper.get('[data-acts]').element.closest('[inert]')).toBeNull()
    })

    it('names the finding drawn in its header, not the one the address names, while the last stays drawn', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: next })
      const { wrapper, router } = await page()
      expect(wrapper.get('[data-here]').text()).toBe('#7')
      const held = holding('GET /v1/projects/example-project/findings/9')

      await router.push(other)
      await flushPromises()
      expect(wrapper.get('h1').text()).toBe('The query text is built from the request.')
      expect(wrapper.get('[data-here]').text()).toBe('#7')

      held.release()
      await flushPromises()
      expect(wrapper.get('[data-here]').text()).toBe('#9')
    })

    it('names the finding drawn while a failed load of the next one shows its notice beside it', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', problem(500, 'internal', 'The platform failed.'))
      const { wrapper, router } = await page()

      await router.push(other)
      await flushPromises()

      expect(wrapper.text()).toContain('The finding did not load')
      expect(wrapper.get('h1').text()).toBe('The query text is built from the request.')
      expect(wrapper.get('[data-here]').text()).toBe('#7')
    })

    it('says in the polite region which finding is drawn and where it stands, when Next or Previous draws another, and not on the first load', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: { ...next, neighbours: { previous: 7, position: 3, total: 3 } } })
      fake.answer('GET /v1/projects/example-project/findings/5', { body: { ...next, number: 5, neighbours: { next: 7, total: 12 } } })
      fake.answer('GET /v1/projects/example-project/findings/4', { body: { ...next, number: 4, neighbours: undefined } })
      const { router } = await page()
      expect(useAnnouncer().message.value).toBe('')

      await router.push(other)
      await flushPromises()
      expect(useAnnouncer().message.value).toBe('Finding #9, 3 of 3.')

      await router.push('/projects/example-project/findings/5')
      await flushPromises()
      expect(useAnnouncer().message.value).toBe('Finding #5, 12 in the list.')

      await router.push('/projects/example-project/findings/4')
      await flushPromises()
      expect(useAnnouncer().message.value).toBe('Finding #4.')
    })

    it('says nothing when only the filter in the address changes, or while the next finding loads, and never the claim', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: next })
      const { router } = await page()
      const held = holding('GET /v1/projects/example-project/findings/9')

      await router.push(`${route}?q=file%3Asrc`)
      await flushPromises()
      await router.push(`${other}`)
      await flushPromises()
      expect(useAnnouncer().message.value).toBe('')

      held.release()
      await flushPromises()
      expect(useAnnouncer().message.value).not.toContain('The ninth.')
    })

    it('forgets the toast\'s Undo, the open dialog and the recording of the finding that was left', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: next })
      fake.answer(post, { status: 201, body: decision({}) })
      const { wrapper, router } = await page()
      await judgeTrue(wrapper)
      await act(wrapper, 'suppress')
      await flushPromises()
      expect(document.body.querySelector('[role="dialog"]')).not.toBeNull()

      await router.push(other)
      await flushPromises()

      expect(toast.dismiss).toHaveBeenCalled()
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
      expect(wrapper.findAll('button[data-action]').every(button => button.attributes('aria-busy') === undefined)).toBe(true)
      expect(wrapper.find('[data-verdict]').exists()).toBe(false)
    })

    it('drops the answer to a decision made on the finding that was left: no toast, no read, no change of the new one', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: next })
      fake.answer(post, { status: 201, body: decision({}) })
      const { wrapper, router } = await page()
      const held = holding(post)
      await judgeTrue(wrapper)
      await router.push(other)
      await flushPromises()
      const reads = fake.made(get).length

      held.release()
      await flushPromises()

      expect(toast).not.toHaveBeenCalled()
      expect(fake.made(get)).toHaveLength(reads)
      expect(wrapper.find('[data-verdict]').exists()).toBe(false)
    })

    it('drops a decision answered while the next finding is still loading: no toast, no Undo, no read, and the counts read again', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: next })
      fake.answer(post, { status: 201, body: decision({}) })
      const { wrapper, router } = await page()
      const held = holding(post, 'GET /v1/projects/example-project/findings/9')
      await judgeTrue(wrapper)
      await router.push(other)
      await flushPromises()
      const counts = fake.made('GET /v1/projects').length

      held.release(post)
      await flushPromises()

      expect(toast).not.toHaveBeenCalled()
      expect(fake.made(get)).toHaveLength(1)
      expect(fake.made('GET /v1/projects').length).toBeGreaterThan(counts)
      held.release()
      await flushPromises()
      expect(wrapper.get('h1').text()).toBe('The ninth.')
      expect(fake.made(post)).toHaveLength(1)
    })

    it('sends no Undo of a finding that was left, whether the next one is drawn or still loading', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: next })
      fake.answer(post, { status: 201, body: decision({}) })
      const { wrapper, router } = await page()
      await judgeTrue(wrapper)
      const undo = (vi.mocked(toast).mock.calls.at(-1)![1] as { action: { onClick: () => void } }).action
      const held = holding('GET /v1/projects/example-project/findings/9')

      await router.push(other)
      await flushPromises()
      undo.onClick()
      await flushPromises()
      expect(fake.made(post)).toHaveLength(1)

      held.release()
      await flushPromises()
      undo.onClick()
      await flushPromises()
      expect(fake.made(post)).toHaveLength(1)
    })

    describe('leaving the page', () => {
      it.each(['/projects/example-project/findings', '/projects/example-project/findings?q=file%3Asrc', '/'])('dismisses the Undo of its decision when the person goes to %s, and sends nothing', async (to) => {
        fake.answer(post, { status: 201, body: decision({}) })
        const { wrapper, router } = await pageInApp()
        await judgeTrue(wrapper)
        expect(standingUndos()).toHaveLength(1)

        await router.push(to)
        await flushPromises()

        expect(standingUndos()).toEqual([])
        expect(fake.made(post)).toHaveLength(1)
      })

      it('says an Undo is not sent while another decision of the finding is still being recorded', async () => {
        fake.answer(post, { status: 201, body: decision({}) })
        const { wrapper } = await pageInApp()
        await judgeTrue(wrapper)
        const undo = (vi.mocked(toast).mock.calls.at(-1)![1] as { action: { onClick: () => void } }).action
        const held = holding(post)
        await act(wrapper, 'resolve')
        await flushPromises()
        vi.mocked(toast).mockClear()

        undo.onClick()
        await flushPromises()

        expect(vi.mocked(toast).mock.calls).toEqual([['Not undone: another decision of this finding is still being recorded.', { classes: { title: 'text-destructive' } }]])
        expect(fake.made(post)).toHaveLength(1)
        held.release()
        await flushPromises()
        expect(fake.made(post)).toHaveLength(2)
      })
    })

    describe.each([
      ['example-project', 'other-project'],
      ['other-project', 'example-project'],
    ])('the page reused from %s\'s finding 7 to %s\'s', (from, to) => {
      const read = (project: string) => `GET /v1/projects/${project}/findings/7`
      const decide = (project: string) => `POST /v1/projects/${project}/findings/7/decisions`

      async function openedWithTheOtherLoading() {
        fake.answer(read('example-project'), { body: found })
        fake.answer(read('other-project'), { body: { ...found, occurrence: { ...found.occurrence, summary: 'The other project\'s finding.' } } })
        fake.answer(decide(from), { status: 201, body: decision({}) })
        const { wrapper, router } = await page(`/projects/${from}/findings/7`)
        return { wrapper, router }
      }

      it('sends nothing from the card of the finding that was left while the new one loads, and nothing that names the new project', async () => {
        const { wrapper, router } = await openedWithTheOtherLoading()
        const held = holding(read(to))
        await router.push(`/projects/${to}/findings/7`)
        await flushPromises()

        expect(wrapper.get('form').element.closest('[inert]')).not.toBeNull()
        await judgeTrue(wrapper)

        expect(fake.made(decide(from))).toHaveLength(0)
        expect(fake.made(decide(to))).toHaveLength(0)
        held.release()
        await flushPromises()
        expect(wrapper.get('h1').text()).toBe(to === 'other-project' ? 'The other project\'s finding.' : 'The query text is built from the request.')
      })

      it('drops a decision held across the change: no toast, none sent to the new project, and the counts read again', async () => {
        const { wrapper, router } = await openedWithTheOtherLoading()
        const held = holding(decide(from), read(to))
        await judgeTrue(wrapper)
        await router.push(`/projects/${to}/findings/7`)
        await flushPromises()
        const counts = fake.made('GET /v1/projects').length

        held.release(decide(from))
        await flushPromises()

        expect(toast).not.toHaveBeenCalled()
        expect(fake.made(decide(from))).toHaveLength(1)
        expect(fake.made(decide(to))).toHaveLength(0)
        expect(fake.made('GET /v1/projects').length).toBeGreaterThan(counts)
        held.release()
        await flushPromises()
        expect(toast).not.toHaveBeenCalled()
      })
    })

    it('closes a dialog left open when the page moves on, sends nothing from it, and puts the focus in the pager, not on the body', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: next })
      const { wrapper, router } = await page()
      await act(wrapper, 'suppress')
      await flushPromises()
      expect(document.body.querySelector('[role="dialog"]')).not.toBeNull()
      const held = holding('GET /v1/projects/example-project/findings/9')

      await router.push(other)
      await flushPromises()

      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
      expect(fake.made(post)).toHaveLength(0)
      await vi.waitFor(() => expect(wrapper.get('nav').element.contains(document.activeElement)).toBe(true))
      held.release()
      await flushPromises()
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    })

    it('drops a decision sent from a dialog just before the page moved on: no toast, no dialog back, no change', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: next })
      fake.answer(post, { status: 201, body: decision({ id: 's', axis: 'suppression', value: 'suppressed', recheck: 'row' }) })
      const { wrapper, router } = await page()
      await act(wrapper, 'suppress')
      await flushPromises()
      const held = holding(post, 'GET /v1/projects/example-project/findings/9')
      dialogButton('Suppress').click()
      await flushPromises()
      await router.push(other)
      await flushPromises()

      held.release(post)
      await flushPromises()

      expect(toast).not.toHaveBeenCalled()
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
      held.release()
      await flushPromises()
      expect(wrapper.get('h1').text()).toBe('The ninth.')
      expect(wrapper.find('[data-slot="suppressed-banner"]').exists()).toBe(false)
    })

    it('shows the finding of another project, and asks that project\'s', async () => {
      fake.answer('GET /v1/projects/other-project/findings/7', { body: { ...found, occurrence: { ...found.occurrence, summary: 'Another project\'s finding.' } } })
      const { wrapper, router } = await page()

      await router.push('/projects/other-project/findings/7')
      await flushPromises()

      expect(wrapper.get('h1').text()).toBe('Another project\'s finding.')
      expect(fake.made('GET /v1/projects/other-project/findings/7')).toHaveLength(1)
    })

    it('leads to the findings of the project that is drawn, not of the one the address names, while the last stays drawn', async () => {
      fake.answer(get, { body: { ...found, aliases: [8] } })
      fake.answer('GET /v1/projects/other-project/findings/7', { body: found })
      const { wrapper, router } = await page()
      const held = holding('GET /v1/projects/other-project/findings/7')

      await router.push('/projects/other-project/findings/7')
      await flushPromises()

      expect(pagerLinks(wrapper).map(link => link.attributes('href'))).toEqual(['/projects/example-project/findings/5', '/projects/example-project/findings/9'])
      expect(fact(wrapper, 'Identity').get('a').attributes('href')).toBe('/projects/example-project/findings/8')
      held.release()
      await flushPromises()
      expect(pagerLinks(wrapper).map(link => link.attributes('href'))).toEqual(['/projects/other-project/findings/5', '/projects/other-project/findings/9'])
    })

    it('reads the finding again when only the filter in the address changes', async () => {
      const { router } = await page()

      await router.push(`${route}?q=file%3Asrc`)
      await flushPromises()

      expect(fake.made(get)).toHaveLength(2)
      expect(toast.dismiss).not.toHaveBeenCalled()
    })
  })
})
