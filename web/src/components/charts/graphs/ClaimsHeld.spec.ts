import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mountGraph } from '~/test/charts'
import { fakePlatform, problem } from '~/test/platform'
import ChartTable from '../ChartTable.vue'
import DotInterval from '../DotInterval.vue'
import ClaimsHeld from './ClaimsHeld.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Group = components['schemas']['HeldGroup']
type Held = components['schemas']['HeldStats']

const didNotHold = (count: number, q: string) => ({ count, filter: { project: 'acme-payments', q } })
const groups: Group[] = [
  { key: 'all-kept', judged: 12, held: 9, interval: { low: 0.4677, high: 0.9111 }, didNotHold: { count: 3 } },
  { key: 'one-dissent', judged: 4, held: 4, didNotHold: { count: 0 } },
  { key: 'a-vote-failed', judged: 2, held: 1, didNotHold: { count: 1 } },
]
const answer = (list: Group[], by: Held['by'] = 'agreement', undecided = 11) => ({ body: { asOf: '2026-12-07T14:02:00', by, minimum: 5, notCounted: { undecided: { count: undecided }, notByAPerson: 0 }, groups: list } })

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

async function graph() {
  const wrapper = await mountGraph(ClaimsHeld, { project: 'acme-payments' })
  mounted.push(wrapper)
  return wrapper
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/stats/held', answer(groups))
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
})

describe('claimsHeld', () => {
  it('reads the project\'s claims by agreement, and titles, leads, describes and captions them', async () => {
    const wrapper = await graph()
    const query = new URL(fake.made('GET /v1/stats/held')[0]!.url).searchParams

    expect([query.get('project'), query.get('by')]).toEqual(['acme-payments', 'agreement'])
    expect(wrapper.find('h2').text()).toBe('How often the panel was right')
    expect(wrapper.text()).toContain('The band is the likely range. Of the findings it kept that a person judged, by')
    expect(wrapper.find('p.sr-only').text()).toBe('all kept: 9 of 12 held.')
    expect(wrapper.find('.qp-caption').text()).toBe('Counts findings a person judged. 11 kept findings are undecided and not counted, so this says nothing yet about them. Each finding\'s votes, lens by lens, are on its page.')
  })

  it('draws a row for each group, the fixed groups in words, a dot with a range, and too few judged under the minimum', async () => {
    const rows = (await graph()).findComponent(DotInterval).props('rows')

    expect(rows.map(row => row.label)).toEqual(['all kept', 'one dissent', 'a vote failed'])
    expect(rows.map(row => row.text)).toEqual(['9 of 12 held', 'too few judged (4)', 'too few judged (2)'])
    expect(rows[0]!.interval).toEqual({ low: 0.4677, high: 0.9111 })
    expect(rows[1]!.interval).toBeUndefined()
    expect(rows[0]!.tip).toEqual(['9 of 12 held', 'all kept · likely 5 to 11 of 12'])
    expect(rows[1]!.tip).toEqual(['4 of 4 held', 'one dissent · too few judged (4)'])
  })

  it('has a select, labelled Group by and hidden from sight, that regroups the rows and reads again', async () => {
    const wrapper = await graph()
    const select = wrapper.find('select')
    const label = wrapper.find(`label[for="${select.attributes('id')}"]`)

    expect(label.text()).toBe('Group by')
    expect(label.classes()).toContain('sr-only')
    expect(select.findAll('option').map(option => option.text())).toEqual(['agreement', 'level', 'profile'])

    fake.answer('GET /v1/stats/held', answer([{ key: 'high', judged: 8, held: 6, interval: { low: 0.4, high: 0.9 }, didNotHold: didNotHold(2, 'status:all judgement:false list:kept level:high') }], 'level'))
    await select.setValue('level')
    await flushPromises()

    expect(new URL(fake.made('GET /v1/stats/held')[1]!.url).searchParams.get('by')).toBe('level')
    expect(wrapper.findComponent(DotInterval).props('rows').map(row => row.label)).toEqual(['high'])
  })

  it('names a profile by its label, and never as a fixed group of the same word', async () => {
    fake.answer('GET /v1/stats/held', answer([{ key: 'all-kept', label: 'all-kept', judged: 6, held: 5, interval: { low: 0.4, high: 0.9 }, didNotHold: { count: 1 } }], 'profile'))
    const wrapper = await graph()

    expect(wrapper.findComponent(DotInterval).props('rows')[0]!.label).toBe('all-kept')
  })

  it('draws the table with the likely range in findings, and a link on the count that did not hold when the queue lists it', async () => {
    fake.answer('GET /v1/stats/held', answer([
      { ...groups[0]!, didNotHold: didNotHold(3, 'status:all judgement:false list:kept level:high') },
      groups[1]!,
    ]))
    const wrapper = await graph()
    await wrapper.findAll('[data-slot="toggle-group-item"]')[1]!.trigger('click')
    const table = wrapper.findComponent(ChartTable)
    const rows = table.findAll('tbody tr')

    expect(table.findAll('thead th').map(cell => cell.text())).toEqual(['Group', 'Judged', 'Held', 'Did not hold', 'Likely range'])
    expect(rows.map(row => row.findAll('td').map(cell => cell.text()))).toEqual([
      ['all kept', '12', '9', '3', '5 to 11 of 12'],
      ['one dissent', '4', '4', '0', 'too few judged (4)'],
    ])
    expect(new URL(rows[0]!.find('a').attributes('href')!, 'https://example.com').searchParams.get('q')).toBe('status:all judgement:false list:kept level:high')
    expect(rows[1]!.find('a').exists()).toBe(false)
  })

  it('says no kept finding was judged when none was, in an empty card that keeps its select', async () => {
    fake.answer('GET /v1/stats/held', answer([]))
    const wrapper = await graph()

    expect(wrapper.text()).toContain('No kept finding judged')
    expect(wrapper.findComponent(DotInterval).exists()).toBe(false)
    expect(wrapper.find('select').exists()).toBe(true)
  })

  it('fails on its own, with the platform\'s title, and reads again on Reload', async () => {
    fake.answer('GET /v1/stats/held', problem(404, 'project.not-found', 'No such project.'))
    const wrapper = await graph()

    expect(wrapper.text()).toContain('The findings a person judged did not load: No such project. Reload to try again.')
    fake.answer('GET /v1/stats/held', answer(groups))
    await wrapper.find('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(wrapper.findComponent(DotInterval).exists()).toBe(true)
  })
})
