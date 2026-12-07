import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ProblemNotice from './ProblemNotice.vue'

describe('problemNotice', () => {
  it('says what did not load, as the text it is, in an alert', () => {
    const wrapper = mount(ProblemNotice, { props: { message: `Needs attention did not load: ${String.fromCharCode(0x202E)}No. Reload to try again.` } })

    expect(wrapper.find('[role="alert"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('Needs attention did not load: <U+202E>No. Reload to try again.')
  })

  it('asks for a new reading with a button named Reload', async () => {
    const wrapper = mount(ProblemNotice, { props: { message: 'It did not load.' } })
    const button = wrapper.find('button')

    expect(button.text()).toBe('Reload')

    await button.trigger('click')

    expect(wrapper.emitted('reload')).toHaveLength(1)
  })
})
