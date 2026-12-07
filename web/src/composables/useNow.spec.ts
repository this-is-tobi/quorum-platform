import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { nowEvery, useNow } from './useNow'

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(new Date('2026-12-07T14:00:00Z'))
})

afterEach(() => {
  vi.useRealTimers()
})

function clock() {
  let now: ReturnType<typeof useNow> | undefined
  const wrapper = mount(defineComponent({
    setup() {
      now = useNow()
      return () => h('p', now!.value.toISOString())
    },
  }))
  return { wrapper, now: () => now! }
}

describe('useNow', () => {
  it('moves on every minute, and not before', async () => {
    const { wrapper, now } = clock()

    await vi.advanceTimersByTimeAsync(nowEvery - 1)
    expect(now().value.toISOString()).toBe('2026-12-07T14:00:00.000Z')
    await vi.advanceTimersByTimeAsync(1)
    await flushPromises()

    expect(now().value.toISOString()).toBe('2026-12-07T14:01:00.000Z')
    expect(wrapper.text()).toBe('2026-12-07T14:01:00.000Z')
    wrapper.unmount()
  })

  it('is one clock for every component, and stops with the last of them', async () => {
    const first = clock()
    const second = clock()
    expect(second.now()).toBe(first.now())

    first.wrapper.unmount()
    await vi.advanceTimersByTimeAsync(nowEvery)
    expect(second.now().value.toISOString()).toBe('2026-12-07T14:01:00.000Z')

    second.wrapper.unmount()
    expect(vi.getTimerCount()).toBe(0)
  })
})
