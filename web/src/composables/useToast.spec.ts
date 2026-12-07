import { describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import { useToast } from './useToast'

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
})
