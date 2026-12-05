import { reactive } from 'vue'

// One toast for the whole app: the frame draws it, and the pages and the controls say into it.
const toast = reactive({ open: false, text: '' })

/**
 * The app's toast (Decision 4: state lives in composables, not a store): a short sentence
 * that closes itself, which the frame draws and Reka announces to a screen reader.
 */
export function useToast() {
  return {
    /** What the frame draws: whether the toast is open and what it says. */
    toast,
    /** Opens the toast with a text, in place of the one it may be showing. */
    say(text: string) {
      toast.text = text
      toast.open = true
    },
    /** Closes it and forgets its text, for a test. */
    reset() {
      toast.open = false
      toast.text = ''
    },
  }
}
