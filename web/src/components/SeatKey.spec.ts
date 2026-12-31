import type { components } from '~/types/api'
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import StateMark from './marks/StateMark.vue'
import SeatKey from './SeatKey.vue'

type OpenGroup = components['schemas']['OpenGroup']

const page = { render: () => null }

const counted = (count: number, q?: string) => ({ count, ...(q === undefined ? {} : { filter: { project: 'acme', q } }) })

const group: OpenGroup = {
  key: 'acme',
  label: 'acme',
  open: counted(34),
  suppressed: counted(3, 'status:open judgement:all suppression:suppressed'),
  undecided: counted(12, 'status:open judgement:undecided'),
  true: counted(7, 'status:open judgement:true'),
  notExploitable: counted(4, 'status:open judgement:not-exploitable'),
  false: counted(8, 'status:open judgement:false'),
  unreviewed: counted(2, 'status:open level:unreviewed judgement:all'),
}

const router = createRouter({
  history: createMemoryHistory(),
  routes: [
    { path: '/', component: page },
    { path: '/projects/:project/findings', name: 'queue', component: page },
  ],
})

const draw = (changes: Partial<OpenGroup> = {}) => mount(SeatKey, { props: { group: { ...group, ...changes } }, global: { plugins: [router] } })

const words = (wrapper: ReturnType<typeof draw>) => wrapper.findAll('li > *').map(entry => entry.text())
const links = (wrapper: ReturnType<typeof draw>) => wrapper.findAll('a').map(link => [link.text(), link.attributes('href')])
const href = (q: string) => router.resolve({ name: 'queue', params: { project: 'acme' }, query: { q } }).href

describe('seatKey', () => {
  it('says each judgement with its count, then what is suppressed and what is unreviewed', () => {
    expect(words(draw())).toEqual(['12 undecided', '7 true', '4 not exploitable', '8 false', '3 suppressed', '2 unreviewed'])
  })

  it('links each count to the queue by the count\'s own filter', () => {
    expect(links(draw())).toEqual([
      ['12 undecided', href('status:open judgement:undecided')],
      ['7 true', href('status:open judgement:true')],
      ['4 not exploitable', href('status:open judgement:not-exploitable')],
      ['8 false', href('status:open judgement:false')],
      ['3 suppressed', href('status:open judgement:all suppression:suppressed')],
      ['2 unreviewed', href('status:open level:unreviewed judgement:all')],
    ])
  })

  it('writes a count of nothing as text, not a link', () => {
    const wrapper = draw({ true: counted(0, 'status:open judgement:true') })

    expect(words(wrapper)).toContain('0 true')
    expect(links(wrapper).map(([name]) => name)).not.toContain('0 true')
  })

  it('writes a count that no filter lists as text', () => {
    const wrapper = draw({ notExploitable: counted(4) })

    expect(words(wrapper)).toContain('4 not exploitable')
    expect(links(wrapper).map(([name]) => name)).not.toContain('4 not exploitable')
  })

  it('leaves out what is suppressed and unreviewed where there is none', () => {
    const wrapper = draw({ suppressed: counted(0), unreviewed: counted(0) })

    expect(words(wrapper)).toEqual(['12 undecided', '7 true', '4 not exploitable', '8 false'])
  })

  it('says one of the two alone', () => {
    expect(words(draw({ unreviewed: counted(0) })).slice(4)).toEqual(['3 suppressed'])
    expect(words(draw({ suppressed: counted(0) })).slice(4)).toEqual(['2 unreviewed'])
  })

  it('keys each judgement by the mark its seats wear, and the others by none', () => {
    expect(draw().findAllComponents(StateMark).map(mark => mark.props('judgement'))).toEqual(['undecided', 'true', 'not-exploitable', 'false'])
  })

  it('writes a count as the app does, in groups of three digits', () => {
    expect(words(draw({ undecided: counted(1240) }))[0]).toBe('1,240 undecided')
  })

  // On a phone nothing hovers: what is a link shows it at rest, and what is none does not look like one.
  it('underlines the words of each link at rest, and of nothing else', () => {
    const wrapper = draw({ true: counted(0, 'status:open judgement:true') })
    const underlined = wrapper.findAll('li > *').filter(entry => entry.find('.underline').exists())

    expect(underlined.map(entry => entry.text())).toEqual(links(wrapper).map(([name]) => name))
    expect(underlined).toHaveLength(5)
  })

  it('gives each link a target of 24px', () => {
    for (const link of draw().findAll('a')) {
      expect(link.classes()).toContain('min-h-6')
    }
  })
})
