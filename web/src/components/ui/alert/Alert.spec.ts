import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { Alert } from '.'

describe('alert', () => {
  // The kit's 90% of --destructive read under 4.5:1: the words of a failure are the colour at full strength.
  it('writes the words of a destructive alert in --destructive at full strength', () => {
    const classes = mount(Alert, { props: { variant: 'destructive' } }).classes()

    expect(classes).toContain('*:data-[slot=alert-description]:text-destructive')
    expect(classes.filter(name => name.includes('text-destructive/'))).toEqual([])
  })
})
