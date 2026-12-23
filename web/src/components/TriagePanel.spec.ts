import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import TriagePanel from './TriagePanel.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

// The suppress dialog loads on the first ask: a spec holds that load back with a gate, to see the card while it is on its way, and
// makes it fail with the failure the loader throws when the gate opens.
const dialogLoad = vi.hoisted(() => ({ gate: undefined as undefined | Promise<void>, failure: undefined as undefined | Error, calls: 0 }))

vi.mock('~/lib/suppress-dialog', async (original) => {
  const module = await original<typeof import('~/lib/suppress-dialog')>()
  return {
    ...module,
    async loadSuppressDialog() {
      dialogLoad.calls++
      await dialogLoad.gate
      if (dialogLoad.failure !== undefined) {
        throw dialogLoad.failure
      }
      return module.loadSuppressDialog()
    },
  }
})

// The two dialogs of a reason load on the first ask, as the suppress dialog does, and a spec holds them back the same way.
const reasonLoad = vi.hoisted(() => ({ gate: undefined as undefined | Promise<void>, failure: undefined as undefined | Error, calls: 0 }))

vi.mock('~/lib/reason-dialogs', async (original) => {
  const module = await original<typeof import('~/lib/reason-dialogs')>()
  return {
    ...module,
    async loadReasonDialogs() {
      reasonLoad.calls++
      await reasonLoad.gate
      if (reasonLoad.failure !== undefined) {
        throw reasonLoad.failure
      }
      return module.loadReasonDialogs()
    },
  }
})

type Finding = components['schemas']['FindingPage']
type Decision = components['schemas']['Decision']

const post = 'POST /v1/projects/example-project/findings/7/decisions'
const decision = (extra: Partial<Decision>): Decision => ({ id: 'made', axis: 'judgement', value: 'true', createdAt: '2026-12-05T12:00:00Z', decider: { name: 'Tess' }, deciderType: 'person', ...extra })

const finding: Finding = {
  number: 7,
  profile: 'security',
  file: 'src/db/query.ts',
  category: 'injection',
  fingerprint: '1a2b3c4d5e6f7081:1',
  firstRun: 2,
  lastRun: 4,
  runs: 3,
  judgement: { value: 'undecided' },
  lifecycle: 'open',
  suppression: { value: 'none' },
  decisions: [],
  history: [],
  neighbours: { total: 1 },
  aliases: [],
  occurrence: { list: 'kept', summary: 'The claim.', line: 88, run: { number: 4, view: 'full' }, votes: [] },
}

const judged: Finding = {
  ...finding,
  judgement: { value: 'not-exploitable', reason: 'mitigated' },
  lifecycle: 'resolved',
  decisions: [
    decision({ id: 'ne', value: 'not-exploitable', reason: 'mitigated', expiresAt: '2027-06-03T11:00:00Z' }),
    decision({ id: 'resolved', axis: 'lifecycle', value: 'resolved' }),
  ],
}

let fake: ReturnType<typeof fakePlatform>
let mounted: ReturnType<typeof mount> | undefined

