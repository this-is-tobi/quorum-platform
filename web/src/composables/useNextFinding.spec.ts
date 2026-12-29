import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, ref } from 'vue'
import { fakePlatform, problem } from '~/test/platform'
import { useNextFinding } from './useNextFinding'
import { staleAfter } from './useRefreshWhenStale'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const rows = (...numbers: number[]) => ({ body: { rows: numbers.map(number => ({ number })), shown: numbers.length, total: numbers.length } })

let fake: ReturnType<typeof fakePlatform>
let scope: ReturnType<typeof effectScope>

async function next(project: () => string) {
  const read = scope.run(() => useNextFinding(project))!
  await flushPromises()
  return read
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  scope = effectScope()
  fake.answer('GET /v1/projects/acme-payments/findings', rows(48))
})

afterEach(() => {
  scope.stop()
})

describe('useNextFinding', () => {
  it('asks for the one undecided finding the panel was most confident of, and opens it sorted by confidence', async () => {
    const { to } = await next(() => 'acme-payments')

    const asked = new URL(fake.made('GET /v1/projects/acme-payments/findings')[0]!.url).searchParams
    expect([asked.get('q'), asked.get('sort'), asked.get('limit')]).toEqual(['status:open judgement:undecided', 'level', '1'])
    expect(to.value).toEqual({ name: 'finding', params: { project: 'acme-payments', finding: 48 }, query: { sort: 'level' } })
  })

  it('opens nothing before the answer, nor when nothing waits', async () => {
    fake.answer('GET /v1/projects/acme-payments/findings', rows())
    const read = scope.run(() => useNextFinding(() => 'acme-payments'))!
    expect(read.to.value).toBeUndefined()

    await flushPromises()
    expect(read.to.value).toBeUndefined()
  })

  it('opens the list of findings by confidence, which that one heads, when the read is refused', async () => {
    fake.answer('GET /v1/projects/acme-payments/findings', problem(500, 'internal', 'The platform failed.'))
    const { to } = await next(() => 'acme-payments')

    expect(to.value).toEqual({ name: 'queue', params: { project: 'acme-payments' }, query: { sort: 'level' } })
  })

  it('reads it again when the tab comes back to an answer of more than 5 minutes ago, and keeps it until then', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    try {
      const { to } = await next(() => 'acme-payments')
      fake.answer('GET /v1/projects/acme-payments/findings', rows(51))
      const comeBack = () => document.dispatchEvent(new Event('visibilitychange'))

      comeBack()
      await flushPromises()
      expect(fake.made('GET /v1/projects/acme-payments/findings')).toHaveLength(1)
      vi.setSystemTime(Date.now() + staleAfter + 1)
      comeBack()
      expect(to.value).toMatchObject({ params: { finding: 48 } })
      await flushPromises()

      expect(to.value).toMatchObject({ params: { finding: 51 } })
    } finally {
      vi.useRealTimers()
    }
  })

  it.each([['an answer', rows(48)], ['a refusal', problem(500, 'internal', 'The platform failed.')]])('is loading until %s', async (_what, answered) => {
    fake.answer('GET /v1/projects/acme-payments/findings', answered)
    const read = scope.run(() => useNextFinding(() => 'acme-payments'))!
    expect(read.loading.value).toBe(true)

    await flushPromises()

    expect(read.loading.value).toBe(false)
  })

  it('forgets the other project\'s finding as the address changes, and reads this one\'s', async () => {
    fake.answer('GET /v1/projects/acme-web/findings', rows(7))
    const project = ref('acme-payments')
    const { to } = await next(() => project.value)

    project.value = 'acme-web'
    await Promise.resolve()
    expect(to.value).toBeUndefined()
    await flushPromises()

    expect(to.value).toEqual({ name: 'finding', params: { project: 'acme-web', finding: 7 }, query: { sort: 'level' } })
  })
})
