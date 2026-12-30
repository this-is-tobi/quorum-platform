import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import { useSession } from '~/composables/useSession'
import { fakePlatform, problem } from '~/test/platform'
import TriageSettingsCard from './TriageSettingsCard.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const person = (role: string, permissions: string[]) => ({ name: 'Ada', issuerHost: 'sso.example.com', subject: 'ada', mode: 'oidc' as const, role, permissions, projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } })
const admin = person('admin', ['settings.read', 'settings.write'])
const reader = person('viewer', ['settings.read'])
const path = 'GET /v1/settings/triage'
const savePath = 'PUT /v1/settings/triage'
const days = (notExploitableDays: number, suppressionDays: number) => ({ body: { notExploitableDays, suppressionDays } })
const refused = problem(422, 'settings.days-invalid', 'Each expiry is 1 to 3,650 days.')

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

async function card(me = admin) {
  useSession().me.value = me
  mounted = mount(TriageSettingsCard, { attachTo: document.body })
  await flushPromises()
  return mounted
}

const notExploitable = () => document.body.querySelector<HTMLInputElement>('#triage-not-exploitable')!
const suppression = () => document.body.querySelector<HTMLInputElement>('#triage-suppression')!
const save = () => [...document.body.querySelectorAll<HTMLButtonElement>('button')].find(candidate => candidate.textContent?.trim() === 'Save')!
const errors = () => [...document.body.querySelectorAll<HTMLElement>('[data-slot="field-error"]')]
const describedBy = (element: Element) => (element.getAttribute('aria-describedby') ?? '').split(' ').filter(id => id !== '')

async function type(input: HTMLInputElement, value: string) {
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await flushPromises()
}

async function press() {
  document.body.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await flushPromises()
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  fake.answer(path, days(180, 180))
})

