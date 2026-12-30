import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiProblem } from '~/lib/api'
import { failureOf, useLoad } from './useLoad'

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

function slow<T>(value: T, ms: number): () => Promise<T> {
  return () => new Promise(resolve => setTimeout(resolve, ms, value))
}

describe('failureOf', () => {
  it('says what did not load and why, and nothing while nothing failed', () => {
    expect(failureOf('The platform failed.', 'the findings by project')).toBe('The findings by project did not load: The platform failed. Reload to try again.')
    expect(failureOf(undefined, 'the findings by project')).toBe('')
  })
})

describe('useLoad', () => {
  it('says nothing while a load is fast, so that a quick one never flashes', async () => {
    const load = useLoad('the runs', slow(['a'], 100))

    expect(load.words.value).toBe('')
    await vi.advanceTimersByTimeAsync(299)
    expect(load.words.value).toBe('')
    await vi.advanceTimersByTimeAsync(1)
    await flushPromises()

    expect(load.data.value).toEqual(['a'])
    expect(load.words.value).toBe('')
    expect(load.pending.value).toBe(false)
  })

  it('says it is loading once the load has taken 300 ms', async () => {
    const load = useLoad('the runs', slow(['a'], 1000))

    await vi.advanceTimersByTimeAsync(299)
    expect(load.words.value).toBe('')
    await vi.advanceTimersByTimeAsync(1)
    expect(load.words.value).toBe('Loading the runs…')

    await vi.advanceTimersByTimeAsync(700)
    expect(load.words.value).toBe('')
    expect(load.data.value).toEqual(['a'])
  })

  it('tells a view when the load has become slow, for the skeleton it draws', async () => {
    const load = useLoad('the runs', slow(['a'], 1000))

    expect(load.slow.value).toBe(false)
    await vi.advanceTimersByTimeAsync(300)
    expect(load.slow.value).toBe(true)

    await vi.advanceTimersByTimeAsync(700)
    expect(load.slow.value).toBe(false)
  })

  it('says what did not load with the problem\'s title as the API sent it, and how to go on', async () => {
    const load = useLoad('the runs', async () => {
      throw new ApiProblem(503, 'auth.unavailable', 'The identity provider did not answer: try again in a few seconds.')
    })
    await flushPromises()

    expect(load.words.value).toBe('The runs did not load: The identity provider did not answer: try again in a few seconds. Reload to try again.')
    expect(load.pending.value).toBe(false)
  })

  it('says what did not load with the message of an error that is no problem', async () => {
    const load = useLoad('the summary', async () => {
      throw new TypeError('Failed to fetch')
    })
    await flushPromises()

    expect(load.words.value).toBe('The summary did not load: Failed to fetch. Reload to try again.')
  })

  it('composes the one sentence the app writes for a denial, from what it is told was attempted', async () => {
    const load = useLoad('the members', async () => {
      throw new ApiProblem(403, 'authz.denied', 'Your role cannot do this.')
    }, { role: 'viewer', action: 'read the members', can: ['admin'] })
    await flushPromises()

    expect(load.words.value).toBe('The members did not load: Your role, viewer, cannot read the members: an admin can. Reload to try again.')
  })

  it('loads again, forgetting the failure, when it is told to reload', async () => {
    let calls = 0
    const load = useLoad('the runs', async () => {
      calls += 1
      if (calls === 1) {
        throw new ApiProblem(500, 'internal', 'Something went wrong on the platform\'s side; its log holds request 1.')
      }
      return ['b']
    })
    await flushPromises()
    expect(load.error.value).toBeInstanceOf(ApiProblem)

    await load.reload()

    expect(load.error.value).toBeUndefined()
    expect(load.data.value).toEqual(['b'])
    expect(load.words.value).toBe('')
  })

  describe('a reload that another replaced', () => {
    // Each load waits until the test settles it, so that two can end in either order.
    function settled() {
      const pending: { resolve: (value: string[]) => void, reject: (failure: unknown) => void }[] = []
      const load = () => new Promise<string[]>((resolve, reject) => {
        pending.push({ resolve, reject })
      })
      return { load, pending }
    }

    it('drops the answer of the older reload when it arrives after the newer one\'s', async () => {
      const { load, pending } = settled()
      const loaded = useLoad('the queue', load)
      void loaded.reload()
      pending[1]!.resolve(['newer'])
      await flushPromises()

      pending[0]!.resolve(['older'])
      await flushPromises()

      expect(loaded.data.value).toEqual(['newer'])
      expect(loaded.error.value).toBeUndefined()
    })

    it('drops the failure of the older reload when it fails after the newer one succeeded', async () => {
      const { load, pending } = settled()
      const loaded = useLoad('the queue', load)
      void loaded.reload()
      pending[1]!.resolve(['newer'])
      await flushPromises()

      pending[0]!.reject(new ApiProblem(404, 'project.not-found', 'No such project.'))
      await flushPromises()

      expect(loaded.data.value).toEqual(['newer'])
      expect(loaded.error.value).toBeUndefined()
      expect(loaded.words.value).toBe('')
    })

    it('leaves pending, the words and the timer to the newer reload', async () => {
      const { load, pending } = settled()
      const loaded = useLoad('the queue', load)
      await vi.advanceTimersByTimeAsync(200)
      void loaded.reload()

      pending[0]!.resolve(['older'])
      await flushPromises()
      expect(loaded.pending.value).toBe(true)
      expect(loaded.data.value).toBeUndefined()

      await vi.advanceTimersByTimeAsync(299)
      expect(loaded.words.value).toBe('')
      await vi.advanceTimersByTimeAsync(1)
      expect(loaded.words.value).toBe('Loading the queue…')

      pending[1]!.resolve(['newer'])
      await flushPromises()
      expect(loaded.pending.value).toBe(false)
      expect(loaded.words.value).toBe('')
      expect(loaded.data.value).toEqual(['newer'])
    })
  })
})
