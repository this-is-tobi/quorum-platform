import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useSession } from '~/composables/useSession'
import { fakePlatform, problem } from '~/test/platform'
import SuppressDialog from './SuppressDialog.vue'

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
  vi.useFakeTimers({ now: new Date(2026, 11, 10, 12, 0, 0), toFake: ['Date'] })
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer(settingsPath, { body: { notExploitableDays: 180, suppressionDays: 180 } })
  useSession().reset()
  useSession().me.value = triager
})

afterEach(() => {
  vi.useRealTimers()
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

async function dialog(props: Record<string, unknown> = {}) {
  mounted = mount(SuppressDialog, { attachTo: document.body, props: { open: true, number: 123, ...props } })
  await flushPromises()
  return mounted
}

const content = () => document.body.querySelector<HTMLElement>('[role="dialog"]')!
const button = (name: string) => [...content().querySelectorAll<HTMLButtonElement>('button')].find(candidate => candidate.textContent?.trim() === name)!
const radios = () => [...content().querySelectorAll<HTMLElement>('[role="radio"]')]
const radioNamed = (name: string) => radios().find(radio => document.querySelector(`label[for="${radio.id}"]`)?.textContent?.trim() === name)!
const checkbox = () => content().querySelector<HTMLElement>('[role="checkbox"]')
const note = () => content().querySelector<HTMLTextAreaElement>('textarea')!
const alerts = () => [...content().querySelectorAll<HTMLElement>('[role="alert"]')]
const words = () => content().textContent ?? ''

describe('suppressDialog', () => {
  it('is titled with the finding, says what a suppression hides, the days, the re-checks, the note and its two buttons', async () => {
    await dialog()

    expect(document.getElementById(content().getAttribute('aria-labelledby')!)?.textContent).toBe('Suppress #123')
    expect(words()).toContain('A suppressed finding leaves the queue until its suppression ends. It hides this finding alone.')
    expect(content().getAttribute('aria-describedby')).not.toBeNull()
    expect(document.getElementById(content().getAttribute('aria-describedby')!)?.textContent).toContain('It hides this finding alone.')
    expect(words()).toContain('Until 2027-06-08 (180 days, the organization\'s setting)')
    expect(radios().map(radio => document.querySelector(`label[for="${radio.id}"]`)?.textContent?.trim())).toEqual(['When its row changes: the line of code it cites', 'When its file changes: any line of it', 'On the date alone'])
    expect([...content().querySelectorAll('label')].map(label => label.textContent?.trim())).toContain('Note')
    expect(button('Suppress').getAttribute('type')).toBe('submit')
    expect(button('Cancel').getAttribute('type')).toBe('button')
    expect(content().querySelector('fieldset legend')!.textContent).toBe('Re-check')
  })

  it('has the re-check on its row chosen, and records it with the note', async () => {
    const wrapper = await dialog()
    expect(radios().map(radio => radio.getAttribute('aria-checked'))).toEqual(['true', 'false', 'false'])

    note().value = 'A fixture the tests read.'
    note().dispatchEvent(new Event('input', { bubbles: true }))
    await flushPromises()
    button('Suppress').click()
    await flushPromises()

    expect(wrapper.emitted('record')).toEqual([[{ axis: 'suppression', value: 'suppressed', recheck: 'row', note: 'A fixture the tests read.' }]])
  })

  it('records the re-check on its file, and none for the date alone', async () => {
    const wrapper = await dialog()

    radioNamed('When its file changes: any line of it').click()
    await flushPromises()
    button('Suppress').click()
    await flushPromises()
    radioNamed('On the date alone').click()
    await flushPromises()
    button('Suppress').click()
    await flushPromises()

    expect(wrapper.emitted('record')).toEqual([
      [{ axis: 'suppression', value: 'suppressed', recheck: 'file', note: '' }],
      [{ axis: 'suppression', value: 'suppressed', note: '' }],
    ])
  })

  it('holds a note of at most 2,000 characters and forgets what was typed when it opens again', async () => {
    await dialog()
    expect(note().maxLength).toBe(2000)
    expect(note().getAttribute('rows')).toBe('2')

    radioNamed('On the date alone').click()
    note().value = 'Typed.'
    note().dispatchEvent(new Event('input', { bubbles: true }))
    await flushPromises()
    await mounted!.setProps({ open: false })
    await flushPromises()
    await mounted!.setProps({ open: true })
    await flushPromises()

    expect(note().value).toBe('')
    expect(radios().map(radio => radio.getAttribute('aria-checked'))).toEqual(['true', 'false', 'false'])
  })

  it('closes on Cancel, telling the page, and records nothing', async () => {
    const wrapper = await dialog()

    button('Cancel').click()
    await flushPromises()

    expect(wrapper.emitted('update:open')).toEqual([[false]])
    expect(wrapper.emitted('record')).toBeUndefined()
  })

  it('shows a refusal in the platform\'s words, tied to the re-checks it is about, and puts the focus on the chosen one', async () => {
    const wrapper = await dialog()

    await wrapper.setProps({ refusal: 'A suppression takes none of those.' })
    await flushPromises()

    expect(alerts().map(alert => alert.textContent?.trim())).toEqual(['A suppression takes none of those.'])
    const group = content().querySelector('[role="radiogroup"]')!
    expect(group.getAttribute('aria-invalid')).toBe('true')
    expect((group.getAttribute('aria-describedby') ?? '').split(' ')).toContain(alerts()[0]!.id)
    expect(document.activeElement).toBe(radios()[0])
  })

  describe('the days', () => {
    it('are the organization\'s, read from the platform when the dialog opens, and say the date they end on', async () => {
      fake.answer(settingsPath, { body: { notExploitableDays: 30, suppressionDays: 90 } })

      await dialog()

      expect(fake.made(settingsPath)).toHaveLength(1)
      expect(words()).toContain('Until 2027-03-10 (90 days, the organization\'s setting)')
      expect(words()).not.toContain('180')
    })

    it('say 1 day in the singular', async () => {
      fake.answer(settingsPath, { body: { notExploitableDays: 30, suppressionDays: 1 } })

      await dialog()

      expect(words()).toContain('Until 2026-12-11 (1 day, the organization\'s setting)')
    })

    it('are read again each time it opens, so that a change an admin made is what is said', async () => {
      await dialog()
      expect(words()).toContain('(180 days')

      fake.answer(settingsPath, { body: { notExploitableDays: 180, suppressionDays: 7 } })
      await mounted!.setProps({ open: false })
      await flushPromises()
      await mounted!.setProps({ open: true })
      await flushPromises()

      expect(fake.made(settingsPath)).toHaveLength(2)
      expect(words()).toContain('Until 2026-12-17 (7 days, the organization\'s setting)')
    })

    it('say nothing while they load and Loading the expiries… after 300 ms, and the person can suppress meanwhile', async () => {
      vi.useFakeTimers({ now: new Date(2026, 11, 10, 12, 0, 0), toFake: ['Date', 'setTimeout', 'clearTimeout'] })
      let answer: (response: Response) => void = () => {}
      platform.current = () => new Promise<Response>((resolve) => {
        answer = resolve
      })

      const wrapper = await dialog()
      await vi.advanceTimersByTimeAsync(299)
      expect(words()).not.toContain('Loading')
      expect(words()).not.toContain('Until')
      await vi.advanceTimersByTimeAsync(1)
      expect(words()).toContain('Loading the expiries…')
      expect(content().querySelector('[role="status"]')!.textContent).toBe('Loading the expiries…')
      expect(button('Suppress').disabled).toBe(false)
      button('Suppress').click()
      await flushPromises()
      expect(wrapper.emitted('record')).toHaveLength(1)

      answer(new Response(JSON.stringify({ notExploitableDays: 60, suppressionDays: 14 }), { status: 200, headers: { 'content-type': 'application/json' } }))
      await vi.advanceTimersByTimeAsync(0)
      await flushPromises()

      expect(words()).not.toContain('Loading')
      expect(words()).toContain('Until 2026-12-24 (14 days, the organization\'s setting)')
    })

    it('did not load: say it in the platform\'s words with a Reload that asks again, and the person can still suppress', async () => {
      fake.answer(settingsPath, problem(500, 'internal', 'Something went wrong on the platform\'s side.'))

      const wrapper = await dialog()

      expect(words()).toContain('The expiries did not load: Something went wrong on the platform\'s side. Reload to try again.')
      expect(words()).not.toContain('Until')
      expect(button('Suppress').disabled).toBe(false)
      button('Suppress').click()
      await flushPromises()
      expect(wrapper.emitted('record')![0]![0]).toMatchObject({ axis: 'suppression', value: 'suppressed', recheck: 'row' })

      fake.answer(settingsPath, { body: { notExploitableDays: 180, suppressionDays: 45 } })
      button('Reload').click()
      await flushPromises()

      expect(words()).toContain('Until 2027-01-24 (45 days, the organization\'s setting)')
      expect(words()).not.toContain('did not load')
    })
  })

  describe('the checkbox of an admin', () => {
    it('is not there for a triager, who never expires nothing', async () => {
      await dialog()

      expect(checkbox()).toBeNull()
      expect(words()).not.toContain('Never expire')
    })

    it('is Never expire (a re-check is then needed), which an admin\'s suppression with a re-check records', async () => {
      useSession().me.value = admin
      const wrapper = await dialog()

      expect(document.querySelector(`label[for="${checkbox()!.id}"]`)!.textContent?.trim()).toBe('Never expire (a re-check is then needed)')
      expect(checkbox()!.getAttribute('aria-checked')).toBe('false')
      checkbox()!.click()
      await flushPromises()
      radioNamed('When its file changes: any line of it').click()
      await flushPromises()
      button('Suppress').click()
      await flushPromises()

      expect(wrapper.emitted('record')).toEqual([[{ axis: 'suppression', value: 'suppressed', recheck: 'file', never: true, note: '' }]])
    })

    it('is refused on the date alone, in the platform\'s words and with no request: nothing is recorded, the group says why, and the focus is on it', async () => {
      useSession().me.value = admin
      const wrapper = await dialog()

      checkbox()!.click()
      await flushPromises()
      radioNamed('On the date alone').click()
      await flushPromises()
      button('Suppress').click()
      await flushPromises()

      expect(wrapper.emitted('record')).toBeUndefined()
      expect(alerts().map(alert => alert.textContent?.trim())).toEqual(['A suppression that never expires needs a re-check: its row or its file.'])
      const group = content().querySelector('[role="radiogroup"]')!
      expect(group.getAttribute('aria-invalid')).toBe('true')
      expect((group.getAttribute('aria-describedby') ?? '').split(' ')).toContain(alerts()[0]!.id)
      expect(document.activeElement).toBe(radioNamed('On the date alone'))

      radioNamed('When its row changes: the line of code it cites').click()
      await flushPromises()
      expect(alerts()).toEqual([])
      expect(group.hasAttribute('aria-invalid')).toBe(false)
      button('Suppress').click()
      await flushPromises()
      expect(wrapper.emitted('record')).toEqual([[{ axis: 'suppression', value: 'suppressed', recheck: 'row', never: true, note: '' }]])
    })

    it('says It never expires. in the place of the date while it is checked, whatever the read of the days did, and the date again when it is not', async () => {
      useSession().me.value = admin
      await dialog()
      expect(words()).toContain('(180 days, the organization\'s setting)')

      checkbox()!.click()
      await flushPromises()
      expect(words()).toContain('It never expires.')
      expect(words()).not.toContain('Until')

      checkbox()!.click()
      await flushPromises()
      expect(words()).not.toContain('It never expires.')
      expect(words()).toContain('(180 days, the organization\'s setting)')
    })

    it('says It never expires. where the days did not load, in place of the failure', async () => {
      useSession().me.value = admin
      fake.answer(settingsPath, problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      await dialog()
      expect(words()).toContain('The expiries did not load')

      checkbox()!.click()
      await flushPromises()

      expect(words()).toContain('It never expires.')
      expect(words()).not.toContain('did not load')
    })

    it('is unchecked again when the dialog opens again', async () => {
      useSession().me.value = admin
      await dialog()
      checkbox()!.click()
      await flushPromises()
      await mounted!.setProps({ open: false })
      await flushPromises()
      await mounted!.setProps({ open: true })
      await flushPromises()

      expect(checkbox()!.getAttribute('aria-checked')).toBe('false')
    })
  })
})
