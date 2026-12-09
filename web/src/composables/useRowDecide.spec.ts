import type { components } from '~/types/api'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fakePlatform, problem } from '~/test/platform'
import { useRowDecide } from './useRowDecide'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Row = components['schemas']['FindingRow']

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

const decision = (id: string, axis: string, value: string) => ({ id, axis, value, createdAt: '2026-12-05T10:00:00Z', decider: { name: 'Tess' } }) as components['schemas']['Decision']

let fake: ReturnType<typeof fakePlatform>

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
})

describe('useRowDecide', () => {
  it('records a decision on a finding of the project, with its run and the decision of the axis it follows, and no time', async () => {
    fake.answer('POST /v1/projects/acme/findings/7/decisions', { body: decision('d2', 'judgement', 'true') })
    const deciding = useRowDecide(() => 'acme')

    const made = await deciding.decide(row(7, { judgementDecision: 'd1', lifecycleDecision: 'l1', run: 6 }), { axis: 'judgement', value: 'true' })

    expect(made.id).toBe('d2')
    expect(await fake.made('POST /v1/projects/acme/findings/7/decisions')[0]!.json()).toEqual({ axis: 'judgement', value: 'true', follows: 'd1', run: 6 })
  })

  it('records a finding of another project across projects, in the project its row names', async () => {
    fake.answer('POST /v1/projects/other/findings/3/decisions', { body: decision('d2', 'lifecycle', 'resolved') })

    await useRowDecide().decide(row(3, { project: { slug: 'other', name: 'Other' } }), { axis: 'lifecycle', value: 'resolved' })

    expect(fake.made('POST /v1/projects/other/findings/3/decisions')).toHaveLength(1)
  })

  it('is recording until the platform answered, and throws its refusal', async () => {
    fake.answer('POST /v1/projects/acme/findings/7/decisions', problem(409, 'decision.conflict', 'Someone else decided.'))
    const deciding = useRowDecide(() => 'acme')

    const pending = deciding.decide(row(7), { axis: 'judgement', value: 'true' })
    expect(deciding.recording.value).toBe(true)

    await expect(pending).rejects.toMatchObject({ code: 'decision.conflict' })
    expect(deciding.recording.value).toBe(false)
  })

  it('takes a decision back in the project it was made in, by recording what it replaced, following the new decision, and undecided where it replaced none', async () => {
    fake.answer('POST /v1/projects/acme/findings/7/decisions', { body: decision('d3', 'judgement', 'undecided') })
    const deciding = useRowDecide(() => 'elsewhere')

    await deciding.undo(row(7), decision('d2', 'judgement', 'true'), undefined, 'acme')
    await deciding.undo(row(7), decision('d2', 'judgement', 'true'), { value: 'false', reason: 'wrong-claim' }, 'acme')

    const bodies = await Promise.all(fake.made('POST /v1/projects/acme/findings/7/decisions').map(request => request.json()))
    expect(bodies).toEqual([
      { axis: 'judgement', value: 'undecided', follows: 'd2', run: 4 },
      { axis: 'judgement', value: 'false', reason: 'wrong-claim', follows: 'd2', run: 4 },
    ])
  })

  it('takes a resolve back by reopening, and a reopen by resolving', async () => {
    fake.answer('POST /v1/projects/acme/findings/7/decisions', { body: decision('d3', 'lifecycle', 'open') })

    await useRowDecide(() => 'acme').undo(row(7), decision('l2', 'lifecycle', 'resolved'), undefined, 'acme')

    expect(await fake.made('POST /v1/projects/acme/findings/7/decisions')[0]!.json()).toEqual({ axis: 'lifecycle', value: 'open', follows: 'l2', run: 4 })
  })
})
