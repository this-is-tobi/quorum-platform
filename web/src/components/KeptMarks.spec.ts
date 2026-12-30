import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import KeptMarks from './KeptMarks.vue'

const marks = (kept: number, all: number[]) => mount(KeptMarks, { props: { kept, all } })

describe('keptMarks', () => {
  it('draws a seat for each finding kept while every line can be counted by eye, hidden from a screen reader', () => {
    const drawn = marks(3, [3, 14])

    expect(drawn.findAll('[data-seat]')).toHaveLength(3)
    expect(drawn.findAll('[data-seat]').every(seat => seat.classes('qp-run-seen'))).toBe(true)
    expect(drawn.find('[aria-hidden="true"]').findAll('[data-seat]')).toHaveLength(3)
    expect(drawn.find('[data-bar]').exists()).toBe(false)
  })

  it('draws a bar of its share of the most once one line kept too many, even for a line that kept few', () => {
    const drawn = marks(5, [5, 20])

    expect(drawn.find('[data-seat]').exists()).toBe(false)
    const bar = drawn.find('[data-bar]')
    expect(bar.classes('qp-run-seen')).toBe(true)
    expect(bar.attributes('style')).toBe('width: 25%;')
    expect(drawn.find('[aria-hidden="true"] [data-bar]').exists()).toBe(true)
  })

  it('draws nothing for a line that kept none, in either drawing', () => {
    expect(marks(0, [0, 3]).find('[data-seat], [data-bar]').exists()).toBe(false)
    expect(marks(0, [0, 20]).find('[data-seat], [data-bar]').exists()).toBe(false)
  })
})
