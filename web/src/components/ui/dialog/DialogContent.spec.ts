import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { Dialog, DialogContent, DialogDescription, DialogScrollContent, DialogTitle } from '.'

const open = defineComponent({
  render: () => h(Dialog, { open: true }, { default: () => h(DialogContent, null, { default: () => [h(DialogTitle, null, { default: () => 'Why?' }), h(DialogDescription, null, { default: () => 'Say why.' })] }) }),
})

let mounted: ReturnType<typeof mount> | undefined

function classesOf(slot: string): string[] {
  return Array.from(document.querySelector(`[data-slot="${slot}"]`)!.classList)
}

describe('dialogContent', () => {
  afterEach(() => {
    mounted?.unmount()
    document.body.replaceChildren()
  })

  // A press on a toast that stands over the dialog, on its words: then on the page behind, which is outside both.
  it.each([
    ['DialogContent', DialogContent],
    ['DialogScrollContent', DialogScrollContent],
  ])('stays open on a press on a toast, and closes on a press anywhere else outside it: %s', async (_, content) => {
    const changed = vi.fn()
    mounted = mount(defineComponent({
      render: () => h(Dialog, { open: true, 'onUpdate:open': changed }, { default: () => h(content, null, { default: () => [h(DialogTitle, null, { default: () => 'Why?' }), h(DialogDescription, null, { default: () => 'Say why.' })] }) }),
    }), { attachTo: document.body })
    await flushPromises()
    // The layer listens from the task after it is mounted.
    await new Promise(resolve => setTimeout(resolve, 0))
    const toast = document.createElement('li')
    toast.setAttribute('data-sonner-toast', '')
    const words = toast.appendChild(document.createElement('div'))
    const page = document.createElement('div')
    document.body.append(toast, page)

    words.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))
    await flushPromises()

    expect(changed).not.toHaveBeenCalled()

    page.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))
    await flushPromises()

    expect(changed).toHaveBeenCalledWith(false)
  })

  it('is a sheet over a page dimmed more in the dark, with no blur where transparency is reduced', async () => {
    mounted = mount(open, { attachTo: document.body })
    await flushPromises()

    expect(classesOf('dialog-content')).toEqual(expect.arrayContaining(['bg-card', 'rounded-[28px]', 'border-(--qp-sheet-edge)']))
    expect(classesOf('dialog-overlay')).toEqual(expect.arrayContaining(['bg-[#1f232899]', 'dark:bg-[#010409c0]', '[@media(prefers-reduced-transparency:reduce)]:backdrop-blur-none']))
  })

  it('keeps a Close of at least 24 pixels, named for a reader', async () => {
    mounted = mount(open, { attachTo: document.body })
    await flushPromises()

    expect(classesOf('dialog-close')).toContain('size-8')
    expect(document.querySelector('[data-slot="dialog-close"]')!.textContent).toBe('Close')
  })

  it('is no taller than the window less its margins and scrolls inside, and brings into view what the keyboard focuses', async () => {
    mounted = mount(open, { attachTo: document.body })
    await flushPromises()

    expect(classesOf('dialog-content')).toEqual(expect.arrayContaining(['max-h-[calc(100dvh-2rem)]', 'overflow-y-auto', 'scroll-py-3']))
    const control = document.createElement('button')
    document.querySelector('[data-slot="dialog-content"]')!.append(control)
    control.scrollIntoView = vi.fn()
    const matches = vi.spyOn(control, 'matches').mockReturnValue(true)
    control.dispatchEvent(new FocusEvent('focusin', { bubbles: true }))

    expect(matches).toHaveBeenCalledWith(':focus-visible')
    expect(control.scrollIntoView).toHaveBeenCalledWith({ block: 'nearest' })
  })
})
