import type { components } from '~/types/api'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, ref } from 'vue'
import { fakePlatform, problem } from '~/test/platform'
import { useStats } from './useStats'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Age = components['schemas']['AgeStats']

const bins: Age['bins'] = [{ key: '0-7', fromDays: 0, toDays: 7, undecided: { count: 3 } }]
const age = (asOf: string): Age => ({ asOf, bins, dueDates: 'none' })

// A platform that never answers, for the reads a test leaves pending.
const hangs = () => new Promise<Response>(() => {})

let fake: ReturnType<typeof fakePlatform>
const scopes: ReturnType<typeof effectScope>[] = []

// A composable runs in a scope of its own, which a test stops, so that its watchers and listeners end with it.
function inScope<T>(run: () => T): T {
  const scope = effectScope()
  scopes.push(scope)
  return scope.run(run)!
}

beforeEach(() => {
  vi.useFakeTimers()
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/stats/age', { body: age(new Date().toISOString()) })
})

afterEach(() => {
  scopes.splice(0).forEach(scope => scope.stop())
  vi.useRealTimers()
})

describe('useStats', () => {
  it('reads the aggregate once, with its query, and holds its answer', async () => {
    const stats = inScope(() => useStats('/v1/stats/age', () => ({ project: 'acme' })))
    expect(stats.data.value).toBeNull()
    expect(stats.pending.value).toBe(true)

    await flushPromises()

    expect(fake.made('GET /v1/stats/age')).toHaveLength(1)
    expect(new URL(fake.made('GET /v1/stats/age')[0]!.url).searchParams.get('project')).toBe('acme')
    expect(stats.data.value?.bins).toEqual(bins)
    expect(stats.pending.value).toBe(false)
    expect(stats.error.value).toBeUndefined()
  })

  it('reads a project\'s own answer by its slug, which is how the dashboard reads its summary', async () => {
    const project = { slug: 'acme', name: 'Acme', repository: 'https://github.com/example/acme', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }
    fake.answer('GET /v1/projects/acme', { body: project })
    const stats = inScope(() => useStats('/v1/projects/{project}', () => ({ project: 'acme' })))

    await flushPromises()

    expect(fake.made('GET /v1/projects/acme')).toHaveLength(1)
    expect(stats.data.value?.name).toBe('Acme')
  })

  it('reads again once for each change of the query, and not for a change that leaves it the same', async () => {
    const project = ref('acme')
    const stats = inScope(() => useStats('/v1/stats/age', () => ({ project: project.value })))
    await flushPromises()

    project.value = 'acme'
    await flushPromises()
    expect(fake.made('GET /v1/stats/age')).toHaveLength(1)

    project.value = 'other'
    await flushPromises()
    expect(fake.made('GET /v1/stats/age')).toHaveLength(2)
    expect(new URL(fake.made('GET /v1/stats/age')[1]!.url).searchParams.get('project')).toBe('other')
    expect(stats.data.value).not.toBeNull()
  })

  it('forgets what the old query answered while the new one is read', async () => {
    const project = ref('acme')
    const stats = inScope(() => useStats('/v1/stats/age', () => ({ project: project.value })))
    await flushPromises()
    platform.current = hangs

    project.value = 'other'
    await flushPromises()

    expect(stats.data.value).toBeNull()
  })

  it('says the title of a refusal, and holds no data', async () => {
    fake.answer('GET /v1/stats/age', problem(404, 'project.not-found', 'No such project.'))
    const stats = inScope(() => useStats('/v1/stats/age', () => ({ project: 'nothing' })))

    await flushPromises()

    expect(stats.error.value).toBe('No such project.')
    expect(stats.data.value).toBeNull()
    expect(stats.pending.value).toBe(false)
  })

  it('reads again when it is told to, forgetting the failure', async () => {
    fake.answer('GET /v1/stats/age', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const stats = inScope(() => useStats('/v1/stats/age', () => ({ project: 'acme' })))
    await flushPromises()
    expect(stats.error.value).toBeDefined()

    fake.answer('GET /v1/stats/age', { body: age(new Date().toISOString()) })
    await stats.reload()

    expect(fake.made('GET /v1/stats/age')).toHaveLength(2)
    expect(stats.error.value).toBeUndefined()
    expect(stats.data.value?.bins).toEqual(bins)
  })

  it('says it is slow once the read has taken 300 ms, as 0.1.0\'s load does', async () => {
    platform.current = hangs
    const stats = inScope(() => useStats('/v1/stats/age', () => ({ project: 'acme' })))

    await vi.advanceTimersByTimeAsync(299)
    expect(stats.slow.value).toBe(false)
    await vi.advanceTimersByTimeAsync(1)
    expect(stats.slow.value).toBe(true)
  })

  describe('when the tab comes back', () => {
    function visible(state: 'visible' | 'hidden') {
      Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
      document.dispatchEvent(new Event('visibilitychange'))
    }

    afterEach(() => {
      // The property is the document's own once defined: deleting it gives the prototype's back.
      Reflect.deleteProperty(document, 'visibilityState')
    })

    it('reads again, keeping the figures shown, when they are more than 5 minutes old', async () => {
      const stats = inScope(() => useStats('/v1/stats/age', () => ({ project: 'acme' })))
      await flushPromises()
      const shown = stats.data.value
      fake.answer('GET /v1/stats/age', { body: age(new Date(Date.now() + 6 * 60_000).toISOString()) })

      await vi.advanceTimersByTimeAsync(5 * 60_000 + 1)
      visible('visible')
      // The figures stay until the new ones arrive: nothing is cleared for the read.
      expect(stats.data.value).toBe(shown)
      await flushPromises()

      expect(fake.made('GET /v1/stats/age')).toHaveLength(2)
      expect(stats.data.value).not.toBe(shown)
    })

    it('counts the age of the figures from their read, not from the time the platform wrote on them', async () => {
      fake.answer('GET /v1/stats/age', { body: age(new Date(Date.now() - 60 * 60_000).toISOString()) })
      inScope(() => useStats('/v1/stats/age', () => ({ project: 'acme' })))
      await flushPromises()

      await vi.advanceTimersByTimeAsync(60_000)
      visible('visible')
      await flushPromises()

      expect(fake.made('GET /v1/stats/age')).toHaveLength(1)
    })

    it('leaves figures of 5 minutes or less, and a tab that is hidden, as they are', async () => {
      inScope(() => useStats('/v1/stats/age', () => ({ project: 'acme' })))
      await flushPromises()

      await vi.advanceTimersByTimeAsync(5 * 60_000)
      visible('visible')
      await vi.advanceTimersByTimeAsync(2 * 60_000)
      visible('hidden')
      await flushPromises()

      expect(fake.made('GET /v1/stats/age')).toHaveLength(1)
    })

    it('reads no more once its scope has ended', async () => {
      inScope(() => useStats('/v1/stats/age', () => ({ project: 'acme' })))
      await flushPromises()
      scopes.splice(0).forEach(scope => scope.stop())

      await vi.advanceTimersByTimeAsync(6 * 60_000)
      visible('visible')
      await flushPromises()

      expect(fake.made('GET /v1/stats/age')).toHaveLength(1)
    })
  })
})
