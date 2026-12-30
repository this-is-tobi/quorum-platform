import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useAnnouncer } from '~/composables/useAnnouncer'
import CopyButton from './CopyButton.vue'

const writeText = vi.fn<(text: string) => Promise<void>>()

function clipboard(given: unknown) {
  Object.defineProperty(navigator, 'clipboard', { value: given, configurable: true })
}

const mounted = () => mount(CopyButton, { props: { text: 'sso.example.com · 6f1c9a02b4d1e8a2', name: 'Copy Ada\'s identity' } })
const settle = () => vi.advanceTimersByTimeAsync(0)

beforeEach(() => {
  vi.useFakeTimers()
  writeText.mockReset()
  writeText.mockResolvedValue(undefined)
  clipboard({ writeText })
  useAnnouncer().reset()
})

afterEach(() => {
  vi.useRealTimers()
  clipboard(undefined)
})

describe('copyButton', () => {
  it('says Copy, and names what it copies in a name that begins with that word', () => {
    const button = mounted().get('button')

    expect(button.text()).toBe('Copy')
    expect(button.attributes('aria-label')).toBe('Copy Ada\'s identity')
    expect(button.attributes('aria-label')!.startsWith(button.text())).toBe(true)
  })

  it('copies the whole text, says Copied. once in the live region and beside the button, and shows a check', async () => {
    const wrapper = mounted()

    await wrapper.get('button').trigger('click')
    await settle()

    expect(writeText).toHaveBeenCalledExactlyOnceWith('sso.example.com · 6f1c9a02b4d1e8a2')
    expect(useAnnouncer().message.value).toBe('Copied.')
    const beside = wrapper.get('[aria-hidden="true"]:not(svg)')
    expect(beside.text()).toBe('Copied.')
    expect(wrapper.find('svg.lucide-check').exists()).toBe(true)
    expect(wrapper.find('svg.lucide-copy').exists()).toBe(false)
    expect(wrapper.get('button').attributes('aria-label')).toBe('Copy Ada\'s identity')
  })

  it('takes the words and the check away after two seconds, and the sentence from the region', async () => {
    const wrapper = mounted()
    await wrapper.get('button').trigger('click')
    await settle()

    await vi.advanceTimersByTimeAsync(1999)
    expect(wrapper.text()).toContain('Copied.')

    await vi.advanceTimersByTimeAsync(1)
    expect(wrapper.text()).toBe('Copy')
    expect(wrapper.find('svg.lucide-copy').exists()).toBe(true)
    expect(useAnnouncer().message.value).toBe('')
  })

  it('leaves a sentence of another in the region when its own time is up', async () => {
    const wrapper = mounted()
    await wrapper.get('button').trigger('click')
    await settle()
    useAnnouncer().say('Theme is now dark.')

    await vi.advanceTimersByTimeAsync(2000)

    expect(useAnnouncer().message.value).toBe('Theme is now dark.')
  })

  it('says again a copy that follows another, the region having been emptied between them', async () => {
    const wrapper = mounted()
    await wrapper.get('button').trigger('click')
    await settle()
    await vi.advanceTimersByTimeAsync(2000)

    await wrapper.get('button').trigger('click')
    await settle()

    expect(useAnnouncer().message.value).toBe('Copied.')
    expect(wrapper.text()).toContain('Copied.')
  })

  it('starts the two seconds again at a second press, which the first one\'s end does not cut short', async () => {
    const wrapper = mounted()
    await wrapper.get('button').trigger('click')
    await settle()
    await vi.advanceTimersByTimeAsync(1500)
    await wrapper.get('button').trigger('click')
    await settle()

    await vi.advanceTimersByTimeAsync(1500)

    expect(wrapper.text()).toContain('Copied.')
  })

  it('says it was not copied where the browser gives no clipboard, which plain HTTP does not', async () => {
    clipboard(undefined)
    const wrapper = mounted()

    await wrapper.get('button').trigger('click')
    await settle()

    expect(useAnnouncer().message.value).toBe('Not copied: select the identity and copy it.')
    expect(wrapper.text()).toContain('Not copied: select the identity and copy it.')
    expect(wrapper.find('[aria-hidden="true"]:not(svg)').exists()).toBe(false)
    expect(wrapper.find('svg.lucide-check').exists()).toBe(false)
  })

  it('names what it was to copy where it says it did not, as the page that draws it says it is called', async () => {
    clipboard(undefined)
    const wrapper = mount(CopyButton, { props: { text: 'gh api repos/example/project', name: 'Copy the command', what: 'the command' } })

    await wrapper.get('button').trigger('click')
    await settle()

    expect(useAnnouncer().message.value).toBe('Not copied: select the command and copy it.')
    expect(wrapper.text()).toContain('Not copied: select the command and copy it.')
  })

  it('keeps the failure beside the button, named by it, long after the two seconds a success has', async () => {
    clipboard(undefined)
    const wrapper = mounted()
    await wrapper.get('button').trigger('click')
    await settle()

    await vi.advanceTimersByTimeAsync(60_000)

    const words = wrapper.get('span[id]')
    expect(words.text()).toBe('Not copied: select the identity and copy it.')
    expect(wrapper.get('button').attributes('aria-describedby')).toBe(words.attributes('id'))
    expect(words.attributes('id')).toBeTruthy()
    expect(vi.getTimerCount()).toBe(0)
  })

  it('names nothing by the failure while there is none, and clears it at the next press, which says Copied. when it works', async () => {
    clipboard(undefined)
    const wrapper = mounted()
    expect(wrapper.get('button').attributes('aria-describedby')).toBeUndefined()
    await wrapper.get('button').trigger('click')
    await settle()
    clipboard({ writeText })

    await wrapper.get('button').trigger('click')
    await settle()

    expect(wrapper.text()).not.toContain('Not copied')
    expect(wrapper.get('button').attributes('aria-describedby')).toBeUndefined()
    expect(useAnnouncer().message.value).toBe('Copied.')
  })

  it('empties the region of a failure at the next press, so that a second failure is heard again', async () => {
    clipboard(undefined)
    const wrapper = mounted()
    await wrapper.get('button').trigger('click')
    await settle()
    expect(useAnnouncer().message.value).toBe('Not copied: select the identity and copy it.')
    writeText.mockImplementation(() => new Promise(() => {}))
    clipboard({ writeText })

    await wrapper.get('button').trigger('click')

    expect(useAnnouncer().message.value).toBe('')
    expect(wrapper.text()).toBe('Copy')
  })

  it('says it was not copied where the browser refuses', async () => {
    writeText.mockRejectedValue(new DOMException('denied', 'NotAllowedError'))
    const wrapper = mounted()

    await wrapper.get('button').trigger('click')
    await settle()

    expect(useAnnouncer().message.value).toBe('Not copied: select the identity and copy it.')
    expect(wrapper.text()).toContain('Not copied: select the identity and copy it.')
  })

  it('leaves no timer behind when it is taken away', async () => {
    const wrapper = mounted()
    await wrapper.get('button').trigger('click')
    await settle()

    wrapper.unmount()

    expect(vi.getTimerCount()).toBe(0)
  })

  it('is the button the page asks for, its answers on a line of their own under the buttons where the page has them so', async () => {
    const wrapper = mount(CopyButton, { props: { text: 'a', name: 'Copy a', variant: 'default', size: 'xl', below: true } })
    const button = wrapper.get('button')

    expect(button.attributes('data-variant')).toBe('default')
    expect(button.attributes('data-size')).toBe('xl')

    await button.trigger('click')
    await settle()

    expect(wrapper.get('[aria-hidden="true"]:not(svg)').classes()).toEqual(expect.arrayContaining(['order-last', 'basis-full']))
  })

  it('puts a failure on that line too', async () => {
    clipboard(undefined)
    const wrapper = mount(CopyButton, { props: { text: 'a', name: 'Copy a', below: true } })

    await wrapper.get('button').trigger('click')
    await settle()

    expect(wrapper.get('span[id]').classes()).toEqual(expect.arrayContaining(['order-last', 'basis-full', 'text-center']))
  })

  it('keeps the small outline button and the sentence beside it unless the page says otherwise', async () => {
    const wrapper = mounted()
    await wrapper.get('button').trigger('click')
    await settle()

    expect([wrapper.get('button').attributes('data-variant'), wrapper.get('button').attributes('data-size')]).toEqual(['outline', 'xs'])
    expect(wrapper.get('[aria-hidden="true"]:not(svg)').classes()).not.toContain('basis-full')
  })
})
