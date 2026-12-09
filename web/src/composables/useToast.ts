import { getCurrentScope, onScopeDispose } from 'vue'
import { toast } from 'vue-sonner'

// A toast with an action stays long enough to be reached, and pauses while hovered or focused (the Toaster's own default).
const actionDuration = 8000

/** What vue-sonner calls a toast it drew. */
export type ToastId = string | number

/**
 * The app's toast (Decision 4: state lives in composables, not a store): a short sentence that
 * closes itself, drawn by the `Toaster` of `App.vue` over vue-sonner, which announces each toast to
 * a screen reader in a live region of its own.
 */
export function useToast() {
  return {
    /** Shows a sentence; with an action it stays 8 seconds and pauses while hovered or focused. Answers the toast's id. */
    say(text: string, action?: { label: string, run: () => void }): ToastId {
      if (action) {
        return toast(text, { action: { label: action.label, onClick: action.run }, duration: actionDuration })
      }
      return toast(text)
    },
    /** Dismisses one toast, which the id of `say` names. */
    dismiss(id: ToastId) {
      toast.dismiss(id)
    },
    /** Dismisses every toast, for a test. */
    reset() {
      toast.dismiss()
    },
  }
}

/**
 * The toasts of one page (the design's 7: every toast's action is on its page as well, so a toast has no page to answer
 * on once its page is left): `say` as the app's, and `forget` dismisses the ones this page raised and no other. They
 * go when the page's scope ends too.
 */
export function usePageToasts() {
  const { say, dismiss } = useToast()
  const raised = new Set<ToastId>()

  function forget() {
    for (const id of raised) {
      dismiss(id)
    }
    raised.clear()
  }
  if (getCurrentScope()) {
    onScopeDispose(forget)
  }

  return {
    say(text: string, action?: { label: string, run: () => void }): ToastId {
      const id = say(text, action)
      raised.add(id)
      return id
    },
    forget,
  }
}
