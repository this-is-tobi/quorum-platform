import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import { stubResizeObserver } from '~/test/resize'
import BlindLabelsPage from './BlindLabelsPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

vi.mock('vue-sonner', async (original) => {
  const module = await original<typeof import('vue-sonner')>()
  return { ...module, toast: Object.assign(vi.fn(() => 1), { dismiss: vi.fn() }) }
})

type LabelItem = components['schemas']['LabelItem']
type LabelAnswer = components['schemas']['LabelAnswer']

const labels = ['projects.read', 'runs.read', 'findings.read', 'runs.upload', 'decisions.write']
const person = (role: string, permissions: string[]) => ({ name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada', mode: 'oidc' as const, role, permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const project = { slug: 'example', name: 'Example', repository: 'https://github.com/example/project', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }

const first: LabelItem = {
  finding: '11111111-1111-4111-8111-111111111111',
  occurrence: 'aaaaaaaa-1111-4111-8111-111111111111',
  profile: 'security',
  category: 'injection',
  rule: 'cwe-89',
  claim: 'The query is built from the request.',
  file: 'src/query.ts',
  line: 42,
  evidence: ' const id = request.id\n+const sql = "select " + id',
  citedRow: 1,
  relatedCode: [
    { file: 'src/db.ts', start: 10, end: 24, kind: 'definition', name: 'run' },
    { file: 'src/api.ts', start: 3, end: 9, kind: 'caller', name: 'handle', cut: true },
  ],
  commit: '3333333333333333333333333333333333333333',
  link: { host: 'github.com', repository: 'example/project', commit: '3333333333333333333333333333333333333333' },
}
const second: LabelItem = { finding: '22222222-2222-4222-8222-222222222222', occurrence: 'bbbbbbbb-2222-4222-8222-222222222222', profile: 'code-review', category: 'logic-error', claim: 'The loop never ends.', file: 'src/loop.ts', line: 0, relatedCode: [] }

const verdict: LabelAnswer['verdict'] = {
  list: 'kept',
  level: 'high',
  votes: [
    { lens: 'reachability', keep: true, reasoning: 'The route calls it.' },
    { lens: 'impact', keep: true, reasoning: 'It reads any row.' },
    { lens: 'defenses', keep: false, reasoning: 'A guard may stop it.' },
  ],
}
const answered = (answer: LabelAnswer['answer'], more: Partial<LabelAnswer> = {}): LabelAnswer => ({ number: 128, stage: 'blind', answer, verdict, run: 7, judgement: { value: 'undecided' }, ...more })

const queuePath = 'GET /v1/projects/example/audit-queue'
const answerPath = 'POST /v1/projects/example/audit-answers'
const decisionPath = 'POST /v1/projects/example/findings/128/decisions'

let fake: ReturnType<typeof fakePlatform>
const mounted: Array<{ unmount: () => void }> = []

/** Answers the queue: the first item, and after it the second, as the platform's walk does. */
function queueOf(more: { publicViews?: number } = {}) {
  fake.answer(queuePath, () => {
    const after = new URL(fake.made(queuePath).at(-1)!.url).searchParams.get('after')
    return { body: { item: after === null || after === second.finding ? first : second, answered: 12, left: 31, publicViews: 0, ...more } }
  })
}

async function page(path = '/projects/example/labels') {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects/:project/labels', name: 'blind-labels', component: BlindLabelsPage },
      { path: '/projects/:project/findings/:finding', name: 'finding', component: { render: () => null } },
      { path: '/', name: 'projects', component: { render: () => null } },
    ],
  })
  await router.push(path)
  // The shell loads the list, once, before any page reads it.
  await useProjects().load()
  const wrapper = mount(BlindLabelsPage, { global: { plugins: [router] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}

type Wrapper = Awaited<ReturnType<typeof page>>['wrapper']

const button = (wrapper: Wrapper, name: string) => wrapper.findAll('button').find(found => found.text() === name)
const buttons = (wrapper: Wrapper) => wrapper.findAll('button:not([role="radio"])').map(found => found.text())

/** Presses a button as a person does, which gives it the focus first. */
async function press(wrapper: Wrapper, name: string) {
  (button(wrapper, name)!.element as HTMLElement).focus()
  await button(wrapper, name)!.trigger('click')
  await flushPromises()
}

async function choose(wrapper: Wrapper, value: string) {
  await wrapper.find(`button[role="radio"][value="${value}"]`).trigger('click')
}

/** Answers the claim shown, which the platform takes. */
async function say(wrapper: Wrapper, value: LabelAnswer['answer'], more: Partial<LabelAnswer> = {}) {
  fake.answer(answerPath, { status: 201, body: answered(value, more) })
  await choose(wrapper, value)
  await wrapper.find('form').trigger('submit')
  await flushPromises()
}

const lastBody = async (path: string) => await fake.made(path).at(-1)!.json() as Record<string, unknown>

const covered = 'What the panel said stays covered until you answer.'
const head = (wrapper: Wrapper) => wrapper.get('[data-slot="finding-head"]')
const panel = (wrapper: Wrapper) => wrapper.get('[data-slot="panel"]')
const wires = (wrapper: Wrapper) => wrapper.findAll('svg[data-wires] path')
/** The colour of the rules over and under the claim: the judgement's once it is told, the undecided one until then. */
const rule = (wrapper: Wrapper) => head(wrapper).classes().filter(name => name.startsWith('border-(--qp-'))
const votes = (wrapper: Wrapper) => wrapper.findAll('ol[aria-label="Votes"] li').map(line => [line.get('h2').text(), line.find('p').exists() ? line.get('p').text() : ''])
/** A page as it is written, less the ids a mount numbers for itself. */
const written = (wrapper: Wrapper) => wrapper.html().replaceAll(/(reka-[a-z-]+|\bv)-\d+(-\d+)*/g, '$1-n')

beforeEach(() => {
  // A window wide enough for the panel to stand beside the code, where the wires are.
  vi.stubGlobal('matchMedia', (query: string) => ({ matches: query === '(min-width: 58.75rem)', media: query, addEventListener: () => {}, removeEventListener: () => {} }))
  stubResizeObserver()
  fake = fakePlatform()
  platform.current = fake.fetch
  vi.mocked(toast).mockClear()
  useSession().reset()
  useSession().config.value = platformConfig()
  useProjects().reset()
  useSession().me.value = person('triager', labels)
  fake.answer('GET /v1/projects', { body: [project] })
  queueOf()
})

afterEach(() => {
  vi.useRealTimers()
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
  vi.unstubAllGlobals()
})

describe('blindLabelsPage, before the answer', () => {
  it('heads the page with how far the person is, on one line with a small h1', async () => {
    const { wrapper } = await page()
    const title = wrapper.get('h1')

    expect(title.text()).toBe('Blind labels')
    expect(title.classes()).not.toContain('qp-title')
    expect(title.element.nextElementSibling!.textContent!.trim()).toBe('You answered 12. 31 are left.')
    expect(title.element.parentElement!.classList.contains('flex')).toBe(true)
  })

  it('says what public views leave out after how far the person is, beside the title', async () => {
    queueOf({ publicViews: 4 })
    const { wrapper } = await page()

    expect(wrapper.get('h1 + p').text()).toBe('You answered 12. 31 are left. 4 more come from public views, which withhold what was discarded, so they are left out.')
  })

  it('draws the claim under the cited line, with where it comes from and where the line is, and asks one question', async () => {
    const { wrapper } = await page()
    const claim = wrapper.get('#label-claim')

    expect(claim.element.tagName).toBe('H2')
    expect(claim.attributes('tabindex')).toBe('-1')
    expect(claim.text()).toBe('The query is built from the request.')
    expect(rule(wrapper)).toEqual(['border-(--qp-undecided)'])
    expect(wrapper.get('article > p').text()).toBe('src/query.ts')
    expect([...wrapper.get('article').element.querySelectorAll('ol[tabindex], h2')].map(part => part.getAttribute('aria-label') ?? part.tagName)).toEqual(['Evidence, up to the cited line', 'H2'])
    expect(wrapper.findAll('article ol[tabindex] li').map(row => row.attributes('aria-current'))).toEqual([undefined, 'location'])
    const [from, where] = head(wrapper).findAll(':scope > p')
    expect(from!.text()).toBe('Found by security under injection, rule cwe-89.')
    expect([...where!.element.children].map(part => part.textContent!.trim())).toEqual(['Line 42 at 3333333', 'View on github.com'])
    const forge = head(wrapper).get('a')
    expect(forge.attributes('href')).toBe('https://github.com/example/project/blob/3333333333333333333333333333333333333333/src/query.ts#L42')
    expect(forge.attributes()).toMatchObject({ rel: 'noopener noreferrer', referrerpolicy: 'no-referrer' })
    const form = head(wrapper).get('form')
    expect(form.get('legend').text()).toBe('Is the claim true?')
    expect(form.get('legend').classes()).toContain('sr-only')
    expect(form.get('[role="radiogroup"]').attributes('aria-labelledby')).toBe(form.get('legend').attributes('id'))
    expect(form.findAll('label').map(row => row.text())).toEqual(['True: the code does what the claim says', 'False: the code does not', 'True, and not exploitable here', 'I cannot tell'])
    expect(form.findAll('[data-state="checked"]')).toEqual([])
    expect(buttons(wrapper)).toEqual(['Answer', 'Skip'])
    expect(form.element.textContent!.trim()).toMatch(/Skip\s*Your first answer is kept as it is\.$/)
    expect(wrapper.text()).not.toContain('Say whether each claim is true')
    // A page that opens leaves the focus where the person has it.
    expect(document.activeElement).toBe(document.body)
  })

  it('lists the related code under the sheet, each place in words', async () => {
    const { wrapper } = await page()
    const related = wrapper.get('section[aria-labelledby="label-related"]')

    expect(wrapper.get('article').element.compareDocumentPosition(related.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(related.get('h2').text()).toBe('Related code')
    expect(related.findAll('li').map(line => line.text())).toEqual(['src/db.ts:10-24, the definition of run', 'src/api.ts:3-9, a caller of handle (cut)'])
    // The places are in the code's face, as on a finding's page.
    expect(related.findAll('li .font-mono').map(place => place.text())).toEqual(['src/db.ts:10-24', 'src/api.ts:3-9'])
  })

  it('says a rule named like its category once', async () => {
    fake.answer(queuePath, { body: { item: { ...second, rule: second.category }, answered: 0, left: 1, publicViews: 0 } })
    const { wrapper } = await page()

    expect(head(wrapper).get('p').text()).toBe('Found by code-review under logic-error.')
  })

  it('says a finding of a whole file by its file alone, and that no code is quoted, with nothing of related code there is none of', async () => {
    fake.answer(queuePath, { body: { item: second, answered: 0, left: 1, publicViews: 0 } })
    const { wrapper } = await page()
    const code = wrapper.get('article')

    expect(code.get(':scope > p').text()).toBe('src/loop.ts')
    expect(code.findAll(':scope > p')[1]!.text()).toBe('The result quotes no code.')
    expect(code.find('ol').exists()).toBe(false)
    expect(head(wrapper).findAll(':scope > p').map(line => line.text())).toEqual(['Found by code-review under logic-error.'])
    expect(wrapper.text()).not.toContain('Line ')
    expect(wrapper.text()).not.toContain('Related code')
    expect(wrapper.findAll('a')).toEqual([])
  })

  it('says the line of a claim with no code under where it comes from, and the file alone over it', async () => {
    fake.answer(queuePath, { body: { item: { ...first, evidence: undefined, citedRow: undefined, link: undefined }, answered: 0, left: 1, publicViews: 0 } })
    const { wrapper } = await page()

    expect(wrapper.get('article > p').text()).toBe('src/query.ts')
    expect(head(wrapper).findAll(':scope > p')[1]!.text()).toBe('Line 42 at 3333333')
  })

  it('draws the result\'s text as the text it is', async () => {
    const override = String.fromCharCode(0x202E)
    fake.answer(queuePath, { body: { item: { ...first, claim: `<b>The${override} query</b>`, file: `src/${override}.ts` }, answered: 0, left: 1, publicViews: 0 } })
    const { wrapper } = await page()

    expect(wrapper.get('#label-claim').text()).toBe('<b>The<U+202E> query</b>')
    expect(wrapper.get('article > p').text()).toBe('src/<U+202E>.ts')
    expect(wrapper.find('b').exists()).toBe(false)
  })

  it('puts one sentence in the panel\'s place, with no mark and no wire', async () => {
    const { wrapper } = await page()

    expect(panel(wrapper).text()).toBe(covered)
    expect(panel(wrapper).find('svg').exists()).toBe(false)
    expect(wrapper.find('[data-seat]').exists()).toBe(false)
    expect(wrapper.find('svg[data-wires]').exists()).toBe(false)
  })

  it('draws the same page before the answer for a kept, a discarded and an unreviewed finding', async () => {
    const failed = { lens: 'impact', keep: false, failure: { kind: 'timeout' } }
    // What a platform must not send of a claim, and this page must not draw were it sent.
    const told = [
      { list: 'kept', level: 'high', votes: verdict.votes, judgement: { value: 'true' } },
      { list: 'discarded', votes: [{ lens: 'impact', keep: false }], judgement: { value: 'false' } },
      { list: 'unreviewed', votes: [failed], judgement: { value: 'undecided' } },
    ]
    const drawn: string[] = []
    for (const of of told) {
      fake.answer(queuePath, { body: { item: { ...first, ...of, verdict: of }, answered: 12, left: 31, publicViews: 0 } })
      const { wrapper } = await page()
      drawn.push(written(wrapper))
    }

    expect(new Set(drawn).size).toBe(1)
    expect(drawn[0]).toContain(covered)
    expect(drawn[0]).not.toContain('data-seat')
    expect(drawn[0]).not.toContain('data-wires')
  })

  it('asks for an answer when none is chosen, sends nothing, and puts the focus on the first choice, not chosen', async () => {
    const { wrapper } = await page()

    await press(wrapper, 'Answer')

    expect(wrapper.find('form [role="alert"]').text()).toBe('Choose an answer.')
    expect(fake.made(answerPath)).toHaveLength(0)
    expect(document.activeElement).toBe(wrapper.find('button[role="radio"][value="true"]').element)
    expect(wrapper.findAll('[role="radio"][data-state="checked"]')).toEqual([])
    await choose(wrapper, 'true')
    expect(wrapper.find('form [role="alert"]').exists()).toBe(false)
  })

  it('goes past a finding with no answer, to the one after it, and puts the focus on its claim', async () => {
    const { wrapper } = await page()
    await choose(wrapper, 'false')

    await press(wrapper, 'Skip')

    expect(new URL(fake.made(queuePath).at(-1)!.url).searchParams.get('after')).toBe(first.finding)
    expect(fake.made(answerPath)).toHaveLength(0)
    expect(wrapper.text()).toContain('The loop never ends.')
    expect(wrapper.text()).not.toContain('The query is built')
    expect(wrapper.find('[data-state="checked"]').exists()).toBe(false)
    expect(panel(wrapper).text()).toBe(covered)
    expect(document.activeElement).toBe(wrapper.find('#label-claim').element)
  })
})

describe('blindLabelsPage, the answer', () => {
  it('sends the answer of the claim shown with how long it took, and then says what the panel said', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    const { wrapper } = await page()
    vi.setSystemTime(Date.now() + 41_000)

    await say(wrapper, 'false')

    expect(await lastBody(answerPath)).toEqual({ occurrence: first.occurrence, stage: 'blind', answer: 'false', elapsedMs: 41_000 })
    const sentence = wrapper.find('#label-verdict')
    expect(sentence.element.tagName).toBe('H3')
    expect(sentence.attributes('tabindex')).toBe('-1')
    expect(sentence.text()).toBe('You said false. The panel kept it with high confidence, 2 votes of 3.')
    expect(head(wrapper).element.contains(sentence.element)).toBe(true)
    expect(document.activeElement).toBe(sentence.element)
    expect(wrapper.text()).toContain('You answered 13. 30 are left.')
    expect(wrapper.get('#label-claim').text()).toBe('The query is built from the request.')
    expect(wrapper.find('form').exists()).toBe(false)
    expect(wrapper.text()).not.toContain(covered)
    expect(panel(wrapper).get('[data-tally]').text().replaceAll(/\s+/g, ' ')).toBe('2 keep it1 rejects it')
    expect(votes(wrapper)).toEqual([['reachability keeps it', 'The route calls it.'], ['impact keeps it', 'It reads any row.'], ['defenses rejects it', 'A guard may stop it.']])
    expect(head(wrapper).text()).toContain('The finding is undecided.')
    expect(rule(wrapper)).toEqual(['border-(--qp-undecided)'])
    expect(wrapper.find('a[href="/projects/example/findings/128"]').text()).toBe('Open finding #128')
    expect(buttons(wrapper)).toEqual(['Next finding', 'Record it as the judgement', 'Change my answer'])
  })

  it('says what holds the finding beside its mark, and colours the claim\'s rules by it, only once answered', async () => {
    const { wrapper } = await page()
    expect(rule(wrapper)).toEqual(['border-(--qp-undecided)'])
    expect(wrapper.text()).not.toContain('The finding is')

    await say(wrapper, 'true', { judgement: { value: 'false', reason: 'wrong-claim' } })

    expect(rule(wrapper)).toEqual(['border-(--qp-false)'])
    const holds = head(wrapper).findAll('p').find(line => line.text() === 'The finding is false: wrong claim.')!
    expect(holds.get('svg').attributes('aria-hidden')).toBe('true')
  })

  it('wires each vote that says something to the code once the answer is given, and none before', async () => {
    const { wrapper } = await page()
    expect(wires(wrapper)).toEqual([])

    await say(wrapper, 'false', { verdict: { ...verdict, votes: [...verdict.votes, { lens: 'history', keep: false, failure: { kind: 'timeout' } }] } })

    expect(wrapper.findAll('[data-seat]')).toHaveLength(4)
    expect(wires(wrapper)).toHaveLength(3)
    expect(wires(wrapper).map(wire => wire.attributes('stroke-dasharray'))).toEqual([undefined, undefined, '2 5'])
  })

  it('says a claim the panel left unreviewed, with each vote that failed and no wire to it', async () => {
    const { wrapper } = await page()

    await say(wrapper, 'true', { verdict: { list: 'unreviewed', votes: [{ lens: 'impact', keep: false, failure: { kind: 'timeout' } }] } })

    expect(wrapper.get('#label-verdict').text()).toBe('You said true. The panel left it unreviewed.')
    expect(panel(wrapper).get('[data-tally]').text().replaceAll(/\s+/g, ' ')).toBe('0 keep it0 reject it1 failed')
    expect(votes(wrapper)[0]![0]).toMatch(/^impact failed: /)
    expect(wires(wrapper)).toEqual([])
  })

  it('keeps nothing of the last finding once the next one is shown', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'false')

    await press(wrapper, 'Next finding')

    expect(new URL(fake.made(queuePath).at(-1)!.url).searchParams.get('after')).toBe(first.finding)
    expect(wrapper.text()).toContain('The loop never ends.')
    for (const gone of ['The query is built', 'You said', 'The panel kept it', 'The route calls it.', '#128', 'security', 'data-seat', 'data-wires', 'The finding is']) {
      expect(wrapper.html()).not.toContain(gone)
    }
    expect(panel(wrapper).text()).toBe(covered)
    expect(document.activeElement).toBe(wrapper.find('#label-claim').element)
  })

  it('takes nothing of the last judgement to the next claim', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'true', { judgement: { value: 'true' } })
    expect(rule(wrapper)).toEqual(['border-(--qp-true)'])

    await press(wrapper, 'Next finding')

    expect(rule(wrapper)).toEqual(['border-(--qp-undecided)'])
  })

  it('keeps nothing of the last finding either when the next one loads at the second try', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'false')
    fake.answer(queuePath, problem(500, 'internal', 'The platform failed.'))
    await press(wrapper, 'Next finding')
    expect(wrapper.find('[role="alert"]').text()).toContain('The next finding did not load: The platform failed.')

    queueOf()
    await press(wrapper, 'Reload')

    expect(new URL(fake.made(queuePath).at(-1)!.url).searchParams.get('after')).toBe(first.finding)
    expect(wrapper.text()).toContain('The loop never ends.')
    expect(wrapper.text()).not.toContain('You said')
    expect(wrapper.find('form').exists()).toBe(true)
    expect(document.activeElement).toBe(wrapper.find('#label-claim').element)
  })

  it('goes on, saying so, when the person answered it or decided on it elsewhere since', async () => {
    for (const [code, title] of [['label.answered', 'You answered this finding already.'], ['label.seen', 'You decided on this finding already, so your answer would not be blind.']] as const) {
      const { wrapper } = await page()
      fake.answer(answerPath, problem(409, code, title))
      await choose(wrapper, 'true')

      await wrapper.find('form').trigger('submit')
      await flushPromises()

      expect(vi.mocked(toast).mock.lastCall![0]).toBe(`${title} Here is the next one.`)
      expect(wrapper.text()).toContain('The loop never ends.')
      expect(wrapper.text()).not.toContain('The panel')
    }
  })

  it('keeps the claim and the choice when the platform refuses the answer or does not answer, and says why', async () => {
    const { wrapper } = await page()
    fake.answer(answerPath, problem(404, 'finding.not-found', 'No finding of this number.'))
    await choose(wrapper, 'true')

    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('form [role="alert"]').text()).toBe('No finding of this number.')
    expect(wrapper.find('button[role="radio"][value="true"]').attributes('data-state')).toBe('checked')
    expect(wrapper.text()).toContain('The query is built from the request.')

    platform.current = () => Promise.reject(new TypeError('Failed to fetch'))
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(wrapper.find('form [role="alert"]').text()).toBe('The answer did not reach the platform: Failed to fetch. Try again.')
  })

  it('sends one answer however often the button is pressed', async () => {
    const { wrapper } = await page()
    fake.answer(answerPath, { status: 201, body: answered('true') })
    await choose(wrapper, 'true')

    void wrapper.find('form').trigger('submit')
    void wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(fake.made(answerPath)).toHaveLength(1)
  })
})

