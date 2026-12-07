import { toast } from 'vue-sonner'

// A toast with an action stays long enough to be reached, and pauses while hovered or focused (the Toaster's own default).
const actionDuration = 8000

/**
 * The app's toast (Decision 4: state lives in composables, not a store): a short sentence that
 * closes itself, drawn by the `Toaster` of `App.vue` over vue-sonner, which announces each toast to
 * a screen reader in a live region of its own.
 */
export function useToast() {
  return {
    /** Shows a sentence; with an action it stays 8 seconds and pauses while hovered or focused. */
    say(text: string, action?: { label: string, run: () => void }) {
      if (action) {
        toast(text, { action: { label: action.label, onClick: action.run }, duration: actionDuration })
      } else {
        toast(text)
      }
    },
    /** Dismisses every toast, for a test. */
    reset() {
      toast.dismiss()
    },
  }
}
