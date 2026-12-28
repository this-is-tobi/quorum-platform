import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { Empty } from '.'

describe('empty', () => {
  it('is a sheet of its own, with no dashed edge', () => {
    const classes = mount(Empty).classes()

    expect(classes).toContain('qp-sheet')
    expect(classes.filter(name => /^rounded|dashed/.test(name))).toEqual([])
  })

  it('takes no second edge inside a card that asks for none', () => {
    expect(mount(Empty, { props: { class: 'border-0' } }).classes()).toContain('border-0')
  })
})