async function panel(props: { finding?: Finding, project?: string, stale?: boolean, canDecide?: boolean, role?: string, archived?: boolean } = {}) {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/projects/:project/findings/:finding', component: { render: () => null } }] })
  await router.push('/projects/example-project/findings/7')
  mounted = mount(TriagePanel, { props: { finding, project: 'example-project', canDecide: true, role: 'triager', ...props }, global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return mounted
}

const buttons = (wrapper: ReturnType<typeof mount>) => wrapper.findAll('button[data-action]')
const names = (wrapper: ReturnType<typeof mount>) => buttons(wrapper).map(button => button.text())
const press = (wrapper: ReturnType<typeof mount>, action: string) => wrapper.get(`button[data-action="${action}"]`).trigger('click')
const dialogButton = (name: string) => [...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(candidate => candidate.textContent?.trim() === name)!
function undoOf(call = -1) {
  const options = vi.mocked(toast).mock.calls.at(call)?.[1] as { action: { label: string, onClick: () => void } } | undefined
  return options!.action
}

// The dialog's code is read once, before the specs: a card's first ask, which every spec makes on a card of its own, then finds
// it in the module cache and opens it as soon as the card has settled. The specs that look at the load itself hold it back with the gate.
beforeAll(async () => {
  await Promise.all([import('~/components/SuppressDialog.vue'), import('~/components/WhyFalseDialog.vue'), import('~/components/WhyNotExploitableDialog.vue')])
})

beforeEach(() => {
  dialogLoad.gate = undefined
  dialogLoad.failure = undefined
  dialogLoad.calls = 0
  reasonLoad.gate = undefined
  reasonLoad.failure = undefined
  reasonLoad.calls = 0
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

describe('triagePanel', () => {
  it('shows the judgement as a badge, the lifecycle, and the buttons of what can be decided', async () => {
    const wrapper = await panel()

    expect(wrapper.get('h2').text()).toBe('Triage')
    expect(wrapper.text()).toContain('Judgement')
    expect(wrapper.get('dd').text()).toBe('undecided')
    expect(wrapper.text()).toContain('Lifecycle')
    expect(wrapper.findAll('dd')[1]!.text()).toBe('open')
    expect(names(wrapper)).toEqual(['Mark true', 'Mark false…', 'Mark not exploitable…', 'Suppress', 'Resolve'])
  })

  it('stacks the judgement and the lifecycle in one column at 375 px, a label over its words', async () => {
    const wrapper = await panel()

    expect(wrapper.get('dl').classes()).toEqual(expect.arrayContaining(['grid-cols-1', 'sm:grid-cols-[6rem_minmax(0,1fr)]']))
  })

  it('says when a not exploitable judgement expires, and that a finding is resolved, and offers to reopen it', async () => {
    const wrapper = await panel({ finding: judged })

    expect(wrapper.get('dd').text()).toBe('not exploitable: mitigated expires 2027-06-03')
    expect(wrapper.findAll('dd')[1]!.text()).toBe('resolved')
    expect(names(wrapper)).toEqual(['Mark true', 'Mark false…', 'Set back to undecided', 'Suppress', 'Reopen'])
  })

  it('says a not exploitable judgement that has no date never expires, which only an admin\'s decision is', async () => {
    const never: Finding = { ...judged, decisions: [decision({ id: 'ne', value: 'not-exploitable', reason: 'mitigated' }), decision({ id: 'resolved', axis: 'lifecycle', value: 'resolved' })] }
    const wrapper = await panel({ finding: never })

    expect(wrapper.get('dd').text()).toBe('not exploitable: mitigated never expires')
  })

  it('says nothing of an expiry for a judgement that is not not exploitable, which has no date either', async () => {
    const wrapper = await panel({ finding: { ...finding, judgement: { value: 'true' }, decisions: [decision({ id: 't', value: 'true' })] } })

    expect(wrapper.get('dd').text()).toBe('true')
  })

  it('sets the button of the current judgement aside for Set back to undecided', async () => {
    const wrapper = await panel({ finding: { ...finding, judgement: { value: 'true' } } })

    expect(names(wrapper)).toEqual(['Mark false…', 'Mark not exploitable…', 'Set back to undecided', 'Suppress', 'Resolve'])
  })

  it('tells a viewer which roles can triage and draws no button, with the judgement still shown', async () => {
    const wrapper = await panel({ canDecide: false, role: 'viewer' })

    expect(wrapper.text()).toContain('Your role, viewer, cannot triage: a triager or an admin can.')
    expect(buttons(wrapper)).toEqual([])
    expect(wrapper.get('dd').text()).toBe('undecided')
  })

  it('draws a hidden character of a role as the text it is', async () => {
    const wrapper = await panel({ canDecide: false, role: `view${String.fromCharCode(0x202E)}er` })

    expect(wrapper.text()).toContain('Your role, view<U+202E>er, cannot triage')
  })

  it('draws no button for an archived project and says nothing of a role', async () => {
    const wrapper = await panel({ archived: true })

    expect(buttons(wrapper)).toEqual([])
    expect(wrapper.text()).not.toContain('Your role')
  })

  it('disables every button while a decision is recorded, and the pressed one says Recording… with a spinner that stops under reduced motion', async () => {
    let release = () => {}
    platform.current = async (request) => {
      if (request.method === 'POST') {
        await new Promise<void>((resolve) => {
          release = resolve
        })
      }
      return fake.fetch(request)
    }
    fake.answer(post, { status: 201, body: decision({}) })
    const wrapper = await panel()

    void press(wrapper, 'resolve')
    await flushPromises()

    expect(buttons(wrapper).every(button => button.attributes('aria-disabled') === 'true' && button.attributes('aria-busy') === 'true' && button.attributes('disabled') === undefined)).toBe(true)
    const pressed = wrapper.get('button[data-action="resolve"]')
    expect(pressed.text()).toBe('Recording…')
    expect(pressed.get('svg').classes()).toEqual(expect.arrayContaining(['animate-spin', 'motion-reduce:animate-none']))
    expect(pressed.get('svg').attributes('aria-hidden')).toBe('true')
    expect(wrapper.get('button[data-action="true"]').text()).toBe('Mark true')
    release()
    await flushPromises()
    expect(buttons(wrapper).some(button => button.attributes('aria-disabled') !== undefined)).toBe(false)
  })

  it('records a decision at once: the card says it, the page is told, and the toast names it with Undo', async () => {
    fake.answer(post, { status: 201, body: decision({}) })
    const wrapper = await panel()

    await press(wrapper, 'true')
    await flushPromises()

    expect(await fake.made(post)[0]!.json()).toMatchObject({ axis: 'judgement', value: 'true', run: 4, elapsedMs: expect.any(Number) })
    expect(wrapper.get('dd').text()).toBe('true')
    expect(names(wrapper)).toEqual(['Mark false…', 'Mark not exploitable…', 'Set back to undecided', 'Suppress', 'Resolve'])
    expect(wrapper.emitted('decided')).toEqual([[decision({})]])
    expect(toast).toHaveBeenLastCalledWith('Recorded: true.', expect.objectContaining({ icon: expect.anything(), action: expect.objectContaining({ label: 'Undo' }), duration: 8000 }))
    expect(fake.made('GET /v1/projects')).toHaveLength(1)
  })

  it('takes a decision back with Undo, which follows it and records what it replaced, and says so with no Undo of its own', async () => {
    fake.answer(post, { status: 201, body: decision({}) })
    const wrapper = await panel()
    await press(wrapper, 'true')
    await flushPromises()

    fake.answer(post, { status: 201, body: decision({ id: 'back', value: 'undecided', supersedes: 'made' }) })
    undoOf().onClick()
    await flushPromises()

    expect(await fake.made(post)[1]!.json()).toEqual({ axis: 'judgement', value: 'undecided', follows: 'made', run: 4 })
    expect(wrapper.get('dd').text()).toBe('undecided')
    expect(toast).toHaveBeenLastCalledWith('Recorded: undecided.', expect.anything())
    expect(wrapper.emitted('decided')).toHaveLength(2)
    expect(fake.made('GET /v1/projects')).toHaveLength(2)
  })

  it('records an Undo of a lifecycle decision as the finding\'s opening again', async () => {
    fake.answer(post, { status: 201, body: decision({ id: 'closed', axis: 'lifecycle', value: 'resolved' }) })
    const wrapper = await panel()
    await press(wrapper, 'resolve')
    await flushPromises()
    expect(names(wrapper).at(-1)).toBe('Reopen')

    fake.answer(post, { status: 201, body: decision({ id: 'again', axis: 'lifecycle', value: 'open' }) })
    undoOf().onClick()
    await flushPromises()

    expect(await fake.made(post)[1]!.json()).toEqual({ axis: 'lifecycle', value: 'open', follows: 'closed', run: 4 })
    expect(names(wrapper).at(-1)).toBe('Resolve')
    expect(toast).toHaveBeenLastCalledWith('Recorded: reopened.', expect.anything())
  })

  it('shows the decision that won after a conflict, from what the platform sent, with no second request', async () => {
    const winner = decision({ id: 'winner', value: 'false', reason: 'wrong-claim', decider: { name: 'Ada' } })
    fake.answer(post, { status: 409, body: { type: 'about:blank', title: 'Someone decided this finding.', status: 409, code: 'decision.conflict', current: winner } })
    const wrapper = await panel()

    await press(wrapper, 'true')
    await flushPromises()

    expect(toast).toHaveBeenLastCalledWith('Someone else decided this finding since you opened it: the page now shows their decision.', { classes: { title: 'text-destructive' } })
    expect(wrapper.get('dd').text()).toBe('false: wrong claim')
    expect(wrapper.emitted('decided')).toEqual([[winner]])
    expect(fake.requests.map(request => `${request.method} ${new URL(request.url).pathname}`)).toEqual([post])
  })

  it('says a refusal the platform made in its own words, and keeps the card as it was', async () => {
    fake.answer(post, problem(409, 'project.archived', 'This project is archived: it reads as it was and takes no new result.'))
    const wrapper = await panel()

    await press(wrapper, 'true')
    await flushPromises()

    expect(toast).toHaveBeenLastCalledWith('This project is archived: it reads as it was and takes no new result.', { classes: { title: 'text-destructive' } })
    expect(wrapper.get('dd').text()).toBe('undecided')
    expect(wrapper.emitted('decided')).toBeUndefined()
    expect(wrapper.emitted('merged')).toBeUndefined()
  })

  describe('a finding that was merged into another since the page read it', () => {
    const title = 'This finding was merged into another; record the decision on that one.'

    it('says so, records nothing and tells the page to read the finding again, which no other refusal does', async () => {
      fake.answer(post, problem(409, 'finding.merged', title))
      const wrapper = await panel()

      await press(wrapper, 'true')
      await flushPromises()

      expect(toast).toHaveBeenLastCalledWith(title, { classes: { title: 'text-destructive' } })
      expect(wrapper.emitted('merged')).toHaveLength(1)
      expect(wrapper.emitted('decided')).toBeUndefined()
      expect(wrapper.get('dd').text()).toBe('undecided')
    })

    it('closes the dialog a reason was asked in, which any other refusal keeps open, and tells the page', async () => {
      fake.answer(post, problem(409, 'finding.merged', title))
      const wrapper = await panel()
      await press(wrapper, 'false')
      await flushPromises()
      document.body.querySelector<HTMLElement>('[role="dialog"] [role="radio"]')!.click()
      await flushPromises()

      dialogButton('Record false').click()
      await flushPromises()

      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
      expect(toast).toHaveBeenLastCalledWith(title, { classes: { title: 'text-destructive' } })
      expect(wrapper.emitted('merged')).toHaveLength(1)
      expect(wrapper.get('dd').text()).toBe('undecided')
    })
  })

  describe('the dialogs', () => {
    it('opens Why false? from its button, records the reason in it and closes it', async () => {
      fake.answer(post, { status: 201, body: decision({ value: 'false', reason: 'wrong-claim' }) })
      const wrapper = await panel()

      await press(wrapper, 'false')
      await flushPromises()
      expect(document.body.querySelector('[role="dialog"]')).not.toBeNull()
      document.body.querySelector<HTMLElement>('[role="dialog"] [role="radio"]')!.click()
      await flushPromises()
      dialogButton('Record false').click()
      await flushPromises()

      expect(await fake.made(post)[0]!.json()).toMatchObject({ axis: 'judgement', value: 'false', reason: 'wrong-claim', run: 4 })
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
      expect(wrapper.get('dd').text()).toBe('false: wrong claim')
      expect(toast).toHaveBeenLastCalledWith('Recorded: false: wrong claim.', expect.anything())
    })

    it('opens Why not exploitable? and keeps it open, with the platform\'s words under its field, when the platform refuses', async () => {
      fake.answer(post, problem(422, 'decision.invalid', 'A not exploitable judgement needs its reason.'))
      const wrapper = await panel()

      await press(wrapper, 'not-exploitable')
      await flushPromises()
      document.body.querySelector<HTMLElement>('[role="dialog"] [role="radio"]')!.click()
      await flushPromises()
      dialogButton('Record not exploitable').click()
      await flushPromises()

      expect(document.body.querySelector('[role="dialog"] [role="alert"]')?.textContent).toBe('A not exploitable judgement needs its reason.')
      expect(toast).not.toHaveBeenCalled()
      expect(wrapper.get('dd').text()).toBe('undecided')
    })

    it('says in Why not exploitable? how many days the organization has set it to hold', async () => {
      fake.answer('GET /v1/settings/triage', { body: { notExploitableDays: 45, suppressionDays: 180 } })
      const wrapper = await panel()

      await press(wrapper, 'not-exploitable')
      await flushPromises()

      expect(document.body.querySelector('[role="dialog"]')!.textContent).toContain('It expires after 45 days, then reads undecided again.')
    })

    it('forgets a refusal when the dialog is opened again, and closes on Cancel with the focus back on its button', async () => {
      fake.answer(post, problem(422, 'decision.invalid', 'No.'))
      const wrapper = await panel()
      await press(wrapper, 'false')
      await flushPromises()
      document.body.querySelector<HTMLElement>('[role="dialog"] [role="radio"]')!.click()
      await flushPromises()
      dialogButton('Record false').click()
      await flushPromises()
      expect(document.body.querySelector('[role="dialog"] [role="alert"]')).not.toBeNull()

      dialogButton('Cancel').click()
      await flushPromises()
      await press(wrapper, 'false')
      await flushPromises()

      expect(document.body.querySelector('[role="dialog"]')).not.toBeNull()
      expect(document.body.querySelector('[role="dialog"] [role="alert"]')).toBeNull()
    })
  })

  describe('the dialogs of a reason, loaded when the first is asked for', () => {
    const dialog = () => document.body.querySelector<HTMLElement>('[role="dialog"]')

    it('reads them once, on the first ask of either, and opens each as it is asked', async () => {
      const wrapper = await panel()
      expect(reasonLoad.calls).toBe(0)

      await press(wrapper, 'false')
      await flushPromises()
      expect(reasonLoad.calls).toBe(1)
      expect(dialog()!.querySelector('h2')!.textContent).toBe('Why false?')
      dialogButton('Cancel').click()
      await flushPromises()

      await press(wrapper, 'not-exploitable')
      await flushPromises()
      expect(reasonLoad.calls).toBe(1)
      expect(dialog()!.querySelector('h2')!.textContent).toBe('Why not exploitable?')
    })

    it('says Loading the dialog… in a toast once the load has taken 300 ms, which goes when the dialog opens, and opens it', async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
      let open!: () => void
      reasonLoad.gate = new Promise<void>((resolve) => {
        open = resolve
      })
      const wrapper = await panel()

      void press(wrapper, 'false')
      await vi.advanceTimersByTimeAsync(299)
      expect(toast).not.toHaveBeenCalled()
      await vi.advanceTimersByTimeAsync(1)
      expect(toast).toHaveBeenLastCalledWith('Loading the dialog…', expect.anything())
      expect(dialog()).toBeNull()

      open()
      await vi.advanceTimersByTimeAsync(0)
      await flushPromises()
      vi.useRealTimers()

      expect(toast.dismiss).toHaveBeenCalled()
      expect(dialog()).not.toBeNull()
    })

    it('says the dialog did not load, with a Reload that loads it again, and leaves the focus on the button that asked', async () => {
      reasonLoad.failure = new Error('the chunk is gone')
      const wrapper = await panel()
      const opener = wrapper.get('button[data-action="not-exploitable"]').element as HTMLElement
      opener.focus()

      await press(wrapper, 'not-exploitable')
      await flushPromises()

      expect(toast).toHaveBeenLastCalledWith('The dialog did not load: the chunk is gone Reload to try again.', expect.objectContaining({ action: expect.objectContaining({ label: 'Reload' }) }))
      expect(dialog()).toBeNull()
      expect(document.activeElement).toBe(opener)

      reasonLoad.failure = undefined
      const reload = (vi.mocked(toast).mock.lastCall![1] as { action: { onClick: () => void } }).action
      reload.onClick()
      await flushPromises()

      expect(reasonLoad.calls).toBe(2)
      expect(dialog()!.querySelector('h2')!.textContent).toBe('Why not exploitable?')
    })

    it('gives the focus to the button that asked when the load fails after the person left it for nothing', async () => {
      reasonLoad.failure = new Error('the chunk is gone')
      const wrapper = await panel()
      const opener = wrapper.get('button[data-action="false"]').element as HTMLElement
      opener.blur()

      await press(wrapper, 'false')
      await flushPromises()

      expect(document.activeElement).toBe(opener)
    })

    it('opens the dialog asked for last when the person asks for another while the first is loading', async () => {
      let open!: () => void
      reasonLoad.gate = new Promise<void>((resolve) => {
        open = resolve
      })
      const wrapper = await panel()

      void press(wrapper, 'false')
      await flushPromises()
      await press(wrapper, 'suppress')
      await flushPromises()
      expect(dialog()!.querySelector('h2')!.textContent).toBe('Suppress #7')
      open()
      await flushPromises()

      expect(dialog()!.querySelector('h2')!.textContent).toBe('Suppress #7')
      expect(document.body.querySelectorAll('[role="dialog"]')).toHaveLength(1)
    })

    it('drops the dialog that was asked for when the card goes stale before it has loaded', async () => {
      let open!: () => void
      reasonLoad.gate = new Promise<void>((resolve) => {
        open = resolve
      })
      const wrapper = await panel()

      void press(wrapper, 'false')
      await flushPromises()
      await wrapper.setProps({ stale: true })
      open()
      await flushPromises()

      expect(dialog()).toBeNull()
    })
  })

  describe('the suppression', () => {
    const suppressed = (extra: Partial<Decision> = {}) => decision({ id: 's', axis: 'suppression', value: 'suppressed', recheck: 'row', expiresAt: '2027-06-09T11:00:00Z', ...extra })
    const holding: Finding = { ...finding, suppression: { value: 'suppressed' }, decisions: [suppressed()] }
    const expired: Finding = { ...finding, suppression: { value: 'none', expired: { on: '2026-12-01T11:00:00Z' } }, decisions: [suppressed({ expiresAt: '2026-12-01T11:00:00Z' })] }
    const dialog = () => document.body.querySelector<HTMLElement>('[role="dialog"]')

    it('offers Suppress beside the judgement\'s buttons, and adds no line of its own to the card', async () => {
      const wrapper = await panel()

      expect(wrapper.findAll('dt').map(term => term.text())).toEqual(['Judgement', 'Lifecycle'])
      expect(names(wrapper)).toContain('Suppress')
      expect(wrapper.get('button[data-action="suppress"]').element.nextElementSibling).toBe(wrapper.get('button[data-action="resolve"]').element)
    })

    it('offers to lift a suppression in place of Suppress', async () => {
      const wrapper = await panel({ finding: holding })

      expect(wrapper.findAll('dt').map(term => term.text())).toEqual(['Judgement', 'Lifecycle'])
      expect(names(wrapper)).toEqual(['Mark true', 'Mark false…', 'Mark not exploitable…', 'Lift the suppression', 'Resolve'])
    })

    it('offers Suppress again once the days of a suppression were over', async () => {
      const wrapper = await panel({ finding: expired })
      expect(names(wrapper)).toContain('Suppress')
      expect(names(wrapper)).not.toContain('Lift the suppression')
    })

    it('loads the dialog on the first ask, opens it titled with the finding, and records the re-check chosen in it', async () => {
      fake.answer(post, { status: 201, body: suppressed({ id: 'made' }) })
      const wrapper = await panel()
      expect(dialogLoad.calls).toBe(0)

      await press(wrapper, 'suppress')
      await flushPromises()

      expect(dialogLoad.calls).toBe(1)
      expect(dialog()!.querySelector('h2')!.textContent).toBe('Suppress #7')
      dialogButton('Suppress').click()
      await flushPromises()

      expect(await fake.made(post)[0]!.json()).toEqual({ axis: 'suppression', value: 'suppressed', recheck: 'row', run: 4, elapsedMs: expect.any(Number) })
      expect(dialog()).toBeNull()
      expect(names(wrapper)).toContain('Lift the suppression')
      expect(wrapper.emitted('decided')).toEqual([[suppressed({ id: 'made' })]])
      expect(toast).toHaveBeenLastCalledWith('Recorded: suppressed.', expect.not.objectContaining({ action: expect.anything() }))
    })

    it('reads the dialog once, and opens it at once the next time', async () => {
      const wrapper = await panel()

      await press(wrapper, 'suppress')
      await flushPromises()
      dialogButton('Cancel').click()
      await flushPromises()
      await press(wrapper, 'suppress')
      await flushPromises()

      expect(dialogLoad.calls).toBe(1)
      expect(dialog()).not.toBeNull()
    })

    it('puts the focus back on Suppress when the dialog closes on Cancel or Escape', async () => {
      const wrapper = await panel()
      const opener = wrapper.get('button[data-action="suppress"]').element as HTMLElement
      opener.focus()

      await press(wrapper, 'suppress')
      await flushPromises()
      dialogButton('Cancel').click()
      await flushPromises()
      expect(document.activeElement).toBe(opener)

      await press(wrapper, 'suppress')
      await flushPromises()
      dialog()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await flushPromises()
      expect(dialog()).toBeNull()
      expect(document.activeElement).toBe(opener)
    })

    it('puts the focus on Lift the suppression when the button that was pressed has gone', async () => {
      fake.answer(post, { status: 201, body: suppressed() })
      const wrapper = await panel()
      await press(wrapper, 'suppress')
      await flushPromises()

      dialogButton('Suppress').click()
      await flushPromises()

      expect(document.activeElement).toBe(wrapper.get('button[data-action="lift"]').element)
    })

    it.each([['suppress'], ['not-exploitable']])('offers a decision that never expires to an admin of the finding\'s project alone, in the dialog of %s', async (action) => {
      const { me } = useSession()
      const { list } = useProjects()
      const project = { slug: 'example-project', name: 'Example project', defaultBranch: 'main', role: 'admin' as const, permissions: ['settings.write'] }
      me.value = { name: 'Olga', issuerHost: 'sso.example.com', subject: 'olga', mode: 'oidc', role: '', permissions: [], projects: 2, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }
      list.value = [project, { ...project, slug: 'other', role: 'viewer', permissions: [] }] as typeof list.value

      const wrapper = await panel()
      await press(wrapper, action)
      await flushPromises()
      expect(dialog()!.textContent).toContain('Never expire')

      list.value = [{ ...project, role: 'triager', permissions: [] }, { ...project, slug: 'other' }] as typeof list.value
      await flushPromises()
      expect(dialog()!.textContent).not.toContain('Never expire')
    })

    it('keeps the dialog open, with the platform\'s words under the re-checks, when the platform refuses', async () => {
      fake.answer(post, problem(403, 'decision.never-needs-admin', 'Only an admin decides that a decision never expires.'))
      const wrapper = await panel()
      await press(wrapper, 'suppress')
      await flushPromises()

      dialogButton('Suppress').click()
      await flushPromises()

      expect(dialog()!.querySelector('[role="alert"]')!.textContent).toBe('Only an admin decides that a decision never expires.')
      expect(toast).not.toHaveBeenCalled()
      expect(wrapper.emitted('decided')).toBeUndefined()
      expect(names(wrapper)).toContain('Suppress')
    })

    it('lifts a suppression at once, following the decision that holds it, and says so with no Undo', async () => {
      fake.answer(post, { status: 201, body: decision({ id: 'lifted', axis: 'suppression', value: 'none', supersedes: 's' }) })
      const wrapper = await panel({ finding: holding })

      await press(wrapper, 'lift')
      await flushPromises()

      expect(await fake.made(post)[0]!.json()).toEqual({ axis: 'suppression', value: 'none', follows: 's', run: 4, elapsedMs: expect.any(Number) })
      expect(dialog()).toBeNull()
      expect(wrapper.findAll('dt').map(term => term.text())).toEqual(['Judgement', 'Lifecycle'])
      expect(names(wrapper)).toContain('Suppress')
      expect(document.activeElement).toBe(wrapper.get('button[data-action="suppress"]').element)
      expect(toast).toHaveBeenLastCalledWith('Recorded: suppression lifted.', expect.not.objectContaining({ action: expect.anything() }))
      expect(dialogLoad.calls).toBe(0)
    })

    it('follows the expired suppression\'s decision when it suppresses the finding again', async () => {
      fake.answer(post, { status: 201, body: suppressed({ id: 'again', supersedes: 's' }) })
      const wrapper = await panel({ finding: expired })
      await press(wrapper, 'suppress')
      await flushPromises()

      dialogButton('Suppress').click()
      await flushPromises()

      expect(await fake.made(post)[0]!.json()).toMatchObject({ axis: 'suppression', value: 'suppressed', follows: 's' })
    })

    it('shows the suppression that won after a conflict, as the card shows any decision that did', async () => {
      const winner = suppressed({ id: 'winner', decider: { name: 'Ada' } })
      fake.answer(post, { status: 409, body: { type: 'about:blank', title: 'Someone decided this finding.', status: 409, code: 'decision.conflict', current: winner } })
      const wrapper = await panel()
      await press(wrapper, 'suppress')
      await flushPromises()

      dialogButton('Suppress').click()
      await flushPromises()

      expect(toast).toHaveBeenLastCalledWith('Someone else decided this finding since you opened it: the page now shows their decision.', { classes: { title: 'text-destructive' } })
      expect(names(wrapper)).toContain('Lift the suppression')
      expect(wrapper.emitted('decided')).toEqual([[winner]])
      expect(dialog()).toBeNull()
    })

    it('says Loading the dialog… in a toast once the load has taken 300 ms, which goes when the dialog opens, and opens it', async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
      let open!: () => void
      dialogLoad.gate = new Promise<void>((resolve) => {
        open = resolve
      })
      const wrapper = await panel()

      void press(wrapper, 'suppress')
      await vi.advanceTimersByTimeAsync(299)
      expect(toast).not.toHaveBeenCalled()
      await vi.advanceTimersByTimeAsync(1)
      expect(toast).toHaveBeenLastCalledWith('Loading the dialog…', expect.anything())
      expect(dialog()).toBeNull()

      open()
      await vi.advanceTimersByTimeAsync(0)
      await flushPromises()
      vi.useRealTimers()

      expect(toast.dismiss).toHaveBeenCalled()
      expect(dialog()).not.toBeNull()
    })

    it('says the dialog did not load, with a Reload that loads it again, and leaves the focus on the button', async () => {
      dialogLoad.failure = new Error('the chunk is gone')
      const wrapper = await panel()
      const opener = wrapper.get('button[data-action="suppress"]').element as HTMLElement
      opener.focus()

      await press(wrapper, 'suppress')
      await flushPromises()

      expect(toast).toHaveBeenLastCalledWith('The dialog did not load: the chunk is gone Reload to try again.', expect.objectContaining({ action: expect.objectContaining({ label: 'Reload' }) }))
      expect(dialog()).toBeNull()
      expect(document.activeElement).toBe(opener)

      dialogLoad.failure = undefined
      const reload = (vi.mocked(toast).mock.lastCall![1] as { action: { onClick: () => void } }).action
      reload.onClick()
      await flushPromises()

      expect(dialogLoad.calls).toBe(2)
      expect(dialog()).not.toBeNull()
    })

    it('draws no suppression button for a role that cannot decide, or for an archived project', async () => {
      const viewer = await panel({ canDecide: false, role: 'viewer', finding: holding })
      expect(buttons(viewer)).toEqual([])
      viewer.unmount()

      const archived = await panel({ archived: true })
      expect(buttons(archived)).toEqual([])
    })

    it('drops the dialog, and what it was asked, when the card goes stale', async () => {
      const wrapper = await panel()
      await press(wrapper, 'suppress')
      await flushPromises()
      expect(dialog()).not.toBeNull()

      await wrapper.setProps({ stale: true })
      await flushPromises()

      expect(dialog()).toBeNull()
      expect(wrapper.emitted('abandoned')).toHaveLength(1)
    })
  })

  describe('a card whose page has moved on to another finding', () => {
    it('names the project it was given in what it sends, not the route\'s', async () => {
      fake.answer('POST /v1/projects/other-project/findings/7/decisions', { status: 201, body: decision({}) })
      const wrapper = await panel({ project: 'other-project' })

      await press(wrapper, 'true')
      await flushPromises()

      expect(fake.made('POST /v1/projects/other-project/findings/7/decisions')).toHaveLength(1)
      expect(fake.made(post)).toHaveLength(0)
    })

    it('shows no toast, no Undo and no change for a decision that is answered after it went stale, and still reads the counts again', async () => {
      let release = () => {}
      platform.current = async (request) => {
        if (request.method === 'POST') {
          await new Promise<void>((resolve) => {
            release = resolve
          })
        }
        return fake.fetch(request)
      }
      fake.answer(post, { status: 201, body: decision({}) })
      const wrapper = await panel()
      await press(wrapper, 'true')
      await flushPromises()

      await wrapper.setProps({ stale: true })
      release()
      await flushPromises()

      expect(toast).not.toHaveBeenCalled()
      expect(wrapper.emitted('decided')).toBeUndefined()
      expect(wrapper.get('dd').text()).toBe('undecided')
      expect(fake.made('GET /v1/projects')).toHaveLength(1)
    })

    it('closes an open dialog, clears its refusal and sends nothing from it, when the card goes stale', async () => {
      fake.answer(post, problem(422, 'decision.invalid', 'No.'))
      const wrapper = await panel()
      await press(wrapper, 'false')
      await flushPromises()
      document.body.querySelector<HTMLElement>('[role="dialog"] [role="radio"]')!.click()
      await flushPromises()
      dialogButton('Record false').click()
      await flushPromises()
      expect(document.body.querySelector('[role="dialog"] [role="alert"]')).not.toBeNull()

      await wrapper.setProps({ stale: true })
      await flushPromises()

      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
      expect(fake.made(post)).toHaveLength(1)
      expect(wrapper.emitted('abandoned')).toHaveLength(1)
      await wrapper.setProps({ stale: false })
      await press(wrapper, 'false')
      await flushPromises()
      expect(document.body.querySelector('[role="dialog"] [role="alert"]')).toBeNull()
    })

    it('shows no toast and opens no dialog for a decision sent from a dialog just before the card went stale', async () => {
      let release = () => {}
      platform.current = async (request) => {
        if (request.method === 'POST') {
          await new Promise<void>((resolve) => {
            release = resolve
          })
        }
        return fake.fetch(request)
      }
      fake.answer(post, { status: 201, body: decision({ value: 'false', reason: 'wrong-claim' }) })
      const wrapper = await panel()
      await press(wrapper, 'false')
      await flushPromises()
      document.body.querySelector<HTMLElement>('[role="dialog"] [role="radio"]')!.click()
      await flushPromises()
      dialogButton('Record false').click()
      await flushPromises()

      await wrapper.setProps({ stale: true })
      release()
      await flushPromises()

      expect(toast).not.toHaveBeenCalled()
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
      expect(wrapper.emitted('decided')).toBeUndefined()
      expect(wrapper.get('dd').text()).toBe('undecided')
    })

    it('sends nothing when the Undo of a toast is pressed once it went stale', async () => {
      fake.answer(post, { status: 201, body: decision({}) })
      const wrapper = await panel()
      await press(wrapper, 'true')
      await flushPromises()
      const action = undoOf()

      await wrapper.setProps({ stale: true })
      action.onClick()
      await flushPromises()

      expect(fake.made(post)).toHaveLength(1)
    })
  })

  describe('focus', () => {
    it('goes to the button that stands where the pressed one stood: Mark true gives way to Set back to undecided', async () => {
      fake.answer(post, { status: 201, body: decision({}) })
      const wrapper = await panel()
      wrapper.get<HTMLElement>('button[data-action="true"]').element.focus()

      await press(wrapper, 'true')
      await flushPromises()

      expect(document.activeElement).toBe(wrapper.get('button[data-action="undecided"]').element)
    })

    it('goes to the replacing button when the press left the focus on the page\'s container, as Safari\'s click on a button does', async () => {
      fake.answer(post, { status: 201, body: decision({}) })
      const main = document.createElement('main')
      main.id = 'main'
      main.tabIndex = -1
      document.body.append(main)
      const wrapper = await panel()
      main.focus()

      await press(wrapper, 'true')
      await flushPromises()

      expect(document.activeElement).toBe(wrapper.get('button[data-action="undecided"]').element)
    })

    it('gives the focus to the button a cancelled dialog was opened from, when the focus came back to the container', async () => {
      const main = document.createElement('main')
      main.id = 'main'
      main.tabIndex = -1
      document.body.append(main)
      const wrapper = await panel()
      main.focus()
      await press(wrapper, 'false')
      await flushPromises()
      main.focus()

      dialogButton('Cancel').click()
      await flushPromises()
      await vi.waitFor(() => expect(document.activeElement).toBe(wrapper.get('button[data-action="false"]').element))
    })

    it('goes from Resolve to Reopen and back', async () => {
      fake.answer(post, { status: 201, body: decision({ axis: 'lifecycle', value: 'resolved' }) })
      const wrapper = await panel()
      wrapper.get<HTMLElement>('button[data-action="resolve"]').element.focus()

      await press(wrapper, 'resolve')
      await flushPromises()
      expect(document.activeElement).toBe(wrapper.get('button[data-action="reopen"]').element)

      fake.answer(post, { status: 201, body: decision({ id: 'again', axis: 'lifecycle', value: 'open' }) })
      await press(wrapper, 'reopen')
      await flushPromises()
      expect(document.activeElement).toBe(wrapper.get('button[data-action="resolve"]').element)
    })

    it('goes to Mark true when Set back to undecided was pressed, since no judgement holds then', async () => {
      fake.answer(post, { status: 201, body: decision({ value: 'undecided' }) })
      const wrapper = await panel({ finding: { ...finding, judgement: { value: 'true' } } })
      wrapper.get<HTMLElement>('button[data-action="undecided"]').element.focus()

      await press(wrapper, 'undecided')
      await flushPromises()

      expect(document.activeElement).toBe(wrapper.get('button[data-action="true"]').element)
    })

    it('goes to the button that took the place of the one a dialog was opened from, when the dialog closes after it recorded', async () => {
      fake.answer(post, { status: 201, body: decision({ value: 'false', reason: 'wrong-claim' }) })
      const wrapper = await panel()
      wrapper.get<HTMLElement>('button[data-action="false"]').element.focus()
      await press(wrapper, 'false')
      await flushPromises()
      document.body.querySelector<HTMLElement>('[role="dialog"] [role="radio"]')!.click()
      await flushPromises()

      dialogButton('Record false').click()
      await flushPromises()

      expect(wrapper.find('button[data-action="false"]').exists()).toBe(false)
      expect(document.activeElement).toBe(wrapper.get('button[data-action="undecided"]').element)
    })

    it('goes to the button of the decision when a conflict leaves it replaced', async () => {
      fake.answer(post, { status: 409, body: { type: 'about:blank', title: 'Someone decided this finding.', status: 409, code: 'decision.conflict', current: decision({ id: 'winner', value: 'true', decider: { name: 'Ada' } }) } })
      const wrapper = await panel()
      wrapper.get<HTMLElement>('button[data-action="true"]').element.focus()

      await press(wrapper, 'true')
      await flushPromises()

      expect(document.activeElement).toBe(wrapper.get('button[data-action="undecided"]').element)
    })

    it('leaves the focus where it is when the pressed button is still there after a conflict, and never leaves it on the body', async () => {
      fake.answer(post, { status: 409, body: { type: 'about:blank', title: 'Someone decided this finding.', status: 409, code: 'decision.conflict', current: decision({ id: 'winner', value: 'false', reason: 'wrong-claim', decider: { name: 'Ada' } }) } })
      const wrapper = await panel()
      wrapper.get<HTMLElement>('button[data-action="true"]').element.focus()

      await press(wrapper, 'true')
      await flushPromises()

      expect(document.activeElement).toBe(wrapper.get('button[data-action="true"]').element)
    })

    it('returns from an Undo, pressed in a toast that goes, to the button that was pressed', async () => {
      fake.answer(post, { status: 201, body: decision({}) })
      const wrapper = await panel()
      await press(wrapper, 'true')
      await flushPromises()
      expect(document.activeElement).not.toBe(document.body)

      // The toast's button held the focus, and its toast is replaced when it answers.
      const inToast = document.createElement('button')
      document.body.append(inToast)
      inToast.setAttribute('data-sonner-toast', '')
      inToast.focus()
      fake.answer(post, { status: 201, body: decision({ id: 'back', value: 'undecided' }) })
      undoOf().onClick()
      await flushPromises()

      expect(document.activeElement).toBe(wrapper.get('button[data-action="true"]').element)
    })
  })

  describe('a card reused', () => {
    it('shows what holds of the finding it is given next, and sends the decision that holds there', async () => {
      fake.answer(post, { status: 201, body: decision({ id: 'next' }) })
      const wrapper = await panel()

      await wrapper.setProps({ finding: judged })
      expect(wrapper.get('dd').text()).toBe('not exploitable: mitigated expires 2027-06-03')
      await press(wrapper, 'true')
      await flushPromises()

      expect(await fake.made(post)[0]!.json()).toMatchObject({ follows: 'ne' })
    })

    it('tells the page and the toast nothing of an answer that arrives after it was unmounted', async () => {
      let release = () => {}
      platform.current = async (request) => {
        if (request.method === 'POST') {
          await new Promise<void>((resolve) => {
            release = resolve
          })
        }
        return fake.fetch(request)
      }
      fake.answer(post, { status: 201, body: decision({}) })
      const wrapper = await panel()
      void press(wrapper, 'true')
      await flushPromises()

      wrapper.unmount()
      mounted = undefined
      release()
      await flushPromises()

      expect(toast).not.toHaveBeenCalled()
      expect(wrapper.emitted('decided')).toBeUndefined()
      expect(fake.made('GET /v1/projects')).toHaveLength(1)
    })
  })
})
