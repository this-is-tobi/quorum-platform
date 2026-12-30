import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { Skeleton } from '.'

describe('skeleton', () => {
  it('is a bone in the tone of a rule, which breathes unless less motion is asked for', () => {
    const classes = mount(Skeleton).classes()

    expect(classes).toEqual(expect.arrayContaining(['animate-pulse', 'motion-reduce:animate-none', 'rounded-md', 'bg-border/60']))
  })

  it('is still drawn under forced colours, which take a background away', () => {
    expect(mount(Skeleton).classes()).toContain('forced-colors:bg-[GrayText]')
  })
})
