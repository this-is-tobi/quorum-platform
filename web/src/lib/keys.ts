/**
 * Whether the target of a key is a place a person types in: a field, a text area,
 * a select or an editable element, or something inside one.
 */
export function isTyping(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) {
    return false
  }
  if (target.matches('input, textarea, select')) {
    return true
  }
  const editable = target.closest('[contenteditable]')
  return editable !== null && editable.getAttribute('contenteditable') !== 'false'
}
