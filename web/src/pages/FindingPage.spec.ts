import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useQueueOrder } from '~/composables/useQueueOrder'
import { useSession } from '~/composables/useSession'
import { useToast } from '~/composables/useToast'
import { fakePlatform } from '~/test/platform'
import FindingPage from './FindingPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Page = components['schemas']['FindingPage']

const person = (role: string, permissions: string[]) => ({ name: 'Tess', issuerHost: 'keycloak.example.com', subject: 'tess', mode: 'oidc' as const, role, permissions, noAdmin: false })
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
  judgement: { value: 'true' },
  lifecycle: 'resolved',
  decisions: [
    { id: 'newer', axis: 'judgement', value: 'true', createdAt: '2026-12-05T11:00:00Z', decider: { name: 'Tess' }, supersedes: 'older', note: 'Seen in the logs.' },
    { id: 'older', axis: 'judgement', value: 'false', reason: 'wrong-claim', createdAt: '2026-12-04T11:00:00Z', decider: { name: 'Ada' }, supersededBy: 'newer' },
    { id: 'opened', axis: 'lifecycle', value: 'resolved', createdAt: '2026-12-03T11:00:00Z', decider: { name: 'Ada' } },
  ],
  history: [
    { run: 2, file: 'src/db/query.ts', state: 'found', list: 'kept' },
    { run: 3, file: 'src/db/query.ts', state: 'not-seen' },
    { run: 4, file: 'src/db/query.ts', state: 'found', list: 'kept' },
  ],
  neighbours: { total: 1 },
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
    run: { number: 4, view: 'full', failOn: 'high', relatedCode: { status: 'on', commit } },
    votes: [
      { lens: 'reachability', keep: true, reasoning: 'It comes from the request.' },
      { lens: 'impact', keep: true, reasoning: 'A crafted name changes the statement.' },
      { lens: 'defenses', keep: false, reasoning: 'Something escapes it.' },
    ],
  },
}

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
    ],
  })
  await router.push(at)
  mounted = mount(FindingPage, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { wrapper: mounted, router }
}

function press(key: string, target: EventTarget = document.body) {
  target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
}

