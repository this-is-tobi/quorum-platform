import type { VueWrapper } from '@vue/test-utils'
import type { Component } from 'vue'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useSession } from '~/composables/useSession'
import { fakePlatform, problem } from '~/test/platform'
import RunMark from './marks/RunMark.vue'
import StateMark from './marks/StateMark.vue'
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

type Props = InstanceType<typeof NeedsAttention>['$props']

const triager = { issuerHost: 'sso.example.com', mode: 'oidc' as const, name: 'Tariq', projects: 1, noAdmin: false, stepUp: { secondsLeft: 600, how: 'provider' as const }, permissions: ['findings.read', 'decisions.write'], role: 'triager', subject: 'tariq' }

async function card(props: Props = {}, drawn: Component = NeedsAttention) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: page },
      { path: '/findings', name: 'findings', component: page },
      { path: '/projects/:project/findings', name: 'queue', component: page },
      { path: '/projects/:project/runs/:run', name: 'run', component: page },
    ],
  })
  await router.push('/')
  const wrapper = mount(drawn, { props, global: { plugins: [router] }, attachTo: document.body })
  mounted.push(wrapper)
  await flushPromises()
  return wrapper
}

const answer = (list: Item[]) => ({ body: { asOf: '2026-12-07T14:02:00Z', items: list } })
const measured = (confirmed: number, split: number, pending: number) => ({ body: { asOf: '2026-12-07T14:02:00Z', confirmed, split, pending } })

beforeEach(() => {
  fake = fakePlatform()
  platform.current = fake.fetch
  fake.answer('GET /v1/attention', answer(items))
  fake.answer('GET /v1/stats/proposals', measured(0, 0, 3))
})

afterEach(() => {
  mounted.splice(0).forEach(wrapper => wrapper.unmount())
  document.body.replaceChildren()
  useSession().reset()
})

