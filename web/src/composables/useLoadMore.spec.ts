import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiProblem } from '~/lib/api'
import { useLoadMore } from './useLoadMore'

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

const after = <T>(value: T, ms: number) => () => new Promise<T>(resolve => setTimeout(resolve, ms, value))

describe('useLoadMore', () => {
  it('says nothing while a next page is fast, then says it is loading once it has taken 300 ms', async () => {
    const more = useLoadMore('more runs')
    const taken: string[] = []

    void more.run(after('a', 1000), value => taken.push(value))
    expect(more.pending.value).toBe(true)
    await vi.advanceTimersByTimeAsync(299)
    expect(more.words.value).toBe('')
    await vi.advanceTimersByTimeAsync(1)
    expect(more.words.value).toBe('Loading more runs…')

    await vi.advanceTimersByTimeAsync(700)
    expect(taken).toEqual(['a'])
    expect(more.words.value).toBe('')
    expect(more.pending.value).toBe(false)
  })

  it('says what did not load with the problem\'s title as the API sent it, and lets the next attempt clear it', async () => {
    const more = useLoadMore('more findings')
    const taken: string[] = []

    await more.run(async () => {
      throw new ApiProblem(503, 'auth.unavailable', 'The identity provider did not answer: try again in a few seconds.')
    }, value => taken.push(String(value)))

    expect(more.words.value).toBe('More findings did not load: The identity provider did not answer: try again in a few seconds. Reload to try again.')
    expect(more.pending.value).toBe(false)
    expect(taken).toEqual([])

    const second = more.run(after('b', 1000), value => taken.push(value))
    expect(more.words.value).toBe('')
    await vi.advanceTimersByTimeAsync(1000)
    await second
    expect(taken).toEqual(['b'])
    expect(more.words.value).toBe('')
  })

  it('says what did not load with the message of an error that is no problem', async () => {
    const more = useLoadMore('more runs')

    await more.run(async () => {
      throw new TypeError('Failed to fetch')
    }, () => undefined)

    expect(more.words.value).toBe('More runs did not load: Failed to fetch Reload to try again.')
  })

  it('composes the one sentence the app writes for a denial', async () => {
    const more = useLoadMore('more runs', { role: 'viewer', action: 'read runs', can: ['viewer'] })

    await more.run(async () => {
      throw new ApiProblem(403, 'authz.denied', 'Your role cannot do this.')
    }, () => undefined)

    expect(more.words.value).toBe('More runs did not load: Your role, viewer, cannot read runs: a viewer can. Reload to try again.')
  })

  it('drops a page that arrives after the list was read again: it is taken by none and says nothing', async () => {
    const more = useLoadMore('more runs')
    const taken: string[] = []

    const stale = more.run(after('old', 1000), value => taken.push(value))
    await vi.advanceTimersByTimeAsync(400)
    expect(more.words.value).toBe('Loading more runs…')
    more.reset()
    expect(more.words.value).toBe('')
    expect(more.pending.value).toBe(false)

    await vi.advanceTimersByTimeAsync(600)
    await stale
    expect(taken).toEqual([])
    expect(more.words.value).toBe('')
    expect(more.pending.value).toBe(false)

    // The list read again reads its own next page.
    await more.run(async () => 'new', value => taken.push(value))
    expect(taken).toEqual(['new'])
  })

  it('drops the failure of a page that arrives after the list was read again', async () => {
    const more = useLoadMore('more runs')
    const stale = more.run(() => new Promise<string>((_, reject) => setTimeout(reject, 1000, new TypeError('Failed to fetch'))), () => undefined)
    more.reset()

    await vi.advanceTimersByTimeAsync(1000)
    await flushPromises()
    await stale

    expect(more.words.value).toBe('')
  })

  it('reads one page at a time', async () => {
    const more = useLoadMore('more runs')
    const read = vi.fn(after('a', 100))

    void more.run(read, () => undefined)
    await more.run(read, () => undefined)

    expect(read).toHaveBeenCalledTimes(1)
  })
})
