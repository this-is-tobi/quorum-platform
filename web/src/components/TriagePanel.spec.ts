import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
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

type Finding = components['schemas']['FindingPage']
type Decision = components['schemas']['Decision']

const post = 'POST /v1/projects/example-project/findings/7/decisions'
const decision = (extra: Partial<Decision>): Decision => ({ id: 'made', axis: 'judgement', value: 'true', createdAt: '2026-12-05T12:00:00Z', decider: { name: 'Tess' }, ...extra })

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

describe('triagePanel', () => {
  it('shows the judgement as a badge, the lifecycle, and the buttons of what can be decided', async () => {
    const wrapper = await panel()

    expect(wrapper.get('h2').text()).toBe('Triage')
    expect(wrapper.text()).toContain('Judgement')
    expect(wrapper.get('dd').text()).toBe('undecided')
    expect(wrapper.text()).toContain('Lifecycle')
    expect(wrapper.findAll('dd')[1]!.text()).toBe('open')
    expect(names(wrapper)).toEqual(['Mark true', 'Mark false…', 'Mark not exploitable…', 'Resolve'])
  })

  it('stacks the judgement and the lifecycle in one column at 375 px, a label over its words', async () => {
    const wrapper = await panel()

    expect(wrapper.get('dl').classes()).toEqual(expect.arrayContaining(['grid-cols-1', 'sm:grid-cols-[6rem_minmax(0,1fr)]']))
  })

  it('says when a not exploitable judgement expires, and that a finding is resolved, and offers to reopen it', async () => {
    const wrapper = await panel({ finding: judged })

    expect(wrapper.get('dd').text()).toBe('not exploitable: mitigated expires 2027-06-03')
    expect(wrapper.findAll('dd')[1]!.text()).toBe('resolved')
    expect(names(wrapper)).toEqual(['Mark true', 'Mark false…', 'Set back to undecided', 'Reopen'])
  })

  it('sets the button of the current judgement aside for Set back to undecided', async () => {
    const wrapper = await panel({ finding: { ...finding, judgement: { value: 'true' } } })

    expect(names(wrapper)).toEqual(['Mark false…', 'Mark not exploitable…', 'Set back to undecided', 'Resolve'])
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
    expect(names(wrapper)).toEqual(['Mark false…', 'Mark not exploitable…', 'Set back to undecided', 'Resolve'])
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
