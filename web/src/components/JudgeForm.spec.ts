import type { Mounted } from '~/test/triage'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import { choose, decision, element, finding, judge, judged, mountTriage, names, post, press, verdict } from '~/test/triage'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

// The reasons load when a judgement that needs one is first chosen: a spec holds that load back with a gate, to see the form
// while it is on its way, and makes it fail with the failure the loader throws when the gate opens.
const reasonsLoad = vi.hoisted(() => ({ gate: undefined as undefined | Promise<void>, failure: undefined as undefined | Error, calls: 0 }))

vi.mock('~/lib/reason-fields', async (original) => {
  const module = await original<typeof import('~/lib/reason-fields')>()
  return {
    ...module,
    async loadReasonFields() {
      reasonsLoad.calls++
      await reasonsLoad.gate
      if (reasonsLoad.failure !== undefined) {
        throw reasonsLoad.failure
      }
      return module.loadReasonFields()
    },
  }
})

let fake: ReturnType<typeof fakePlatform>
let mounted: Mounted | undefined

async function panel(props: Parameters<typeof mountTriage>[0] = {}) {
  mounted = await mountTriage(props)
  return mounted
}

// The reasons' code is read once, before the specs: a form's first choice then finds it in the module cache.
beforeAll(async () => {
  await import('~/components/ReasonFields.vue')
})

