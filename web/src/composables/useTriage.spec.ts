import type { Mounted } from '~/test/triage'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import { buttons, choose, decision, element, finding, holding, judge, judged, mountTriage, names, post, press, suppressed, undoOf, verdict } from '~/test/triage'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

let fake: ReturnType<typeof fakePlatform>
let mounted: Mounted | undefined

async function panel(props: Parameters<typeof mountTriage>[0] = {}) {
  mounted = await mountTriage(props)
  return mounted
}

// A request of a decision is held until the test lets it go.
function held() {
  let release = () => {}
  platform.current = async (request) => {
    if (request.method === 'POST') {
      await new Promise<void>((resolve) => {
        release = resolve
      })
    }
    return fake.fetch(request)
  }
  return () => release()
}

const conflict = (current: ReturnType<typeof decision>) => ({ status: 409, body: { type: 'about:blank', title: 'Someone decided this finding.', status: 409, code: 'decision.conflict', current } })

function container() {
  const main = document.createElement('main')
  main.id = 'main'
  main.tabIndex = -1
  document.body.append(main)
  return main
}

beforeAll(async () => {
  await Promise.all([import('~/components/ReasonFields.vue'), import('~/components/SuppressDialog.vue')])
})

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/projects', { body: [] })
  fake.answer('GET /v1/settings/triage', { body: { notExploitableDays: 180, suppressionDays: 180 } })
  useSession().reset()
  useSession().config.value = platformConfig()
  useProjects().reset()
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('useTriage', () => {
  it('makes every button of the page wait while one decision is recorded, and the pressed one say Recording… with a spinner that stops under reduced motion', async () => {
    const release = held()
    fake.answer(post, { status: 201, body: decision({}) })
    const wrapper = await panel()

    void press(wrapper, 'resolve')
    await flushPromises()

    expect(buttons(wrapper).every(button => button.attributes('aria-disabled') === 'true' && button.attributes('aria-busy') === 'true' && button.attributes('disabled') === undefined)).toBe(true)
    const pressed = wrapper.get('button[data-action="resolve"]')
    expect(pressed.text()).toBe('Recording…')
    expect(pressed.get('svg').classes()).toEqual(expect.arrayContaining(['animate-spin', 'motion-reduce:animate-none']))
    expect(pressed.get('svg').attributes('aria-hidden')).toBe('true')
    expect(wrapper.get('button[data-action="record"]').text()).toBe('Record the judgement')
    release()
    await flushPromises()
    expect(buttons(wrapper).some(button => button.attributes('aria-disabled') !== undefined)).toBe(false)
  })

  it('records a decision at once: the page says it, is told, and the toast names it with Undo', async () => {
    fake.answer(post, { status: 201, body: decision({}) })
    const wrapper = await panel()

    await judge(wrapper, 'true')

    expect(await fake.made(post)[0]!.json()).toMatchObject({ axis: 'judgement', value: 'true', run: 4, elapsedMs: expect.any(Number) })
    expect(verdict(wrapper).text()).toContain('True')
    expect(names(wrapper)).toEqual(['Judge it again', 'Set undecided', 'Resolve', 'Suppress'])
    expect(wrapper.emitted('decided')).toEqual([[decision({})]])
    expect(toast).toHaveBeenLastCalledWith('Recorded: true.', expect.objectContaining({ icon: expect.anything(), action: expect.objectContaining({ label: 'Undo' }), duration: 8000 }))
    expect(fake.made('GET /v1/projects')).toHaveLength(1)
  })

  it('takes a decision back with Undo, which follows it and records what it replaced, and says so with no Undo of its own', async () => {
    fake.answer(post, { status: 201, body: decision({}) })
    const wrapper = await panel()
    await judge(wrapper, 'true')

    fake.answer(post, { status: 201, body: decision({ id: 'back', value: 'undecided', supersedes: 'made' }) })
    undoOf().onClick()
    await flushPromises()

    expect(await fake.made(post)[1]!.json()).toEqual({ axis: 'judgement', value: 'undecided', follows: 'made', run: 4 })
    expect(verdict(wrapper).exists()).toBe(false)
    expect(wrapper.find('input[type="radio"]:checked').exists()).toBe(false)
    expect(toast).toHaveBeenLastCalledWith('Recorded: undecided.', expect.anything())
    expect(wrapper.emitted('decided')).toHaveLength(2)
    expect(fake.made('GET /v1/projects')).toHaveLength(2)
  })

  it('records an Undo of a lifecycle decision as the finding\'s opening again', async () => {
    fake.answer(post, { status: 201, body: decision({ id: 'closed', axis: 'lifecycle', value: 'resolved' }) })
    const wrapper = await panel()
    await press(wrapper, 'resolve')
    await flushPromises()
    expect(wrapper.find('button[data-action="reopen"]').exists()).toBe(true)

    fake.answer(post, { status: 201, body: decision({ id: 'again', axis: 'lifecycle', value: 'open' }) })
    undoOf().onClick()
    await flushPromises()

    expect(await fake.made(post)[1]!.json()).toEqual({ axis: 'lifecycle', value: 'open', follows: 'closed', run: 4 })
    expect(wrapper.find('button[data-action="resolve"]').exists()).toBe(true)
    expect(toast).toHaveBeenLastCalledWith('Recorded: reopened.', expect.anything())
  })

  it('shows the decision that won after an act\'s conflict, from what the platform sent, with no second request', async () => {
    const winner = decision({ id: 'winner', value: 'false', reason: 'wrong-claim', decider: { name: 'Ada' } })
    fake.answer(post, conflict(winner))
    const wrapper = await panel({ finding: { ...finding, judgement: { value: 'true' } } })

    await press(wrapper, 'undecided')
    await flushPromises()

    expect(toast).toHaveBeenLastCalledWith('Someone else decided this finding since you opened it: the page now shows their decision.', { classes: { title: 'text-destructive' } })
    expect(verdict(wrapper).text()).toContain('False: wrong claim')
    expect(verdict(wrapper).text()).toContain('Ada judged it')
    expect(wrapper.emitted('decided')).toEqual([[winner]])
    expect(fake.requests.map(request => `${request.method} ${new URL(request.url).pathname}`)).toEqual([post])
  })

  it('says a refusal of an act in the platform\'s words, and keeps the page as it was', async () => {
    fake.answer(post, problem(409, 'project.archived', 'This project is archived: it reads as it was and takes no new result.'))
    const wrapper = await panel()

    await press(wrapper, 'resolve')
    await flushPromises()

    expect(toast).toHaveBeenLastCalledWith('This project is archived: it reads as it was and takes no new result.', { classes: { title: 'text-destructive' } })
    expect(wrapper.find('button[data-action="resolve"]').exists()).toBe(true)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.emitted('decided')).toBeUndefined()
    expect(wrapper.emitted('merged')).toBeUndefined()
  })

  describe('a finding that was merged into another since the page read it', () => {
    const title = 'This finding was merged into another; record the decision on that one.'

    it.each([
      ['an act', async (wrapper: Mounted) => {
        await press(wrapper, 'resolve')
        await flushPromises()
      }],
      ['the form', async (wrapper: Mounted) => {
        await judge(wrapper, 'false')
      }],
    ])('says so for %s, records nothing and tells the page to read the finding again, which no other refusal does', async (_from, decide) => {
      fake.answer(post, problem(409, 'finding.merged', title))
      const wrapper = await panel()

      await decide(wrapper)

      expect(toast).toHaveBeenLastCalledWith(title, { classes: { title: 'text-destructive' } })
      expect(wrapper.emitted('merged')).toHaveLength(1)
      expect(wrapper.emitted('decided')).toBeUndefined()
      expect(verdict(wrapper).exists()).toBe(false)
    })
  })

  describe('a finding the page has moved on from', () => {
    it('names the project it was given in what it sends, not the route\'s', async () => {
      fake.answer('POST /v1/projects/other-project/findings/7/decisions', { status: 201, body: decision({}) })
      const wrapper = await panel({ project: 'other-project' })

      await judge(wrapper, 'true')

      expect(fake.made('POST /v1/projects/other-project/findings/7/decisions')).toHaveLength(1)
      expect(fake.made(post)).toHaveLength(0)
    })

    it('shows no toast, no Undo and no change for a decision that is answered after it went stale, and still reads the counts again', async () => {
      const release = held()
      fake.answer(post, { status: 201, body: decision({}) })
      const wrapper = await panel()
      await judge(wrapper, 'true')

      await wrapper.setProps({ stale: true })
      release()
      await flushPromises()

      expect(toast).not.toHaveBeenCalled()
      expect(wrapper.emitted('decided')).toBeUndefined()
      expect(verdict(wrapper).exists()).toBe(false)
      expect(fake.made('GET /v1/projects')).toHaveLength(1)
    })

    it('forgets the toasts it raised, and records nothing from an Undo pressed once it went stale', async () => {
      fake.answer(post, { status: 201, body: decision({}) })
      const wrapper = await panel()
      await judge(wrapper, 'true')
      const action = undoOf()

      await wrapper.setProps({ stale: true })
      action.onClick()
      await flushPromises()

      expect(toast.dismiss).toHaveBeenCalled()
      expect(fake.made(post)).toHaveLength(1)
    })

    it('forgets why the form was refused when the page moves on', async () => {
      fake.answer(post, problem(422, 'decision.invalid', 'No.'))
      const wrapper = await panel()
      await judge(wrapper, 'true')
      expect(wrapper.get('form [role="alert"]').text()).toBe('No.')

      await wrapper.setProps({ stale: true })
      await flushPromises()

      expect(wrapper.find('form [role="alert"]').exists()).toBe(false)
    })

    it('records nothing that is pressed while it is stale', async () => {
      fake.answer(post, { status: 201, body: decision({}) })
      const wrapper = await panel({ stale: true })

      await press(wrapper, 'resolve')
      await judge(wrapper, 'true')

      expect(fake.made(post)).toHaveLength(0)
    })

    it('takes nothing of the last finding to the one that comes in its place: no answer, no refusal, no choice', async () => {
      const release = held()
      fake.answer(post, { status: 201, body: decision({}) })
      const wrapper = await panel()
      await choose(wrapper, 'false')
      await judge(wrapper, 'true')

      await wrapper.setProps({ finding: { ...finding, number: 8 } })
      release()
      await flushPromises()

      expect(toast).not.toHaveBeenCalled()
      expect(wrapper.emitted('decided')).toBeUndefined()
      expect(verdict(wrapper).exists()).toBe(false)
      expect(wrapper.find('input[type="radio"]:checked').exists()).toBe(false)
      expect(buttons(wrapper).some(button => button.attributes('aria-busy') !== undefined)).toBe(false)
    })

    it('shows what holds of the finding it is read again with, and sends the decision that holds there', async () => {
      fake.answer(post, { status: 201, body: decision({ id: 'next' }) })
      const wrapper = await panel()

      await wrapper.setProps({ finding: judged })
      expect(verdict(wrapper).text()).toContain('Not exploitable: mitigated')
      await press(wrapper, 'again')
      await flushPromises()
      await judge(wrapper, 'true')

      expect(await fake.made(post)[0]!.json()).toMatchObject({ follows: 'ne' })
    })

    it('tells the page and the toast nothing of an answer that arrives after it was unmounted', async () => {
      const release = held()
      fake.answer(post, { status: 201, body: decision({}) })
      const wrapper = await panel()
      await judge(wrapper, 'true')

      wrapper.unmount()
      mounted = undefined
      release()
      await flushPromises()

      expect(toast).not.toHaveBeenCalled()
      expect(wrapper.emitted('decided')).toBeUndefined()
      expect(fake.made('GET /v1/projects')).toHaveLength(1)
    })
  })

  describe('a finding read again while its form is open', () => {
    const since = decision({ id: 'since', value: 'false', reason: 'wrong-claim', decider: { name: 'Ada' } })
    const judgedSince = { ...judged, judgement: { value: 'false' as const, reason: 'wrong-claim' }, decisions: [since] }

    it('closes the form Judge it again opened when another judgement was made meanwhile and nothing was chosen in it, so that who made it is read first', async () => {
      const wrapper = await panel({ finding: judged })
      await press(wrapper, 'again')
      await flushPromises()
      element(wrapper, 'choose').focus()

      await wrapper.setProps({ finding: judgedSince })
      await flushPromises()

      expect(wrapper.find('form').exists()).toBe(false)
      expect(verdict(wrapper).text()).toContain('Ada judged it')
      expect(document.activeElement).toBe(element(wrapper, 'again'))
      await press(wrapper, 'again')
      await flushPromises()
      expect(wrapper.findAll<HTMLInputElement>('input[type="radio"]').filter(radio => radio.element.checked)).toEqual([])
    })

    it('leaves the focus where a person has it when it is not in the form that closes', async () => {
      const wrapper = await panel({ finding: judged })
      await press(wrapper, 'again')
      await flushPromises()
      element(wrapper, 'suppress').focus()

      await wrapper.setProps({ finding: judgedSince })
      await flushPromises()

      expect(wrapper.find('form').exists()).toBe(false)
      expect(document.activeElement).toBe(element(wrapper, 'suppress'))
    })

    it('keeps the form and its choice when the read brings the judgement it held', async () => {
      const wrapper = await panel({ finding: judged })
      await press(wrapper, 'again')
      await flushPromises()
      await choose(wrapper, 'true')

      await wrapper.setProps({ finding: { ...judged, lifecycle: 'open' } })
      await flushPromises()

      expect(wrapper.find('form').exists()).toBe(true)
      expect(wrapper.get<HTMLInputElement>('input[type="radio"][value="true"]').element.checked).toBe(true)
    })
  })

  describe('someone else decided first', () => {
    const theirs = decision({ id: 'theirs', value: 'true', decider: { name: 'Ada' } })
    const newer = decision({ id: 'newer', value: 'not-exploitable', reason: 'mitigated', decider: { name: 'Bea' } })
    const judgedBy = (made: ReturnType<typeof decision>) => ({ ...finding, judgement: { value: made.value as 'true', ...(made.reason === undefined ? {} : { reason: made.reason }) }, decisions: [made] })
    const notice = (wrapper: Mounted) => wrapper.findAll('[data-slot="decided-first"] p').map(line => line.text())
    const note = (wrapper: Mounted) => wrapper.get<HTMLTextAreaElement>('textarea[id$="-note"]').element
    const radio = (wrapper: Mounted) => wrapper.findAll<HTMLInputElement>('input[type="radio"]').find(input => input.element.checked)?.element.value
    const button = (wrapper: Mounted) => element(wrapper, 'record').textContent!.trim()
    const bodies = () => Promise.all(fake.made(post).map(request => request.json()))

    // The whole of a false judgement: its reason, its place and its note.
    async function fill(wrapper: Mounted) {
      await choose(wrapper, 'false')
      wrapper.findAll('[role="radio"]')[1]!.element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await flushPromises()
      await wrapper.get('textarea[id$="-locations"]').setValue('src/a.ts:1-2')
      await wrapper.get('textarea[id$="-note"]').setValue('Checked in the router.')
    }

    function expectFilled(wrapper: Mounted) {
      expect(radio(wrapper)).toBe('false')
      expect(wrapper.findAll('[role="radio"]')[1]!.attributes('aria-checked')).toBe('true')
      expect(wrapper.get<HTMLTextAreaElement>('textarea[id$="-locations"]').element.value).toBe('src/a.ts:1-2')
      expect(note(wrapper).value).toBe('Checked in the router.')
    }

    async function record(wrapper: Mounted) {
      await press(wrapper, 'record')
      await flushPromises()
    }

    const typed = { axis: 'judgement', value: 'false', reason: 'checked-elsewhere', locations: ['src/a.ts:1-2'], note: 'Checked in the router.', run: 4 }

    it('keeps the form as typed, says theirs above its button in an alert, and records over theirs at the next press', async () => {
      fake.answer(post, conflict(theirs))
      const wrapper = await panel()
      await fill(wrapper)

      await record(wrapper)

      expectFilled(wrapper)
      expect(notice(wrapper)).toEqual(['Decided meanwhile: true, by Ada.', 'What you wrote is kept. Record it over that decision, or cancel.'])
      const alert = wrapper.get('form [role="alert"]').element
      expect(alert.compareDocumentPosition(element(wrapper, 'record')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      expect(button(wrapper)).toBe('Record it over that decision')
      expect(wrapper.find('[data-action="cancel"]').exists()).toBe(true)
      expect(toast).not.toHaveBeenCalled()
      expect(wrapper.emitted('decided')).toEqual([[theirs]])

      fake.answer(post, { status: 201, body: decision({ id: 'mine', value: 'false', reason: 'checked-elsewhere', locations: ['src/a.ts:1-2'], supersedes: 'theirs' }) })
      await record(wrapper)

      const [first, second] = await bodies()
      expect(first).not.toHaveProperty('follows')
      expect(second).toMatchObject({ ...typed, follows: 'theirs' })
      expect(wrapper.find('form').exists()).toBe(false)
      expect(verdict(wrapper).text()).toContain('False: checked elsewhere')
      expect(notice(wrapper)).toEqual([])
      expect(toast).toHaveBeenLastCalledWith('Recorded: false: checked elsewhere (1 location).', expect.anything())
    })

    it('shows the newer decision at a second conflict, and follows that one', async () => {
      fake.answer(post, conflict(theirs))
      const wrapper = await panel()
      await fill(wrapper)
      await record(wrapper)

      fake.answer(post, conflict(newer))
      await record(wrapper)

      expectFilled(wrapper)
      expect(notice(wrapper)[0]).toBe('Decided meanwhile: not exploitable: mitigated, by Bea.')
      fake.answer(post, { status: 201, body: decision({ id: 'mine', value: 'false', reason: 'checked-elsewhere' }) })
      await record(wrapper)

      expect((await bodies()).map(body => body.follows)).toEqual([undefined, 'theirs', 'newer'])
    })

    it('records nothing at Cancel, shows their decision, and opens the form blank the next time', async () => {
      fake.answer(post, conflict(theirs))
      const wrapper = await panel()
      await fill(wrapper)
      await record(wrapper)

      await press(wrapper, 'cancel')
      await flushPromises()

      expect(fake.made(post)).toHaveLength(1)
      expect(wrapper.find('form').exists()).toBe(false)
      expect(verdict(wrapper).text()).toContain('Ada judged it')
      expect(notice(wrapper)).toEqual([])
      await press(wrapper, 'again')
      await flushPromises()
      expect(radio(wrapper)).toBeUndefined()
      expect(notice(wrapper)).toEqual([])
      expect(button(wrapper)).toBe('Record the judgement')
    })

    it('leaves a blank form at Cancel when their decision set the finding back to undecided', async () => {
      fake.answer(post, conflict(decision({ id: 'back', value: 'undecided', decider: { name: 'Ada' } })))
      const wrapper = await panel({ finding: judged })
      await press(wrapper, 'again')
      await flushPromises()
      await fill(wrapper)
      await record(wrapper)
      expect(notice(wrapper)[0]).toBe('Decided meanwhile: undecided, by Ada.')

      await press(wrapper, 'cancel')
      await flushPromises()

      expect(radio(wrapper)).toBeUndefined()
      expect(wrapper.find('textarea').exists()).toBe(false)
      expect(notice(wrapper)).toEqual([])
      expect(wrapper.find('[data-action="cancel"]').exists()).toBe(false)
      expect(document.activeElement).toBe(element(wrapper, 'choose'))
    })

    it('reads the finding again when the conflict names no decision, says so, and names theirs once the read brings it', async () => {
      fake.answer(post, problem(409, 'decision.conflict', 'Someone decided this finding.'))
      const wrapper = await panel()
      await fill(wrapper)

      await record(wrapper)

      expect(wrapper.emitted('reread')).toHaveLength(1)
      expectFilled(wrapper)
      expect(notice(wrapper)).toEqual(['This finding was decided meanwhile.'])
      expect(button(wrapper)).toBe('Record it as false')
      expect(toast).not.toHaveBeenCalled()

      await wrapper.setProps({ finding: judgedBy(theirs) })
      await flushPromises()

      expectFilled(wrapper)
      expect(notice(wrapper)[0]).toBe('Decided meanwhile: true, by Ada.')
      expect(button(wrapper)).toBe('Record it over that decision')
    })

    it('records over nothing it has not shown: a read that brings no new decision leaves the next press following what was shown', async () => {
      fake.answer(post, problem(409, 'decision.conflict', 'Someone decided this finding.'))
      const wrapper = await panel()
      await fill(wrapper)
      await record(wrapper)

      await wrapper.setProps({ finding: { ...finding } })
      await flushPromises()
      await record(wrapper)

      expect(notice(wrapper)).toEqual(['This finding was decided meanwhile.'])
      expect((await bodies())[1]).not.toHaveProperty('follows')
    })

    it('keeps a chosen form when the finding is read again with another judgement, says theirs, and follows it, the caret where it was', async () => {
      fake.answer(post, { status: 201, body: decision({ id: 'mine', value: 'false' }) })
      const wrapper = await panel()
      await fill(wrapper)
      note(wrapper).focus()
      note(wrapper).setSelectionRange(3, 3)

      await wrapper.setProps({ finding: judgedBy(theirs) })
      await flushPromises()

      expectFilled(wrapper)
      expect(notice(wrapper)[0]).toBe('Decided meanwhile: true, by Ada.')
      expect(button(wrapper)).toBe('Record it over that decision')
      expect(document.activeElement).toBe(note(wrapper))
      expect(note(wrapper).selectionStart).toBe(3)

      await wrapper.setProps({ finding: judgedBy(newer) })
      await flushPromises()
      expect(notice(wrapper)[0]).toBe('Decided meanwhile: not exploitable: mitigated, by Bea.')
      await record(wrapper)

      expect((await bodies()).map(body => body.follows)).toEqual(['newer'])
    })

    it('moves no focus when a finding that is read again raises the notice, not even one the press left nowhere', async () => {
      const wrapper = await panel()
      await choose(wrapper, 'true')
      ;(document.activeElement as HTMLElement | null)?.blur()

      await wrapper.setProps({ finding: judgedBy(theirs) })
      await flushPromises()

      expect(notice(wrapper)).toHaveLength(2)
      expect(document.activeElement).toBe(document.body)
    })

    it('gives the button that records the focus after a press that left it nowhere', async () => {
      fake.answer(post, conflict(theirs))
      const wrapper = await panel()
      await fill(wrapper)
      ;(document.activeElement as HTMLElement | null)?.blur()

      await record(wrapper)

      expect(document.activeElement).toBe(element(wrapper, 'record'))
    })

    it('says nothing of a decision of its own that is read back before its answer', async () => {
      const release = held()
      const mine = decision({ id: 'mine', value: 'true' })
      fake.answer(post, { status: 201, body: mine })
      const wrapper = await panel()
      await choose(wrapper, 'true')
      void press(wrapper, 'record')
      await flushPromises()

      await wrapper.setProps({ finding: judgedBy(mine) })
      await flushPromises()

      expect(notice(wrapper)).toEqual([])
      expect(wrapper.find('form').exists()).toBe(true)
      release()
      await flushPromises()
      expect(verdict(wrapper).text()).toContain('True')
      expect(notice(wrapper)).toEqual([])
    })

    it('keeps the form through a judgement read while its decision is on its way, which its conflict then says', async () => {
      const release = held()
      fake.answer(post, conflict(theirs))
      const wrapper = await panel()
      await fill(wrapper)
      void press(wrapper, 'record')
      await flushPromises()

      await wrapper.setProps({ finding: judgedBy(theirs) })
      await flushPromises()
      expectFilled(wrapper)
      release()
      await flushPromises()

      expectFilled(wrapper)
      expect(notice(wrapper)[0]).toBe('Decided meanwhile: true, by Ada.')
    })

    // Neither failure says anything of theirs, which was read while the press was out: the end of the press says it.
    const refusals = () => mounted!.findAll('form p[role="alert"]').map(alert => alert.text())

    it('says theirs after a press of Judge it again that failed while another judgement was read, and follows it only once said', async () => {
      const release = held()
      fake.answer(post, () => {
        throw new TypeError('Failed to fetch')
      })
      const wrapper = await panel({ finding: judged })
      await press(wrapper, 'again')
      await flushPromises()
      await fill(wrapper)
      void press(wrapper, 'record')
      await flushPromises()

      await wrapper.setProps({ finding: judgedBy(theirs) })
      await flushPromises()
      expect(notice(wrapper)).toEqual([])
      release()
      await flushPromises()

      expectFilled(wrapper)
      expect(refusals()[0]).toBe('The decision did not reach the platform: Failed to fetch. Try again.')
      expect(notice(wrapper)[0]).toBe('Decided meanwhile: true, by Ada.')
      expect(button(wrapper)).toBe('Record it over that decision')
      platform.current = fake.fetch
      fake.answer(post, { status: 201, body: decision({ id: 'mine', value: 'false' }) })
      await record(wrapper)
      expect((await bodies()).map(body => body.follows)).toEqual(['ne', 'theirs'])
    })

    it('keeps an undecided form and what was typed through a judgement read during a press that failed, and says both', async () => {
      const release = held()
      fake.answer(post, problem(500, 'internal', 'The platform failed.'))
      const wrapper = await panel()
      await fill(wrapper)
      void press(wrapper, 'record')
      await flushPromises()

      await wrapper.setProps({ finding: judgedBy(theirs) })
      await flushPromises()
      release()
      await flushPromises()

      expectFilled(wrapper)
      expect(refusals()[0]).toBe('The platform failed.')
      expect(notice(wrapper)).toEqual(['Decided meanwhile: true, by Ada.', 'What you wrote is kept. Record it over that decision, or cancel.'])
      expect(button(wrapper)).toBe('Record it over that decision')
    })

    it.each([
      ['project.archived', 409],
      ['authz.denied', 403],
      ['project.not-found', 404],
      ['finding.not-found', 404],
      ['finding.merged', 409],
    ])('offers to record over theirs no more after %s, which no press gets past, and keeps what was typed', async (code, status) => {
      fake.answer(post, conflict(theirs))
      const wrapper = await panel()
      await fill(wrapper)
      await record(wrapper)

      fake.answer(post, problem(status, code, 'It cannot be recorded.'))
      await record(wrapper)

      expectFilled(wrapper)
      expect(notice(wrapper)).toEqual(['Decided meanwhile: true, by Ada.'])
      expect(button(wrapper)).toBe('Record it as false')
      expect(wrapper.find('[data-action="cancel"]').exists()).toBe(true)
    })

    // A click gives a button no focus in Safari: what was pressed is still where the focus belongs, never the button of a form
    // that was not.
    it('gives Resolve the focus when it is refused for good over a form that says theirs, and not the form\'s button', async () => {
      const wrapper = await panel()
      await fill(wrapper)
      await wrapper.setProps({ finding: judgedBy(theirs) })
      await flushPromises()
      ;(document.activeElement as HTMLElement | null)?.blur()

      fake.answer(post, problem(409, 'project.archived', 'It cannot be recorded.'))
      await press(wrapper, 'resolve')
      await flushPromises()

      expect(notice(wrapper)).toEqual(['Decided meanwhile: true, by Ada.'])
      expect(document.activeElement).toBe(element(wrapper, 'resolve'))
    })

    it('goes on offering it after a refusal that another press may get past', async () => {
      fake.answer(post, conflict(theirs))
      const wrapper = await panel()
      await fill(wrapper)
      await record(wrapper)

      fake.answer(post, problem(500, 'internal', 'The platform failed.'))
      await record(wrapper)

      expect(notice(wrapper)).toHaveLength(2)
      expect(button(wrapper)).toBe('Record it over that decision')
    })

    it('says once, in the alert, that someone decided first what Set undecided lost to while a choice is held in the form', async () => {
      fake.answer(post, conflict(theirs))
      const wrapper = await panel({ finding: judged })
      await press(wrapper, 'again')
      await flushPromises()
      await fill(wrapper)

      await press(wrapper, 'undecided')
      await flushPromises()

      expectFilled(wrapper)
      expect(notice(wrapper)[0]).toBe('Decided meanwhile: true, by Ada.')
      expect(toast).not.toHaveBeenCalled()
    })

    it.each([
      ['Resolve', 'resolve', finding, decision({ id: 'w', axis: 'lifecycle', value: 'resolved', decider: { name: 'Ada' } })],
      ['Reopen', 'reopen', judged, decision({ id: 'w', axis: 'lifecycle', value: 'open', decider: { name: 'Ada' } })],
      ['Lift', 'lift', holding, suppressed({ id: 'w', value: 'none', decider: { name: 'Ada' } })],
      ['Set undecided', 'undecided', judged, decision({ id: 'w', value: 'true', decider: { name: 'Ada' } })],
    ])('says in a toast, as before, that someone decided first what %s was pressed on, which holds nothing typed', async (_name, action, given, winner) => {
      fake.answer(post, conflict(winner))
      const wrapper = await panel({ finding: given })

      await press(wrapper, action)
      await flushPromises()

      expect(toast).toHaveBeenLastCalledWith('Someone else decided this finding since you opened it: the page now shows their decision.', { classes: { title: 'text-destructive' } })
      expect(notice(wrapper)).toEqual([])
      expect(wrapper.text()).not.toContain('Record it over that decision')
    })

    it('shows none of it once the page moved on to another finding', async () => {
      fake.answer(post, conflict(theirs))
      const wrapper = await panel()
      await fill(wrapper)
      await record(wrapper)

      await wrapper.setProps({ stale: true })
      await flushPromises()
      expect(notice(wrapper)).toEqual([])

      await wrapper.setProps({ finding: { ...finding, number: 8 }, stale: false })
      await flushPromises()
      expect(notice(wrapper)).toEqual([])
      expect(radio(wrapper)).toBeUndefined()
      expect(button(wrapper)).toBe('Record the judgement')
    })

    it('drops it when the finding may no longer be decided, and does not bring it back', async () => {
      fake.answer(post, conflict(theirs))
      const wrapper = await panel()
      await fill(wrapper)
      await record(wrapper)

      await wrapper.setProps({ archived: true })
      await flushPromises()
      expect(notice(wrapper)).toEqual([])
      expect(wrapper.find('form').exists()).toBe(false)

      await wrapper.setProps({ archived: false })
      await flushPromises()
      expect(notice(wrapper)).toEqual([])
      expect(verdict(wrapper).text()).toContain('Ada judged it')
    })
  })

  describe('focus', () => {
    it('goes to Judge it again once a judgement is recorded from the form', async () => {
      fake.answer(post, { status: 201, body: decision({}) })
      const wrapper = await panel()
      element(wrapper, 'record').focus()

      await judge(wrapper, 'true')

      expect(document.activeElement).toBe(element(wrapper, 'again'))
    })

    it('goes there too when the press left the focus on the page\'s container, as Safari\'s click on a button does', async () => {
      fake.answer(post, { status: 201, body: decision({}) })
      const main = container()
      const wrapper = await panel()
      await choose(wrapper, 'true')
      main.focus()

      await press(wrapper, 'record')
      await flushPromises()

      expect(document.activeElement).toBe(element(wrapper, 'again'))
    })

    it('leaves the focus where a person has put it since', async () => {
      const release = held()
      fake.answer(post, { status: 201, body: decision({}) })
      const wrapper = await panel()
      await judge(wrapper, 'true')
      element(wrapper, 'resolve').focus()

      release()
      await flushPromises()

      expect(document.activeElement).toBe(element(wrapper, 'resolve'))
    })

    it('goes from Resolve to Reopen and back', async () => {
      fake.answer(post, { status: 201, body: decision({ axis: 'lifecycle', value: 'resolved' }) })
      const wrapper = await panel()
      element(wrapper, 'resolve').focus()

      await press(wrapper, 'resolve')
      await flushPromises()
      expect(document.activeElement).toBe(element(wrapper, 'reopen'))

      fake.answer(post, { status: 201, body: decision({ id: 'again', axis: 'lifecycle', value: 'open' }) })
      await press(wrapper, 'reopen')
      await flushPromises()
      expect(document.activeElement).toBe(element(wrapper, 'resolve'))
    })

    it('goes to the first choice when Set undecided was pressed, since no judgement holds then', async () => {
      fake.answer(post, { status: 201, body: decision({ value: 'undecided' }) })
      const wrapper = await panel({ finding: { ...finding, judgement: { value: 'true' } } })
      element(wrapper, 'undecided').focus()

      await press(wrapper, 'undecided')
      await flushPromises()

      expect(document.activeElement).toBe(element(wrapper, 'choose'))
    })

    it('stays on the button that records after the form\'s conflict, and goes to Judge it again when Cancel puts their judgement where the form was', async () => {
      fake.answer(post, conflict(decision({ id: 'winner', value: 'true', decider: { name: 'Ada' } })))
      const wrapper = await panel()
      element(wrapper, 'record').focus()

      await judge(wrapper, 'true')

      expect(document.activeElement).toBe(element(wrapper, 'record'))
      await press(wrapper, 'cancel')
      await flushPromises()

      expect(document.activeElement).toBe(element(wrapper, 'again'))
    })

    it('leaves the focus where it is when the pressed button is still there after a conflict, and never leaves it on the body', async () => {
      fake.answer(post, conflict(decision({ id: 'winner', axis: 'lifecycle', value: 'open', decider: { name: 'Ada' } })))
      const wrapper = await panel()
      element(wrapper, 'resolve').focus()

      await press(wrapper, 'resolve')
      await flushPromises()

      expect(document.activeElement).toBe(element(wrapper, 'resolve'))
    })

    it.each([
      ['a lifecycle decision', 'resolve', decision({ axis: 'lifecycle', value: 'resolved' }), decision({ id: 'back', axis: 'lifecycle', value: 'open' }), 'resolve'],
      ['a judgement', 'record', decision({}), decision({ id: 'back', value: 'undecided' }), 'choose'],
    ])('returns from an Undo of %s, pressed in a toast that goes, to where it was made', async (_name, pressed, made, back, lands) => {
      fake.answer(post, { status: 201, body: made })
      const wrapper = await panel()
      if (pressed === 'record') {
        await judge(wrapper, 'true')
      } else {
        await press(wrapper, pressed)
        await flushPromises()
      }
      expect(document.activeElement).not.toBe(document.body)

      // The toast's button held the focus, and its toast is replaced when it answers.
      const inToast = document.createElement('button')
      document.body.append(inToast)
      inToast.setAttribute('data-sonner-toast', '')
      inToast.focus()
      fake.answer(post, { status: 201, body: back })
      undoOf().onClick()
      await flushPromises()

      expect(document.activeElement).toBe(element(wrapper, lands))
    })
  })
})
