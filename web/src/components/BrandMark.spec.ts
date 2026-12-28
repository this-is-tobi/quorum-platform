import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import BrandMark from './BrandMark.vue'

describe('brandMark', () => {
  it('draws three seats, two taken and the last still to be taken: a ring in the colour of what is undecided', () => {
    const seats = mount(BrandMark).findAll('circle')

    expect(seats).toHaveLength(3)
    expect(seats.map(seat => seat.classes().includes('fill-current'))).toEqual([true, true, false])
    expect(seats[2]!.classes()).toEqual(expect.arrayContaining(['fill-none', 'stroke-(--qp-undecided)']))
  })

  it('holds no style of its own, which the policy forbids', () => {
    expect(mount(BrandMark).html()).not.toContain('style=')
  })

  it('is hidden from a screen reader, which hears the words beside it', () => {
    const mark = mount(BrandMark)

    expect(mark.attributes('aria-hidden')).toBe('true')
    expect(mark.text()).toBe('')
  })

  // The check of the policy in the browser counts every `svg` that does not wear a class of the app's own drawings.
  it('wears the marks\' class', () => {
    expect(mount(BrandMark).classes()).toContain('qp-glyph')
  })

  it('takes the classes it is given', () => {
    expect(mount(BrandMark, { props: { class: 'mr-2' } }).classes()).toContain('mr-2')
  })
})
