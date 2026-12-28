import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { Badge } from '.'

describe('badge', () => {
  it.each([
    ['judgement'],
    ['status'],
  ] as const)('draws a %s badge as a pill with a control\'s edge and its words in the text colour', (variant) => {
    const classes = mount(Badge, { props: { variant } }).classes()

    expect(classes).toEqual(expect.arrayContaining(['rounded-full', 'border-[1.5px]', 'border-input', 'text-foreground']))
  })

  it('leaves a judgement\'s mark at the size and in the colour it is drawn with', () => {
    const classes = mount(Badge, { props: { variant: 'judgement' } }).classes()

    expect(classes).toContain('[&>svg]:size-3.5')
    expect(classes.filter(name => name.startsWith('[&>svg]:text-'))).toEqual([])
  })

  it.each([
    ['status', 'warning', '[&>svg]:text-(--qp-undecided)'],
    ['status', 'critical', '[&>svg]:text-(--qp-true)'],
  ] as const)('colours the icon of a %s badge of tone %s and keeps the words in the text colour', (variant, tone, icon) => {
    const classes = mount(Badge, { props: { variant, tone } }).classes()

    expect(classes).toContain(icon)
    expect(classes).toContain('text-foreground')
  })

  // The same white text on the same background as the destructive button's: the dark themes darken it under the pointer.
  it('darkens a destructive badge that is a link under the pointer in the dark themes, where the kit\'s lightening fails contrast', () => {
    const classes = mount(Badge, { props: { variant: 'destructive' } }).classes()

    expect(classes).toContain('dark:[a&]:hover:bg-destructive/50')
    expect(classes).toContain('[a&]:hover:bg-destructive/90')
  })

  it('leaves the upstream outline variant as it was', () => {
    expect(mount(Badge, { props: { variant: 'outline' } }).classes()).toContain('text-foreground')
  })
})
