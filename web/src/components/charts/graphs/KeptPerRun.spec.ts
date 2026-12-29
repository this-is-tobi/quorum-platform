import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { useStats } from '~/composables/useStats'
import { mountGraph } from '~/test/charts'
import { fakePlatform, problem } from '~/test/platform'
import ChartTable from '../ChartTable.vue'
import RunColumns from '../RunColumns.vue'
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

// The page reads the runs, since its line on the last run counts from them too, and hands the graph what it read.
const Page = defineComponent(() => {
  const runsRead = useStats('/v1/stats/runs', () => ({ project: 'acme-payments' }))
  return () => h(KeptPerRun, { project: 'acme-payments', runs: runsRead })
})

async function graph() {
  const wrapper = await mountGraph(Page, {})
  mounted.push(wrapper)
  return wrapper
}

const columnsOf = async () => (await graph()).findComponent(RunColumns).props('columns')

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
  it('reads the runs of the project once, and titles, describes and captions them', async () => {
    const wrapper = await graph()

    expect(fake.made('GET /v1/stats/runs')).toHaveLength(1)
    expect(wrapper.find('h2').text()).toBe('What each run kept')
    expect(wrapper.find('p.sr-only').text()).toBe('Run #16 kept 4, 3 of them new.')
    expect(wrapper.find('.qp-caption').text()).toBe('Filled seats are findings seen for the first time. A finding a run did not keep is not fixed: the table says whether the run read its file whole.')
  })

  it('draws a column of seats for each run, oldest first, the new ones filled, each linking to its run', async () => {
    const wrapper = await graph()
    const links = wrapper.findAll('[role="figure"] a')

    expect(links.map(link => link.attributes('href'))).toEqual(['/projects/acme-payments/runs/13', '/projects/acme-payments/runs/15', '/projects/acme-payments/runs/16'])
    expect(links.map(link => link.find('.qp-run-label').text())).toEqual(['#13', '#15', '#16'])
    expect(links.map(link => [link.findAll('.qp-run-new').length, link.findAll('.qp-run-seen').length])).toEqual([[3, 1], [0, 1], [3, 1]])
    // The table is the keyboard's way in, as for every graph.
    expect(links.map(link => link.attributes('tabindex'))).toEqual(['-1', '-1', '-1'])
  })

  it('draws bars in place of seats once a run kept more than 14, the last one with its total', async () => {
    fake.answer('GET /v1/stats/runs', answer([run(13, { kept: 14, new: 2, seenBefore: 12 })]))
    expect((await graph()).findAll('.qp-run-seen')).toHaveLength(12)

    fake.answer('GET /v1/stats/runs', answer([run(13, { kept: 15, new: 3, seenBefore: 12 }), run(16, { kept: 10, new: 0, seenBefore: 10 })]))
    const wrapper = await graph()
    const links = wrapper.findAll('[role="figure"] a')

    expect(links.map(link => [link.findAll('.qp-run-new').length, link.findAll('.qp-run-seen').length])).toEqual([[1, 1], [0, 1]])
    expect(links[0]!.find('.qp-run-new').attributes('style')).toContain('height: 20%')
    expect(links[0]!.find('.qp-run-seen').attributes('style')).toContain('height: 80%')
    expect(links.map(link => link.find('.qp-run-total').exists())).toEqual([false, true])
    expect(links[1]!.find('.qp-run-total').text()).toBe('10')
    expect(wrapper.find('.qp-caption').text()).toContain('The solid part is findings seen for the first time.')
  })

  it('flags a run that had a gap, and notes a public view', async () => {
    const columns = await columnsOf()

    expect(columns.map(column => column.gap)).toEqual([false, true, false])
    expect(columns.map(column => column.note)).toEqual([undefined, 'public', undefined])
  })

  it('says each column\'s tip', async () => {
    const columns = await columnsOf()

    expect(columns[2]!.tip).toEqual(['4 kept · 3 new · 1 seen before', expect.stringMatching(/^run #16 · [A-Z][a-z]{2} \d{1,2}$/)])
    expect(columns[1]!.tip[1]).toMatch(/^run #15 · [A-Z][a-z]{2} \d{1,2} · 2 gaps · a public view$/)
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

  it('shows a column\'s tip under the pointer, outside what is hidden from a reader', async () => {
    const wrapper = await graph()
    await wrapper.findComponent(RunColumns).find('a').trigger('pointerenter', { clientX: 10, clientY: 10 })

    const tip = wrapper.find('[role="tooltip"]')
    expect(tip.text()).toContain('run #13')
    expect(tip.element.closest('[aria-hidden="true"]')).toBeNull()
  })

  it('shows an empty card when no run was read', async () => {
    fake.answer('GET /v1/stats/runs', answer([]))
    const wrapper = await graph()

    expect(wrapper.text()).toContain('No run read')
    expect(wrapper.findComponent(RunColumns).exists()).toBe(false)
  })

  it('fails on its own, with the platform\'s title, and reads again on Reload', async () => {
    fake.answer('GET /v1/stats/runs', problem(404, 'project.not-found', 'No such project.'))
    const wrapper = await graph()

    expect(wrapper.text()).toContain('The kept findings of each run did not load: No such project. Reload to try again.')
    fake.answer('GET /v1/stats/runs', answer(runs))
    await wrapper.find('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(wrapper.findComponent(RunColumns).exists()).toBe(true)
  })
})
