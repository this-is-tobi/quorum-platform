import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import Chooser from './Chooser.vue'

let mounted: ReturnType<typeof mount> | undefined

async function chooser(kind: 'false' | 'not-exploitable', extra: { busy?: boolean, refusal?: string } = {}) {
  mounted = mount(Chooser, { props: { kind, open: true, busy: false, refusal: '', ...extra }, attachTo: document.body })
  await flushPromises()
  return mounted
}

const panel = () => document.body.querySelector<HTMLElement>('[role="dialog"]')!
// Where the focus is when the chooser opens, which is where its keys are typed.
const inner = () => panel().querySelector<HTMLElement>('[tabindex="-1"]')!

function press(key: string, target: Element = inner()) {
  const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true })
  target.dispatchEvent(event)
  return event
}

const chosen = (wrapper: Awaited<ReturnType<typeof chooser>>) => wrapper.emitted('choose')?.map(([draft]) => draft)

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('chooser', () => {
  it('asks why a finding is false, with the keys of its two reasons', async () => {
    await chooser('false')

    // The dialog is named by its heading's words, not by the trigger Reka would name it by.
    expect(panel().getAttribute('aria-label')).toBe('Why false?')
    expect(panel().hasAttribute('aria-labelledby')).toBe(false)
    expect(panel().querySelector('h2')?.textContent).toBe('Why false?')
    expect(Array.from(panel().querySelectorAll('[role="group"] button'), button => button.querySelector('span')?.textContent)).toEqual([
      'wrong claim: the code does not do what the claim says',
      'checked elsewhere: code the voters were not shown refutes it',
    ])
    expect(panel().textContent).toContain('Note (optional)')
    expect(panel().textContent).toContain('Enter records it · Escape cancels')
  })

  it('asks why a finding is not exploitable, with the keys of its three reasons', async () => {
    await chooser('not-exploitable')

    expect(panel().querySelector('h2')?.textContent).toBe('Why not exploitable?')
    expect(Array.from(panel().querySelectorAll('[role="group"] button kbd'), key => key.textContent)).toEqual(['p', 'c', 'm'])
  })

  it('picks a reason with its key and records it with enter, the note typed beside it', async () => {
    const wrapper = await chooser('false')

    // With no reason picked, enter records nothing.
    press('Enter')
    expect(chosen(wrapper)).toBeUndefined()

    expect(press('w').defaultPrevented).toBe(true)
    await flushPromises()
    const note = panel().querySelector('input')!
    note.value = 'The guard stops it.'
    note.dispatchEvent(new Event('input', { bubbles: true }))
    // The kit's input passes what is typed on a tick later.
    await flushPromises()
    press('Enter')

    expect(chosen(wrapper)).toEqual([{ axis: 'judgement', value: 'false', reason: 'wrong-claim', note: 'The guard stops it.' }])
  })

  it('records a not exploitable judgement with the reason of the key', async () => {
    const wrapper = await chooser('not-exploitable')

    press('m')
    await flushPromises()
    press('Enter')

    expect(chosen(wrapper)).toEqual([{ axis: 'judgement', value: 'not-exploitable', reason: 'mitigated', note: '' }])
  })

  it('asks where the code is for checked elsewhere, one place a line, and records them', async () => {
    const wrapper = await chooser('false')

    press('c')
    await flushPromises()
    const places = panel().querySelector('textarea')!
    expect(panel().textContent).toContain('Where is that code? One location a line: path:start-end (at most 16).')
    // The content was drawn again, and the dialog is still named by its heading's words, not by its trigger.
    expect(panel().getAttribute('aria-label')).toBe('Why false?')
    expect(panel().hasAttribute('aria-labelledby')).toBe(false)
    expect(document.activeElement).toBe(places)
    places.value = 'src/guard.ts:3-9\nsrc/lib.ts:1-2'
    places.dispatchEvent(new Event('input', { bubbles: true }))
    // Enter in the places is a new line, and records nothing.
    expect(press('Enter', places).defaultPrevented).toBe(false)
    expect(chosen(wrapper)).toBeUndefined()
    Array.from(panel().querySelectorAll('button')).find(button => button.textContent?.trim() === 'Record')!.click()

    expect(chosen(wrapper)).toEqual([{ axis: 'judgement', value: 'false', reason: 'checked-elsewhere', locations: ['src/guard.ts:3-9', 'src/lib.ts:1-2'], note: '' }])
  })

  it('takes a letter typed in the note as the note\'s, and picks and records nothing', async () => {
    const wrapper = await chooser('false')
    const note = panel().querySelector('input')!

    for (const key of ['w', 'c']) {
      expect(press(key, note).defaultPrevented).toBe(false)
    }
    press('Enter', note)

    expect(chosen(wrapper)).toBeUndefined()
    expect(panel().querySelector('textarea')).toBeNull()
  })

  it('waits while a decision is being recorded, and shows why the platform refused one', async () => {
    const wrapper = await chooser('false', { refusal: 'locations: checked-elsewhere needs 1 to 16, each path:start-end' })
    press('w')
    await flushPromises()
    await wrapper.setProps({ busy: true })
    press('Enter')

    expect(chosen(wrapper)).toBeUndefined()
    expect(panel().querySelector('[role="alert"]')?.textContent).toBe('locations: checked-elsewhere needs 1 to 16, each path:start-end')
  })
})