beforeEach(() => {
  reasonsLoad.gate = undefined
  reasonsLoad.failure = undefined
  reasonsLoad.calls = 0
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

const radios = (wrapper: Mounted) => wrapper.findAll<HTMLInputElement>('input[type="radio"]')
const form = (wrapper: Mounted) => wrapper.find('form')
const alerts = (wrapper: Mounted) => wrapper.findAll('[role="alert"]').map(alert => alert.text())
const textarea = (wrapper: Mounted, suffix: string) => wrapper.find(`textarea[id$="${suffix}"]`)

describe('judgeForm', () => {
  describe('an undecided finding', () => {
    it('is judged by three choices, none chosen, and one button, under a legend that names them', async () => {
      const wrapper = await panel()

      expect(wrapper.get('fieldset legend').text()).toBe('Your judgement')
      expect(radios(wrapper).map(radio => radio.element.closest('label')!.textContent!.trim())).toEqual(['True', 'Not exploitable', 'False'])
      expect(radios(wrapper).some(radio => radio.element.checked)).toBe(false)
      expect(radios(wrapper).map(radio => radio.element.closest('label')!.querySelector('svg')!.getAttribute('aria-hidden'))).toEqual(['true', 'true', 'true'])
      expect(element(wrapper, 'record').textContent!.trim()).toBe('Record the judgement')
      expect(form(wrapper).find('textarea').exists()).toBe(false)
      expect(element(wrapper, 'choose')).toBe(radios(wrapper)[0]!.element)
      expect(wrapper.find('[data-action="cancel"]').exists()).toBe(false)
    })

    it('loads the reasons when a judgement that needs one is first chosen, and not before, saying Loading the reasons… once it takes', async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
      let open!: () => void
      reasonsLoad.gate = new Promise<void>((resolve) => {
        open = resolve
      })
      const wrapper = await panel()
      await choose(wrapper, 'true')
      expect(reasonsLoad.calls).toBe(0)

      await choose(wrapper, 'false')
      expect(reasonsLoad.calls).toBe(1)
      const status = () => wrapper.get('[role="status"]').text()
      expect(status()).toBe('')
      await vi.advanceTimersByTimeAsync(300)
      expect(status()).toBe('Loading the reasons…')
      await press(wrapper, 'record')
      expect(fake.made(post)).toHaveLength(0)

      open()
      await flushPromises()
      vi.useRealTimers()

      expect(wrapper.findAll('[role="radio"]')).toHaveLength(2)
      expect(wrapper.find('[role="status"]').exists()).toBe(false)
      await choose(wrapper, 'not-exploitable')
      expect(reasonsLoad.calls).toBe(1)
      expect(wrapper.findAll('[role="radio"]')).toHaveLength(3)
    })

    it('says the reasons did not load, with a Reload that loads them again', async () => {
      reasonsLoad.failure = new Error('the chunk is gone')
      const wrapper = await panel()

      await choose(wrapper, 'false')

      expect(wrapper.get('[role="alert"]').text()).toContain('The reasons did not load: the chunk is gone. Reload to try again.')
      reasonsLoad.failure = undefined
      await wrapper.findAll('button').find(button => button.text() === 'Reload')!.trigger('click')
      await flushPromises()

      expect(reasonsLoad.calls).toBe(2)
      expect(wrapper.findAll('[role="radio"]')).toHaveLength(2)
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    })

    it('gives the focus of the Reload that is pressed, which goes with its failure, to the choice that is made', async () => {
      reasonsLoad.failure = new Error('the chunk is gone')
      const wrapper = await panel()
      await choose(wrapper, 'false')
      reasonsLoad.failure = undefined
      const reload = wrapper.findAll('button').find(button => button.text() === 'Reload')!
      reload.element.focus()

      await reload.trigger('click')
      await flushPromises()

      expect(document.activeElement).toBe(wrapper.get('input[type="radio"][value="false"]').element)
    })

    it('asks for the reasons again when the button that records is pressed while they failed to load', async () => {
      reasonsLoad.failure = new Error('the chunk is gone')
      const wrapper = await panel()
      await choose(wrapper, 'false')
      reasonsLoad.failure = undefined

      await press(wrapper, 'record')
      await flushPromises()

      expect(reasonsLoad.calls).toBe(2)
      expect(wrapper.findAll('[role="radio"]')).toHaveLength(2)
      expect(alerts(wrapper)).toEqual([])
      expect(fake.made(post)).toEqual([])
    })

    it('records nothing and asks for nothing more when the button is pressed while the reasons load', async () => {
      reasonsLoad.gate = new Promise<void>(() => {})
      const wrapper = await panel()
      await choose(wrapper, 'false')

      await press(wrapper, 'record')
      await flushPromises()

      expect(reasonsLoad.calls).toBe(1)
      expect(fake.made(post)).toEqual([])
      expect(alerts(wrapper)).toEqual([])
      expect(wrapper.find('form [role="status"]').exists()).toBe(true)
    })

    it('tells the chosen judgement under forced colours by its edge, its words and its mark in the text\'s colour on the canvas', async () => {
      const wrapper = await panel()

      const pill = wrapper.get('fieldset label')
      expect(pill.classes()).toEqual(expect.arrayContaining(['forced-colors:has-[:checked]:border-[Highlight]', 'forced-colors:has-[:checked]:bg-[Canvas]', 'forced-colors:has-[:checked]:text-[CanvasText]', 'forced-colors:has-[:checked]:[&_svg]:text-[CanvasText]']))
      expect(pill.classes().filter(name => name.startsWith('forced-colors:') && name.includes('outline'))).toEqual([])
    })

    it('records True then Record it as true as one decision', async () => {
      fake.answer(post, { status: 201, body: decision({}) })
      const wrapper = await panel()

      await choose(wrapper, 'true')
      expect(element(wrapper, 'record').textContent!.trim()).toBe('Record it as true')
      await press(wrapper, 'record')
      await flushPromises()

      expect(fake.made(post)).toHaveLength(1)
      expect(await fake.made(post)[0]!.json()).toEqual({ axis: 'judgement', value: 'true', run: 4, elapsedMs: expect.any(Number) })
      expect(form(wrapper).exists()).toBe(false)
      expect(verdict(wrapper).text()).toContain('True')
    })

    it('shows the reasons, the note and the expiry of Not exploitable', async () => {
      fake.answer('GET /v1/settings/triage', { body: { notExploitableDays: 45, suppressionDays: 180 } })
      const wrapper = await panel()

      await choose(wrapper, 'not-exploitable')

      expect(wrapper.findAll('[role="radio"]')).toHaveLength(3)
      expect(wrapper.text()).toContain('Mitigated: something else in the system stops it')
      expect(textarea(wrapper, '-note').exists()).toBe(true)
      expect(textarea(wrapper, '-locations').exists()).toBe(false)
      expect(wrapper.text()).toContain('It expires after 45 days, then reads undecided again.')
      expect(element(wrapper, 'record').textContent!.trim()).toBe('Record it as not exploitable')
    })

    it('records a false judgement with its reason, its places and its note from the form', async () => {
      fake.answer(post, { status: 201, body: decision({ value: 'false', reason: 'checked-elsewhere', locations: ['src/a.ts:1-2'] }) })
      const wrapper = await panel()
      await choose(wrapper, 'false')
      wrapper.findAll('[role="radio"]')[1]!.element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await flushPromises()
      await textarea(wrapper, '-locations').setValue('src/a.ts:1-2')
      await textarea(wrapper, '-note').setValue('Checked in the router.')

      await press(wrapper, 'record')
      await flushPromises()

      expect(await fake.made(post)[0]!.json()).toMatchObject({ axis: 'judgement', value: 'false', reason: 'checked-elsewhere', locations: ['src/a.ts:1-2'], note: 'Checked in the router.', run: 4 })
      expect(verdict(wrapper).text()).toContain('False: checked elsewhere')
      expect(toast).toHaveBeenLastCalledWith('Recorded: false: checked elsewhere (1 location).', expect.anything())
    })

    it('says Choose a judgement. and puts the focus on the first choice when recording with nothing chosen, and takes the words back once one is', async () => {
      const wrapper = await panel()

      await press(wrapper, 'record')
      await flushPromises()

      expect(alerts(wrapper)).toEqual(['Choose a judgement.'])
      expect(document.activeElement).toBe(element(wrapper, 'choose'))
      expect(element(wrapper, 'record').hasAttribute('disabled')).toBe(false)
      expect(fake.made(post)).toHaveLength(0)
      await choose(wrapper, 'true')
      expect(alerts(wrapper)).toEqual([])
    })

    it('asks for the reason of a judgement that needs one, and records nothing without it', async () => {
      const wrapper = await panel()
      await choose(wrapper, 'false')

      await press(wrapper, 'record')
      await flushPromises()

      expect(alerts(wrapper)).toEqual(['Choose a reason.'])
      expect(fake.made(post)).toHaveLength(0)
    })

    it('records nothing of a seventeenth place, and the button stays to press', async () => {
      const wrapper = await panel()
      await choose(wrapper, 'false')
      wrapper.findAll('[role="radio"]')[1]!.element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await flushPromises()
      await textarea(wrapper, '-locations').setValue(Array.from({ length: 17 }, (_, at) => `src/${at}.ts:1-2`).join('\n'))

      await press(wrapper, 'record')
      await flushPromises()

      expect(element(wrapper, 'record').hasAttribute('disabled')).toBe(false)
      expect(alerts(wrapper)).toEqual(['At most 16 locations.'])
      expect(fake.made(post)).toHaveLength(0)
    })

    it('keeps what was chosen when the platform refuses: the choice, the reason and the note stay, and the refusal is an alert under them', async () => {
      fake.answer(post, problem(409, 'project.archived', 'This project is archived: it reads as it was and takes no new result.'))
      const wrapper = await panel()
      await choose(wrapper, 'not-exploitable')
      wrapper.findAll('[role="radio"]')[2]!.element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await flushPromises()
      await textarea(wrapper, '-note').setValue('A proxy stops it.')

      await press(wrapper, 'record')
      await flushPromises()

      expect(radios(wrapper).find(radio => radio.element.checked)!.element.value).toBe('not-exploitable')
      expect(wrapper.findAll('[role="radio"]')[2]!.attributes('aria-checked')).toBe('true')
      expect((textarea(wrapper, '-note').element as HTMLTextAreaElement).value).toBe('A proxy stops it.')
      expect(alerts(wrapper)).toEqual(['This project is archived: it reads as it was and takes no new result.'])
      const alert = wrapper.get('[role="alert"]').element
      expect(textarea(wrapper, '-note').element.compareDocumentPosition(alert) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      expect(alert.compareDocumentPosition(element(wrapper, 'record')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      expect(toast).not.toHaveBeenCalled()
      await choose(wrapper, 'true')
      expect(alerts(wrapper)).toEqual([])
    })

    it('draws a refusal of a judgement of true under the choices, as the text it is', async () => {
      fake.answer(post, problem(422, 'decision.invalid', `No${String.fromCharCode(0x202E)}.`))
      const wrapper = await panel()

      await judge(wrapper, 'true')

      expect(alerts(wrapper)).toEqual(['No<U+202E>.'])
    })

    it('keeps the focus on the button that records while it does, which says Recording…', async () => {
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
      await choose(wrapper, 'true')
      element(wrapper, 'record').focus()

      await press(wrapper, 'record')
      await press(wrapper, 'record')
      await flushPromises()

      expect(element(wrapper, 'record').textContent!.trim()).toBe('Recording…')
      expect(element(wrapper, 'record').getAttribute('aria-disabled')).toBe('true')
      expect(document.activeElement).toBe(element(wrapper, 'record'))
      release()
      await flushPromises()
      expect(fake.made(post)).toHaveLength(1)
    })

    it('has Never expire for an admin of the finding\'s project alone', async () => {
      const { me } = useSession()
      const { list } = useProjects()
      const project = { slug: 'example-project', name: 'Example project', defaultBranch: 'main', role: 'admin' as const, permissions: ['settings.write'] }
      me.value = { name: 'Olga', issuerHost: 'sso.example.com', subject: 'olga', mode: 'oidc', role: '', permissions: [], projects: 2, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }
      list.value = [project, { ...project, slug: 'other', role: 'viewer', permissions: [] }] as typeof list.value
      const wrapper = await panel()
      await choose(wrapper, 'not-exploitable')
      expect(wrapper.text()).toContain('Never expire')

      list.value = [{ ...project, role: 'triager', permissions: [] }, { ...project, slug: 'other' }] as typeof list.value
      await flushPromises()

      expect(wrapper.text()).not.toContain('Never expire')
    })

    it('says over the form when a not exploitable judgement expired, so that it is undecided again', async () => {
      const wrapper = await panel({ finding: { ...finding, judgement: { value: 'undecided', expired: { on: '2027-03-26T11:00:00Z' } } } })

      expect(wrapper.text()).toContain('Not exploitable expired on 2027-03-26, so it is undecided again.')
      expect(form(wrapper).exists()).toBe(true)
    })
  })

  describe('a judged finding', () => {
    const elsewhere = {
      ...finding,
      judgement: { value: 'false' as const, reason: 'checked-elsewhere', locations: ['src/accounts/scope.ts:12-24', 'src/a.ts:1-2'] },
      decisions: [decision({ id: 'f', value: 'false', reason: 'checked-elsewhere', locations: ['src/accounts/scope.ts:12-24', 'src/a.ts:1-2'], note: 'The cart refuses it.', decider: { name: 'Tariq Triager' }, createdAt: '2026-12-05T11:20:00Z' })],
    }

    it('shows what holds under the claim: its mark and verdict, who judged it and when, the note and the places, and Judge it again', async () => {
      const wrapper = await panel({ finding: elsewhere })

      expect(form(wrapper).exists()).toBe(false)
      expect(verdict(wrapper).get('svg').classes()).toContain('text-(--qp-false)')
      expect(verdict(wrapper).text()).toContain('False: checked elsewhere')
      expect(verdict(wrapper).text()).toMatch(/Tariq Triager judged it .+\./)
      expect(verdict(wrapper).get('time').attributes('datetime')).toBe('2026-12-05T11:20:00.000Z')
      expect(verdict(wrapper).text()).toContain('The cart refuses it.')
      expect(verdict(wrapper).findAll('li').map(place => place.text())).toEqual(['src/accounts/scope.ts:12-24', 'src/a.ts:1-2'])
      expect(verdict(wrapper).text()).not.toContain('expires')
      expect(element(wrapper, 'again').textContent!.trim()).toBe('Judge it again')
    })

    it('says an old judgement was made on its date', async () => {
      const wrapper = await panel({ finding: { ...elsewhere, decisions: [decision({ id: 'old', value: 'false', reason: 'wrong-claim', createdAt: '2020-03-26T12:00:00Z' })] } })

      expect(verdict(wrapper).text()).toContain('judged it on 2020-03-26.')
    })

    it.each([
      ['when it expires', judged, 'It expires on 2027-06-03.'],
      ['that it never does, which only an admin decides', { ...judged, decisions: [decision({ id: 'ne', value: 'not-exploitable', reason: 'mitigated' })] }, 'It never expires.'],
    ])('says of a not exploitable judgement %s', async (_name, given, words) => {
      const wrapper = await panel({ finding: given })

      expect(verdict(wrapper).text()).toContain('Not exploitable: mitigated')
      // As two sentences: a space stands between the one of who judged it and this one.
      expect(verdict(wrapper).get('time').element.closest('p')!.textContent).toContain(`. ${words}`)
    })

    it('says no date of a judgement that is not not exploitable', async () => {
      const wrapper = await panel({ finding: { ...finding, judgement: { value: 'true' }, decisions: [decision({ id: 't', value: 'true' })] } })

      expect(verdict(wrapper).text()).toContain('True')
      expect(verdict(wrapper).text()).not.toContain('expires')
    })

    it('draws a name, a note and a place a person wrote as the text they are', async () => {
      const hidden = String.fromCharCode(0x202E)
      const wrapper = await panel({ finding: { ...finding, judgement: { value: 'false', reason: 'checked-elsewhere', locations: [`src/${hidden}.ts:1-2`] }, decisions: [decision({ id: 'x', value: 'false', note: `<img src=x>${hidden}`, decider: { name: '<b>Ada</b>' } })] } })

      expect(verdict(wrapper).find('img').exists()).toBe(false)
      expect(verdict(wrapper).find('b').exists()).toBe(false)
      expect(verdict(wrapper).text()).toContain('<b>Ada</b> judged it')
      expect(verdict(wrapper).text()).toContain('<img src=x><U+202E>')
      expect(verdict(wrapper).text()).toContain('src/<U+202E>.ts:1-2')
    })

    it('says only what holds where the page has no decision of it', async () => {
      const wrapper = await panel({ finding: { ...finding, judgement: { value: 'true' } } })

      expect(verdict(wrapper).text()).toBe('True')
    })

    it('opens the form again with nothing chosen and a Cancel, the focus on the first choice, and closes it on Cancel with the focus on Judge it again', async () => {
      const wrapper = await panel({ finding: elsewhere })

      await press(wrapper, 'again')
      await flushPromises()

      expect(verdict(wrapper).exists()).toBe(false)
      expect(radios(wrapper).some(radio => radio.element.checked)).toBe(false)
      expect(element(wrapper, 'cancel').textContent!.trim()).toBe('Cancel')
      expect(document.activeElement).toBe(element(wrapper, 'choose'))
      await choose(wrapper, 'false')
      await press(wrapper, 'cancel')
      await flushPromises()

      expect(verdict(wrapper).exists()).toBe(true)
      expect(document.activeElement).toBe(element(wrapper, 'again'))
      await press(wrapper, 'again')
      await flushPromises()
      expect(radios(wrapper).some(radio => radio.element.checked)).toBe(false)
      expect(wrapper.findAll('[role="radio"]')).toHaveLength(0)
    })

    it('forgets a refusal when the form is closed and opened again', async () => {
      fake.answer(post, problem(422, 'decision.invalid', 'No.'))
      const wrapper = await panel({ finding: elsewhere })
      await press(wrapper, 'again')
      await flushPromises()
      await judge(wrapper, 'true')
      expect(alerts(wrapper)).toEqual(['No.'])

      await press(wrapper, 'cancel')
      await press(wrapper, 'again')
      await flushPromises()

      expect(alerts(wrapper)).toEqual([])
    })

    it('closes the form, with the new judgement shown and the focus on Judge it again, once it is recorded', async () => {
      fake.answer(post, { status: 201, body: decision({ id: 'next', supersedes: 'f' }) })
      const wrapper = await panel({ finding: elsewhere })
      await press(wrapper, 'again')
      await flushPromises()
      element(wrapper, 'record').focus()

      await judge(wrapper, 'true')

      expect(await fake.made(post)[0]!.json()).toMatchObject({ follows: 'f' })
      expect(verdict(wrapper).text()).toContain('True')
      expect(document.activeElement).toBe(element(wrapper, 'again'))
    })
  })

  describe('a person who cannot decide', () => {
    it('reads today\'s sentence in the form\'s place, with what holds, and has no button to decide with', async () => {
      const wrapper = await panel({ canDecide: false, role: 'viewer' })

      expect(wrapper.text()).toContain('Your role, viewer, cannot triage: a triager or an admin can.')
      expect(form(wrapper).exists()).toBe(false)
      expect(verdict(wrapper).text()).toBe('Undecided')
      expect(names(wrapper)).toEqual([])
    })

    it('is shown a judgement with no Judge it again', async () => {
      const wrapper = await panel({ canDecide: false, role: 'viewer', finding: judged })

      expect(verdict(wrapper).text()).toContain('Not exploitable: mitigated')
      expect(wrapper.text()).toContain('Your role, viewer, cannot triage')
      expect(names(wrapper)).toEqual([])
    })

    it('has the sentence of a role whose words are drawn as the text they are', async () => {
      const wrapper = await panel({ canDecide: false, role: `view${String.fromCharCode(0x202E)}er` })

      expect(wrapper.text()).toContain('Your role, view<U+202E>er, cannot triage')
    })

    it.each([
      ['an archived project', { archived: true }],
      ['a finding merged into another', { merged: true }],
    ])('is told nothing of a role on %s, which takes no decision', async (_name, props) => {
      const wrapper = await panel(props)

      expect(wrapper.text()).not.toContain('Your role')
      expect(form(wrapper).exists()).toBe(false)
      expect(names(wrapper)).toEqual([])
      expect(verdict(wrapper).text()).toBe('Undecided')
    })
  })
})
