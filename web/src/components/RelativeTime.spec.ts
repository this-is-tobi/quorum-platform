import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import RelativeTime from './RelativeTime.vue'

describe('relativeTime', () => {
  const zone = process.env.TZ
  const now = new Date('2026-12-07T14:07:00Z')

  beforeEach(() => {
    process.env.TZ = 'America/New_York'
  })

  afterEach(() => {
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
