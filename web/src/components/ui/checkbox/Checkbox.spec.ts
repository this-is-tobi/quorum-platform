import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { Checkbox } from '.'

describe('checkbox', () => {
  it('draws a check when checked and a minus when it holds part of a selection', () => {
    const checked = mount(Checkbox, { props: { modelValue: true } })
    const partial = mount(Checkbox, { props: { modelValue: 'indeterminate' } })

    expect(checked.find('svg').classes()).toContain('lucide-check')
    expect(partial.find('svg').classes()).toContain('lucide-minus')
  })
})
