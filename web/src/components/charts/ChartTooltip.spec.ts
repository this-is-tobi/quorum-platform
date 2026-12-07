import type { VueWrapper } from '@vue/test-utils'
import type { Tip } from './types'
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import ChartTooltip from './ChartTooltip.vue'

const tip: Tip = ['7 undecided', 'security · of 13 open']
const mounted: VueWrapper[] = []
function mountTip(props: { tip: Tip | null, x: number, y: number }) {
  const wrapper = mount(ChartTooltip, { props })
  mounted.push(wrapper)
  return wrapper
}
const pressEscape = () => document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))

describe('chartTooltip', () => {
  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    vi.restoreAllMocks()
  })

  it('draws nothing without a tip', () => {
    const wrapper = mountTip({ tip: null, x: 0, y: 0 })

    expect(wrapper.find('[role="tooltip"]').exists()).toBe(false)
  })

  it('draws the lines as text, the first one bold', () => {
    const wrapper = mountTip({ tip: [`<b>x</b>${String.fromCharCode(0x202E)}`, 'security · of 13 open'], x: 10, y: 20 })
    const lines = wrapper.findAll('[role="tooltip"] p')

    expect(lines).toHaveLength(2)
    expect(lines[0]?.classes()).toContain('font-semibold')
    expect(lines[0]?.text()).toBe('<b>x</b><U+202E>')
    expect(lines[0]?.find('b').exists()).toBe(false)
    expect(lines[1]?.classes()).not.toContain('font-semibold')
    expect(lines[1]?.text()).toBe('security · of 13 open')
  })

  it('is placed by the style object, left and top in pixels', () => {
    const wrapper = mountTip({ tip, x: 120, y: 48 })
    const box = wrapper.find<HTMLElement>('[role="tooltip"]').element

    expect(box.style.left).toBe('120px')
    expect(box.style.top).toBe('48px')
  })

  it('says when the pointer is over it and when it leaves, so its mark does not hide it from under the pointer', async () => {
    const wrapper = mountTip({ tip, x: 0, y: 0 })

    await wrapper.find('[role="tooltip"]').trigger('pointerenter')
    await wrapper.find('[role="tooltip"]').trigger('pointerleave')

    expect(wrapper.emitted('hold')).toHaveLength(1)
    expect(wrapper.emitted('release')).toHaveLength(1)
  })

  it('hides on Escape, says so, and shows the next tip again', async () => {
    const wrapper = mountTip({ tip, x: 0, y: 0 })

    pressEscape()
    await wrapper.vm.$nextTick()

    expect(wrapper.find('[role="tooltip"]').exists()).toBe(false)
    expect(wrapper.emitted('dismiss')).toHaveLength(1)

    await wrapper.setProps({ tip: null })
    await wrapper.setProps({ tip: ['next'] })

    expect(wrapper.find('[role="tooltip"]').exists()).toBe(true)
  })

  it('listens to the document only while it shows, and leaves no listener behind', async () => {
    const add = vi.spyOn(document, 'addEventListener')
    const remove = vi.spyOn(document, 'removeEventListener')
    const keydowns = (spy: typeof add) => spy.mock.calls.filter(([type]) => type === 'keydown').length

    const wrapper = mountTip({ tip: null, x: 0, y: 0 })
    expect(keydowns(add)).toBe(0)

    await wrapper.setProps({ tip })
    expect(keydowns(add)).toBe(1)
    expect(keydowns(remove)).toBe(0)

    pressEscape()
    await wrapper.vm.$nextTick()
    expect(keydowns(remove)).toBe(1)

    await wrapper.setProps({ tip: null })
    await wrapper.setProps({ tip })
    expect(keydowns(add)).toBe(2)

    wrapper.unmount()
    expect(keydowns(remove)).toBe(2)
  })
})
