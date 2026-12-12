import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, ref } from 'vue'
import { useProjects } from '~/composables/useProjects'
import { fakePlatform, problem } from '~/test/platform'
import { useAddressProject } from './useAddressProject'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Project = components['schemas']['Project']

const payments: Project = { slug: 'acme-payments', name: 'Acme payments', repository: 'https://code.example.com/acme/payments', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }
const web: Project = { ...payments, slug: 'acme-web', name: 'Acme web' }

let fake: ReturnType<typeof fakePlatform>
let mounted: VueWrapper | undefined

// The platform's answer to the list is held back until the test lets it go, as a slow read is.
function gated() {
  let release!: () => void
  const open = new Promise<void>((resolve) => {
    release = resolve
  })
  platform.current = async (request) => {
    if (new URL(request.url).pathname === '/v1/projects') {
      await open
    }
    return fake.fetch(request)
  }
  return release
}

// What a page holds of the helper: the address's slug, which a test changes, and what the helper says of it.
function address(initial: string | undefined) {
  const slug = ref(initial)
  let found!: ReturnType<typeof useAddressProject>
  mounted = mount(defineComponent({
    setup() {
      found = useAddressProject(() => slug.value)
      return () => null
    },
  }))
  return { slug, found }
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useProjects().reset()
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  useProjects().reset()
  vi.useRealTimers()
})

describe('useAddressProject', () => {
  it('finds a project the list holds at once, and reads the list no more', async () => {
    useProjects().list.value = [payments, web]

    const { found } = address('acme-web')
    await flushPromises()

    expect(found.state.value).toBe('found')
    expect(found.project.value).toStrictEqual(web)
    expect(fake.made('GET /v1/projects')).toHaveLength(0)
  })

  it('is loading while the list is not there, and asks for no read of it: the shell loads it', async () => {
    const { found } = address('acme-web')
    await flushPromises()

    expect(found.state.value).toBe('loading')
    expect(found.project.value).toBeUndefined()
    expect(fake.made('GET /v1/projects')).toHaveLength(0)
  })

  it('has no state to speak of for an address that names no project', async () => {
    useProjects().list.value = [payments]

    const { found } = address(undefined)
    await flushPromises()

    expect(found.state.value).toBe('none')
    expect(found.project.value).toBeUndefined()
    expect(fake.made('GET /v1/projects')).toHaveLength(0)
  })

  it('looks for a slug the list lacks until the list is read again, and then says it is unknown', async () => {
    const release = gated()
    fake.answer('GET /v1/projects', { body: [payments] })
    useProjects().list.value = [payments]

    const { found } = address('ghost')
    await flushPromises()
    expect(found.state.value).toBe('looking')
    expect(found.project.value).toBeUndefined()

    release()
    await flushPromises()

    expect(found.state.value).toBe('unknown')
    expect(fake.made('GET /v1/projects')).toHaveLength(1)
  })

  it('finds the project when the read brings it, and never said it unknown', async () => {
    const release = gated()
    fake.answer('GET /v1/projects', { body: [payments, web] })
    useProjects().list.value = [payments]
    const states: string[] = []

    const { found } = address('acme-web')
    states.push(found.state.value)
    await flushPromises()
    states.push(found.state.value)
    release()
    await flushPromises()
    states.push(found.state.value)

    expect(states).toEqual(['looking', 'looking', 'found'])
    expect(found.project.value?.slug).toBe('acme-web')
  })

  it('says the list could not be read, never that the project is unknown, when the read failed, and reads again on check', async () => {
    fake.answer('GET /v1/projects', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    useProjects().list.value = [payments]

    const { found } = address('ghost')
    await flushPromises()
    expect(found.state.value).toBe('unread')

    fake.answer('GET /v1/projects', { body: [payments] })
    await found.check()
    await flushPromises()

    expect(found.state.value).toBe('unknown')
  })

  it('asks for a read of its own when the one under way began before the address was reached, which may lack the project', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    const release = gated()
    const answers = [[payments], [payments, web]]
    fake.answer('GET /v1/projects', () => ({ body: answers.shift() ?? [payments, web] }))
    useProjects().list.value = [payments]
    vi.setSystemTime(new Date('2026-12-08T10:00:00Z'))
    const early = useProjects().refresh()
    vi.setSystemTime(new Date('2026-12-08T10:00:05Z'))

    const { found } = address('acme-web')
    await flushPromises()
    expect(found.state.value).toBe('looking')

    release()
    await early
    await flushPromises()

    expect(fake.made('GET /v1/projects')).toHaveLength(2)
    expect(found.state.value).toBe('found')
  })

  it('starts the wait again when the address changes to a project the list lacks, and ends it with the project it holds', async () => {
    useProjects().list.value = [payments]
    fake.answer('GET /v1/projects', { body: [payments] })
    const { slug, found } = address('acme-payments')
    await flushPromises()
    expect(found.state.value).toBe('found')

    slug.value = 'ghost'
    await flushPromises()
    expect(found.state.value).toBe('unknown')

    slug.value = 'acme-payments'
    await flushPromises()
    expect(found.state.value).toBe('found')
    expect(found.project.value?.slug).toBe('acme-payments')
  })

  it('says it has waited once the wait has taken 300 ms, and not before', async () => {
    vi.useFakeTimers()
    gated()
    fake.answer('GET /v1/projects', { body: [payments] })
    useProjects().list.value = [payments]

    const { found } = address('ghost')
    await flushPromises()
    expect(found.slow.value).toBe(false)

    await vi.advanceTimersByTimeAsync(300)

    expect(found.slow.value).toBe(true)
    expect(found.state.value).toBe('looking')
  })
})
