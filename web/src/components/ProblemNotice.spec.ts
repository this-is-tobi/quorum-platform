import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import RunMark from './marks/RunMark.vue'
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

  it('is the drawn failed part: a sheet with the mark of a refusal, the words in the ink and the button after them', () => {
    const wrapper = mount(ProblemNotice, { props: { message: 'It did not load.' } })
    const notice = wrapper.get('[role="alert"]')

    expect(notice.classes()).toEqual(expect.arrayContaining(['qp-sheet', 'flex-wrap', 'px-7', 'py-[1.375rem]', 'text-left']))
    expect(notice.classes().filter(name => name.startsWith('text-destructive'))).toEqual([])
    expect(wrapper.findComponent(RunMark).props('state')).toBe('refused')
    expect(notice.element.lastElementChild?.tagName).toBe('BUTTON')
  })

  it.each([false, true])('keeps its mark at the first line of the words, however many there are, and its button beside the middle (calm: %s)', (calm) => {
    const notice = mount(ProblemNotice, { props: { message: 'It did not load.', calm } }).get('[role="alert"]')
    const said = notice.element.firstElementChild!
    const [mark, words] = [...said.children]

    expect(said.children).toHaveLength(2)
    expect(said.classList).toContain('items-start')
    expect(words?.tagName).toBe('P')
    // The mark is centred in a box as tall as one line: at one line it stands where it stood.
    expect(mark?.classList).toContain('h-[1lh]')
    expect(mark?.querySelector('svg')).not.toBeNull()
    expect(notice.classes()).toContain('items-center')
  })

  it('takes no sheet of its own inside one', () => {
    const classes = mount(ProblemNotice, { props: { message: 'No.', bare: true } }).get('[role="alert"]').classes()

    expect(classes).not.toContain('qp-sheet')
    expect(classes).not.toContain('px-7')
  })

  it('has no button where there is nothing to ask again', () => {
    expect(mount(ProblemNotice, { props: { message: 'No.', reloadable: false } }).find('button').exists()).toBe(false)
  })

  it('offers another way on in the place of Reload where it is given one', () => {
    const wrapper = mount(ProblemNotice, { props: { message: 'No.' }, slots: { action: '<a href="/">Go</a>' } })

    expect(wrapper.find('button').exists()).toBe(false)
    expect(wrapper.get('a').text()).toBe('Go')
  })

  it('wears no mark of a refusal for what is no failure', () => {
    const wrapper = mount(ProblemNotice, { props: { message: 'Your session ended.', calm: true, reloadable: false } })

    expect(wrapper.findComponent(RunMark).exists()).toBe(false)
    expect(wrapper.find('svg.lucide-info').attributes('aria-hidden')).toBe('true')
  })
})

describe('problemNotice whose Reload is pressed', () => {
  afterEach(() => {
    document.body.replaceChildren()
  })

  // A card as the app draws one: its title stays, and the notice, the loading words or what was read stand under it.
  function card(pressed?: () => void) {
    const state = ref<'failed' | 'loading' | 'loaded'>('failed')
    const field = ref(true)
    const host = defineComponent(() => () => h('main', [h('section', [
      field.value ? h('input') : null,
      h('h2', 'Labels'),
      state.value === 'failed'
        ? h(ProblemNotice, { message: 'It did not load.', onReload: () => {
            pressed?.()
            state.value = 'loading'
          } })
        : h('p', state.value),
    ])]))
    const wrapper = mount(host, { attachTo: document.body })
    return {
      state,
      field,
      title: () => wrapper.get('h2').element,
      input: () => wrapper.get('input').element,
      reload: () => wrapper.get('button').element,
      async press() {
        wrapper.get('button').element.focus()
        await wrapper.get('button').trigger('click')
        await flushPromises()
      },
    }
  }

  it('leaves the focus on the title of its card, which is drawn while it loads and once it has', async () => {
    const drawn = card()

    await drawn.press()
    expect(document.activeElement).toBe(drawn.title())

    drawn.state.value = 'loaded'
    await flushPromises()
    expect(document.activeElement).toBe(drawn.title())
  })

  it('gets the focus back on its Reload when the card fails again', async () => {
    const drawn = card()
    await drawn.press()

    drawn.state.value = 'failed'
    await flushPromises()

    expect(document.activeElement).toBe(drawn.reload())
  })

  it('leaves the focus where what heard the press put it, and takes nothing back once that has left', async () => {
    const drawn = card(() => drawn.input().focus())

    await drawn.press()
    drawn.state.value = 'failed'
    await flushPromises()
    expect(document.activeElement).toBe(drawn.input())

    drawn.field.value = false
    await flushPromises()

    expect(document.activeElement).toBe(document.body)
  })
})
