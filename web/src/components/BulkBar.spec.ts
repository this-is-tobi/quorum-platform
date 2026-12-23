import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import BulkBar from './BulkBar.vue'

let mounted: VueWrapper | undefined

function bar(props: Record<string, unknown> = {}) {
  mounted = mount(BulkBar, { attachTo: document.body, props: { count: 2, deciding: 2, allResolved: false, everyShownSelected: false, loaded: 50, matching: 50, ...props } })
  return mounted
}

const buttons = () => [...document.body.querySelectorAll('button')].map(button => button.textContent?.trim())

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
  document.documentElement.classList.remove('has-bulk')
})

describe('bulkBar', () => {
  it('draws nothing while no row is selected', () => {
    const wrapper = bar({ count: 0 })

    expect(wrapper.find('[data-slot="bulk-bar"]').exists()).toBe(false)
    expect(document.documentElement.classList.contains('has-bulk')).toBe(false)
  })

  it('says how many are selected, and offers the actions the design names, each a button', () => {
    const wrapper = bar()

    expect(wrapper.find('[role="region"]').attributes('aria-label')).toBe('Bulk triage')
    expect(wrapper.text()).toContain('2 selected')
    expect(buttons()).toEqual(['Mark true', 'Mark false…', 'Mark not exploitable…', 'Set back to undecided', 'Resolve', 'Clear selection'])
  })

  it.each([
    [{ count: 5, deciding: 3 }, '3 of 5 selected: you cannot decide 2 of them.'],
    [{ count: 5, deciding: 0 }, '5 selected: you cannot decide them.'],
    [{ count: 1, deciding: 0 }, '1 selected: you cannot decide it.'],
    [{ count: 5, deciding: 5 }, '5 selected'],
  ])('says how many of those selected the person may decide: %o', (props, words) => {
    const wrapper = bar(props)

    expect(wrapper.find('[data-slot="bulk-count"]').text()).toBe(words)
    expect(buttons()).toEqual(props.deciding === 0 ? ['Clear selection'] : ['Mark true', 'Mark false…', 'Mark not exploitable…', 'Set back to undecided', 'Resolve', 'Clear selection'])
  })

  it('says what a button does with the action it names', async () => {
    const wrapper = bar()
    for (const button of document.body.querySelectorAll('button')) {
      button.click()
    }
    await flushPromises()

    expect(wrapper.emitted('act')).toEqual([['true'], ['false'], ['not-exploitable'], ['undecided'], ['resolve']])
    expect(wrapper.emitted('clear')).toHaveLength(1)
  })

  it('offers Reopen in place of Resolve when every selected finding is resolved', () => {
    bar({ allResolved: true })

    expect(buttons()).toEqual(['Mark true', 'Mark false…', 'Mark not exploitable…', 'Set back to undecided', 'Reopen', 'Clear selection'])
  })

  it('offers every finding that matches when every shown row is selected, more match, and 100 or fewer do', async () => {
    const wrapper = bar({ count: 50, everyShownSelected: true, loaded: 50, matching: 80 })

    expect(buttons()).toContain('Select all 80 matching this filter')
    ;[...document.body.querySelectorAll('button')].find(button => button.textContent?.includes('matching'))!.click()
    await flushPromises()
    expect(wrapper.emitted('selectAll')).toHaveLength(1)
  })

  it('puts the focus on the first action when the button that offers every finding leaves under it', async () => {
    const wrapper = bar({ count: 50, everyShownSelected: true, loaded: 50, matching: 80 })
    const offer = [...document.body.querySelectorAll<HTMLElement>('button')].find(button => button.textContent?.includes('matching'))!
    offer.focus()
    expect(document.activeElement).toBe(offer)

    await wrapper.setProps({ loaded: 80 })
    await flushPromises()

    expect(buttons().some(name => name?.includes('matching'))).toBe(false)
    expect(document.activeElement?.textContent?.trim()).toBe('Mark true')
  })

  it('leaves the focus where it is when that button leaves and the focus was elsewhere', async () => {
    const wrapper = bar({ count: 50, everyShownSelected: true, loaded: 50, matching: 80 })
    const resolve = [...document.body.querySelectorAll<HTMLElement>('button')].find(button => button.textContent?.trim() === 'Resolve')!
    resolve.focus()

    await wrapper.setProps({ loaded: 80 })
    await flushPromises()

    expect(document.activeElement).toBe(resolve)
  })

  it('offers no such thing when not every shown row is selected, when no more match, or when more than 100 do', () => {
    bar({ everyShownSelected: false, loaded: 50, matching: 80 })
    expect(buttons().some(name => name?.includes('matching'))).toBe(false)
    mounted!.unmount()

    bar({ count: 50, everyShownSelected: true, loaded: 50, matching: 50 })
    expect(buttons().some(name => name?.includes('matching'))).toBe(false)
    mounted!.unmount()

    bar({ count: 50, everyShownSelected: true, loaded: 50, matching: 101 })
    expect(buttons().some(name => name?.includes('matching'))).toBe(false)
  })

  it('keeps the focus clear of itself: the document\'s scroll padding at the foot is 72 pixels while it shows', async () => {
    const wrapper = bar({ count: 0 })
    expect(document.documentElement.classList.contains('has-bulk')).toBe(false)

    await wrapper.setProps({ count: 1 })
    expect(document.documentElement.classList.contains('has-bulk')).toBe(true)
    await wrapper.setProps({ count: 0 })
    expect(document.documentElement.classList.contains('has-bulk')).toBe(false)

    await wrapper.setProps({ count: 3 })
    wrapper.unmount()
    expect(document.documentElement.classList.contains('has-bulk')).toBe(false)
  })

  it('waits while a decision is recorded, but for clearing the selection', () => {
    bar({ busy: true })

    // The buttons are busy, not disabled, so that the focus a press had stays on them.
    expect([...document.body.querySelectorAll('button')].map(button => [button.textContent?.trim(), button.getAttribute('aria-disabled') === 'true', button.disabled])).toEqual([
      ['Mark true', true, false],
      ['Mark false…', true, false],
      ['Mark not exploitable…', true, false],
      ['Set back to undecided', true, false],
      ['Resolve', true, false],
      ['Clear selection', false, false],
    ])
  })
})
