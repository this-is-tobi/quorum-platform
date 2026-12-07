import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import BrandMark from './BrandMark.vue'

describe('brandMark', () => {
  it('draws three dots, the last an outline', () => {
    const dots = mount(BrandMark).findAll('span > span')

    expect(dots).toHaveLength(3)
    expect(dots[0]!.classes()).toContain('bg-primary-foreground')
    expect(dots[1]!.classes()).toContain('bg-primary-foreground')
    expect(dots[2]!.classes()).toContain('ring-1')
    expect(dots[2]!.classes()).not.toContain('bg-primary-foreground')
  })

  it('is hidden from a screen reader, which hears the words beside it', () => {
    const mark = mount(BrandMark)

    expect(mark.attributes('aria-hidden')).toBe('true')
    expect(mark.text()).toBe('')
  })

  it('takes the classes it is given', () => {
    expect(mount(BrandMark, { props: { class: 'mr-2' } }).classes()).toContain('mr-2')
  })
})
