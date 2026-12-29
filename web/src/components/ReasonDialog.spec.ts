import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useSession } from '~/composables/useSession'
import { whyFalse, whyNotExploitable } from '~/lib/words/judgement'
import { fakePlatform, problem } from '~/test/platform'
import ReasonDialog from './ReasonDialog.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const settingsPath = 'GET /v1/settings/triage'
const person = (role: string, permissions: string[]) => ({ name: 'Tess', issuerHost: 'keycloak.example.com', subject: 'tess', mode: 'oidc' as const, role, permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const triager = person('triager', ['findings.read', 'decisions.write'])
const admin = person('admin', ['findings.read', 'decisions.write', 'settings.read', 'settings.write'])
let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer(settingsPath, { body: { notExploitableDays: 180, suppressionDays: 180 } })
  useSession().reset()
  useSession().me.value = triager
})

async function dialog(props: Record<string, unknown> = {}) {
  mounted = mount(ReasonDialog, { attachTo: document.body, props: { open: true, value: 'false', words: whyFalse, ...props } })
  await flushPromises()
  return mounted
}

const radio = (index: number) => document.body.querySelectorAll<HTMLElement>('[role="dialog"] [role="radio"]')[index]!
const locations = () => document.body.querySelector<HTMLTextAreaElement>('textarea')!
const refusals = () => [...document.body.querySelectorAll<HTMLElement>('[role="dialog"] [role="alert"]')]
const recordButton = (name: string) => [...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(button => button.textContent?.trim() === name)!
const describedBy = (element: Element) => (element.getAttribute('aria-describedby') ?? '').split(' ').filter(id => id !== '')

async function chooseCheckedElsewhere() {
  radio(1).click()
  await flushPromises()
}

async function type(text: string) {
  const field = locations()
  field.value = text
  field.dispatchEvent(new Event('input', { bubbles: true }))
  await flushPromises()
}

const lines = (count: number) => Array.from({ length: count }, (_, index) => `src/file-${index + 1}.ts:1-2`).join('\n')

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

const choose = () => document.body.querySelector<HTMLElement>('[role="dialog"] [role="alert"]')

describe('reasonDialog', () => {
  describe('the choices', () => {
    it('are a fieldset named Reason by its legend, whose group keeps the name, each choice a framed row that is its own label', async () => {
      await dialog()

      const set = document.body.querySelector('[role="dialog"] fieldset')!
      const legend = set.querySelector('legend')!
      expect(legend.textContent?.trim()).toBe('Reason')
      const group = set.querySelector('[role="radiogroup"]')!
      expect(group.getAttribute('aria-labelledby')).toBe(legend.id)
      const rows = [...group.querySelectorAll('label')]
      expect(rows).toHaveLength(2)
      for (const row of rows) {
        expect(row.classList.contains('border-[1.5px]')).toBe(true)
        expect(row.contains(row.querySelector('[role="radio"]'))).toBe(true)
      }
    })

    it('are followed by a note of three lines, a textarea that holds at most 2,000 characters', async () => {
      await dialog()

      const note = [...document.body.querySelectorAll<HTMLTextAreaElement>('[role="dialog"] textarea')].find(field => field.id.endsWith('-note'))!
      expect(note.getAttribute('rows')).toBe('3')
      expect(note.maxLength).toBe(2000)
      expect(document.body.querySelector('[role="dialog"] input[type="text"]')).toBeNull()
    })
  })

  describe('the button pressed with no reason chosen', () => {
    it('records nothing, says Choose a reason. under the choices, marks the group invalid and tied to it, and moves the focus to the first choice', async () => {
      const wrapper = await dialog()
      expect(recordButton('Record false').disabled).toBe(false)

      recordButton('Record false').click()
      await flushPromises()

      expect(wrapper.emitted('record')).toBeUndefined()
      expect(choose()!.textContent?.trim()).toBe('Choose a reason.')
      const group = document.body.querySelector('[role="radiogroup"]')!
      expect(group.getAttribute('aria-invalid')).toBe('true')
      expect(describedBy(group)).toEqual([choose()!.id])
      expect(group.nextElementSibling).toBe(choose())
      expect(document.activeElement).toBe(radio(0))
    })

    it('takes the sentence away once a reason is chosen, and then records it', async () => {
      const wrapper = await dialog()
      recordButton('Record false').click()
      await flushPromises()

      radio(0).click()
      await flushPromises()

      expect(choose()).toBeNull()
      expect(document.body.querySelector('[role="radiogroup"]')!.hasAttribute('aria-invalid')).toBe(false)
      recordButton('Record false').click()
      await flushPromises()
      expect(wrapper.emitted('record')![0]![0]).toMatchObject({ value: 'false', reason: 'wrong-claim' })
    })

    it('says it for the not exploitable dialog as well, and forgets it when the dialog opens again', async () => {
      const wrapper = await dialog({ value: 'not-exploitable', words: whyNotExploitable })
      recordButton('Record not exploitable').click()
      await flushPromises()
      expect(choose()!.textContent?.trim()).toBe('Choose a reason.')

      await wrapper.setProps({ open: false })
      await wrapper.setProps({ open: true })
      await flushPromises()

      expect(choose()).toBeNull()
    })
  })

  describe('a refusal of the platform', () => {
    it('is drawn under the reasons, which are marked invalid and tied to it, when the dialog asks for no locations', async () => {
      await dialog({ refusal: 'reason: false needs wrong-claim or checked-elsewhere' })

      expect(refusals().map(alert => alert.textContent?.trim())).toEqual(['reason: false needs wrong-claim or checked-elsewhere'])
      const group = document.body.querySelector('[role="radiogroup"]')!
      expect(group.getAttribute('aria-invalid')).toBe('true')
      expect(describedBy(group)).toEqual([refusals()[0]!.id])
      expect(group.nextElementSibling).toBe(refusals()[0])
    })

    it('is drawn under Where is that code?, which is marked invalid and tied to it, when the dialog asks for locations', async () => {
      await dialog({ refusal: 'locations: each is path:start-end' })
      await chooseCheckedElsewhere()

      const field = locations()
      expect(refusals().map(alert => alert.textContent?.trim())).toEqual(['locations: each is path:start-end'])
      expect(field.getAttribute('aria-invalid')).toBe('true')
      expect(describedBy(field)).toContain(refusals()[0]!.id)
      expect(field.closest('[data-slot="field"]')!.contains(refusals()[0]!)).toBe(true)
      expect(document.body.querySelector('[role="radiogroup"]')!.hasAttribute('aria-invalid')).toBe(false)
    })

    it('is drawn under the reasons of the not exploitable dialog, which asks for no locations', async () => {
      await dialog({ value: 'not-exploitable', words: whyNotExploitable, refusal: 'reason: not-exploitable needs a reason' })

      expect(document.body.querySelector('[role="radiogroup"]')!.getAttribute('aria-invalid')).toBe('true')
      expect(refusals()).toHaveLength(1)
    })

    it('draws the words a person or a result wrote as the text they are', async () => {
      await dialog({ refusal: `a${String.fromCharCode(0x202E)}b` })

      expect(refusals()[0]!.textContent).toBe('a<U+202E>b')
    })

    it('marks nothing invalid while there is none', async () => {
      await dialog()
      await chooseCheckedElsewhere()

      expect(refusals()).toHaveLength(0)
      expect(locations().hasAttribute('aria-invalid')).toBe(false)
      expect(document.body.querySelector('[role="radiogroup"]')!.hasAttribute('aria-invalid')).toBe(false)
    })
  })

  describe('a seventeenth location', () => {
    it('stays in the field as typed, and is refused under it, with the field marked invalid and Record false disabled', async () => {
      const wrapper = await dialog()
      await chooseCheckedElsewhere()

      await type(lines(17))

      expect(locations().value).toBe(lines(17))
      expect(refusals().map(alert => alert.textContent?.trim())).toEqual(['At most 16 locations.'])
      expect(locations().getAttribute('aria-invalid')).toBe('true')
      expect(describedBy(locations())).toContain(refusals()[0]!.id)
      expect(recordButton('Record false').disabled).toBe(true)
      expect(wrapper.emitted('record')).toBeUndefined()
    })

    it('is let go once 16 or fewer remain: nothing is refused and the decision records the 16', async () => {
      const wrapper = await dialog()
      await chooseCheckedElsewhere()
      await type(lines(17))

      await type(lines(16))

      expect(refusals()).toHaveLength(0)
      expect(locations().hasAttribute('aria-invalid')).toBe(false)
      expect(recordButton('Record false').disabled).toBe(false)
      recordButton('Record false').click()
      await flushPromises()
      expect(wrapper.emitted('record')![0]![0]).toMatchObject({ axis: 'judgement', value: 'false', reason: 'checked-elsewhere', locations: lines(16).split('\n') })
    })

    it('counts the places and not the blank lines or the white space around them', async () => {
      await dialog()
      await chooseCheckedElsewhere()

      await type(`${lines(16)}\n\n   \n`)

      expect(refusals()).toHaveLength(0)
      expect(recordButton('Record false').disabled).toBe(false)
    })

    it('shows both the platform\'s refusal and this one, each tied to the field', async () => {
      await dialog({ refusal: 'locations: each is path:start-end' })
      await chooseCheckedElsewhere()

      await type(lines(17))

      expect(refusals().map(alert => alert.textContent?.trim())).toEqual(['At most 16 locations.', 'locations: each is path:start-end'])
      expect(describedBy(locations())).toEqual(expect.arrayContaining(refusals().map(alert => alert.id)))
    })
  })

  describe('how long a not exploitable judgement holds', () => {
    const description = () => document.body.querySelector('[role="dialog"]')!.textContent ?? ''

    afterEach(() => {
      vi.useRealTimers()
    })

    it('is the days the organization set, read from the platform when the dialog opens', async () => {
      fake.answer(settingsPath, { body: { notExploitableDays: 45, suppressionDays: 90 } })

      await dialog({ value: 'not-exploitable', words: whyNotExploitable, open: false })
      expect(fake.made(settingsPath)).toHaveLength(0)
      await mounted!.setProps({ open: true })
      await flushPromises()

      expect(fake.made(settingsPath)).toHaveLength(1)
      expect(description()).toContain('It expires after 45 days, then reads undecided again.')
      expect(description()).not.toContain('180')
    })

    it('is read again each time it opens, so that a change an admin made is what is said', async () => {
      await dialog({ value: 'not-exploitable', words: whyNotExploitable })
      expect(description()).toContain('It expires after 180 days')

      fake.answer(settingsPath, { body: { notExploitableDays: 7, suppressionDays: 180 } })
      await mounted!.setProps({ open: false })
      await flushPromises()
      await mounted!.setProps({ open: true })
      await flushPromises()

      expect(fake.made(settingsPath)).toHaveLength(2)
      expect(description()).toContain('It expires after 7 days, then reads undecided again.')
    })

    it('is no part of a false judgement, which reads nothing and says nothing of days', async () => {
      await dialog()

      expect(fake.requests).toHaveLength(0)
      expect(description()).not.toContain('expires')
    })

    it('says it is loading once the read has taken 300 ms, and leaves Record to press meanwhile', async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
      let answer: (response: Response) => void = () => {}
      platform.current = () => new Promise<Response>((resolve) => {
        answer = resolve
      })

      await dialog({ value: 'not-exploitable', words: whyNotExploitable })
      await vi.advanceTimersByTimeAsync(299)
      expect(description()).not.toContain('Loading')
      await vi.advanceTimersByTimeAsync(1)
      expect(description()).toContain('Loading the expiries…')
      expect(document.body.querySelector('[role="dialog"] [role="status"]')!.textContent).toBe('Loading the expiries…')
      expect(recordButton('Record not exploitable').disabled).toBe(false)

      answer(new Response(JSON.stringify({ notExploitableDays: 60, suppressionDays: 180 }), { status: 200, headers: { 'content-type': 'application/json' } }))
      await vi.advanceTimersByTimeAsync(0)
      await flushPromises()

      expect(description()).not.toContain('Loading')
      expect(document.body.querySelector('[role="dialog"] [role="status"]')).toBeNull()
      expect(description()).toContain('It expires after 60 days, then reads undecided again.')
    })

    it('says the days did not load in the platform\'s words, with a Reload that asks again, and still lets the person record', async () => {
      fake.answer(settingsPath, problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      const wrapper = await dialog({ value: 'not-exploitable', words: whyNotExploitable })

      expect(description()).toContain('The expiries did not load: Something went wrong on the platform\'s side. Reload to try again.')
      expect(description()).not.toContain('It expires after')
      expect(recordButton('Record not exploitable').disabled).toBe(false)
      radio(0).click()
      await flushPromises()
      recordButton('Record not exploitable').click()
      await flushPromises()
      expect(wrapper.emitted('record')![0]![0]).toMatchObject({ axis: 'judgement', value: 'not-exploitable', reason: 'not-in-execute-path' })

      fake.answer(settingsPath, { body: { notExploitableDays: 90, suppressionDays: 180 } })
      recordButton('Reload').click()
      await flushPromises()

      expect(description()).toContain('It expires after 90 days, then reads undecided again.')
      expect(description()).not.toContain('did not load')
    })
  })

  describe('the checkbox of an admin', () => {
    const checkbox = () => document.body.querySelector<HTMLElement>('[role="dialog"] [role="checkbox"]')
    const description = () => document.body.querySelector('[role="dialog"]')!.textContent ?? ''

    it('is not there for a triager, who never expires nothing', async () => {
      await dialog({ value: 'not-exploitable', words: whyNotExploitable })

      expect(checkbox()).toBeNull()
      expect(description()).not.toContain('Never expire')
      expect(description()).toContain('It expires after 180 days, then reads undecided again.')
    })

    it('is Never expire, which says the judgement never expires in place of the days and is sent as never', async () => {
      useSession().me.value = admin
      const wrapper = await dialog({ value: 'not-exploitable', words: whyNotExploitable })

      expect(document.querySelector(`label[for="${checkbox()!.id}"]`)!.textContent?.trim()).toBe('Never expire')
      expect(checkbox()!.getAttribute('aria-checked')).toBe('false')
      expect(description()).toContain('It expires after 180 days, then reads undecided again.')
      checkbox()!.click()
      await flushPromises()

      expect(checkbox()!.getAttribute('aria-checked')).toBe('true')
      expect(description()).toContain('It never expires.')
      expect(description()).not.toContain('It expires after')
      radio(0).click()
      await flushPromises()
      recordButton('Record not exploitable').click()
      await flushPromises()

      expect(wrapper.emitted('record')).toEqual([[{ axis: 'judgement', value: 'not-exploitable', reason: 'not-in-execute-path', never: true, note: '' }]])
    })

    it('says the days again when it is unchecked, and sends no never', async () => {
      useSession().me.value = admin
      const wrapper = await dialog({ value: 'not-exploitable', words: whyNotExploitable })

      checkbox()!.click()
      await flushPromises()
      checkbox()!.click()
      await flushPromises()
      expect(description()).toContain('It expires after 180 days, then reads undecided again.')
      radio(1).click()
      await flushPromises()
      recordButton('Record not exploitable').click()
      await flushPromises()

      expect(wrapper.emitted('record')![0]![0]).not.toHaveProperty('never')
    })

    it('says it never expires whatever the read of the days did, and leaves the failure when it is unchecked', async () => {
      useSession().me.value = admin
      fake.answer(settingsPath, problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      await dialog({ value: 'not-exploitable', words: whyNotExploitable })
      expect(description()).toContain('The expiries did not load')

      checkbox()!.click()
      await flushPromises()
      expect(description()).toContain('It never expires.')
      expect(description()).not.toContain('did not load')

      checkbox()!.click()
      await flushPromises()
      expect(description()).toContain('The expiries did not load')
    })

    it('is unchecked again when the dialog opens again', async () => {
      useSession().me.value = admin
      await dialog({ value: 'not-exploitable', words: whyNotExploitable })
      checkbox()!.click()
      await flushPromises()
      await mounted!.setProps({ open: false })
      await flushPromises()
      await mounted!.setProps({ open: true })
      await flushPromises()

      expect(checkbox()!.getAttribute('aria-checked')).toBe('false')
      expect(description()).toContain('It expires after 180 days')
    })

    it('is not there for the batch, whose request takes no never, nor for a false judgement', async () => {
      useSession().me.value = admin
      await dialog({ value: 'not-exploitable', words: whyNotExploitable, count: 3 })
      expect(checkbox()).toBeNull()
      mounted!.unmount()
      document.body.replaceChildren()

      await dialog({ value: 'false', words: whyFalse })
      expect(checkbox()).toBeNull()
    })
  })
})
