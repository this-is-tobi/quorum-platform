import { describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { toast } from 'vue-sonner'
import { usePageToasts, useToast } from './useToast'

describe('useToast', () => {
  it('shows a sentence', () => {
    useToast().say('Recorded: true. u sets it back to undecided.')

    expect(toast).toHaveBeenCalledExactlyOnceWith('Recorded: true. u sets it back to undecided.')
  })

  it('keeps a toast with an action 8 seconds, and runs the action when it is taken', () => {
    const run = vi.fn()

    useToast().say('Recorded: true.', { label: 'Undo', run })

    expect(toast).toHaveBeenCalledExactlyOnceWith('Recorded: true.', { action: { label: 'Undo', onClick: run }, duration: 8000 })
    expect(run).not.toHaveBeenCalled()
  })

  it('dismisses every toast, for a test', () => {
    useToast().reset()

    expect(toast.dismiss).toHaveBeenCalledExactlyOnceWith()
  })

  it('answers the id of the toast, and dismisses that one alone', () => {
    const first = useToast().say('One.')
    const second = useToast().say('Two.')

    useToast().dismiss(first)

    expect(first).not.toBe(second)
    expect(toast.dismiss).toHaveBeenCalledExactlyOnceWith(first)
  })
})

describe('usePageToasts', () => {
  it('dismisses the toasts its page raised when it forgets them, and no other', () => {
    const elsewhere = useToast().say('Another page\'s.')
    const page = usePageToasts()
    const one = page.say('One.')
    const two = page.say('Two.', { label: 'Undo', run: vi.fn() })

    page.forget()
    page.forget()

    expect(vi.mocked(toast.dismiss).mock.calls).toEqual([[one], [two]])
    expect(vi.mocked(toast.dismiss).mock.calls.flat()).not.toContain(elsewhere)
  })

  it('dismisses them when the page\'s scope ends', () => {
    const scope = effectScope()
    const id = scope.run(() => usePageToasts().say('Recorded.'))!

    scope.stop()

    expect(toast.dismiss).toHaveBeenCalledExactlyOnceWith(id)
  })
})
