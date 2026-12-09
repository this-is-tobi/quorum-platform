import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { ApiProblem } from '~/lib/api'
import { fakePlatform, problem } from '~/test/platform'
import { useProjects } from './useProjects'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const alpha = { slug: 'alpha', name: 'Alpha', repository: 'https://github.com/example/alpha', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }
const beta = { ...alpha, slug: 'beta', name: 'Beta', repository: 'https://github.com/example/beta' }

let fake: ReturnType<typeof fakePlatform>

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useProjects().reset()
})

describe('useProjects', () => {
  it('lists the projects, and names none until the route or a visit chooses one', async () => {
    fake.answer('GET /v1/projects', { body: [alpha, beta] })
    const projects = useProjects()

    await projects.load()

    expect(projects.list.value).toEqual([alpha, beta])
    expect(projects.failure.value).toBeNull()
    expect(projects.current.value).toBeUndefined()
  })

  it('has no list before it is loaded, and an empty one when the organization has no project', async () => {
    fake.answer('GET /v1/projects', { body: [] })
    const projects = useProjects()
    expect(projects.list.value).toBeNull()

    await projects.load()

    expect(projects.list.value).toEqual([])
    expect(projects.current.value).toBeUndefined()
  })

  it('asks once however many times it is asked to load, and however many callers ask', async () => {
    fake.answer('GET /v1/projects', { body: [alpha] })

    await Promise.all([useProjects().load(), useProjects().load()])
    await useProjects().load()

    expect(fake.made('GET /v1/projects')).toHaveLength(1)
  })

  it('says the title of a refusal and keeps the list null, without throwing', async () => {
    fake.answer('GET /v1/projects', problem(500, 'internal', 'Something went wrong on the platform\'s side; its log holds request 3fa.'))
    const projects = useProjects()

    await expect(projects.load()).resolves.toBeUndefined()

    expect(projects.failure.value).toBe('Something went wrong on the platform\'s side; its log holds request 3fa.')
    expect(projects.list.value).toBeNull()
  })

  it('says a load that never reached the platform in the words of a failure', async () => {
    platform.current = async () => {
      throw new TypeError('Failed to fetch')
    }
    const projects = useProjects()

    await projects.load()

    expect(projects.failure.value).toBe('The platform did not answer: Failed to fetch. Try again.')
  })

  it('clears the failure and asks again on a reload', async () => {
    fake.answer('GET /v1/projects', problem(503, 'auth.unavailable', 'The identity provider did not answer: try again in a few seconds.'))
    const projects = useProjects()
    await projects.load()
    expect(projects.failure.value).not.toBeNull()

    fake.answer('GET /v1/projects', { body: [alpha] })
    const again = projects.reload()
    expect(projects.failure.value).toBeNull()
    await again

    expect(projects.list.value).toEqual([alpha])
    expect(fake.made('GET /v1/projects')).toHaveLength(2)
  })

  it('adds a project, which it returns and then lists, and throws a refusal as the problem it is', async () => {
    fake.answer('GET /v1/projects', { body: [] })
    fake.answer('POST /v1/projects', { status: 201, body: alpha })
    const projects = useProjects()
    await projects.load()

    fake.answer('GET /v1/projects', { body: [alpha] })
    const added = await projects.add({ repository: alpha.repository, name: alpha.name, slug: alpha.slug, defaultBranch: 'main' })

    expect(added).toEqual(alpha)
    expect(projects.list.value).toEqual([alpha])
    expect(await fake.made('POST /v1/projects')[0]!.json()).toEqual({ repository: alpha.repository, name: 'Alpha', slug: 'alpha', defaultBranch: 'main' })

    fake.answer('POST /v1/projects', problem(409, 'project.slug-taken', 'Another project of the organization is called alpha.'))
    const refused = await projects.add({ repository: alpha.repository, name: 'Alpha', slug: 'alpha', defaultBranch: 'main' }).catch((error: unknown) => error)
    expect(refused).toBeInstanceOf(ApiProblem)
    expect(refused).toMatchObject({ code: 'project.slug-taken' })
  })
})

