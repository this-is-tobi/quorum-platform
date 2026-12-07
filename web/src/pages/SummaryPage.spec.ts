import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { fakePlatform, problem } from '~/test/platform'
import SummaryPage from './SummaryPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Project = components['schemas']['Project']

function project(extra: Partial<Project> = {}): Project {
  return {
    slug: 'example-project',
    name: 'Example project',
    repository: 'https://github.com/example/project',
    defaultBranch: 'main',
    createdAt: '2026-12-01T10:00:00Z',
    summary: {
      lastRun: { number: 8, head: 'c'.repeat(40), receivedAt: new Date(Date.now() - 3 * 3600 * 1000).toISOString(), view: 'full', kept: 6, gaps: 0 },
      open: { total: 7, byProfile: [{ profile: 'security', count: 5 }, { profile: 'code-review', count: 2 }] },
      triage: { undecided: 4, true: 1, false: 1, notExploitable: 1, medianDecisionMs: 47000 },
      oldestOpen: { days: 12, profile: 'security', level: 'high' },
      trend: { keptPerRun: [3, 1, 4], newThisWeek: 5, resolvedThisWeek: 2 },
      undecided: { count: 4 },
      unreviewed: { count: 0 },
      judgedLast7Days: 2,
      noDecisionAfter14Days: { count: 1, of: 3 },
    },
    ...extra,
  }
}

const platformPath = 'GET /v1/projects/example-project'

let fake: ReturnType<typeof fakePlatform>
let mounted: ReturnType<typeof mount> | undefined

async function page() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/projects/:project/summary', name: 'summary', component: SummaryPage }],
  })
  await router.push('/projects/example-project/summary')
  mounted = mount(SummaryPage, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return mounted
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer(platformPath, { body: project() })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('summaryPage', () => {
  it('draws the project\'s summary: its last run, then each line', async () => {
    const wrapper = await page()

    expect(wrapper.text()).toContain('Example project · last run #8 of ccccccc (3h ago, a full result)')
    expect(wrapper.findAll('dt').map(dt => dt.text())).toEqual(['open', 'triage', 'proofs', 'ageing', 'trend'])
    expect(wrapper.findAll('dd').map(dd => dd.text())).toEqual([
      '7: security 5 · code-review 2',
      '4 undecided · 1 true · 1 false · 1 not exploitable · median 47s to decide, last 7 days',
      'none validated: no validator runs on this platform yet',
      'oldest open 12 days (security, high) · no due dates set',
      'kept per run, last 8: 3 1 4 · new this week 5 · resolved this week 2',
    ])
  })

  it('says no run yet for a project that has none', async () => {
    fake.answer(platformPath, { body: project({ summary: { open: { total: 0, byProfile: [] }, triage: { undecided: 0, true: 0, false: 0, notExploitable: 0 }, trend: { keptPerRun: [], newThisWeek: 0, resolvedThisWeek: 0 }, undecided: { count: 4 }, unreviewed: { count: 0 }, judgedLast7Days: 2, noDecisionAfter14Days: { count: 1, of: 3 } } }) })
    const wrapper = await page()

    expect(wrapper.text()).toContain('Example project · no run yet')
  })

  it('draws the project\'s name with the characters a person could not see made visible', async () => {
    fake.answer(platformPath, { body: project({ name: `Example${String.fromCharCode(0x202E)}` }) })
    const wrapper = await page()

    expect(wrapper.text()).toContain('Example<U+202E> · last run #8')
  })

  it('shows the problem as it was sent', async () => {
    fake.answer(platformPath, problem(404, 'project.not-found', 'No such project.'))
    const wrapper = await page()

    expect(wrapper.text()).toContain('The summary did not load: No such project. Reload to try again.')
  })
})
