import type { Mounted } from '~/test/triage'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import { decision, element, expired, finding, holding, judged, mountTriage, names, post, press, suppressed } from '~/test/triage'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

// The suppress dialog loads on the first ask: a spec holds that load back with a gate, to see the page while it is on its way, and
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

let fake: ReturnType<typeof fakePlatform>
let mounted: Mounted | undefined

async function panel(props: Parameters<typeof mountTriage>[0] = {}) {
  mounted = await mountTriage(props)
  return mounted
}

const dialog = () => document.body.querySelector<HTMLElement>('[role="dialog"]')
const dialogButton = (name: string) => [...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(candidate => candidate.textContent?.trim() === name)!
const acts = (wrapper: Mounted) => wrapper.findAll('[data-acts] button').map(button => button.text())

// The dialog's code is read once, before the specs: a page's first ask finds it in the module cache and opens it as soon as the
// page has settled. The specs that look at the load itself hold it back with the gate.
beforeAll(async () => {
  await import('~/components/SuppressDialog.vue')
})

beforeEach(() => {
  dialogLoad.gate = undefined
  dialogLoad.failure = undefined
  dialogLoad.calls = 0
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

describe('findingActs', () => {
  it.each([
    ['an open finding no one judged', finding, ['Resolve', 'Suppress']],
    ['a judged and resolved one, which can be set back', judged, ['Set undecided', 'Reopen', 'Suppress']],
    ['a judged one', { ...finding, judgement: { value: 'true' as const } }, ['Set undecided', 'Resolve', 'Suppress']],
    ['a suppressed one, whose banner lifts it', holding, ['Resolve']],
    ['one whose suppression expired', expired, ['Resolve', 'Suppress']],
  ])('offers, of %s, what can be done', async (_name, given, offered) => {
    const wrapper = await panel({ finding: given })

    expect(acts(wrapper)).toEqual(offered)
    expect(wrapper.get('[data-acts]').attributes()).toMatchObject({ role: 'group', 'aria-label': 'Other acts' })
  })

  it.each([
    ['a viewer', { canDecide: false, role: 'viewer' }],
    ['an archived project', { archived: true }],
  ])('is not drawn for %s', async (_name, props) => {
    const wrapper = await panel(props)

    expect(wrapper.find('[data-acts]').exists()).toBe(false)
  })

  it('records Set undecided, Resolve and Reopen at once', async () => {
    fake.answer(post, { status: 201, body: decision({ value: 'undecided' }) })
    const wrapper = await panel({ finding: { ...finding, judgement: { value: 'true' } } })

    await press(wrapper, 'undecided')
    await flushPromises()
    fake.answer(post, { status: 201, body: decision({ axis: 'lifecycle', value: 'resolved' }) })
    await press(wrapper, 'resolve')
    await flushPromises()
    fake.answer(post, { status: 201, body: decision({ id: 'open', axis: 'lifecycle', value: 'open' }) })
    await press(wrapper, 'reopen')
    await flushPromises()

    const sent = await Promise.all(fake.made(post).map(request => request.json()))
    expect(sent.map(body => [body.axis, body.value])).toEqual([['judgement', 'undecided'], ['lifecycle', 'resolved'], ['lifecycle', 'open']])
  })

  describe('suppress', () => {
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
      element(wrapper, 'suppress').focus()

      await press(wrapper, 'suppress')
      await flushPromises()
      dialogButton('Cancel').click()
      await flushPromises()
      expect(document.activeElement).toBe(element(wrapper, 'suppress'))

      await press(wrapper, 'suppress')
      await flushPromises()
      dialog()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await flushPromises()
      expect(dialog()).toBeNull()
      expect(document.activeElement).toBe(element(wrapper, 'suppress'))
    })

    it('gives the focus to Suppress when the dialog closes and the focus came back to the container', async () => {
      const main = document.createElement('main')
      main.id = 'main'
      main.tabIndex = -1
      document.body.append(main)
      const wrapper = await panel()
      main.focus()
      await press(wrapper, 'suppress')
      await flushPromises()
      main.focus()

      dialogButton('Cancel').click()
      await flushPromises()
      await vi.waitFor(() => expect(document.activeElement).toBe(element(wrapper, 'suppress')))
    })

    it('puts the focus on Lift the suppression when the button that was pressed has gone', async () => {
      fake.answer(post, { status: 201, body: suppressed() })
      const wrapper = await panel()
      await press(wrapper, 'suppress')
      await flushPromises()

      dialogButton('Suppress').click()
      await flushPromises()

      expect(document.activeElement).toBe(element(wrapper, 'lift'))
    })

    it('offers a suppression that never expires to an admin of the finding\'s project alone', async () => {
      const { me } = useSession()
      const { list } = useProjects()
      const project = { slug: 'example-project', name: 'Example project', defaultBranch: 'main', role: 'admin' as const, permissions: ['settings.write'] }
      me.value = { name: 'Olga', issuerHost: 'sso.example.com', subject: 'olga', mode: 'oidc', role: '', permissions: [], projects: 2, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }
      list.value = [project, { ...project, slug: 'other', role: 'viewer', permissions: [] }] as typeof list.value
      const wrapper = await panel()
      await press(wrapper, 'suppress')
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

    it('closes the dialog of a finding merged into another since, which any other refusal keeps open, and tells the page', async () => {
      fake.answer(post, problem(409, 'finding.merged', 'This finding was merged into another; record the decision on that one.'))
      const wrapper = await panel()
      await press(wrapper, 'suppress')
      await flushPromises()

      dialogButton('Suppress').click()
      await flushPromises()

      expect(dialog()).toBeNull()
      expect(wrapper.emitted('merged')).toHaveLength(1)
      expect(wrapper.emitted('decided')).toBeUndefined()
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

    describe('that someone else decided first', () => {
      const winner = suppressed({ id: 'winner', decider: { name: 'Ada' } })
      const newer = suppressed({ id: 'newer', value: 'none', decider: { name: 'Bea' } })
      const conflict = (current?: ReturnType<typeof suppressed>) => ({ status: 409, body: { type: 'about:blank', title: 'Someone decided this finding.', status: 409, code: 'decision.conflict', current } })
      const notice = () => [...document.body.querySelectorAll('[role="dialog"] [data-slot="decided-first"] p')].map(line => line.textContent!.trim())
      const note = () => dialog()!.querySelector('textarea')!
      const checked = () => [...dialog()!.querySelectorAll('[role="radio"]')].map(radio => radio.getAttribute('aria-checked'))
      const bodies = () => Promise.all(fake.made(post).map(request => request.json()))

      // Opens the dialog and fills it: the re-check on the file, and a note.
      async function fill(wrapper: Mounted) {
        await press(wrapper, 'suppress')
        await flushPromises()
        dialog()!.querySelectorAll<HTMLElement>('[role="radio"]')[1]!.click()
        await flushPromises()
        note().value = 'A fixture the tests read.'
        note().dispatchEvent(new Event('input', { bubbles: true }))
        await flushPromises()
      }

      async function click(name: string) {
        dialogButton(name).click()
        await flushPromises()
      }

      it('keeps the dialog as typed, says theirs above its button, and records over theirs at the next press', async () => {
        fake.answer(post, conflict(winner))
        const wrapper = await panel()
        await fill(wrapper)
        // Safari gives a clicked button no focus: the dialog's box takes it.
        dialog()!.focus()

        await click('Suppress')

        expect(notice()).toEqual(['Decided meanwhile: suppressed, by Ada.', 'What you wrote is kept. Record it over that decision, or cancel.'])
        expect(note().value).toBe('A fixture the tests read.')
        expect(checked()).toEqual(['false', 'true', 'false'])
        expect(toast).not.toHaveBeenCalled()
        expect(wrapper.emitted('decided')).toEqual([[winner]])
        expect(names(wrapper)).toContain('Lift the suppression')
        expect(document.activeElement).toBe(dialogButton('Record it over that decision'))

        fake.answer(post, { status: 201, body: suppressed({ id: 'mine', supersedes: 'winner' }) })
        await click('Record it over that decision')

        const [first, second] = await bodies()
        expect(first).not.toHaveProperty('follows')
        expect(second).toMatchObject({ axis: 'suppression', value: 'suppressed', recheck: 'file', note: 'A fixture the tests read.', follows: 'winner' })
        expect(dialog()).toBeNull()
        expect(toast).toHaveBeenLastCalledWith('Recorded: suppressed.', expect.anything())
      })

      it('offers to record over theirs no more after a refusal no press gets past, and keeps what was typed', async () => {
        fake.answer(post, conflict(winner))
        const wrapper = await panel()
        await fill(wrapper)
        await click('Suppress')

        fake.answer(post, problem(403, 'authz.denied', 'Your role cannot do this.'))
        await click('Record it over that decision')

        expect(notice()).toEqual(['Decided meanwhile: suppressed, by Ada.'])
        expect(note().value).toBe('A fixture the tests read.')
        expect(dialogButton('Suppress')).toBeDefined()
        expect(dialog()!.textContent).not.toContain('Record it over that decision')
      })

      it('shows the newer decision at a second conflict, and follows that one', async () => {
        fake.answer(post, conflict(winner))
        const wrapper = await panel()
        await fill(wrapper)
        await click('Suppress')

        fake.answer(post, conflict(newer))
        await click('Record it over that decision')
        expect(notice()[0]).toBe('Decided meanwhile: suppression lifted, by Bea.')
        await click('Record it over that decision')

        expect((await bodies()).map(body => body.follows)).toEqual([undefined, 'winner', 'newer'])
      })

      it('records nothing at Cancel, shows theirs, and is clean when it is asked again', async () => {
        fake.answer(post, conflict(newer))
        const wrapper = await panel()
        await fill(wrapper)
        await click('Suppress')

        await click('Cancel')

        expect(fake.made(post)).toHaveLength(1)
        expect(dialog()).toBeNull()
        await press(wrapper, 'suppress')
        await flushPromises()
        expect(notice()).toEqual([])
        expect(note().value).toBe('')
        await click('Suppress')
        expect((await bodies())[1]).toMatchObject({ follows: 'newer' })
      })

      it('reads the finding again when the conflict names no decision, and names theirs once the read brings it', async () => {
        fake.answer(post, conflict())
        const wrapper = await panel()
        await fill(wrapper)

        await click('Suppress')

        expect(wrapper.emitted('reread')).toHaveLength(1)
        expect(notice()).toEqual(['This finding was decided meanwhile.'])
        expect(note().value).toBe('A fixture the tests read.')

        await wrapper.setProps({ finding: { ...holding, decisions: [winner] } })
        await flushPromises()
        expect(notice()[0]).toBe('Decided meanwhile: suppressed, by Ada.')
        await click('Record it over that decision')
        expect((await bodies()).map(body => body.follows)).toEqual([undefined, 'winner'])
      })

      // The dialog follows what it was opened on: a suppression read behind it meanwhile is one the person has not been shown.
      it('follows the decision held when it opened, not one read behind it since', async () => {
        fake.answer(post, conflict(winner))
        const wrapper = await panel()
        await fill(wrapper)

        await wrapper.setProps({ finding: { ...holding, decisions: [winner] } })
        await flushPromises()
        await click('Suppress')

        expect((await bodies())[0]).not.toHaveProperty('follows')
        expect(notice()[0]).toBe('Decided meanwhile: suppressed, by Ada.')
      })

      it('says it in a toast, as before, when the dialog was closed before the answer came', async () => {
        let release = () => {}
        platform.current = async (request) => {
          if (request.method === 'POST') {
            await new Promise<void>((resolve) => {
              release = resolve
            })
          }
          return fake.fetch(request)
        }
        fake.answer(post, conflict(winner))
        const wrapper = await panel()
        await fill(wrapper)
        await click('Suppress')
        await click('Cancel')

        release()
        await flushPromises()

        expect(toast).toHaveBeenLastCalledWith('Someone else decided this finding since you opened it: the page now shows their decision.', { classes: { title: 'text-destructive' } })
        expect(names(wrapper)).toContain('Lift the suppression')
        expect(dialog()).toBeNull()
      })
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

    it('says the dialog did not load, with a Reload that loads it again, and leaves the focus on the button that asked', async () => {
      dialogLoad.failure = new Error('the chunk is gone')
      const wrapper = await panel()
      element(wrapper, 'suppress').focus()

      await press(wrapper, 'suppress')
      await flushPromises()

      expect(toast).toHaveBeenLastCalledWith('The dialog did not load: the chunk is gone. Reload to try again.', expect.objectContaining({ action: expect.objectContaining({ label: 'Reload' }) }))
      expect(dialog()).toBeNull()
      expect(document.activeElement).toBe(element(wrapper, 'suppress'))

      dialogLoad.failure = undefined
      const reload = (vi.mocked(toast).mock.lastCall![1] as { action: { onClick: () => void } }).action
      reload.onClick()
      await flushPromises()

      expect(dialogLoad.calls).toBe(2)
      expect(dialog()).not.toBeNull()
    })

    it('gives the focus to the button that asked when the load fails after the person left it for nothing', async () => {
      dialogLoad.failure = new Error('the chunk is gone')
      const wrapper = await panel()
      element(wrapper, 'suppress').blur()

      await press(wrapper, 'suppress')
      await flushPromises()

      expect(document.activeElement).toBe(element(wrapper, 'suppress'))
    })

    it('drops the dialog that was asked for when the page goes stale before it has loaded', async () => {
      let open!: () => void
      dialogLoad.gate = new Promise<void>((resolve) => {
        open = resolve
      })
      const wrapper = await panel()

      void press(wrapper, 'suppress')
      await flushPromises()
      await wrapper.setProps({ stale: true })
      open()
      await flushPromises()

      expect(dialog()).toBeNull()
    })

    it('drops an open dialog, and what it was asked, when the page goes stale, and tells the page the focus is its to place', async () => {
      fake.answer(post, problem(422, 'decision.invalid', 'No.'))
      const wrapper = await panel()
      await press(wrapper, 'suppress')
      await flushPromises()
      dialogButton('Suppress').click()
      await flushPromises()
      expect(dialog()!.querySelector('[role="alert"]')).not.toBeNull()

      await wrapper.setProps({ stale: true })
      await flushPromises()

      expect(dialog()).toBeNull()
      expect(fake.made(post)).toHaveLength(1)
      expect(wrapper.emitted('abandoned')).toHaveLength(1)
      await wrapper.setProps({ stale: false })
      await press(wrapper, 'suppress')
      await flushPromises()
      expect(dialog()!.querySelector('[role="alert"]')).toBeNull()
    })

    it('closes the open dialog when the finding may no longer be decided, and does not bring it back when it may again', async () => {
      const wrapper = await panel()
      element(wrapper, 'suppress').focus()
      await press(wrapper, 'suppress')
      await flushPromises()
      expect(dialog()).not.toBeNull()

      await wrapper.setProps({ archived: true })
      await flushPromises()

      expect(dialog()).toBeNull()
      expect(wrapper.find('[data-acts]').exists()).toBe(false)
      await vi.waitFor(() => expect(document.activeElement).toBe(wrapper.get('#f-claim').element))
      await wrapper.setProps({ archived: false })
      await flushPromises()
      expect(dialog()).toBeNull()
      expect(acts(wrapper)).toContain('Suppress')
    })

    it('opens no dialog that was asked for before the finding stopped taking decisions, however late its code arrives', async () => {
      let release = () => {}
      dialogLoad.gate = new Promise<void>((resolve) => {
        release = resolve
      })
      const wrapper = await panel()
      await press(wrapper, 'suppress')

      await wrapper.setProps({ archived: true })
      release()
      await flushPromises()
      await wrapper.setProps({ archived: false })
      await flushPromises()

      expect(dialog()).toBeNull()
    })

    it('shows no toast and opens no dialog for a suppression sent just before the page went stale', async () => {
      let release = () => {}
      platform.current = async (request) => {
        if (request.method === 'POST') {
          await new Promise<void>((resolve) => {
            release = resolve
          })
        }
        return fake.fetch(request)
      }
      fake.answer(post, { status: 201, body: suppressed({ id: 'made' }) })
      const wrapper = await panel()
      await press(wrapper, 'suppress')
      await flushPromises()
      dialogButton('Suppress').click()
      await flushPromises()

      await wrapper.setProps({ stale: true })
      release()
      await flushPromises()

      expect(toast).not.toHaveBeenCalled()
      expect(dialog()).toBeNull()
      expect(wrapper.emitted('decided')).toBeUndefined()
      expect(names(wrapper)).not.toContain('Lift the suppression')
    })
  })
})
