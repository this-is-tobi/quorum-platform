import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { Empty, EmptyTitle } from '.'

describe('empty', () => {
  it('is a sheet of its own, with no dashed edge', () => {
    const classes = mount(Empty).classes()

    expect(classes).toContain('qp-sheet')
    expect(classes.filter(name => /^rounded|dashed/.test(name))).toEqual([])
  })

  it('is spaced as the drawn empty list, its title a card\'s heading', () => {
    expect(mount(Empty).classes()).toEqual(expect.arrayContaining(['gap-4', 'px-7', 'pt-[3.25rem]', 'pb-12']))
    expect(mount(EmptyTitle).classes()).toContain('qp-heading')
  })

  it('takes no second edge inside a card that asks for none', () => {
    expect(mount(Empty, { props: { class: 'border-0' } }).classes()).toContain('border-0')
  })
})