describe('blindLabelsPage, a change of mind', () => {
  it('offers the other answers, says that the first stays, and changes it once', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'false')

    await press(wrapper, 'Change my answer')

    expect(wrapper.text()).toContain('Your first answer stays, and is the one that counts as blind.')
    expect(wrapper.get('legend').text()).toBe('What do you say now?')
    expect(wrapper.get('legend').classes()).not.toContain('sr-only')
    expect(wrapper.text()).not.toContain('Your first answer is kept as it is.')
    expect(wrapper.findAll('button[role="radio"]').map(radio => radio.attributes('value'))).toEqual(['true', 'not-exploitable', 'unsure'])
    expect(buttons(wrapper)).toEqual(['Change it', 'Cancel'])
    expect(wrapper.find('form').element.contains(document.activeElement)).toBe(true)
    expect(wrapper.text()).toContain('The finding is undecided.')
    expect(wrapper.find('a[href="/projects/example/findings/128"]').exists()).toBe(true)
    expect(votes(wrapper)).toHaveLength(3)

    await say(wrapper, 'true', { stage: 'revised' })

    expect(await lastBody(answerPath)).toMatchObject({ occurrence: first.occurrence, stage: 'revised', answer: 'true' })
    expect(wrapper.find('#label-verdict').text()).toBe('You said false, then true. The panel kept it with high confidence, 2 votes of 3.')
    expect(document.activeElement).toBe(wrapper.find('#label-verdict').element)
    expect(wrapper.text()).toContain('You answered 13. 30 are left.')
    expect(buttons(wrapper)).toEqual(['Next finding', 'Record it as the judgement'])
  })

  it('says that nothing is chosen of the change too, sends nothing, and puts the focus on its first choice, not chosen', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'true')
    await press(wrapper, 'Change my answer')

    await press(wrapper, 'Change it')

    expect(wrapper.find('form [role="alert"]').text()).toBe('Choose an answer.')
    expect(fake.made(answerPath)).toHaveLength(1)
    // The answer they gave is not offered again, so the first of the others is `false`.
    expect(document.activeElement).toBe(wrapper.find('button[role="radio"][value="false"]').element)
    expect(wrapper.findAll('[role="radio"][data-state="checked"]')).toEqual([])
  })

  it('goes back to the verdict on Cancel, with the focus on the button that asked', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'false')
    await press(wrapper, 'Change my answer')

    await press(wrapper, 'Cancel')

    expect(wrapper.find('form').exists()).toBe(false)
    expect(document.activeElement).toBe(button(wrapper, 'Change my answer')!.element)
  })

  it('says why a change is refused', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'false')
    await press(wrapper, 'Change my answer')
    fake.answer(answerPath, problem(409, 'label.answered', 'You answered this finding already.'))
    await choose(wrapper, 'true')

    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('form [role="alert"]').text()).toBe('You answered this finding already.')
    expect(wrapper.text()).toContain('You said false.')
  })
})

