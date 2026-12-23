import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { fakePlatform, problem } from '~/test/platform'
import NeedsAttention from './NeedsAttention.vue'

const platform = vi.hoisted(() => ({ current: undefined as undefined | ((request: Request) => Promise<Response>) }))

vi.mock('~/lib/api', async (original) => {
  const module = await original<typeof import('~/lib/api')>()
  return { ...module, api: module.createApi(request => platform.current!(request)) }
})

type Item = components['schemas']['AttentionItem']

const page = { render: () => null }
const web = { slug: 'acme-web', name: 'acme-web' }
const api = { slug: 'acme-api', name: 'acme-api' }

const items: Item[] = [
  { kind: 'run-refused', project: api, run: 9, reason: 'The result is not valid JSON.' },
  { kind: 'run-stored-unread', project: web, run: 18, version: '0.23.0', newer: true },
  { kind: 'run-gaps', project: api, run: 7, count: 2, reason: 'review-deadline' },
  { kind: 'proposals', project: { slug: 'acme-payments', name: 'acme-payments' }, count: 3, filter: { project: 'acme-payments', q: 'status:all judgement:all identity:proposed' } },
  { kind: 'new-not-judged', project: web, run: 16, count: 3, filter: { project: 'acme-web', q: 'status:open judgement:undecided new:16' } },
  { kind: 'undecided-old', project: { slug: 'acme-payments', name: 'acme-payments' }, count: 12, filter: { project: 'acme-payments', q: 'status:open judgement:undecided age:31-' } },
]

let fake: ReturnType<typeof fakePlatform>
const mounted: VueWrapper[] = []

