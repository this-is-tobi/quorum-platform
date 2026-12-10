import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mountGraph } from '~/test/charts'
import { fakePlatform, problem } from '~/test/platform'
import ChartTable from '../ChartTable.vue'
import ColumnStack from '../ColumnStack.vue'
import RunCost from './RunCost.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Run = components['schemas']['RunStat']

const files = { whole: 3, part: 1, excluded: 0, unreviewed: 0, gap: 0 }
function run(number: number, extra: Partial<Run> = {}): Run {
  return { number, receivedAt: `2026-12-0${number % 9}T10:00:00`, view: 'full', kept: 4, new: 3, seenBefore: 1, notSeenReviewedWhole: 2, notSeenNoEvidence: 17, gaps: 0, files, durationMs: 468_000, tokensIn: 412_000, tokensOut: 61_000, ...extra }
}

// The platform answers the oldest first: a public view withholds its tokens, a run's result may state none, and one states its cost.
const runs = [
  run(13, { durationMs: 372_000, tokensIn: 355_000, tokensOut: 48_000 }),
  run(15, { view: 'public', durationMs: 302_000, tokensIn: undefined, tokensOut: undefined }),
  run(16),
]
const answer = (list: Run[]) => ({ body: { asOf: '2026-12-07T14:02:00', runs: list } })

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

async function graph() {
  const wrapper = await mountGraph(RunCost, { project: 'acme-payments' })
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

describe('runCost', () => {
  it('reads the last 20 runs of the project, and titles, describes and captions them in the design\'s words', async () => {
    const wrapper = await graph()
    const query = new URL(fake.made('GET /v1/stats/runs')[0]!.url).searchParams

    expect([query.get('project'), query.get('last')]).toEqual(['acme-payments', '20'])
    expect(wrapper.find('h2').text()).toBe('Time and tokens per run')
    expect(wrapper.find('p.sr-only').text()).toBe('Run #16 took 7m48s.')
    expect(wrapper.find('.qp-caption').text()).toBe('Tokens as quorum counted them; a public view withholds them.')
  })

  it('draws two charts, Took then Tokens, on one x axis: only the lower writes the runs', async () => {
    const wrapper = await graph()
    const charts = wrapper.findAllComponents(ColumnStack)

    expect(wrapper.findAll('.qp-cplot-title').map(title => title.text())).toEqual(['Took', 'Tokens'])
    expect(charts).toHaveLength(2)
    expect(charts.map(chart => chart.props('unlabelled') === true)).toEqual([true, false])
    expect(charts[0]!.findAll('.qp-label')).toHaveLength(0)
    expect(charts[1]!.findAll('.qp-label').map(label => label.text())).toEqual(['#13', '#15', '#16'])
    expect(charts[0]!.props('columns').map(column => column.key)).toEqual(charts[1]!.props('columns').map(column => column.key))
  })

  it('draws the time of each run on an axis of minutes, in the count\'s colour, its column opening the run', async () => {
    const chart = (await graph()).findAllComponents(ColumnStack)[0]!

    expect(chart.props('columns').map(column => column.segments.map(segment => [segment.mark, segment.value]))).toEqual([[['count', 372_000]], [['count', 302_000]], [['count', 468_000]]])
    expect(chart.props('scale')).toMatchObject({ max: 480_000 })
    expect(chart.props('yFormat')(0)).toBe('0')
    expect(chart.props('yFormat')(240_000)).toBe('4m')
    expect(chart.props('columns')[2]!.to).toEqual({ name: 'run', params: { project: 'acme-payments', run: 16 } })
    expect(chart.props('columns')[2]!.segments[0]!.tip).toEqual(['7m48s', expect.stringMatching(/^run #16 · [A-Z][a-z]{2} \d{1,2}$/)])
  })

  it('draws the tokens in and out of a run as one column, and says withheld in the column of a public view', async () => {
    const chart = (await graph()).findAllComponents(ColumnStack)[1]!
    const columns = chart.props('columns')

    expect(columns.map(column => column.segments.map(segment => segment.value))).toEqual([[403_000], [], [473_000]])
    expect(columns[2]!.segments[0]!.tip).toEqual(['473k tokens', 'run #16 · 412k in · 61k out'])
    expect(columns.map(column => column.absent)).toEqual([undefined, 'withheld', undefined])
    expect(chart.findAll('.qp-absent').map(word => word.text())).toEqual(['withheld'])
  })

  it('says nothing in the column of a full run whose result states no usage', async () => {
    fake.answer('GET /v1/stats/runs', answer([run(16, { tokensIn: undefined, tokensOut: undefined })]))
    const chart = (await graph()).findAllComponents(ColumnStack)[1]!

    expect(chart.props('columns')[0]).toMatchObject({ segments: [], absent: undefined })
    expect(chart.findAll('.qp-absent')).toHaveLength(0)
  })

  it('draws the table with the newest run first, withheld for a public view, and no Cost column while no run states one', async () => {
    const wrapper = await graph()
    await wrapper.findAll('[data-slot="toggle-group-item"]')[1]!.trigger('click')
    const table = wrapper.findComponent(ChartTable)
    const rows = table.findAll('tbody tr')

    expect(table.findAll('thead th').map(cell => cell.text())).toEqual(['Run', 'Took', 'Tokens in', 'Tokens out'])
    expect(rows.map(row => row.find('a').attributes('href'))).toEqual(['/projects/acme-payments/runs/16', '/projects/acme-payments/runs/15', '/projects/acme-payments/runs/13'])
    expect(rows[0]!.findAll('td').map(cell => cell.text())).toEqual(['#16', '7m48s', '412k', '61k'])
    expect(rows[1]!.findAll('td').map(cell => cell.text())).toEqual(['#15', '5m02s', 'withheld', 'withheld'])
  })

  it('adds a Cost column when some run states a cost, a dash for one that states none', async () => {
    fake.answer('GET /v1/stats/runs', answer([run(15, { costUsd: undefined }), run(16, { costUsd: 0.25 })]))
    const wrapper = await graph()
    await wrapper.findAll('[data-slot="toggle-group-item"]')[1]!.trigger('click')
    const table = wrapper.findComponent(ChartTable)

    expect(table.findAll('thead th').map(cell => cell.text())).toEqual(['Run', 'Took', 'Tokens in', 'Tokens out', 'Cost'])
    expect(table.findAll('tbody tr').map(row => row.findAll('td').at(-1)!.text())).toEqual(['$0.25', '—'])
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

    expect(wrapper.text()).toContain('The time and tokens of each run did not load: No such project. Reload to try again.')
    fake.answer('GET /v1/stats/runs', answer(runs))
    await wrapper.find('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(wrapper.findAllComponents(ColumnStack)).toHaveLength(2)
  })
})