describe('needsAttention', () => {
  it('titles the part, and draws each kind\'s line and link in the order the platform sent, naming the project across projects', async () => {
    const wrapper = await card()

    expect(wrapper.find('h2').text()).toBe('What else needs a person')
    expect(wrapper.find('section').attributes('aria-label')).toBe('What else needs a person')
    expect(wrapper.find('section').attributes('aria-labelledby')).toBeUndefined()
    const lines = wrapper.findAll('li')
    expect(lines.map(line => line.find('span').text())).toEqual([
      'Run #9 of acme-api was refused when read: The result is not valid JSON.',
      'Run #18 of acme-web is stored, not read: quorum 0.23.0 is newer than this platform.',
      'Run #7 of acme-api had 2 gaps: the review reached its deadline.',
      '3 possible matches to confirm',
      '3 new in run #16 of acme-web, not judged yet',
      '12 undecided findings older than 30 days in acme-payments',
    ])
    expect(lines.map(line => line.find('a').text())).toEqual(['Open run #9', 'Open run #18', 'Open run #7', 'Open the findings', 'Open the findings', 'Open the findings'])
  })

  it('links a run to its page and the findings to the filter the platform wrote, which the app does not build', async () => {
    const wrapper = await card()
    const links = wrapper.findAll('li a').map(link => new URL(link.attributes('href')!, 'https://example.com'))

    expect(links.slice(0, 3).map(link => link.pathname)).toEqual(['/projects/acme-api/runs/9', '/projects/acme-web/runs/18', '/projects/acme-api/runs/7'])
    expect(links[3]?.pathname).toBe('/findings')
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

  it('says of a run of a pre-release that it is no release, as the platform says it', async () => {
    fake.answer('GET /v1/attention', answer([{ kind: 'run-stored-unread', project: web, run: 19, version: '9.0.0-rc.1', notReleased: true }]))
    const wrapper = await card({ project: 'acme-web' })

    expect(wrapper.findAll('li').map(line => line.find('span').text())).toEqual(['Run #19 is stored, not read: quorum 9.0.0-rc.1 is not a release, and this platform reads releases only.'])
  })

  it('says one possible match in the singular, and with no project on a dashboard', async () => {
    fake.answer('GET /v1/attention', answer([{ kind: 'proposals', project: web, count: 1, filter: { project: 'acme-web', q: 'status:all judgement:all identity:proposed' } }]))
    const wrapper = await card({ project: 'acme-web' })

    expect(wrapper.findAll('li').map(line => line.find('span').text())).toEqual(['1 possible match to confirm'])
  })

  it('draws a line of proposals with no link when the platform wrote no filter for it', async () => {
    fake.answer('GET /v1/attention', answer([{ kind: 'proposals', project: web, count: 2 }]))
    const wrapper = await card({ project: 'acme-web' })

    expect(wrapper.find('li span').text()).toBe('2 possible matches to confirm')
    expect(wrapper.find('li a').exists()).toBe(false)
  })

  it('opens each line with the mark of what it is about: undecided findings, or how far a run can be relied on', async () => {
    const lines = (await card()).findAll('li')

    expect(lines.map(line => line.findComponent(RunMark).exists() ? line.findComponent(RunMark).props('state') : line.findComponent(StateMark).props('judgement'))).toEqual(['refused', 'unread', 'gaps', 'undecided', 'undecided', 'undecided'])
    expect(lines.every(line => line.findAll('svg').length === 1 && line.find('svg').attributes('aria-hidden') === 'true')).toBe(true)
  })

  it('asks whoever may decide to judge the findings and to compare the matches, and a viewer to open them', async () => {
    useSession().me.value = triager
    const links = (await card()).findAll('li a').map(link => link.text())

    expect(links).toEqual(['Open run #9', 'Open run #18', 'Open run #7', 'Compare them', 'Judge them', 'Judge them'])
  })

  it('puts the findings nobody decided for 14 days first, as the page\'s summary counted them, with their filter', async () => {
    fake.answer('GET /v1/attention', answer([items[2]!]))
    const stale = { count: 4, of: 9, filter: { project: 'acme-api', q: 'status:open judgement:undecided age:14-' } }
    const lines = (await card({ project: 'acme-api', stale })).findAll('li')

    expect(lines.map(line => line.find('span').text())).toEqual(['4 have had no decision for 14 days, of 9 shown that long', 'Run #7 had 2 gaps: the review reached its deadline.'])
    expect(new URL(lines[0]!.find('a').attributes('href')!, 'https://example.com').searchParams.get('q')).toBe('status:open judgement:undecided age:14-')
  })

  it('draws the findings nobody decided for 14 days when nothing else needs a person, and none at 0', async () => {
    fake.answer('GET /v1/attention', answer([]))

    expect((await card({ project: 'acme-api', stale: { count: 1, of: 1, filter: { project: 'acme-api', q: 'status:open' } } })).findAll('li')).toHaveLength(1)
    expect((await card({ project: 'acme-api', stale: { count: 0, of: 3 } })).find('section').exists()).toBe(false)
  })

  it('counts the findings nobody decided among the eight lines', async () => {
    const many = Array.from({ length: 10 }, (_, index): Item => ({ kind: 'undecided-old', project: web, count: index + 1, filter: { project: 'acme-web', q: 'status:open' } }))
    fake.answer('GET /v1/attention', answer(many))

    expect((await card({ project: 'acme-web', stale: { count: 3, of: 3 } })).findAll('li')).toHaveLength(8)
  })

  it('underlines each line\'s link, which stands in a line of text', async () => {
    const links = (await card()).findAll('li a')

    expect(links).not.toHaveLength(0)
    expect(links.every(link => link.classes().includes('underline'))).toBe(true)
  })

  // Holds every request until the test releases them.
  function hold() {
    let release!: () => void
    const held = new Promise<void>((resolve) => {
      release = resolve
    })
    platform.current = async (request) => {
      await held
      return fake.fetch(request)
    }
    return release
  }

  it('draws nothing but an unseen mark while its read runs and it holds no line', async () => {
    const release = hold()
    const wrapper = await card({ project: 'acme-api' })

    expect(wrapper.find('section').exists()).toBe(false)
    expect(wrapper.text()).toBe('')
    expect(wrapper.get('[data-loading]').attributes('hidden')).toBe('')

    release()
    await flushPromises()

    expect(wrapper.find('[data-loading]').exists()).toBe(false)
    expect(wrapper.findAll('li')).not.toHaveLength(0)
  })

  it('draws the line the page already holds while its read runs, marked as still reading', async () => {
    const release = hold()
    const wrapper = await card({ project: 'acme-api', stale: { count: 4, of: 9 } })

    expect(wrapper.get('h2').text()).toBe('What else needs a person')
    expect(wrapper.findAll('li')).toHaveLength(1)
    expect(wrapper.find('[data-loading]').exists()).toBe(true)

    release()
    await flushPromises()

    expect(wrapper.find('[data-loading]').exists()).toBe(false)
    expect(wrapper.findAll('li').length).toBeGreaterThan(1)
  })

  it('has the focus on its own title after a Reload by which it left the page while it read', async () => {
    fake.answer('GET /v1/attention', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    // As a dashboard holds it: under the page's title, which is all that is left while this part is away.
    const dashboard = defineComponent(() => () => h('main', [h('section', [h('h1', 'Two findings wait'), h(NeedsAttention, { project: 'acme-web' })])]))
    const wrapper = await card({}, dashboard)
    fake.answer('GET /v1/attention', answer(items))
    const release = hold()
    wrapper.get('button').element.focus()
    await wrapper.get('button').trigger('click')
    await flushPromises()

    expect(wrapper.find('h2').exists()).toBe(false)
    expect(document.activeElement).toBe(wrapper.get('h1').element)

    release()
    await flushPromises()

    expect(wrapper.get('h2').text()).toBe('What else needs a person')
    expect(document.activeElement).toBe(wrapper.get('h2').element)
  })

  it('keeps the line it holds under its heading while it reads again on Reload', async () => {
    fake.answer('GET /v1/attention', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    const wrapper = await card({ project: 'acme-api', stale: { count: 4, of: 9 } })
    fake.answer('GET /v1/attention', answer([]))
    const release = hold()
    await wrapper.find('button').trigger('click')
    await flushPromises()

    expect(wrapper.get('h2').text()).toBe('What else needs a person')
    expect(wrapper.findAll('li')).toHaveLength(1)
    expect(wrapper.find('button').exists()).toBe(false)
    expect(wrapper.find('[data-loading]').exists()).toBe(true)

    release()
    await flushPromises()

    expect(wrapper.find('[data-loading]').exists()).toBe(false)
    expect(wrapper.findAll('li')).toHaveLength(1)
  })

  it('asks for no project across projects', async () => {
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

  it('is not drawn at all when nothing needs a person, not even its heading', async () => {
    fake.answer('GET /v1/attention', answer([]))
    fake.answer('GET /v1/stats/proposals', measured(0, 0, 0))
    const wrapper = await card()

    expect(wrapper.find('section').exists()).toBe(false)
    expect(wrapper.text()).toBe('')
  })

  describe('on an archived project', () => {
    const archived = true

    it('leaves out the lines that ask for a decision, the proposals among them, and keeps the runs\' lines', async () => {
      fake.answer('GET /v1/attention', answer([...items.filter(item => item.project.slug !== 'acme-payments'), { kind: 'proposals', project: web, count: 1 }]))
      const wrapper = await card({ project: 'acme-web', archived })

      expect(wrapper.findAll('li').map(line => line.find('span').text())).toEqual([
        'Run #9 was refused when read: The result is not valid JSON.',
        'Run #18 is stored, not read: quorum 0.23.0 is newer than this platform.',
        'Run #7 had 2 gaps: the review reached its deadline.',
      ])
    })

    it('is not drawn once nothing is left, the findings nobody decided left out too', async () => {
      fake.answer('GET /v1/attention', answer(items.filter(item => item.kind === 'new-not-judged' || item.kind === 'undecided-old' || item.kind === 'proposals')))
      const wrapper = await card({ project: 'acme-web', archived, stale: { count: 4, of: 9, filter: { project: 'acme-web', q: 'status:open' } } })

      expect(wrapper.find('section').exists()).toBe(false)
    })

    it('counts the eight lines after the decisions are left out', async () => {
      const undecided = Array.from({ length: 8 }, (_, index): Item => ({ kind: 'undecided-old', project: web, count: index + 1, filter: { project: 'acme-web', q: 'status:open' } }))
      fake.answer('GET /v1/attention', answer([...undecided, items[1]!]))

      expect((await card({ project: 'acme-web', archived })).findAll('li')).toHaveLength(1)
    })
  })

  it('says what did not load under its heading, and reads again on Reload', async () => {
    fake.answer('GET /v1/attention', problem(500, 'internal', 'Something went wrong on the platform\'s side.'))
    fake.answer('GET /v1/stats/proposals', measured(0, 0, 0))
    const wrapper = await card()

    expect(wrapper.find('h2').text()).toBe('What else needs a person')
    expect(wrapper.text()).toContain('What needs attention did not load: Something went wrong on the platform\'s side. Reload to try again.')
    fake.answer('GET /v1/attention', answer([]))
    await wrapper.find('button').trigger('click')
    await flushPromises()

    expect(fake.made('GET /v1/attention')).toHaveLength(2)
    expect(wrapper.find('section').exists()).toBe(false)
  })

  describe('the possible matches across projects', () => {
    const two: Item[] = [items[0]!, items[3]!, { kind: 'proposals', project: web, count: 17, filter: { project: 'acme-web', q: 'status:all judgement:all identity:proposed' } }, items[4]!]
    const lineTexts = (wrapper: VueWrapper) => wrapper.findAll('li').map(line => line.find('span').text())
    const under = (wrapper: VueWrapper) => wrapper.find('[data-matches-answered]')

    beforeEach(() => {
      fake.answer('GET /v1/attention', answer(two))
      fake.answer('GET /v1/stats/proposals', measured(14, 5, 20))
    })

    it('are one line, where the platform sent one a project, with how people answered, and lead to the findings across projects', async () => {
      const wrapper = await card()

      expect(lineTexts(wrapper)).toEqual([
        'Run #9 of acme-api was refused when read: The result is not valid JSON.',
        '20 possible matches to confirm. Of the 19 people decided, 14 were one finding and 5 were two.',
        '3 new in run #16 of acme-web, not judged yet',
      ])
      const link = new URL(wrapper.findAll('li a')[1]!.attributes('href')!, 'https://example.com')
      expect(link.pathname).toBe('/findings')
      expect(link.searchParams.get('q')).toBe('status:all judgement:all identity:proposed')
      expect(under(wrapper).exists()).toBe(false)
      expect(new URL(fake.made('GET /v1/stats/proposals')[0]!.url).search).toBe('')
    })

    it('are compared by whoever may decide somewhere, and opened by anyone else', async () => {
      expect((await card()).findAll('li a')[1]!.text()).toBe('Open the findings')
      useSession().me.value = triager
      expect((await card()).findAll('li a')[1]!.text()).toBe('Compare them')
    })

    it('say how many wait, and no more, while none was answered', async () => {
      fake.answer('GET /v1/stats/proposals', measured(0, 0, 20))

      expect(lineTexts(await card())).toContain('20 possible matches to confirm')
    })

    it('leave how people answered under the lines once none waits', async () => {
      fake.answer('GET /v1/attention', answer([items[0]!]))
      fake.answer('GET /v1/stats/proposals', measured(14, 5, 0))
      const wrapper = await card()

      expect(lineTexts(wrapper)).toEqual(['Run #9 of acme-api was refused when read: The result is not valid JSON.'])
      expect(under(wrapper).text()).toBe('Of the 19 possible matches people decided, 14 were one finding and 5 were two.')
    })

    it('draw the part for how people answered, with nothing else to say', async () => {
      fake.answer('GET /v1/attention', answer([]))
      fake.answer('GET /v1/stats/proposals', measured(1, 0, 0))
      const wrapper = await card()

      expect(wrapper.find('h2').text()).toBe('What else needs a person')
      expect(wrapper.find('ul').exists()).toBe(false)
      expect(under(wrapper).text()).toBe('The one possible match people decided was one finding.')
    })

    it('keep the platform\'s lines, and say so, when how people answered does not load, and read it again on Reload', async () => {
      fake.answer('GET /v1/stats/proposals', problem(500, 'internal', 'The platform failed.'))
      const wrapper = await card()

      expect(lineTexts(wrapper)).toContain('3 possible matches to confirm in acme-payments')
      expect(lineTexts(wrapper)).toContain('17 possible matches to confirm in acme-web')
      expect(wrapper.get('[role="alert"]').text()).toContain('How people answered the possible matches did not load: The platform failed. Reload to try again.')

      fake.answer('GET /v1/stats/proposals', measured(14, 5, 20))
      await wrapper.get('[role="alert"] button').trigger('click')
      await flushPromises()

      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
      expect(lineTexts(wrapper)).toContain('20 possible matches to confirm. Of the 19 people decided, 14 were one finding and 5 were two.')
    })

    it('wait for the measure before any line of matches is drawn, marked as still reading', async () => {
      platform.current = async request => new URL(request.url).pathname === '/v1/stats/proposals' ? new Promise<Response>(() => {}) : fake.fetch(request)
      const wrapper = await card()

      expect(lineTexts(wrapper).filter(line => line.includes('possible'))).toEqual([])
      expect(wrapper.find('[data-loading]').exists()).toBe(true)
    })

    it('stay among the eight lines, however many there are before them', async () => {
      const runs = Array.from({ length: 8 }, (_, index): Item => ({ kind: 'run-refused', project: api, run: index + 1, reason: 'The result is not valid JSON.' }))
      fake.answer('GET /v1/attention', answer(runs))
      const lines = lineTexts(await card())

      expect(lines).toHaveLength(8)
      expect(lines.at(-1)).toContain('20 possible matches to confirm.')
    })

    it('are the project\'s own on a dashboard, which reads no measure', async () => {
      const wrapper = await card({ project: 'acme-payments' })

      expect(lineTexts(wrapper)).toContain('3 possible matches to confirm')
      expect(fake.made('GET /v1/stats/proposals')).toHaveLength(0)
      expect(under(wrapper).exists()).toBe(false)
    })
  })
})
