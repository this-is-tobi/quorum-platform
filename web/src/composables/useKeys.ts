import { getCurrentScope, onScopeDispose } from 'vue'
import { isTyping } from '~/lib/keys'

/**
 * Binds keys to actions for as long as the scope that calls it lives. A key never
 * acts while a person is typing, escape aside, which leaves a field, and never with
 * Ctrl, Meta or Alt held, which is the browser's or the system's (Decision 33).
 * Letters are bound as written, so `j` is not `J`; other keys by their lower-case
 * name, `escape` and `enter`.
 */
export function useKeys(bindings: Record<string, () => void>): void {
  const onKeydown = (event: KeyboardEvent) => {
    if (event.ctrlKey || event.metaKey || event.altKey) {
      return
    }
    const key = event.key.length === 1 ? event.key : event.key.toLowerCase()
    const action = Object.hasOwn(bindings, key) ? bindings[key] : undefined
    if (action && (key === 'escape' || !isTyping(event.target))) {
      action()
    }
  }
  window.addEventListener('keydown', onKeydown)
  if (getCurrentScope()) {
    onScopeDispose(() => window.removeEventListener('keydown', onKeydown))
  }
}
