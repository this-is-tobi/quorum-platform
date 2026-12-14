import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useOnDemand } from './useOnDemand'

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

const after = <T>(value: T, ms: number) => vi.fn(() => new Promise<T>(resolve => setTimeout(resolve, ms, value)))

describe('useOnDemand', () => {
  it('reads nothing until it is asked, then answers what it read, and keeps it for every ask after', async () => {
    const load = after('dialog', 10)
    const part = useOnDemand('the dialog', load)
    expect(load).not.toHaveBeenCalled()

    const first = part.ask()
    await vi.advanceTimersByTimeAsync(10)

    expect(await first).toBe('dialog')
    expect(await part.ask()).toBe('dialog')
    expect(part.loaded.value).toBe('dialog')
    expect(load).toHaveBeenCalledOnce()
  })

  it('says nothing while the read is fast, says it is loading once it has taken 300 ms, and says nothing again when it ends', async () => {
    const part = useOnDemand('the dialog', after('dialog', 1000))

    void part.ask()
    expect(part.pending.value).toBe(true)
    await vi.advanceTimersByTimeAsync(299)
    expect(part.words.value).toBe('')
    await vi.advanceTimersByTimeAsync(1)
    expect(part.slow.value).toBe(true)
    expect(part.words.value).toBe('Loading the dialog…')

    await vi.advanceTimersByTimeAsync(700)
    expect(part.words.value).toBe('')
    expect(part.pending.value).toBe(false)
    expect(part.slow.value).toBe(false)
  })

  it('answers the one read to every ask made while it is on its way', async () => {
    const load = after('dialog', 10)
    const part = useOnDemand('the dialog', load)

    const asks = [part.ask(), part.ask()]
    await vi.advanceTimersByTimeAsync(10)

    expect(await Promise.all(asks)).toEqual(['dialog', 'dialog'])
    expect(load).toHaveBeenCalledOnce()
  })

  it('takes a loader that throws at once for a failed read, and reads afresh on the next ask', async () => {
    const load = vi.fn<() => Promise<string>>()
      .mockImplementationOnce(() => {
        throw new Error('The loader is not there.')
      })
      .mockResolvedValueOnce('dialog')
    const part = useOnDemand('the dialog', load)

    expect(await part.ask()).toBeUndefined()
    expect(part.words.value).toBe('The dialog did not load: The loader is not there. Reload to try again.')
    expect(part.pending.value).toBe(false)

    expect(await part.ask()).toBe('dialog')
    expect(part.words.value).toBe('')
    expect(load).toHaveBeenCalledTimes(2)
  })

  it('answers nothing and says what did not load when the read failed, and reads afresh on the next ask', async () => {
    const load = vi.fn<() => Promise<string>>()
      .mockRejectedValueOnce(new Error('Failed to fetch dynamically imported module.'))
      .mockResolvedValueOnce('dialog')
    const part = useOnDemand('the dialog', load)

    expect(await part.ask()).toBeUndefined()
    expect(part.words.value).toBe('The dialog did not load: Failed to fetch dynamically imported module. Reload to try again.')
    expect(part.loaded.value).toBeUndefined()
    expect(part.pending.value).toBe(false)

    const again = part.ask()
    expect(part.words.value).toBe('')
    await flushPromises()

    expect(await again).toBe('dialog')
    expect(part.words.value).toBe('')
    expect(load).toHaveBeenCalledTimes(2)
  })
})
