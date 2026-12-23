import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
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
      { path: '/', name: 'overview', component: { render: () => null } },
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

beforeEach(() => {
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
})

describe('blindLabelsPage, before the answer', () => {
  it('shows the claim, where it is and the code it cites, and asks one question', async () => {
    const { wrapper } = await page()
    const text = wrapper.text()

    expect(wrapper.find('h1').text()).toBe('Blind labels')
    expect(text).toContain('Say whether each claim is true before you see what the panel said. Your first answer is kept as it is.')
    expect(text).toContain('You answered 12. 31 are left.')
    expect(wrapper.find('#label-claim').text()).toBe('The claim')
    expect(text).toContain('The query is built from the request.')
    expect(text).toContain('security · injection · rule cwe-89')
    expect(text).toContain('src/query.ts:42')
    expect(text).toContain('at 3333333')
    expect(wrapper.find('a[href="https://github.com/example/project/blob/3333333333333333333333333333333333333333/src/query.ts#L42"]').text()).toBe('View on github.com')
    expect(wrapper.findAll('ol[aria-label="Evidence"] li').map(row => row.attributes('aria-current'))).toEqual([undefined, 'location'])
    expect(text).toContain('src/db.ts:10-24, the definition of run')
    expect(text).toContain('src/api.ts:3-9, a caller of handle (cut)')
    expect(wrapper.find('form').text()).toContain('Is the claim true?')
    expect(buttons(wrapper)).toEqual(['Answer', 'Skip'])
    // A page that opens leaves the focus where the person has it.
    expect(document.activeElement).toBe(document.body)
  })

  it('says a rule named like its category once', async () => {
    fake.answer(queuePath, { body: { item: { ...second, rule: second.category }, answered: 0, left: 1, publicViews: 0 } })
    const { wrapper } = await page()

    expect(wrapper.find('section[aria-labelledby="label-claim"] p').text()).toBe('code-review · logic-error')
  })

  it('says a finding of a whole file by its file alone, and that no code is quoted, with no card for related code there is none of', async () => {
    fake.answer(queuePath, { body: { item: second, answered: 0, left: 1, publicViews: 0 } })
    const { wrapper } = await page()

    expect(wrapper.text()).toContain('code-review · logic-error')
    expect(wrapper.text()).toContain('src/loop.ts')
    expect(wrapper.text()).not.toContain('src/loop.ts:0')
    expect(wrapper.text()).toContain('The result quotes no code.')
    expect(wrapper.text()).not.toContain('Related code')
    expect(wrapper.findAll('a')).toEqual([])
  })

  it('draws the result\'s text as the text it is', async () => {
    fake.answer(queuePath, { body: { item: { ...first, claim: `<b>The${String.fromCharCode(0x202E)} query</b>` }, answered: 0, left: 1, publicViews: 0 } })
    const { wrapper } = await page()

    expect(wrapper.text()).toContain('<b>The<U+202E> query</b>')
    expect(wrapper.find('b').exists()).toBe(false)
  })

  it('asks for an answer when none is chosen, and sends nothing', async () => {
    const { wrapper } = await page()

    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('form [role="alert"]').text()).toBe('Choose an answer.')
    expect(fake.made(answerPath)).toHaveLength(0)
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
    expect(sentence.text()).toBe('You said false. The panel kept it with high confidence, 2 votes of 3.')
    expect(document.activeElement).toBe(sentence.element)
    expect(wrapper.text()).toContain('You answered 13. 30 are left.')
    expect(wrapper.text()).toContain('The query is built from the request.')
    expect(wrapper.findAll('[data-slot="votes"] li').map(line => line.text())).toEqual(['reachabilitykeepThe route calls it.', 'impactkeepIt reads any row.', 'defensesrejectA guard may stop it.'])
    expect(wrapper.find('a[href="/projects/example/findings/128"]').text()).toBe('Open finding #128')
    expect(wrapper.text()).toContain('undecided')
    expect(buttons(wrapper)).toEqual(['Next finding', 'Change my answer', 'Record it as the judgement'])
  })

  it('keeps nothing of the last finding once the next one is shown', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'false')

    await press(wrapper, 'Next finding')

    expect(new URL(fake.made(queuePath).at(-1)!.url).searchParams.get('after')).toBe(first.finding)
    expect(wrapper.text()).toContain('The loop never ends.')
    for (const gone of ['The query is built', 'You said', 'The panel kept it', 'The route calls it.', '#128', 'security']) {
      expect(wrapper.html()).not.toContain(gone)
    }
    expect(document.activeElement).toBe(wrapper.find('#label-claim').element)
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
    expect(wrapper.findAll('button[role="radio"]').map(radio => radio.attributes('value'))).toEqual(['true', 'not-exploitable', 'unsure'])
    expect(buttons(wrapper)).toEqual(['Change it', 'Cancel'])
    expect(wrapper.find('form').element.contains(document.activeElement)).toBe(true)

    await say(wrapper, 'true', { stage: 'revised' })

    expect(await lastBody(answerPath)).toMatchObject({ occurrence: first.occurrence, stage: 'revised', answer: 'true' })
    expect(wrapper.find('#label-verdict').text()).toBe('You said false, then true. The panel kept it with high confidence, 2 votes of 3.')
    expect(document.activeElement).toBe(wrapper.find('#label-verdict').element)
    expect(wrapper.text()).toContain('You answered 13. 30 are left.')
    expect(buttons(wrapper)).toEqual(['Next finding', 'Record it as the judgement'])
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
    expect(wrapper.text()).toContain('false: wrong claim')
    expect(fake.made(decisionPath)).toHaveLength(0)
    fake.answer(decisionPath, { status: 201, body: decision })

    await press(wrapper, 'Record it as the judgement')

    expect(await lastBody(decisionPath)).toEqual({ axis: 'judgement', value: 'true', run: 7, follows: held })
    expect(vi.mocked(toast).mock.lastCall![0]).toBe('Recorded: true.')
    expect(wrapper.text()).not.toContain('false: wrong claim')
    expect(button(wrapper, 'Record it as the judgement')).toBeUndefined()
    expect(document.activeElement).toBe(button(wrapper, 'Next finding')!.element)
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
    expect(wrapper.text()).toContain('false: wrong claim')
  })

  it('offers no judgement for a person who cannot tell, nor the one that holds already', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'unsure')
    expect(buttons(wrapper)).toEqual(['Next finding', 'Change my answer'])

    await press(wrapper, 'Next finding')
    await say(wrapper, 'true', { judgement: { value: 'true' } })
    expect(buttons(wrapper)).toEqual(['Next finding', 'Change my answer'])
  })

  it('shows the judgement someone else made first', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'true')
    fake.answer(decisionPath, { status: 409, body: { type: 'about:blank', title: 'Someone decided this finding since you opened it.', status: 409, code: 'decision.conflict', current: { ...decision, value: 'false', reason: 'checked-elsewhere', locations: ['a.ts:1-2'] } } })

    await press(wrapper, 'Record it as the judgement')

    expect(vi.mocked(toast).mock.lastCall![0]).toBe('Someone else decided this finding since you opened it: the page now shows their decision.')
    expect(wrapper.text()).toContain('false: checked elsewhere (1 location)')
    expect(button(wrapper, 'Record it as the judgement')).toBeDefined()
  })

  it('says why the platform refuses it', async () => {
    const { wrapper } = await page()
    await say(wrapper, 'true')
    fake.answer(decisionPath, problem(409, 'finding.merged', 'This finding was merged into another; record the decision on that one.'))

    await press(wrapper, 'Record it as the judgement')

    expect(vi.mocked(toast).mock.lastCall![0]).toBe('This finding was merged into another; record the decision on that one.')
  })
})

describe('blindLabelsPage, with nothing to answer', () => {
  it('says that everything is answered, and that public views withhold what was discarded', async () => {
    fake.answer(queuePath, { body: { answered: 12, left: 0, publicViews: 0 } })
    const all = await page()
    expect(all.wrapper.text()).toContain('Nothing left to label')
    expect(all.wrapper.text()).toContain('You answered or decided on every finding of a full result.')
    expect(all.wrapper.find('form').exists()).toBe(false)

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
  })

  it('asks for nothing of an archived project', async () => {
    fake.answer('GET /v1/projects', { body: [{ ...project, archivedAt: '2026-12-02T09:00:00Z' }] })
    const { wrapper } = await page()

    expect(wrapper.text()).toContain('An archived project has nothing to label.')
    expect(fake.made(queuePath)).toHaveLength(0)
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

    queueOf()
    await press(wrapper, 'Reload')

    expect(wrapper.text()).toContain('The query is built from the request.')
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
