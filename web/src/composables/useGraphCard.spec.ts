import type { components } from '~/types/api'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { fakePlatform, problem } from '~/test/platform'
import { useGraphCard } from './useGraphCard'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Age = components['schemas']['AgeStats']

const answer = (bins: Age['bins']): Age => ({ asOf: new Date().toISOString(), bins, dueDates: 'none' })
const young: Age['bins'] = [{ key: '0-7', fromDays: 0, toDays: 7, undecided: { count: 3 } }]

let fake: ReturnType<typeof fakePlatform>
const scopes: ReturnType<typeof effectScope>[] = []

function card(empty?: (bins: Age['bins']) => boolean) {
  const scope = effectScope()
  scopes.push(scope)
  return scope.run(() => useGraphCard('/v1/stats/age', () => ({ project: 'acme' }), 'the age of undecided findings', answer => answer.bins, empty))!
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
})

afterEach(() => {
  scopes.splice(0).forEach(scope => scope.stop())
})

describe('useGraphCard', () => {
  it('is loading with no figures until its read answers, then ready with the figures it draws', async () => {
    fake.answer('GET /v1/stats/age', { body: answer(young) })
    const shown = card()

    expect(shown.state.value).toBe('loading')
    expect(shown.rows.value).toEqual([])

    await flushPromises()

    expect(shown.state.value).toBe('ready')
    expect(shown.rows.value).toEqual(young)
    expect(shown.stats.data.value?.bins).toEqual(young)
    expect(fake.made('GET /v1/stats/age')).toHaveLength(1)
  })

  it('is empty by default when the figures are a list of nothing', async () => {
    fake.answer('GET /v1/stats/age', { body: answer([]) })
    const shown = card()

    await flushPromises()

    expect(shown.state.value).toBe('empty')
  })

  it('is empty when the card\'s own rule says so of its figures', async () => {
    fake.answer('GET /v1/stats/age', { body: answer(young) })
    const shown = card(bins => bins.every(bin => bin.undecided.count < 5))

    await flushPromises()

    expect(shown.state.value).toBe('empty')
  })

  it('fails in the card\'s words when the read is refused', async () => {
    fake.answer('GET /v1/stats/age', problem(404, 'not-found', 'No such project.'))
    const shown = card()

    await flushPromises()

    expect(shown.state.value).toBe('error')
    expect(shown.failure.value).toBe('The age of undecided findings did not load: No such project. Reload to try again.')
  })
})
