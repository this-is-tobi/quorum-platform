import type { VueWrapper } from '@vue/test-utils'
import { mount as mountComponent } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import RelativeTime from './RelativeTime.vue'

const mounted: VueWrapper[] = []

// The shared clock lives while a component is mounted, so each test lets go of its own and the next one starts it again.
function mount(...args: Parameters<typeof mountComponent<typeof RelativeTime>>) {
  const wrapper = mountComponent(...args)
  mounted.push(wrapper)
  return wrapper
}

describe('relativeTime', () => {
  const zone = process.env.TZ
  const now = new Date('2026-12-07T14:07:00Z')

  beforeEach(() => {
    process.env.TZ = 'America/New_York'
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    if (zone === undefined) {
      delete process.env.TZ
    } else {
      process.env.TZ = zone
    }
    vi.useRealTimers()
  })

  it('writes the relative words in a time element with the moment in full as its native title', () => {
    const wrapper = mount(RelativeTime, { props: { at: '2026-12-07T14:02:00Z', now } })

    expect(wrapper.element.tagName).toBe('TIME')
    expect(wrapper.text()).toBe('5m ago')
    expect(wrapper.attributes('datetime')).toBe('2026-12-07T14:02:00.000Z')
    expect(wrapper.attributes('title')).toBe('2026-12-07 09:02 EST')
  })

  it('says the moment in the words it is given, with the same date, time and zone in its title', () => {
    const words = vi.fn(() => '8 minutes ago')

    const wrapper = mount(RelativeTime, { props: { at: '2026-12-07T14:02:00Z', now, words } })

    expect(wrapper.text()).toBe('8 minutes ago')
    expect(words).toHaveBeenCalledWith('2026-12-07T14:02:00Z', now)
    expect(wrapper.attributes('datetime')).toBe('2026-12-07T14:02:00.000Z')
    expect(wrapper.attributes('title')).toBe('2026-12-07 09:02 EST')
  })

  it('moves on with the shared clock, a minute at a time', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-07T14:07:00Z'))
    const wrapper = mount(RelativeTime, { props: { at: '2026-12-07T14:02:00Z' } })
    expect(wrapper.text()).toBe('5m ago')

    await vi.advanceTimersByTimeAsync(2 * 60_000)

    expect(wrapper.text()).toBe('7m ago')
  })

  it('draws no time, no title and no error for a moment that is none', () => {
    const wrapper = mount(RelativeTime, { props: { at: '', now } })

    expect(wrapper.text()).toBe('')
    expect(wrapper.attributes('datetime')).toBeUndefined()
    expect(wrapper.attributes('title')).toBeUndefined()
  })

  it('writes the title in the browser\'s zone, whatever zone the API wrote the moment in', () => {
    process.env.TZ = 'UTC'

    const wrapper = mount(RelativeTime, { props: { at: '2026-12-07T15:02:00+01:00', now } })

    expect(wrapper.attributes('title')).toBe('2026-12-07 14:02 UTC')
    expect(wrapper.attributes('datetime')).toBe('2026-12-07T14:02:00.000Z')
  })

  it('takes a date as well as a timestamp, and counts from the present when it is given no moment', () => {
    vi.useFakeTimers()
    vi.setSystemTime(now)

    const wrapper = mount(RelativeTime, { props: { at: new Date('2026-12-06T13:00:00Z') } })

    expect(wrapper.text()).toBe('yesterday')
  })

  it('is no tab stop: a title is native', () => {
    const wrapper = mount(RelativeTime, { props: { at: '2026-12-07T14:02:00Z', now } })

    expect(wrapper.attributes('tabindex')).toBeUndefined()
  })
})
