import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import RunCost from '~/components/charts/graphs/RunCost.vue'
import RunCoverage from '~/components/charts/graphs/RunCoverage.vue'
import RunMark from '~/components/marks/RunMark.vue'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { fakePlatform, problem } from '~/test/platform'
import RunsPage from './RunsPage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Row = components['schemas']['RunRow']
type Counts = components['schemas']['RunCounts']
type Me = components['schemas']['Me']

const range = { kind: 'range', base: 'a'.repeat(40), mergeBase: 'b'.repeat(40), head: 'c'.repeat(40), objectFormat: 'sha1' }
function row(number: number, extra: Partial<Row> = {}): Row {
  return {
    number,
    provenance: 'upload',
    uploadedBy: 'Ada',
    source: range,
    quorumVersion: '0.18.0',
    view: 'full',
    status: 'read',
    receivedAt: new Date(Date.now() - 2 * 3600 * 1000).toISOString(),
    kept: number,
    new: number - 1,
    gaps: 0,
    durationMs: 468_000,
    tokensIn: 412_000,
    tokensOut: 61_000,
    ...extra,
  }
}
const unread = (number: number): Row => row(number, { status: 'stored-unread', source: undefined, view: undefined, quorumVersion: '9.0.0', kept: 0, new: 0, gaps: undefined, durationMs: undefined, tokensIn: undefined, tokensOut: undefined })
const counts = (total: number, storedUnread = 0, refused = 0): Counts => ({ total, storedUnread, refused })

const person = (role: string, permissions: string[]): Me => ({ issuerHost: 'sso.example.com', mode: 'oidc', name: 'Ada', projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const }, permissions, role, subject: 'ada' })
const admin = person('admin', ['projects.read', 'runs.read', 'runs.upload'])
const viewer = person('viewer', ['projects.read', 'runs.read'])

const platformPath = 'GET /v1/projects/example-project/runs'
const stats = { asOf: '2026-12-07T14:02:00', runs: [{ number: 3, receivedAt: '2026-12-06T10:00:00', view: 'full', kept: 3, new: 2, seenBefore: 1, notSeenReviewedWhole: 0, notSeenNoEvidence: 0, gaps: 0, files: { whole: 3, part: 0, excluded: 0, unreviewed: 0, gap: 0 }, durationMs: 468_000, tokensIn: 412_000, tokensOut: 61_000 }] }

let fake: ReturnType<typeof fakePlatform>
let mounted: ReturnType<typeof mount> | undefined

async function page(me: Me = admin) {
  useSession().me.value = me
  const component = { render: () => null }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects/:project/runs', name: 'runs', component: RunsPage },
      { path: '/projects/:project/runs/:run', name: 'run', component },
      { path: '/projects/:project/upload', name: 'upload', component },
    ],
  })
  await router.push('/projects/example-project/runs')
  mounted = mount(RunsPage, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { wrapper: mounted, router }
}

const answer = (rows: Row[], next?: string, total = rows.length) => new Response(JSON.stringify({ rows, next, counts: counts(total) }), { headers: { 'content-type': 'application/json' } })
const numbers = (wrapper: ReturnType<typeof mount>) => wrapper.findAll('tbody tr th a').map(link => link.text())
// A cell's words; a cell of two lines gives them apart.
const cellsOf = (tr: ReturnType<ReturnType<typeof mount>['find']>) => tr.findAll('td').map(cell => cell.findAll('[data-shown-text]').length > 1 ? cell.findAll('[data-shown-text]').map(line => line.text()) : cell.text())
const marks = (wrapper: ReturnType<typeof mount>) => wrapper.findAll('tbody tr').map(tr => tr.findComponent(RunMark).props('state'))

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/stats/runs', { body: stats })
})

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
  useSession().reset()
  useProjects().reset()
})

