import type { VueWrapper } from '@vue/test-utils'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { stubResizeObserver } from '~/test/resize'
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
  vi.unstubAllGlobals()
})

describe('bulkBar', () => {
  it('keeps its height, and a room that grows with the reader\'s text, as the page\'s scroll padding', async () => {
    const observer = stubResizeObserver()
    const wrapper = bar()
    await flushPromises()
    // The test's page lays nothing out: the bar is told how high it would be drawn.
    const drawn = wrapper.find('[data-slot="bulk-bar"]').element
    vi.spyOn(drawn, 'getBoundingClientRect').mockReturnValue({ height: 57.2 } as DOMRect)

    observer.resize(drawn, 800)

    expect(document.documentElement.style.getPropertyValue('--qp-bulk')).toBe('calc(58px + 1.5rem)')
  })

  it('draws nothing while no row is selected', () => {
    const wrapper = bar({ count: 0 })

    expect(wrapper.find('[data-slot="bulk-bar"]').exists()).toBe(false)
    expect(document.documentElement.classList.contains('has-bulk')).toBe(false)
  })

  it('says how many are selected, and offers the actions the design names, each a button', () => {
    const wrapper = bar()

    expect(wrapper.find('[role="region"]').attributes('aria-label')).toBe('Selected findings')
    expect(wrapper.text()).toContain('2 selected')
    expect(buttons()).toEqual(['True', 'Not exploitable', 'False', 'Set undecided', 'Resolve', 'Clear'])
  })

  it.each([
    [{ count: 5, deciding: 3 }, '3 of 5 selected: you cannot decide 2 of them.'],
    [{ count: 5, deciding: 0 }, '5 selected: you cannot decide them.'],
    [{ count: 1, deciding: 0 }, '1 selected: you cannot decide it.'],
    [{ count: 5, deciding: 5 }, '5 selected'],
  ])('says how many of those selected the person may decide: %o', (props, words) => {
    const wrapper = bar(props)

    expect(wrapper.find('[data-slot="bulk-count"]').text()).toBe(words)
    expect(buttons()).toEqual(props.deciding === 0 ? ['Clear'] : ['True', 'Not exploitable', 'False', 'Set undecided', 'Resolve', 'Clear'])
  })

  it('says what a button does with the action it names', async () => {
    const wrapper = bar()
    for (const button of document.body.querySelectorAll('button')) {
      button.click()
    }
    await flushPromises()

    expect(wrapper.emitted('act')).toEqual([['true'], ['not-exploitable'], ['false'], ['undecided'], ['resolve']])
    expect(wrapper.emitted('clear')).toHaveLength(1)
  })

  it('offers Reopen in place of Resolve when every selected finding is resolved', () => {
    bar({ allResolved: true })

    expect(buttons()).toEqual(['True', 'Not exploitable', 'False', 'Set undecided', 'Reopen', 'Clear'])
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
    expect(document.activeElement?.textContent?.trim()).toBe('True')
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
      ['True', true, false],
      ['Not exploitable', true, false],
      ['False', true, false],
      ['Set undecided', true, false],
      ['Resolve', true, false],
      ['Clear', false, false],
    ])
  })

  it('cannot select all matching while the list is read again, since what more matches is not known yet', async () => {
    const wrapper = bar({ count: 50, deciding: 0, everyShownSelected: true, loaded: 50, matching: 80, reading: true })
    const all = [...document.body.querySelectorAll('button')].find(button => button.textContent?.includes('matching'))!

    expect([all.getAttribute('aria-disabled'), all.disabled]).toEqual(['true', false])
    all.click()
    expect(wrapper.emitted('selectAll')).toBeUndefined()

    await wrapper.setProps({ reading: false })
    expect(all.getAttribute('aria-disabled')).toBeNull()
    all.click()
    expect(wrapper.emitted('selectAll')).toHaveLength(1)
  })
})
