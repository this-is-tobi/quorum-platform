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

const zone = process.env.TZ
const range = { kind: 'range', base: 'a'.repeat(40), mergeBase: 'b'.repeat(40), head: 'c'.repeat(40), objectFormat: 'sha1' }
const run: Run = {
  number: 3,
  provenance: 'upload',
  uploadedBy: 'Ada',
  source: range,
  quorumVersion: '0.18.0',
  view: 'full',
  status: 'read',
  profiles: [
    { profile: 'security', kept: 2, unreviewed: 1, discarded: 4, votes: 18 },
    { profile: 'code-review', kept: 1, unreviewed: 0, discarded: 0, votes: 1 },
  ],
  startedAt: '2026-11-30T10:04:05.000Z',
  durationMs: 462000,
  receivedAt: '2026-11-30T10:12:00Z',
  ingestMs: 1500,
  files: { whole: 38, part: 2, excluded: 1, unreviewed: 0, gap: 0 },
  meta: {
    profiles: {
      security: {
        research: { parts: 2, listed: 7, panel: 6, capped: 0, saturated: 0 },
        stages: { research: 1200, dedup: 5, panel: 2900 },
        coverage: [{ file: 'src/io/legacy.ts', status: 'partial', reason: 'token-cap' }, { file: 'docs/notes.md', status: 'excluded', reason: 'skipped' }],
      },
      'code-review': { research: { parts: 1, listed: 1, panel: 1, capped: 0, saturated: 0 }, stages: { research: 1200, dedup: 5, panel: 2900 }, recovery: { parts: 1, pieces: 3, saturated: 0, unreadHunks: 2 } },
    },
    usage: { inputTokens: 412000, outputTokens: 61000 },
    calls: { local: { model: 'm', served: [], vote: { calls: 4, failed: {}, stopped: 0, retried: 1 } } },
    incomplete: [],
    leftOut: [{ file: 'docs/notes.md', reason: 'skipped', rule: 'lockfile' }],
    flags: [],
    adaptations: [],
  },
}

const stored: Run = { number: 3, provenance: 'upload', uploadedBy: 'Ada', quorumVersion: '9.0.0', status: 'stored-unread', unread: { version: '9.0.0', newer: true }, profiles: [], receivedAt: '2026-11-30T10:12:00Z' }

const path = '/projects/example-project/runs/3'
const platformPath = 'GET /v1/projects/example-project/runs/3'

let fake: ReturnType<typeof fakePlatform>
let mounted: ReturnType<typeof mount> | undefined

async function page(at = path) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects/:project/runs/:run', name: 'run', component: RunPage },
      { path: '/projects/:project/runs', name: 'runs', component: { render: () => null } },
      { path: '/projects/:project/findings', name: 'queue', component: { render: () => null } },
    ],
  })
  await router.push(at)
  mounted = mount(RunPage, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { wrapper: mounted, router }
}

const card = (wrapper: ReturnType<typeof mount>, title: string) => wrapper.findAll('section[aria-labelledby]').find(section => section.find('h2').text() === title)

beforeEach(() => {
  process.env.TZ = 'America/New_York'
  fake = fakePlatform()
  platform.current = fake.fetch
  useSession().reset()
  useSession().config.value = { version: '0.1.0', mode: 'oidc', quorum: { first: '0.18.0', last: '0.22.0' }, cspReportOnly: false, roles: [] }
  fake.answer(platformPath, { body: run })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
  if (zone === undefined) {
    delete process.env.TZ
  } else {
    process.env.TZ = zone
  }
})

