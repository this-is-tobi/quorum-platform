import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useSession } from '~/composables/useSession'
import { fakePlatform, problem } from '~/test/platform'
import RunPage from './RunPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Run = components['schemas']['RunView']

const range = { kind: 'range', base: 'a'.repeat(40), mergeBase: 'b'.repeat(40), head: 'c'.repeat(40), objectFormat: 'sha1' }
const run: Run = {
  number: 3,
  provenance: 'upload',
  uploadedBy: 'Ada',
  source: range,
  quorumVersion: '0.18.0',
  view: 'full',
  status: 'read',
  profiles: [{ profile: 'security', kept: 2, unreviewed: 1, discarded: 4, votes: 18 }],
  startedAt: '2026-11-30T10:04:05.000Z',
  durationMs: 462000,
  receivedAt: '2026-11-30T10:12:00Z',
  ingestMs: 1500,
  meta: {
    profiles: { security: { research: { parts: 2, listed: 7, panel: 6, capped: 0, saturated: 0 }, stages: { research: 1200, dedup: 5, panel: 2900 } } },
    calls: {},
    incomplete: [],
    leftOut: [],
    flags: [],
    adaptations: [],
  },
}

const path = '/projects/example-project/runs/3'
const platformPath = 'GET /v1/projects/example-project/runs/3'

let fake: ReturnType<typeof fakePlatform>
let mounted: ReturnType<typeof mount> | undefined

async function page(at = path) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/projects/:project/runs/:run', name: 'run', component: RunPage }],
  })
  await router.push(at)
  mounted = mount(RunPage, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { wrapper: mounted, router }
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().config.value = { version: '0.1.0', mode: 'oidc', quorum: { first: '0.18.0', last: '0.19.0' }, cspReportOnly: false }
  fake.answer(platformPath, { body: run })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

describe('runPage', () => {
  it('draws a run: its head, when it ran, each profile with its stages, and the lines that are none', async () => {
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Run #3 · example-project · range aaaaaaa...ccccccc · quorum 0.18.0 · a full result · uploaded by Ada')
    expect(wrapper.text()).toContain('security · started 10:04:05 UTC on 2026-11-30 · took 7m42s · read in 1.5s')
    expect(wrapper.find('ul[aria-label="Profiles"]').text()).toContain('security  research 2 parts · 7 findings listed · panel 18 votes · 2 kept, 4 discarded, 1 unreviewed')
    expect(wrapper.find('ul[aria-label="Profiles"]').text()).toContain('stages: research 1.2s · dedup 0.0s · panel 2.9s')
    expect(wrapper.findAll('dt').map(dt => dt.text())).toEqual(['adapted', 'calls', 'gaps', 'left out', 'flags'])
    expect(wrapper.findAll('dd').map(dd => dd.text())).toEqual(['none', 'none', 'none', 'none', 'none'])
    expect(wrapper.find('a[download]').exists()).toBe(false)
  })

  it('offers the download of a run that was stored and not read', async () => {
    fake.answer(platformPath, { body: { number: 3, provenance: 'upload', uploadedBy: 'Ada', quorumVersion: '9.0.0', status: 'stored-unread', profiles: [], receivedAt: '2026-11-30T10:12:00Z' } })
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Run #3 · stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.19.0. It is read once the platform is updated.')
    const link = wrapper.find('a[download]')
    expect(link.text()).toBe('Download the result')
    expect(link.attributes('href')).toBe('/v1/projects/example-project/runs/3/result')
  })

  it('says why a run was refused when it was read, with the title of its problem', async () => {
    fake.answer(platformPath, { body: { number: 3, provenance: 'upload', uploadedBy: 'Ada', quorumVersion: '9.0.0', status: 'refused', profiles: [], receivedAt: '2026-11-30T10:12:00Z', refusal: { code: 'upload.judged', title: 'A judgment\'s result measures the panel, not the code: upload a review\'s result.' } } })
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Run #3 · refused when read: A judgment\'s result measures the panel, not the code: upload a review\'s result.')
    expect(wrapper.find('a[download]').exists()).toBe(false)
  })

  it('draws a name and a refusal with the characters a person could not see made visible', async () => {
    fake.answer(platformPath, { body: { ...run, uploadedBy: `Ada${String.fromCharCode(0x202E)}` } })
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toMatch(/uploaded by Ada<U\+202E>$/)
  })

  it('shows the problem of a run that is not there as it was sent, and draws no run', async () => {
    fake.answer(platformPath, problem(404, 'run.not-found', 'No such run.'))
    const { wrapper } = await page()

    expect(wrapper.text()).toContain('The run did not load: No such run. Reload to try again.')
    expect(wrapper.find('h1').exists()).toBe(false)
  })
})
