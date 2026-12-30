import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import CodeField from './CodeField.vue'

const field = (props: Record<string, unknown> = {}, attrs: Record<string, unknown> = {}) => mount(CodeField, { props: { id: 'code', label: 'One-time code', modelValue: '', ...props }, attrs })

describe('codeField', () => {
  it('is a labelled field of 300 px by 58 px at the most, its letters in the code\'s face, spaced and centred', () => {
    const wrapper = field()
    const input = wrapper.get('input')

    expect(wrapper.get('label').attributes('for')).toBe('code')
    expect(wrapper.get('label').text()).toBe('One-time code')
    expect(input.attributes('id')).toBe('code')
    expect(input.classes()).toEqual(expect.arrayContaining(['h-[3.625rem]', 'max-w-[18.75rem]', 'text-center', 'font-mono', 'tracking-[.14em]', 'uppercase']))
  })

  it('lets its letters and its sides narrow with the room, so that a whole code is seen on a phone with large letters', () => {
    expect(field().get('input').classes()).toEqual(expect.arrayContaining([
      'px-[min(1rem,2cqw)]',
      'text-[length:clamp(0.75rem,7cqw,1.4375rem)]',
      'md:text-[length:clamp(0.75rem,7cqw,1.4375rem)]',
    ]))
  })

  it('cuts nothing a person pastes unless the page says so, and takes what the page says of the field', () => {
    expect(field().get('input').attributes('maxlength')).toBeUndefined()
    const input = field({}, { autocomplete: 'off', autocapitalize: 'characters', spellcheck: 'false', maxlength: '9', required: '' }).get('input')

    expect(input.attributes()).toMatchObject({ autocomplete: 'off', autocapitalize: 'characters', spellcheck: 'false', maxlength: '9', required: '' })
  })

  it('is described by its help, and by a problem before it, which the field then names as invalid', async () => {
    const wrapper = field({ help: '8 letters; the dash is optional.' })
    const input = wrapper.get('input')
    expect(wrapper.get('#code-help').text()).toBe('8 letters; the dash is optional.')
    expect(input.attributes('aria-describedby')).toBe('code-help')
    expect(input.attributes('aria-invalid')).toBeUndefined()

    await wrapper.setProps({ error: `No ${String.fromCharCode(0x202E)}code.` })

    expect(wrapper.get('#code-error').text()).toBe('No <U+202E>code.')
    expect(input.attributes('aria-describedby')).toBe('code-error code-help')
    expect(input.attributes('aria-invalid')).toBe('true')
  })

  it('has neither help nor description where there is neither', () => {
    const wrapper = field()

    expect(wrapper.find('[data-slot="field-description"]').exists()).toBe(false)
    expect(wrapper.get('input').attributes('aria-describedby')).toBeUndefined()
  })

  it('gives the page what is typed, and the field itself to take the focus', async () => {
    const wrapper = field()

    await wrapper.get('input').setValue('WDJB-MJHT')

    expect(wrapper.emitted('update:modelValue')).toEqual([['WDJB-MJHT']])
    expect((wrapper.vm as unknown as { element: HTMLElement }).element).toBe(wrapper.get('input').element)
  })
})
