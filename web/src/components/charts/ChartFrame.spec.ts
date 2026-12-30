import type { VueWrapper } from '@vue/test-utils'
import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ProblemNotice from '~/components/ProblemNotice.vue'
import { anyPathRouter } from '~/test/router'
import ChartFrame from './ChartFrame.vue'

type Props = InstanceType<typeof ChartFrame>['$props']

const base: Props = {
  title: 'Open findings by Judgement',
  description: 'security has the most undecided findings: 7 of 13 open.',
  caption: 'Open findings whose last occurrence was kept or unreviewed.',
  asOf: '2026-12-07T14:02:00',
  state: 'ready',
  plotHeight: 180,
}

const mounted: VueWrapper[] = []

function mountFrame(props: Partial<Props> = {}) {
  const wrapper = mount(ChartFrame, {
    props: { ...base, ...props },
    slots: { chart: '<p data-test="plot">the plot</p>', table: '<p data-test="rows">the rows</p>', actions: '<button type="button">Pick</button>' },
    global: { plugins: [anyPathRouter()] },
    attachTo: document.body,
  })
  mounted.push(wrapper)
  return wrapper
}

describe('chartFrame', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    mounted.splice(0).forEach(wrapper => wrapper.unmount())
    vi.useRealTimers()
  })

  it('titles the card with a heading and draws the actions beside it', () => {
    const wrapper = mountFrame()

    expect(wrapper.find('h2').text()).toBe('Open findings by Judgement')
    expect(wrapper.text()).toContain('Pick')
  })

  it('switches between the chart and the table with a group of two toggles in words, the chart pressed first', async () => {
    const wrapper = mountFrame()
    const group = wrapper.find('[data-slot="toggle-group"]')
    const items = wrapper.findAll('[data-slot="toggle-group-item"]')

    expect(group.attributes('role')).toBe('group')
    expect(group.attributes('aria-label')).toBe('Open findings by Judgement: view')
    expect(items.map(item => item.text())).toEqual(['Chart', 'Table'])
    expect(items.map(item => item.attributes('aria-pressed'))).toEqual(['true', 'false'])
    expect(group.find('svg').exists()).toBe(false)

    await items[1]?.trigger('click')

    expect(wrapper.find('[data-test="plot"]').exists()).toBe(false)
    expect(wrapper.find('[role="figure"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="rows"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-slot="toggle-group-item"]').map(item => item.attributes('aria-pressed'))).toEqual(['false', 'true'])

    await wrapper.findAll('[data-slot="toggle-group-item"]')[0]?.trigger('click')

    expect(wrapper.find('[data-test="plot"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="rows"]').exists()).toBe(false)
  })

  it('draws the switch after the heading, at the right of its line', () => {
    const actions = mountFrame().find('header > h2 + div')

    expect(actions.find('[data-slot="toggle-group"]').exists()).toBe(true)
    expect(actions.classes()).toContain('ml-auto')
  })

  it('keeps a view chosen when its toggle is pressed again', async () => {
    const wrapper = mountFrame()

    await wrapper.findAll('[data-slot="toggle-group-item"]')[0]?.trigger('click')

    expect(wrapper.find('[data-test="plot"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-slot="toggle-group-item"]')[0]?.attributes('aria-pressed')).toBe('true')
  })

  it('draws the plot as an image labelled by the title and described by a sentence a reader hears', () => {
    const wrapper = mountFrame()
    const plot = wrapper.find('[role="figure"]')
    const description = wrapper.find(`#${plot.attributes('aria-describedby')}`)

    expect(plot.attributes('aria-label')).toBe(wrapper.find('h2').text())
    expect(plot.find('[data-test="plot"]').exists()).toBe(true)
    expect(description.text()).toBe('security has the most undecided findings: 7 of 13 open.')
    expect(description.classes()).toContain('sr-only')
  })

  it('names the card and the plot by the title\'s own words, as the text they are, and never by a reference to the heading', () => {
    const wrapper = mountFrame({ title: `Open findings of ${String.fromCharCode(0x202E)}acme` })
    const card = wrapper.find('section')

    expect(card.attributes('aria-label')).toBe('Open findings of <U+202E>acme')
    expect(card.attributes('aria-label')).toBe(wrapper.find('h2').text())
    expect(wrapper.find('[role="figure"]').attributes('aria-label')).toBe('Open findings of <U+202E>acme')
    expect(wrapper.find('section').element.querySelectorAll('[aria-labelledby]')).toHaveLength(0)
    expect(card.attributes('aria-labelledby')).toBeUndefined()
  })

  it('writes the caption under the plot and under the table', async () => {
    const wrapper = mountFrame()
    const caption = () => wrapper.find('.qp-caption')

    expect(caption().text()).toBe('Open findings whose last occurrence was kept or unreviewed.')
    expect(caption().classes()).toEqual(expect.arrayContaining(['text-sm', 'text-muted-foreground']))
    expect(wrapper.find('[data-test="plot"]').element.compareDocumentPosition(caption().element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()

    await wrapper.findAll('[data-slot="toggle-group-item"]')[1]?.trigger('click')

    expect(caption().exists()).toBe(true)
  })

  it('writes the title, the description and the caption through the shown text', () => {
    const hostile = `x${String.fromCharCode(0x202E)}y`
    const wrapper = mountFrame({ title: hostile, description: hostile, caption: hostile })

    expect(wrapper.find('h2').text()).toBe('x<U+202E>y')
    expect(wrapper.find('.sr-only').text()).toBe('x<U+202E>y')
    expect(wrapper.find('.qp-caption').text()).toBe('x<U+202E>y')
  })

  it('draws the legend above the plot from two entries, and not for one', () => {
    const two = mountFrame({ legend: [{ mark: 'whole', label: 'whole' }, { mark: 'part', label: 'in part' }] })
    const one = mountFrame({ legend: [{ mark: 'count', label: 'count' }] })

    expect(two.findAll('.qp-legend li')).toHaveLength(2)
    expect(two.find('.qp-legend').element.compareDocumentPosition(two.find('[role="figure"]').element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(one.find('.qp-legend').exists()).toBe(false)
  })

  it('holds an empty polite region while a load is young, then a skeleton of the plot\'s height and its words', async () => {
    const wrapper = mountFrame({ state: 'loading' })

    vi.advanceTimersByTime(299)
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[role="status"]').exists()).toBe(true)
    expect(wrapper.find('[role="status"]').text()).toBe('')
    expect(wrapper.find('.qp-skeleton').exists()).toBe(false)
    expect(wrapper.find('[role="figure"]').exists()).toBe(false)

    vi.advanceTimersByTime(1)
    await wrapper.vm.$nextTick()

    expect(wrapper.find('.qp-skeleton').attributes('height')).toBe('180')
    expect(wrapper.find('[role="status"]').text()).toBe('Loading open findings by judgement…')
  })

  it('forgets a slow load when the data arrives, and starts again for the next', async () => {
    const wrapper = mountFrame({ state: 'loading' })
    vi.advanceTimersByTime(300)
    await wrapper.vm.$nextTick()

    await wrapper.setProps({ state: 'ready' })
    expect(wrapper.find('.qp-skeleton').exists()).toBe(false)
    expect(wrapper.find('[data-test="plot"]').exists()).toBe(true)

    await wrapper.setProps({ state: 'loading' })
    expect(wrapper.find('.qp-skeleton').exists()).toBe(false)
    vi.advanceTimersByTime(300)
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.qp-skeleton').exists()).toBe(true)
  })

  it('says a failure in an alert with a button that asks again', async () => {
    const wrapper = mountFrame({ state: 'error', error: 'The chart did not load: the platform is down. Reload to try again.' })

    expect(wrapper.find('[role="alert"]').text()).toContain('The chart did not load: the platform is down. Reload to try again.')
    expect(wrapper.find('[data-test="plot"]').exists()).toBe(false)

    await wrapper.findAll('button').find(button => button.text() === 'Reload')?.trigger('click')

    expect(wrapper.emitted('reload')).toHaveLength(1)
  })

  it('says an empty chart with its title, its words and a link to what fills it', () => {
    const wrapper = mountFrame({ state: 'empty', empty: { title: 'No run yet', description: 'Upload a result to see it here.', action: { label: 'Upload a result', to: '/p/acme/upload' } } })
    const link = wrapper.find('a[href="/p/acme/upload"]')

    expect(wrapper.find('[data-slot="empty"]').text()).toContain('No run yet')
    // The card is a sheet already: an empty state inside it draws no second edge.
    expect(wrapper.find('[data-slot="empty"]').classes()).toContain('border-0')
    expect(wrapper.find('[data-slot="empty-icon"]').exists()).toBe(true)
    expect(wrapper.find('[data-slot="empty"]').text()).toContain('Upload a result to see it here.')
    expect(link.text()).toBe('Upload a result')
    expect(wrapper.find('[data-test="plot"]').exists()).toBe(false)
  })

  it('says an empty chart that has no action without one', () => {
    const wrapper = mountFrame({ state: 'empty', empty: { title: 'Nothing', description: 'Nothing here.' } })

    expect(wrapper.find('[data-slot="empty"] a').exists()).toBe(false)
  })

  it('says an empty chart that has only a title, without a sentence under it', () => {
    const wrapper = mountFrame({ state: 'empty', empty: { title: 'No run yet in any project.', action: { label: 'Upload a result', to: '/upload' } } })

    expect(wrapper.find('[data-slot="empty"]').text()).toBe('No run yet in any project.Upload a result')
    expect(wrapper.find('[data-slot="empty-description"]').exists()).toBe(false)
  })

  it('offers no view switch while there is no chart to switch', () => {
    expect(mountFrame({ state: 'error', error: 'x' }).find('[data-slot="toggle-group"]').exists()).toBe(false)
    expect(mountFrame({ state: 'loading' }).find('[data-slot="toggle-group"]').exists()).toBe(false)
  })

  it('says when its figures were read as the title\'s native title, which is no tab stop', () => {
    const title = mountFrame().find('h2')

    expect(title.attributes('title')).toBe('as of 14:02')
    expect(title.attributes('tabindex')).toBeUndefined()
  })

  it('says nothing of a time while the figures have none, never NaN', () => {
    const title = mountFrame({ asOf: '', state: 'loading' }).find('h2')

    expect(title.attributes('title')).toBeUndefined()
    expect(title.html()).not.toContain('NaN')
  })

  it('is a sheet with a second-level heading, unless it stands in a part that says where its sheet is', () => {
    const card = mountFrame()
    expect(card.find('section').classes()).toContain('qp-sheet')
    expect(card.find('h2').exists()).toBe(true)

    const inside = mountFrame({ level: 'h3', surface: 'none' })
    expect(inside.find('.qp-sheet').exists()).toBe(false)
    expect(inside.find('h2').exists()).toBe(false)
    expect(inside.find('h3').text()).toBe('Open findings by Judgement')

    const plot = mountFrame({ surface: 'plot' })
    expect(plot.find('section').classes()).not.toContain('qp-sheet')
    expect(plot.find('.qp-sheet [role="figure"]').exists()).toBe(true)
    expect(plot.find('.qp-sheet header').exists()).toBe(false)
    expect(plot.find('.qp-sheet .qp-caption').exists()).toBe(false)
  })

  it.each([
    ['card', true],
    ['plot', true],
    ['within', true],
    ['none', false],
  ] as const)('draws one edge around what failed or has nothing, never a sheet in a sheet: %s', (surface, inSheet) => {
    const failed = mountFrame({ surface, state: 'error', error: 'It did not load.' })
    expect(failed.findComponent(ProblemNotice).props('bare')).toBe(inSheet)
    expect(failed.findAll('.qp-sheet .qp-sheet')).toHaveLength(0)

    const empty = mountFrame({ surface, state: 'empty', empty: { title: 'Nothing' } })
    expect(empty.get('[data-slot="empty"]').classes().includes('border-0')).toBe(inSheet)
  })

  it('keeps the lead under the heading in every state, so that what it holds can still be used', () => {
    const wrapper = mount(ChartFrame, {
      props: { ...base, state: 'empty', empty: { title: 'Nothing' } },
      slots: { lead: '<p data-test="lead">read this <select></select></p>' },
      global: { plugins: [anyPathRouter()] },
    })
    mounted.push(wrapper)

    expect(wrapper.find('header + [data-test="lead"]').exists()).toBe(true)
  })

  it('says it is loading in the words it is given, when its title would not read as what is loading', async () => {
    const wrapper = mountFrame({ state: 'loading', waiting: 'the findings by profile' })

    await vi.advanceTimersByTimeAsync(300)

    expect(wrapper.find('[role="status"]').text()).toBe('Loading the findings by profile…')
  })
})