afterEach(() => {
  vi.useRealTimers()
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('triageSettingsCard', () => {
  it('is a part named How long a decision holds by its heading, that says what the days are for', async () => {
    const wrapper = await card()

    const section = wrapper.get('section[aria-labelledby]')
    expect(section.get(`#${section.attributes('aria-labelledby')}`).text()).toBe('How long a decision holds')
    expect(section.get('h2').text()).toBe('How long a decision holds')
    expect(section.text()).toContain('A decision takes the days set when it is recorded. An admin may decide that one never expires.')
  })

  it('reads the days through the platform, for any role, and asks nothing else', async () => {
    await card()

    expect(fake.requests.map(request => `${request.method} ${new URL(request.url).pathname}`)).toEqual([path])
  })

  describe('for a role that sets them', () => {
    it('is two text inputs with the numeric keypad, each named by what it sets, holding the days read, with days after each', async () => {
      const wrapper = await card()

      expect(wrapper.findAll('label').map(label => label.text())).toEqual(['Not exploitable holds for', 'A suppression holds for'])
      expect(document.body.querySelector('label[for="triage-not-exploitable"]')).not.toBeNull()
      expect(document.body.querySelector('label[for="triage-suppression"]')).not.toBeNull()
      for (const input of [notExploitable(), suppression()]) {
        expect(input.type).toBe('text')
        expect(input.getAttribute('inputmode')).toBe('numeric')
        expect(input.getAttribute('autocomplete')).toBe('off')
        expect(document.getElementById(describedBy(input)[0]!)?.textContent).toBe('days.')
      }
      expect(notExploitable().value).toBe('180')
      expect(suppression().value).toBe('180')
      expect(wrapper.text()).toContain('Each is 1 to 3,650 days.')
      expect(save()).toBeDefined()
    })

    it('says day. after a field that holds 1, and days. again after any other', async () => {
      fake.answer(path, days(1, 365))
      await card()
      const unit = (input: HTMLInputElement) => document.getElementById(describedBy(input)[0]!)!.textContent
      expect([unit(notExploitable()), unit(suppression())]).toEqual(['day.', 'days.'])

      // The unit follows the field as it is typed.
      await type(notExploitable(), '10')
      await type(suppression(), ' 1 ')

      expect([unit(notExploitable()), unit(suppression())]).toEqual(['days.', 'day.'])
    })

    it('reads each as one sentence: its words, then the field and days, which no line parts', async () => {
      const wrapper = await card()

      const word = (part: Element) => part.tagName === 'INPUT' ? part.id : part.textContent?.trim()
      // What stands in an unbreakable group is read as one item of the sentence.
      const items = (sentence: Element) => [...sentence.children].map(part => part.matches('.whitespace-nowrap') ? [...part.children].map(word) : word(part))

      expect(wrapper.findAll('[data-sentence]').map(sentence => items(sentence.element))).toEqual([
        ['Not exploitable holds for', ['triage-not-exploitable', 'days.']],
        ['A suppression holds for', ['triage-suppression', 'days.']],
      ])
    })

    it('shows the days the platform holds, not the default', async () => {
      fake.answer(path, days(30, 365))

      await card()

      expect(notExploitable().value).toBe('30')
      expect(suppression().value).toBe('365')
    })

    it('saves both, sends the two days and nothing else, and says Saved.', async () => {
      fake.answer(savePath, days(30, 365))
      await card()

      await type(notExploitable(), '30')
      await type(suppression(), ' 365 ')
      await press()

      const [request] = fake.made(savePath)
      expect(await request!.json()).toEqual({ notExploitableDays: 30, suppressionDays: 365 })
      expect(toast).toHaveBeenLastCalledWith('Saved.', expect.objectContaining({ icon: expect.anything() }))
      expect(errors()).toHaveLength(0)
      expect(notExploitable().value).toBe('30')
      expect(suppression().value).toBe('365')
    })

    it('draws what the platform saved when it saved other days than were typed', async () => {
      fake.answer(savePath, days(31, 365))
      await card()

      await type(notExploitable(), '30')
      await press()

      expect(notExploitable().value).toBe('31')
    })

    it('puts the platform\'s refusal under the field it is about and puts the focus there, saying nothing was saved', async () => {
      fake.answer(savePath, refused)
      await card()

      await type(suppression(), '0')
      await press()

      expect(toast).not.toHaveBeenCalled()
      expect(errors().map(error => error.textContent?.trim())).toEqual(['Each expiry is 1 to 3,650 days.'])
      expect(suppression().getAttribute('aria-invalid')).toBe('true')
      expect(describedBy(suppression())).toContain(errors()[0]!.id)
      expect(suppression().closest('[data-slot="field"]')!.contains(errors()[0]!)).toBe(true)
      expect(notExploitable().hasAttribute('aria-invalid')).toBe(false)
      expect(document.activeElement).toBe(suppression())
    })

    it('sends a text that is no whole number as 0, which the platform refuses in its words', async () => {
      fake.answer(savePath, refused)
      await card()

      await type(notExploitable(), '3.5')
      await type(suppression(), 'a lot')
      await press()

      expect(await fake.made(savePath)[0]!.json()).toEqual({ notExploitableDays: 0, suppressionDays: 0 })
      expect(notExploitable().getAttribute('aria-invalid')).toBe('true')
      expect(suppression().getAttribute('aria-invalid')).toBe('true')
      expect(document.activeElement).toBe(notExploitable())
    })

    it('puts the focus on the first field in error when both are refused, and on the second when it alone is', async () => {
      fake.answer(savePath, refused)
      await card()

      await type(notExploitable(), '3651')
      await type(suppression(), '3651')
      await press()
      expect(document.activeElement).toBe(notExploitable())

      await type(notExploitable(), '3650')
      await press()
      expect(notExploitable().hasAttribute('aria-invalid')).toBe(false)
      expect(suppression().getAttribute('aria-invalid')).toBe('true')
      expect(document.activeElement).toBe(suppression())
    })

    it('takes the marks of a refusal away when the next save works', async () => {
      fake.answer(savePath, refused)
      await card()
      await type(suppression(), '0')
      await press()

      fake.answer(savePath, days(180, 20))
      await type(suppression(), '20')
      await press()

      expect(errors()).toHaveLength(0)
      expect(suppression().hasAttribute('aria-invalid')).toBe(false)
      expect(toast).toHaveBeenLastCalledWith('Saved.', expect.anything())
    })

    it('draws a refusal that is no field\'s above the buttons, as an alert, and says nothing was saved', async () => {
      fake.answer(savePath, problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      const wrapper = await card()

      await press()

      expect(toast).not.toHaveBeenCalled()
      expect(wrapper.get('[role="alert"]').text()).toBe('Something went wrong on the platform\'s side.')
      expect(notExploitable().hasAttribute('aria-invalid')).toBe(false)
      expect(suppression().hasAttribute('aria-invalid')).toBe(false)
    })

    it('makes no second request while one is under way', async () => {
      let answer: (response: Response) => void = () => {}
      await card()
      platform.current = (request) => {
        if (request.method === 'PUT') {
          return new Promise<Response>((resolve) => {
            answer = resolve
          })
        }
        return fake.fetch(request)
      }

      void press()
      await flushPromises()
      void press()
      await flushPromises()
      answer(new Response(JSON.stringify({ notExploitableDays: 180, suppressionDays: 180 }), { status: 200, headers: { 'content-type': 'application/json' } }))
      await flushPromises()

      expect(toast).toHaveBeenCalledTimes(1)
    })
  })

  describe('for a role that does not set them', () => {
    it('tells it the days each holds, in the platform\'s days, with no field and no Save', async () => {
      fake.answer(path, days(90, 30))

      const wrapper = await card(reader)

      expect(wrapper.text()).toContain('A not exploitable judgement holds 90 days; a suppression 30 days.')
      expect(wrapper.text()).toContain('A decision takes the days set when it is recorded. An admin may decide that one never expires.')
      expect(wrapper.findAll('input')).toHaveLength(0)
      expect(wrapper.findAll('button')).toHaveLength(0)
    })

    it('reads the same days a role that sets them does', async () => {
      await card(reader)

      expect(fake.made(path)).toHaveLength(1)
      expect(fake.requests).toHaveLength(1)
    })
  })

  describe('while it reads', () => {
    it('says nothing while the read is fast, and Loading the expiries… once it has taken 300 ms', async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
      let answer: (response: Response) => void = () => {}
      platform.current = () => new Promise<Response>((resolve) => {
        answer = resolve
      })
      useSession().me.value = admin
      mounted = mount(TriageSettingsCard, { attachTo: document.body })

      await vi.advanceTimersByTimeAsync(299)
      expect(mounted.text()).not.toContain('Loading')
      await vi.advanceTimersByTimeAsync(1)
      expect(mounted.get('[role="status"]').text()).toBe('Loading the expiries…')
      expect(document.body.querySelectorAll('input')).toHaveLength(0)

      answer(new Response(JSON.stringify({ notExploitableDays: 60, suppressionDays: 180 }), { status: 200, headers: { 'content-type': 'application/json' } }))
      await vi.advanceTimersByTimeAsync(0)
      await flushPromises()

      expect(mounted.text()).not.toContain('Loading')
      expect(notExploitable().value).toBe('60')
    })

    it('says the expiries did not load in the platform\'s words, with a Reload that asks again, and draws no field', async () => {
      fake.answer(path, problem(500, 'internal', 'Something went wrong on the platform\'s side; its log holds request abc.'))
      const wrapper = await card()

      expect(wrapper.text()).toContain('The expiries did not load: Something went wrong on the platform\'s side; its log holds request abc. Reload to try again.')
      expect(wrapper.findAll('input')).toHaveLength(0)
      expect(wrapper.text()).toContain('How long a decision holds')

      fake.answer(path, days(14, 28))
      await wrapper.findAll('button').find(button => button.text() === 'Reload')!.trigger('click')
      await flushPromises()

      expect(wrapper.text()).not.toContain('did not load')
      expect(notExploitable().value).toBe('14')
      expect(suppression().value).toBe('28')
    })
  })
})
