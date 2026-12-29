import type { JudgedCounts } from '~/lib/seats'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { mount } from '@vue/test-utils'
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import StateBar from './StateBar.vue'

const counts: JudgedCounts = { undecided: 61, true: 22, 'not-exploitable': 9, false: 48 }

function draw(props: Partial<{ counts: JudgedCounts, max: number, label: string }> = {}) {
  return mount(StateBar, { props: { counts, max: 280, label: 'apps/checkout/', ...props }, attachTo: document.body })
}

const pieces = (wrapper: ReturnType<typeof draw>) => wrapper.findAll('[role="img"] > span')
const styleOf = (element: Element) => (element as HTMLElement).style

describe('stateBar', () => {
  // The bar's measures are in the charts' stylesheet, which the page loads and a component's mount does not.
  const sheet = document.createElement('style')
  beforeAll(() => {
    sheet.textContent = readFileSync(join(import.meta.dirname, '../styles/charts.css'), 'utf8')
    document.head.append(sheet)
  })
  afterAll(() => sheet.remove())

  it('is as wide as its total over the maximum, and never wider than its place', () => {
    expect(styleOf(draw().element).width).toBe('50%')
    expect(styleOf(draw({ max: 100 }).element).width).toBe('100%')
    expect(styleOf(draw({ max: 0 }).element).width).toBe('0%')
  })

  it('is one image with its name, in which nothing takes the focus', () => {
    const wrapper = draw()

    expect(wrapper.attributes('role')).toBe('img')
    expect(wrapper.attributes('aria-label')).toBe('apps/checkout/')
    expect(wrapper.find('a, button, [tabindex]').exists()).toBe(false)
  })

  it('draws a piece for each judgement it holds, in the order of the seats, as wide as its count', () => {
    const wrapper = draw({ counts: { ...counts, true: 0 } })

    expect(pieces(wrapper).map(piece => piece.classes())).toEqual([
      ['qp-sw', 'qp-sw-undecided'],
      ['qp-sw', 'qp-sw-not-exploitable'],
      ['qp-sw', 'qp-sw-false'],
    ])
    expect(pieces(wrapper).map(piece => styleOf(piece.element).flexGrow)).toEqual(['61', '9', '48'])
  })

  it('says each piece\'s count under the pointer', () => {
    expect(pieces(draw()).map(piece => piece.attributes('title'))).toEqual(['61 undecided', '22 true', '9 not exploitable', '48 false'])
  })

  // Nothing is laid out here: how wide such a piece is drawn is the browser suite's to measure.
  it('gives a judgement with one finding in 1,000 a piece of its own, in its own paint', () => {
    const wrapper = draw({ counts: { undecided: 999, true: 1, 'not-exploitable': 0, false: 0 }, max: 1000 })

    const [, one] = pieces(wrapper)
    expect(one!.classes()).toEqual(['qp-sw', 'qp-sw-true'])
    expect(styleOf(one!.element).flexGrow).toBe('1')
    expect(one!.attributes('title')).toBe('1 true')
  })

  it('draws nothing where there is nothing, not an image with no piece in it', () => {
    expect(draw({ counts: { undecided: 0, true: 0, 'not-exploitable': 0, false: 0 } }).find('[role="img"]').exists()).toBe(false)
  })

  it('keeps its own paint under forced colours, where its pieces are told apart by their patterns', () => {
    expect(getComputedStyle(draw().element).forcedColorAdjust).toBe('none')
  })
})
