import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { Progress } from '.'

describe('progress', () => {
  it('moves its indicator by an object style, which is set through the CSSOM and so under the policy', () => {
    const indicator = mount(Progress, { props: { modelValue: 40 } }).find('[data-slot="progress-indicator"]')

    expect((indicator.element as HTMLElement).style.transform).toBe('translateX(-60%)')
  })
})
