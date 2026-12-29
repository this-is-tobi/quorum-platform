import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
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

async function page(at = route) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects/:project/findings', name: 'queue', component: { render: () => null } },
      { path: '/projects/:project/findings/:finding', name: 'finding', component: FindingPage },
      { path: '/projects/:project/runs/:run', name: 'run', component: { render: () => null } },
    ],
  })
  await router.push(at)
  mounted = mount(FindingPage, { global: { plugins: [router] }, attachTo: document.body })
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
  await Promise.all([import('~/components/SuppressDialog.vue'), import('~/components/WhyFalseDialog.vue'), import('~/components/WhyNotExploitableDialog.vue')])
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
  it('shows the head, the claim as the page\'s heading, where the finding is, and the evidence with the row it cites marked', async () => {
    const { wrapper } = await page()

    expect(wrapper.get('[data-slot="finding-head"]').text()).toBe('security · high · injection · kept by 2 of 3 · rule cwe-89')
    expect(wrapper.text()).toContain('first seen run #2 · in 3 runs · identity: exact')
    expect(wrapper.get('h1').text()).toBe('The query text is built from the request.')
    expect(wrapper.text()).toContain('src/db/query.ts:88 · in runQuery (cited at line 86, moved to its quote)')
    expect(wrapper.get('[data-here]').text()).toBe('#7')
    expect(wrapper.findAll('[aria-label="Evidence"] li').map(li => li.text())).toEqual(['87 export function runQuery(params) {', '▸88+  const text = params.name', '89   return db.query(text)'])
    expect(wrapper.get('[aria-current="location"]').text()).toContain('const text = params.name')
    expect(wrapper.text()).toContain('the quoted code is in these lines')
    expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual(['Evidence', 'Votes · kept by 2 of 3', 'Context', 'Triage', 'Decisions', 'History · 3 runs'])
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
    // It stands beside the place, in the paragraph that says where the finding is.
    expect(forge[0]!.element.closest('p')?.textContent).toContain('src/db/query.ts:88 · in runQuery (cited at line 86, moved to its quote)')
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

  it('draws Previous and Next in the outline button\'s colour, and stacks the context\'s rows in one column at 375 px', async () => {
    const { wrapper } = await page()

    expect(pagerLinks(wrapper).map(link => link.classes())).toEqual([expect.arrayContaining(['text-foreground']), expect.arrayContaining(['text-foreground'])])
    expect(card(wrapper, 'Context').get('dl').classes()).toEqual(expect.arrayContaining(['grid-cols-1', 'sm:grid-cols-[7rem_minmax(0,1fr)]']))
  })

  it('draws the level of a kept finding with its signal icon, and no icon for a finding the panel did not keep', async () => {
    const { wrapper } = await page()
    expect(wrapper.get('[data-slot="finding-head"] svg').classes()).toContain('lucide-signal-high')
    wrapper.unmount()
    mounted = undefined

    fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, list: 'unreviewed', confidence: undefined } } })
    const unreviewed = await page()

    expect(unreviewed.wrapper.get('[data-slot="finding-head"]').text()).toContain('security · unreviewed · injection')
    expect(unreviewed.wrapper.find('[data-slot="finding-head"] svg').exists()).toBe(false)
  })

  it('shows what each lens voted, with its reasoning, then the coverage, the related code and the proof', async () => {
    const { wrapper } = await page()

    const votes = card(wrapper, 'Votes').findAll('li')
    expect(votes.map(vote => vote.text())).toEqual([
      'reachabilitykeepIt comes from the request.',
      'impactkeepA crafted name changes the statement.',
      'defensesrejectSomething escapes it.',
    ])
    expect(wrapper.findAllComponents(VoteMark).map(mark => mark.props('kind'))).toEqual(['keep', 'keep', 'reject'])
    const context = card(wrapper, 'Context')
    expect(context.text()).toContain('Coveragethe cited line: partial')
    expect(context.text()).toContain('Relatedsrc/db/client.ts:10-24, the definition of query(read at 0c41d7e, the merge base)')
    expect(context.text()).toContain('Proofnot validated: no validator runs on this platform yet')
  })

  it('reads the related code from the page\'s own fields, with no second request', async () => {
    const { wrapper } = await page()

    expect(card(wrapper, 'Context').text()).toContain('(read at 0c41d7e, the merge base)')
    expect(fake.requests.map(request => `${request.method} ${new URL(request.url).pathname}`).filter(request => request.includes('/runs/'))).toEqual([])
  })

  it('says once, in place of the reasoning, what a public view withheld', async () => {
    fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, run: { number: 4, view: 'public', failOn: 'high' }, votes: found.occurrence.votes.map(({ reasoning: _, ...vote }) => vote) } } })

    const { wrapper } = await page()

    expect(wrapper.text().match(/the public view withheld reasoning and the finder's discarded findings/g)).toHaveLength(1)
    expect(card(wrapper, 'Votes').findAll('li').map(vote => vote.text())).toEqual(['reachabilitykeep', 'impactkeep', 'defensesreject'])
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

    expect(card(wrapper, 'Votes').findAll('li').map(vote => vote.text())).toEqual(['askedkeepYes.', 'absentkeepNo test covers it. · the cited line: zero'])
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

      expect(wrapper.get('nav[aria-label="Findings in the queue"]').text()).toBe('Previous2 of 3Next')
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
      expect(first.wrapper.get('nav').text()).toBe('Previous1 of 12Next')
      expect(pagerButtons(first.wrapper).map(button => [button.text(), button.element.localName, button.attributes('disabled') !== undefined])).toEqual([['Previous', 'button', true], ['Next', 'a', false]])
      first.wrapper.unmount()
      mounted = undefined

      fake.answer(get, { body: { ...found, neighbours: { previous: 5, position: 12, total: 12 } } })
      const last = await page()
      expect(last.wrapper.get('nav').text()).toBe('Previous12 of 12Next')
      expect(pagerButtons(last.wrapper).map(button => [button.text(), button.element.localName, button.attributes('disabled') !== undefined])).toEqual([['Previous', 'a', false], ['Next', 'button', true]])
    })

    it('draws both disabled for a finding that is alone in its list, in the outline button\'s look', async () => {
      fake.answer(get, { body: { ...found, neighbours: { position: 1, total: 1 } } })

      const { wrapper } = await page()

      expect(pagerButtons(wrapper).map(button => button.attributes('disabled') !== undefined)).toEqual([true, true])
      expect(pagerButtons(wrapper).map(button => button.attributes('data-variant'))).toEqual(['outline', 'outline'])
      expect(pagerLinks(wrapper)).toHaveLength(0)
    })

    it('says <t> in the list when the filter no longer lists the finding, and still has the neighbours it reads', async () => {
      fake.answer(get, { body: { ...found, neighbours: { previous: 5, next: 9, total: 2 } } })

      const { wrapper } = await page()

      expect(wrapper.get('nav').text()).toBe('Previous2 in the listNext')
      expect(pagerLinks(wrapper)).toHaveLength(2)
    })

    it('counts in groups of three digits', async () => {
      fake.answer(get, { body: { ...found, neighbours: { next: 9, position: 1, total: 1204 } } })

      const { wrapper } = await page()

      expect(wrapper.get('nav').text()).toBe('Previous1 of 1,204Next')
    })

    it('goes to the next finding with the carried address, and shows it once it is read', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: { ...found, number: 9, neighbours: { previous: 7, position: 3, total: 3 }, occurrence: { ...found.occurrence, summary: 'The ninth.' } } })
      const { wrapper, router } = await page(`${route}?q=file%3Asrc`)

      await pagerLinks(wrapper)[1]!.trigger('click')
      await flushPromises()

      expect(router.currentRoute.value.fullPath).toBe('/projects/example-project/findings/9?q=file:src')
      expect(wrapper.get('h1').text()).toBe('The ninth.')
      expect(wrapper.get('nav').text()).toBe('Previous3 of 3Next')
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

  describe('the triage card', () => {
    it('shows the judgement and the lifecycle, and the buttons of a triager', async () => {
      const { wrapper } = await page()

      const triage = card(wrapper, 'Triage')
      expect(triage.text()).toContain('Judgement undecided')
      expect(triage.text()).toContain('Lifecycleopen')
      expect(triage.findAll('button').map(button => button.text())).toEqual(['Mark true', 'Mark false…', 'Mark not exploitable…', 'Suppress', 'Resolve'])
    })

    it('tells a viewer which roles can triage, and draws no button', async () => {
      useSession().me.value = person('viewer', ['findings.read'])

      const { wrapper } = await page()

      expect(card(wrapper, 'Triage').text()).toContain('Your role, viewer, cannot triage: a triager or an admin can.')
      expect(card(wrapper, 'Triage').findAll('button')).toEqual([])
    })

    it('records a decision, and shows it in the card, the decisions and the pager once the page is read again', async () => {
      fake.answer(post, { status: 201, body: decision({}) })
      const { wrapper } = await page()
      let reads = 0
      fake.answer(get, () => {
        reads += 1
        return { body: { ...found, judgement: { value: 'true' }, decisions: [decision({})], neighbours: { previous: 5, next: 9, total: 2 } } }
      })

      await card(wrapper, 'Triage').get('button[data-action="true"]').trigger('click')
      await flushPromises()

      expect(await fake.made(post)[0]!.json()).toMatchObject({ axis: 'judgement', value: 'true', run: 4 })
      expect(reads).toBe(1)
      expect(card(wrapper, 'Triage').text()).toContain('Judgement true')
      expect(card(wrapper, 'Decisions').text()).toMatch(/^Decisionstrue · Tess · /)
      expect(wrapper.get('nav').text()).toBe('Previous2 in the listNext')
      expect(toast).toHaveBeenLastCalledWith('Recorded: true.', expect.objectContaining({ action: expect.objectContaining({ label: 'Undo' }) }))
    })

    it('reads the bar\'s count again after a decision', async () => {
      fake.answer(post, { status: 201, body: decision({}) })
      const { wrapper } = await page()

      await card(wrapper, 'Triage').get('button[data-action="resolve"]').trigger('click')
      await flushPromises()

      expect(fake.made('GET /v1/projects')).toHaveLength(1)
    })

    it('shows the other person\'s decision after a conflict, from what the platform sent and the page read again', async () => {
      const winner = decision({ id: 'winner', value: 'false', reason: 'wrong-claim', decider: { name: 'Ada' } })
      fake.answer(post, { status: 409, body: { type: 'about:blank', title: 'Someone decided this finding.', status: 409, code: 'decision.conflict', current: winner } })
      const { wrapper } = await page()
      fake.answer(get, { body: { ...found, judgement: { value: 'false', reason: 'wrong-claim' }, decisions: [winner] } })

      await card(wrapper, 'Triage').get('button[data-action="true"]').trigger('click')
      await flushPromises()

      expect(toast).toHaveBeenLastCalledWith('Someone else decided this finding since you opened it: the page now shows their decision.', expect.anything())
      expect(card(wrapper, 'Triage').text()).toContain('Judgement false: wrong claim')
      expect(card(wrapper, 'Decisions').text()).toContain('false: wrong claim · Ada')
    })

    it('opens a dialog from its button and records what it asks', async () => {
      fake.answer(post, { status: 201, body: decision({ value: 'false', reason: 'wrong-claim' }) })
      const { wrapper } = await page()

      await card(wrapper, 'Triage').get('button[data-action="false"]').trigger('click')
      await flushPromises()
      document.body.querySelector<HTMLElement>('[role="dialog"] [role="radio"]')!.click()
      await flushPromises()
      dialogButton('Record false').click()
      await flushPromises()

      expect(await fake.made(post)[0]!.json()).toMatchObject({ axis: 'judgement', value: 'false', reason: 'wrong-claim' })
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    })
  })

  describe('a suppression', () => {
    const suppressed = (extra: Partial<Decision> = {}) => decision({ id: 's', axis: 'suppression', value: 'suppressed', recheck: 'row', expiresAt: '2027-06-09T11:00:00Z', decider: { name: 'Ada Lovelace' }, ...extra })

    it('is suppressed with Suppress in the triage card, which asks for its re-check in a dialog and records it, the page read again', async () => {
      fake.answer(post, { status: 201, body: suppressed() })
      const { wrapper } = await page()
      fake.answer(get, { body: { ...found, suppression: { value: 'suppressed' }, decisions: [suppressed()] } })

      await card(wrapper, 'Triage').get('button[data-action="suppress"]').trigger('click')
      await flushPromises()
      expect(document.body.querySelector('[role="dialog"] h2')!.textContent).toBe('Suppress #7')
      dialogButton('Suppress').click()
      await flushPromises()

      expect(await fake.made(post)[0]!.json()).toMatchObject({ axis: 'suppression', value: 'suppressed', recheck: 'row', run: 4 })
      expect(card(wrapper, 'Triage').findAll('button').map(button => button.text())).toContain('Lift the suppression')
      expect(card(wrapper, 'Decisions').text()).toMatch(/^DecisionsSuppressed by Ada Lovelace · until 2027-06-09 · re-check when its row changes · /)
      expect(toast).toHaveBeenLastCalledWith('Recorded: suppressed.', expect.not.objectContaining({ action: expect.anything() }))
    })

    it('says in the decisions who lifted it, a rule included, and when its days ran out', async () => {
      const lifted = decision({ id: 'l', axis: 'suppression', value: 'none', deciderType: 'rule', recheck: 'file', run: 20, decider: { name: '' }, createdAt: '2026-12-06T12:00:00Z' })
      fake.answer(get, { body: { ...found, suppression: { value: 'none' }, decisions: [suppressed({ supersededBy: 'l' }), lifted] } })
      const { wrapper } = await page()

      expect(card(wrapper, 'Decisions').findAll('li').map(li => li.text().replace(/ · [^·]*$/, ''))).toEqual([
        'Suppression lifted by the rule: its file changed in run #20',
        'Suppressed by Ada Lovelace · until 2027-06-09 · re-check when its row changes',
      ])

      fake.answer(get, { body: { ...found, suppression: { value: 'none', expired: { on: '2026-12-01T11:00:00Z' } }, decisions: [suppressed({ expiresAt: '2026-12-01T11:00:00Z' })] } })
      const again = await page()
      expect(card(again.wrapper, 'Decisions').findAll('li')[0]!.text()).toBe('Suppression expired on 2026-12-01')
    })

    it('is lifted at once with Lift the suppression, which follows the decision that holds it', async () => {
      fake.answer(get, { body: { ...found, suppression: { value: 'suppressed' }, decisions: [suppressed()] } })
      fake.answer(post, { status: 201, body: decision({ id: 'l', axis: 'suppression', value: 'none', supersedes: 's' }) })
      const { wrapper } = await page()

      await card(wrapper, 'Triage').get('button[data-action="lift"]').trigger('click')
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

    it('says in its head that it is possibly the same as another finding while a proposal waits, whichever side it is', async () => {
      fake.answer(get, { body: waiting })
      const { wrapper } = await page()
      expect(wrapper.text()).toContain('first seen run #2 · in 3 runs · identity: possibly the same as #3')
      wrapper.unmount()

      fake.answer(get, { body: { ...found, proposal: { id: proposalId, other: 9, role: 'candidate' } } })
      const { wrapper: older } = await page()
      expect(older.text()).toContain('first seen run #2 · in 3 runs · identity: possibly the same as #9')
    })

    it('says in its head which findings were merged into it', async () => {
      fake.answer(get, { body: { ...found, aliases: [8, 9] } })
      const { wrapper } = await page()

      expect(wrapper.text()).toContain('first seen run #2 · in 3 runs · identity: exact, with #8 and #9 merged')
    })

    it('draws the proposal card under the head and before the evidence, and no card for a finding no proposal waits for', async () => {
      const { wrapper: alone } = await page()
      expect(alone.findAll('h2').map(heading => heading.text())).not.toContain('Possibly the same finding')
      expect(fake.made(proposals)).toHaveLength(0)
      alone.unmount()

      fake.answer(get, { body: waiting })
      const { wrapper } = await page()

      expect(fake.made(proposals)).toHaveLength(1)
      expect(wrapper.findAll('h2').map(heading => heading.text())).toEqual(['Possibly the same finding', 'Evidence', 'Votes · kept by 2 of 3', 'Context', 'Triage', 'Decisions', 'History · 3 runs'])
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

      it('says under its head which finding answers for it, who made it so and when, and leads to that finding with the filter it was walked in', async () => {
        const { wrapper } = await page(`${route}?q=status%3Aall&sort=file`)

        const banner = wrapper.get('[data-slot="merged-banner"]')
        expect(banner.text()).toBe('Merged into #3 by Ada Lovelace on 2026-12-12.Open #3')
        const link = banner.get('a')
        expect(link.text()).toBe('Open #3')
        expect(new URL(link.attributes('href')!, 'https://example.com').pathname).toBe('/projects/example-project/findings/3')
        expect(new URL(link.attributes('href')!, 'https://example.com').searchParams.get('q')).toBe('status:all')
        const order = wrapper.findAll('h1, [data-slot="merged-banner"], h2').map(element => element.element.matches('h1') ? 'claim' : element.element.matches('h2') ? 'card' : 'banner')
        expect(order.slice(0, 3)).toEqual(['claim', 'banner', 'card'])
      })

      it('draws a name that holds a hidden character as the text it is', async () => {
        fake.answer(get, { body: { ...merged, mergedInto: { ...merged.mergedInto, by: { name: `Ada${String.fromCharCode(0x202E)}` } } } })
        const { wrapper } = await page()

        expect(wrapper.get('[data-slot="merged-banner"]').text()).toContain('Merged into #3 by Ada<U+202E> on 2026-12-12.')
      })

      it('keeps the record it has, the judgement and the lifecycle, and draws no button that decides, nor the line that says a role cannot', async () => {
        const { wrapper } = await page()
        expect(card(wrapper, 'Triage').text()).toContain('Judgement undecided')
        expect(card(wrapper, 'Triage').findAll('button')).toEqual([])
        expect(card(wrapper, 'Triage').text()).not.toContain('Your role')
        wrapper.unmount()

        useSession().me.value = person('viewer', ['findings.read'])
        const { wrapper: viewer } = await page()
        expect(card(viewer, 'Triage').text()).not.toContain('Your role')
      })

      it('draws no card for a proposal, which an alias has none that waits', async () => {
        const { wrapper } = await page()

        expect(wrapper.findAll('h2').map(heading => heading.text())).not.toContain('Possibly the same finding')
      })
    })

    it('shows a decision refused for a finding that was merged since the page loaded as it shows any refusal: a toast of the problem\'s title', async () => {
      fake.answer(post, problem(409, 'finding.merged', 'This finding was merged into another; record the decision on that one.'))
      const { wrapper } = await page()

      await card(wrapper, 'Triage').get('button[data-action="true"]').trigger('click')
      await flushPromises()

      expect(toast).toHaveBeenLastCalledWith('This finding was merged into another; record the decision on that one.', expect.anything())
      expect(toast).not.toHaveBeenCalledWith('Recorded: true.', expect.anything())
    })

    it('reads the finding again after that refusal, so that the banner that leads to the finding that answers for it replaces the buttons', async () => {
      fake.answer(post, problem(409, 'finding.merged', 'This finding was merged into another; record the decision on that one.'))
      const { wrapper } = await page()
      expect(fake.made(get)).toHaveLength(1)
      expect(wrapper.find('[data-slot="merged-banner"]').exists()).toBe(false)
      fake.answer(get, { body: merged })

      await card(wrapper, 'Triage').get('button[data-action="true"]').trigger('click')
      await flushPromises()

      expect(fake.made(get)).toHaveLength(2)
      expect(wrapper.get('[data-slot="merged-banner"]').text()).toContain('Merged into #3 by Ada Lovelace on 2026-12-12.')
      expect(wrapper.findAll('a').some(link => link.text() === 'Open #3')).toBe(true)
      expect(card(wrapper, 'Triage').findAll('button')).toEqual([])
    })
  })

  describe('history and decisions', () => {
    it('says each run, the newest first, and the finding\'s decisions', async () => {
      fake.answer(get, { body: { ...found, decisions: [decision({ id: 'newer', createdAt: '2026-12-05T11:00:00Z', batch: { id: 'b', size: 10 } }), decision({ id: 'older', axis: 'lifecycle', value: 'resolved', createdAt: '2026-12-03T11:00:00Z', decider: { name: 'Ada' } })] } })

      const { wrapper } = await page()

      expect(card(wrapper, 'History').findAll('li').map(li => li.text())).toEqual(['#4 found', '#3 not seen (src/db/query.ts reviewed whole)', '#2 found'])
      expect(card(wrapper, 'Decisions').findAll('li').map(li => li.text())).toEqual([expect.stringMatching(/^true · Tess · .+ · in a batch of 10$/), expect.stringMatching(/^resolved · Ada · /)])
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

      expect(card(wrapper, 'Decisions').findAll('li').map(li => li.text().replace(/ · [^·]*$/, ''))).toEqual([
        'Resolved by the rule after 3 complete runs on main: not seen in runs #5, #6 and #7 (src/db/query.ts reviewed whole)',
      ])
      expect(card(wrapper, 'Triage').findAll('button').map(button => button.text())).toContain('Reopen')
      wrapper.unmount()

      fake.answer(get, { body: { ...found, decisions: [resolved, reopened] } })
      const { wrapper: again } = await page()
      expect(card(again, 'Decisions').findAll('li').map(li => li.text().replace(/ · [^·]*$/, ''))).toEqual([
        'Reopened by the rule: found again in run #9',
        'Resolved by the rule after 3 complete runs on main: not seen in runs #5, #6 and #7 (src/db/query.ts reviewed whole)',
      ])
    })

    it('says None yet. for a finding nobody decided', async () => {
      const { wrapper } = await page()

      expect(card(wrapper, 'Decisions').text()).toBe('DecisionsNone yet.')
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

  describe('a page reused from one finding to the next', () => {
    const other = '/projects/example-project/findings/9'
    const next = { ...found, number: 9, occurrence: { ...found.occurrence, summary: 'The ninth.' } }

    it('keeps the last finding drawn while the next loads, its triage card inert, then draws the next', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: next })
      const { wrapper, router } = await page()
      const held = holding('GET /v1/projects/example-project/findings/9')

      await router.push(other)
      await flushPromises()
      expect(wrapper.get('h1').text()).toBe('The query text is built from the request.')
      expect(wrapper.get('#triage').element.parentElement!.hasAttribute('inert')).toBe(true)

      held.release()
      await flushPromises()
      expect(wrapper.get('h1').text()).toBe('The ninth.')
      expect(wrapper.get('#triage').element.parentElement!.hasAttribute('inert')).toBe(false)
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
      await card(wrapper, 'Triage').get('button[data-action="true"]').trigger('click')
      await flushPromises()
      await card(wrapper, 'Triage').get('button[data-action="false"]').trigger('click')
      await flushPromises()
      expect(document.body.querySelector('[role="dialog"]')).not.toBeNull()

      await router.push(other)
      await flushPromises()

      expect(toast.dismiss).toHaveBeenCalled()
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
      expect(card(wrapper, 'Triage').findAll('button').every(button => button.attributes('disabled') === undefined)).toBe(true)
      expect(card(wrapper, 'Triage').text()).toContain('Judgement undecided')
    })

    it('drops the answer to a decision made on the finding that was left: no toast, no read, no change of the new one', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: next })
      fake.answer(post, { status: 201, body: decision({}) })
      const { wrapper, router } = await page()
      const held = holding(post)
      await card(wrapper, 'Triage').get('button[data-action="true"]').trigger('click')
      await flushPromises()
      await router.push(other)
      await flushPromises()
      const reads = fake.made(get).length

      held.release()
      await flushPromises()

      expect(toast).not.toHaveBeenCalled()
      expect(fake.made(get)).toHaveLength(reads)
      expect(card(wrapper, 'Triage').text()).toContain('Judgement undecided')
    })

    it('drops a decision answered while the next finding is still loading: no toast, no Undo, no read, and the counts read again', async () => {
      fake.answer('GET /v1/projects/example-project/findings/9', { body: next })
      fake.answer(post, { status: 201, body: decision({}) })
      const { wrapper, router } = await page()
      const held = holding(post, 'GET /v1/projects/example-project/findings/9')
      await card(wrapper, 'Triage').get('button[data-action="true"]').trigger('click')
      await flushPromises()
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
      await card(wrapper, 'Triage').get('button[data-action="true"]').trigger('click')
      await flushPromises()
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
        await card(wrapper, 'Triage').get('button[data-action="true"]').trigger('click')
        await flushPromises()
        expect(standingUndos()).toHaveLength(1)

        await router.push(to)
        await flushPromises()

        expect(standingUndos()).toEqual([])
        expect(fake.made(post)).toHaveLength(1)
      })

      it('says an Undo is not sent while another decision of the finding is still being recorded', async () => {
        fake.answer(post, { status: 201, body: decision({}) })
        const { wrapper } = await pageInApp()
        await card(wrapper, 'Triage').get('button[data-action="true"]').trigger('click')
        await flushPromises()
        const undo = (vi.mocked(toast).mock.calls.at(-1)![1] as { action: { onClick: () => void } }).action
        const held = holding(post)
        await card(wrapper, 'Triage').get('button[data-action="resolve"]').trigger('click')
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

        expect(wrapper.get('#triage').element.parentElement!.hasAttribute('inert')).toBe(true)
        await card(wrapper, 'Triage').get('button[data-action="true"]').trigger('click')
        await flushPromises()

        expect(fake.made(decide(from))).toHaveLength(0)
        expect(fake.made(decide(to))).toHaveLength(0)
        held.release()
        await flushPromises()
        expect(wrapper.get('h1').text()).toBe(to === 'other-project' ? 'The other project\'s finding.' : 'The query text is built from the request.')
      })

      it('drops a decision held across the change: no toast, none sent to the new project, and the counts read again', async () => {
        const { wrapper, router } = await openedWithTheOtherLoading()
        const held = holding(decide(from), read(to))
        await card(wrapper, 'Triage').get('button[data-action="true"]').trigger('click')
        await flushPromises()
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
      fake.answer(post, { status: 201, body: decision({ value: 'false', reason: 'wrong-claim' }) })
      const { wrapper, router } = await page()
      await card(wrapper, 'Triage').get('button[data-action="false"]').trigger('click')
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
      fake.answer(post, { status: 201, body: decision({ value: 'false', reason: 'wrong-claim' }) })
      const { wrapper, router } = await page()
      await card(wrapper, 'Triage').get('button[data-action="false"]').trigger('click')
      await flushPromises()
      document.body.querySelector<HTMLElement>('[role="dialog"] [role="radio"]')!.click()
      await flushPromises()
      const held = holding(post, 'GET /v1/projects/example-project/findings/9')
      dialogButton('Record false').click()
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
      expect(card(wrapper, 'Triage').text()).toContain('Judgement undecided')
    })

    it('shows the finding of another project, and asks that project\'s', async () => {
      fake.answer('GET /v1/projects/other-project/findings/7', { body: { ...found, occurrence: { ...found.occurrence, summary: 'Another project\'s finding.' } } })
      const { wrapper, router } = await page()

      await router.push('/projects/other-project/findings/7')
      await flushPromises()

      expect(wrapper.get('h1').text()).toBe('Another project\'s finding.')
      expect(fake.made('GET /v1/projects/other-project/findings/7')).toHaveLength(1)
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
