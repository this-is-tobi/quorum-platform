import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { Badge } from '.'

describe('badge', () => {
  it.each([
    ['judgement', 'undecided', '[&>svg]:text-(--qp-undecided)'],
    ['judgement', 'true', '[&>svg]:text-(--qp-true)'],
    ['judgement', 'not-exploitable', '[&>svg]:text-(--qp-not-exploitable)'],
    ['judgement', 'false', '[&>svg]:text-(--qp-false)'],
    ['status', 'warning', '[&>svg]:text-(--qp-status-warning)'],
    ['status', 'critical', '[&>svg]:text-(--qp-status-critical)'],
  ] as const)('colours the icon of a %s badge of tone %s and keeps the words in the text colour', (variant, tone, icon) => {
    const classes = mount(Badge, { props: { variant, tone } }).classes()

    expect(classes).toContain(icon)
    expect(classes).toContain('text-foreground')
  })

  it('leaves the upstream outline variant as it was', () => {
    expect(mount(Badge, { props: { variant: 'outline' } }).classes()).toContain('text-foreground')
  })
})
