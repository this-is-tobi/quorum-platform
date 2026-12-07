import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mountGraph } from '~/test/charts'
import { fakePlatform, problem } from '~/test/platform'
import ChartTable from '../ChartTable.vue'
import ColumnStack from '../ColumnStack.vue'
import KeptPerRun from './KeptPerRun.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Run = components['schemas']['RunStat']

const files = { whole: 3, part: 1, excluded: 0, unreviewed: 0, gap: 0 }
function run(number: number, extra: Partial<Run> = {}): Run {
  return { number, receivedAt: `2026-12-0${number % 9}T10:00:00`, view: 'full', kept: 4, new: 3, seenBefore: 1, notSeenReviewedWhole: 2, notSeenNoEvidence: 17, gaps: 0, files, ...extra }
}

// The platform answers the oldest first.
const runs = [run(13), run(15, { view: 'public', kept: 1, new: 0, seenBefore: 1, gaps: 2, firstGap: 'review-deadline', notSeenReviewedWhole: 0, notSeenNoEvidence: 19 }), run(16)]
const answer = (list: Run[]) => ({ body: { asOf: '2026-12-07T14:02:00', runs: list } })

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

async function graph() {
  const wrapper = await mountGraph(KeptPerRun, { project: 'acme-payments' })
  mounted.push(wrapper)
  return wrapper
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/stats/runs', answer(runs))
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
})

describe('keptPerRun', () => {
  it('reads the runs of the project, and titles, describes and captions them in the design\'s words', async () => {
    const wrapper = await graph()

    expect(new URL(fake.made('GET /v1/stats/runs')[0]!.url).searchParams.get('project')).toBe('acme-payments')
    expect(wrapper.find('h2').text()).toBe('Kept findings per run, new and seen before')
    expect(wrapper.find('p.sr-only').text()).toBe('Run #16 kept 4, 3 of them new.')
    expect(wrapper.find('.qp-caption').text()).toBe('A finding a run did not keep is not fixed: the table says whether the run read its file whole.')
    expect(wrapper.findAll('.qp-legend li').map(item => item.text())).toEqual(['new', 'seen before'])
  })

  it('draws a column for each run, oldest first, new at the base, each linking to its run', async () => {
    const columns = (await graph()).findComponent(ColumnStack).props('columns')

    expect(columns.map(column => column.label)).toEqual(['#13', '#15', '#16'])
    expect(columns[0]!.segments.map(segment => [segment.mark, segment.value])).toEqual([['ramp-3', 3], ['ramp-1', 1]])
    expect(columns.map(column => column.to)).toEqual([
      { name: 'run', params: { project: 'acme-payments', run: 13 } },
      { name: 'run', params: { project: 'acme-payments', run: 15 } },
      { name: 'run', params: { project: 'acme-payments', run: 16 } },
    ])
  })

  it('flags a run that had a gap, and notes a public view', async () => {
    const columns = (await graph()).findComponent(ColumnStack).props('columns')

    expect(columns.map(column => column.flag)).toEqual([undefined, 'gap', undefined])
    expect(columns.map(column => column.note)).toEqual([undefined, 'public', undefined])
  })

  it('says each column\'s tip as the mockup does', async () => {
    const columns = (await graph()).findComponent(ColumnStack).props('columns')

    expect(columns[2]!.segments[0]!.tip).toEqual(['4 kept · 3 new · 1 seen before', expect.stringMatching(/^run #16 · [A-Z][a-z]{2} \d{1,2}$/)])
    expect(columns[1]!.segments[0]!.tip[1]).toMatch(/^run #15 · [A-Z][a-z]{2} \d{1,2} · 2 gaps · a public view$/)
  })

  it('draws the table with the newest run first, each run a link, and the two kinds of absence', async () => {
    const wrapper = await graph()
    await wrapper.findAll('[data-slot="toggle-group-item"]')[1]!.trigger('click')
    const table = wrapper.findComponent(ChartTable)
    const rows = table.findAll('tbody tr')

    expect(table.findAll('thead th').map(cell => cell.text())).toEqual(['Run', 'Received', 'Kept', 'New', 'Seen before', 'Not seen, reviewed whole', 'Not seen, no evidence', 'Gaps'])
    expect(rows.map(row => row.find('td').text())).toEqual(['#16', '#15', '#13'])
    expect(rows.map(row => row.find('a').attributes('href'))).toEqual(['/projects/acme-payments/runs/16', '/projects/acme-payments/runs/15', '/projects/acme-payments/runs/13'])
    expect(rows[1]!.findAll('td').slice(2).map(cell => cell.text())).toEqual(['1', '0', '1', '0', '19', '2'])
    expect(rows[0]!.findAll('td').at(-1)?.text()).toBe('none')
  })

  it('shows an empty card when no run was read', async () => {
    fake.answer('GET /v1/stats/runs', answer([]))
    const wrapper = await graph()

    expect(wrapper.text()).toContain('No run read')
    expect(wrapper.findComponent(ColumnStack).exists()).toBe(false)
  })

  it('fails on its own, with the platform\'s title, and reads again on Reload', async () => {
    fake.answer('GET /v1/stats/runs', problem(404, 'project.not-found', 'No such project.'))
    const wrapper = await graph()

    expect(wrapper.text()).toContain('The kept findings of each run did not load: No such project. Reload to try again.')
    fake.answer('GET /v1/stats/runs', answer(runs))
    await wrapper.find('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(wrapper.findComponent(ColumnStack).exists()).toBe(true)
  })
})
