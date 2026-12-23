import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fakePlatform, problem } from '~/test/platform'
import { useProjects } from './useProjects'
import { holdsRole, useSession } from './useSession'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const config = { version: '0.1.0', mode: 'oidc', issuerHost: 'keycloak.example.com', quorum: { first: '0.18.0', last: '0.21.1' }, cspReportOnly: false }
const ada = { name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada', mode: 'oidc', role: 'admin', permissions: ['runs.read'], projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const } }

let fake: ReturnType<typeof fakePlatform>

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useProjects().reset()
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

  describe('of a project', () => {
    const listed = (slug: string, role: 'viewer' | 'triager' | 'admin', permissions: string[], extra = {}) => ({
      slug,
      name: slug,
      repository: `https://code.example.com/acme/${slug}`,
      defaultBranch: 'main',
      createdAt: '2026-12-01T10:00:00Z',
      role,
      permissions,
      ...extra,
    })
    const reads = ['projects.read', 'runs.read', 'findings.read']
    const decides = [...reads, 'runs.upload', 'decisions.write']

    async function signedIn(me: Record<string, unknown>, projects: unknown[]) {
      fake.answer('GET /v1/config', { body: config })
      fake.answer('GET /v1/me', { body: { ...ada, ...me } })
      fake.answer('GET /v1/projects', { body: projects })
      const session = useSession()
      await session.load()
      return session
    }

    it('answers by the role held there, for a person whose one role is on a project', async () => {
      const session = await signedIn({ role: '', permissions: [], projects: 1 }, [listed('payments', 'triager', decides), listed('web', 'viewer', reads)])
      await useProjects().load()

      expect(session.can('decisions.write', 'payments')).toBe(true)
      expect(session.can('decisions.write', 'web')).toBe(false)
      expect(session.can('decisions.write', 'elsewhere')).toBe(false)
      expect(session.can('decisions.write')).toBe(false)
      expect([session.role('payments'), session.role('web'), session.role('elsewhere'), session.role()]).toEqual(['triager', 'viewer', '', ''])
    })

    it('adds the role held there to the organization\'s, which every project inherits, the list read or not', async () => {
      const session = await signedIn({ role: 'viewer', permissions: reads, projects: 1 }, [listed('payments', 'triager', decides), listed('web', 'viewer', reads)])

      expect(session.can('findings.read', 'web')).toBe(true)
      expect(session.role('web')).toBe('viewer')
      await useProjects().load()

      expect(session.can('decisions.write', 'payments')).toBe(true)
      expect(session.can('decisions.write', 'web')).toBe(false)
      expect([session.role('payments'), session.role('web'), session.role()]).toEqual(['triager', 'viewer', 'viewer'])
    })

    it('says whether a project that takes results holds it, and never counts an archived one', async () => {
      const session = await signedIn({ role: '', permissions: [], projects: 2 }, [listed('payments', 'triager', decides, { archivedAt: '2026-12-02T10:00:00Z' }), listed('web', 'viewer', reads)])
      await useProjects().load()

      expect(session.canSomewhere('findings.read')).toBe(true)
      expect(session.canSomewhere('decisions.write')).toBe(false)
    })
  })

  it('knows a person who holds a role anywhere from one who holds none', () => {
    expect(holdsRole({ ...ada, mode: 'oidc', projects: 0 })).toBe(true)
    expect(holdsRole({ ...ada, mode: 'oidc', role: '', projects: 1 })).toBe(true)
    expect(holdsRole({ ...ada, mode: 'oidc', role: '', projects: 0 })).toBe(false)
    expect(holdsRole(null)).toBe(false)
  })
})
