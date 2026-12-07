import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { staleAfter, useRefreshWhenStale } from './useRefreshWhenStale'

const scopes: ReturnType<typeof effectScope>[] = []

function inScope<T>(run: () => T): T {
  const scope = effectScope()
  scopes.push(scope)
  return scope.run(run)!
}

function tab(state: 'visible' | 'hidden') {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange'))
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  scopes.splice(0).forEach(scope => scope.stop())
  Reflect.deleteProperty(document, 'visibilityState')
  vi.useRealTimers()
})

describe('useRefreshWhenStale', () => {
  it('refreshes when the tab comes back to what was read more than 5 minutes ago', () => {
    const refresh = vi.fn()
    const readAt = Date.now()
    inScope(() => useRefreshWhenStale(() => readAt, refresh))

    vi.setSystemTime(readAt + staleAfter + 1)
    tab('visible')

    expect(refresh).toHaveBeenCalledOnce()
  })

  it('leaves what was read 5 minutes ago or less, a tab that is hidden, and what was never read', () => {
    const refresh = vi.fn()
    const readAt = Date.now()
    inScope(() => useRefreshWhenStale(() => readAt, refresh))
    const never = vi.fn()
    inScope(() => useRefreshWhenStale(() => undefined, never))

    vi.setSystemTime(readAt + staleAfter)
    tab('visible')
    vi.setSystemTime(readAt + 2 * staleAfter)
    tab('hidden')

    expect(refresh).not.toHaveBeenCalled()
    tab('visible')
    expect(never).not.toHaveBeenCalled()
  })

  it('does not ask again while a read is under way', () => {
    const refresh = vi.fn()
    const readAt = Date.now()
    inScope(() => useRefreshWhenStale(() => readAt, refresh, () => true))

    vi.setSystemTime(readAt + 2 * staleAfter)
    tab('visible')

    expect(refresh).not.toHaveBeenCalled()
  })

  it('listens no more once its scope has ended', () => {
    const refresh = vi.fn()
    const readAt = Date.now()
    inScope(() => useRefreshWhenStale(() => readAt, refresh))
    scopes.splice(0).forEach(scope => scope.stop())

    vi.setSystemTime(readAt + 2 * staleAfter)
    tab('visible')

    expect(refresh).not.toHaveBeenCalled()
  })
})
