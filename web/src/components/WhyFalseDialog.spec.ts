import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import WhyFalseDialog from './WhyFalseDialog.vue'

let mounted: VueWrapper | undefined

async function dialog(props: Record<string, unknown> = {}) {
  mounted = mount(WhyFalseDialog, { props: { open: true, ...props }, attachTo: document.body })
  await flushPromises()
  return mounted
}

const content = () => document.body.querySelector('[role="dialog"]')
const button = (name: string) => [...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(candidate => candidate.textContent?.trim() === name)!
const radios = () => [...document.body.querySelectorAll<HTMLElement>('[role="dialog"] [role="radio"]')]
const field = (name: string) => [...document.body.querySelectorAll<HTMLElement>('[role="dialog"] textarea, [role="dialog"] input')].find(candidate => candidate.id !== '' && document.querySelector(`label[for="${candidate.id}"]`)?.textContent === name)

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('whyFalseDialog', () => {
  it('asks why false, with its two reasons as a radio group, a note, Cancel and a Record that is always there to press', async () => {
    await dialog()

    expect(document.getElementById(content()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Why false?')
    expect(radios().map(radio => document.querySelector(`label[for="${radio.id}"]`)?.textContent)).toEqual([
      'Wrong claim: the code does not do what the claim says',
      'Checked elsewhere: code the voters were not shown refutes it',
    ])
    expect(document.body.querySelector('[role="radiogroup"]')?.getAttribute('aria-required')).toBe('true')
    expect(field('Note (optional)')).toBeDefined()
    expect(button('Cancel').getAttribute('type')).toBe('button')
    expect(button('Record false').disabled).toBe(false)
  })

  it('titles a batch with the number of findings it decides', async () => {
    await dialog({ count: 3 })

    expect(document.getElementById(content()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Why false? (3 findings)')
  })

  it('records the reason and the note it was given', async () => {
    const wrapper = await dialog()

    radios()[0]!.click()
    await flushPromises()
    const note = field('Note (optional)') as HTMLInputElement
    note.value = 'The route is private.'
    note.dispatchEvent(new Event('input', { bubbles: true }))
    await flushPromises()
    expect(button('Record false').disabled).toBe(false)
    button('Record false').click()
    await flushPromises()

    expect(wrapper.emitted('record')).toEqual([[{ axis: 'judgement', value: 'false', reason: 'wrong-claim', note: 'The route is private.' }]])
  })

  it('asks where the code is for checked elsewhere alone, with its help, and sends the places one a line, at most 16, refusing more under the field', async () => {
    const wrapper = await dialog()
    expect(field('Where is that code?')).toBeUndefined()

    radios()[1]!.click()
    await flushPromises()
    const where = field('Where is that code?') as HTMLTextAreaElement
    expect(where).toBeDefined()
    expect(document.body.querySelector('[role="dialog"]')!.textContent).toContain('One location a line: path:start-end, at most 16.')
    expect(where.getAttribute('aria-describedby')).toBe(document.body.querySelector('[data-slot="field-description"]')!.id)

    const places = Array.from({ length: 20 }, (_, index) => `src/g.ts:${index + 1}-${index + 2}`)
    where.value = places.join('\n')
    where.dispatchEvent(new Event('input', { bubbles: true }))
    await flushPromises()
    expect(where.value.split('\n')).toHaveLength(20)
    expect(document.body.querySelector('[role="dialog"]')!.textContent).toContain('At most 16 locations.')
    expect(button('Record false').disabled).toBe(true)
    where.value = places.slice(0, 16).join('\n')
    where.dispatchEvent(new Event('input', { bubbles: true }))
    await flushPromises()
    button('Record false').click()
    await flushPromises()

    const [[draft]] = wrapper.emitted('record') as [[{ locations: string[] }]]
    expect(draft.locations).toHaveLength(16)
    expect(draft.locations[0]).toBe('src/g.ts:1-2')
  })

  it('takes the places away when the reason changes to the other', async () => {
    const wrapper = await dialog()
    radios()[1]!.click()
    await flushPromises()
    radios()[0]!.click()
    await flushPromises()
    button('Record false').click()
    await flushPromises()

    expect('locations' in (wrapper.emitted('record')![0]![0] as object)).toBe(false)
  })

  it('shows what the platform refused under its field, as text', async () => {
    await dialog({ refusal: `Locations ${String.fromCharCode(0x202E)}are no paths.` })

    const refusal = document.body.querySelector('[role="dialog"] [role="alert"]')!
    expect(refusal.textContent).toBe('Locations <U+202E>are no paths.')
  })

  it('waits while a decision is recorded', async () => {
    await dialog({ busy: true })
    radios()[0]!.click()
    await flushPromises()

    expect(button('Record false').getAttribute('aria-disabled')).toBe('true')
    expect(button('Record false').disabled).toBe(false)
  })

  it('closes on Cancel and on Escape, and gives the focus back to where it was', async () => {
    const opener = document.createElement('button')
    document.body.append(opener)
    opener.focus()
    const wrapper = await dialog({ open: false })
    await wrapper.setProps({ open: true })
    await flushPromises()

    button('Cancel').click()
    await flushPromises()
    expect(wrapper.emitted('update:open')).toEqual([[false]])
    await wrapper.setProps({ open: false })
    await flushPromises()
    await nextTick()
    expect(document.activeElement).toBe(opener)

    await wrapper.setProps({ open: true })
    await flushPromises()
    content()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(wrapper.emitted('update:open')).toEqual([[false], [false]])
  })
})
