import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { RadioGroup } from '~/components/ui/radio-group'
import ChoiceRow from './ChoiceRow.vue'

afterEach(() => {
  document.body.replaceChildren()
})

describe('choiceRow', () => {
  it('is its radio\'s label, the whole of it, so that a press on its words chooses it', async () => {
    const chosen = ref('')
    const wrapper = mount(defineComponent({
      setup: () => () => h(RadioGroup, { modelValue: chosen.value, 'onUpdate:modelValue': (next: unknown) => {
        chosen.value = String(next)
      } }, () => h(ChoiceRow, { id: 'first', value: 'one' }, () => 'The first answer')),
    }), { attachTo: document.body })
    const row = wrapper.get('label')
    const radio = wrapper.get('[role="radio"]')

    expect(row.attributes('for')).toBe(radio.attributes('id'))
    expect(row.element.contains(radio.element)).toBe(true)
    expect(row.text()).toBe('The first answer')
    await row.get('span:last-child').trigger('click')
    await flushPromises()

    expect(chosen.value).toBe('one')
  })
})
