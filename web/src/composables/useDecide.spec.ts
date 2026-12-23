import type { Shown } from '~/lib/decision'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, platformConfig, problem } from '~/test/platform'
import { useDecide } from './useDecide'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const post = 'POST /v1/projects/example-project/findings/7/decisions'
const made = { id: 'made', axis: 'judgement', value: 'true', createdAt: '2026-12-05T12:00:00Z', decider: { name: 'Tess' }, deciderType: 'person' } as const
const winner = { id: 'winner', axis: 'judgement', value: 'false', reason: 'wrong-claim', createdAt: '2026-12-05T12:00:01Z', decider: { name: 'Ada' } } as const

let fake: ReturnType<typeof fakePlatform>
let shown: Shown

function deciding() {
  const scope = effectScope()
  const decide = scope.run(() => useDecide({ project: () => 'example-project', finding: () => 7, shown: () => shown }))!
  return { decide, scope }
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/projects', { body: [] })
  useSession().reset()
  useSession().config.value = platformConfig()
  useSession().me.value = { name: 'Tess', issuerHost: 'keycloak.example.com', subject: 'tess', mode: 'oidc', role: 'viewer', permissions: ['findings.read'], projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }
  useProjects().reset()
  shown = { run: 4, judgementDecision: 'older', lifecycleDecision: 'opened', since: Date.now() - 4_000 }
})

afterEach(() => {
  vi.useRealTimers()
})

describe('useDecide', () => {
  it('names the pressed action while the decision is recorded, and nothing before or after', async () => {
    let release = () => {}
    platform.current = async (request) => {
      await new Promise<void>((resolve) => {
        release = resolve
      })
      return fake.fetch(request)
    }
    fake.answer(post, { status: 201, body: made })
    const { decide } = deciding()
    expect(decide.recording.value).toBe('')

    const pending = decide.decide('true', { axis: 'judgement', value: 'true' })
    await flushPromises()
    expect(decide.recording.value).toBe('true')
    expect(await decide.decide('false', { axis: 'judgement', value: 'false' })).toEqual({ kind: 'busy' })
    release()

    expect(await pending).toEqual({ kind: 'recorded', decision: made })
    expect(decide.recording.value).toBe('')
    expect(fake.made(post)).toHaveLength(1)
  })

  it('sends the run it was shown, the decision of the axis it replaces and how long the person took', async () => {
    fake.answer(post, { status: 201, body: made })
    const { decide } = deciding()

    await decide.decide('true', { axis: 'judgement', value: 'true' })
    await decide.decide('resolve', { axis: 'lifecycle', value: 'resolved' })

    const [first, second] = fake.made(post)
    const sent = await first!.json()
    expect(sent).toEqual({ axis: 'judgement', value: 'true', follows: 'older', run: 4, elapsedMs: expect.any(Number) })
    expect(sent.elapsedMs).toBeGreaterThanOrEqual(4_000)
    expect((await second!.json()).follows).toBe('opened')
  })

  it('answers a conflict with the decision that won, which the platform sent, and does not read the finding again', async () => {
    fake.answer(post, { status: 409, body: { type: 'about:blank', title: 'Someone decided this finding.', status: 409, code: 'decision.conflict', current: winner } })
    const { decide } = deciding()

    expect(await decide.decide('true', { axis: 'judgement', value: 'true' })).toEqual({ kind: 'conflict', current: winner })
    expect(decide.recording.value).toBe('')
    expect(fake.requests.map(request => request.method)).toEqual(['POST'])
  })

  it('words a refusal with the platform\'s own title, and a role\'s denial with the roles that can', async () => {
    fake.answer(post, problem(422, 'decision.invalid', 'A false judgement needs its reason.'))
    const { decide } = deciding()

    expect(await decide.decide('false', { axis: 'judgement', value: 'false' })).toEqual({ kind: 'refused', words: 'A false judgement needs its reason.', code: 'decision.invalid' })
    expect(decide.refusal.value).toBe('A false judgement needs its reason.')

    fake.answer(post, problem(403, 'authz.denied', 'Not allowed.'))
    expect(await decide.decide('true', { axis: 'judgement', value: 'true' })).toEqual({ kind: 'refused', words: 'Your role, viewer, cannot triage: a triager or an admin can.', code: 'authz.denied' })
  })

  it('says a decision that never reached the platform in the words of a failure, drawn as the text it is', async () => {
    platform.current = () => Promise.reject(new Error(`no route${String.fromCharCode(0x202E)}`))
    const { decide } = deciding()

    expect(await decide.decide('true', { axis: 'judgement', value: 'true' })).toEqual({ kind: 'refused', words: 'The decision did not reach the platform: no route<U+202E>. Try again.' })
  })

  it('reads the sidebar\'s counts again after a decision and after an undo, and not after a refusal', async () => {
    fake.answer(post, { status: 201, body: made })
    const { decide } = deciding()

    await decide.decide('true', { axis: 'judgement', value: 'true' })
    await decide.undo(made, undefined, 4)
    await flushPromises()
    expect(fake.made('GET /v1/projects')).toHaveLength(2)

    fake.answer(post, problem(422, 'decision.invalid', 'No.'))
    await decide.decide('true', { axis: 'judgement', value: 'true' })
    await flushPromises()
    expect(fake.made('GET /v1/projects')).toHaveLength(2)
  })

  it('takes a decision back by recording what it replaced, following it and keeping no time', async () => {
    fake.answer(post, { status: 201, body: made })
    const { decide } = deciding()

    await decide.undo(made, { value: 'false', reason: 'checked-elsewhere', locations: ['src/a.ts:1-2'] }, 4)
    await decide.undo({ ...made, id: 'resolved', axis: 'lifecycle', value: 'resolved' }, undefined, 4)

    const [judgement, lifecycle] = fake.made(post)
    expect(await judgement!.json()).toEqual({ axis: 'judgement', value: 'false', reason: 'checked-elsewhere', locations: ['src/a.ts:1-2'], follows: 'made', run: 4 })
    expect(await lifecycle!.json()).toEqual({ axis: 'lifecycle', value: 'open', follows: 'resolved', run: 4 })
  })

  it('tells an answer that arrives for a finding the page has left nothing', async () => {
    let release = () => {}
    platform.current = async (request) => {
      await new Promise<void>((resolve) => {
        release = resolve
      })
      return fake.fetch(request)
    }
    fake.answer(post, { status: 201, body: made })
    const { decide, scope } = deciding()
    const pending = decide.decide('true', { axis: 'judgement', value: 'true' })
    await flushPromises()

    scope.stop()
    release()

    expect(await pending).toEqual({ kind: 'left' })
  })

  it('sends nothing once the finding was left, for a decision or an Undo asked after', async () => {
    fake.answer(post, { status: 201, body: made })
    const { decide, scope } = deciding()
    scope.stop()

    expect(await decide.decide('true', { axis: 'judgement', value: 'true' })).toEqual({ kind: 'left' })
    expect(await decide.undo(made, undefined, 4)).toEqual({ kind: 'left' })
    expect(fake.made(post)).toHaveLength(0)
  })
})
