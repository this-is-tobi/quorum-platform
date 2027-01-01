import type { VueWrapper } from '@vue/test-utils'
import type { components } from '~/types/api'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import StateMark from '~/components/marks/StateMark.vue'
import DecidedFirstNotice from './DecidedFirstNotice.vue'

type Decision = components['schemas']['Decision']

const theirs = (extra: Partial<Decision> = {}): Decision => ({ id: 'theirs', axis: 'judgement', value: 'true', createdAt: '2026-12-05T10:00:00Z', decider: { name: 'Ada' }, deciderType: 'person', ...extra })

let mounted: VueWrapper | undefined

afterEach(() => {
  mounted?.unmount()
  mounted = undefined
  document.body.replaceChildren()
})

// The notice where it stands: in a form, over the button that records, in a dialog's box or on a page.
async function standing(first: { theirs?: Decision, pressed: boolean, barred?: boolean }, within: 'dialog' | 'main' = 'main') {
  const Form = defineComponent({
    props: { first: { type: Object, required: true } },
    setup(props) {
      return () => h(within === 'main' ? 'main' : 'div', within === 'main' ? {} : { role: 'dialog', tabindex: -1 }, [
        h('form', [
          h('textarea'),
          h(DecidedFirstNotice, { first: props.first as { theirs?: Decision, pressed: boolean } }),
          h('button', { type: 'submit' }, 'Record'),
        ]),
      ])
    },
  })
  mounted = mount(Form, { props: { first }, attachTo: document.body })
  await flushPromises()
  return mounted
}

const lines = (wrapper: VueWrapper) => wrapper.findAll('[role="alert"] p').map(line => line.text())
const button = () => document.body.querySelector<HTMLButtonElement>('button[type="submit"]')!
const textarea = () => document.body.querySelector<HTMLTextAreaElement>('textarea')!

describe('decidedFirstNotice', () => {
  it('says theirs and what is kept in one alert, with the mark of their judgement', async () => {
    const wrapper = await standing({ theirs: theirs({ value: 'false', reason: 'wrong-claim' }), pressed: true })

    expect(wrapper.findAll('[role="alert"]')).toHaveLength(1)
    expect(lines(wrapper)).toEqual(['Decided meanwhile: false: wrong claim, by Ada.', 'What you wrote is kept. Record it over that decision, or cancel.'])
    expect(wrapper.findComponent(StateMark).props('judgement')).toBe('false')
  })

  it('says theirs alone, and offers nothing, once no press gets past the platform\'s refusal', async () => {
    await standing({ theirs: theirs(), pressed: true, barred: true })
    expect(lines(mounted!)).toEqual(['Decided meanwhile: true, by Ada.'])

    mounted!.unmount()
    await standing({ pressed: true, barred: true })
    expect(lines(mounted!)).toEqual(['This finding was decided meanwhile.'])
  })

  it('draws the name and the words of their decision as the text they are', async () => {
    const hidden = String.fromCharCode(0x202E)
    const wrapper = await standing({ theirs: theirs({ value: 'false', reason: `new${hidden}code`, decider: { name: `A<b>da${hidden}` } }), pressed: true })

    expect(lines(wrapper)[0]).toBe('Decided meanwhile: false: new<U+202E>code, by A<b>da<U+202E>.')
    expect(wrapper.find('[role="alert"] b').exists()).toBe(false)
  })

  it('says that it was decided meanwhile when the platform named no decision', async () => {
    const wrapper = await standing({ pressed: true })

    expect(lines(wrapper)).toEqual(['This finding was decided meanwhile.'])
    expect(wrapper.findComponent(StateMark).exists()).toBe(false)
  })

  it.each(['main', 'dialog'] as const)('gives the button the focus where the press left it nowhere in a %s', async (within) => {
    await standing({ theirs: theirs(), pressed: true }, within)

    expect(document.activeElement).toBe(button())
  })

  it('takes the focus from the dialog\'s own box, where a browser that gives a clicked button none leaves it', async () => {
    const wrapper = await standing({ theirs: theirs(), pressed: false }, 'dialog')
    const box = document.body.querySelector<HTMLElement>('[role="dialog"]')!
    box.focus()

    await wrapper.setProps({ first: { theirs: theirs({ id: 'newer' }), pressed: true } })
    await flushPromises()

    expect(document.activeElement).toBe(button())
  })

  it('leaves a person where they have put the focus, and moves none for a finding that was read again', async () => {
    const wrapper = await standing({ theirs: theirs(), pressed: false })
    expect(document.activeElement).toBe(document.body)

    textarea().focus()
    await wrapper.setProps({ first: { theirs: theirs({ id: 'newer' }), pressed: true } })
    await flushPromises()

    expect(document.activeElement).toBe(textarea())
  })
})