describe('useProjects, archived projects and their changes', () => {
  const legacy = { ...alpha, slug: 'legacy', name: 'Legacy', archivedAt: '2026-12-02T09:00:00Z', archivedBy: { name: 'Ada' } }

  it('asks for the archived projects too, and tells the active ones from the archived ones', async () => {
    fake.answer('GET /v1/projects', { body: [alpha, legacy, beta] })
    const projects = useProjects()
    expect(projects.active.value).toEqual([])

    await projects.load()

    expect(new URL(fake.made('GET /v1/projects')[0]!.url).searchParams.get('archived')).toBe('include')
    expect(projects.list.value).toEqual([alpha, legacy, beta])
    expect(projects.active.value).toEqual([alpha, beta])
    expect(projects.archived.value).toEqual([legacy])
  })

  it('asks for the archived projects in a quiet read as well', async () => {
    fake.answer('GET /v1/projects', { body: [alpha] })
    await useProjects().refresh()

    expect(new URL(fake.made('GET /v1/projects')[0]!.url).searchParams.get('archived')).toBe('include')
  })

  it('changes a project\'s details, answers it and lists the projects again', async () => {
    fake.answer('GET /v1/projects', { body: [alpha] })
    fake.answer('PATCH /v1/projects/alpha', { body: { ...alpha, name: 'Renamed' } })
    const projects = useProjects()
    await projects.load()

    fake.answer('GET /v1/projects', { body: [{ ...alpha, name: 'Renamed' }] })
    const changed = await projects.update('alpha', { name: 'Renamed' })

    expect(changed.name).toBe('Renamed')
    expect(await fake.made('PATCH /v1/projects/alpha')[0]!.json()).toEqual({ name: 'Renamed' })
    expect(projects.list.value?.[0]?.name).toBe('Renamed')
  })

  it('throws the problem of a change the platform refused, and keeps the list', async () => {
    fake.answer('GET /v1/projects', { body: [alpha] })
    fake.answer('PATCH /v1/projects/alpha', problem(409, 'project.archived', 'alpha is archived: it takes no new result.'))
    const projects = useProjects()
    await projects.load()

    const refused = await projects.update('alpha', { name: 'Renamed' }).catch((error: unknown) => error)

    expect(refused).toMatchObject({ code: 'project.archived', title: 'alpha is archived: it takes no new result.' })
    expect(projects.list.value).toEqual([alpha])
  })

  it.each([['archive'], ['restore']] as const)('asks to %s a project, which the list then shows', async (action) => {
    fake.answer('GET /v1/projects', { body: [alpha] })
    fake.answer(`POST /v1/projects/alpha/${action}`, { body: action === 'archive' ? legacy : alpha })
    const projects = useProjects()
    await projects.load()

    fake.answer('GET /v1/projects', { body: [action === 'archive' ? { ...alpha, archivedAt: legacy.archivedAt } : alpha] })
    await projects[action]('alpha')

    expect(fake.made(`POST /v1/projects/alpha/${action}`)).toHaveLength(1)
    expect(fake.made('GET /v1/projects')).toHaveLength(2)
    expect(projects.archived.value).toHaveLength(action === 'archive' ? 1 : 0)
  })

  it('has the new project in the list when add answers, so that nothing waits for a read after it', async () => {
    let added = false
    fake.answer('GET /v1/projects', () => ({ body: added ? [alpha] : [] }))
    fake.answer('POST /v1/projects', () => {
      added = true
      return { status: 201, body: alpha }
    })
    const projects = useProjects()
    await projects.load()
    expect(projects.list.value).toEqual([])

    await projects.add({ repository: alpha.repository, name: 'Alpha', slug: 'alpha', defaultBranch: 'main' })

    expect(projects.list.value?.map(project => project.slug)).toEqual(['alpha'])
  })
})

