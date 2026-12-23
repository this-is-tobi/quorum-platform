import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { mountGraph } from '~/test/charts'
import { fakePlatform, problem } from '~/test/platform'
import BarStack from '../BarStack.vue'
import ChartTable from '../ChartTable.vue'
import OpenByJudgement from './OpenByJudgement.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Group = components['schemas']['OpenGroup']

const filter = (q: string) => ({ project: 'acme-payments', q })
function group(key: string, [undecided, yes, notExploitable, no, unreviewed]: number[]): Group {
  const counted = (count: number, q: string) => ({ count, filter: filter(`status:open ${q} profile:${key}`) })
  return {
    key,
    label: key,
    open: counted(undecided! + yes! + notExploitable! + no!, 'judgement:all'),
    undecided: counted(undecided!, 'judgement:undecided'),
    true: counted(yes!, 'judgement:true'),
    notExploitable: counted(notExploitable!, 'judgement:not-exploitable'),
    false: counted(no!, 'judgement:false'),
    unreviewed: counted(unreviewed!, 'judgement:all list:unreviewed'),
    suppressed: counted(0, 'judgement:all suppression:suppressed'),
  }
}

const groups = [group('security', [7, 3, 3, 0, 0]), group('code-review', [3, 1, 0, 2, 0]), group('best-practices', [2, 1, 0, 2, 1])]
const answer = (list: Group[], by = 'profile') => ({ body: { asOf: '2026-12-07T14:02:00', by, groups: list } })

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

async function graph(props: { project?: string } = { project: 'acme-payments' }) {
  const wrapper = await mountGraph(OpenByJudgement, props)
  mounted.push(wrapper)
  return wrapper
}

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/stats/open', answer(groups))
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
  useProjects().reset()
  useSession().reset()
})

function listed(slug: string, lastRun?: { number: number }) {
  return {
    slug,
    name: slug,
    repository: `https://code.example.com/acme/${slug}`,
    defaultBranch: 'main',
    createdAt: '2026-12-01T10:00:00Z',
    counts: { open: { count: 0 }, undecided: { count: 0 }, lastRun: lastRun === undefined ? undefined : { ...lastRun, receivedAt: '2026-12-07T10:00:00Z', status: 'read' as const } },
  }
}
const uploader = { issuerHost: 'sso.example.com', mode: 'oidc' as const, name: 'Ada', projects: 0, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const }, permissions: ['runs.upload'], role: 'admin', subject: 'ada' }

