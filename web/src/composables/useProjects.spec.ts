import { beforeEach, describe, expect, it, vi } from 'vitest'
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
  it('lists the projects, and names the first as the current one', async () => {
    fake.answer('GET /v1/projects', { body: [alpha, beta] })
    const projects = useProjects()

    await projects.load()

    expect(projects.list.value).toEqual([alpha, beta])
    expect(projects.current.value).toEqual(alpha)
  })

  it('has no current project while there is none, and none before it is loaded', async () => {
    fake.answer('GET /v1/projects', { body: [] })
    const projects = useProjects()
    expect(projects.list.value).toBeNull()
    expect(projects.current.value).toBeUndefined()

    await projects.load()

    expect(projects.list.value).toEqual([])
    expect(projects.current.value).toBeUndefined()
  })

  it('adds a project, which it then lists, and throws a refusal as the problem it is', async () => {
    fake.answer('GET /v1/projects', { body: [] })
    fake.answer('POST /v1/projects', { status: 201, body: alpha })
    const projects = useProjects()
    await projects.load()

    fake.answer('GET /v1/projects', { body: [alpha] })
    await projects.add({ repository: alpha.repository, name: alpha.name, slug: alpha.slug, defaultBranch: 'main' })

    expect(projects.list.value).toEqual([alpha])
    expect(await fake.made('POST /v1/projects')[0]!.json()).toEqual({ repository: alpha.repository, name: 'Alpha', slug: 'alpha', defaultBranch: 'main' })

    fake.answer('POST /v1/projects', problem(409, 'project.slug-taken', 'Another project of the organization is called alpha.'))
    const refused = await projects.add({ repository: alpha.repository, name: 'Alpha', slug: 'alpha', defaultBranch: 'main' }).catch((error: unknown) => error)
    expect(refused).toBeInstanceOf(ApiProblem)
    expect(refused).toMatchObject({ code: 'project.slug-taken' })
  })
})
