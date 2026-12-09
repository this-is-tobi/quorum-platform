import type { components } from '~/types/api'
import { flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fakePlatform, problem } from '~/test/platform'
import { useBatchDecide } from './useBatchDecide'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Row = components['schemas']['FindingRow']
type Result = components['schemas']['DecisionBatchResult']

function row(number: number, extra: Partial<Row> = {}): Row {
  return {
    number,
    profile: 'security',
    list: 'kept',
    level: 'high',
    votes: { kept: 3, total: 3, dissent: [], failed: [] },
    judgement: { value: 'undecided' },
    lifecycle: 'open',
    run: 4,
    firstSeen: '2026-12-01T10:00:00Z',
    firstRun: 2,
    runs: 3,
    file: 'src/a.ts',
    line: 5,
    summary: 'Claim.',
    ...extra,
  }
}

const decision = (id: string, axis: string, value: string, extra: object = {}) => ({ id, axis, value, createdAt: '2026-12-05T10:00:00Z', decider: { name: 'Tess' }, ...extra }) as components['schemas']['Decision']

let fake: ReturnType<typeof fakePlatform>

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
})

describe('useBatchDecide', () => {
  it('posts one batch with each row\'s decision of the axis to follow and the run it showed', async () => {
    const result: Result = { batch: 'b1', recorded: 2, outcomes: [] }
    fake.answer('POST /v1/decisions', { body: result })
    const batch = useBatchDecide(() => 'acme')

    const answered = await batch.decide([row(1, { judgementDecision: 'j1', run: 6 }), row(2)], { axis: 'judgement', value: 'true' })

    expect(answered).toEqual(result)
    expect(fake.made('POST /v1/decisions')).toHaveLength(1)
    expect(await fake.made('POST /v1/decisions')[0]!.json()).toEqual({
      axis: 'judgement',
      value: 'true',
      items: [{ project: 'acme', finding: 1, follows: 'j1', run: 6 }, { project: 'acme', finding: 2, run: 4 }],
    })
  })

  it('sends the reason, the places and the note of a decision that has them, and the project of each row across projects', async () => {
    fake.answer('POST /v1/decisions', { body: { batch: 'b1', recorded: 0, outcomes: [] } })

    await useBatchDecide().decide([row(1, { project: { slug: 'acme', name: 'Acme' } })], { axis: 'judgement', value: 'false', reason: 'checked-elsewhere', locations: ['src/g.ts:1-2'], note: 'Guarded.' })

    expect(await fake.made('POST /v1/decisions')[0]!.json()).toEqual({
      axis: 'judgement',
      value: 'false',
      reason: 'checked-elsewhere',
      locations: ['src/g.ts:1-2'],
      note: 'Guarded.',
      items: [{ project: 'acme', finding: 1, run: 4 }],
    })
  })

  it('is recording from the request to its answer, and throws the platform\'s refusal', async () => {
    fake.answer('POST /v1/decisions', problem(422, 'decision.too-many', 'At most 100 findings at once: narrow the filter.'))
    const batch = useBatchDecide(() => 'acme')

    const pending = batch.decide([row(1)], { axis: 'judgement', value: 'true' })
    expect(batch.recording.value).toBe(true)
    await expect(pending).rejects.toMatchObject({ code: 'decision.too-many', title: 'At most 100 findings at once: narrow the filter.' })
    await flushPromises()

    expect(batch.recording.value).toBe(false)
  })

  it('undoes a batch with one batch a group of what was replaced, each following the new decision, undecided for a finding that had none', async () => {
    fake.answer('POST /v1/decisions', { body: { batch: 'u', recorded: 1, outcomes: [] } })
    const result: Result = {
      batch: 'b1',
      recorded: 3,
      outcomes: [
        { outcome: 'recorded', project: 'acme', finding: 1, decision: decision('n1', 'judgement', 'true') },
        { outcome: 'recorded', project: 'acme', finding: 2, decision: decision('n2', 'judgement', 'true') },
        { outcome: 'recorded', project: 'acme', finding: 3, decision: decision('n3', 'judgement', 'true') },
        { outcome: 'conflict', project: 'acme', finding: 4 },
      ],
    }

    await useBatchDecide().undo(result, new Map([['acme/1', undefined], ['acme/2', undefined], ['acme/3', { value: 'false', reason: 'wrong-claim' }]]))

    const bodies = await Promise.all(fake.made('POST /v1/decisions').map(request => request.json()))
    expect(bodies).toEqual([
      { axis: 'judgement', value: 'undecided', items: [{ project: 'acme', finding: 1, follows: 'n1' }, { project: 'acme', finding: 2, follows: 'n2' }] },
      { axis: 'judgement', value: 'false', reason: 'wrong-claim', items: [{ project: 'acme', finding: 3, follows: 'n3' }] },
    ])
  })

  it('posts nothing for a batch that recorded nothing', async () => {
    const answers = await useBatchDecide().undo({ batch: 'b1', recorded: 0, outcomes: [{ outcome: 'conflict', project: 'acme', finding: 1 }] }, new Map())

    expect(answers).toEqual([])
    expect(fake.made('POST /v1/decisions')).toHaveLength(0)
  })
})