describe('runsPage', () => {
  it('writes its title, and a line of its runs and those not read or refused, without the project the bar says', async () => {
    fake.answer(platformPath, { body: { rows: [row(3), unread(2), row(1, { status: 'refused' })], counts: counts(3, 1, 1) } })
    const { wrapper } = await page()

    expect(wrapper.find('h1').text()).toBe('Runs')
    expect(wrapper.find('header p').text()).toBe('3 runs · 1 stored, not read · 1 refused when read')
  })

  it('names the project as the rest of the app does in the name of its table', async () => {
    fake.answer('GET /v1/projects', { body: [{ slug: 'example-project', name: 'Example shop', repository: 'https://git.example.com/acme/shop', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z' }] })
    fake.answer(platformPath, { body: { rows: [row(1)], counts: counts(1) } })
    await useProjects().reload()
    const { wrapper } = await page()

    expect(wrapper.find('header p').text()).toBe('1 run')
    expect(wrapper.find('section[aria-label="Runs of Example shop"]').exists()).toBe(true)
    expect(wrapper.find('caption').text()).toBe('Runs of Example shop, newest first')
    expect(wrapper.find('header a').attributes('href')).toBe('/projects/example-project/upload')
  })

  it('offers an upload as the page\'s one button to whoever may upload, and to nobody else', async () => {
    fake.answer(platformPath, { body: { rows: [row(1)], counts: counts(1) } })
    const { wrapper } = await page()
    const upload = wrapper.findAll('header [data-slot="button"]')

    expect(upload.map(button => button.text())).toEqual(['Upload a result'])
    expect(upload[0]!.attributes('href')).toBe('/projects/example-project/upload')
    // The filled button, which is the kit's default.
    expect(upload[0]!.attributes('data-variant')).toBeUndefined()

    wrapper.unmount()
    mounted = undefined
    expect((await page(viewer)).wrapper.find('header a').exists()).toBe(false)
  })

  it('offers no upload for an archived project', async () => {
    fake.answer(platformPath, { body: { rows: [row(1)], counts: counts(1) } })
    useProjects().list.value = [{ slug: 'example-project', name: 'Example', repository: 'https://code.example.com/x', defaultBranch: 'main', createdAt: '2026-12-01T10:00:00Z', archivedAt: '2026-12-05T10:00:00Z' }]
    const { wrapper } = await page()

    expect(wrapper.find('header a').exists()).toBe(false)
  })

  it('draws the runs first, then the two graphs under their heading, each reading the project\'s runs', async () => {
    fake.answer(platformPath, { body: { rows: [row(1)], counts: counts(1) } })
    const { wrapper } = await page()

    expect(wrapper.findAllComponents(RunCost)).toHaveLength(1)
    expect(wrapper.findAllComponents(RunCoverage)).toHaveLength(1)
    expect(wrapper.findAll('h2').map(title => title.text())).toEqual(['What they covered and cost'])
    expect(wrapper.findAll('h3').map(title => title.text())).toEqual(['Time and tokens per run', 'Coverage of each run'])
    expect(wrapper.find('table').element.compareDocumentPosition(wrapper.find('h2').element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(fake.made('GET /v1/stats/runs').map(request => new URL(request.url).searchParams.get('project'))).toEqual(['example-project', 'example-project'])
  })

  const graphsHeading = (wrapper: ReturnType<typeof mount>) => wrapper.findAll('h2').find(title => title.text() === 'What they covered and cost')!

  it('holds the graphs back while the list is read, so that they never stand where the table will be, their reads under way', async () => {
    let release = () => {}
    const held = new Promise<void>((resolve) => {
      release = resolve
    })
    platform.current = async (request) => {
      if (new URL(request.url).pathname === '/v1/projects/example-project/runs') {
        await held
        return answer([row(1)])
      }
      return fake.fetch(request)
    }
    const { wrapper } = await page()

    expect(graphsHeading(wrapper).isVisible()).toBe(false)
    expect(fake.made('GET /v1/stats/runs')).toHaveLength(2)

    release()
    await flushPromises()

    expect(graphsHeading(wrapper).isVisible()).toBe(true)
  })

  it('draws the graphs of a list that did not load', async () => {
    fake.answer(platformPath, problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const { wrapper } = await page()

    expect(wrapper.find('[role="alert"]').exists()).toBe(true)
    expect(graphsHeading(wrapper).isVisible()).toBe(true)
  })

  it('draws no sheet inside the graphs\' own when they did not load', async () => {
    fake.answer(platformPath, { body: { rows: [row(3)], counts: counts(1) } })
    fake.answer('GET /v1/stats/runs', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const { wrapper } = await page()
    const graphs = graphsHeading(wrapper).element.parentElement!

    expect(graphs.querySelectorAll('[role="alert"]')).toHaveLength(2)
    expect(graphs.querySelectorAll('.qp-sheet .qp-sheet')).toHaveLength(0)
  })

  it('draws the runs as a table of the design\'s columns, newest first, each leading to its run by the link of its first cell', async () => {
    fake.answer(platformPath, { body: { rows: [row(3, { gaps: 2 }), row(2, { view: 'public', new: 0, tokensIn: undefined, tokensOut: undefined }), row(1)], counts: counts(3) } })
    const { wrapper } = await page()
    const rows = wrapper.findAll('tbody tr')

    expect(wrapper.find('table caption').text()).toBe('Runs of example-project, newest first')
    expect(wrapper.find('section[aria-label="Runs of example-project"]').exists()).toBe(true)
    expect(wrapper.findAll('thead th').map(cell => cell.text())).toEqual(['Run', 'What it read', 'quorum', 'When', 'Took', 'Tokens', 'Kept', 'New', 'State'])
    // A row becomes a block with each cell's name under 940px, not only on a phone.
    expect(wrapper.find('table').classes()).toContain('qp-stack-wide')
    expect(rows.map(tr => tr.find('th').attributes('scope'))).toEqual(['row', 'row', 'row'])
    expect(rows.map(tr => tr.find('th a').attributes('href'))).toEqual(['/projects/example-project/runs/3', '/projects/example-project/runs/2', '/projects/example-project/runs/1'])
    expect(cellsOf(rows[0]!)).toEqual([['range aaaaaaa...ccccccc', 'uploaded by Ada'], '0.18.0', '2h ago', '7m48s', '412k in · 61k out', '3', '2', '2 gaps'])
    expect(rows[0]!.findAll('td').map(cell => cell.attributes('data-label'))).toEqual(['What it read', 'quorum', 'When', 'Took', 'Tokens', 'Kept', 'New', 'State'])
    expect(cellsOf(rows[1]!).slice(4)).toEqual(['withheld', '2', '0', 'read whole'])
    // A zero is soft.
    expect(rows[1]!.find('td[data-label="New"]').classes()).toContain('text-muted-foreground')
    expect(rows[1]!.find('td[data-label="Kept"]').classes()).not.toContain('text-muted-foreground')
    expect(rows.every(tr => tr.classes().includes('h-(--qp-row)'))).toBe(true)
    expect(marks(wrapper)).toEqual(['gaps', 'whole', 'whole'])
  })

  it('says in each row who sent the run, under what it read: the person who uploaded it, or what started the CI job', async () => {
    const ci = { forge: 'github', host: 'github.com', repository: 'example/project', repositoryId: 74, workflow: '.github/workflows/quorum.yml', ref: 'refs/heads/main', event: 'push', commit: 'd'.repeat(40), runId: 1234, runAttempt: 1 }
    const hostile = `<img src=x>${String.fromCharCode(0x202E)}`
    fake.answer(platformPath, { body: { rows: [
      row(4, { provenance: 'ci', uploadedBy: '', claims: { ...ci, event: 'pull_request', ref: 'refs/pull/231/merge', pullRequest: 231 } }),
      row(3, { provenance: 'ci', uploadedBy: '', claims: ci }),
      row(2, { uploadedBy: hostile }),
      row(1),
    ], counts: counts(4) } })
    const { wrapper } = await page()

    const senders = wrapper.findAll('tbody tr').map(tr => tr.find('td[data-label="What it read"]').findAll('[data-shown-text]')[1]!.text())
    expect(senders).toEqual(['CI · pull request 231', 'CI · push to main', 'uploaded by <img src=x><U+202E>', 'uploaded by Ada'])
    expect(wrapper.find('tbody img').exists()).toBe(false)
    expect(wrapper.find('tbody td[data-label="What it read"] a').exists()).toBe(false)
  })

  it('draws a run stored and not read, and a refused one, with dashes, their state and their mark', async () => {
    fake.answer(platformPath, { body: { rows: [unread(2), row(1, { status: 'refused', gaps: undefined })], counts: counts(2, 1, 1) } })
    const { wrapper } = await page()
    const rows = wrapper.findAll('tbody tr')

    expect(cellsOf(rows[0]!)).toEqual([['—', 'uploaded by Ada'], '9.0.0', '2h ago', '—', '—', '—', '—', 'stored, not read'])
    expect(rows[0]!.find('td:last-child').attributes('data-label')).toBe('State')
    expect(rows[1]!.find('td:last-child').text()).toBe('refused when read')
    expect(marks(wrapper)).toEqual(['unread', 'refused'])
    expect(rows[0]!.findComponent(RunMark).attributes('aria-hidden')).toBe('true')
  })

  it('writes the time a run arrived in a native title, as every relative time is', async () => {
    fake.answer(platformPath, { body: { rows: [row(1)], counts: counts(1) } })
    const { wrapper } = await page()

    expect(wrapper.find('tbody time').attributes('title')).toMatch(/\d{4}-\d{2}-\d{2}/)
  })

  it('reads the next page with the cursor the platform gave, and draws it under the first', async () => {
    fake.answer(platformPath, () => fake.made(platformPath).length > 1
      ? { body: { rows: [row(1)], counts: counts(3) } }
      : { body: { rows: [row(3), row(2)], next: 'Mg', counts: counts(3) } })
    const { wrapper } = await page()
    expect(numbers(wrapper)).toEqual(['#3', '#2'])
    expect(wrapper.text()).toContain('Show more runs')

    const showMore = wrapper.findAll('button').find(button => button.text() === 'Show more runs')!
    ;(showMore.element as HTMLElement).focus()
    expect(document.activeElement).toBe(showMore.element)

    await showMore.trigger('click')
    await flushPromises()

    expect(new URL(fake.made(platformPath)[1]!.url).searchParams.get('cursor')).toBe('Mg')
    expect(numbers(wrapper)).toEqual(['#3', '#2', '#1'])
    expect(wrapper.text()).not.toContain('Show more runs')
    // The button leaves with the last page: the focus goes to the first row it added, never to the body.
    expect(document.activeElement).toBe(wrapper.findAll('tbody tr th a')[2]!.element)
    expect(wrapper.find('header p').text()).toBe('3 runs')
  })

  it('keeps the focus on the button while a page that is not the last one arrives', async () => {
    fake.answer(platformPath, () => fake.made(platformPath).length > 1
      ? { body: { rows: [row(2)], next: 'MQ', counts: counts(3) } }
      : { body: { rows: [row(3)], next: 'Mg', counts: counts(3) } })
    const { wrapper } = await page()
    const showMore = wrapper.findAll('button').find(button => button.text() === 'Show more runs')!
    ;(showMore.element as HTMLElement).focus()

    await showMore.trigger('click')
    await flushPromises()

    expect(numbers(wrapper)).toEqual(['#3', '#2'])
    expect(document.activeElement).toBe(showMore.element)
  })

  it('says there is no run yet, offers the upload, and draws no graph of nothing', async () => {
    fake.answer(platformPath, { body: { rows: [], counts: counts(0) } })
    const { wrapper } = await page()

    expect(wrapper.text()).toContain('No run yet.')
    expect(wrapper.find('[data-slot="empty"] a').text()).toBe('Upload a result')
    expect(wrapper.find('table').exists()).toBe(false)
    expect(wrapper.findComponent(RunCost).exists()).toBe(false)
    // No heading over nothing.
    expect(wrapper.find('h2').exists()).toBe(false)
  })

  it('offers the viewer no upload where there is no run', async () => {
    fake.answer(platformPath, { body: { rows: [], counts: counts(0) } })
    const { wrapper } = await page(viewer)

    expect(wrapper.text()).toContain('No run yet.')
    expect(wrapper.find('[data-slot="empty"] a').exists()).toBe(false)
  })

  it('shows the problem as it was sent, and reads the runs again on Reload', async () => {
    fake.answer(platformPath, problem(404, 'project.not-found', 'No such project.'))
    const { wrapper } = await page()

    expect(wrapper.find('[role="alert"]').text()).toContain('The runs did not load: No such project. Reload to try again.')

    fake.answer(platformPath, { body: { rows: [row(1)], counts: counts(1) } })
    await wrapper.find('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(numbers(wrapper)).toEqual(['#1'])
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('says a next page did not load, keeps the rows drawn, and reads the page at the next click', async () => {
    const problemTitle = 'Something went wrong on the platform\'s side; its log holds request abc.'
    fake.answer(platformPath, () => {
      const asked = fake.made(platformPath).length
      return asked === 1
        ? { body: { rows: [row(3), row(2)], next: 'Mg', counts: counts(3) } }
        : asked === 2 ? problem(500, 'internal', problemTitle) : { body: { rows: [row(1)], counts: counts(3) } }
    })
    const { wrapper } = await page()
    const button = () => wrapper.findAll('button').find(item => item.text() === 'Show more runs')!

    await button().trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain(`More runs did not load: ${problemTitle} Reload to try again.`)
    expect(numbers(wrapper)).toEqual(['#3', '#2'])
    expect(button().attributes('disabled')).toBeUndefined()

    await button().trigger('click')
    await flushPromises()

    expect(wrapper.text()).not.toContain('did not load')
    expect(numbers(wrapper)).toEqual(['#3', '#2', '#1'])
  })

  describe('reused for another project', () => {
    it('draws a next page only on the list it continues: one that arrives after the project changed is dropped', async () => {
      let release = () => {}
      const held = new Promise<void>((resolve) => {
        release = resolve
      })
      platform.current = async (request) => {
        const url = new URL(request.url)
        if (url.pathname === '/v1/stats/runs') {
          return fake.fetch(request)
        }
        if (url.pathname === '/v1/projects/example-project/runs') {
          if (url.searchParams.has('cursor')) {
            await held
            return answer([row(1)])
          }
          return answer([row(3), row(2)], 'Mg')
        }
        return url.searchParams.get('cursor') === 'OQ' ? answer([row(8)]) : answer([row(9)], 'OQ')
      }
      const { wrapper, router } = await page()

      await wrapper.findAll('button').find(button => button.text() === 'Show more runs')!.trigger('click')
      await router.push('/projects/other/runs')
      await flushPromises()
      expect(numbers(wrapper)).toEqual(['#9'])
      expect(wrapper.find('header p').text()).toBe('1 run')

      release()
      await flushPromises()

      expect(numbers(wrapper)).toEqual(['#9'])
      expect(wrapper.text()).not.toContain('did not load')
      expect(wrapper.findAll('button').find(button => button.text() === 'Show more runs')!.attributes('disabled')).toBeUndefined()

      await wrapper.findAll('button').find(button => button.text() === 'Show more runs')!.trigger('click')
      await flushPromises()

      expect(numbers(wrapper)).toEqual(['#9', '#8'])
    })

    it('forgets the other project\'s rows, its line and its next page while the new one is read', async () => {
      let release = () => {}
      const held = new Promise<void>((resolve) => {
        release = resolve
      })
      platform.current = async (request) => {
        const url = new URL(request.url)
        if (url.pathname === '/v1/stats/runs') {
          return fake.fetch(request)
        }
        if (url.pathname === '/v1/projects/other/runs') {
          await held
          return answer([row(9)])
        }
        return answer([row(3), row(2)], 'Mg', 40)
      }
      const { wrapper, router } = await page()
      expect(wrapper.find('header p').text()).toBe('40 runs')

      await router.push('/projects/other/runs')
      await flushPromises()

      expect(wrapper.find('tbody').exists()).toBe(false)
      expect(wrapper.find('header p').exists()).toBe(false)
      expect(wrapper.text()).not.toContain('Show more runs')

      release()
      await flushPromises()

      expect(numbers(wrapper)).toEqual(['#9'])
    })

    it('draws the list of the reading asked last: an older one that arrives after it changes neither the rows nor the next page', async () => {
      let release = () => {}
      const held = new Promise<void>((resolve) => {
        release = resolve
      })
      let readings = 0
      platform.current = async (request) => {
        const url = new URL(request.url)
        if (url.pathname === '/v1/stats/runs') {
          return fake.fetch(request)
        }
        const cursor = url.searchParams.get('cursor')
        if (cursor !== null) {
          return cursor === 'newer' ? answer([row(7)]) : answer([row(99)])
        }
        readings += 1
        // The second reading, the older of the two that follow the first, waits.
        return readings === 2 ? held.then(() => answer([row(3)], 'older')) : answer([row(readings === 1 ? 9 : 8)], readings === 1 ? undefined : 'newer')
      }
      const { wrapper, router } = await page()

      await router.push('/projects/other/runs')
      await router.push('/projects/third/runs')
      await flushPromises()
      expect(numbers(wrapper)).toEqual(['#8'])

      release()
      await flushPromises()

      expect(numbers(wrapper)).toEqual(['#8'])

      await wrapper.findAll('button').find(button => button.text() === 'Show more runs')!.trigger('click')
      await flushPromises()

      expect(numbers(wrapper)).toEqual(['#8', '#7'])
    })
  })
})