describe('blindLabelsPage, the judgement', () => {
  const decision = { id: 'cccccccc-3333-4333-8333-333333333333', axis: 'judgement', value: 'true', createdAt: '2026-12-23T10:00:00Z', decider: { name: 'Ada' }, deciderType: 'person' }

  it('records the answer as the judgement when asked, of the run that was read and after the one that holds', async () => {
    const held = 'dddddddd-4444-4444-8444-444444444444'
    const { wrapper } = await page()
    await say(wrapper, 'true', { judgement: { value: 'false', reason: 'wrong-claim' }, judgementDecision: held })
    expect(wrapper.text()).toContain('The finding is false: wrong claim.')
    expect(fake.made(decisionPath)).toHaveLength(0)
    fake.answer(decisionPath, { status: 201, body: decision })

    await press(wrapper, 'Record it as the judgement')

    expect(await lastBody(decisionPath)).toEqual({ axis: 'judgement', value: 'true', run: 7, follows: held })
    expect(vi.mocked(toast).mock.lastCall![0]).toBe('Recorded: true.')
    expect(wrapper.text()).toContain('The finding is true.')
    expect(rule(wrapper)).toEqual(['border-(--qp-true)'])
    expect(button(wrapper, 'Record it as the judgement')).toBeUndefined()
    expect(document.activeElement).toBe(button(wrapper, 'Next finding')!.element)
    // The verdict is not said again, nor the focus taken back to it.
    expect(wrapper.get('#label-verdict').text()).toBe('You said true. The panel kept it with high confidence, 2 votes of 3.')
  })

  it('asks for the reason a false judgement needs before it records one', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'false')

    await press(wrapper, 'Record it as the judgement')
    await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).not.toBeNull())

    const dialog = document.querySelector<HTMLElement>('[role="dialog"]')!
    expect(dialog.textContent).toContain('Why false?')
    expect(fake.made(decisionPath)).toHaveLength(0)
    fake.answer(decisionPath, { status: 201, body: { ...decision, value: 'false', reason: 'wrong-claim' } })
    dialog.querySelector<HTMLElement>('button[role="radio"][value="wrong-claim"]')!.click()
    await flushPromises()
    dialog.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await flushPromises()

    expect(await lastBody(decisionPath)).toEqual({ axis: 'judgement', value: 'false', reason: 'wrong-claim', run: 7 })
    await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeNull())
    expect(wrapper.text()).toContain('The finding is false: wrong claim.')
    expect(rule(wrapper)).toEqual(['border-(--qp-false)'])
  })

  it('offers no judgement for a person who cannot tell, nor the one that holds already', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'unsure')
    expect(buttons(wrapper)).toEqual(['Next finding', 'Change my answer'])

    await press(wrapper, 'Next finding')
    await say(wrapper, 'true', { judgement: { value: 'true' } })
    expect(buttons(wrapper)).toEqual(['Next finding', 'Change my answer'])
  })

  // What holds is what was read with the verdict: a decision made between it and the change is met as a conflict, which shows it.
  it('keeps the judgement that was read when the answer is changed', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'false')
    await press(wrapper, 'Change my answer')

    await say(wrapper, 'true', { stage: 'revised', judgement: { value: 'false', reason: 'wrong-claim' }, judgementDecision: decision.id })

    expect(wrapper.text()).toContain('The finding is undecided.')
    fake.answer(decisionPath, { status: 201, body: decision })
    await press(wrapper, 'Record it as the judgement')
    expect(await lastBody(decisionPath)).toEqual({ axis: 'judgement', value: 'true', run: 7 })
  })

  it('shows the judgement someone else made first', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'true')
    fake.answer(decisionPath, { status: 409, body: { type: 'about:blank', title: 'Someone decided this finding since you opened it.', status: 409, code: 'decision.conflict', current: { ...decision, value: 'false', reason: 'checked-elsewhere', locations: ['a.ts:1-2'] } } })

    await press(wrapper, 'Record it as the judgement')

    expect(vi.mocked(toast).mock.lastCall![0]).toBe('Someone else decided this finding since you opened it: the page now shows their decision.')
    expect(wrapper.text()).toContain('The finding is false: checked elsewhere (1 location).')
    expect(button(wrapper, 'Record it as the judgement')).toBeDefined()
  })

  describe('that someone else decided first, while its dialog was open', () => {
    const ada = { ...decision, id: 'eeeeeeee-5555-4555-8555-555555555555', value: 'true', decider: { name: 'Ada' } }
    const bea = { ...decision, id: 'ffffffff-6666-4666-8666-666666666666', value: 'false', reason: 'checked-elsewhere', locations: ['a.ts:1-2'], decider: { name: 'Bea' } }
    const conflict = (current?: object) => ({ status: 409, body: { type: 'about:blank', title: 'Someone decided this finding since you opened it.', status: 409, code: 'decision.conflict', current } })
    const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')
    const inDialog = (name: string) => [...dialog()!.querySelectorAll('button')].find(found => found.textContent!.trim() === name)
    const notice = () => [...document.querySelectorAll('[role="dialog"] [data-slot="decided-first"] p')].map(line => line.textContent!.trim())
    const note = () => dialog()!.querySelector('textarea')!
    const bodies = () => Promise.all(fake.made(decisionPath).map(request => request.json()))

    async function ask(wrapper: Wrapper) {
      await press(wrapper, 'Record it as the judgement')
      await vi.waitFor(() => expect(dialog()).not.toBeNull())
      await flushPromises()
    }

    // The dialog of the answer given, filled: its reason and a note.
    async function fill(wrapper: Wrapper, value: 'false' | 'not-exploitable' = 'false') {
      await say(wrapper, value)
      await ask(wrapper)
      dialog()!.querySelector<HTMLElement>(`button[role="radio"][value="${value === 'false' ? 'wrong-claim' : 'mitigated'}"]`)!.click()
      await flushPromises()
      note().value = 'The route is private.'
      note().dispatchEvent(new Event('input', { bubbles: true }))
      await flushPromises()
    }

    async function click(name: string) {
      inDialog(name)!.click()
      await flushPromises()
    }

    it.each([
      ['false', 'Record false', 'wrong-claim'],
      ['not-exploitable', 'Record not exploitable', 'mitigated'],
    ] as const)('keeps the %s dialog as typed, says theirs above its button, shows theirs on the card, and records over theirs at the next press', async (value, record, reason) => {
      const { wrapper } = await page()
      await fill(wrapper, value)
      fake.answer(decisionPath, conflict(ada))
      // Safari gives a clicked button no focus: the dialog's box takes it.
      dialog()!.focus()

      await click(record)

      expect(notice()).toEqual(['Decided meanwhile: true, by Ada.', 'What you wrote is kept. Record it over that decision, or cancel.'])
      expect(note().value).toBe('The route is private.')
      expect(document.activeElement).toBe(inDialog('Record it over that decision'))
      expect(wrapper.text()).toContain('The finding is true.')
      expect(toast).not.toHaveBeenCalled()

      fake.answer(decisionPath, { status: 201, body: { ...decision, value, reason } })
      await click('Record it over that decision')

      const [first, second] = await bodies()
      expect(first).not.toHaveProperty('follows')
      expect(second).toMatchObject({ value, reason, note: 'The route is private.', follows: ada.id, run: 7 })
      await vi.waitFor(() => expect(dialog()).toBeNull())
      expect(vi.mocked(toast).mock.lastCall![0]).toMatch(/^Recorded: /)
    })

    it('shows the newer decision at a second conflict, and follows that one', async () => {
      const { wrapper } = await page()
      await fill(wrapper)
      fake.answer(decisionPath, conflict(ada))
      await click('Record false')

      fake.answer(decisionPath, conflict(bea))
      await click('Record it over that decision')
      expect(notice()[0]).toBe('Decided meanwhile: false: checked elsewhere (1 location), by Bea.')
      await click('Record it over that decision')

      expect((await bodies()).map(body => body.follows)).toEqual([undefined, ada.id, bea.id])
    })

    it('records nothing at Cancel, shows theirs on the card, and is clean when asked again', async () => {
      const { wrapper } = await page()
      await fill(wrapper)
      fake.answer(decisionPath, conflict(ada))
      await click('Record false')

      await click('Cancel')
      await vi.waitFor(() => expect(dialog()).toBeNull())

      expect(fake.made(decisionPath)).toHaveLength(1)
      expect(wrapper.text()).toContain('The finding is true.')
      await ask(wrapper)
      expect(notice()).toEqual([])
      expect(note().value).toBe('')
      expect(inDialog('Record false')).toBeDefined()
    })

    it('reads the finding when the conflict names no decision, says so, and names theirs once it was read', async () => {
      const { wrapper } = await page()
      await fill(wrapper)
      fake.answer(decisionPath, conflict())
      fake.answer('GET /v1/projects/example/findings/128', { body: { judgement: { value: 'true' }, decisions: [ada] } })

      await click('Record false')

      expect(notice()[0]).toBe('Decided meanwhile: true, by Ada.')
      expect(wrapper.text()).toContain('The finding is true.')
      await click('Record it over that decision')
      expect((await bodies())[1]).toMatchObject({ follows: ada.id })
    })

    it('says that someone decided first, and no more, when the finding did not load', async () => {
      const { wrapper } = await page()
      await fill(wrapper)
      fake.answer(decisionPath, conflict())
      fake.answer('GET /v1/projects/example/findings/128', problem(500, 'internal', 'The platform failed.'))

      await click('Record false')

      expect(notice()).toEqual(['This finding was decided meanwhile.'])
      expect(inDialog('Record false')).toBeDefined()
      expect(note().value).toBe('The route is private.')
    })

    it('offers to record over theirs no more after a refusal no press gets past, and keeps what was typed', async () => {
      const { wrapper } = await page()
      await fill(wrapper)
      fake.answer(decisionPath, conflict(ada))
      await click('Record false')

      fake.answer(decisionPath, problem(409, 'project.archived', 'This project is archived.'))
      await click('Record it over that decision')

      expect(notice()).toEqual(['Decided meanwhile: true, by Ada.'])
      expect(inDialog('Record false')).toBeDefined()
      expect(note().value).toBe('The route is private.')
    })

    it('says it in a toast, as before, when the dialog was closed before the answer came', async () => {
      const { wrapper } = await page()
      await fill(wrapper)
      let release!: () => void
      const gate = new Promise<void>((resolve) => {
        release = resolve
      })
      platform.current = async (request) => {
        if (request.method === 'POST') {
          await gate
        }
        return fake.fetch(request)
      }
      fake.answer(decisionPath, conflict(ada))
      await click('Record false')
      await click('Cancel')

      release()
      await flushPromises()

      expect(vi.mocked(toast).mock.lastCall![0]).toBe('Someone else decided this finding since you opened it: the page now shows their decision.')
      expect(wrapper.text()).toContain('The finding is true.')
    })
  })

  it('says why the platform refuses it', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'true')
    fake.answer(decisionPath, problem(409, 'finding.merged', 'This finding was merged into another; record the decision on that one.'))

    await press(wrapper, 'Record it as the judgement')

    expect(vi.mocked(toast).mock.lastCall![0]).toBe('This finding was merged into another; record the decision on that one.')
  })
})

