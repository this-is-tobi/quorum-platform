import { flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import { fakePlatform, problem } from '~/test/platform'
import { useArchiving } from './useArchiving'
import { useProjects } from './useProjects'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

const alpha = { slug: 'alpha', name: 'Alpha', repository: 'https://code.example.com/acme/alpha', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }
const archived = { ...alpha, archivedAt: '2026-12-02T09:00:00Z', archivedBy: { name: 'Ada' } }

let fake: ReturnType<typeof fakePlatform>

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useProjects().reset()
  fake.answer('GET /v1/projects', { body: [alpha] })
  fake.answer('POST /v1/projects/alpha/archive', { body: archived })
  fake.answer('POST /v1/projects/alpha/restore', { body: alpha })
})

describe('useArchiving', () => {
  it('archives a project and says so in a toast whose Undo restores it', async () => {
    await useArchiving().archive(alpha)

    expect(fake.made('POST /v1/projects/alpha/archive')).toHaveLength(1)
    const [text, options] = vi.mocked(toast).mock.calls.at(-1)!
    expect(text).toBe('Archived Alpha.')
    expect(options?.action).toMatchObject({ label: 'Undo' })

    ;(options!.action as { onClick: () => void }).onClick()
    await flushPromises()

    expect(fake.made('POST /v1/projects/alpha/restore')).toHaveLength(1)
    expect(vi.mocked(toast).mock.calls.at(-1)![0]).toBe('Restored Alpha.')
  })

  it('restores a project at once, and says so', async () => {
    await useArchiving().restore(alpha)

    expect(fake.made('POST /v1/projects/alpha/restore')).toHaveLength(1)
    expect(toast).toHaveBeenLastCalledWith('Restored Alpha.', expect.objectContaining({ icon: expect.anything() }))
  })

  it('draws a name that holds a hidden character as its labels in the toast', async () => {
    await useArchiving().restore({ ...alpha, name: `Al${String.fromCharCode(0x202E)}pha` })

    expect(toast).toHaveBeenLastCalledWith('Restored Al<U+202E>pha.', expect.anything())
  })

  it('throws the platform\'s refusal and says nothing in a toast', async () => {
    fake.answer('POST /v1/projects/alpha/restore', problem(403, 'authz.denied', 'Your role cannot do this.'))

    await expect(useArchiving().restore(alpha)).rejects.toMatchObject({ code: 'authz.denied' })
    expect(toast).not.toHaveBeenCalled()
  })

  it('says the title of an undo that the platform refused, in a toast, as the text it is', async () => {
    await useArchiving().archive(alpha)
    fake.answer('POST /v1/projects/alpha/restore', problem(403, 'authz.denied', `Your role${String.fromCharCode(0x202E)} cannot do this.`))

    ;(vi.mocked(toast).mock.calls.at(-1)![1]!.action as { onClick: () => void }).onClick()
    await flushPromises()

    expect(toast).toHaveBeenLastCalledWith('Your role<U+202E> cannot do this.', expect.objectContaining({ classes: { title: 'text-destructive' } }))
  })
})
