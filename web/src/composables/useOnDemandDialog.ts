import type { ToastAction, ToastId } from '~/composables/useToast'
import { nextTick, watch } from 'vue'
import { useOnDemand } from '~/composables/useOnDemand'
import { focusLost } from '~/lib/focus'
import { shownText } from '~/lib/shown-text'
import { reloadLabel } from '~/lib/words/shell'

/** The toasts a page raises, which are the page's own (`usePageToasts`), so that the page forgetting its toasts takes these away too. */
export interface AskToasts {
  fail: (text: string, action?: ToastAction) => ToastId
  partly: (text: string) => ToastId
  dismiss: (id: ToastId) => void
}

/**
 * The code of a dialog that is read when the dialog is first asked for (`useOnDemand`), and what a page does around that read, once for
 * every page that loads a dialog so (Decision 34). `ask(open, back)` reads the code and then calls `open`, after a tick, so that a
 * dialog drawn closed is opened as every later ask opens it and takes the focus; it opens nothing when it was asked again, or
 * `cancel`led (the page changed what it shows, or went), since the code loaded since belongs to an ask that was left.
 *
 * While the code is on its way, the words of a load that has taken 300 ms are a toast, which goes when the load ends. When it did not
 * load, the toast says so with a `Reload`, which asks again unless the page has moved on, and the focus goes to `back` if the person
 * has put it nowhere since: the failure may come late, from a load that hung.
 */
export function useOnDemandDialog<T>(what: string, load: () => Promise<T>, toasts: AskToasts) {
  const part = useOnDemand(what, load)
  // Counts every ask and every cancel: only the last ask of a page that has not changed since opens its dialog.
  let token = 0

  async function ask(open: () => void, back: () => void): Promise<void> {
    const mine = ++token
    const loaded = await part.ask()
    if (mine !== token) {
      return
    }
    if (loaded === undefined) {
      toasts.fail(shownText(part.words.value), {
        label: reloadLabel,
        run: () => {
          if (mine === token) {
            void ask(open, back)
          }
        },
      })
      if (focusLost()) {
        back()
      }
      return
    }
    await nextTick()
    if (mine === token) {
      open()
    }
  }

  let loadingToast: ToastId | undefined
  watch(() => part.pending.value && part.slow.value, (loading) => {
    if (loading) {
      loadingToast = toasts.partly(part.words.value)
    } else if (loadingToast !== undefined) {
      toasts.dismiss(loadingToast)
      loadingToast = undefined
    }
  })

  return {
    /** What was read, once it was: the dialogs, for the page to draw. */
    loaded: part.loaded,
    ask,
    /** The page changed what it shows or went: a dialog that was asked for and has loaded since opens nothing. */
    cancel() {
      token++
    },
  }
}