function labelled(wrapper: Awaited<ReturnType<typeof page>>['wrapper'], label: string) {
  // Reads the markup to compare the text of the page: nothing is written.
  // eslint-disable-next-line no-restricted-properties
  return wrapper.findAll('dt').find(dt => dt.text() === label)?.element.nextElementSibling?.innerHTML.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim()
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().me.value = triager
  useToast().reset()
  useQueueOrder().reset()
  fake.answer(get, { body: found })
  fake.answer('GET /v1/projects/example-project/findings', { body: { rows: [{ number: 5 }, { number: 7 }, { number: 9 }], shown: 3, total: 3, discardedHidden: 0 } })
  fake.answer('GET /v1/projects/example-project/runs/4', { body: { number: 4, source: { kind: 'range', base: 'a', mergeBase: 'b', head: 'c', objectFormat: 'sha1' } } })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('findingPage', () => {
  it('shows the head, where the finding is, its claim and its evidence with the row it cites marked', async () => {
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('security · high · injection · kept by 2 of 3 · rule cwe-89')
    expect(wrapper.text()).toContain('first seen run #2 · in 3 runs · identity: exact')
    expect(wrapper.text()).toContain('src/db/query.ts:88 · in runQuery (cited at line 86, moved to its quote)')
    expect(wrapper.text()).toContain('The query text is built from the request.')
    expect(wrapper.findAll('[aria-label="Evidence"] li').map(li => li.text())).toEqual(['87 export function runQuery(params) {', '▸88+  const text = params.name', '89   return db.query(text)'])
    expect(wrapper.find('[aria-current="location"]').text()).toContain('const text = params.name')
    expect(wrapper.text()).toContain('the quote matched line 88')
  })

  it('shows each lens\'s vote, the coverage, the related code, the proof, the triage, the history and the decisions', async () => {
    const { wrapper } = await page()

    expect(labelled(wrapper, 'Votes')).toBe('reachability keep It comes from the request. impact keep A crafted name changes the statement. defenses reject Something escapes it.')
    expect(labelled(wrapper, 'Coverage')).toBe('the cited line: partial')
    expect(labelled(wrapper, 'Related')).toBe('src/db/client.ts:10-24, the definition of query (read at 0c41d7e, the merge base)')
    expect(labelled(wrapper, 'Proof')).toBe('not validated: no validator runs on this platform yet')
    expect(labelled(wrapper, 'Triage')).toContain('true, resolved t true · f false · n not exploitable · u undecided · r resolve')
    expect(labelled(wrapper, 'History')).toBe('#2 found · #3 not seen (src/db/query.ts reviewed whole) · #4 found')
    expect(labelled(wrapper, 'Decisions')).toMatch(/^true · Tess · .+ Seen in the logs\. false: wrong claim · Ada · .+ resolved · Ada · /)
  })

  it('says once, in place of the reasoning, what a public view withheld', async () => {
    fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, run: { number: 4, view: 'public', failOn: 'high' }, votes: found.occurrence.votes.map(({ reasoning: _, ...vote }) => vote) } } })

    const { wrapper } = await page()

    expect(wrapper.text().match(/the public view withheld reasoning and the finder's discarded findings/g)).toHaveLength(1)
    expect(labelled(wrapper, 'Votes')).toBe('the public view withheld reasoning and the finder\'s discarded findings reachability keep impact keep defenses reject')
  })

  it('draws a claim, a path and a note that hold a hidden character as the text they are', async () => {
    const hidden = String.fromCharCode(0x202E)
    fake.answer(get, { body: { ...found, history: [{ ...found.history[0]!, file: `src/a${hidden}.ts` }], occurrence: { ...found.occurrence, summary: `Claim${hidden}`, evidence: `+code${hidden}`, evidenceRow: 0 }, decisions: [{ ...found.decisions[0]!, note: `Note${hidden}` }] } })

    const { wrapper } = await page()

    expect(wrapper.text()).toContain('src/a<U+202E>.ts:88')
    expect(wrapper.text()).toContain('Claim<U+202E>')
    expect(wrapper.text()).toContain('+code<U+202E>')
    expect(wrapper.text()).toContain('Note<U+202E>')
    expect(wrapper.text()).not.toContain(hidden)
  })

  it('draws a coverage state it does not know as the text it is', async () => {
    fake.answer(get, { body: { ...found, occurrence: { ...found.occurrence, testCoverage: `later${String.fromCharCode(0x202E)}` } } })

    const { wrapper } = await page()

    expect(wrapper.text()).toContain('the cited line: later<U+202E>')
  })

  it('waits while a chooser is open: j, k and escape leave nothing, and the chooser keeps the finding it was opened for', async () => {
    const { router } = await page(`${route}?q=file%3Asrc`)
    useQueueOrder().remember('example-project', 'file:src', [5, 7, 9])
    press('f')
    await flushPromises()
    expect(document.body.querySelector('[role="dialog"]')).not.toBeNull()

    press('j')
    press('k')
    press('Escape')
    await flushPromises()

    expect(router.currentRoute.value.path).toBe(route)
  })

  it('sends the run it shows and the decision of the axis it replaces, the newest one no other follows', async () => {
    fake.answer(post, { status: 201, body: { id: 'x', axis: 'judgement', value: 'undecided', createdAt: '2026-12-05T12:00:00Z', decider: { name: 'Tess' } } })
    await page()

    press('u')
    await flushPromises()
    press('r')
    await flushPromises()

    const [first, second] = fake.made(post)
    expect(await first!.json()).toMatchObject({ axis: 'judgement', value: 'undecided', follows: 'newer', run: 4 })
    expect(await second!.json()).toMatchObject({ axis: 'lifecycle', value: 'open', follows: 'opened', run: 4 })
    expect(fake.made(get)).toHaveLength(3)
  })

  it('shows the other person\'s decision after a conflict', async () => {
    fake.answer(post, { status: 409, body: { type: 'about:blank', title: 'Someone decided this finding since you opened it.', status: 409, code: 'decision.conflict', current: {} } })
    const { wrapper } = await page()
    fake.answer(get, { body: { ...found, judgement: { value: 'false', reason: 'wrong-claim' } } })

    press('t')
    await flushPromises()

    expect(toast).toHaveBeenLastCalledWith('Someone else decided this finding since you opened it: the page now shows their decision.')
    expect(labelled(wrapper, 'Triage')).toContain('false: wrong claim')
  })

  it('goes to the next and the previous finding of the queue with j and k, and back to the queue with escape', async () => {
    const { router } = await page(`${route}?q=file%3Asrc`)
    useQueueOrder().remember('example-project', 'file:src', [5, 7, 9])
    fake.answer('GET /v1/projects/example-project/findings/9', { body: { ...found, number: 9 } })
    fake.answer('GET /v1/projects/example-project/findings/5', { body: { ...found, number: 5 } })

    press('j')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/projects/example-project/findings/9?q=file:src')
    press('k')
    await flushPromises()
    press('k')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/projects/example-project/findings/5?q=file:src')
    press('k')
    await flushPromises()
    expect(router.currentRoute.value.params.finding).toBe('5')

    press('Escape')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/projects/example-project/findings?q=file:src')
  })

  it('names the source of the run of the finding shown last: the older run\'s source that arrives after it changes nothing', async () => {
    let release = () => {}
    const held = new Promise<void>((resolve) => {
      release = resolve
    })
    const newer = '9d3e5a1'.padEnd(40, '0')
    fake.answer('GET /v1/projects/example-project/findings/9', { body: { ...found, number: 9, occurrence: { ...found.occurrence, run: { ...found.occurrence.run, number: 5, relatedCode: { status: 'on', commit: newer } } } } })
    fake.answer('GET /v1/projects/example-project/runs/5', { body: { number: 5, source: { kind: 'local' } } })
    platform.current = async (request) => {
      if (request.method === 'GET' && new URL(request.url).pathname === '/v1/projects/example-project/runs/4') {
        await held
      }
      return fake.fetch(request)
    }
    const { wrapper, router } = await page()

    await router.push('/projects/example-project/findings/9')
    await flushPromises()
    expect(labelled(wrapper, 'Related')).toBe('src/db/client.ts:10-24, the definition of query (read at 9d3e5a1, HEAD)')

    release()
    await flushPromises()

    expect(labelled(wrapper, 'Related')).toBe('src/db/client.ts:10-24, the definition of query (read at 9d3e5a1, HEAD)')
  })

  it('reads the queue\'s first page to go through when the page was opened by its address', async () => {
    const { router } = await page()

    expect(fake.made('GET /v1/projects/example-project/findings')).toHaveLength(1)
    fake.answer('GET /v1/projects/example-project/findings/9', { body: { ...found, number: 9 } })
    press('j')
    await flushPromises()
    expect(router.currentRoute.value.params).toEqual({ project: 'example-project', finding: '9' })
  })

  it('tells a role that cannot decide which can, and sends nothing', async () => {
    useSession().me.value = person('viewer', ['findings.read'])
    const { wrapper } = await page()

    press('t')
    await flushPromises()

    expect(toast).toHaveBeenLastCalledWith('Your role, viewer, cannot decide: a triager or an admin can.')
    expect(wrapper.text()).toContain('Your role, viewer, cannot decide: a triager or an admin can.')
    expect(fake.made(post)).toEqual([])
  })

  it('says what did not load', async () => {
    fake.answer(get, { status: 404, body: { type: 'about:blank', title: 'No such finding.', status: 404, code: 'finding.not-found' } })

    const { wrapper } = await page()

    expect(wrapper.text()).toContain('The finding did not load: No such finding. Reload to try again.')
  })

  describe('a key typed while the route\'s finding loads', () => {
    const recorded = { status: 201, body: { id: 'x', axis: 'judgement', value: 'true', createdAt: '2026-12-05T12:00:00Z', decider: { name: 'Tess' } } }

    // Holds the answers to one request until the test lets them through.
    function holding(key: string) {
      const waiting: (() => void)[] = []
      platform.current = async (request) => {
        if (`${request.method} ${new URL(request.url).pathname}` === key) {
          await new Promise<void>(resolve => waiting.push(resolve))
        }
        return fake.fetch(request)
      }
      return { release: () => waiting.splice(0).forEach(resolve => resolve()) }
    }

    it('records nothing on the finding still drawn when the route names another number, then acts on the new one once drawn', async () => {
      const next = 'POST /v1/projects/example-project/findings/9/decisions'
      fake.answer(post, recorded)
      fake.answer(next, recorded)
      fake.answer('GET /v1/projects/example-project/findings/9', { body: { ...found, number: 9 } })
      const { wrapper, router } = await page()
      const held = holding('GET /v1/projects/example-project/findings/9')

      await router.push('/projects/example-project/findings/9')
      await flushPromises()
      expect(wrapper.find('h1').exists()).toBe(true)
      expect(wrapper.find('button[aria-keyshortcuts="t"]').attributes('disabled')).toBeDefined()
      press('t')
      await flushPromises()
      expect(fake.made(post)).toEqual([])
      expect(fake.made(next)).toEqual([])

      held.release()
      await flushPromises()
      press('t')
      await flushPromises()
      expect(fake.made(next)).toHaveLength(1)
      expect(fake.made(post)).toEqual([])
    })

    it('records nothing when the route names the same number in another project, then acts on that project\'s once drawn', async () => {
      const other = 'POST /v1/projects/other-project/findings/7/decisions'
      fake.answer(post, recorded)
      fake.answer(other, recorded)
      fake.answer('GET /v1/projects/other-project/findings/7', { body: { ...found, occurrence: { ...found.occurrence, summary: 'Another project\'s finding.' } } })
      fake.answer('GET /v1/projects/other-project/runs/4', { body: { number: 4 } })
      const { router } = await page()
      const held = holding('GET /v1/projects/other-project/findings/7')

      await router.push('/projects/other-project/findings/7')
      await flushPromises()
      press('t')
      await flushPromises()
      expect(fake.made(post)).toEqual([])
      expect(fake.made(other)).toEqual([])

      held.release()
      await flushPromises()
      press('t')
      await flushPromises()
      expect(fake.made(other)).toHaveLength(1)
      expect(fake.made(post)).toEqual([])
    })

    it('records a chooser\'s decision in the project it was opened in, whatever the route names since', async () => {
      fake.answer(post, { status: 201, body: { id: 'x', axis: 'judgement', value: 'false', reason: 'wrong-claim', createdAt: '2026-12-05T12:00:00Z', decider: { name: 'Tess' } } })
      fake.answer('GET /v1/projects/other-project/findings/7', { body: found })
      fake.answer('GET /v1/projects/other-project/runs/4', { body: { number: 4 } })
      const { router } = await page()
      press('f')
      await flushPromises()

      await router.push('/projects/other-project/findings/7')
      await flushPromises()
      document.body.querySelector<HTMLElement>('[role="dialog"] button[aria-keyshortcuts="w"]')!.click()
      await flushPromises()
      Array.from(document.body.querySelectorAll<HTMLElement>('[role="dialog"] button')).find(button => button.textContent?.trim() === 'Record')!.click()
      await flushPromises()

      expect(await fake.made(post)[0]!.json()).toMatchObject({ value: 'false', reason: 'wrong-claim', run: 4 })
      expect(fake.made('POST /v1/projects/other-project/findings/7/decisions')).toEqual([])
    })
  })
})
