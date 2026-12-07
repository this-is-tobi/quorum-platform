import type { VueWrapper } from '@vue/test-utils'
import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { anyPathRouter } from '~/test/router'
import StatTile from './StatTile.vue'

type Props = InstanceType<typeof StatTile>['$props']

const mounted: VueWrapper[] = []

function tile(props: Partial<Props> = {}, slots: Record<string, string> = {}) {
  const wrapper = mount(StatTile, {
    props: { label: 'Open', value: '24', line: '12 undecided · 1 unreviewed', state: 'ready', ...props },
    slots,
    global: { plugins: [anyPathRouter()] },
    attachTo: document.body,
  })
  mounted.push(wrapper)
  return wrapper
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  vi.useRealTimers()
})

describe('statTile', () => {
  it('draws the label, the value in large tabular figures and the line', () => {
    const wrapper = tile()

    expect(wrapper.text()).toContain('Open')
    const value = wrapper.find('.text-2xl')
    expect(value.text()).toBe('24')
    expect(value.classes()).toContain('tabular-nums')
    expect(wrapper.text()).toContain('12 undecided · 1 unreviewed')
  })

  it('is no link while it has nowhere to lead', () => {
    const wrapper = tile()

    expect(wrapper.find('a').exists()).toBe(false)
  })

  it('is one link as a whole, named by its label, its value and its line', () => {
    const wrapper = tile({ to: '/projects/acme/findings?q=status%3Aopen' })
    const link = wrapper.find('a')

    expect(wrapper.findAll('a')).toHaveLength(1)
    expect(link.attributes('href')).toBe('/projects/acme/findings?q=status%3Aopen')
    expect(link.attributes('aria-label')).toBe('Open: 24, 12 undecided · 1 unreviewed')
    expect(link.text()).toContain('24')
  })

  it('names a link by its label and its value alone when it has no line', () => {
    const wrapper = tile({ to: '/x', line: undefined })

    expect(wrapper.find('a').attributes('aria-label')).toBe('Open: 24')
  })

  it('draws what the line slot holds in place of the line, and names the link by the line it was given', () => {
    const wrapper = tile({ to: '/x', line: '2h ago · 4 kept · no gap' }, { line: '<time>2h ago</time> · 4 kept · no gap' })

    expect(wrapper.find('time').text()).toBe('2h ago')
    expect(wrapper.find('a').attributes('aria-label')).toBe('Open: 24, 2h ago · 4 kept · no gap')
  })

  it('says what the link does under the line, only while it is a link, and names the link by it too', () => {
    const linked = tile({ to: '/x', line: 'of 51 open findings', action: 'Open the findings' })

    expect(linked.text()).toContain('Open the findings')
    expect(linked.find('a').attributes('aria-label')).toBe('Open: 24, of 51 open findings, Open the findings')
    expect(tile({ line: 'of 51 open findings', action: 'Open the findings' }).text()).not.toContain('Open the findings')
  })

  it('draws the text of a result or a person as the text it is', () => {
    const wrapper = tile({ line: `security${String.fromCharCode(0x202E)}, high · no due dates set` })

    expect(wrapper.text()).toContain('security<U+202E>, high · no due dates set')
  })

  it('names the link by the text a result wrote with its hidden characters made visible', () => {
    const wrapper = tile({ label: 'Oldest undecided', value: '41 days', line: `security${String.fromCharCode(0x202E)}, high · no due dates set`, to: '/x' })

    expect(wrapper.find('a').attributes('aria-label')).toBe('Oldest undecided: 41 days, security<U+202E>, high · no due dates set')
  })

  it('draws a skeleton of the number\'s size, once the load has taken 300 ms and not before', async () => {
    const wrapper = tile({ state: 'loading' })

    await vi.advanceTimersByTimeAsync(299)
    expect(wrapper.find('[data-slot="skeleton"]').exists()).toBe(false)
    expect(wrapper.find('.text-2xl').exists()).toBe(false)

    await vi.advanceTimersByTimeAsync(1)
    expect(wrapper.find('[data-slot="skeleton"]').exists()).toBe(true)
    expect(wrapper.find('[data-slot="skeleton"]').classes()).toContain('h-8')
    expect(wrapper.text()).toContain('Open')
  })

  it('says why it failed and asks again when it is told to', async () => {
    const wrapper = tile({ state: 'error', error: 'The summary did not load: No such project. Reload to try again.' })

    expect(wrapper.text()).toContain('The summary did not load: No such project. Reload to try again.')
    expect(wrapper.find('a').exists()).toBe(false)
    const reload = wrapper.find('button')
    expect(reload.text()).toBe('Reload')

    await reload.trigger('click')

    expect(wrapper.emitted('reload')).toHaveLength(1)
  })
})