describe('openByJudgement', () => {
  it('reads the open findings of the project\'s profiles, and titles, describes and captions them in the design\'s words', async () => {
    const wrapper = await graph()
    const query = new URL(fake.made('GET /v1/stats/open')[0]!.url).searchParams

    expect([query.get('by'), query.get('project')]).toEqual(['profile', 'acme-payments'])
    expect(wrapper.find('h2').text()).toBe('Open findings by judgement, per profile')
    expect(wrapper.find('p.sr-only').text()).toBe('security has the most undecided findings: 7 of 13 open.')
    expect(wrapper.find('.qp-caption').text()).toBe('Open findings whose last occurrence was kept or unreviewed. Discarded findings are not counted; a public view\'s are unknown.')
    expect(wrapper.findAll('[data-slot="toggle-group-item"]').map(item => item.text())).toEqual(['Chart', 'Table'])
  })

  it('draws a bar for each profile, its segments in the order undecided, true, not exploitable, false, each linking to its filter', async () => {
    const bars = (await graph()).findComponent(BarStack)
    const rows = bars.props('rows')

    expect(bars.props('max')).toBe(13)
    expect(rows.map(row => row.label)).toEqual(['security', 'code-review', 'best-practices'])
    expect(rows[0]!.segments.map(segment => [segment.mark, segment.value])).toEqual([['undecided', 7], ['true', 3], ['not-exploitable', 3], ['false', 0]])
    expect(rows[0]!.segments.map(segment => segment.to)).toEqual([
      { name: 'queue', params: { project: 'acme-payments' }, query: { q: 'status:open judgement:undecided profile:security' } },
      { name: 'queue', params: { project: 'acme-payments' }, query: { q: 'status:open judgement:true profile:security' } },
      { name: 'queue', params: { project: 'acme-payments' }, query: { q: 'status:open judgement:not-exploitable profile:security' } },
      { name: 'queue', params: { project: 'acme-payments' }, query: { q: 'status:open judgement:false profile:security' } },
    ])
    expect(rows[0]!.to).toEqual({ name: 'queue', params: { project: 'acme-payments' }, query: { q: 'status:open judgement:all profile:security' } })
  })

  it('says each bar\'s end and tooltips as the mockup does', async () => {
    const rows = (await graph()).findComponent(BarStack).props('rows')

    expect(rows[0]!.end).toBe('13 open · 7 undecided')
    expect(rows[0]!.endTip).toEqual(['13 open', '7 undecided · no unreviewed'])
    expect(rows[2]!.endTip).toEqual(['5 open', '2 undecided · 1 unreviewed, which the panel could not vote on'])
    expect(rows[0]!.segments[0]!.tip).toEqual(['7 undecided', 'security · of 13 open'])
    expect(rows[1]!.segments[2]!.tip).toEqual(['0 not exploitable', 'code-review · of 6 open'])
  })

  it('names the four judgements in the legend', async () => {
    const wrapper = await graph()

    expect(wrapper.findAll('.qp-legend li').map(item => item.text())).toEqual(['undecided', 'true', 'not exploitable', 'false'])
  })

  it('draws the table, a link on each count the queue lists, and none on a count of nothing', async () => {
    const wrapper = await graph()
    await wrapper.findAll('[data-slot="toggle-group-item"]')[1]!.trigger('click')
    const table = wrapper.findComponent(ChartTable)
    const [first] = table.findAll('tbody tr')

    expect(table.findAll('thead th').map(cell => cell.text())).toEqual(['Profile', 'Open', 'Undecided', 'True', 'Not exploitable', 'False', 'Unreviewed'])
    expect(first!.findAll('td').map(cell => cell.text())).toEqual(['security', '13', '7', '3', '3', '0', '0'])
    expect(first!.findAll('a').map(link => new URL(link.attributes('href')!, 'https://example.com').searchParams.get('q'))).toEqual([
      'status:open judgement:all profile:security',
      'status:open judgement:undecided profile:security',
      'status:open judgement:true profile:security',
      'status:open judgement:not-exploitable profile:security',
    ])
    const last = table.findAll('tbody tr')[2]!
    expect(last.findAll('a').at(-1)?.text()).toBe('1')
  })

  it('reads the open findings of every project, by project, on the overview', async () => {
    fake.answer('GET /v1/stats/open', answer([{ ...group('acme-web', [6, 4, 2, 2, 0]), label: 'Acme web' }], 'project'))
    const wrapper = await graph({})
    const query = new URL(fake.made('GET /v1/stats/open')[0]!.url).searchParams

    expect([query.get('by'), query.has('project')]).toEqual(['project', false])
    expect(wrapper.find('h2').text()).toBe('Open findings by judgement, per project')
    expect(wrapper.findComponent(BarStack).props('rows')[0]!.label).toBe('Acme web')
  })

  it('draws a project\'s name as the text it is', async () => {
    fake.answer('GET /v1/stats/open', answer([{ ...group('acme', [1, 0, 0, 0, 0]), label: `acme${String.fromCharCode(0x202E)}` }]))
    const wrapper = await graph()

    expect(wrapper.find('.qp-bar-label').text()).toBe('acme<U+202E>')
  })

  it('says no open finding is undecided when none is, and shows an empty card when none is open', async () => {
    fake.answer('GET /v1/stats/open', answer([group('security', [0, 2, 0, 0, 0])]))
    expect((await graph()).find('p.sr-only').text()).toBe('No open finding is undecided.')

    fake.answer('GET /v1/stats/open', answer([]))
    const empty = await graph()
    expect(empty.find('[data-slot="empty"]').text()).toBe('This project has no open finding.')
    expect(empty.findComponent(BarStack).exists()).toBe(false)
  })

  it('fails on its own, with the platform\'s title, and reads again on Reload', async () => {
    fake.answer('GET /v1/stats/open', problem(404, 'project.not-found', 'No such project.'))
    const wrapper = await graph()

    expect(wrapper.text()).toContain('The open findings did not load: No such project. Reload to try again.')
    fake.answer('GET /v1/stats/open', answer(groups))
    await wrapper.find('[role="alert"] button').trigger('click')
    await flushPromises()

    expect(fake.made('GET /v1/stats/open')).toHaveLength(2)
    expect(wrapper.findComponent(BarStack).exists()).toBe(true)
  })

  it('opens the project from its bar and its line on the overview, and a piece of the bar opens the queue it counts', async () => {
    const byProject = (key: string) => {
      const counted = (count: number, q: string) => ({ count, filter: { project: key, q: `status:open ${q}` } })
      return { key, label: `Project ${key}`, open: counted(13, 'judgement:all'), undecided: counted(7, 'judgement:undecided'), true: counted(3, 'judgement:true'), notExploitable: counted(3, 'judgement:not-exploitable'), false: counted(0, 'judgement:false'), unreviewed: counted(0, 'judgement:all list:unreviewed'), suppressed: counted(0, 'judgement:all suppression:suppressed') }
    }
    fake.answer('GET /v1/stats/open', answer([byProject('acme-web')], 'project'))
    const wrapper = await graph({})
    const [row] = wrapper.findComponent(BarStack).props('rows')

    expect(row!.to).toEqual({ name: 'dashboard', params: { project: 'acme-web' } })
    expect(row!.segments[0]!.to).toEqual({ name: 'queue', params: { project: 'acme-web' }, query: { q: 'status:open judgement:undecided' } })
    expect(wrapper.find('a.qp-bar-label').attributes('href')).toBe('/projects/acme-web')

    await wrapper.findAll('[data-slot="toggle-group-item"]')[1]!.trigger('click')
    const cells = wrapper.findComponent(ChartTable).findAll('tbody tr')[0]!.findAll('td')
    expect(cells[0]!.find('a').attributes('href')).toBe('/projects/acme-web')
    expect(cells[0]!.text()).toBe('Project acme-web')
    expect(cells[2]!.find('a').attributes('href')).toContain('/projects/acme-web/findings')
  })

  it('says no run came to any project, with the upload, when projects exist and none has a run', async () => {
    useProjects().list.value = [listed('acme-web'), listed('acme-api')]
    useSession().me.value = uploader
    fake.answer('GET /v1/stats/open', answer([], 'project'))
    const wrapper = await graph({})

    expect(wrapper.find('[data-slot="empty"]').text()).toBe('No run yet in any project.Upload a result')
    expect(wrapper.find('[data-slot="empty"] a').attributes('href')).toBe('/upload')
    expect(wrapper.text()).not.toContain('this project')
  })

  it('says no open finding of any project, never of this one, when runs came and none is open', async () => {
    useProjects().list.value = [listed('acme-web', { number: 2 })]
    fake.answer('GET /v1/stats/open', answer([], 'project'))
    const wrapper = await graph({})

    expect(wrapper.find('[data-slot="empty"]').text()).toBe('No project has an open finding.')
    expect(wrapper.text()).not.toContain('this project')
    expect(wrapper.find('[data-slot="empty"] a').exists()).toBe(false)
  })
})
