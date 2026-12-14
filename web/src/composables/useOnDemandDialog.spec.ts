import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useOnDemandDialog } from './useOnDemandDialog'

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
  document.body.replaceChildren()
})

const after = <T>(value: T, ms: number) => vi.fn(() => new Promise<T>(resolve => setTimeout(resolve, ms, value)))

function toasts() {
  return { fail: vi.fn(() => 'failed'), partly: vi.fn(() => 'loading'), dismiss: vi.fn() }
}

// A button that holds the focus, as the one that asked does until a dialog takes it.
function focused() {
  const button = document.createElement('button')
  document.body.append(button)
  button.focus()
  return button
}

describe('useOnDemandDialog', () => {
  it('reads nothing until it is asked, then opens what it read, and opens on every ask after it with no second read', async () => {
    const load = after('dialog', 10)
    const open = vi.fn()
    const dialog = useOnDemandDialog('the dialog', load, toasts())
    expect(load).not.toHaveBeenCalled()
    expect(dialog.loaded.value).toBeUndefined()

    const first = dialog.ask(open, vi.fn())
    await vi.advanceTimersByTimeAsync(10)
    await first

    expect(open).toHaveBeenCalledOnce()
    expect(dialog.loaded.value).toBe('dialog')

    await dialog.ask(open, vi.fn())
    expect(open).toHaveBeenCalledTimes(2)
    expect(load).toHaveBeenCalledOnce()
  })

  it('says nothing while the load is fast, says Loading in a toast once it has taken 300 ms, and takes that toast away when it ends', async () => {
    const raised = toasts()
    const dialog = useOnDemandDialog('the dialog', after('dialog', 1000), raised)

    const asked = dialog.ask(vi.fn(), vi.fn())
    await vi.advanceTimersByTimeAsync(299)
    expect(raised.partly).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1)
    expect(raised.partly).toHaveBeenCalledExactlyOnceWith('Loading the dialog…')
    expect(raised.dismiss).not.toHaveBeenCalled()

    await vi.advanceTimersByTimeAsync(700)
    await asked
    expect(raised.dismiss).toHaveBeenCalledExactlyOnceWith('loading')
  })

  it('says no toast for a load that ended within 300 ms', async () => {
    const raised = toasts()
    const dialog = useOnDemandDialog('the dialog', after('dialog', 100), raised)

    const asked = dialog.ask(vi.fn(), vi.fn())
    await vi.advanceTimersByTimeAsync(100)
    await asked

    expect(raised.partly).not.toHaveBeenCalled()
    expect(raised.dismiss).not.toHaveBeenCalled()
  })

  it('opens only the last ask when it is asked again while the load is on its way', async () => {
    const load = after('dialog', 10)
    const dialog = useOnDemandDialog('the dialog', load, toasts())
    const first = vi.fn()
    const second = vi.fn()

    const asks = [dialog.ask(first, vi.fn()), dialog.ask(second, vi.fn())]
    await vi.advanceTimersByTimeAsync(10)
    await Promise.all(asks)

    expect(first).not.toHaveBeenCalled()
    expect(second).toHaveBeenCalledOnce()
    expect(load).toHaveBeenCalledOnce()
  })

  it('opens nothing for an ask that was cancelled while the load was on its way, and keeps what loaded for the next ask', async () => {
    const dialog = useOnDemandDialog('the dialog', after('dialog', 10), toasts())
    const open = vi.fn()

    const asked = dialog.ask(open, vi.fn())
    dialog.cancel()
    await vi.advanceTimersByTimeAsync(10)
    await asked

    expect(open).not.toHaveBeenCalled()
    expect(dialog.loaded.value).toBe('dialog')

    await dialog.ask(open, vi.fn())
    expect(open).toHaveBeenCalledOnce()
  })

  describe('a load that failed', () => {
    const failing = () => vi.fn<() => Promise<string>>()
      .mockRejectedValueOnce(new Error('Failed to fetch dynamically imported module.'))
      .mockResolvedValueOnce('dialog')

    it('says so in a toast, in the words of every load, with a Reload that reads again and opens the dialog', async () => {
      const raised = toasts()
      const load = failing()
      const dialog = useOnDemandDialog('the dialog', load, raised)
      const open = vi.fn()

      await dialog.ask(open, vi.fn())

      expect(open).not.toHaveBeenCalled()
      expect(raised.fail).toHaveBeenCalledExactlyOnceWith('The dialog did not load: Failed to fetch dynamically imported module. Reload to try again.', { label: 'Reload', run: expect.any(Function) })

      const [, action] = raised.fail.mock.calls[0] as unknown as [string, { run: () => void }]
      action.run()
      await flushPromises()

      expect(load).toHaveBeenCalledTimes(2)
      expect(open).toHaveBeenCalledOnce()
    })

    it('gives the focus back when the person has put it nowhere, and leaves it where they put it', async () => {
      const lost = useOnDemandDialog('the dialog', failing(), toasts())
      const backLost = vi.fn()
      await lost.ask(vi.fn(), backLost)
      expect(backLost).toHaveBeenCalledOnce()

      const kept = useOnDemandDialog('the dialog', failing(), toasts())
      const backKept = vi.fn()
      const button = focused()
      await kept.ask(vi.fn(), backKept)
      expect(document.activeElement).toBe(button)
      expect(backKept).not.toHaveBeenCalled()
    })

    it('says nothing of a load that failed after the page moved on, and a Reload of a toast that was left reads nothing', async () => {
      const raised = toasts()
      const load = failing()
      const dialog = useOnDemandDialog('the dialog', load, raised)
      const back = vi.fn()

      const asked = dialog.ask(vi.fn(), back)
      dialog.cancel()
      await asked
      expect(raised.fail).not.toHaveBeenCalled()
      expect(back).not.toHaveBeenCalled()

      const again = useOnDemandDialog('the dialog', failing(), raised)
      const open = vi.fn()
      await again.ask(open, vi.fn())
      const [, action] = raised.fail.mock.calls[0] as unknown as [string, { run: () => void }]
      again.cancel()
      action.run()
      await flushPromises()

      expect(open).not.toHaveBeenCalled()
    })
  })
})
