import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fakePlatform, problem } from '~/test/platform'
import { useSession } from './useSession'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const config = { version: '0.1.0', mode: 'oidc', issuerHost: 'keycloak.example.com', quorum: { first: '0.18.0', last: '0.18.0' }, cspReportOnly: false }
const ada = { name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada', mode: 'oidc', role: 'admin', permissions: ['runs.read'], noAdmin: false }

let fake: ReturnType<typeof fakePlatform>

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
})

describe('useSession', () => {
  it('loads the config and who is signed in, once', async () => {
    fake.answer('GET /v1/config', { body: config })
    fake.answer('GET /v1/me', { body: ada })
    const session = useSession()

    await session.load()
    await session.load()

    expect(session.config.value).toEqual(config)
    expect(session.me.value).toEqual(ada)
    expect(session.failure.value).toBeUndefined()
    expect(fake.made('GET /v1/me')).toHaveLength(1)
  })

  it.each([
    ['auth.required', 'Sign in first.'],
    ['auth.session-ended', 'Your session ended: sign in again.'],
  ])('reads %s as no one signed in, not as a failure', async (code, title) => {
    fake.answer('GET /v1/config', { body: config })
    fake.answer('GET /v1/me', problem(401, code, title))
    const session = useSession()

    await session.load()

    expect(session.me.value).toBeNull()
    expect(session.failure.value).toBeUndefined()
  })

  it('keeps what failed to load, to be said and tried again', async () => {
    fake.answer('GET /v1/config', problem(503, 'auth.unavailable', 'The identity provider did not answer: try again in a few seconds.'))
    fake.answer('GET /v1/me', { body: ada })
    const session = useSession()

    await session.load()

    expect(session.failure.value).toBe('The platform did not load: The identity provider did not answer: try again in a few seconds. Reload to try again.')
    expect(session.config.value).toBeNull()

    fake.answer('GET /v1/config', { body: config })
    await session.load()

    expect(session.failure.value).toBeUndefined()
    expect(session.config.value).toEqual(config)
  })

  it('asks again who is signed in when told to reload', async () => {
    fake.answer('GET /v1/config', { body: config })
    fake.answer('GET /v1/me', problem(401, 'auth.required', 'Sign in first.'))
    const session = useSession()
    await session.load()
    expect(session.me.value).toBeNull()

    fake.answer('GET /v1/me', { body: ada })
    await session.reload()

    expect(session.me.value).toEqual(ada)
    expect(fake.made('GET /v1/config')).toHaveLength(1)
  })

  it('signs out, forgets who was signed in, and gives the provider\'s end-session address', async () => {
    fake.answer('GET /v1/config', { body: config })
    fake.answer('GET /v1/me', { body: ada })
    fake.answer('POST /auth/logout', { body: { endSessionUrl: 'https://keycloak.example.com/logout?id_token_hint=x' } })
    const session = useSession()
    await session.load()

    const target = await session.signOut()

    expect(target).toBe('https://keycloak.example.com/logout?id_token_hint=x')
    expect(session.me.value).toBeNull()
    expect(fake.made('POST /auth/logout')[0]!.headers.get('X-Quorum-Platform')).toBe('1')
  })

  it('knows whether the person may do what a permission names', async () => {
    fake.answer('GET /v1/config', { body: config })
    fake.answer('GET /v1/me', { body: ada })
    const session = useSession()
    await session.load()

    expect(session.can('runs.read')).toBe(true)
    expect(session.can('runs.upload')).toBe(false)
  })
})
