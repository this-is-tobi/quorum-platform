import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { TriangleAlert } from '@lucide/vue'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mountGraph } from '~/test/charts'
import { fakePlatform, problem } from '~/test/platform'
import ChartTable from '../ChartTable.vue'
import ColumnStack from '../ColumnStack.vue'
import RunCoverage from './RunCoverage.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Run = components['schemas']['RunStat']

function run(number: number, extra: Partial<Run> = {}): Run {
  return { number, receivedAt: `2026-12-0${number % 9}T10:00:00`, view: 'full', kept: 4, new: 3, seenBefore: 1, notSeenReviewedWhole: 2, notSeenNoEvidence: 17, gaps: 0, files: { whole: 38, part: 2, excluded: 1, unreviewed: 0, gap: 0 }, ...extra }
}

// The platform answers the oldest first.
const runs = [run(13), run(15, { view: 'public', gaps: 2, files: { whole: 5, part: 1, excluded: 1, unreviewed: 0, gap: 2 } }), run(16)]
const answer = (list: Run[]) => ({ body: { asOf: '2026-12-07T14:02:00', runs: list } })

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

async function graph() {
  const wrapper = await mountGraph(RunCoverage, { project: 'acme-payments' })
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

describe('runCoverage', () => {
  it('reads the last 20 runs of the project, and titles, describes and captions them in the design\'s words', async () => {
    const wrapper = await graph()
    const query = new URL(fake.made('GET /v1/stats/runs')[0]!.url).searchParams

    expect([query.get('project'), query.get('last')]).toEqual(['acme-payments', '20'])
    expect(wrapper.find('h2').text()).toBe('Coverage of each run')
    expect(wrapper.find('p.sr-only').text()).toBe('Run #16 reviewed 38 of 41 files whole.')
    expect(wrapper.find('.qp-caption').text()).toBe('A file not reviewed whole gives no evidence that a finding left it.')
    expect(wrapper.findAll('.qp-legend li').map(item => [item.text(), item.get('.qp-sw').classes()[1]])).toEqual([['reviewed whole', 'qp-sw-whole'], ['in part', 'qp-sw-part'], ['not reviewed', 'qp-sw-left']])
  })

  it('stacks each run\'s files in the marks of a run\'s page, whole at the base, then in part, then not reviewed', async () => {
    const columns = (await graph()).findComponent(ColumnStack).props('columns')

    expect(columns.map(column => column.label)).toEqual(['#13', '#15', '#16'])
    expect(columns[1]!.segments.map(segment => [segment.mark, segment.value])).toEqual([['whole', 5], ['part', 1], ['left', 3]])
    expect(columns.map(column => column.to)).toEqual([
      { name: 'run', params: { project: 'acme-payments', run: 13 } },
      { name: 'run', params: { project: 'acme-payments', run: 15 } },
      { name: 'run', params: { project: 'acme-payments', run: 16 } },
    ])
  })

  it('draws a file or two among many as a piece that is seen', async () => {
    expect((await graph()).findComponent(ColumnStack).props('least')).toBe(4)
  })

  it('flags a run that had a gap with the alert icon under its column, and no other', async () => {
    const wrapper = await graph()

    expect(wrapper.findComponent(ColumnStack).props('columns').map(column => column.flag)).toEqual([undefined, 'gap', undefined])
    expect(wrapper.findAllComponents(TriangleAlert)).toHaveLength(1)
  })

  it('says each column\'s tip as the mockup does, and the gap its files name', async () => {
    const columns = (await graph()).findComponent(ColumnStack).props('columns')

    expect(columns[2]!.segments[0]!.tip).toEqual(['38 of 41 files reviewed whole', 'run #16 · 2 in part · 1 not reviewed'])
    expect(columns[1]!.segments[0]!.tip).toEqual(['5 of 9 files reviewed whole', 'run #15 · 1 in part · 3 not reviewed, 2 had a gap'])
  })

  it('draws the table with the newest run first, each run a link, and a column for each way a file is left', async () => {
    const wrapper = await graph()
    await wrapper.findAll('[data-slot="toggle-group-item"]')[1]!.trigger('click')
    const table = wrapper.findComponent(ChartTable)
    const rows = table.findAll('tbody tr')

    expect(table.findAll('thead th').map(cell => cell.text())).toEqual(['Run', 'Files', 'Reviewed whole', 'In part', 'Excluded', 'Left unreviewed', 'Had a gap'])
    expect(rows.map(row => row.find('a').attributes('href'))).toEqual(['/projects/acme-payments/runs/16', '/projects/acme-payments/runs/15', '/projects/acme-payments/runs/13'])
    expect(rows[1]!.findAll('td').map(cell => cell.text())).toEqual(['#15', '9', '5', '1', '1', '0', '2'])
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

    expect(wrapper.text()).toContain('The coverage of each run did not load: No such project. Reload to try again.')
    fake.answer('GET /v1/stats/runs', answer(runs))
    await wrapper.find('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(wrapper.findComponent(ColumnStack).exists()).toBe(true)
  })
})
