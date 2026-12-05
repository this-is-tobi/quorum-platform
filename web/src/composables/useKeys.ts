import { getCurrentScope, onScopeDispose } from 'vue'
import { isTyping, overlayOpen } from '~/lib/keys'

/**
 * Binds keys to actions for as long as the scope that calls it lives. A key never
 * acts while a person is typing, escape aside, which leaves a field, never with
 * Ctrl, Meta or Alt held, which is the browser's or the system's, and never when
 * something else handled it already, as a dialog does the escape that closes it, and never while
 * a dialog, a chooser or a list of choices is open, whose keys are its own, escape aside (Decision 33).
 * An action is given the event, to stop what the browser would do with the key.
 * Letters are bound as written, so `j` is not `J`; other keys by their lower-case
 * name, `escape` and `enter`.
 */
export function useKeys(bindings: Record<string, (event: KeyboardEvent) => void>): void {
  const onKeydown = (event: KeyboardEvent) => {
    if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey) {
      return
    }
    const key = event.key.length === 1 ? event.key : event.key.toLowerCase()
    const action = Object.hasOwn(bindings, key) ? bindings[key] : undefined
    if (action && (key === 'escape' || (!isTyping(event.target) && !overlayOpen()))) {
      action(event)
    }
  }
  window.addEventListener('keydown', onKeydown)
  if (getCurrentScope()) {
    onScopeDispose(() => window.removeEventListener('keydown', onKeydown))
  }
}