describe('runPage', () => {
  it('draws a run: its title, what it is, when it ran in the browser\'s zone, and the actions', async () => {
    const { wrapper } = await page()
    const header = wrapper.find('header')

    expect(wrapper.find('h1').text()).toBe('Run #3')
    expect(header.findAll('p').map(line => line.text())).toEqual([
      'range aaaaaaa...ccccccc · quorum 0.18.0 · a full result · uploaded by Ada',
      'security, code-review · started 05:04:05 on 2026-11-30 · took 7m42s · read in 1.5s',
    ])
    expect(header.findAll('a').map(link => [link.text(), link.attributes('href')])).toEqual([
      ['Open its findings', '/projects/example-project/findings?q=status:all+judgement:all+run:3'],
      ['Download the result', '/v1/projects/example-project/runs/3/result'],
    ])
    expect(header.find('a[download]').exists()).toBe(true)
  })

  it('draws the profiles as a table, the stages and what recovery did under the row they belong to', async () => {
    const { wrapper } = await page()
    const profiles = card(wrapper, 'Profiles')!
    const rows = profiles.findAll('tbody tr')

    expect(profiles.find('table').classes()).toContain('qp-stack')
    expect(profiles.findAll('thead th').map(cell => cell.text())).toEqual(['Profile', 'Research', 'Panel', 'Kept', 'Discarded', 'Unreviewed'])
    expect(rows.map(row => row.text())).toEqual([
      'security2 parts · 7 listed18 votes241',
      'stages: research 1.2s · dedup 0.0s · panel 2.9s',
      'code-review1 part · 1 listed1 vote100',
      'stages: research 1.2s · dedup 0.0s · panel 2.9srecovered: 1 part split into 3 pieces, 2 hunks unread',
    ])
    expect(rows[0]!.find('th').attributes('scope')).toBe('row')
  })

  it('draws the coverage: its line, one bar in the count ramp, and each file not reviewed whole with quorum\'s words', async () => {
    const { wrapper } = await page()
    const coverage = card(wrapper, 'Coverage')!

    expect(coverage.find('p').text()).toBe('41 files: 38 reviewed whole · 2 in part · 1 left')
    const pieces = coverage.findAll('svg rect')
    expect(pieces.map(piece => [piece.classes()[1], piece.attributes('x'), piece.attributes('width')])).toEqual([
      ['qp-m-ramp-3', '0%', '92.683%'],
      ['qp-m-ramp-2', '92.683%', '4.878%'],
      ['qp-m-ramp-1', '97.561%', '2.439%'],
    ])
    expect(coverage.find('[aria-hidden="true"]').exists()).toBe(true)
    expect(coverage.findAll('li').map(file => file.text())).toEqual([
      'src/io/legacy.ts reviewed in part (the review\'s token cap stopped part of the profile\'s work) · security',
      'docs/notes.md excluded (a path review skipped the file (a lockfile)) · security',
    ])
  })

  it('draws the other cards in order, each line of a card labelled when the card holds more than one, and none for what the result does not hold', async () => {
    const { wrapper } = await page()
    const titles = wrapper.findAll('h2').map(title => title.text())

    expect(titles).toEqual(['Profiles', 'Coverage', 'Gaps', 'Adapted', 'Tokens and calls', 'Left out', 'Flags'])
    expect(card(wrapper, 'Gaps')!.find('li').text()).toBe('none')
    expect(card(wrapper, 'Gaps')!.find('dl').exists()).toBe(false)
    expect(card(wrapper, 'Tokens and calls')!.findAll('dt').map(label => label.text())).toEqual(['tokens', 'calls'])
    expect(card(wrapper, 'Tokens and calls')!.findAll('dd').map(line => line.text())).toEqual(['412,000 in · 61,000 out', 'local: 4 calls, 0 failed, 1 retried'])
  })

  it('says a public view\'s tokens and calls are withheld, and its research', async () => {
    fake.answer(platformPath, { body: { ...run, view: 'public', meta: { ...run.meta, view: 'public' } } })
    const { wrapper } = await page()

    expect(card(wrapper, 'Tokens and calls')!.findAll('dd').map(line => line.text())).toEqual(['withheld from a public view', 'withheld from a public view'])
    expect(card(wrapper, 'Profiles')!.find('tbody tr').text()).toContain('withheldwithheld')
    expect(wrapper.find('header p').text()).toContain('a public view')
  })

  it('draws a run stored and not read with a warning, its words and the download, and no card', async () => {
    fake.answer(platformPath, { body: stored })
    const { wrapper } = await page()
    const alert = wrapper.find('[role="alert"]')

    expect(wrapper.find('h1').text()).toBe('Run #3')
    expect(alert.text()).toContain('Run #3 · stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.22.x. It is read once the platform is updated.')
    expect(alert.find('svg').classes()).toContain('lucide-clock')
    expect(alert.find('a[download]').attributes('href')).toBe('/v1/projects/example-project/runs/3/result')
    expect(alert.find('a[download]').text()).toBe('Download the result')
    expect(wrapper.findAll('h2')).toEqual([])
    expect(wrapper.find('header a').exists()).toBe(false)
  })

  it('says a stored run\'s release is one the platform does not hold when the platform says it is not newer', async () => {
    fake.answer(platformPath, { body: { ...stored, quorumVersion: '0.19.0-rc.1', unread: { version: '0.19.0-rc.1', newer: false } } })
    const { wrapper } = await page()

    expect(wrapper.find('[role="alert"]').text()).toContain('quorum 0.19.0-rc.1 is a release this platform does not hold')
  })

  it('says why a run was refused when it was read, with the title of its problem, in a critical alert', async () => {
    fake.answer(platformPath, { body: { ...stored, status: 'refused', unread: undefined, refusal: { code: 'upload.judged', title: 'A judgment\'s result measures the panel, not the code: upload a review\'s result.' } } })
    const { wrapper } = await page()
    const alert = wrapper.find('[role="alert"]')

    expect(alert.text()).toBe('Run #3 · refused when read: A judgment\'s result measures the panel, not the code: upload a review\'s result.')
    expect(alert.find('svg').classes()).toContain('lucide-octagon-x')
    expect(wrapper.find('a[download]').exists()).toBe(false)
  })

  it('leads back to the runs of the project, on a line that says which run this is', async () => {
    const { wrapper } = await page()

    const back = wrapper.findAll('a').find(link => link.text() === 'Runs')!
    expect(back.attributes('href')).toBe('/projects/example-project/runs')
    expect(wrapper.get('[data-here]').text()).toBe('#3')
    expect(back.element.compareDocumentPosition(wrapper.get('h1').element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('draws a name with the characters a person could not see made visible', async () => {
    fake.answer(platformPath, { body: { ...run, uploadedBy: `Ada${String.fromCharCode(0x202E)}` } })
    const { wrapper } = await page()

    expect(wrapper.find('header p').text()).toMatch(/uploaded by Ada<U\+202E>$/)
  })

  it('reads a CI run\'s claims in the place of who uploaded it, with its links and its note', async () => {
    const claims = { forge: 'github', host: 'github.com', repository: 'example/project', repositoryId: 74, workflow: '.github/workflows/quorum.yml', ref: 'refs/heads/main', event: 'push', commit: '1f3a9c2b7e4d0a5c6b8f9e1d2c3b4a5968778695', runId: 1234, runAttempt: 1 }
    fake.answer(platformPath, { body: { ...run, provenance: 'ci', uploadedBy: '', claims } })
    const { wrapper } = await page()
    const header = wrapper.find('header')

    expect(header.findAll('p').map(line => line.text())).toEqual([
      'range aaaaaaa...ccccccc · quorum 0.18.0 · a full result',
      'from CI on github.com: example/project · quorum.yml · push to main · commit 1f3a9c2 · run 1234 attempt 1',
      'What CI says it ran: the platform checked which job submitted, not what it ran.',
      'security, code-review · started 05:04:05 on 2026-11-30 · took 7m42s · read in 1.5s',
    ])
    const links = header.findAll('a[rel~="noopener"]')
    expect(links.map(link => [link.text(), link.attributes('href')])).toEqual([
      ['example/project', 'https://github.com/example/project'],
      ['commit 1f3a9c2', 'https://github.com/example/project/commit/1f3a9c2b7e4d0a5c6b8f9e1d2c3b4a5968778695'],
      ['run 1234 attempt 1', 'https://github.com/example/project/actions/runs/1234/attempts/1'],
    ])
    for (const link of links) {
      expect(link.attributes('rel')).toBe('noopener noreferrer')
      expect(link.attributes('referrerpolicy')).toBe('no-referrer')
    }
    expect(header.text()).not.toContain('uploaded')
  })

  it.each([
    ['stored and not read', stored],
    ['refused when it was read', { ...stored, status: 'refused', unread: undefined, refusal: { code: 'upload.judged', title: 'A judgment\'s result measures the panel, not the code: upload a review\'s result.' } }],
  ] as const)('says which job sent a CI run that was %s, as the run\'s page does of one that was read', async (_status, held) => {
    const claims = { forge: 'github', host: 'github.com', repository: 'example/project', repositoryId: 74, workflow: '.github/workflows/quorum.yml', ref: 'refs/heads/main', event: 'push', commit: '1f3a9c2b7e4d0a5c6b8f9e1d2c3b4a5968778695', runId: 1234, runAttempt: 1 }
    fake.answer(platformPath, { body: { ...held, provenance: 'ci', uploadedBy: '', claims } })
    const { wrapper } = await page()
    const header = wrapper.find('header')

    expect(header.find('[data-slot="run-provenance"]').exists()).toBe(true)
    expect(header.findAll('p').map(line => line.text())).toEqual([
      'from CI on github.com: example/project · quorum.yml · push to main · commit 1f3a9c2 · run 1234 attempt 1',
      'What CI says it ran: the platform checked which job submitted, not what it ran.',
    ])
    expect(header.findAll('a[rel~="noopener"]').map(link => link.attributes('href'))).toContain('https://github.com/example/project/actions/runs/1234/attempts/1')
  })

  it('draws a CI run\'s words as text and links nothing a claim made up', async () => {
    const hostile = `<img src=x onerror=alert(1)>${String.fromCharCode(0x202E)}`
    const claims = { forge: 'github', host: 'github.com', repository: 'example/project', repositoryId: 74, workflow: `.github/workflows/${hostile}.yml`, ref: `refs/heads/${hostile}`, event: 'push', commit: 'e'.repeat(40), runId: 9, runAttempt: 2, actor: hostile }
    fake.answer(platformPath, { body: { ...run, provenance: 'ci', uploadedBy: '', claims: { ...claims, host: 'localhost:18080' } } })
    const { wrapper } = await page()

    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.find('header').text()).toContain('from CI on localhost:18080: example/project · <img src=x onerror=alert(1)><U+202E>.yml · push to <img src=x onerror=alert(1)><U+202E> · commit eeeeeee · run 9 attempt 2')
    expect(wrapper.find('header').findAll('a[rel~="noopener"]')).toHaveLength(0)
  })

  it('says there is no such run, and leads back to the runs', async () => {
    fake.answer(platformPath, problem(404, 'run.not-found', 'No such run.'))
    const { wrapper } = await page()

    expect(wrapper.text()).toContain('No such run.')
    expect(wrapper.find('h1').exists()).toBe(false)
    const back = wrapper.find('a')
    expect(back.text()).toBe('Back to the runs')
    expect(back.attributes('href')).toBe('/projects/example-project/runs')
  })

  it('shows any other problem as it was sent, and reads the run again on Reload', async () => {
    fake.answer(platformPath, problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const { wrapper } = await page()

    expect(wrapper.find('[role="alert"]').text()).toContain('The run did not load: Something went wrong on the platform\'s side. Reload to try again.')

    fake.answer(platformPath, { body: run })
    await wrapper.find('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(wrapper.find('h1').text()).toBe('Run #3')
  })

  describe('reused for another run', () => {
    it('forgets the run it drew while the next one is read, and draws the one asked last whatever order the answers come in', async () => {
      let release = () => {}
      const held = new Promise<void>((resolve) => {
        release = resolve
      })
      const answer = (number: number) => new Response(JSON.stringify({ ...run, number }), { headers: { 'content-type': 'application/json' } })
      platform.current = async (request) => {
        const asked = new URL(request.url).pathname.split('/').at(-1)
        if (asked === '4') {
          await held
          return answer(4)
        }
        return asked === '5' ? answer(5) : answer(3)
      }
      const { wrapper, router } = await page()
      expect(wrapper.find('h1').text()).toBe('Run #3')

      await router.push('/projects/example-project/runs/4')
      await flushPromises()
      expect(wrapper.find('h1').exists()).toBe(false)

      await router.push('/projects/example-project/runs/5')
      await flushPromises()
      expect(wrapper.find('h1').text()).toBe('Run #5')

      release()
      await flushPromises()

      expect(wrapper.find('h1').text()).toBe('Run #5')
      expect(wrapper.find('header a[download]').attributes('href')).toBe('/v1/projects/example-project/runs/5/result')
    })

    it('forgets a run\'s failure for the next run', async () => {
      fake.answer('GET /v1/projects/example-project/runs/4', problem(404, 'run.not-found', 'No such run.'))
      const { wrapper, router } = await page('/projects/example-project/runs/4')
      expect(wrapper.text()).toContain('No such run.')

      await router.push('/projects/example-project/runs/3')
      await flushPromises()

      expect(wrapper.text()).not.toContain('No such run.')
      expect(wrapper.find('h1').text()).toBe('Run #3')
    })
  })
})
