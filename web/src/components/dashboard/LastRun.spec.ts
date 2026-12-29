import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useStats } from '~/composables/useStats'
import { fakePlatform, problem } from '~/test/platform'
import LastRun from './LastRun.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Summary = components['schemas']['Summary']
type SummaryRun = components['schemas']['SummaryRun']

const projectPath = 'GET /v1/projects/acme-payments'
const runsPath = 'GET /v1/stats/runs'

const lastRun: SummaryRun = { number: 24, head: '3f9c1e2'.padEnd(40, '0'), receivedAt: new Date(Date.now() - 2 * 3_600_000).toISOString(), view: 'full', kept: 11, gaps: 3 }
const change = { run: 24, pullRequest: 231, new: 2, notSeen: 1, gaps: 0 }

function project(given: Partial<Summary> = {}, repository = 'https://code.example.com/acme/payments') {
  return {
    slug: 'acme-payments',
    name: 'Acme payments',
    repository,
    defaultBranch: 'main',
    createdAt: '2026-12-01T10:00:00Z',
    summary: { lastRun, ...given },
  }
}

const runStat = (number: number, made: number) => ({ number, receivedAt: '2026-12-06T10:00:00Z', view: 'full', kept: 11, new: made })

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

async function part() {
  const component = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component },
      { path: '/projects/:project/runs/:run', name: 'run', component },
    ],
  })
  await router.push('/')
  const Page = defineComponent(() => {
    const summary = useStats('/v1/projects/{project}', () => ({ project: 'acme-payments' }))
    const runs = useStats('/v1/stats/runs', () => ({ project: 'acme-payments' }))
    return () => h(LastRun, { project: 'acme-payments', summary, runs })
  })
  const wrapper = mount(Page, { global: { plugins: [router] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

const said = (wrapper: VueWrapper, selector: string) => wrapper.get(selector).text().replace(/\s+/g, ' ')

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer(projectPath, { body: project() })
  fake.answer(runsPath, { body: { asOf: '2026-12-07T14:02:00Z', runs: [runStat(23, 7), runStat(24, 3)] } })
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
})

describe('lastRun', () => {
  it('says what the last run read, when, what it kept and where it had gaps, each with a link to it', async () => {
    const wrapper = await part()

    expect(wrapper.get('h2').text()).toBe('The last run')
    expect(said(wrapper, '[data-last]')).toBe('Run #24 read 3f9c1e2, 2h ago: a full result. It kept 11 findings, 3 of them new, and had 3 gaps.')
    expect(wrapper.findAll('[data-last] a').map(link => [link.text(), link.attributes('href')])).toEqual([['Run #24', '/projects/acme-payments/runs/24'], ['3 gaps', '/projects/acme-payments/runs/24']])
    expect(wrapper.get('[data-last] code').text()).toBe('3f9c1e2')
    expect(wrapper.find('[data-change]').exists()).toBe(false)
  })

  it('writes a commit with the characters a person could not see made visible, as whatever a result holds', async () => {
    fake.answer(projectPath, { body: project({ lastRun: { ...lastRun, head: `3f${String.fromCharCode(0x202E)}9c1e2`.padEnd(40, '0') } }) })

    const wrapper = await part()

    expect(wrapper.get('[data-last] code').text()).toBe('3f<U+202E>9c1e')
    expect(said(wrapper, '[data-last]')).toContain('Run #24 read 3f<U+202E>9c1e, 2h ago')
  })

  it('says a run with no commit, a public view, nothing kept and no gap', async () => {
    fake.answer(projectPath, { body: project({ lastRun: { ...lastRun, head: undefined, view: 'public', kept: 0, gaps: 0 } }) })

    const wrapper = await part()

    expect(said(wrapper, '[data-last]')).toBe('Run #24 came 2h ago: a public view. It kept no finding and had no gap.')
    expect(wrapper.findAll('[data-last] a')).toHaveLength(1)
  })

  it('says nothing of how many are new while the runs do not tell', async () => {
    fake.answer(runsPath, problem(500, 'internal', 'The platform failed.'))

    expect(said(await part(), '[data-last]')).toContain('It kept 11 findings and had 3 gaps.')
  })

  it('says what the newest pull request run changed, with one link to that run', async () => {
    fake.answer(projectPath, { body: project({ change }) })

    const wrapper = await part()

    expect(said(wrapper, '[data-change]')).toBe('Pull request 231: 2 new, 1 not seen (its file reviewed whole), no gap.')
    expect(wrapper.findAll('[data-change] a').map(link => link.attributes('href'))).toEqual(['/projects/acme-payments/runs/24'])
  })

  it('links the repository without telling it where the person came from, and names the default branch', async () => {
    const wrapper = await part()

    const link = wrapper.get('[data-repository] a')
    expect(link.text()).toBe('code.example.com/acme/payments')
    expect([link.attributes('href'), link.attributes('rel'), link.attributes('referrerpolicy')]).toEqual(['https://code.example.com/acme/payments', 'noopener noreferrer', 'no-referrer'])
    expect(wrapper.get('[data-repository]').text()).toContain('default branch main')
  })

  it('draws the repository as text, not a link, when it is no https address', async () => {
    fake.answer(projectPath, { body: project({}, 'javascript:alert(1)') })

    const wrapper = await part()

    expect(wrapper.find('[data-repository] a').exists()).toBe(false)
    expect(wrapper.get('[data-repository]').text()).toContain('javascript:alert(1)')
  })

  it('keeps its heading while it loads, and says what is loading', async () => {
    vi.useFakeTimers()
    platform.current = () => new Promise<Response>(() => {})
    const wrapper = await part()

    expect(wrapper.get('h2').text()).toBe('The last run')
    await vi.advanceTimersByTimeAsync(300)
    expect(wrapper.get('[role="status"]').text()).toBe('Loading the summary…')
    vi.useRealTimers()
  })

  it('says in its place that the summary did not load, and reads it again on Reload', async () => {
    fake.answer(projectPath, problem(500, 'internal', 'The platform failed.'))
    const wrapper = await part()

    expect(wrapper.get('h2').text()).toBe('The last run')
    expect(wrapper.get('[role="alert"]').text()).toContain('The summary did not load: The platform failed. Reload to try again.')
    fake.answer(projectPath, { body: project() })
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-last]').exists()).toBe(true)
  })

  it('takes an answer with no summary for one that did not load', async () => {
    fake.answer(projectPath, { body: { ...project(), summary: undefined } })

    expect((await part()).get('[role="alert"]').text()).toContain('The summary did not load: the platform sent no summary for the project.')
  })
})
