import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { AlertDialog, AlertDialogContent, AlertDialogDescription, AlertDialogTitle } from '.'

const open = defineComponent({
  render: () => h(AlertDialog, { open: true }, { default: () => h(AlertDialogContent, null, { default: () => [h(AlertDialogTitle, null, { default: () => 'Archive?' }), h(AlertDialogDescription, null, { default: () => 'It can be restored.' })] }) }),
})

let mounted: ReturnType<typeof mount> | undefined

function classesOf(slot: string): string[] {
  return Array.from(document.querySelector(`[data-slot="${slot}"]`)!.classList)
}

describe('alertDialogContent', () => {
  afterEach(() => mounted?.unmount())

  it('is a sheet over a page dimmed more in the dark, as a dialog is', async () => {
    mounted = mount(open, { attachTo: document.body })
    await flushPromises()

    expect(classesOf('alert-dialog-content')).toEqual(expect.arrayContaining(['bg-card', 'rounded-[28px]', 'border-(--qp-sheet-edge)']))
    expect(classesOf('alert-dialog-overlay')).toEqual(expect.arrayContaining(['bg-[#1f232899]', 'dark:bg-[#010409c0]', '[@media(prefers-reduced-transparency:reduce)]:backdrop-blur-none']))
  })

  it('is no taller than the window less its margins and scrolls inside, and brings into view what the keyboard focuses', async () => {
    mounted = mount(open, { attachTo: document.body })
    await flushPromises()

    expect(classesOf('alert-dialog-content')).toEqual(expect.arrayContaining(['max-h-[calc(100dvh-2rem)]', 'overflow-y-auto', 'scroll-py-3']))
    const control = document.createElement('button')
    document.querySelector('[data-slot="alert-dialog-content"]')!.append(control)
    control.scrollIntoView = vi.fn()
    const matches = vi.spyOn(control, 'matches').mockReturnValue(true)
    control.dispatchEvent(new FocusEvent('focusin', { bubbles: true }))

    expect(matches).toHaveBeenCalledWith(':focus-visible')
    expect(control.scrollIntoView).toHaveBeenCalledWith({ block: 'nearest' })
  })
})
