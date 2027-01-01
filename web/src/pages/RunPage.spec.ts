import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import RunMark from '~/components/marks/RunMark.vue'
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

const stored: Run = { number: 3, provenance: 'upload', uploadedBy: 'Ada', quorumVersion: '9.0.0', status: 'stored-unread', unread: { version: '9.0.0', newer: true, notReleased: false }, profiles: [], receivedAt: '2026-11-30T10:12:00Z' }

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

type Wrapper = ReturnType<typeof mount>
// A part of the page, by its heading.
const part = (wrapper: Wrapper, title: string) => wrapper.findAll('section[aria-labelledby]').find(section => section.find('h2').text() === title)
const parts = (wrapper: Wrapper) => wrapper.findAll('h2').map(title => title.text())
// The three boxes a result goes through, each as the lines it holds.
const boxes = (wrapper: Wrapper) => wrapper.findAll('ol[role="list"] > li')
const lines = (box: ReturnType<typeof boxes>[number]) => box.findAll('p').map(line => line.text().replace(/\s+/g, ' '))
const facts = (wrapper: Wrapper, title: string) => Object.fromEntries(part(wrapper, title)!.findAll('dt').map((term, at) => [term.text(), part(wrapper, title)!.findAll('dd')[at]!.findAll('li').map(item => item.findAll('[data-shown-text]').map(line => line.text()).join(' | '))]))
const actions = (wrapper: Wrapper) => wrapper.findAll('header [data-slot="button"]').map(button => [button.text(), button.attributes('href'), button.attributes('data-variant') ?? 'primary'])
const profile = (extra: object = {}) => ({ profile: 'security', kept: 2, unreviewed: 0, discarded: 0, votes: 3, ...extra })
const claims = { forge: 'github', host: 'github.com', repository: 'example/project', repositoryId: 74, workflow: '.github/workflows/quorum.yml', ref: 'refs/heads/main', event: 'push', commit: '1f3a9c2b7e4d0a5c6b8f9e1d2c3b4a5968778695', runId: 1234, runAttempt: 1 }
const note = 'What CI says it ran: the platform checked which job submitted, not what it ran.'
const refused: Run = { ...stored, status: 'refused', unread: undefined, refusal: { code: 'upload.judged', title: 'A judgment\'s result measures the panel, not the code: upload a review\'s result.' } }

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
  it('titles a read run by what it kept, says under it what it took and left, and offers its findings and its bytes', async () => {
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Run #3 kept 3 findings')
    expect(wrapper.find('header p').text()).toBe('It took 7m42s, the panel cast 19 votes, and 2 files were not reviewed whole.')
    expect(actions(wrapper)).toEqual([
      ['Findings of this run', '/projects/example-project/findings?q=status:all+judgement:all+run:3', 'primary'],
      ['Download', '/v1/projects/example-project/runs/3/result', 'outline'],
    ])
    expect(wrapper.find('header a[download]').text()).toBe('Download')
  })

  it('draws the three boxes a result goes through, in that order, each joined to the one before it by a drawn line', async () => {
    const { wrapper } = await page()
    const drawn = boxes(wrapper)

    expect(drawn).toHaveLength(3)
    expect(lines(drawn[0]!)).toEqual(['Uploaded by Ada'])
    expect(lines(drawn[1]!)).toEqual([expect.stringMatching(/^Stored (\d|yesterday|just)/), 'quorum 0.18.0, a full result', 'range aaaaaaa...ccccccc'])
    expect(drawn[1]!.find('time').attributes('datetime')).toBe('2026-11-30T10:12:00.000Z')
    expect(drawn[1]!.findAll('.font-mono').map(line => line.text())).toEqual(['range aaaaaaa...ccccccc'])
    expect(lines(drawn[2]!)).toEqual(['Read whole', 'in 1.5s'])
    expect(drawn.map(box => box.findComponent(RunMark).exists() && box.findComponent(RunMark).props('state'))).toEqual([false, 'whole', 'whole'])
    // A line to each box from the one before it, drawn and not said.
    expect(drawn.map(box => box.find('[data-joint]').exists())).toEqual([false, true, true])
    expect(drawn[1]!.find('[data-joint]').attributes('aria-hidden')).toBe('true')
    expect(drawn[1]!.find('[data-joint]').text()).toBe('')
    expect(wrapper.text()).not.toContain(note)
  })

  it('says a run read with gaps, with its mark', async () => {
    const gap = { profile: 'security', reason: 'token-cap', file: 'src/a.ts' }
    fake.answer(platformPath, { body: { ...run, meta: { ...run.meta, incomplete: [gap, gap, gap] } } })
    const { wrapper } = await page()
    const state = boxes(wrapper)[2]!

    expect(lines(state)).toEqual(['Read, with 3 gaps', 'in 1.5s', 'a gap is work the review could not finish'])
    expect(state.findComponent(RunMark).props('state')).toBe('gaps')
  })

  it('draws the profiles as a table, the stages and what recovery did under the row they belong to', async () => {
    const { wrapper } = await page()
    const profiles = part(wrapper, 'What each profile found')!
    const rows = profiles.findAll('tbody tr')

    expect(profiles.find('table').classes()).toContain('qp-stack-wide')
    expect(profiles.findAll('thead th').map(cell => cell.text())).toEqual(['Profile', 'Research', 'Panel', 'Kept', 'Discarded', 'Unreviewed'])
    expect(rows.map(row => row.text())).toEqual([
      'security2 parts · 7 listed18 votes241',
      'stages: research 1.2s · dedup 0.0s · panel 2.9s',
      'code-review1 part · 1 listed1 vote100',
      'stages: research 1.2s · dedup 0.0s · panel 2.9srecovered: 1 part split into 3 pieces, 2 hunks unread',
    ])
    expect(rows[0]!.find('th').attributes('scope')).toBe('row')
    expect(rows[0]!.findAll('td').map(cell => cell.attributes('data-label'))).toEqual(['Research', 'Panel', 'Kept', 'Discarded', 'Unreviewed'])
    expect(rows[1]!.attributes('data-continued')).toBeDefined()
    expect(rows[1]!.find('td').attributes('colspan')).toBe('6')
  })

  const keptCells = async (...counts: number[]) => {
    fake.answer(platformPath, { body: { ...run, profiles: counts.map((kept, at) => profile({ profile: `p${at}`, kept })) } })
    return part((await page()).wrapper, 'What each profile found')!.findAll('td[data-label="Kept"]')
  }
  const seatsIn = (cells: Awaited<ReturnType<typeof keptCells>>) => cells.map(cell => cell.findAll('[data-seat]').length)
  const barsIn = (cells: Awaited<ReturnType<typeof keptCells>>) => cells.map(cell => cell.findAll('[data-bar]').length)

  it('seats the kept findings of every profile while none of the run kept more than 14, all alike, the figure beside', async () => {
    const kept = await keptCells(14, 3, 0)

    expect(kept.map(cell => cell.text())).toEqual(['14', '3', '0'])
    expect(seatsIn(kept)).toEqual([14, 3, 0])
    expect(barsIn(kept)).toEqual([0, 0, 0])
    // None is new: each seat is the outline of one seen before.
    expect(kept[0]!.findAll('[data-seat]').every(seat => seat.classes().includes('qp-run-seen') && !seat.classes().includes('qp-run-new'))).toBe(true)
    // The seats are drawn: the figure is what is read.
    expect(kept[0]!.get('[data-seat]').element.closest('[aria-hidden="true"]')).not.toBeNull()
    expect(kept[2]!.find('[aria-hidden="true"]').exists()).toBe(false)
  })

  // Beside seats, a bar would read as the smaller of the two whatever it stands for.
  it('draws the kept findings of every profile as a bar on one scale once one of the run kept more than 14', async () => {
    const kept = await keptCells(14, 15, 0, 1204)

    expect(kept.map(cell => cell.text())).toEqual(['14', '15', '0', '1,204'])
    expect(seatsIn(kept)).toEqual([0, 0, 0, 0])
    expect(barsIn(kept)).toEqual([1, 1, 0, 1])
    // A bar is as long as its share of the most that a profile kept.
    expect(kept[3]!.get('[data-bar]').attributes('style')).toBe('width: 100%;')
    expect(kept[1]!.get('[data-bar]').attributes('style')).toMatch(/^width: 1\.2\d*%;$/)
    expect(kept[0]!.get('[data-bar]').attributes('style')).toMatch(/^width: 1\.16\d*%;$/)
    expect(kept[1]!.get('[data-bar]').element.closest('[aria-hidden="true"]')).not.toBeNull()
    expect(kept[2]!.find('[aria-hidden="true"]').exists()).toBe(false)
  })

  it('gives a row with no line under it room above and under its name, which may take several lines', async () => {
    fake.answer(platformPath, { body: { ...run, profiles: [profile({ profile: 'a-profile-with-no-stages' })] } })
    const only = part((await page()).wrapper, 'What each profile found')!.get('tbody tr')

    expect(only.classes()).toContain('h-(--qp-row)')
    expect(only.classes()).toContain('*:py-2')
  })

  it('draws the coverage: its line, a bar of three pieces, their key, and each file not reviewed whole with quorum\'s words', async () => {
    const { wrapper } = await page()
    const coverage = part(wrapper, 'What it covered')!

    expect(coverage.find('p').text()).toBe('41 files: 38 reviewed whole · 2 in part · 1 left')
    const bar = coverage.get('.qp-state-bar')
    expect(bar.attributes('aria-hidden')).toBe('true')
    expect(bar.findAll('span').map(piece => [piece.classes().join(' '), piece.attributes('style')])).toEqual([
      ['qp-sw qp-sw-whole', 'flex-grow: 38;'],
      ['qp-sw qp-sw-part', 'flex-grow: 2;'],
      ['qp-sw qp-sw-left', 'flex-grow: 1;'],
    ])
    expect(coverage.findAll('.qp-legend li').map(entry => [entry.text(), entry.get('.qp-sw').classes()[1]])).toEqual([['reviewed whole', 'qp-sw-whole'], ['in part', 'qp-sw-part'], ['not reviewed', 'qp-sw-left']])
    // The sheet's own room is under the legend when no file is listed, and the list brings its own.
    expect(coverage.get('.qp-legend').classes()).toContain('mb-0!')
    expect(coverage.findAll('ul:not(.qp-legend) li').map(file => file.text())).toEqual([
      'src/io/legacy.ts reviewed in part (the review\'s token cap stopped part of the profile\'s work) · security',
      'docs/notes.md excluded (a path review skipped the file (a lockfile)) · security',
    ])
  })

  it('draws no piece of the bar for a share of nothing, and no bar, key or list for a run that covered no file', async () => {
    fake.answer(platformPath, { body: { ...run, files: { whole: 3, part: 0, excluded: 0, unreviewed: 0, gap: 0 }, meta: { ...run.meta, profiles: {} } } })
    const { wrapper } = await page()

    expect(part(wrapper, 'What it covered')!.findAll('.qp-state-bar span').map(piece => piece.classes()[1])).toEqual(['qp-sw-whole'])
    expect(part(wrapper, 'What it covered')!.find('ul:not(.qp-legend)').exists()).toBe(false)

    wrapper.unmount()
    mounted = undefined
    fake.answer(platformPath, { body: { ...run, files: { whole: 0, part: 0, excluded: 0, unreviewed: 0, gap: 0 }, meta: { ...run.meta, profiles: {} } } })
    const none = part((await page()).wrapper, 'What it covered')!

    expect(none.find('p').text()).toBe('none')
    expect(none.find('.qp-state-bar').exists()).toBe(false)
    expect(none.find('ul').exists()).toBe(false)
  })

  it('lists what it met and what it took, each a term and what it holds, after the other parts', async () => {
    const { wrapper } = await page()

    expect(parts(wrapper)).toEqual(['What each profile found', 'What it covered', 'What it met', 'What it took'])
    expect(facts(wrapper, 'What it met')).toEqual({
      Gaps: ['none'],
      'Left out': ['docs/notes.md | : a path review skipped the file (a lockfile)'],
      Flags: ['none'],
    })
    expect(facts(wrapper, 'What it took')).toEqual({
      Time: ['started 05:04:05 on 2026-11-30 · took 7m42s'],
      Tokens: ['412,000 in · 61,000 out'],
      Calls: ['local: 4 calls, 0 failed, 1 retried'],
      Adapted: ['none'],
    })
  })

  it('says a public view\'s tokens and calls are withheld, and its research, and no votes', async () => {
    fake.answer(platformPath, { body: { ...run, view: 'public', meta: { ...run.meta, view: 'public' } } })
    const { wrapper } = await page()

    expect(facts(wrapper, 'What it took')).toMatchObject({ Tokens: ['withheld from a public view'], Calls: ['withheld from a public view'] })
    expect(part(wrapper, 'What each profile found')!.find('tbody tr').text()).toContain('withheldwithheld')
    expect(wrapper.find('header p').text()).toBe('It took 7m42s, and 2 files were not reviewed whole.')
    expect(lines(boxes(wrapper)[1]!)).toContain('quorum 0.18.0, a public view')
  })

  it('draws no part that would be empty: no profile, no line under the title and no fact', async () => {
    const bare: Run = { number: 3, provenance: 'runner', uploadedBy: '', quorumVersion: '0.18.0', view: 'full', status: 'read', profiles: [], receivedAt: '2026-11-30T10:12:00Z' }
    fake.answer(platformPath, { body: bare })
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Run #3 kept no finding')
    expect(wrapper.find('header p').exists()).toBe(false)
    expect(parts(wrapper)).toEqual([])
    expect(lines(boxes(wrapper)[0]!)).toEqual(['Run by a runner'])
    expect(lines(boxes(wrapper)[2]!)).toEqual(['Read whole'])
  })

  it('draws a run stored and not read: why under its title, what waits in the boxes, and the download alone', async () => {
    fake.answer(platformPath, { body: stored })
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Run #3 is stored, not read')
    expect(wrapper.find('header p').text()).toBe('quorum 9.0.0 is newer than this platform, which reads 0.18.0–0.22.x. It is read once the platform is updated.')
    expect(lines(boxes(wrapper)[1]!).slice(1)).toEqual(['quorum 9.0.0', 'every byte is kept, and can be downloaded'])
    expect(lines(boxes(wrapper)[2]!)).toEqual(['Not read yet', 'it waits for an update of the platform'])
    expect(boxes(wrapper)[2]!.findComponent(RunMark).props('state')).toBe('unread')
    expect(actions(wrapper)).toEqual([['Download', '/v1/projects/example-project/runs/3/result', 'outline']])
    expect(wrapper.find('header a[download]').exists()).toBe(true)
    expect(parts(wrapper)).toEqual([])
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('says a stored run\'s release is one the platform does not hold when the platform says it is not newer', async () => {
    fake.answer(platformPath, { body: { ...stored, quorumVersion: '0.19.5', unread: { version: '0.19.5', newer: false, notReleased: false } } })
    const { wrapper } = await page()

    expect(wrapper.find('header p').text()).toContain('quorum 0.19.5 is a release this platform does not hold')
  })

  it('says a stored pre-release stays unread, and promises no update', async () => {
    fake.answer(platformPath, { body: { ...stored, quorumVersion: '9.0.0-rc.1', unread: { version: '9.0.0-rc.1', newer: false, notReleased: true } } })
    const { wrapper } = await page()

    expect(wrapper.find('header p').text()).toBe('quorum 9.0.0-rc.1 is not a release, and this platform reads releases only. The result is kept as it is: review again with a release to see its findings.')
    expect(lines(boxes(wrapper)[2]!)).toEqual(['Not read', 'this platform reads releases only'])
    expect(wrapper.text()).not.toContain('platform is updated')
    expect(wrapper.text()).not.toContain('update of the platform')
  })

  it('draws a run refused when it was read: counted nowhere, the reason in the third box, and no action', async () => {
    fake.answer(platformPath, { body: refused })
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Run #3 was refused when read')
    expect(wrapper.find('header p').text()).toBe('Its findings are in no list and no count.')
    expect(lines(boxes(wrapper)[2]!)).toEqual(['Refused when read', 'A judgment\'s result measures the panel, not the code: upload a review\'s result.'])
    expect(boxes(wrapper)[2]!.findComponent(RunMark).props('state')).toBe('refused')
    expect(actions(wrapper)).toEqual([])
    expect(wrapper.find('a[download]').exists()).toBe(false)
    expect(parts(wrapper)).toEqual([])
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

    expect(lines(boxes(wrapper)[0]!)).toEqual(['Uploaded by Ada<U+202E>'])
  })

  it('reads a CI run\'s claims in the first box, with its links, and says under the boxes what the platform checked', async () => {
    fake.answer(platformPath, { body: { ...run, provenance: 'ci', uploadedBy: '', claims } })
    const { wrapper } = await page()
    const sent = boxes(wrapper)[0]!

    expect(lines(sent)).toEqual([
      'Sent by CI',
      'example/project, quorum.yml',
      'push to main, commit 1f3a9c2',
      'run 1234 attempt 1 on github.com',
    ])
    const links = sent.findAll('a[rel~="noopener"]')
    expect(links.map(link => [link.text(), link.attributes('href')])).toEqual([
      ['example/project', 'https://github.com/example/project'],
      ['commit 1f3a9c2', 'https://github.com/example/project/commit/1f3a9c2b7e4d0a5c6b8f9e1d2c3b4a5968778695'],
      ['run 1234 attempt 1', 'https://github.com/example/project/actions/runs/1234/attempts/1'],
    ])
    for (const link of links) {
      expect(link.attributes('rel')).toBe('noopener noreferrer')
      expect(link.attributes('referrerpolicy')).toBe('no-referrer')
    }
    expect(wrapper.find('ol[role="list"] + p').text()).toBe(note)
    expect(wrapper.text()).not.toContain('Uploaded')
  })

  it('says who uploaded a run that carries what CI claims, and draws no claim, no link and no note of it', async () => {
    fake.answer(platformPath, { body: { ...run, claims } })
    const { wrapper } = await page()

    expect(lines(boxes(wrapper)[0]!)).toEqual(['Uploaded by Ada'])
    expect(wrapper.find('[data-slot="run-provenance"]').exists()).toBe(false)
    expect(wrapper.findAll('a[rel~="noopener"]')).toHaveLength(0)
    expect(wrapper.text()).not.toContain(note)
  })

  it('says a run CI sent with no claims was sent by CI, with no line and no note', async () => {
    fake.answer(platformPath, { body: { ...run, provenance: 'ci', uploadedBy: '' } })
    const { wrapper } = await page()

    expect(lines(boxes(wrapper)[0]!)).toEqual(['Sent by CI'])
    expect(wrapper.text()).not.toContain(note)
  })

  it.each([
    ['stored and not read', stored],
    ['refused when it was read', refused],
  ] as const)('says which job sent a CI run that was %s, as the run\'s page does of one that was read', async (_status, held) => {
    fake.answer(platformPath, { body: { ...held, provenance: 'ci', uploadedBy: '', claims } })
    const { wrapper } = await page()

    expect(boxes(wrapper)[0]!.find('[data-slot="run-provenance"]').exists()).toBe(true)
    expect(lines(boxes(wrapper)[0]!)[1]).toBe('example/project, quorum.yml')
    expect(boxes(wrapper)[0]!.findAll('a[rel~="noopener"]').map(link => link.attributes('href'))).toContain('https://github.com/example/project/actions/runs/1234/attempts/1')
    expect(wrapper.text()).toContain(note)
  })

  it('draws a CI run\'s words as text and links nothing a claim made up', async () => {
    const hostile = `<img src=x onerror=alert(1)>${String.fromCharCode(0x202E)}`
    const held = { ...claims, workflow: `.github/workflows/${hostile}.yml`, ref: `refs/heads/${hostile}`, commit: 'e'.repeat(40), runId: 9, runAttempt: 2, actor: hostile, host: 'localhost:18080' }
    fake.answer(platformPath, { body: { ...run, provenance: 'ci', uploadedBy: '', claims: held } })
    const { wrapper } = await page()

    expect(wrapper.find('img').exists()).toBe(false)
    expect(lines(boxes(wrapper)[0]!)).toEqual([
      'Sent by CI',
      'example/project, <img src=x onerror=alert(1)><U+202E>.yml',
      'push to <img src=x onerror=alert(1)><U+202E>, commit eeeeeee',
      'run 9 attempt 2 on localhost:18080',
    ])
    expect(wrapper.findAll('a[rel~="noopener"]')).toHaveLength(0)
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

    expect(wrapper.find('h1').text()).toBe('Run #3 kept 3 findings')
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
      expect(wrapper.find('h1').text()).toBe('Run #3 kept 3 findings')

      await router.push('/projects/example-project/runs/4')
      await flushPromises()
      expect(wrapper.find('h1').exists()).toBe(false)

      await router.push('/projects/example-project/runs/5')
      await flushPromises()
      expect(wrapper.find('h1').text()).toBe('Run #5 kept 3 findings')

      release()
      await flushPromises()

      expect(wrapper.find('h1').text()).toBe('Run #5 kept 3 findings')
      expect(wrapper.find('header a[download]').attributes('href')).toBe('/v1/projects/example-project/runs/5/result')
    })

    it('forgets a run\'s failure for the next run', async () => {
      fake.answer('GET /v1/projects/example-project/runs/4', problem(404, 'run.not-found', 'No such run.'))
      const { wrapper, router } = await page('/projects/example-project/runs/4')
      expect(wrapper.text()).toContain('No such run.')

      await router.push('/projects/example-project/runs/3')
      await flushPromises()

      expect(wrapper.text()).not.toContain('No such run.')
      expect(wrapper.find('h1').text()).toBe('Run #3 kept 3 findings')
    })
  })
})
