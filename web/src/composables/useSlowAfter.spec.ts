import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import { useSlowAfter } from './useSlowAfter'

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('useSlowAfter', () => {
  it('is false until a load has taken 300 ms, and then true', async () => {
    const loading = ref(true)
    const slow = effectScope().run(() => useSlowAfter(() => loading.value))!

    vi.advanceTimersByTime(299)
    expect(slow.value).toBe(false)
    vi.advanceTimersByTime(1)

    expect(slow.value).toBe(true)
  })

  it('never says slow for a load that ended in time', async () => {
    const loading = ref(true)
    const slow = effectScope().run(() => useSlowAfter(() => loading.value))!

    vi.advanceTimersByTime(200)
    loading.value = false
    await nextTick()
    vi.advanceTimersByTime(500)

    expect(slow.value).toBe(false)
  })

  it('forgets a slow load when it ends, and counts again for the next', async () => {
    const loading = ref(true)
    const slow = effectScope().run(() => useSlowAfter(() => loading.value))!
    vi.advanceTimersByTime(300)
    expect(slow.value).toBe(true)

    loading.value = false
    await nextTick()
    expect(slow.value).toBe(false)

    loading.value = true
    await nextTick()
    expect(slow.value).toBe(false)
    vi.advanceTimersByTime(300)
    expect(slow.value).toBe(true)
  })

  it('stops counting when its scope ends', () => {
    const loading = ref(true)
    const scope = effectScope()
    const slow = scope.run(() => useSlowAfter(() => loading.value))!

    scope.stop()
    vi.advanceTimersByTime(1000)

    expect(slow.value).toBe(false)
  })
})
