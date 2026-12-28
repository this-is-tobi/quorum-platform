import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { Toggle } from '.'

describe('toggle', () => {
  // A fill that told the pressed one would sink below a sheet in the dark themes: the edge and the weight say it.
  it('is a quiet pill, the pressed one told by its edge and its weight, not by a fill', () => {
    const classes = mount(Toggle, { props: { variant: 'outline', size: 'sm' } }).get('button').classes()

    expect(classes).toEqual(expect.arrayContaining(['rounded-full', 'h-7', 'border-transparent', 'text-muted-foreground', 'data-[state=on]:border-input', 'data-[state=on]:text-foreground', 'data-[state=on]:font-[650]']))
    expect(classes.filter(name => /shadow|ring|data-\[state=on\]:bg-/.test(name))).toEqual([])
  })
})