/** A state with no claim: the page's own title, and neither the panel nor a word of it. */
function holdsNoPanel(wrapper: Wrapper) {
  expect(wrapper.get('h1').text()).toBe('Blind labels')
  expect(wrapper.find('[data-slot="panel"]').exists()).toBe(false)
  expect(wrapper.text()).not.toContain('panel')
  expect(wrapper.find('form').exists()).toBe(false)
}

describe('blindLabelsPage, with nothing to answer', () => {
  it('says that everything is answered, and that public views withhold what was discarded', async () => {
    fake.answer(queuePath, { body: { answered: 12, left: 0, publicViews: 0 } })
    const all = await page()
    expect(all.wrapper.text()).toContain('Nothing left to label')
    expect(all.wrapper.text()).toContain('You answered or decided on every finding of a full result.')
    expect(all.wrapper.get('h1 + p').text()).toBe('You answered 12. 0 are left.')
    holdsNoPanel(all.wrapper)

    fake.answer(queuePath, { body: { answered: 0, left: 0, publicViews: 6 } })
    const views = await page()
    expect(views.wrapper.text()).toContain('6 findings come from public views, which withhold what was discarded, so none of them can be labelled blind.')
  })

  it('puts the focus on what it says when the last one was answered', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'false')
    fake.answer(queuePath, { body: { answered: 13, left: 0, publicViews: 0 } })

    await press(wrapper, 'Next finding')

    expect(document.activeElement).toBe(wrapper.find('#label-none').element)
  })

  it('asks the platform for nothing for a role that cannot label, and says which can', async () => {
    useSession().me.value = person('viewer', ['projects.read', 'runs.read', 'findings.read'])
    const { wrapper } = await page()

    expect(wrapper.text()).toContain('Your role, viewer, cannot label findings: a triager or an admin can.')
    expect(fake.made(queuePath)).toHaveLength(0)
    holdsNoPanel(wrapper)
  })

  it('asks for nothing of an archived project', async () => {
    fake.answer('GET /v1/projects', { body: [{ ...project, archivedAt: '2026-12-02T09:00:00Z' }] })
    const { wrapper } = await page()

    expect(wrapper.text()).toContain('An archived project has nothing to label.')
    expect(fake.made(queuePath)).toHaveLength(0)
    holdsNoPanel(wrapper)
  })

  it('says a project the list does not hold is unknown', async () => {
    const { wrapper } = await page('/projects/other/labels')

    expect(wrapper.find('h1').text()).toBe('No such project: other is not one you can read.')
    expect(fake.made(queuePath)).toHaveLength(0)
  })

  it('says a load that failed, and reads it again', async () => {
    fake.answer(queuePath, problem(500, 'internal', 'The platform failed.'))
    const { wrapper } = await page()
    expect(wrapper.find('[role="alert"]').text()).toContain('The next finding did not load: The platform failed. Reload to try again.')
    holdsNoPanel(wrapper)

    queueOf()
    await press(wrapper, 'Reload')

    expect(wrapper.text()).toContain('The query is built from the request.')
  })

  it('says a slow load under its title', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    platform.current = request => new URL(request.url).pathname.endsWith('/audit-queue') ? new Promise(() => {}) : fake.fetch(request)
    const { wrapper } = await page()

    vi.advanceTimersByTime(300)
    await flushPromises()

    expect(wrapper.get('[role="status"]').text()).toBe('Loading the next finding…')
    holdsNoPanel(wrapper)
  })
})

