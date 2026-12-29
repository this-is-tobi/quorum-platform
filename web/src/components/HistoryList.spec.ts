import type { components } from '~/types/api'
import { flushPromises, mount as mountWith } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import HistoryList from './HistoryList.vue'

type Item = components['schemas']['HistoryItem']

const item = (run: number, extra: Partial<Item> = {}): Item => ({ run, file: 'src/a.ts', state: 'found', list: 'kept', ...extra })
const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/projects/:project/runs/:run', name: 'run', component: { render: () => null } }] })
function mount(component: typeof HistoryList, options: { props: { runs: number, items: Item[] }, attachTo?: HTMLElement }) {
  return mountWith(component, { ...options, props: { project: 'example-project', ...options.props }, global: { plugins: [router] } })
}
const lines = (wrapper: ReturnType<typeof mountWith>) => wrapper.findAll('li').map(li => li.text())

afterEach(() => {
  document.body.replaceChildren()
})

describe('historyList', () => {
  it('says each run in 0.1.0\'s words, the newest first', () => {
    const wrapper = mount(HistoryList, { props: { runs: 4, items: [item(12), item(13), item(15, { state: 'no-evidence', why: 'gap', reason: 'research-failed' }), item(16, { state: 'not-seen' })] } })

    expect(lines(wrapper)).toEqual([
      '#16 not seen (src/a.ts reviewed whole)',
      expect.stringMatching(/^#15 not seen, src\/a\.ts had a gap \(.+\), so no evidence$/),
      '#13 found',
      '#12 found',
    ])
  })

  it('fills the dot of a run that found the finding and leaves the others hollow', () => {
    const wrapper = mount(HistoryList, { props: { runs: 2, items: [item(1), item(2, { state: 'not-seen' })] } })

    const [seen, found] = wrapper.findAll('li')
    expect(seen!.classes()).toContain('before:bg-background')
    expect(found!.classes()).toContain('before:bg-foreground')
  })

  it('tells the two dots apart under forced colours by system colours, which keep a fill that says something', () => {
    const wrapper = mount(HistoryList, { props: { runs: 2, items: [item(1), item(2, { state: 'not-seen' })] } })

    const [seen, found] = wrapper.findAll('li')
    expect(found!.classes()).toContain('forced-colors:before:bg-[CanvasText]')
    expect(seen!.classes()).toContain('forced-colors:before:bg-[Canvas]')
  })

  it('shows the first ten runs, then Show all <r> runs shows the rest and puts the focus on the first it added', async () => {
    const items = Array.from({ length: 14 }, (_, index) => item(index + 1))
    const wrapper = mount(HistoryList, { props: { runs: 14, items }, attachTo: document.body })
    expect(lines(wrapper)).toHaveLength(10)
    expect(lines(wrapper)[0]).toBe('#14 found')
    expect(lines(wrapper)[9]).toBe('#5 found')
    wrapper.get<HTMLElement>('button').element.focus()

    expect(wrapper.get('button').text()).toBe('Show all 14 runs')
    await wrapper.get('button').trigger('click')
    await flushPromises()

    expect(lines(wrapper)).toHaveLength(14)
    expect(lines(wrapper)[13]).toBe('#1 found')
    expect(wrapper.find('button').exists()).toBe(false)
    expect(document.activeElement).toBe(wrapper.findAll('li')[10]!.element)
  })

  it('offers no button for ten runs or fewer', () => {
    const wrapper = mount(HistoryList, { props: { runs: 10, items: Array.from({ length: 10 }, (_, index) => item(index + 1)) } })

    expect(wrapper.find('button').exists()).toBe(false)
  })

  it('links each run to its page, named by its number, and draws a path in mono', () => {
    const wrapper = mount(HistoryList, { props: { runs: 2, items: [item(3, { state: 'not-seen' }), item(12)] } })

    const [newest, oldest] = wrapper.findAll('li')
    expect(newest!.get('a').attributes('href')).toBe('/projects/example-project/runs/12')
    expect(newest!.get('a').text()).toBe('#12')
    expect(newest!.findAll('.font-mono')).toHaveLength(0)
    expect(oldest!.get('a').attributes('href')).toBe('/projects/example-project/runs/3')
    expect(oldest!.findAll('a')).toHaveLength(1)
    expect(oldest!.findAll('.font-mono').map(path => path.text())).toEqual(['src/a.ts'])
  })

  it('draws a run\'s link as the finding page\'s other links are drawn, underlined in the link\'s colour', () => {
    const wrapper = mount(HistoryList, { props: { runs: 1, items: [item(24)] } })

    expect(wrapper.get('a').classes()).toEqual(expect.arrayContaining(['text-link', 'underline']))
  })

  it('draws a path and a scanner\'s name as the text they are', () => {
    const wrapper = mount(HistoryList, { props: { runs: 1, items: [item(3, { state: 'not-seen', file: `src/a${String.fromCharCode(0x202E)}.ts` })] } })

    expect(wrapper.text()).toContain('src/a<U+202E>.ts')
  })
})