async function card(props: { project?: string, archived?: { name: string } } = {}) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: page },
      { path: '/projects/:project/findings', name: 'queue', component: page },
      { path: '/projects/:project/runs/:run', name: 'run', component: page },
    ],
  })
  await router.push('/')
  const wrapper = mount(NeedsAttention, { props, global: { plugins: [router] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

const answer = (list: Item[]) => ({ body: { asOf: '2026-12-07T14:02:00Z', items: list } })

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/attention', answer(items))
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
})

describe('needsAttention', () => {
  it('titles the card, and draws each kind\'s line and link in the order the platform sent, naming the project on the overview', async () => {
    const wrapper = await card()

    expect(wrapper.find('h2').text()).toBe('Needs attention')
    expect(wrapper.find('section').attributes('aria-label')).toBe('Needs attention')
    expect(wrapper.find('section').attributes('aria-labelledby')).toBeUndefined()
    const lines = wrapper.findAll('li')
    expect(lines.map(line => line.find('span').text())).toEqual([
      'Run #9 of acme-api was refused when read: The result is not valid JSON.',
      'Run #18 of acme-web is stored, not read: quorum 0.23.0 is newer than this platform.',
      'Run #7 of acme-api had 2 gaps: the review reached its deadline.',
      '3 possible matches to confirm in acme-payments',
      '3 new in run #16 of acme-web, not judged yet',
      '12 undecided findings older than 30 days in acme-payments',
    ])
    expect(lines.map(line => line.find('a').text())).toEqual(['Open run #9', 'Open run #18', 'Open run #7', 'Open the findings', 'Open the findings', 'Open the findings'])
  })

  it('links a run to its page and the findings to the filter the platform wrote, which the app does not build', async () => {
    const wrapper = await card()
    const links = wrapper.findAll('li a').map(link => new URL(link.attributes('href')!, 'https://example.com'))

    expect(links.slice(0, 3).map(link => link.pathname)).toEqual(['/projects/acme-api/runs/9', '/projects/acme-web/runs/18', '/projects/acme-api/runs/7'])
    expect(links[3]?.pathname).toBe('/projects/acme-payments/findings')
    expect(links[3]?.searchParams.get('q')).toBe('status:all judgement:all identity:proposed')
    expect(links[4]?.pathname).toBe('/projects/acme-web/findings')
    expect(links[4]?.searchParams.get('q')).toBe('status:open judgement:undecided new:16')
    expect(links[5]?.pathname).toBe('/projects/acme-payments/findings')
    expect(links[5]?.searchParams.get('q')).toBe('status:open judgement:undecided age:31-')
  })

  it('asks for one project\'s attention on a dashboard, and leaves the project out of each line', async () => {
    fake.answer('GET /v1/attention', answer(items.filter(item => item.project.slug === 'acme-web')))
    const wrapper = await card({ project: 'acme-web' })

    expect(new URL(fake.made('GET /v1/attention')[0]!.url).searchParams.get('project')).toBe('acme-web')
    expect(wrapper.findAll('li').map(line => line.find('span').text())).toEqual([
      'Run #18 is stored, not read: quorum 0.23.0 is newer than this platform.',
      '3 new in run #16, not judged yet',
    ])
  })

  it('says one possible match in the singular, and with no project on a dashboard', async () => {
    fake.answer('GET /v1/attention', answer([{ kind: 'proposals', project: web, count: 1, filter: { project: 'acme-web', q: 'status:all judgement:all identity:proposed' } }]))
    const wrapper = await card({ project: 'acme-web' })

    expect(wrapper.findAll('li').map(line => line.find('span').text())).toEqual(['1 possible match to confirm'])
  })

  it('draws a line of proposals with no link when the platform wrote no filter for it', async () => {
    fake.answer('GET /v1/attention', answer([{ kind: 'proposals', project: web, count: 2 }]))
    const wrapper = await card()

    expect(wrapper.find('li span').text()).toBe('2 possible matches to confirm in acme-web')
    expect(wrapper.find('li a').exists()).toBe(false)
  })

  it('asks for no project on the overview', async () => {
    await card()

    expect(new URL(fake.made('GET /v1/attention')[0]!.url).searchParams.has('project')).toBe(false)
  })

  it('draws at most 8 lines', async () => {
    const many = Array.from({ length: 10 }, (_, index): Item => ({ kind: 'undecided-old', project: web, count: index + 1, filter: { project: 'acme-web', q: 'status:open' } }))
    fake.answer('GET /v1/attention', answer(many))
    const wrapper = await card()

    expect(wrapper.findAll('li')).toHaveLength(8)
  })

  it('says a project\'s name with the characters a person could not see made visible', async () => {
    fake.answer('GET /v1/attention', answer([{ kind: 'undecided-old', project: { slug: 'acme', name: `acme${String.fromCharCode(0x202E)}` }, count: 2, filter: { project: 'acme', q: 'status:open' } }]))
    const wrapper = await card()

    expect(wrapper.find('li span').text()).toBe('2 undecided findings older than 30 days in acme<U+202E>')
  })

  it('says nothing needs attention when nothing does', async () => {
    fake.answer('GET /v1/attention', answer([]))
    const wrapper = await card()

    expect(wrapper.findAll('li')).toHaveLength(0)
    expect(wrapper.text()).toContain('Nothing needs attention: every last run was read whole, its new findings are judged, and no undecided finding is older than 30 days.')
  })

  describe('on an archived project', () => {
    const archived = { name: 'acme-web' }

    it('leaves out the lines that ask for a decision, the proposals among them, and keeps the runs\' lines', async () => {
      fake.answer('GET /v1/attention', answer([...items.filter(item => item.project.slug !== 'acme-payments'), { kind: 'proposals', project: web, count: 1 }]))
      const wrapper = await card({ project: 'acme-web', archived })

      expect(wrapper.findAll('li').map(line => line.find('span').text())).toEqual([
        'Run #9 was refused when read: The result is not valid JSON.',
        'Run #18 is stored, not read: quorum 0.23.0 is newer than this platform.',
        'Run #7 had 2 gaps: the review reached its deadline.',
      ])
    })

    it('says the project is archived once nothing is left, with its name drawn as the text it is', async () => {
      fake.answer('GET /v1/attention', answer(items.filter(item => item.kind === 'new-not-judged' || item.kind === 'undecided-old' || item.kind === 'proposals')))
      const wrapper = await card({ project: 'acme-web', archived: { name: `acme${String.fromCharCode(0x202E)}` } })

      expect(wrapper.findAll('li')).toHaveLength(0)
      expect(wrapper.text()).toContain('Nothing needs attention: acme<U+202E> is archived.')
      expect(wrapper.text()).not.toContain('every last run was read whole')
    })

    it('counts the eight lines after the decisions are left out', async () => {
      const undecided = Array.from({ length: 8 }, (_, index): Item => ({ kind: 'undecided-old', project: web, count: index + 1, filter: { project: 'acme-web', q: 'status:open' } }))
      fake.answer('GET /v1/attention', answer([...undecided, items[1]!]))

      expect((await card({ project: 'acme-web', archived })).findAll('li')).toHaveLength(1)
    })
  })

  it('says what did not load, and reads again on Reload', async () => {
    fake.answer('GET /v1/attention', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const wrapper = await card()

    expect(wrapper.text()).toContain('What needs attention did not load: Something went wrong on the platform\'s side. Reload to try again.')
    fake.answer('GET /v1/attention', answer([]))
    await wrapper.find('button').trigger('click')
    await flushPromises()

    expect(fake.made('GET /v1/attention')).toHaveLength(2)
    expect(wrapper.text()).toContain('Nothing needs attention')
  })
})
