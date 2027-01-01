import type { ExternalToast } from 'vue-sonner'
import { CircleCheck } from '@lucide/vue'
import { getCurrentScope, h, markRaw, onScopeDispose } from 'vue'
import { toast } from 'vue-sonner'
import { buttonVariants } from '~/components/ui/button'

/**
 * How long a toast stays that has to be read and reached: one with an action, or one whose caller says its sentence nowhere
 * else. It pauses while hovered or focused (the Toaster's own default).
 */
export const longDuration = 8000

// The mockup's toast: a check before its text, and its action in the outline button's look (the kit's, text colour included,
// since vue-sonner's own button sets one).
const check = markRaw(() => h(CircleCheck, { class: 'size-4', 'aria-hidden': 'true' }))
const actionLook = buttonVariants({ variant: 'outline', size: 'sm' })
// A sentence saying the action did not happen: the design's text colour for an error in a form or a toast, not the status red.
const failedLook = 'text-destructive'

/** What vue-sonner calls a toast it drew. */
export type ToastId = string | number

/** What a toast offers beside its sentence. */
export interface ToastAction { label: string, run: () => void }

type Mark = 'done' | 'partly' | 'failed'

function show(mark: Mark, text: string, action?: ToastAction, duration?: number): ToastId {
  const options: ExternalToast = {}
  if (mark === 'done') {
    options.icon = check
  }
  if (mark === 'failed') {
    options.classes = { title: failedLook }
  }
  if (action) {
    options.action = { label: action.label, onClick: action.run }
    options.classes = { ...options.classes, actionButton: actionLook }
  }
  const stays = duration ?? (action ? longDuration : undefined)
  if (stays !== undefined) {
    options.duration = stays
  }
  return toast(text, options)
}

/**
 * The app's toast (Decision 4: state lives in composables, not a store): a short sentence that
 * closes itself, drawn by the `Toaster` of `App.vue` over vue-sonner, which announces each toast to
 * a screen reader in a live region of its own. The mark follows what happened: the check is only on a sentence
 * saying the action happened as asked (`say`); a sentence saying it did not happen has no mark and is drawn in
 * `--destructive` (`fail`); a sentence saying it happened in part has neither (`partly`). A caller whose sentence must stay
 * longer than the Toaster's own time says for how long.
 */
export function useToast() {
  return {
    /** Shows a sentence of an action done as asked, with the check; with an action it stays 8 seconds and pauses while hovered or focused. Answers the toast's id. */
    say(text: string, action?: ToastAction, duration?: number): ToastId {
      return show('done', text, action, duration)
    },
    /** Shows a sentence of an action that did not happen (a refusal, a failure, a conflict that left the decision unrecorded): no mark, in `--destructive`. */
    fail(text: string, action?: ToastAction, duration?: number): ToastId {
      return show('failed', text, action, duration)
    },
    /** Shows a sentence of an action that happened in part, or that is still on its way: neither the check nor the colour. */
    partly(text: string, action?: ToastAction, duration?: number): ToastId {
      return show('partly', text, action, duration)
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
  const toasts = useToast()
  const { dismiss } = toasts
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

  function raise(show: (text: string, action?: ToastAction) => ToastId) {
    return (text: string, action?: ToastAction): ToastId => {
      const id = show(text, action)
      raised.add(id)
      return id
    }
  }

  /** Dismisses one toast of this page, which the id of `say`, `fail` or `partly` names. */
  function dismissOne(id: ToastId) {
    raised.delete(id)
    dismiss(id)
  }

  return {
    say: raise(toasts.say),
    fail: raise(toasts.fail),
    partly: raise(toasts.partly),
    dismiss: dismissOne,
    forget,
  }
}
