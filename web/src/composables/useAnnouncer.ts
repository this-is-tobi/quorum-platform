import { shallowRef } from 'vue'

// One polite live region for the whole app: `App.vue` draws it, and whoever changes something without a sound or a toast says so here.
const message = shallowRef('')

/**
 * What a screen reader is told without moving its focus, as a display choice changes (Decision 16): a sentence
 * written into the app's one polite live region, which `App.vue` draws. A sighted person sees the change itself,
 * so nothing is drawn and no toast opens.
 */
export function useAnnouncer() {
  return {
    /** The sentence the live region holds, empty until one is said. */
    message,
    /** Says a sentence in the live region. */
    say(text: string) {
      message.value = text
    },
    /** Empties the live region, for a test. */
    reset() {
      message.value = ''
    },
  }
}