describe('blindLabelsPage, another project', () => {
  const otherQueue = 'GET /v1/projects/other/audit-queue'

  beforeEach(() => {
    fake.answer('GET /v1/projects', { body: [project, { ...project, slug: 'other', name: 'Other' }] })
    fake.answer(otherQueue, { body: { item: second, answered: 0, left: 1, publicViews: 0 } })
  })

  /** Holds the platform's answer to the request back until it is let go. */
  function hold(key: string) {
    let go = () => {}
    const gate = new Promise<void>((resolve) => {
      go = resolve
    })
    platform.current = async (request) => {
      if (`${request.method} ${new URL(request.url).pathname}` === key) {
        await gate
      }
      return fake.fetch(request)
    }
    return async () => {
      go()
      await flushPromises()
    }
  }

  it('draws nothing of the project that was left while the other one\'s finding loads', async () => {
    const { wrapper, router } = await page()
    const letGo = hold(otherQueue)

    await router.push('/projects/other/labels')
    await flushPromises()

    expect(wrapper.text()).not.toContain('The query is built')
    expect(wrapper.text()).not.toContain('You answered')
    await letGo()
    expect(wrapper.text()).toContain('The loop never ends.')
    expect(wrapper.text()).toContain('You answered 0. 1 is left.')
  })

  it('begins at the first finding of the other one, wherever the person was', async () => {
    const { wrapper, router } = await page()
    await press(wrapper, 'Skip')

    await router.push('/projects/other/labels')
    await flushPromises()

    expect(fake.made(otherQueue).map(request => new URL(request.url).searchParams.get('after'))).toEqual([null])
  })

  it.each([
    ['an answer', { status: 201, body: answered('false') }],
    ['a refusal', problem(500, 'internal', 'The platform failed.')],
    ['a finding answered elsewhere', problem(409, 'label.answered', 'You answered this finding already.')],
  ])('says nothing of %s that comes after the person left', async (_, given) => {
    const { wrapper, router } = await page()
    fake.answer(answerPath, given)
    const letGo = hold(answerPath)
    await choose(wrapper, 'false')
    void wrapper.find('form').trigger('submit')
    await router.push('/projects/other/labels')
    await flushPromises()

    await letGo()

    expect(fake.made(answerPath)).toHaveLength(1)
    expect(wrapper.text()).toContain('The loop never ends.')
    expect(wrapper.text()).toContain('You answered 0. 1 is left.')
    expect(wrapper.text()).not.toContain('You said')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(toast).not.toHaveBeenCalled()
    expect(fake.made(otherQueue)).toHaveLength(1)
  })
})