describe('useProjects().refresh', () => {
  it('reads the list again without a sign of it: the list stays shown, and the time of the read moves', async () => {
    fake.answer('GET /v1/projects', { body: [alpha] })
    const projects = useProjects()
    await projects.load()
    const first = projects.readAt.value
    expect(first).toBeDefined()

    fake.answer('GET /v1/projects', { body: [alpha, beta] })
    const again = projects.refresh()
    expect(projects.list.value).toEqual([alpha])
    expect(projects.failure.value).toBeNull()
    expect(projects.refreshing.value).toBe(true)
    await again

    expect(projects.list.value).toEqual([alpha, beta])
    expect(projects.refreshing.value).toBe(false)
    expect(projects.readAt.value).toBeGreaterThanOrEqual(first!)
  })

  it('keeps when the list shown was asked for, which a read that fails does not move', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    try {
      fake.answer('GET /v1/projects', { body: [alpha] })
      vi.setSystemTime(new Date('2026-12-08T10:00:00Z'))
      const projects = useProjects()
      expect(projects.readFrom.value).toBeUndefined()
      await projects.load()
      expect(projects.readFrom.value).toBe(Date.parse('2026-12-08T10:00:00Z'))

      fake.answer('GET /v1/projects', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
      vi.setSystemTime(new Date('2026-12-08T10:05:00Z'))
      await projects.refresh()
      expect(projects.readFrom.value).toBe(Date.parse('2026-12-08T10:00:00Z'))

      fake.answer('GET /v1/projects', { body: [alpha, beta] })
      await projects.refresh()
      expect(projects.readFrom.value).toBe(Date.parse('2026-12-08T10:05:00Z'))

      projects.reset()
      expect(projects.readFrom.value).toBeUndefined()
    } finally {
      vi.useRealTimers()
    }
  })

  it('shares one request among the calls made while it is under way', async () => {
    fake.answer('GET /v1/projects', { body: [alpha] })
    const projects = useProjects()
    await projects.load()

    await Promise.all([projects.refresh(), useProjects().refresh(), projects.refresh()])

    expect(fake.made('GET /v1/projects')).toHaveLength(2)
  })

  it('leaves the failure alone when the read fails while a list is shown, and says it when none is', async () => {
    fake.answer('GET /v1/projects', { body: [alpha] })
    const projects = useProjects()
    await projects.load()
    const first = projects.readAt.value

    fake.answer('GET /v1/projects', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    await projects.refresh()

    expect(projects.failure.value).toBeNull()
    expect(projects.list.value).toEqual([alpha])
    expect(projects.readAt.value).toBe(first)

    projects.reset()
    await projects.refresh()

    expect(projects.failure.value).toBe('Something went wrong on the platform\'s side.')
    expect(projects.list.value).toBeNull()
  })

  it('keeps a failure that is shown, with no list, while it reads again, and clears it when the list comes', async () => {
    fake.answer('GET /v1/projects', problem(503, 'auth.unavailable', 'The identity provider did not answer: try again in a few seconds.'))
    const projects = useProjects()
    await projects.load()

    fake.answer('GET /v1/projects', { body: [alpha] })
    const again = projects.refresh()
    expect(projects.failure.value).not.toBeNull()
    await again

    expect(projects.failure.value).toBeNull()
    expect(projects.list.value).toEqual([alpha])
  })
})

describe('useProjects().visited', () => {
  it('holds the project last chosen or read, as this browser kept it, and none before', () => {
    localStorage.removeItem('qp-project')
    useProjects().reset()
    expect(useProjects().visited.value).toBeNull()

    useProjects().remember('beta')
    expect(useProjects().visited.value).toBe('beta')

    useProjects().reset()
    expect(useProjects().visited.value).toBe('beta')
  })
})

describe('useProjects().current', () => {
  // A component under a router, as the shell is: the route's project is read where it is injected.
  async function currentAt(path: string) {
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/projects/:project/runs', component: { render: () => null } }, { path: '/:rest(.*)*', component: { render: () => null } }] })
    await router.push(path)
    let current: ReturnType<typeof useProjects>['current'] | undefined
    mount(defineComponent({
      setup() {
        current = useProjects().current
        return () => h('p')
      },
    }), { global: { plugins: [router] } })
    await flushPromises()
    return { current: current!, router }
  }

  beforeEach(() => {
    fake.answer('GET /v1/projects', { body: [alpha, beta] })
  })

  it('follows the project in the address', async () => {
    await useProjects().load()
    const { current, router } = await currentAt('/projects/beta/runs')
    expect(current.value).toEqual(beta)

    await router.push('/projects/alpha/runs')

    expect(current.value).toEqual(alpha)
  })

  it('falls back to the project last visited when the address names none, and the list holds it', async () => {
    await useProjects().load()
    localStorage.setItem('qp-project', 'beta')
    useProjects().reset()
    await useProjects().load()

    const { current } = await currentAt('/')

    expect(current.value).toEqual(beta)
  })

  it('names none, and never the project last visited, when the address names one the list does not hold', async () => {
    await useProjects().load()
    useProjects().remember('alpha')

    const { current } = await currentAt('/projects/ghost/runs')

    expect(current.value).toBeUndefined()
  })

  it('names none when the visited project is not in the list, and keeps what was visited in the browser', async () => {
    await useProjects().load()
    useProjects().remember('ghost')

    const { current } = await currentAt('/')

    expect(current.value).toBeUndefined()
    expect(localStorage.getItem('qp-project')).toBe('ghost')
  })

  it('names none outside a component, where no route is injected, but the project last visited', async () => {
    await useProjects().load()
    useProjects().remember('beta')

    expect(useProjects().current.value).toEqual(beta)
  })

  it('goes on, naming the visited project, while the browser refuses its storage', async () => {
    await useProjects().load()
    vi.stubGlobal('localStorage', {
      getItem: () => { throw new Error('blocked') },
      setItem: () => { throw new Error('blocked') },
    })

    useProjects().remember('alpha')

    expect(useProjects().current.value).toEqual(alpha)
    useProjects().reset()
    expect(useProjects().current.value).toBeUndefined()
    vi.unstubAllGlobals()
  })
})
